// Package jobs runs River, the job queue, on the application's Postgres.
//
// The API process enqueues through an insert-only client (NewInserter), handed to
// rls.Runner.WithJobs so a job is written in the same transaction as the change that
// causes it. The worker (Start) runs in the same process when RUN_JOBS is true, on the
// runtime pool, as app_runtime. River's tables are global: they have no tenant_id and no
// RLS. A per-tenant job carries its tenant id in its arguments and its worker opens
// rls.System(tenantID) itself.
package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
)

// Queues. A queue's MaxWorkers (in Queues) is how many of its jobs run at once, not a
// rate. Both mail queues share one Resend account and its per-second limit (10 requests a
// second per team by default, whatever the API key). Campaign mail runs one at a time and
// waits CAMPAIGN_EMAIL_INTERVAL between two emails (campaigns.Config.EmailInterval), which
// leaves the rest of the limit to sign-in links; those keep two workers of their own, so
// they never wait behind a campaign. New-lead mail shares the campaigns' queue and is not
// paced. The pace is per process, so Resend's 429 stays the backstop: it makes a mail job
// snooze for Retry-After, spending no attempt (mailer.RetryAfter).
const (
	QueueDefault = river.QueueDefault
	// QueueEmail is for studio mail: campaigns, other bulk sends and new-lead mail.
	QueueEmail = "email"
	// QueueAuthEmail is for sign-in links alone, so a large campaign never holds one up.
	QueueAuthEmail = "auth_email"
	// QueueMedia is for image variants. One at a time: a large photo's decode takes up to
	// media.MaxDecodeBytes, and two at once would pass the pod's memory limit.
	QueueMedia = "media"
	// QueueIntegrations is for the jobs that call a connected vendor, such as Google
	// Calendar. One at a time, so two jobs of this process never refresh one token at once.
	// During a rollout two pods can, and a request can beside a job, so whoever saves a
	// refreshed token must still check that it replaces the one it came from.
	QueueIntegrations = "integrations"
)

// discardedJobRetention bounds how long a job that ran out of attempts is kept. Job
// arguments hold email addresses, so a failed job is kept a day, as a completed one is
// (River's default), not River's default week.
const discardedJobRetention = 24 * time.Hour

// Queues is the queue configuration every working client uses: the server's (Start)
// and the tests' (jobstest). A job on a queue missing here would never be worked.
func Queues() map[string]river.QueueConfig {
	return map[string]river.QueueConfig{
		QueueDefault:      {MaxWorkers: 10},
		QueueEmail:        {MaxWorkers: 1},
		QueueAuthEmail:    {MaxWorkers: 2},
		QueueMedia:        {MaxWorkers: 1},
		QueueIntegrations: {MaxWorkers: 1},
	}
}

// NewInserter returns an insert-only client on pool: it has no queues and is never
// started. Pass it to rls.Runner.WithJobs.
func NewInserter(pool *pgxpool.Pool) (*river.Client[pgx.Tx], error) {
	c, err := river.NewClient(riverpgxv5.New(pool), &river.Config{Logger: slog.Default()})
	if err != nil {
		return nil, fmt.Errorf("jobs: new inserter: %w", err)
	}
	return c, nil
}

// Start starts a client that works jobs from every queue in Queues with workers, and
// enqueues periodic on their schedules (only the elected leader does, so several
// processes do not each enqueue them). It runs until stop is called; cancelling ctx does
// not stop it, so the caller decides when, after the HTTP server has drained. stop
// waits for running jobs to finish, or for its own context to end. It adds the check of the
// queues (watch.go) to workers, so each call needs its own.
func Start(ctx context.Context, pool *pgxpool.Pool, workers *river.Workers, periodic []*river.PeriodicJob) (stop func(context.Context) error, err error) {
	if err := river.AddWorkerSafely(workers, &checkQueuesWorker{pool: pool}); err != nil {
		return nil, fmt.Errorf("jobs: check queues: %w", err)
	}
	c, err := river.NewClient(riverpgxv5.New(pool), clientConfig(workers, append(slices.Clone(periodic), checkQueues())))
	if err != nil {
		return nil, fmt.Errorf("jobs: new client: %w", err)
	}
	if err := c.Start(context.WithoutCancel(ctx)); err != nil {
		return nil, fmt.Errorf("jobs: start: %w", err)
	}
	return c.Stop, nil
}

// clientConfig is the working client's configuration.
//
// River's reindexer is off (a non-nil, empty ReindexerIndexNames): it runs REINDEX on
// river_job's indexes, which only their owner, app_owner, may do, so as app_runtime it
// would fail every night and log an error per index. Retention keeps river_job small
// instead: finished jobs are deleted after 24 hours and autovacuum reuses the space.
func clientConfig(workers *river.Workers, periodic []*river.PeriodicJob) *river.Config {
	return &river.Config{
		Queues:                      Queues(),
		Workers:                     workers,
		PeriodicJobs:                periodic,
		DiscardedJobRetentionPeriod: discardedJobRetention,
		ReindexerIndexNames:         []string{},
		Logger:                      slog.Default(),
		ErrorHandler:                failures{},
	}
}

// DailyAt is a periodic schedule that fires once a day at hour:00 on loc's wall clock,
// so across a DST change the gap is 23 or 25 hours. hour is 0 to 23.
func DailyAt(hour int, loc *time.Location) river.PeriodicSchedule {
	return DailyAtTime(hour, 0, loc)
}

// DailyAtTime is DailyAt at hour:minute. minute is 0 to 59.
func DailyAtTime(hour, minute int, loc *time.Location) river.PeriodicSchedule {
	if hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		panic(fmt.Sprintf("jobs: DailyAtTime %d:%d out of range", hour, minute))
	}
	return dailyAt{hour: hour, minute: minute, loc: loc}
}

type dailyAt struct {
	hour, minute int
	loc          *time.Location
}

// Next is the first hour:minute in loc strictly after t.
func (d dailyAt) Next(t time.Time) time.Time {
	l := t.In(d.loc)
	next := time.Date(l.Year(), l.Month(), l.Day(), d.hour, d.minute, 0, 0, d.loc)
	if !next.After(t) {
		next = time.Date(l.Year(), l.Month(), l.Day()+1, d.hour, d.minute, 0, 0, d.loc)
	}
	return next
}
