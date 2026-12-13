package vip_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/features/vip"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

var testNow = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type fixture struct {
	d       testdb.DB
	runner  *rls.Runner
	svc     *vip.Service
	workers *river.Workers
	clock   *clock
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	d := testdb.New(t)
	c := &clock{t: testNow}
	runner := jobstest.Runner(t, d.Runtime)
	svc := vip.NewService(runner, c.now)
	w := river.NewWorkers()
	svc.AddWorkers(w)
	return fixture{d: d, runner: runner, svc: svc, workers: w, clock: c}
}

// requireWorked works the enqueued jobs and fails unless there were exactly want, so
// "nothing changed" cannot pass because nothing ran.
func (f fixture) requireWorked(t *testing.T, want int) {
	t.Helper()
	if n := jobstest.WorkAvailable(t, f.d.Runtime, f.workers); n != want {
		t.Fatalf("worked %d jobs, want %d", n, want)
	}
}

// count runs a count query on the owner pool, outside any tenant: for River's tables.
func (f fixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.d.Owner.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// asSystem runs fn in a raw transaction on the runtime pool in tenantID's system scope,
// set as rls.WithTenant sets it, and rolls back.
func (f fixture) asSystem(t *testing.T, tenantID uuid.UUID, fn func(tx pgx.Tx) error) error {
	t.Helper()
	ctx := context.Background()
	tx, err := f.d.Runtime.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.user_id', '', true), set_config('app.role', 'system', true)`, tenantID.String()); err != nil {
		t.Fatal(err)
	}
	return fn(tx)
}

func (f fixture) tenant(t *testing.T, slug string) uuid.UUID {
	t.Helper()
	tn, err := sqlc.New(f.d.Owner).CreateTenant(context.Background(), sqlc.CreateTenantParams{Slug: slug, Name: slug, DefaultLocale: "pt-PT"})
	if err != nil {
		t.Fatal(err)
	}
	return tn.ID
}

// member creates a user with role in tenantID and returns the principal it signs in as.
func (f fixture) member(t *testing.T, tenantID uuid.UUID, role string) tenancy.Principal {
	t.Helper()
	ctx := context.Background()
	q := sqlc.New(f.d.Owner)
	u, err := q.CreateUser(ctx, sqlc.CreateUserParams{Email: role + "-" + uuid.NewString() + "@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.CreateMembership(ctx, sqlc.CreateMembershipParams{UserID: u.ID, TenantID: tenantID, Role: role}); err != nil {
		t.Fatal(err)
	}
	return tenancy.Principal{UserID: u.ID, TenantID: tenantID, Role: role, GuestActive: role == "guest"}
}

// client creates a client as the system scope, assigned to assignee unless it is
// uuid.Nil, referred by referrer unless nil.
func (f fixture) client(t *testing.T, tenantID, assignee uuid.UUID, referrer *uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	id := uuid.New()
	err := f.runner.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		if assignee != uuid.Nil {
			if err := q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: tenantID, ClientID: id, UserID: assignee}); err != nil {
				return err
			}
		}
		_, err := q.CreateClientWithID(ctx, sqlc.CreateClientWithIDParams{TenantID: tenantID, ID: id, Name: "Client", ReferredByClientID: referrer})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// score reads a client's stored score as the system scope; ok is false if there is none.
