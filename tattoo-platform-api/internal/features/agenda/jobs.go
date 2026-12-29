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
	"github.com/riverqueue/river/rivertype"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/jobs"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
)

const (
	// forgetLinkTimeout bounds deleting the link of a mail that was refused.
	forgetLinkTimeout = 5 * time.Second
	// tickEvery is how often old requests are looked for when nobody books.
	tickEvery = 15 * time.Minute
	// The nightly purge of old requests runs at 04:30 UTC, after the other sweeps.
	purgeHour, purgeMinute = 4, 30
	// requestsKept is how long after its session's end a request that never became a client's
	// is kept: as long as its links open.
	requestsKept = linkLife
)

// SendAppointmentEmailArgs mails one message about a session. It holds ids, a kind and a
// number: the job reads everything else from the row, and mints the link. Mail is "kind" in
// the stored arguments; a field cannot share the name of River's Kind.
type SendAppointmentEmailArgs struct {
	TenantID      uuid.UUID `json:"tenant_id"`
	AppointmentID uuid.UUID `json:"appointment_id"`
	Mail          Kind      `json:"kind"`
	// Revision is the session's when the mail was queued. A mail to the client is sent only
	// while it is the last one queued (appointments.client_mail_revision, ruling R39).
	Revision int `json:"revision"`
	// StartsAt is the session's start a reminder was made for, in UTC, and the zero time of any
	// other mail. A reminder has no revision: it is about the session's time, not a change.
	StartsAt time.Time `json:"starts_at,omitzero"`
}

// Kind implements river.JobArgs.
func (SendAppointmentEmailArgs) Kind() string { return "send_appointment_email" }

// InsertOpts implements river.JobArgsWithInsertOpts.
//
// A reminder has one mail waiting, running or to be tried again: every tick queues it as long as
// it was not sent (queueReminders). One that ended does not count.
func (a SendAppointmentEmailArgs) InsertOpts() river.InsertOpts {
	opts := river.InsertOpts{Queue: jobs.QueueEmail, MaxAttempts: a.Mail.attempts()}
	if a.Mail.reminds() {
		opts.UniqueOpts = river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning, rivertype.JobStateScheduled,
			rivertype.JobStateRetryable,
		}}
	}
	return opts
}

// AgendaTickAllArgs is the quarter-hourly tick. It only fans out: one AgendaTick per studio.
type AgendaTickAllArgs struct{}

// Kind implements river.JobArgs.
func (AgendaTickAllArgs) Kind() string { return "agenda_tick_all" }

// AgendaTickArgs does what time asks of one studio's agenda: it ends the requests that nobody
// answered, makes a card of those whose client no mail can tell, and queues the reminders that are due.
type AgendaTickArgs struct {
	TenantID uuid.UUID `json:"tenant_id"`
}

// Kind implements river.JobArgs.
func (AgendaTickArgs) Kind() string { return "agenda_tick" }

// InsertOpts keeps one tick per studio waiting or running. One that is done does not count, or
// it would hold off the next for as long as River keeps it. A tick that fails is not retried:
// the next one does its work.
func (AgendaTickArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 1, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning, rivertype.JobStateScheduled,
	}}}
}

// PurgeAllRequestsArgs is the nightly purge. It only fans out: one PurgeRequests per studio.
type PurgeAllRequestsArgs struct{}

// Kind implements river.JobArgs.
func (PurgeAllRequestsArgs) Kind() string { return "purge_requests_all_tenants" }

// PurgeRequestsArgs deletes one studio's old requests that never became a client's.
type PurgeRequestsArgs struct {
	TenantID uuid.UUID `json:"tenant_id"`
}

// Kind implements river.JobArgs.
func (PurgeRequestsArgs) Kind() string { return "purge_requests" }

