package rlstest

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// TestOnlySystemDeletesAppointments: app_runtime may delete from appointments, but only as
// the system role, which is how jobs run (db/migrations/00023_booking.sql). The policy
// filters, so a refused DELETE is 0 rows and not an error.
func TestOnlySystemDeletesAppointments(t *testing.T) {
	d := testdb.New(t)
	a, b := seedTenantPair(t, d)
	g := seedGuest(t, d, a)
	var id uuid.UUID
	err := rls.New(d.Runtime).WithTenant(context.Background(), rls.System(a), func(q *sqlc.Queries) error {
		var err error
		id, err = fixtureAppointment(context.Background(), q, a, g) // the guest's own session
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// deleted is how many sessions s deletes; inScopeTx then rolls it back.
	deleted := func(s rls.Scope) int64 {
		var n int64
		if err := inScopeTx(t, d.Runtime, s, func(tx pgx.Tx) error {
			tag, err := tx.Exec(context.Background(), `DELETE FROM appointments WHERE id = $1`, id)
			n = tag.RowsAffected()
			return err
		}); err != nil {
			t.Fatalf("delete as %q: %v", s.Role, err)
		}
		return n
	}
	for _, role := range []rls.Role{rls.RoleOwner, rls.RoleArtist, rls.RoleAssistant, rls.RoleGuest, rls.RoleGuestInactive, ""} {
		if n := deleted(rls.Scope{TenantID: a, UserID: g, Role: role}); n != 0 {
			t.Errorf("role %q deletes %d sessions, want 0", role, n)
		}
	}
	if n := deleted(rls.System(b)); n != 0 {
		t.Errorf("another studio's system scope deletes %d sessions, want 0", n)
	}
	if n := deleted(rls.System(a)); n != 1 {
		t.Errorf("system deletes %d sessions, want 1", n)
	}
}

// TestGuestCannotMintLink: a guest who sees a session cannot add a private link to it, or
// see one. The fixture's insert proves less: appointments refuses it first.
func TestGuestCannotMintLink(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	a, _ := seedTenantPair(t, d)
	g := seedGuest(t, d, a)
	guest := rls.Scope{TenantID: a, UserID: g, Role: rls.RoleGuest}
	var id uuid.UUID
	err := rls.New(d.Runtime).WithTenant(ctx, rls.System(a), func(q *sqlc.Queries) error {
		var err error
		id, err = fixtureAppointment(ctx, q, a, g)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := countIn(t, d.Runtime, guest, appointmentsTable); n != 1 {
		t.Fatalf("the guest sees %d sessions, want their own", n)
	}
	err = inScopeTx(t, d.Runtime, guest, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO appointment_links (tenant_id, token_hash, appointment_id) VALUES ($1, $2, $3)`, a, []byte("x"), id)
		return err
	})
	if !isRLSViolation(err) {
		t.Errorf("a guest minting a link to their own session: err = %v, want a row-level security violation", err)
	}
}

// TestStudioPoliciesChecks pins the CHECKs on a studio's policies, which hold for a write
// that is not the service's too.
func TestStudioPoliciesChecks(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	tenant, _ := seedTenantPair(t, d)
	user := seedGuest(t, d, tenant)
	long := strings.Repeat("ã", 2000)
	cases := []struct {
		name    string
		version int
		texts   [4]string // deposit, cancellation, pre_care, aftercare
		age     int
		want    string // the constraint that refuses the row; "" means it is accepted
	}{
		{"nothing said", 1, [4]string{}, 0, ""},
		{"the longest texts and the highest age", 1, [4]string{long, long, long, long}, 99, ""},
		{"version 0", 0, [4]string{}, 0, "studio_policies_version_check"},
		{"2001 characters of deposit", 1, [4]string{long + "a"}, 0, "studio_policies_deposit_check"},
		{"2001 characters of cancellation", 1, [4]string{1: long + "a"}, 0, "studio_policies_cancellation_check"},
		{"2001 characters of pre-care", 1, [4]string{2: long + "a"}, 0, "studio_policies_pre_care_check"},
		{"2001 characters of aftercare", 1, [4]string{3: long + "a"}, 0, "studio_policies_aftercare_check"},
		{"a negative age", 1, [4]string{}, -1, "studio_policies_min_age_check"},
		{"age 100", 1, [4]string{}, 100, "studio_policies_min_age_check"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := inScopeTx(t, d.Owner, rls.System(tenant), func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `INSERT INTO studio_policies
					(tenant_id, version, deposit, cancellation, pre_care, aftercare, min_age, created_by)
					VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
					tenant, c.version, c.texts[0], c.texts[1], c.texts[2], c.texts[3], c.age, user)
				return err
			})
			if c.want == "" {
				if err != nil {
					t.Fatalf("err = %v, want the row accepted", err)
				}
				return
			}
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "23514" || pgErr.ConstraintName != c.want {
				t.Fatalf("err = %v, want a check violation of %s", err, c.want)
			}
		})
	}
}