func (f fixture) score(t *testing.T, tenantID, clientID uuid.UUID) (row sqlc.ClientScore, c vip.Components, ok bool) {
	t.Helper()
	ctx := context.Background()
	err := f.runner.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		var err error
		row, err = q.GetClientScore(ctx, clientID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, c, false
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(row.Components, &c); err != nil {
		t.Fatalf("components %s: %v", row.Components, err)
	}
	return row, c, true
}

func (f fixture) tierName(t *testing.T, tenantID uuid.UUID, id *uuid.UUID) string {
	t.Helper()
	if id == nil {
		return ""
	}
	ctx := context.Background()
	var name string
	if err := f.runner.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		tiers, err := q.ListVipTiers(ctx)
		for _, tr := range tiers {
			if tr.ID == *id {
				name = tr.Name
			}
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return name
}

// TestRecordEventRecomputes: a recorded session enqueues a recompute whose score is
// Compute's, with the tier it reaches; voiding the session brings it back to zero.
func TestRecordEventRecomputes(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "studio-a")
	owner := f.member(t, a, "owner")
	c := f.client(t, a, uuid.Nil, nil)
	if err := f.svc.EnsureDefaultTiers(ctx, a, "en"); err != nil {
		t.Fatal(err)
	}

	at := testNow.Add(-10 * day)
	ev, err := f.svc.RecordEvent(ctx, owner, c, vip.EventInput{Kind: "session", ValueCents: 12000, OccurredAt: at, Note: " first piece "})
	if err != nil {
		t.Fatal(err)
	}
	if ev.Kind != "session" || ev.ValueCents != 12000 || !ev.OccurredAt.Equal(at) {
		t.Fatalf("RecordEvent = %+v", ev)
	}
	if n := f.count(t, `SELECT count(*) FROM river_job WHERE kind = 'recompute_client_score' AND args->>'TenantID' = $1 AND args->>'ClientID' = $2`, a.String(), c.String()); n != 1 {
		t.Fatalf("%d recompute jobs enqueued for the client, want 1", n)
	}
	f.requireWorked(t, 1)

	want := vip.Compute([]vip.Event{session(12000, at)}, nil, testNow)
	row, got, ok := f.score(t, a, c)
	if !ok {
		t.Fatal("no client_scores row after the recompute")
	}
	if row.Score != int32(want.Score) || !sameComponents(got, want) {
		t.Fatalf("stored score %d %s, want %s", row.Score, show(got), show(want))
	}
	if name := f.tierName(t, a, row.TierID); name != "Bronze" {
		t.Fatalf("tier = %q, want Bronze for score %d", name, row.Score)
	}
	if !row.ComputedAt.Equal(testNow) {
		t.Fatalf("computed_at = %v, want %v", row.ComputedAt, testNow)
	}

	entries, err := f.svc.ListEvents(ctx, owner, c)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].ID != ev.ID || entries[0].Voided || entries[0].Note != "first piece" {
		t.Fatalf("ListEvents = %+v", entries)
	}

	if err := f.svc.VoidEvent(ctx, owner, c, entries[0].ID); err != nil {
		t.Fatal(err)
	}
	f.requireWorked(t, 1)
	row, got, _ = f.score(t, a, c)
	if row.Score != 0 || row.TierID != nil || got.Sessions != 0 || got.LastActivity != nil {
		t.Fatalf("after the void: score %d tier %v %s, want 0 and no tier", row.Score, row.TierID, show(got))
	}

	entries, err = f.svc.ListEvents(ctx, owner, c)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || !entries[0].Voided {
		t.Fatalf("ListEvents after the void = %+v, want the session marked voided and no void row", entries)
	}
	if err := f.svc.VoidEvent(ctx, owner, c, entries[0].ID); !errors.Is(err, vip.ErrAlreadyVoided) {
		t.Fatalf("second void: err = %v, want ErrAlreadyVoided", err)
	}
	f.requireWorked(t, 0)
}

func TestRecordEventValidates(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "studio-a")
	owner := f.member(t, a, "owner")
	c := f.client(t, a, uuid.Nil, nil)

	for _, tc := range []struct {
		name string
		in   vip.EventInput
		want error
	}{
		{"void kind", vip.EventInput{Kind: "void", OccurredAt: testNow}, vip.ErrBadKind},
		{"unknown kind", vip.EventInput{Kind: "tip", OccurredAt: testNow}, vip.ErrBadKind},
		{"value on booking_kept", vip.EventInput{Kind: "booking_kept", ValueCents: 100, OccurredAt: testNow}, vip.ErrBadValue},
		{"value on reply", vip.EventInput{Kind: "reply", ValueCents: 1, OccurredAt: testNow}, vip.ErrBadValue},
		{"negative value", vip.EventInput{Kind: "session", ValueCents: -1, OccurredAt: testNow}, vip.ErrBadValue},
		{"value over the cap", vip.EventInput{Kind: "session", ValueCents: 1_000_000_001, OccurredAt: testNow}, vip.ErrBadValue},
		{"shop value over the cap", vip.EventInput{Kind: "shop_purchase", ValueCents: 1 << 62, OccurredAt: testNow}, vip.ErrBadValue},
		{"over a day ahead", vip.EventInput{Kind: "session", OccurredAt: testNow.Add(day + time.Second)}, vip.ErrFuture},
		{"long note", vip.EventInput{Kind: "reply", OccurredAt: testNow, Note: strings.Repeat("é", 201)}, vip.ErrBadNote},
	} {
		if _, err := f.svc.RecordEvent(ctx, owner, c, tc.in); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
	}
	if _, err := f.svc.RecordEvent(ctx, owner, uuid.New(), vip.EventInput{Kind: "reply", OccurredAt: testNow}); !errors.Is(err, vip.ErrNotFound) {
		t.Errorf("unknown client: err = %v, want ErrNotFound", err)
	}
	if n := f.count(t, `SELECT count(*) FROM river_job`); n != 0 {
		t.Fatalf("%d jobs enqueued by refused events, want 0", n)
	}

	// The limits themselves are accepted.
	for _, in := range []vip.EventInput{
		{Kind: "session", OccurredAt: testNow.Add(day)},
		{Kind: "reply", OccurredAt: testNow, Note: strings.Repeat("é", 200)},
		{Kind: "booking_kept", OccurredAt: testNow},
		{Kind: "shop_purchase", ValueCents: 0, OccurredAt: testNow},
		{Kind: "session", ValueCents: 1_000_000_000, OccurredAt: testNow},
	} {
		if _, err := f.svc.RecordEvent(ctx, owner, c, in); err != nil {
			t.Errorf("%+v: %v", in, err)
		}
	}
	f.requireWorked(t, 5)
}

