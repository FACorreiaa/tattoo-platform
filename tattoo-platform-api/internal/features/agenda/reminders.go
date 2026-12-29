package agenda

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
)

// What a client is reminded of: the session, twice, and how to look after the tattoo. The tick
// makes each reminder once, for the time the session has (appointment_reminders). Its mail is a
// job, and what a mail cannot do is a card for staff. So is a request that expired and whose
// client has no email: KindExpired is no reminder, but its card is one of these rows.

// The kinds of reminder. They are about the session's time, not about a change of it, so none
// of them is the session's last mail (tellIn), and worthSending stands where fits, late and
// client_mail_revision do for the others.
const (
	KindH48       Kind = "h48"
	KindH24       Kind = "h24"
	KindAftercare Kind = "aftercare"
)

const (
	// A reminder is due from this long before the session.
	h48Lead = 48 * time.Hour
	h24Lead = 24 * time.Hour
	// h24Notice is how long before the session its last reminder is made at the latest.
	h24Notice = 2 * time.Hour
	// A session given its time, or confirmed, less than this before it starts has no such
	// reminder: the confirmation was the reminder.
	h48Known = 50 * time.Hour
	h24Known = 26 * time.Hour
	// The aftercare is due between these after the session's end.
	aftercareFrom  = 24 * time.Hour
	aftercareUntil = 72 * time.Hour
	// expiredUntil is how long after the time that was asked for staff may still say that a request
	// expired. One can end two hours before that time, in the night or on a day off.
	expiredUntil = 72 * time.Hour
	// Nobody is reminded of anything before dayStart or from dayEnd on, by the studio's clock.
	dayStart, dayEnd = 9, 21
	// settleTimeout bounds storing what became of a reminder's mail, which is tried settleTries
	// times, settlePause apart.
	settleTimeout = 5 * time.Second
	settleTries   = 3
	settlePause   = 200 * time.Millisecond
	// maxReminderQueue is how many cards the queue shows at once.
	maxReminderQueue = 200

	// textReminder is the text of KindH48 and KindH24.
	textReminder = "reminder"
)

// The states of a reminder. The fifth, done, is only ever what staff say (MarkReminder).
const (
	reminderQueued  = "queued"
	reminderSent    = "sent"
	reminderSkipped = "skipped"
	reminderToSend  = "to_send"
)

// ErrReminderNotFound means the studio has no reminder with this id.
var ErrReminderNotFound = errors.New("agenda: reminder not found")

// reminds says a message of this kind is a reminder.
func (k Kind) reminds() bool { return k == KindH48 || k == KindH24 || k == KindAftercare }

// dueKinds are the reminders of the session a to make at now, in a studio in loc whose aftercare
// text is aftercare.
func dueKinds(a *sqlc.Appointment, aftercare string, now time.Time, loc *time.Location) []Kind {
	if !daytime(now, loc) {
		return nil
	}
	// When the session was confirmed or last given its time, quiet changes and changes of length or artist
	// alone included, whether or not the client was told.
	known := a.TimeSetAt
	if a.ConfirmedAt != nil && a.ConfirmedAt.After(known) {
		known = *a.ConfirmedAt
	}
	notice := a.StartsAt.Sub(known)
	var due []Kind
	for _, k := range []struct {
		kind        Kind
		from, until time.Time // until not included
		told        bool      // they knew early enough
	}{
		{KindH48, a.StartsAt.Add(-h48Lead), a.StartsAt.Add(-h24Lead), notice >= h48Known},
		{KindH24, a.StartsAt.Add(-h24Lead), a.StartsAt.Add(-h24Notice), notice >= h24Known},
		// Staff also enter sessions that are past, and what is past is no news.
		{KindAftercare, a.EndsAt.Add(aftercareFrom), a.EndsAt.Add(aftercareUntil), notice > 0},
	} {
		if k.told && !now.Before(k.from) && now.Before(k.until) && k.kind.worthSending(a, a.StartsAt, aftercare, now) {
			due = append(due, k.kind)
		}
	}
	return due
}

