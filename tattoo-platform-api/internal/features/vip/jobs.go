package vip

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"
	// Europe/Lisbon must resolve on images with no zoneinfo, or PeriodicJobs fails.
	_ "time/tzdata"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/jobs"
	"tt-platform-api/internal/platform/rls"
)

const (
	// scoreTimeZone and scoreHour are when the nightly recompute runs: 03:00 in Lisbon,
	// when no studio is open.
	scoreTimeZone = "Europe/Lisbon"
	scoreHour     = 3
	// recomputeTenantTimeout bounds one studio's recompute, a transaction per client.
	recomputeTenantTimeout = 10 * time.Minute
)

// RecomputeClientScoreArgs recomputes one client's score from their whole ledger.
// RecordEvent and VoidEvent enqueue it. It has no uniqueness: it is an idempotent full
// read, serialised per client by an advisory lock, so every enqueued job may run.
type RecomputeClientScoreArgs struct {
	TenantID uuid.UUID
	ClientID uuid.UUID
}

// Kind implements river.JobArgs.
func (RecomputeClientScoreArgs) Kind() string { return "recompute_client_score" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (RecomputeClientScoreArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueDefault}
}

// RecomputeTenantScoresArgs recomputes every client of one studio, so recency decays
// with no new event. ScoreAllTenants enqueues one per studio each night.
type RecomputeTenantScoresArgs struct {
	TenantID uuid.UUID
}

// Kind implements river.JobArgs.
func (RecomputeTenantScoresArgs) Kind() string { return "recompute_tenant_scores" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (RecomputeTenantScoresArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueDefault}
}

// ScoreAllTenantsArgs is the nightly job. It only fans out: one RecomputeTenantScores per
// studio, enqueued in the transaction that reads the studios.
type ScoreAllTenantsArgs struct{}

// Kind implements river.JobArgs.
func (ScoreAllTenantsArgs) Kind() string { return "score_all_tenants" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (ScoreAllTenantsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueDefault}
}

// AddWorkers registers the vip workers on w.
func (s *Service) AddWorkers(w *river.Workers) {
	river.AddWorker(w, &recomputeClientScoreWorker{svc: s})
	river.AddWorker(w, &recomputeTenantScoresWorker{svc: s})
	river.AddWorker(w, &scoreAllTenantsWorker{svc: s})
}

// PeriodicJobs are vip's scheduled jobs: ScoreAllTenants, daily at 03:00 Europe/Lisbon.
func PeriodicJobs() ([]*river.PeriodicJob, error) {
	loc, err := time.LoadLocation(scoreTimeZone)
	if err != nil {
		return nil, fmt.Errorf("vip: periodic jobs: %w", err)
	}
	return []*river.PeriodicJob{
		river.NewPeriodicJob(jobs.DailyAt(scoreHour, loc), func() (river.JobArgs, *river.InsertOpts) {
			return ScoreAllTenantsArgs{}, nil
		}, nil),
	}, nil
}

type recomputeClientScoreWorker struct {
	river.WorkerDefaults[RecomputeClientScoreArgs]
	svc *Service
}

func (w *recomputeClientScoreWorker) Work(ctx context.Context, job *river.Job[RecomputeClientScoreArgs]) error {
	return w.svc.recomputeClient(ctx, job.Args.TenantID, job.Args.ClientID)
}

type recomputeTenantScoresWorker struct {
	river.WorkerDefaults[RecomputeTenantScoresArgs]
	svc *Service
}

func (*recomputeTenantScoresWorker) Timeout(*river.Job[RecomputeTenantScoresArgs]) time.Duration {
	return recomputeTenantTimeout
}

func (w *recomputeTenantScoresWorker) Work(ctx context.Context, job *river.Job[RecomputeTenantScoresArgs]) error {
	return w.svc.RecomputeTenant(ctx, job.Args.TenantID)
}

type scoreAllTenantsWorker struct {
	river.WorkerDefaults[ScoreAllTenantsArgs]
	svc *Service
}

func (w *scoreAllTenantsWorker) Work(ctx context.Context, _ *river.Job[ScoreAllTenantsArgs]) error {
	return w.svc.scoreAllTenants(ctx)
}