func TestVoidEventRefuses(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "studio-a")
	owner := f.member(t, a, "owner")
	c := f.client(t, a, uuid.Nil, nil)
	other := f.client(t, a, uuid.Nil, nil)

	ev, err := f.svc.RecordEvent(ctx, owner, c, vip.EventInput{Kind: "reply", OccurredAt: testNow})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.VoidEvent(ctx, owner, c, uuid.New()); !errors.Is(err, vip.ErrNotFound) {
		t.Errorf("unknown event: err = %v, want ErrNotFound", err)
	}
	if err := f.svc.VoidEvent(ctx, owner, other, ev.ID); !errors.Is(err, vip.ErrNotFound) {
		t.Errorf("another client's event: err = %v, want ErrNotFound", err)
	}
	if err := f.svc.VoidEvent(ctx, owner, uuid.New(), ev.ID); !errors.Is(err, vip.ErrNotFound) {
		t.Errorf("unknown client: err = %v, want ErrNotFound", err)
	}
	if err := f.svc.VoidEvent(ctx, owner, c, ev.ID); err != nil {
		t.Fatal(err)
	}
	var voidID uuid.UUID
	if err := f.asSystem(t, a, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT id FROM client_events WHERE kind = 'void'`).Scan(&voidID)
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.VoidEvent(ctx, owner, c, voidID); !errors.Is(err, vip.ErrNotFound) {
		t.Errorf("voiding a void row: err = %v, want ErrNotFound", err)
	}
}

// TestGuestRecordsEventForOwnClient: a guest records on a client assigned to them, and
// the recompute still runs, as the system scope (a guest cannot read or write
// client_scores). A client not assigned to them does not exist for them.
func TestGuestRecordsEventForOwnClient(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "studio-a")
	guest := f.member(t, a, "guest")
	mine := f.client(t, a, guest.UserID, nil)
	theirs := f.client(t, a, uuid.Nil, nil)

	if _, err := f.svc.RecordEvent(ctx, guest, mine, vip.EventInput{Kind: "session", ValueCents: 5000, OccurredAt: testNow.Add(-day)}); err != nil {
		t.Fatalf("guest records on an assigned client: %v", err)
	}
	f.requireWorked(t, 1)
	if row, _, ok := f.score(t, a, mine); !ok || row.Score != 45 {
		t.Fatalf("score after the guest's session = %d (stored %v), want 45", row.Score, ok)
	}
	if n := f.count(t, `SELECT count(*) FROM river_job WHERE state <> 'completed'`); n != 0 {
		t.Fatalf("%d jobs did not complete", n)
	}

	if _, err := f.svc.RecordEvent(ctx, guest, theirs, vip.EventInput{Kind: "session", OccurredAt: testNow}); !errors.Is(err, vip.ErrNotFound) {
		t.Fatalf("guest records on an unassigned client: err = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.ListEvents(ctx, guest, theirs); !errors.Is(err, vip.ErrNotFound) {
		t.Fatalf("guest lists an unassigned client's events: err = %v, want ErrNotFound", err)
	}
	f.requireWorked(t, 0)

	inactive := guest
	inactive.GuestActive = false
	if _, err := f.svc.RecordEvent(ctx, inactive, mine, vip.EventInput{Kind: "reply", OccurredAt: testNow}); !errors.Is(err, vip.ErrNotFound) {
		t.Fatalf("inactive guest records: err = %v, want ErrNotFound", err)
	}
}

// TestReferralCountsForReferrer: B is referred by A; B's session recomputes A too, and A
// gets the referral (planning decision 4: derived, never written to A's ledger).
func TestReferralCountsForReferrer(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "studio-a")
	owner := f.member(t, a, "owner")
	ca := f.client(t, a, uuid.Nil, nil)
	cb := f.client(t, a, uuid.Nil, &ca)

	at := testNow.Add(-3 * day)
	if _, err := f.svc.RecordEvent(ctx, owner, cb, vip.EventInput{Kind: "session", ValueCents: 8000, OccurredAt: at}); err != nil {
		t.Fatal(err)
	}
	f.requireWorked(t, 2)

	row, got, ok := f.score(t, a, ca)
	if !ok || got.ReferralsConverted != 1 || row.Score != 25 || got.LastActivity == nil || !got.LastActivity.Equal(at) {
		t.Fatalf("referrer: stored %v score %d %s, want one referral, 25, last activity %v", ok, row.Score, show(got), at)
	}
	if entries, err := f.svc.ListEvents(ctx, owner, ca); err != nil || len(entries) != 0 {
		t.Fatalf("referrer's ledger = %v, %v; want empty", entries, err)
	}
	if row, _, _ := f.score(t, a, cb); row.Score != 48 {
		t.Fatalf("referred client's score = %d, want 48", row.Score)
	}
}

// TestLedgerIsAppendOnly: app_runtime may not UPDATE or DELETE client_events, in any
// scope; a mistake is cancelled by a void event.
func TestLedgerIsAppendOnly(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "studio-a")
	owner := f.member(t, a, "owner")
	c := f.client(t, a, uuid.Nil, nil)
	if _, err := f.svc.RecordEvent(ctx, owner, c, vip.EventInput{Kind: "session", ValueCents: 100, OccurredAt: testNow}); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`UPDATE client_events SET value_cents = 999999`,
		`DELETE FROM client_events`,
	} {
		err := f.asSystem(t, a, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, sql)
			return err
		})
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" || !strings.Contains(pgErr.Message, "permission denied") {
			t.Errorf("%s as app_runtime: err = %v, want permission denied", sql, err)
		}
	}
}

// EnsureDefaultTiers writes the four defaults once, with perks in the given locale, and
// leaves a studio's own tiers alone.
func TestEnsureDefaultTiers(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "studio-a")
	b := f.tenant(t, "studio-b")
	for range 2 {
		if err := f.svc.EnsureDefaultTiers(ctx, a, "pt-PT"); err != nil {
			t.Fatal(err)
		}
	}
	tiers := f.tiers(t, a)
	want := vip.DefaultTiers("pt-PT")
	if len(tiers) != len(want) {
		t.Fatalf("%d tiers, want %d", len(tiers), len(want))
	}
	for i, w := range want {
		g := tiers[i]
		if int(g.Rank) != w.Rank || g.Name != w.Name || int(g.MinScore) != w.MinScore || int(g.DiscountPct) != w.DiscountPct || g.Perks != w.Perks {
			t.Errorf("tier %d = %+v, want %+v", i, g, w)
		}
	}

	if err := f.runner.WithTenant(ctx, rls.System(b), func(q *sqlc.Queries) error {
		return q.InsertVipTier(ctx, sqlc.InsertVipTierParams{TenantID: b, Rank: 1, Name: "Amigo", MinScore: 10})
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.EnsureDefaultTiers(ctx, b, "en"); err != nil {
		t.Fatal(err)
	}
	if tiers := f.tiers(t, b); len(tiers) != 1 || tiers[0].Name != "Amigo" {
		t.Fatalf("a studio's own tiers after EnsureDefaultTiers = %+v, want only Amigo", tiers)
	}
}

func (f fixture) tiers(t *testing.T, tenantID uuid.UUID) []sqlc.VipTier {
	t.Helper()
	ctx := context.Background()
	var out []sqlc.VipTier
	if err := f.runner.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		var err error
		out, err = q.ListVipTiers(ctx)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return out
}
