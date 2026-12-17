package insights_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/insights"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

var engNow = time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)

type engFixture struct {
	d       testdb.DB
	runner  *rls.Runner
	svc     *insights.Service
	workers *river.Workers
}

func newEngFixture(t *testing.T) engFixture {
	t.Helper()
	d := testdb.New(t)
	runner := jobstest.Runner(t, d.Runtime)
	svc := insights.NewService(runner, func() time.Time { return engNow }, baseURL)
	w := river.NewWorkers()
	svc.AddWorkers(w)
	return engFixture{d: d, runner: runner, svc: svc, workers: w}
}

func (f engFixture) worked(t *testing.T, want int) {
	t.Helper()
	if n := jobstest.WorkAvailable(t, f.d.Runtime, f.workers); n != want {
		t.Fatalf("worked %d jobs, want %d", n, want)
	}
}

func (f engFixture) tenant(t *testing.T, slug string) uuid.UUID {
	t.Helper()
	tn, err := sqlc.New(f.d.Owner).CreateTenant(context.Background(), sqlc.CreateTenantParams{Slug: slug, Name: slug, DefaultLocale: "pt-PT"})
	if err != nil {
		t.Fatal(err)
	}
	return tn.ID
}

func (f engFixture) client(t *testing.T, tn uuid.UUID, name string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var id uuid.UUID
	if err := rls.New(f.d.Owner).WithTenant(ctx, rls.System(tn), func(q *sqlc.Queries) error {
		c, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: tn, Name: name})
		id = c.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f engFixture) write(t *testing.T, tn uuid.UUID, fn func(ctx context.Context, q *sqlc.Queries) error) {
	t.Helper()
	ctx := context.Background()
	if err := rls.New(f.d.Owner).WithTenant(ctx, rls.System(tn), func(q *sqlc.Queries) error { return fn(ctx, q) }); err != nil {
		t.Fatal(err)
	}
}

func (f engFixture) signal(t *testing.T, tn, c uuid.UUID, kind string, daysAgo int) {
	t.Helper()
	day := time.Date(2026, 12, 17-daysAgo, 0, 0, 0, 0, time.UTC)
	f.write(t, tn, func(ctx context.Context, q *sqlc.Queries) error {
		_, err := q.InsertSignal(ctx, sqlc.InsertSignalParams{TenantID: tn, ClientID: c, Kind: kind, Day: day})
		return err
	})
}

func (f engFixture) event(t *testing.T, tn, c uuid.UUID, kind string, at time.Time, voids *uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	f.write(t, tn, func(ctx context.Context, q *sqlc.Queries) error {
		e, err := q.InsertClientEvent(ctx, sqlc.InsertClientEventParams{TenantID: tn, ClientID: c, Kind: kind, OccurredAt: at, VoidsEventID: voids})
		id = e.ID
		return err
	})
	return id
}

func (f engFixture) engagement(t *testing.T, tn, c uuid.UUID) (sqlc.ClientEngagement, bool) {
	t.Helper()
	var row sqlc.ClientEngagement
	found := false
	f.write(t, tn, func(ctx context.Context, q *sqlc.Queries) error {
		r, err := q.ListEngagement(ctx, sqlc.ListEngagementParams{Sort: "score_desc", RowLimit: 100})
		for _, e := range r {
			if e.ClientID == c {
				row = sqlc.ClientEngagement{ClientID: e.ClientID, Score: e.Score, Status: e.Status, FirstAt: e.FirstAt, LastAt: e.LastAt, ComputedAt: e.ComputedAt}
				found = true
			}
		}
		return err
	})
	return row, found
}

