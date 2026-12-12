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
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
)

// Queues. Each mail queue works two jobs at a time, Resend's default rate of 2 per second.
const (
	QueueDefault = river.QueueDefault
	// QueueEmail is for studio mail: campaigns and other bulk sends.
	QueueEmail = "email"
	// QueueAuthEmail is for sign-in links alone, so a large campaign never holds one up.
	QueueAuthEmail = "auth_email"
)

// discardedJobRetention bounds how long a job that ran out of attempts is kept. Job
// arguments hold email addresses, so a failed job is kept a day, as a completed one is
// (River's default), not River's default week.
const discardedJobRetention = 24 * time.Hour

// Queues is the queue configuration every working client uses: the server's (Start)
// and the tests' (jobstest). A job on a queue missing here would never be worked.
func Queues() map[string]river.QueueConfig {
	return map[string]river.QueueConfig{
		QueueDefault:   {MaxWorkers: 10},
		QueueEmail:     {MaxWorkers: 2},
		QueueAuthEmail: {MaxWorkers: 2},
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
// waits for running jobs to finish, or for its own context to end.
func Start(ctx context.Context, pool *pgxpool.Pool, workers *river.Workers, periodic []*river.PeriodicJob) (stop func(context.Context) error, err error) {
	c, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Queues:                      Queues(),
		Workers:                     workers,
		PeriodicJobs:                periodic,
		DiscardedJobRetentionPeriod: discardedJobRetention,
		Logger:                      slog.Default(),
	})
	if err != nil {
		return nil, fmt.Errorf("jobs: new client: %w", err)
	}
	if err := c.Start(context.WithoutCancel(ctx)); err != nil {
		return nil, fmt.Errorf("jobs: start: %w", err)
	}
	return c.Stop, nil
}

// DailyAt is a periodic schedule that fires once a day at hour:00 on loc's wall clock,
// so across a DST change the gap is 23 or 25 hours. hour is 0 to 23.
func DailyAt(hour int, loc *time.Location) river.PeriodicSchedule {
	if hour < 0 || hour > 23 {
		panic(fmt.Sprintf("jobs: DailyAt hour %d out of range", hour))
	}
	return dailyAt{hour: hour, loc: loc}
}

type dailyAt struct {
	hour int
	loc  *time.Location
}

// Next is the first hour:00 in loc strictly after t.
func (d dailyAt) Next(t time.Time) time.Time {
	l := t.In(d.loc)
	next := time.Date(l.Year(), l.Month(), l.Day(), d.hour, 0, 0, 0, d.loc)
	if !next.After(t) {
		next = time.Date(l.Year(), l.Month(), l.Day()+1, d.hour, 0, 0, 0, d.loc)
	}
	return next
}