// worthSending says that a reminder of this kind, made when the session a started at startsAt,
// still says something at now, in a studio whose aftercare text is aftercare. It is the one rule
// for a mail, a card, opening it and marking it. The queue and its count have it in SQL
// (ListReminderQueue): change them together. It has no lower bound: a card can exist before its
// time, and prepareReminder counts on it.
func (k Kind) worthSending(a *sqlc.Appointment, startsAt time.Time, aftercare string, now time.Time) bool {
	if !a.StartsAt.Equal(startsAt) {
		return false
	}
	switch k {
	case KindH48: // from then on it is h24's turn
		return a.Status == statusConfirmed && now.Before(a.StartsAt.Add(-h24Lead))
	case KindH24:
		return a.Status == statusConfirmed && now.Before(a.StartsAt)
	case KindAftercare:
		return aftercare != "" && (a.Status == statusConfirmed || a.Status == statusCompleted) && now.Before(a.EndsAt.Add(aftercareUntil))
	case KindExpired: // CreateExpiredCards has this in SQL too
		return a.Status == statusExpired && now.Before(a.EndsAt.Add(expiredUntil))
	}
	return false
}

// daytime says that a reminder may go out at now in a studio in loc.
func daytime(now time.Time, loc *time.Location) bool {
	hour := now.In(loc).Hour()
	return hour >= dayStart && hour < dayEnd
}

// nextMorning is the first dayStart in loc after now.
func nextMorning(now time.Time, loc *time.Location) time.Time {
	y, m, d := now.In(loc).Date()
	if morning := WallTime(y, m, d, dayStart*60, loc); morning.After(now) {
		return morning
	}
	return WallTime(y, m, d+1, dayStart*60, loc)
}

// queueExpiredCards makes a card of each request that expired and whose client has no email, once.
// It looks at what is stored and not at what the tick has just marked: any write marks old
// requests (expireDue), and so does a server of a version that makes no cards.
func (s *Service) queueExpiredCards(ctx context.Context, tenantID uuid.UUID) error {
	var made int64
	err := s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		var err error
		made, err = q.CreateExpiredCards(ctx, s.now())
		return err
	})
	if err != nil {
		return wrap("queue expired cards", err)
	}
	if made > 0 {
		slog.InfoContext(ctx, "cards of expired requests made", "tenant_id", tenantID, "cards", made)
	}
	return nil
}

