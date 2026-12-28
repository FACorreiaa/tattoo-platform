package agenda

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/contact"
	"tt-platform-api/internal/platform/i18n"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
)

// Kind is what a message about a session says happened to it.
type Kind string

// The kinds. KindRequestNew and KindCancelledByClient tell the studio, the others the client. The
// reminders are in reminders.go.
const (
	KindRequestReceived   Kind = "request_received"
	KindRequestNew        Kind = "request_new"
	KindConfirmed         Kind = "confirmed"
	KindDeclined          Kind = "declined"
	KindExpired           Kind = "expired"
	KindMoved             Kind = "moved"
	KindCancelledByStudio Kind = "cancelled_by_studio"
	KindCancelledByClient Kind = "cancelled_by_client"
)

const (
	// mailTemplate names the i18n template of every message about a session.
	mailTemplate = "appointment"
	// textMovedRequest is the text of KindMoved for a request, which is not confirmed yet.
	textMovedRequest = "moved_request"
)

// toStudio says a message of this kind is the studio's own.
func (k Kind) toStudio() bool { return k == KindRequestNew || k == KindCancelledByClient }

// attempts is how many times River tries a mail of this kind (ruling R40). With its wait of
// attempt^4 seconds, a client's 14 span about 25 hours, so a mail service that is down for a day,
// or a spent daily quota, loses no news. The studio's 5 span 6 minutes: the console says the same.
// A reminder's 8 span about 80 minutes, and then staff have it (sendReminder).
func (k Kind) attempts() int {
	switch {
	case k.toStudio():
		return 5
	case k.reminds():
		return 8
	}
	return 14
}

// late says that a mail of this kind is no news once the session has started.
func (k Kind) late(a *sqlc.Appointment, now time.Time) bool {
	return (k == KindConfirmed || k == KindMoved) && !now.Before(a.StartsAt)
}

// fits says that what a message of this kind says is what the session is at now. A request
// past its expiry is expired, whether or not it is marked so yet. A reminder never fits: it has
// a rule of its own (worthSending), and is opened from its card.
func (k Kind) fits(a *sqlc.Appointment, now time.Time) bool {
	over := a.Status == statusRequested && !a.ExpiresAt.After(now)
	open := a.Status == statusRequested && !over
	switch k {
	case KindRequestReceived, KindRequestNew:
		return open
	case KindConfirmed:
		return a.Status == statusConfirmed
	case KindMoved:
		return open || a.Status == statusConfirmed
	case KindDeclined:
		return a.Status == statusDeclined
	case KindExpired:
		return over || a.Status == statusExpired
	case KindCancelledByStudio:
		return a.Status == statusCancelled && orEmpty(a.CancelledBy) == cancelledStudio
	case KindCancelledByClient:
		return a.Status == statusCancelled && orEmpty(a.CancelledBy) == cancelledClient
	}
	return false
}

// tellIn queues the mail of kind about the session row, in the transaction that made it so. A
// mail to the client becomes the session's last (ruling R39): any that still waits is not sent.
func tellIn(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, row *sqlc.Appointment, kind Kind) error {
	if !kind.toStudio() {
		if err := q.SetClientMailRevision(ctx, row.ID); err != nil {
			return err
		}
	}
	return enq.Enqueue(ctx, SendAppointmentEmailArgs{
		TenantID: row.TenantID, AppointmentID: row.ID, Mail: kind, Revision: int(row.Revision),
	}, nil)
}

// tellClientIn is tellIn for what staff did to a session, unless they asked for no mail or it
// has started: what is past is no news to who was there (ruling R27).
func (s *Service) tellClientIn(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, row *sqlc.Appointment, kind Kind, quiet bool) error {
	if quiet || !s.now().Before(row.StartsAt) {
		return nil
	}
	return tellIn(ctx, q, enq, row, kind)
}

// clientEmail is where the client's mails go: the session's own email, else its client's, else
// "", and then staff tell them by hand.
func clientEmail(row *sqlc.GetAppointmentViewRow) string {
	return firstSet(row.Appointment.Email, row.ClientEmail)
}

// OpenedMessage is what staff send a client by hand.
type OpenedMessage struct {
	Text        string
	WhatsAppURL string // "" when there is no phone
}

// OpenMessage returns the text of a client's message of this kind, for staff to send by hand,
// with a private link minted for it: only the hash is stored, so no earlier link can be shown
// again. ErrInvalidTransition when the kind does not say what the session is, or is the
// studio's own. The studio's old requests are marked expired first, as before any other write.
func (s *Service) OpenMessage(ctx context.Context, p tenancy.Principal, id uuid.UUID, kind Kind) (OpenedMessage, error) {
	if err := s.expireDue(ctx, p.TenantID); err != nil {
		return OpenedMessage{}, wrap("open message", err)
	}
	var out OpenedMessage
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		row, err := q.GetAppointmentView(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrAppointmentNotFound
		}
		if err != nil {
			return err
		}
		if kind.toStudio() || !kind.fits(&row.Appointment, s.now()) {
			return ErrInvalidTransition
		}
		out, err = s.openIn(ctx, q, &row, kind)
		return err
	})
	if err != nil {
		return OpenedMessage{}, wrap("open message", err)
	}
	return out, nil
}

// openIn writes the client's message of this kind for staff to send by hand.
func (s *Service) openIn(ctx context.Context, q *sqlc.Queries, row *sqlc.GetAppointmentViewRow, kind Kind) (OpenedMessage, error) {
	m, _, err := s.clientMessage(ctx, q, row, kind)
	if err != nil {
		return OpenedMessage{}, err
	}
	out := OpenedMessage{Text: strings.TrimSpace(m.Text)}
	if phone := clientPhone(row); phone != "" {
		out.WhatsAppURL = contact.WhatsAppLink(phone, out.Text)
	}
	return out, nil
}

