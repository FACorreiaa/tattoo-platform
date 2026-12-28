package intake

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/contact"
	"tt-platform-api/internal/platform/rls"
)

// The limits of one address (clientip.Bucket). Visitors on a phone share addresses, so a
// refused submit does not count against the leads of the others, only as an attempt.
const (
	// submitsPerHour is how many leads it may store.
	submitsPerHour = 5
	// attemptsPerHour is how many submits it may send, refused ones included.
	attemptsPerHour = 30
)

// How many leads of a studio its owners are mailed about. The mail shares one sending quota
// with the sign-in links of every studio, and anyone can send leads from many addresses, so
// without a cap made-up leads could lock everyone out. The inbox shows every lead.
const (
	leadMailsPerHour = 5
	leadMailsPerDay  = 20
)

// The lengths of a submission's texts, in runes, and its images.
const (
	maxIdea       = 1000
	maxName       = 80
	maxReferrer   = 80
	maxNote       = 200
	maxReferences = 3
)

// The kinds of a lead's images, and the state of an upload that complete was not called
// for.
const (
	assetReference = "reference"
	assetCroqui    = "croqui"
	statePending   = "pending"
)

// Visitors says whom a personal link stands for, and records that they asked for a tattoo.
// insights.Service implements it.
type Visitors interface {
	// Known is known only for a live link of this studio; consented is the client's current
	// insights consent.
	Known(ctx context.Context, studioID uuid.UUID, cookie string) (clientID uuid.UUID, firstName string, known, consented bool, err error)
	// RecordIntake records today's intake signal of the client.
	RecordIntake(ctx context.Context, studioID, clientID uuid.UUID) error
}

// ErrTooManyIntakes is an address that stored too many leads this hour, or tried too often.
var ErrTooManyIntakes = errors.New("intake: too many submissions")

// refusal is a submission the studio does not take. It carries the answer's code and
// message; invalid_request is a 400 and every other code a 422.
type refusal api.Error

func (r *refusal) Error() string { return "intake: refused: " + r.Code }

func refuse(code, message string) *refusal { return &refusal{Code: code, Message: message} }

func badRequest(message string) *refusal { return refuse("invalid_request", message) }

var (
	refusedArtist     = refuse("invalid_artist", "the studio does not announce this guest artist")
	refusedStyle      = refuse("invalid_style", "the studio does not offer this style")
	refusedIdea       = refuse("invalid_idea", "describe the idea in 1 to 1000 characters")
	refusedPlacement  = refuse("invalid_placement", "the placement is not one the form offers")
	refusedSize       = refuse("invalid_size", "the size is 1 to 200 cm, with at most one decimal")
	refusedBudget     = refuse("invalid_budget", "the budget cannot be negative")
	refusedMinimum    = refuse("minimum_not_acknowledged", "confirm you have seen the studio's minimum")
	refusedName       = refuse("invalid_name", "give a name of 1 to 80 characters")
	refusedPhone      = refuse("invalid_phone", "give the phone number with its country code")
	refusedInstagram  = refuse("invalid_instagram", "that is not an Instagram handle")
	refusedEmail      = refuse("invalid_email", "that is not an email address")
	refusedNoContact  = refuse("contact_required", "give a name and a phone number or an Instagram handle")
	refusedReferences = refuse("reference_not_found", "an image was not uploaded, add it again")

	declined = map[string]*refusal{
		CodeDeclinedStyle:        refuse(CodeDeclinedStyle, "the studio does not take this style"),
		CodeDeclinedPlacement:    refuse(CodeDeclinedPlacement, "the studio does not tattoo this area"),
		CodeDeclinedCoverUp:      refuse(CodeDeclinedCoverUp, "the studio does not do cover-ups"),
		CodeDeclinedBelowMinimum: refuse(CodeDeclinedBelowMinimum, "the budget is below the studio's minimum"),
	}
)

