package calendars

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/jobs"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/vendorapi"
)

const (
	// priorityLater is River's priority of the work that can wait: reading busy times every
	// quarter of an hour, and writing a whole agenda again. A session just changed, and what the
	// artist does, go first (ruling R83), at River's default, 1.
	priorityLater = 2
	// readEvery is how often the busy times are read.
	readEvery = 15 * time.Minute
	// refusedRetry is the wait after the vendor refused a token it had just renewed.
	refusedRetry = 15 * time.Minute
	// mailAttempts is how many times River tries the mail that asks to connect again: about 6
	// minutes, as the studio's other mails. The console says the same.
	mailAttempts = 5
)

// SyncEventArgs makes a session's event match the session as it is when the job runs, whatever
// queued it.
type SyncEventArgs struct {
	TenantID      uuid.UUID `json:"tenant_id"`
	AppointmentID uuid.UUID `json:"appointment_id"`
}

// Kind implements river.JobArgs.
func (SyncEventArgs) Kind() string { return "sync_calendar_event" }

// InsertOpts implements river.JobArgsWithInsertOpts. It is not unique: a job that is running may
// have read the session already, so it cannot stand for a change made since.
func (SyncEventArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueIntegrations}
}

// RemoveEventArgs takes a session's event out of a connection's calendar when the session is not
// there any more to say so: its client was erased. The event's id comes from the session's.
type RemoveEventArgs struct {
	TenantID      uuid.UUID `json:"tenant_id"`
	ConnectionID  uuid.UUID `json:"connection_id"`
	AppointmentID uuid.UUID `json:"appointment_id"`
}

// Kind implements river.JobArgs.
func (RemoveEventArgs) Kind() string { return "remove_calendar_event" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (RemoveEventArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueIntegrations}
}

// CatchUpArgs makes the app's calendar if a connection has none, and queues every session that
// belongs in it (ruling R57). Not unique, as SyncEventArgs, but for the round's (onceUntilDone).
type CatchUpArgs struct {
	TenantID     uuid.UUID `json:"tenant_id"`
	ConnectionID uuid.UUID `json:"connection_id"`
}

// Kind implements river.JobArgs.
func (CatchUpArgs) Kind() string { return "calendar_catch_up" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (CatchUpArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueIntegrations}
}

// ReadBusyAllArgs is the quarter-hourly reading of busy times. It only fans out: one
// ReadBusyStudio per studio.
type ReadBusyAllArgs struct{}

// Kind implements river.JobArgs.
func (ReadBusyAllArgs) Kind() string { return "read_busy_all" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (ReadBusyAllArgs) InsertOpts() river.InsertOpts { return onceWaiting() }

// ReadBusyStudioArgs fans out one ReadBusy per active connection of a studio.
type ReadBusyStudioArgs struct {
	TenantID uuid.UUID `json:"tenant_id"`
}

// Kind implements river.JobArgs.
func (ReadBusyStudioArgs) Kind() string { return "read_busy_studio" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (ReadBusyStudioArgs) InsertOpts() river.InsertOpts { return onceWaiting() }

// ReadBusyArgs reads when the chosen calendars of a connection are busy. On its own it is not
// unique, as SyncEventArgs: a new choice must be read though an older reading is under way. The
// quarter-hourly ones are (onceWaiting).
type ReadBusyArgs struct {
	TenantID     uuid.UUID `json:"tenant_id"`
	ConnectionID uuid.UUID `json:"connection_id"`
}

// Kind implements river.JobArgs.
func (ReadBusyArgs) Kind() string { return "read_busy" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (ReadBusyArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueIntegrations}
}

// ReconnectMailArgs mails the artist whose connection broke.
type ReconnectMailArgs struct {
	TenantID     uuid.UUID `json:"tenant_id"`
	ConnectionID uuid.UUID `json:"connection_id"`
}

// Kind implements river.JobArgs.
func (ReconnectMailArgs) Kind() string { return "send_calendar_reconnect" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (ReconnectMailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueEmail, MaxAttempts: mailAttempts}
}

// onceWaiting keeps one job of the quarter-hourly reading waiting or running, for the same
// arguments. One that is done does not count, or it would hold off the next for as long as River
// keeps it. One that fails is not retried: the next does its work.
func onceWaiting() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 1, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning, rivertype.JobStateScheduled,
	}}}
}