// clientMessage writes the client's message of this kind, to nobody yet, in the session's
// language, with a new private link, whose hash it returns. The client's own note is not in
// it (ruling R38), nor any staff email.
func (s *Service) clientMessage(ctx context.Context, q *sqlc.Queries, row *sqlc.GetAppointmentViewRow, kind Kind) (mailer.Message, []byte, error) {
	a := &row.Appointment
	studio, err := q.GetCampaignStudio(ctx, a.TenantID) // its name and language
	if err != nil {
		return mailer.Message{}, nil, err
	}
	locale := firstSet(a.Locale, row.ClientLocale)
	if locale == "" {
		locale = studio.DefaultLocale
	}
	slug, err := q.GetTenantSlug(ctx, a.TenantID)
	if err != nil {
		return mailer.Message{}, nil, err
	}
	raw, hash, err := s.MintLinkIn(ctx, q, a.TenantID, a.ID)
	if err != nil {
		return mailer.Message{}, nil, err
	}
	name := mailer.SenderName(studio.Name)
	data := i18n.AppointmentData{Text: string(kind), Who: name, Button: "see", URL: s.cfg.PublicBaseURL + "/" + slug + "/booking/" + raw}
	switch {
	case kind == KindMoved && a.Status == statusRequested:
		data.Text = textMovedRequest
	case kind == KindH48, kind == KindH24:
		data.Text = textReminder
	}
	if data.Greeting, err = greeting(locale, firstSet(a.Name, row.ClientName)); err != nil {
		return mailer.Message{}, nil, err
	}
	if data.Artist, err = publicName(ctx, q, a.ArtistUserID); err != nil {
		return mailer.Message{}, nil, err
	}
	switch kind {
	case KindRequestReceived, KindConfirmed, KindMoved, KindH48, KindH24: // still to happen
		data.Cancel = s.now().Before(a.StartsAt)
		if a.DepositCents > 0 {
			data.Paid = a.DepositPaidAt != nil
			if data.Deposit, err = i18n.Euros(locale, int(a.DepositCents)); err != nil {
				return mailer.Message{}, nil, err
			}
		}
		if kind == KindConfirmed || kind.reminds() {
			form, err := formIn(ctx, q, a.ID)
			if err != nil {
				return mailer.Message{}, nil, err
			}
			data.Form = formState(a, form, s.now()) == formOpen
		}
	case KindDeclined:
		if a.DeclineMessage != nil {
			data.Message = strings.Split(*a.DeclineMessage, "\n")
		}
	}
	m, err := write(ctx, q, a, locale, data)
	m.Purpose, m.FromName = mailTemplate+"_"+string(kind), name
	return m, hash, err
}

// studioMessages writes the studio's own mail of this kind, in the studio's language, for the
// session's artist, or for every owner when the artist is a guest or no longer a member. It
// has a link to the console and none that works without signing in.
func (s *Service) studioMessages(ctx context.Context, q *sqlc.Queries, row *sqlc.GetAppointmentViewRow, kind Kind) ([]mailer.Message, error) {
	a := &row.Appointment
	studio, err := q.GetCampaignStudio(ctx, a.TenantID)
	if err != nil {
		return nil, err
	}
	members, err := q.ListStudioMembers(ctx, a.TenantID)
	if err != nil {
		return nil, err
	}
	data := i18n.AppointmentData{Text: string(kind), Button: "open", URL: s.cfg.PublicBaseURL + "/app/agenda/" + a.ID.String()}
	var to []string
	for _, m := range members {
		if m.UserID == a.ArtistUserID && (m.Role == "owner" || m.Role == "artist") {
			to = []string{m.Email}
		}
	}
	if to == nil {
		for _, m := range members {
			if m.Role == "owner" {
				to = append(to, m.Email)
			}
		}
		if data.Artist, err = publicName(ctx, q, a.ArtistUserID); err != nil {
			return nil, err
		}
	}
	if data.Who = contact.FirstName(firstSet(a.Name, row.ClientName)); data.Who == "" {
		if data.Who, err = i18n.Message(studio.DefaultLocale, "appointment.someone"); err != nil {
			return nil, err
		}
	}
	m, err := write(ctx, q, a, studio.DefaultLocale, data)
	if err != nil {
		return nil, err
	}
	m.Purpose = mailTemplate + "_" + string(kind)
	out := make([]mailer.Message, 0, len(to))
	for _, m.To = range to {
		out = append(out, m)
	}
	return out, nil
}

// write adds the session's service and time to data and renders it in locale.
func write(ctx context.Context, q *sqlc.Queries, a *sqlc.Appointment, locale string, data i18n.AppointmentData) (mailer.Message, error) {
	loc, err := studioZone(ctx, q, a.TenantID)
	if err != nil {
		return mailer.Message{}, err
	}
	data.Service = a.ServiceName
	if data.When, err = i18n.When(locale, a.StartsAt, a.EndsAt, loc); err != nil {
		return mailer.Message{}, err
	}
	var m mailer.Message
	if m.Subject, err = i18n.Message(locale, mailTemplate+"."+data.Text+".subject"); err != nil {
		return mailer.Message{}, err
	}
	m.Text, m.HTML, err = i18n.RenderBody(locale, mailTemplate, data)
	return m, err
}

// publicName is the artist's public name, or "" when they have none: their email never stands
// in for it.
func publicName(ctx context.Context, q *sqlc.Queries, artistID uuid.UUID) (string, error) {
	artist, err := q.GetAgendaArtist(ctx, artistID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return artist.DisplayName, err
}