// submit turns the draft of the session raw stands for into a lead of the studio, for the
// address bucket and the visitor's link cookie, and returns the days the studio replies
// within. In order: the rate limits and the session, the guest artist it is for and the other
// fields, the hard no's, the acknowledgement of the minimum. Only then is anything written: in one
// transaction the session is deleted, the lead and its images stored and the owners' mail enqueued,
// unless the studio had its fill of those.
func (s *Service) submit(ctx context.Context, studioID uuid.UUID, raw, bucket, cookie string, in api.SubmitIntake) (*int16, error) {
	if !s.attempts.Allow(bucket) {
		return nil, ErrTooManyIntakes
	}
	giveBack, ok := s.submits.Take(bucket)
	if !ok {
		return nil, ErrTooManyIntakes
	}
	stored := false
	defer func() {
		if !stored {
			giveBack()
		}
	}()
	sessionID, err := s.session(ctx, studioID, raw)
	if err != nil {
		return nil, err
	}
	var clientID *uuid.UUID
	var consented bool
	if in.AsKnownClient {
		id, _, known, ok, err := s.visitors.Known(ctx, studioID, cookie)
		if err != nil {
			return nil, fmt.Errorf("intake: submit: visitor: %w", err)
		}
		if known {
			clientID, consented = &id, ok
		}
	}

	country, err := s.country(ctx, studioID)
	if err != nil {
		return nil, err
	}
	var rules Rules
	var styles []sqlc.Style
	var uploads []sqlc.Media
	err = s.db.WithTenant(ctx, rls.System(studioID), func(q *sqlc.Queries) error {
		var err error
		if rules, styles, err = read(ctx, q, studioID); err != nil {
			return err
		}
		if in.ArtistId != nil {
			// Whether they are announced, not whether they have hours: a guest can take leads
			// while booking is closed.
			here, err := q.ListPublicGuestDays(ctx, s.now())
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(here, func(g sqlc.ListPublicGuestDaysRow) bool { return g.UserID == *in.ArtistId }) {
				return refusedArtist
			}
		}
		uploads, err = q.ListSessionMedia(ctx, sessionID)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("intake: submit: %w", err)
	}

	lead, err := checkIntake(in, clientID, country, styles, uploads)
	if err != nil {
		return nil, err
	}
	if code, no := Decline(rules, Request{
		StyleID: in.StyleId, Zone: lead.Zone, CoverUp: in.CoverUp, BudgetMaxCents: in.BudgetMaxCents,
	}); no {
		return nil, declined[code]
	}
	if rules.MinSessionCents > 0 && !in.BudgetAcknowledged {
		return nil, refusedMinimum
	}
	lead.TenantID, lead.ArtistUserID = studioID, in.ArtistId

	var intakeID uuid.UUID
	var mailed bool
	err = s.db.WithTenantJobs(ctx, rls.System(studioID), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		// First: of two submits of one session, the second waits here and then finds no row.
		n, err := q.DeleteIntakeSession(ctx, sessionID)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrSessionInvalid
		}
		// Leads stored at the same time are counted one after the other.
		if err := q.LockLeadMail(ctx, studioID); err != nil {
			return err
		}
		others, err := q.CountRecentIntakes(ctx)
		if err != nil {
			return err
		}
		mailed = others.LastHour < leadMailsPerHour && others.LastDay < leadMailsPerDay
		row, err := q.CreateIntake(ctx, lead)
		if err != nil {
			return err
		}
		intakeID = row.ID
		if clientID != nil && in.ArtistId != nil {
			// The client asked for this guest themselves, through their own link. A contact someone
			// typed is matched with no client here, so nothing tells the guest the studio knows it.
			if err := q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: studioID, ClientID: *clientID, UserID: *in.ArtistId}); err != nil {
				return err
			}
		}
		if id := in.CroquiMediaId; id != nil {
			if err := q.AddIntakeAsset(ctx, sqlc.AddIntakeAssetParams{
				TenantID: studioID, IntakeID: row.ID, MediaID: *id, Kind: assetCroqui,
			}); err != nil {
				return err
			}
		}
		for i, id := range in.ReferenceMediaIds {
			if err := q.AddIntakeAsset(ctx, sqlc.AddIntakeAssetParams{
				TenantID: studioID, IntakeID: row.ID, MediaID: id, Kind: assetReference, Position: int16(i),
			}); err != nil {
				return err
			}
		}
		if !mailed {
			return nil
		}
		return enq.Enqueue(ctx, NotifyNewIntakeArgs{TenantID: studioID, IntakeID: row.ID}, nil)
	})
	if errors.Is(err, ErrSessionInvalid) {
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("intake: submit: %w", err)
	}
	stored = true
	if !mailed {
		slog.InfoContext(ctx, "new intake mail capped", "tenant_id", studioID, "intake_id", intakeID)
	}

	if clientID != nil && consented {
		// Best effort: the lead is stored whether or not the signal is.
		if err := s.visitors.RecordIntake(ctx, studioID, *clientID); err != nil {
			slog.WarnContext(ctx, "intake signal not recorded", "tenant_id", studioID, "intake_id", intakeID, "err", err)
		}
	}
	return rules.ReplyDays, nil
}

