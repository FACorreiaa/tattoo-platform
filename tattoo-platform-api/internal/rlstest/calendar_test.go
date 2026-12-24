package rlstest

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// TestGuestCannotTouchCalendarEvents: a guest cannot note that their own session is in a
// calendar, or see that it is. The fixture's insert proves less: another table refuses it first.
func TestGuestCannotTouchCalendarEvents(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	a, _ := seedTenantPair(t, d)
	g := seedGuest(t, d, a)
	guest := rls.Scope{TenantID: a, UserID: g, Role: rls.RoleGuest}
	var appointment, connection uuid.UUID
	err := rls.New(d.Runtime).WithTenant(ctx, rls.System(a), func(q *sqlc.Queries) error {
		var err error
		if appointment, err = fixtureAppointment(ctx, q, a, g); err != nil {
			return err
		}
		connection, err = fixtureCalendarConnection(ctx, q, a, uuid.Nil)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	const insert = `INSERT INTO calendar_events (tenant_id, appointment_id, connection_id, synced_revision) VALUES ($1, $2, $3, 1)`
	err = inScopeTx(t, d.Runtime, guest, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insert, a, appointment, connection)
		return err
	})
	if !isRLSViolation(err) {
		t.Errorf("a guest's insert: err = %v, want a row-level security violation", err)
	}
	err = rls.New(d.Runtime).WithTenant(ctx, rls.System(a), func(q *sqlc.Queries) error {
		return q.SetCalendarEvent(ctx, sqlc.SetCalendarEventParams{TenantID: a, AppointmentID: appointment, ConnectionID: connection, SyncedRevision: 1})
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := countIn(t, d.Runtime, guest, "calendar_events"); n != 0 {
		t.Errorf("the guest sees %d calendar events, want none", n)
	}
}

// TestCalendarConnectionChecks: an active connection has a token, a sign-in under way has an
// end, and an artist has one connection in a studio.
func TestCalendarConnectionChecks(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	tenant, _ := seedTenantPair(t, d)
	user := seedGuest(t, d, tenant)
	for _, c := range []struct{ name, sql, code, want string }{
		{"active with a token", `INSERT INTO calendar_connections (tenant_id, user_id, status, token_sealed) VALUES ($1, $2, 'active', 'x')`, "", ""},
		{"active without one", `INSERT INTO calendar_connections (tenant_id, user_id, status) VALUES ($1, $2, 'active')`, "23514", "calendar_connections_active_token"},
		{"a state with no end", `INSERT INTO calendar_connections (tenant_id, user_id, state_hash) VALUES ($1, $2, 'x')`, "23514", "calendar_connections_state_expires"},
		{"another status", `INSERT INTO calendar_connections (tenant_id, user_id, status) VALUES ($1, $2, 'off')`, "23514", "calendar_connections_status_check"},
		{"two of one artist", `INSERT INTO calendar_connections (tenant_id, user_id) VALUES ($1, $2), ($1, $2)`, "23505", "calendar_connections_tenant_id_user_id_key"},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := inScopeTx(t, d.Runtime, rls.System(tenant), func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, c.sql, tenant, user)
				return err
			})
			if c.want == "" {
				if err != nil {
					t.Fatalf("err = %v, want the row accepted", err)
				}
				return
			}
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != c.code || pgErr.ConstraintName != c.want {
				t.Fatalf("err = %v, want SQLSTATE %s of %s", err, c.code, c.want)
			}
		})
	}
}