// onceUntilDone keeps one of the round's catch-ups until it is done or given up. It is tried
// again when it fails, so one that waits for that counts too, or every round would add another.
// One that an artist's sign-in queued is no part of this, and is never held up by it.
func onceUntilDone() *river.InsertOpts {
	return &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning, rivertype.JobStateScheduled, rivertype.JobStateRetryable,
	}}}
}

// AddWorkers registers the calendars' workers.
func (s *Service) AddWorkers(w *river.Workers) {
	river.AddWorker(w, &syncEventWorker{svc: s})
	river.AddWorker(w, &removeEventWorker{svc: s})
	river.AddWorker(w, &catchUpWorker{svc: s})
	river.AddWorker(w, &readBusyAllWorker{svc: s})
	river.AddWorker(w, &readBusyStudioWorker{svc: s})
	river.AddWorker(w, &readBusyWorker{svc: s})
	river.AddWorker(w, &reconnectMailWorker{svc: s})
}

// PeriodicJobs are the calendars' scheduled jobs: the reading of busy times, every 15 minutes.
// With a key they run even when no studio can have a calendar, for the sake of one that had
// (ruling R91). Without one the calendars are off altogether.
func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	if s.cfg.Box == nil {
		return nil
	}
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(readEvery), func() (river.JobArgs, *river.InsertOpts) {
			return ReadBusyAllArgs{}, nil
		}, nil),
	}
}

type syncEventWorker struct {
	river.WorkerDefaults[SyncEventArgs]
	svc *Service
}

func (w *syncEventWorker) Work(ctx context.Context, job *river.Job[SyncEventArgs]) error {
	log := slog.With("job", job.Kind, "tenant_id", job.Args.TenantID, "appointment_id", job.Args.AppointmentID)
	return outcome(ctx, log, w.svc.syncEvent(ctx, job.Args)...)
}

type removeEventWorker struct {
	river.WorkerDefaults[RemoveEventArgs]
	svc *Service
}

func (w *removeEventWorker) Work(ctx context.Context, job *river.Job[RemoveEventArgs]) error {
	log := slog.With("job", job.Kind, "tenant_id", job.Args.TenantID, "connection_id", job.Args.ConnectionID, "appointment_id", job.Args.AppointmentID)
	err := w.svc.removeEvent(ctx, job.Args)
	if err != nil && idle(err) == nil {
		// Nothing asks for it again, so the artist has to delete it by hand.
		log.WarnContext(ctx, "calendar event left", "err", err)
	}
	return outcome(ctx, log, err)
}

type catchUpWorker struct {
	river.WorkerDefaults[CatchUpArgs]
	svc *Service
}

// Work queues the sessions and finds out whose account it is, neither held up by the other. The
// first is a step of its own, done once: a list that keeps failing is tried again without every
// session being written again each time.
func (w *catchUpWorker) Work(ctx context.Context, job *river.Job[CatchUpArgs]) error {
	var sessions error
	river.ResumableStep(ctx, "sessions", nil, func(ctx context.Context) error {
		sessions = w.svc.catchUp(ctx, job.Args)
		return idle(sessions)
	})
	account := w.svc.learnAccount(ctx, job.Args)
	log := slog.With("job", job.Kind, "tenant_id", job.Args.TenantID, "connection_id", job.Args.ConnectionID)
	return outcome(ctx, log, sessions, account)
}

type readBusyAllWorker struct {
	river.WorkerDefaults[ReadBusyAllArgs]
	svc *Service
}

func (w *readBusyAllWorker) Work(ctx context.Context, _ *river.Job[ReadBusyAllArgs]) error {
	return wrap("read busy times of all studios", w.svc.eachStudio(ctx))
}

type readBusyStudioWorker struct {
	river.WorkerDefaults[ReadBusyStudioArgs]
	svc *Service
}

func (w *readBusyStudioWorker) Work(ctx context.Context, job *river.Job[ReadBusyStudioArgs]) error {
	return wrap("read busy times of a studio", w.svc.eachConnection(ctx, job.Args.TenantID))
}

type readBusyWorker struct {
	river.WorkerDefaults[ReadBusyArgs]
	svc *Service
}

