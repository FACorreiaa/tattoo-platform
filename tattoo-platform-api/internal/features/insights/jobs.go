package insights

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"time"
	// Europe/Lisbon must resolve on images with no zoneinfo, or PeriodicJobs fails.
	_ "time/tzdata"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/jobs"
	"tt-platform-api/internal/platform/rls"
)

const (
	// engagementTimeZone and engagementHour are when the nightly recompute runs: 04:00 in
	// Lisbon, an hour after the VIP job.
	engagementTimeZone = "Europe/Lisbon"
	engagementHour     = 4
	// recomputeEngagementTimeout bounds one studio's recompute.
	recomputeEngagementTimeout = 10 * time.Minute
)

// RecomputeTenantEngagementArgs recomputes the engagement of every client of one studio.
// EngagementAllTenants enqueues one per studio each night.
type RecomputeTenantEngagementArgs struct {
	TenantID uuid.UUID
}

// Kind implements river.JobArgs.
func (RecomputeTenantEngagementArgs) Kind() string { return "recompute_tenant_engagement" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (RecomputeTenantEngagementArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueDefault}
}

// EngagementAllTenantsArgs is the nightly job. It only fans out: one
// RecomputeTenantEngagement per studio, enqueued in the transaction that reads the studios.
type EngagementAllTenantsArgs struct{}

// Kind implements river.JobArgs.
func (EngagementAllTenantsArgs) Kind() string { return "engagement_all_tenants" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (EngagementAllTenantsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueDefault}
}

// AddWorkers registers the insights workers on w.
func (s *Service) AddWorkers(w *river.Workers) {
	river.AddWorker(w, &recomputeTenantEngagementWorker{svc: s})
	river.AddWorker(w, &engagementAllTenantsWorker{svc: s})
}

// PeriodicJobs are insights' scheduled jobs: EngagementAllTenants, daily at 04:00
// Europe/Lisbon.
func PeriodicJobs() ([]*river.PeriodicJob, error) {
	loc, err := time.LoadLocation(engagementTimeZone)
	if err != nil {
		return nil, fmt.Errorf("insights: periodic jobs: %w", err)
	}
	return []*river.PeriodicJob{
		river.NewPeriodicJob(jobs.DailyAt(engagementHour, loc), func() (river.JobArgs, *river.InsertOpts) {
			return EngagementAllTenantsArgs{}, nil
		}, nil),
	}, nil
}

type recomputeTenantEngagementWorker struct {
	river.WorkerDefaults[RecomputeTenantEngagementArgs]
	svc *Service
}

func (*recomputeTenantEngagementWorker) Timeout(*river.Job[RecomputeTenantEngagementArgs]) time.Duration {
	return recomputeEngagementTimeout
}

func (w *recomputeTenantEngagementWorker) Work(ctx context.Context, job *river.Job[RecomputeTenantEngagementArgs]) error {
	return w.svc.RecomputeTenant(ctx, job.Args.TenantID)
}

type engagementAllTenantsWorker struct {
	river.WorkerDefaults[EngagementAllTenantsArgs]
	svc *Service
}

func (w *engagementAllTenantsWorker) Work(ctx context.Context, _ *river.Job[EngagementAllTenantsArgs]) error {
	return w.svc.engagementAllTenants(ctx)
}

