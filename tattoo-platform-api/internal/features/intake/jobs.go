package intake

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/jobs"
	"tt-platform-api/internal/platform/rls"
)

// The daily session sweep runs at 03:30 UTC, after portfolio's media sweep.
const (
	sweepHour   = 3
	sweepMinute = 30
)

// SweepSessionsArgs deletes one studio's expired intake sessions. Their uploads are
// media, which portfolio's sweep collects.
type SweepSessionsArgs struct {
	TenantID uuid.UUID `json:"tenant_id"`
}

// Kind implements river.JobArgs.
func (SweepSessionsArgs) Kind() string { return "sweep_intake_sessions" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (SweepSessionsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueDefault}
}

// SweepAllTenantsArgs is the daily sweep. It only fans out: one SweepSessions per studio.
type SweepAllTenantsArgs struct{}

// Kind implements river.JobArgs.
func (SweepAllTenantsArgs) Kind() string { return "sweep_intake_sessions_all_tenants" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (SweepAllTenantsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueDefault}
}

// AddWorkers registers the intake's workers.
func (s *Service) AddWorkers(w *river.Workers) {
	river.AddWorker(w, &sweepSessionsWorker{svc: s})
	river.AddWorker(w, &sweepAllTenantsWorker{svc: s})
}

// PeriodicJobs are the intake's scheduled jobs: the session sweep, daily at 03:30 UTC.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(jobs.DailyAtTime(sweepHour, sweepMinute, time.UTC), func() (river.JobArgs, *river.InsertOpts) {
			return SweepAllTenantsArgs{}, nil
		}, nil),
	}
}

type sweepSessionsWorker struct {
	river.WorkerDefaults[SweepSessionsArgs]
	svc *Service
}

func (w *sweepSessionsWorker) Work(ctx context.Context, job *river.Job[SweepSessionsArgs]) error {
	return w.svc.sweepSessions(ctx, job.Args.TenantID)
}

type sweepAllTenantsWorker struct {
	river.WorkerDefaults[SweepAllTenantsArgs]
	svc *Service
}

func (w *sweepAllTenantsWorker) Work(ctx context.Context, _ *river.Job[SweepAllTenantsArgs]) error {
	n := 0
	err := w.svc.db.GlobalJobs(ctx, func(q *sqlc.Queries, enq rls.Enqueuer) error {
		ids, err := q.ListTenantIDs(ctx)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := enq.Enqueue(ctx, SweepSessionsArgs{TenantID: id}, nil); err != nil {
				return err
			}
		}
		n = len(ids)
		return nil
	})
	if err != nil {
		return fmt.Errorf("intake: sweep all tenants: %w", err)
	}
	slog.InfoContext(ctx, "intake session sweep enqueued", "tenants", n)
	return nil
}