func TestRecomputeTenantJob(t *testing.T) {
	f := newEngFixture(t)
	ctx := context.Background()
	tn := f.tenant(t, "studio-a")
	busy, quiet, fader := f.client(t, tn, "Busy"), f.client(t, tn, "Quiet"), f.client(t, tn, "Fader")

	f.signal(t, tn, busy, "link_open", 2) // 2
	f.signal(t, tn, busy, "intake", 1)    // 20
	f.event(t, tn, busy, "session", engNow.AddDate(0, 0, -5), nil)
	voided := f.event(t, tn, busy, "session", engNow.AddDate(0, 0, -6), nil)
	f.event(t, tn, busy, "void", engNow.AddDate(0, 0, -6), &voided) // the voided session and its void score and count for nothing
	f.event(t, tn, busy, "reply", engNow.AddDate(0, 0, -4), nil)    // 3
	f.event(t, tn, fader, "booking_kept", engNow.AddDate(0, 0, -50), nil)
	f.event(t, tn, fader, "session", engNow.AddDate(0, 0, -45), nil) // 10, last 45 days ago
	f.event(t, tn, fader, "session", engNow.AddDate(0, 0, -200), nil)
	before := f.rows(t, tn, "client_events")

	if err := f.runner.WithTenantJobs(ctx, rls.System(tn), func(_ *sqlc.Queries, enq rls.Enqueuer) error {
		return enq.Enqueue(ctx, insights.RecomputeTenantEngagementArgs{TenantID: tn}, nil)
	}); err != nil {
		t.Fatal(err)
	}
	f.worked(t, 1)

	if n := f.rows(t, tn, "client_engagement"); n != 3 {
		t.Fatalf("%d engagement rows, want 3", n)
	}
	if n := f.rows(t, tn, "client_events"); n != before {
		t.Fatalf("client_events went from %d to %d rows", before, n)
	}
	row, _ := f.engagement(t, tn, busy)
	if row.Score != 2+20+10+3 || row.Status != "new" || !row.ComputedAt.Equal(engNow) {
		t.Fatalf("busy: score %d status %s computed %v, want 35 new %v", row.Score, row.Status, row.ComputedAt, engNow)
	}
	// The voided session was 6 days ago: the first activity is the session 5 days ago or
	// the link open 2 days ago, never the voided one, and last is the intake 1 day ago.
	wantFirst := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC) // Lisbon is UTC in December
	wantLast := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	if row.FirstAt == nil || !row.FirstAt.Equal(wantFirst) || row.LastAt == nil || !row.LastAt.Equal(wantLast) {
		t.Fatalf("busy: first %v last %v, want %v %v", row.FirstAt, row.LastAt, wantFirst, wantLast)
	}
	if row, ok := f.engagement(t, tn, quiet); !ok || row.Score != 0 || row.Status != "never" || row.FirstAt != nil || row.LastAt != nil {
		t.Fatalf("quiet: found %v %+v, want a never row with no dates", ok, row)
	}
	if row, _ := f.engagement(t, tn, fader); row.Score != 10 || row.Status != "fading" {
		t.Fatalf("fader: score %d status %s, want 10 fading (the session 45 days ago scores, the one 200 days ago does not)", row.Score, row.Status)
	}
}

// rows counts table's rows in tn, through RLS: the owner pool outside a tenant sees none.
func (f engFixture) rows(t *testing.T, tn uuid.UUID, table string) int {
	t.Helper()
	ctx := context.Background()
	var n int
	tx, err := f.d.Runtime.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, tn.String()); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f engFixture) count(t *testing.T, sql string) int {
	t.Helper()
	var n int
	if err := f.d.Owner.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A studio's calendar day, not UTC, decides the day: 23:00 on the 17th in Auckland is
// 10:00 UTC the same morning, and an event at 01:00 on the 17th there is the 16th in UTC.
func TestRecomputeUsesStudioTimeZone(t *testing.T) {
	f := newEngFixture(t)
	tn := f.tenant(t, "studio-nz")
	if _, err := f.d.Owner.Exec(context.Background(), `UPDATE tenants SET time_zone = 'Pacific/Auckland' WHERE id = $1`, tn); err != nil {
		t.Fatal(err)
	}
	c := f.client(t, tn, "Ana")
	f.event(t, tn, c, "reply", time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC), nil)
	if err := f.svc.RecomputeTenant(context.Background(), tn); err != nil {
		t.Fatal(err)
	}
	row, _ := f.engagement(t, tn, c)
	want := time.Date(2026, 12, 17, 0, 0, 0, 0, mustLoc(t, "Pacific/Auckland"))
	if row.LastAt == nil || !row.LastAt.Equal(want) || row.Status != "new" || row.Score != 3 {
		t.Fatalf("last %v status %s score %d, want %v new 3", row.LastAt, row.Status, row.Score, want)
	}
}

