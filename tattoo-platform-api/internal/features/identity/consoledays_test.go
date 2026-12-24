package identity_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
)

func (f fixture) consoleDay(t *testing.T, tenantID, userID uuid.UUID, day time.Time) {
	t.Helper()
	ctx := context.Background()
	if err := f.runner.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		return q.InsertConsoleDay(ctx, sqlc.InsertConsoleDayParams{TenantID: tenantID, UserID: userID, Day: day})
	}); err != nil {
		t.Fatal(err)
	}
}

// consoleDays are the studio's console days, oldest first.
func (f fixture) consoleDays(t *testing.T, tenantID uuid.UUID) []string {
	t.Helper()
	ctx := context.Background()
	tx, err := f.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, tenantID.String()); err != nil {
		t.Fatal(err)
	}
	var out []string
	if err := tx.QueryRow(ctx, `SELECT coalesce(array_agg(day::text ORDER BY day), '{}') FROM console_days`).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

// A day counts once per person, in the studio's own calendar, however often they come back and
// whichever process they reach.
func TestRecordConsoleDay(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	tn := f.tenant(t, "days", "pt-PT")
	f.exec(t, `UPDATE tenants SET time_zone = 'America/Sao_Paulo' WHERE id = $1`, tn.ID)
	ana, rui := f.user(t, "ana@example.com", nil), f.user(t, "rui@example.com", nil)
	use := func(user uuid.UUID, role string, at time.Time) {
		f.clock.set(at)
		f.svc.RecordConsoleDay(ctx, tenancy.Principal{UserID: user, TenantID: tn.ID, Role: role})
	}
	// 02:30 UTC on the 23rd is still the 22nd in São Paulo; 03:30 is not.
	use(ana.ID, "owner", time.Date(2026, 12, 23, 2, 30, 0, 0, time.UTC))
	use(ana.ID, "owner", time.Date(2026, 12, 23, 2, 45, 0, 0, time.UTC))
	use(ana.ID, "owner", time.Date(2026, 12, 23, 3, 30, 0, 0, time.UTC))
	use(rui.ID, "artist", time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC))
	use(rui.ID, "assistant", time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC))
	f.consoleDay(t, tn.ID, ana.ID, time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)) // another process wrote it
	use(ana.ID, "owner", time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC))
	if got, want := f.consoleDays(t, tn.ID), []string{"2026-12-22", "2026-12-23", "2026-12-23", "2026-12-24", "2026-12-25"}; !slices.Equal(got, want) {
		t.Errorf("days = %v, want %v", got, want)
	}
}

// A guest artist's days are not the studio's use, and nobody's without a studio.
func TestRecordConsoleDayStaffOnly(t *testing.T) {
	f := newFixture(t)
	tn := f.tenant(t, "days", "pt-PT")
	u := f.user(t, "ana@example.com", nil)
	f.svc.RecordConsoleDay(context.Background(), tenancy.Principal{UserID: u.ID, TenantID: tn.ID, Role: "guest", GuestActive: true})
	f.svc.RecordConsoleDay(context.Background(), tenancy.Principal{UserID: u.ID})
	if got := f.consoleDays(t, tn.ID); len(got) != 0 {
		t.Errorf("days = %v, want none", got)
	}
}