// queueReminders makes the studio's reminders that are due, each once for the time its session
// has, and queues the mail of every one that still waits for it, not only of the new: a job can
// end with nothing sent, on a server of a version that does not know the kind. While one waits,
// another is not added (InsertOpts).
//
// It takes no artist's agenda, and locks no session but for the moment its foreign key does. What
// it reads may have changed by the time it is stored, or by the time the mail goes out, so the
// job looks again (prepareReminder).
func (s *Service) queueReminders(ctx context.Context, tenantID uuid.UUID) error {
	var made int64
	err := s.db.WithTenantJobs(ctx, rls.System(tenantID), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		now := s.now()
		loc, err := studioZone(ctx, q, tenantID)
		if err != nil {
			return err
		}
		policies, err := policiesIn(ctx, q)
		if err != nil {
			return err
		}
		sessions, err := q.ListReminderCandidates(ctx, sqlc.ListReminderCandidatesParams{
			FromAt: now.Add(-aftercareUntil - maxDuration*time.Minute), ToAt: now.Add(h48Lead),
		})
		if err != nil {
			return err
		}
		for i := range sessions {
			a := &sessions[i].Appointment
			state := reminderQueued
			if firstSet(a.Email, sessions[i].ClientEmail) == "" {
				state = reminderToSend
			}
			for _, kind := range dueKinds(a, policies.Aftercare, now, loc) {
				n, err := q.CreateReminder(ctx, sqlc.CreateReminderParams{
					TenantID: tenantID, AppointmentID: a.ID, Kind: string(kind), StartsAt: a.StartsAt, State: state,
				})
				if err != nil {
					return err
				}
				made += n
			}
		}
		waiting, err := q.ListQueuedReminders(ctx)
		if err != nil {
			return err
		}
		for i := range waiting {
			if err := enq.Enqueue(ctx, SendAppointmentEmailArgs{
				TenantID: tenantID, AppointmentID: waiting[i].AppointmentID, Mail: Kind(waiting[i].Kind),
				StartsAt: waiting[i].StartsAt.UTC(), // the same text on every server: the arguments are what is unique
			}, nil); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return wrap("queue reminders", err)
	}
	if made > 0 {
		slog.InfoContext(ctx, "reminders made", "tenant_id", tenantID, "reminders", made)
	}
	return nil
}

// reminderMail is what to do about a reminder whose mail is due: send msg, wait, or settle it as
// state. The zero value is nothing.
type reminderMail struct {
	id     uuid.UUID     // of the reminder; nil when there is nothing to do
	state  string        // "" while it still waits for its mail
	lapsed bool          // it is skipped for no reason but the time
	wait   time.Duration // until the morning
	msg    mailer.Message
	link   []byte
}

// sendReminder mails one reminder, on the last of the job's tries if last. What the mail service
// refuses, or fails to take until the last try, becomes a card for staff, so that a client is
// not left without word and nobody the wiser. After an unclear failure they may get it twice.
//
// The link follows the rules of sendEmail, and so does a rate limit.
func (s *Service) sendReminder(ctx context.Context, a SendAppointmentEmailArgs, last bool) error {
	log := slog.With("tenant_id", a.TenantID, "appointment_id", a.AppointmentID, "kind", a.Mail)
	r, err := s.prepareReminder(ctx, a)
	switch {
	case err != nil:
		if last && r.id != uuid.Nil {
			s.settleReminder(ctx, a.TenantID, r.id, reminderToSend)
		}
		return wrap("prepare reminder", err)
	case r.state != "":
		if r.lapsed { // the client was to hear from the studio, and did not
			log.WarnContext(ctx, "reminder lapsed")
		} else {
			log.InfoContext(ctx, "reminder not mailed", "state", r.state)
		}
		s.settleReminder(ctx, a.TenantID, r.id, r.state)
		return nil
	case r.wait > 0:
		return river.JobSnooze(r.wait)
	case r.id == uuid.Nil:
		log.InfoContext(ctx, "reminder not needed")
		return nil
	}
	err = s.mail.Send(ctx, r.msg)
	if err == nil {
		s.settleReminder(ctx, a.TenantID, r.id, reminderSent)
		return nil
	}
	refused := mailer.Refused(err)
	if refused {
		s.forgetLink(ctx, a.TenantID, r.link)
	}
	if wait, limited := mailer.RetryAfter(err); limited {
		log.WarnContext(ctx, "reminder rate limited", "retry_after", wait)
		return river.JobSnooze(wait)
	}
	log.ErrorContext(ctx, "reminder send failed", "err", err)
	if refused || last {
		s.settleReminder(ctx, a.TenantID, r.id, reminderToSend)
	}
	if refused {
		return nil
	}
	return fmt.Errorf("agenda: send reminder: %w", err)
}

// prepareReminder is the transaction before the send. It looks at the reminder first: one that
// is not queued any more, or went with its session, is nothing to do.
func (s *Service) prepareReminder(ctx context.Context, a SendAppointmentEmailArgs) (out reminderMail, err error) {
	err = s.db.WithTenant(ctx, rls.System(a.TenantID), func(q *sqlc.Queries) error {
		r, err := q.GetSessionReminder(ctx, sqlc.GetSessionReminderParams{AppointmentID: a.AppointmentID, Kind: string(a.Mail), StartsAt: a.StartsAt})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && r.State != reminderQueued) {
			return nil
		}
		if err != nil {
			return err
		}
		row, err := q.GetAppointmentView(ctx, a.AppointmentID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // erased since
		}
		if err != nil {
			return err
		}
		out.id = r.ID
		policies, err := policiesIn(ctx, q)
		if err != nil {
			return err
		}
		now := s.now()
		if !a.Mail.worthSending(&row.Appointment, a.StartsAt, policies.Aftercare, now) {
			out.state = reminderSkipped
			// The rule has no lower bound, so what it says of the earliest time leaves the time out.
			out.lapsed = a.Mail.worthSending(&row.Appointment, a.StartsAt, policies.Aftercare, time.Time{})
			return nil
		}
		to := clientEmail(&row)
		if to == "" {
			out.state = reminderToSend
			return nil
		}
		loc, err := studioZone(ctx, q, a.TenantID)
		if err != nil {
			return err
		}
		if !daytime(now, loc) {
			out.wait = nextMorning(now, loc).Sub(now)
			return nil
		}
		out.msg, out.link, err = s.clientMessage(ctx, q, &row, a.Mail)
		out.msg.To = to
		return err
	})
	return out, err
}

// settleReminder stores what became of a reminder's mail, on a context detached from the job's,
// so that a send that took all its time is noted too. One that is no longer queued stays as it
// is. One lost connection must not mail the client again, so it is tried a few times. After that
// a failure is only logged: the mail may be out, and an error would send it again now. The next
// tick finds the reminder still queued.
func (s *Service) settleReminder(ctx context.Context, tenantID, id uuid.UUID, state string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
	defer cancel()
	for try := 1; ; try++ {
		err := s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
			return q.SettleReminder(ctx, sqlc.SettleReminderParams{ID: id, State: state})
		})
		if err == nil {
			return
		}
		if try == settleTries || ctx.Err() != nil {
			slog.ErrorContext(ctx, "state of a reminder not stored", "tenant_id", tenantID, "reminder_id", id, "state", state, "err", err)
			return
		}
		select {
		case <-time.After(settlePause):
		case <-ctx.Done():
		}
	}
}