func (w *readBusyWorker) Work(ctx context.Context, job *river.Job[ReadBusyArgs]) error {
	log := slog.With("job", job.Kind, "tenant_id", job.Args.TenantID, "connection_id", job.Args.ConnectionID)
	return outcome(ctx, log, w.svc.readBusy(ctx, job.Args))
}

type reconnectMailWorker struct {
	river.WorkerDefaults[ReconnectMailArgs]
	svc *Service
}

func (w *reconnectMailWorker) Work(ctx context.Context, job *river.Job[ReconnectMailArgs]) error {
	return w.svc.sendReconnect(ctx, job.Args)
}

// idle is err without the answers that leave a job with nothing to do: the studio has no
// calendar, or the connection is gone or broken. One that is connected again queues it all anew.
func idle(err error) error {
	if errors.Is(err, ErrOff) || errors.Is(err, ErrNotConnected) || errors.Is(err, ErrNeedsReauth) {
		return nil
	}
	return err
}

// outcome is what River does after a job whose parts came to errs. A failure of our own is
// returned, so that River tries again and counts it. A vendor that asks for time gets it, which
// spends no attempt. A refusal for good ends the job. The whole job runs again, and the parts that
// went well find nothing to do.
func outcome(ctx context.Context, log *slog.Logger, errs ...error) error {
	var (
		failed  []error
		refused error
		later   *vendorapi.RetryAfterError
	)
	for _, err := range errs {
		var (
			wait      *vendorapi.RetryAfterError
			permanent *vendorapi.PermanentError
		)
		switch err = idle(err); {
		case err == nil:
		case errors.Is(err, ErrTokenExpired): // refused right after it was renewed
			later = longer(later, &vendorapi.RetryAfterError{After: refusedRetry})
		case errors.As(err, &wait):
			later = longer(later, wait)
		case errors.As(err, &permanent):
			log.WarnContext(ctx, "calendar job refused", "code", permanent.Code)
			refused = err
		default:
			failed = append(failed, err)
		}
	}
	switch {
	case failed != nil:
		return errors.Join(failed...)
	case later != nil:
		log.InfoContext(ctx, "calendar job put off", "retry_after", later.After)
		return river.JobSnooze(later.After)
	case refused != nil:
		return river.JobCancel(refused)
	}
	return nil
}

func longer(a, b *vendorapi.RetryAfterError) *vendorapi.RetryAfterError {
	if a != nil && a.After > b.After {
		return a
	}
	return b
}

// eachStudio queues the reading of busy times for every studio.
func (s *Service) eachStudio(ctx context.Context) error {
	return s.db.GlobalJobs(ctx, func(q *sqlc.Queries, enq rls.Enqueuer) error {
		ids, err := q.ListTenantIDs(ctx)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := enq.Enqueue(ctx, ReadBusyStudioArgs{TenantID: id}, nil); err != nil {
				return err
			}
		}
		return nil
	})
}

// eachConnection queues the reading of busy times for a studio's active connections, and the
// catch-up of those that could have the app's calendar by now and do not (ruling R76). For a studio
// that was switched off it only empties what was read before.
func (s *Service) eachConnection(ctx context.Context, tenantID uuid.UUID) error {
	return s.db.WithTenantJobs(ctx, rls.System(tenantID), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		cal, err := s.calendarOf(ctx, q, tenantID)
		if err != nil {
			return err
		}
		if cal == nil {
			return forgetReadings(ctx, q)
		}
		active, err := q.ListActiveCalendarConnections(ctx)
		if err != nil {
			return err
		}
		once := onceWaiting()
		once.Priority = priorityLater
		for i := range active {
			if err := enq.Enqueue(ctx, ReadBusyArgs{TenantID: tenantID, ConnectionID: active[i].ID}, &once); err != nil {
				return err
			}
			if c := &active[i]; c.AppCalendarID != nil || !(Token{Scopes: c.Scopes}).CanWrite() || calendarWait(c, s.now()) != "" {
				continue
			}
			if err := enq.Enqueue(ctx, CatchUpArgs{TenantID: tenantID, ConnectionID: active[i].ID}, onceUntilDone()); err != nil {
				return err
			}
		}
		return nil
	})
}