// RecomputeTenant writes client_engagement for every client of a studio, never-active
// clients included (score 0, no first or last). It reads client_signals and the ledger in
// one transaction and upserts in a second, as the studio's system scope; it enqueues
// nothing and never writes client_events. It is a full read, so a retry is safe. The
// recompute_tenant_engagement worker and the demo seed call it.
//
// Days are calendar dates in the studio's time zone: a signal's day as stored, a ledger
// event's occurred_at in that zone, today the clock's date in that zone. first_at and
// last_at store the start of that day in the studio's zone, not the event's real time.
func (s *Service) RecomputeTenant(ctx context.Context, tenantID uuid.UUID) error {
	loc, err := s.studioZone(ctx, tenantID)
	if err != nil {
		return wrap("recompute engagement", err)
	}
	now := s.now()
	today := studio{Loc: loc}.today(now)
	clientIDs, acts, err := s.loadActivities(ctx, rls.System(tenantID), loc)
	if err != nil {
		return wrap("recompute engagement", err)
	}

	startOfDay := func(t time.Time) *time.Time {
		if t.IsZero() {
			return nil
		}
		y, m, d := t.Date()
		v := time.Date(y, m, d, 0, 0, 0, 0, loc)
		return &v
	}
	err = s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		for _, id := range clientIDs {
			score, status, first, last := Engagement(acts[id], today)
			if err := q.UpsertEngagement(ctx, sqlc.UpsertEngagementParams{
				TenantID: tenantID, ClientID: id, Score: clampInt32(score), Status: string(status),
				FirstAt: startOfDay(first), LastAt: startOfDay(last), ComputedAt: now,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return wrap("recompute engagement", err)
	}
	slog.InfoContext(ctx, "studio engagement recomputed", "tenant_id", tenantID, "clients", len(clientIDs))
	return nil
}

// studioZone is the studio's time zone.
func (s *Service) studioZone(ctx context.Context, tenantID uuid.UUID) (*time.Location, error) {
	var zone string
	if err := s.db.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		zone, err = q.GetTenantTimeZone(ctx, tenantID)
		return err
	}); err != nil {
		return nil, err
	}
	return loadZone(zone), nil
}

// dateOnly keeps the calendar date of a stored date column, which is already the studio's
// day: converting it into the zone would shift it back a day west of UTC.
func dateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// dateIn turns a real instant into the studio's calendar date, at midnight UTC, the shape
// Activity wants.
func dateIn(loc *time.Location, t time.Time) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// loadActivities reads, in one transaction, the ids of the studio's clients and every
// client's activities: all signals and all non-voided ledger events, as Activity days in the
// studio's calendar.
func (s *Service) loadActivities(ctx context.Context, scope rls.Scope, loc *time.Location) ([]uuid.UUID, map[uuid.UUID][]Activity, error) {
	var clientIDs []uuid.UUID
	acts := map[uuid.UUID][]Activity{}
	err := s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		var err error
		if clientIDs, err = q.ListClientIDs(ctx); err != nil {
			return err
		}
		sigs, err := q.ListEngagementSignals(ctx)
		if err != nil {
			return err
		}
		for _, r := range sigs {
			acts[r.ClientID] = append(acts[r.ClientID], Activity{Kind: r.Kind, Day: dateOnly(r.Day)})
		}
		ledger, err := q.ListEngagementLedger(ctx)
		if err != nil {
			return err
		}
		for _, r := range ledger {
			acts[r.ClientID] = append(acts[r.ClientID], Activity{Kind: r.Kind, Day: dateIn(loc, r.OccurredAt)})
		}
		return nil
	})
	return clientIDs, acts, err
}

// engagementAllTenants enqueues one RecomputeTenantEngagement per studio, in the
// transaction that reads the studios.
func (s *Service) engagementAllTenants(ctx context.Context) error {
	n := 0
	err := s.db.GlobalJobs(ctx, func(q *sqlc.Queries, enq rls.Enqueuer) error {
		ids, err := q.ListTenantIDs(ctx)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := enq.Enqueue(ctx, RecomputeTenantEngagementArgs{TenantID: id}, nil); err != nil {
				return err
			}
		}
		n = len(ids)
		return nil
	})
	if err != nil {
		return wrap("engagement all tenants", err)
	}
	slog.InfoContext(ctx, "nightly engagement enqueued", "tenants", n)
	return nil
}

// clampInt32 fits a score into client_engagement.score. No real client comes near the limit.
func clampInt32(n int) int32 {
	if n > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(n) //nolint:gosec // n is at most MaxInt32 here; a score is never negative
}