// checkIntake validates a submission's fields against the country and the styles of the
// studio and the session's uploads, and returns the lead to store, without its tenant. clientID is the
// visitor's client, nil for anyone else: a known client's lead keeps no contact details,
// whatever was sent. The database ties neither an asset's kind to its media's nor its
// position to one image, so both are checked here.
func checkIntake(in api.SubmitIntake, clientID *uuid.UUID, country contact.Country, styles []sqlc.Style, uploads []sqlc.Media) (sqlc.CreateIntakeParams, error) {
	var out sqlc.CreateIntakeParams
	referrer, note := trimmed(in.ReferrerName), trimmed(in.AvailabilityNote)
	switch {
	case !in.Source.Valid():
		return out, badRequest("source is not one the form offers")
	case !in.Locale.Valid():
		return out, badRequest("locale is pt-PT, en or es")
	case !in.Mode.Valid():
		return out, badRequest("mode is form or chat")
	case slices.ContainsFunc(in.PreferredDays, func(d api.Weekday) bool { return !d.Valid() }):
		return out, badRequest("preferredDays are mon to sun")
	case referrer != "" && !fits(referrer, maxReferrer):
		return out, badRequest("referrerName is at most 80 characters")
	case note != "" && !fits(note, maxNote):
		return out, badRequest("availabilityNote is at most 200 characters")
	}
	if in.StyleId != nil && !isActive(styles, *in.StyleId) {
		return out, refusedStyle
	}
	idea := strings.TrimSpace(lineBreaks.Replace(in.Idea))
	if !fitsLines(idea, maxIdea) {
		return out, refusedIdea
	}
	p := in.Placement
	if !p.View.Valid() || !p.Zone.Valid() || !p.Side.Valid() || !validCroqui(in.Croqui, in.ReferenceMediaIds) {
		return out, refusedPlacement
	}
	width, ok := cmNumeric(in.WidthCm)
	if !ok {
		return out, refusedSize
	}
	if in.HeightCm != nil {
		if out.HeightCm, ok = cmNumeric(*in.HeightCm); !ok {
			return out, refusedSize
		}
	}
	if in.BudgetMaxCents != nil && *in.BudgetMaxCents < 0 {
		return out, refusedBudget
	}
	if clientID == nil {
		if err := checkContacts(in, country, &out); err != nil {
			return out, err
		}
	}
	if !ownUploads(uploads, in.ReferenceMediaIds, in.CroquiMediaId) {
		return out, refusedReferences
	}
	if in.Croqui != nil {
		raw, err := json.Marshal(in.Croqui)
		if err != nil {
			return out, fmt.Errorf("intake: croqui: %w", err)
		}
		out.Croqui = raw
	}

	days := make([]string, 0, len(in.PreferredDays))
	for _, d := range unique(in.PreferredDays) {
		days = append(days, string(d))
	}
	source := string(in.Source)
	out.ClientID, out.StyleID, out.Source = clientID, in.StyleId, &source
	out.Locale, out.Mode = string(in.Locale), string(in.Mode)
	out.ReferrerName, out.AvailabilityNote = optional(referrer), optional(note)
	out.FirstTattoo, out.CoverUp, out.Idea = in.FirstTattoo, in.CoverUp, idea
	out.View, out.Zone, out.Side = string(p.View), string(p.Zone), string(p.Side)
	out.WidthCm, out.PreferredDays = width, days
	out.BudgetMaxCents, out.BudgetAcknowledged = in.BudgetMaxCents, in.BudgetAcknowledged
	return out, nil
}