// AddWorkers registers the agenda's workers.
func (s *Service) AddWorkers(w *river.Workers) {
	river.AddWorker(w, &sendEmailWorker{svc: s})
	river.AddWorker(w, &tickAllWorker{svc: s})
	river.AddWorker(w, &tickWorker{svc: s})
	river.AddWorker(w, &purgeAllWorker{svc: s})
	river.AddWorker(w, &purgeWorker{svc: s})
}

// PeriodicJobs are the agenda's scheduled jobs: the tick, every 15 minutes, and the purge of
// old requests, daily at 04:30 UTC.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(tickEvery), func() (river.JobArgs, *river.InsertOpts) {
			return AgendaTickAllArgs{}, nil
		}, nil),
		river.NewPeriodicJob(jobs.DailyAtTime(purgeHour, purgeMinute, time.UTC), func() (river.JobArgs, *river.InsertOpts) {
			return PurgeAllRequestsArgs{}, nil
		}, nil),
	}
}

type sendEmailWorker struct {
	river.WorkerDefaults[SendAppointmentEmailArgs]
	svc *Service
}

func (w *sendEmailWorker) Work(ctx context.Context, job *river.Job[SendAppointmentEmailArgs]) error {
	if job.Args.Mail.reminds() {
		return w.svc.sendReminder(ctx, job.Args, job.Attempt >= job.MaxAttempts)
	}
	return w.svc.sendEmail(ctx, job.Args)
}

type tickAllWorker struct {
	river.WorkerDefaults[AgendaTickAllArgs]
	svc *Service
}

func (w *tickAllWorker) Work(ctx context.Context, _ *river.Job[AgendaTickAllArgs]) error {
	return w.svc.eachStudio(ctx, "tick", func(id uuid.UUID) river.JobArgs { return AgendaTickArgs{TenantID: id} })
}

type tickWorker struct {
	river.WorkerDefaults[AgendaTickArgs]
	svc *Service
}

func (w *tickWorker) Work(ctx context.Context, job *river.Job[AgendaTickArgs]) error {
	// Each is a transaction of its own, and one that fails does not stop the others.
	expired := w.svc.expireDue(ctx, job.Args.TenantID)
	cards := w.svc.queueExpiredCards(ctx, job.Args.TenantID)
	return wrap("tick", errors.Join(expired, cards, w.svc.queueReminders(ctx, job.Args.TenantID)))
}

type purgeAllWorker struct {
	river.WorkerDefaults[PurgeAllRequestsArgs]
	svc *Service
}

func (w *purgeAllWorker) Work(ctx context.Context, _ *river.Job[PurgeAllRequestsArgs]) error {
	return w.svc.eachStudio(ctx, "purge requests", func(id uuid.UUID) river.JobArgs { return PurgeRequestsArgs{TenantID: id} })
}

type purgeWorker struct {
	river.WorkerDefaults[PurgeRequestsArgs]
	svc *Service
}

func (w *purgeWorker) Work(ctx context.Context, job *river.Job[PurgeRequestsArgs]) error {
	return w.svc.purgeRequests(ctx, job.Args.TenantID)
}

// eachStudio enqueues one job for every studio.
func (s *Service) eachStudio(ctx context.Context, name string, args func(tenantID uuid.UUID) river.JobArgs) error {
	n := 0
	err := s.db.GlobalJobs(ctx, func(q *sqlc.Queries, enq rls.Enqueuer) error {
		ids, err := q.ListTenantIDs(ctx)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := enq.Enqueue(ctx, args(id), nil); err != nil {
				return err
			}
		}
		n = len(ids)
		return nil
	})
	if err != nil {
		return wrap(name+" all studios", err)
	}
	slog.DebugContext(ctx, "agenda jobs enqueued", "job", name, "tenants", n)
	return nil
}