// A zone behind UTC: client_signals.day is already the studio's date and must not be
// converted again, or it lands a day early. A signal dated today-29 keeps a client with an
// old first activity active, and a ledger instant is converted into the zone.
func TestRecomputeNegativeOffsetZone(t *testing.T) {
	f := newEngFixture(t)
	tn := f.tenant(t, "studio-sp")
	if _, err := f.d.Owner.Exec(context.Background(), `UPDATE tenants SET time_zone = 'America/Sao_Paulo' WHERE id = $1`, tn); err != nil {
		t.Fatal(err)
	}
	sp := mustLoc(t, "America/Sao_Paulo")
	sig, led := f.client(t, tn, "Sig"), f.client(t, tn, "Led")
	f.event(t, tn, sig, "reply", engNow.AddDate(0, 0, -100), nil)
	f.signal(t, tn, sig, "link_open", 29)                                            // 2026-11-18, today in Sao Paulo is 2026-12-17
	f.event(t, tn, led, "reply", time.Date(2026, 12, 17, 1, 0, 0, 0, time.UTC), nil) // 22:00 on the 16th there
	if err := f.svc.RecomputeTenant(context.Background(), tn); err != nil {
		t.Fatal(err)
	}
	row, _ := f.engagement(t, tn, sig)
	want := time.Date(2026, 11, 18, 0, 0, 0, 0, sp)
	if row.Status != "active" || row.LastAt == nil || !row.LastAt.Equal(want) || row.Score != 2 {
		t.Fatalf("signal: status %s last %v score %d, want active %v 2", row.Status, row.LastAt, row.Score, want)
	}
	row, _ = f.engagement(t, tn, led)
	want = time.Date(2026, 12, 16, 0, 0, 0, 0, sp)
	if row.Status != "new" || row.LastAt == nil || !row.LastAt.Equal(want) {
		t.Fatalf("ledger: status %s last %v, want new %v", row.Status, row.LastAt, want)
	}
}

func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	l, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestEngagementFanOut(t *testing.T) {
	f := newEngFixture(t)
	ctx := context.Background()
	a, b := f.tenant(t, "studio-a"), f.tenant(t, "studio-b")
	ca := f.client(t, a, "Ana")
	f.client(t, b, "Bia")
	f.signal(t, a, ca, "link_open", 0)

	if err := f.runner.GlobalJobs(ctx, func(_ *sqlc.Queries, enq rls.Enqueuer) error {
		return enq.Enqueue(ctx, insights.EngagementAllTenantsArgs{}, nil)
	}); err != nil {
		t.Fatal(err)
	}
	f.worked(t, 3) // the fan-out and one job per studio

	for _, tn := range []uuid.UUID{a, b} {
		var n int
		if err := f.d.Owner.QueryRow(ctx, `SELECT count(*) FROM river_job WHERE kind = 'recompute_tenant_engagement' AND args->>'TenantID' = $1`, tn.String()).Scan(&n); err != nil || n != 1 {
			t.Fatalf("%d recompute_tenant_engagement jobs for %s (%v), want 1", n, tn, err)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM river_job WHERE state <> 'completed'`); n != 0 {
		t.Fatalf("%d jobs did not complete", n)
	}
	if n := f.rows(t, a, "client_engagement") + f.rows(t, b, "client_engagement"); n != 2 {
		t.Fatalf("%d engagement rows, want 2", n)
	}
	if row, _ := f.engagement(t, a, ca); row.Score != 2 || row.Status != "new" {
		t.Fatalf("score %d status %s, want 2 new", row.Score, row.Status)
	}
}

func TestPeriodicJobs(t *testing.T) {
	p, err := insights.PeriodicJobs()
	if err != nil || len(p) != 1 {
		t.Fatalf("%d periodic jobs, err %v, want 1", len(p), err)
	}
}