// Reminder is a reminder for staff to send by hand, and its session.
type Reminder struct {
	ID            uuid.UUID
	Kind          Kind
	AppointmentID uuid.UUID
	ArtistID      uuid.UUID
	ClientName    string
	Phone         string // "" when neither the session nor its client has one
	Instagram     string // the handle, likewise
	ServiceName   string
	StartsAt      time.Time
	EndsAt        time.Time
}

// ReminderQueue is the first maxReminderQueue of a studio's reminders to send by hand.
type ReminderQueue struct {
	TimeZone  string
	Reminders []Reminder
}

// ReminderQueue returns what staff have to send by hand, the first session first.
func (s *Service) ReminderQueue(ctx context.Context, p tenancy.Principal) (ReminderQueue, error) {
	var out ReminderQueue
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var err error
		if out.TimeZone, err = q.GetTenantTimeZone(ctx, p.TenantID); err != nil {
			return err
		}
		rows, err := q.ListReminderQueue(ctx, sqlc.ListReminderQueueParams{Now: s.now(), MaxRows: maxReminderQueue})
		for i := range rows {
			r, a := &rows[i], &rows[i].Appointment
			out.Reminders = append(out.Reminders, Reminder{
				ID: r.ID, Kind: Kind(r.Kind), AppointmentID: a.ID, ArtistID: a.ArtistUserID, ServiceName: a.ServiceName, StartsAt: a.StartsAt, EndsAt: a.EndsAt,
				// As the agenda names them, and the phone the link is made with (clientPhone).
				ClientName: firstSet(r.ClientName, a.Name), Phone: firstSet(a.PhoneE164, r.ClientPhoneE164),
				Instagram: firstSet(a.InstagramHandle, r.ClientInstagramHandle),
			})
		}
		return err
	})
	if err != nil {
		return ReminderQueue{}, wrap("reminder queue", err)
	}
	return out, nil
}

// remindersToSend is how long the queue is, without its bound.
func remindersToSend(ctx context.Context, q *sqlc.Queries, now time.Time) (int, error) {
	rows, err := q.ListReminderQueue(ctx, sqlc.ListReminderQueueParams{Now: now, MaxRows: 1})
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	return int(rows[0].Total), nil
}

// OpenReminder returns the text of a reminder for staff to send by hand, with a private link
// minted for it, as OpenMessage does. ErrInvalidTransition when it is not in the queue any more.
func (s *Service) OpenReminder(ctx context.Context, p tenancy.Principal, id uuid.UUID) (OpenedMessage, error) {
	var out OpenedMessage
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		r, err := q.GetReminder(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrReminderNotFound
		}
		if err != nil {
			return err
		}
		row, err := s.cardSession(ctx, q, &r)
		if err != nil {
			return err
		}
		out, err = s.openIn(ctx, q, &row, Kind(r.Kind))
		return err
	})
	if err != nil {
		return OpenedMessage{}, wrap("open reminder", err)
	}
	return out, nil
}

// MarkReminder takes a reminder out of the queue, as done, when staff sent it, or as skipped. One
// that has that state already stays as it is. ErrInvalidTransition when it is not in the queue
// any more.
func (s *Service) MarkReminder(ctx context.Context, p tenancy.Principal, id uuid.UUID, state string) error {
	return wrap("mark reminder", s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		r, err := q.LockReminder(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrReminderNotFound
		}
		if err != nil || r.State == state {
			return err
		}
		if _, err := s.cardSession(ctx, q, &r); err != nil {
			return err
		}
		return q.MarkReminder(ctx, sqlc.MarkReminderParams{ID: id, State: state})
	}))
}

// cardSession is the session of a reminder that is in the queue, by the rule of
// ListReminderQueue; ErrInvalidTransition of one that is not.
func (s *Service) cardSession(ctx context.Context, q *sqlc.Queries, r *sqlc.AppointmentReminder) (sqlc.GetAppointmentViewRow, error) {
	if r.State != reminderToSend {
		return sqlc.GetAppointmentViewRow{}, ErrInvalidTransition
	}
	row, err := q.GetAppointmentView(ctx, r.AppointmentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, ErrReminderNotFound // erased since
	}
	if err != nil {
		return row, err
	}
	policies, err := policiesIn(ctx, q)
	if err == nil && !Kind(r.Kind).worthSending(&row.Appointment, r.StartsAt, policies.Aftercare, s.now()) {
		err = ErrInvalidTransition
	}
	return row, err
}
