package rlstest

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// TestGuestCannotTouchReminders: a guest cannot write a reminder of their own session, or see
// one. The fixture's insert proves less: another table refuses it first.
func TestGuestCannotTouchReminders(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	a, _ := seedTenantPair(t, d)
	g := seedGuest(t, d, a)
	guest := rls.Scope{TenantID: a, UserID: g, Role: rls.RoleGuest}
	var appointment uuid.UUID
	err := rls.New(d.Runtime).WithTenant(ctx, rls.System(a), func(q *sqlc.Queries) error {
		var err error
		appointment, err = fixtureAppointment(ctx, q, a, g)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	insert := func(s rls.Scope) error {
		return inScopeTx(t, d.Runtime, s, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO appointment_reminders (tenant_id, appointment_id, kind, starts_at, state)
				VALUES ($1, $2, 'h24', now(), 'to_send')`, a, appointment)
			return err
		})
	}
	if err := insert(guest); !isRLSViolation(err) {
		t.Errorf("a guest's insert: err = %v, want a row-level security violation", err)
	}
	if err := insert(rls.System(a)); err != nil {
		t.Fatal(err)
	}
	if n := countIn(t, d.Runtime, guest, "appointment_reminders"); n != 0 {
		t.Errorf("the guest sees %d reminders, want none", n)
	}
}