// recomputeClient writes one client's score, as the system scope of tenantID, in one
// transaction. It takes the client's advisory lock first, so the ledger it reads is
// what every earlier recompute's transaction committed (read committed takes a new
// snapshot per statement), and a later recompute waits for this one. A client that no
// longer exists has nothing to score: that is success, not a retry.
func (s *Service) recomputeClient(ctx context.Context, tenantID, clientID uuid.UUID) error {
	err := s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		if err := q.LockClientScore(ctx, sqlc.LockClientScoreParams{TenantID: tenantID, ClientID: clientID}); err != nil {
			return err
		}
		if _, err := q.ClientReferrer(ctx, clientID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		rows, err := q.CountedClientEvents(ctx, clientID)
		if err != nil {
			return err
		}
		referrals, err := q.ReferralSessionDates(ctx, &clientID)
		if err != nil {
			return err
		}
		tierRows, err := q.ListVipTiers(ctx)
		if err != nil {
			return err
		}

		events := make([]Event, 0, len(rows))
		for _, r := range rows {
			events = append(events, Event{Kind: r.Kind, ValueCents: r.ValueCents, OccurredAt: r.OccurredAt})
		}
		tiers := make([]Tier, 0, len(tierRows))
		for _, t := range tierRows {
			tiers = append(tiers, Tier{
				ID: t.ID, Rank: int(t.Rank), Name: t.Name, MinScore: int(t.MinScore),
				DiscountPct: int(t.DiscountPct), Perks: t.Perks,
			})
		}
		now := s.now()
		c := Compute(events, referrals, now)
		var tierID *uuid.UUID
		if t := TierFor(c.Score, tiers); t != nil {
			tierID = &t.ID
		}
		components, err := json.Marshal(c)
		if err != nil {
			return err
		}
		return q.UpsertClientScore(ctx, sqlc.UpsertClientScoreParams{
			TenantID: tenantID, ClientID: clientID, Score: clampInt32(c.Score), TierID: tierID,
			Components: components, ComputedAt: now,
		})
	})
	if err != nil {
		return fmt.Errorf("vip: recompute client score: %w", err)
	}
	return nil
}

// RecomputeTenant recomputes every client of a studio, one transaction each, so no
// transaction holds many locks or runs long. A client that fails does not stop the
// others; the job then fails and River retries it whole, which is safe because each
// recompute is a full read. The recompute_tenant_scores worker and the demo seed call
// it; it enqueues nothing, so the runner needs no job inserter.
func (s *Service) RecomputeTenant(ctx context.Context, tenantID uuid.UUID) error {
	var ids []uuid.UUID
	if err := s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		var err error
		ids, err = q.ListClientIDs(ctx)
		return err
	}); err != nil {
		return fmt.Errorf("vip: recompute tenant scores: %w", err)
	}
	var errs []error
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			break
		}
		if err := s.recomputeClient(ctx, tenantID, id); err != nil {
			errs = append(errs, err)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	slog.InfoContext(ctx, "studio scores recomputed", "tenant_id", tenantID, "clients", len(ids))
	return nil
}

// scoreAllTenants enqueues one RecomputeTenantScores per studio, in the transaction that
// reads the studios.
func (s *Service) scoreAllTenants(ctx context.Context) error {
	n := 0
	err := s.db.GlobalJobs(ctx, func(q *sqlc.Queries, enq rls.Enqueuer) error {
		ids, err := q.ListTenantIDs(ctx)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := enq.Enqueue(ctx, RecomputeTenantScoresArgs{TenantID: id}, nil); err != nil {
				return err
			}
		}
		n = len(ids)
		return nil
	})
	if err != nil {
		return fmt.Errorf("vip: score all tenants: %w", err)
	}
	slog.InfoContext(ctx, "nightly scoring enqueued", "tenants", n)
	return nil
}

// clampInt32 fits a score into client_scores.score. No real ledger comes near the limit.
func clampInt32(n int) int32 {
	switch {
	case n > math.MaxInt32:
		return math.MaxInt32
	case n < math.MinInt32:
		return math.MinInt32
	}
	return int32(n)
}
