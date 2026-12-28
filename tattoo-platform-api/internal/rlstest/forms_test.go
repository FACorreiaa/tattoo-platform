package rlstest

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// TestGuestAndForms: a guest sees the form of their own session and not that of another artist's,
// and cannot write one for a session they do not see, which its foreign key alone would allow. The
// fixture's insert proves less: another table refuses it first.
func TestGuestAndForms(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	a, _ := seedTenantPair(t, d)
	g := seedGuest(t, d, a)
	guest := rls.Scope{TenantID: a, UserID: g, Role: rls.RoleGuest}
	var own, other uuid.UUID
	err := rls.New(d.Runtime).WithTenant(ctx, rls.System(a), func(q *sqlc.Queries) error {
		var err error
		if own, err = fixtureAppointment(ctx, q, a, g); err != nil {
			return err
		}
		other, err = fixtureAppointment(ctx, q, a, uuid.Nil)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	insert := func(s rls.Scope, appointment uuid.UUID) error {
		return inScopeTx(t, d.Runtime, s, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO appointment_forms (tenant_id, appointment_id, adult, policy_version, submitted_at)
				VALUES ($1, $2, true, 0, now())`, a, appointment)
			return err
		})
	}
	if err := insert(guest, other); !isRLSViolation(err) {
		t.Errorf("a guest's form for another artist's session: err = %v, want a row-level security violation", err)
	}
	if err := insert(guest, own); err != nil {
		t.Errorf("a guest's form for their own session: %v", err)
	}
	err = rls.New(d.Runtime).WithTenant(ctx, rls.System(a), func(q *sqlc.Queries) error {
		for _, appointment := range []uuid.UUID{own, other} {
			if _, err := q.PutAppointmentForm(ctx, sqlc.PutAppointmentFormParams{TenantID: a, AppointmentID: appointment, SubmittedAt: time.Now()}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := countIn(t, d.Runtime, guest, "appointment_forms"); n != 1 {
		t.Errorf("the guest sees %d forms, want their own", n)
	}
	if n := countIn(t, d.Runtime, rls.Scope{TenantID: a, UserID: g, Role: rls.RoleGuestInactive}, "appointment_forms"); n != 0 {
		t.Errorf("an inactive guest sees %d forms, want none", n)
	}
}
