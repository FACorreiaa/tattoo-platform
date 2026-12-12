package vip_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/vip"
	"tt-platform-api/internal/platform/rls"
)

// TestScoreAllTenantsFansOut: the nightly job enqueues one recompute_tenant_scores per
// studio, and each recomputes every client of its studio with the clock of that night,
// so recency decays without any new event.
func TestScoreAllTenantsFansOut(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "studio-a")
	b := f.tenant(t, "studio-b")
	owner := f.member(t, a, "owner")
	c := f.client(t, a, uuid.Nil, nil)
	quiet := f.client(t, b, uuid.Nil, nil) // never had an event

	if _, err := f.svc.RecordEvent(ctx, owner, c, vip.EventInput{Kind: "session", ValueCents: 12000, OccurredAt: testNow.Add(-10 * day)}); err != nil {
		t.Fatal(err)
	}
	f.requireWorked(t, 1)
	if row, _, _ := f.score(t, a, c); row.Score != 52 {
		t.Fatalf("score = %d, want 52", row.Score)
	}

	f.clock.advance(85 * day) // the session is now 95 days old
	if err := f.runner.GlobalJobs(ctx, func(_ *sqlc.Queries, enq rls.Enqueuer) error {
		return enq.Enqueue(ctx, vip.ScoreAllTenantsArgs{}, nil)
	}); err != nil {
		t.Fatal(err)
	}
	f.requireWorked(t, 3) // the fan-out and one job per studio

	if n := f.count(t, `SELECT count(*) FROM river_job WHERE kind = 'recompute_tenant_scores'`); n != 2 {
		t.Fatalf("%d recompute_tenant_scores jobs, want 2", n)
	}
	for _, tn := range []uuid.UUID{a, b} {
		if n := f.count(t, `SELECT count(*) FROM river_job WHERE kind = 'recompute_tenant_scores' AND args->>'TenantID' = $1`, tn.String()); n != 1 {
			t.Fatalf("%d recompute_tenant_scores jobs for tenant %s, want 1", n, tn)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM river_job WHERE state <> 'completed'`); n != 0 {
		t.Fatalf("%d jobs did not complete", n)
	}
	if row, got, _ := f.score(t, a, c); row.Score != 39 || got.Recency != 0.75 || !row.ComputedAt.Equal(testNow.Add(85*day)) {
		t.Fatalf("after the nightly run: score %d recency %v computed %v, want 39, 0.75, %v", row.Score, got.Recency, row.ComputedAt, testNow.Add(85*day))
	}
	if row, _, ok := f.score(t, b, quiet); !ok || row.Score != 0 || row.TierID != nil {
		t.Fatalf("a client with no events: stored %v score %d tier %v, want a zero row", ok, row.Score, row.TierID)
	}
}

// A recompute for a client that no longer exists completes: there is nothing to score,
// and a retry would not change that.
func TestRecomputeMissingClientCompletes(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "studio-a")
	if err := f.runner.GlobalJobs(ctx, func(_ *sqlc.Queries, enq rls.Enqueuer) error {
		return enq.Enqueue(ctx, vip.RecomputeClientScoreArgs{TenantID: a, ClientID: uuid.New()}, nil)
	}); err != nil {
		t.Fatal(err)
	}
	f.requireWorked(t, 1)
	if n := f.count(t, `SELECT count(*) FROM river_job WHERE state <> 'completed'`); n != 0 {
		t.Fatalf("%d jobs did not complete", n)
	}
	if n := f.count(t, `SELECT count(*) FROM river_job`); n != 1 {
		t.Fatalf("%d jobs in all, want 1", n)
	}
}

func TestPeriodicJobs(t *testing.T) {
	jobs, err := vip.PeriodicJobs()
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 {
		t.Fatalf("%d periodic jobs, want 1 (score_all_tenants)", len(jobs))
	}
}