// purgeRequests deletes the studio's requests that never became a client's, requestsKept after
// their session would have ended, and their links with them. They hold the name and contacts
// of someone the studio has no other record of, whom nobody could ask it to forget.
func (s *Service) purgeRequests(ctx context.Context, tenantID uuid.UUID) error {
	var n int64
	err := s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		var err error
		n, err = q.PurgeRequests(ctx, s.now().Add(-requestsKept))
		return err
	})
	if err != nil {
		return wrap("purge requests", err)
	}
	if n > 0 {
		slog.InfoContext(ctx, "old booking requests purged", "tenant_id", tenantID, "requests", n)
	}
	return nil
}

// sendEmail writes and sends one message about a session: the client's to one address, the
// studio's to the artist or the owners. One that is not needed any more (prepareEmail), or that
// has nobody to go to, sends nothing and succeeds. A reminder has sendReminder.
//
// The client's private link is stored before the send, so it works the moment the mail
// arrives, and deleted when the mail is refused. When nobody can tell whether it went out, the
// link stays (ruling R42): the client may have it. Every try mints its own. A rate limit
// snoozes the job instead of failing it, which spends no attempt. Owners already reached when
// a send fails are mailed again, as the intake's are.
func (s *Service) sendEmail(ctx context.Context, a SendAppointmentEmailArgs) error {
	log := slog.With("tenant_id", a.TenantID, "appointment_id", a.AppointmentID, "kind", a.Mail)
	msgs, link, err := s.prepareEmail(ctx, a)
	if err != nil {
		return wrap("prepare email", err)
	}
	if len(msgs) == 0 {
		log.InfoContext(ctx, "appointment email not needed")
		return nil
	}
	for i := range msgs {
		if err := s.mail.Send(ctx, msgs[i]); err != nil {
			if link != nil && mailer.Refused(err) {
				s.forgetLink(ctx, a.TenantID, link)
			}
			if wait, limited := mailer.RetryAfter(err); limited {
				log.WarnContext(ctx, "appointment email rate limited", "retry_after", wait)
				return river.JobSnooze(wait)
			}
			log.ErrorContext(ctx, "appointment email send failed", "err", err)
			return fmt.Errorf("agenda: send appointment email: %w", err)
		}
	}
	return nil
}

// prepareEmail is the transaction before the send: the mails to send, with the session as it is
// now, and the hash of the client's new link, if any. There are none when nobody has an address,
// the session is no longer what the mail says, or has started, or a later mail to its client was
// queued. A change that queued none, which staff made quietly, stops nothing (ruling R39).
func (s *Service) prepareEmail(ctx context.Context, a SendAppointmentEmailArgs) (msgs []mailer.Message, link []byte, err error) {
	err = s.db.WithTenant(ctx, rls.System(a.TenantID), func(q *sqlc.Queries) error {
		row, err := q.GetAppointmentView(ctx, a.AppointmentID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // erased with its client, or purged
		}
		if err != nil {
			return err
		}
		now := s.now()
		if !a.Mail.fits(&row.Appointment, now) || a.Mail.late(&row.Appointment, now) {
			return nil
		}
		if a.Mail.toStudio() {
			msgs, err = s.studioMessages(ctx, q, &row, a.Mail)
			return err
		}
		last := row.Appointment.ClientMailRevision
		to := clientEmail(&row)
		if last == nil || int(*last) != a.Revision || to == "" {
			return nil
		}
		var m mailer.Message
		if m, link, err = s.clientMessage(ctx, q, &row, a.Mail); err != nil {
			return err
		}
		m.To = to
		msgs = []mailer.Message{m}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return msgs, link, nil
}

// forgetLink deletes the link stored under hash, on a context detached from the job's, so a
// send that timed out still cleans up.
func (s *Service) forgetLink(ctx context.Context, tenantID uuid.UUID, hash []byte) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), forgetLinkTimeout)
	defer cancel()
	if err := s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error { return q.DeleteAppointmentLink(ctx, hash) }); err != nil {
		slog.ErrorContext(ctx, "link of a refused appointment email not deleted", "tenant_id", tenantID, "err", err)
	}
}