// checkContacts validates the typed contact details of a visitor who is no known client,
// and puts their stored forms in out. A phone number without a code is one of country, the
// studio's. A visitor who asked to be a known client and is not
// never saw the contact step, so what is missing there is contact_required.
func checkContacts(in api.SubmitIntake, country contact.Country, out *sqlc.CreateIntakeParams) error {
	name, phone := trimmed(in.Name), trimmed(in.Phone)
	handle, email := trimmed(in.Instagram), trimmed(in.Email)
	reachable := phone != "" || handle != ""
	if in.AsKnownClient && (name == "" || !reachable) {
		return refusedNoContact
	}
	if !fits(name, maxName) {
		return refusedName
	}
	out.Name = &name
	if phone != "" {
		v, ok := country.NormalizePhone(phone)
		if !ok {
			return refusedPhone
		}
		out.PhoneE164 = &v
	}
	if handle != "" {
		v, ok := contact.NormalizeInstagram(handle)
		if !ok {
			return refusedInstagram
		}
		out.InstagramHandle = &v
	}
	if email != "" {
		v, ok := contact.NormalizeEmail(email)
		if !ok {
			return refusedEmail
		}
		out.Email = &v
	}
	if !reachable {
		return refusedNoContact
	}
	return nil
}

// validCroqui says the drawing's geometry is in range and places one of the references.
func validCroqui(c *api.IntakeCroqui, references []uuid.UUID) bool {
	return c == nil || c.X >= 0 && c.X <= 1 && c.Y >= 0 && c.Y <= 1 && c.Scale > 0 &&
		c.Rotation >= -180 && c.Rotation < 180 && c.Opacity >= 0.1 && c.Opacity <= 1 &&
		slices.Contains(references, c.ArtworkMediaId)
}

// ownUploads says every reference, each once, and the croqui are completed uploads of
// their kind among the session's. One whose variants failed was completed too.
func ownUploads(uploads []sqlc.Media, references []uuid.UUID, croqui *uuid.UUID) bool {
	completed := func(id uuid.UUID, kind string) bool {
		return slices.ContainsFunc(uploads, func(m sqlc.Media) bool {
			return m.ID == id && m.Kind == kind && m.State != statePending
		})
	}
	if len(references) > maxReferences || len(unique(references)) != len(references) {
		return false
	}
	for _, id := range references {
		if !completed(id, assetReference) {
			return false
		}
	}
	return croqui == nil || completed(*croqui, assetCroqui)
}

// lineBreaks turns the line breaks a text box sends into "\n".
var lineBreaks = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// fits says s is one line: 1 to limit runes with no control character.
func fits(s string, limit int) bool {
	return !strings.Contains(s, "\n") && fitsLines(s, limit)
}

// fitsLines is fits for a text of several lines, so "\n" is taken.
func fitsLines(s string, limit int) bool {
	n := utf8.RuneCountInString(s)
	return n >= 1 && n <= limit && !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' })
}

// trimmed is an optional text field without surrounding space, "" when it was not sent.
func trimmed(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

// optional is s, or nil (NULL) for "".
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
