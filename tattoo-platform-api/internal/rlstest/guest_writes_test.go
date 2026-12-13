package rlstest

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// The write guards of db/migrations/00007_guest_write_guards.sql. RLS shows a guest their
// own client_artists and guest_spots rows and lets them write rows that are theirs; these
// tests prove the triggers narrow those writes to the two a guest may make: assign
// themselves to a client they create in the same transaction, and accept an invitation.

// isGuardViolation reports a 42501 raised by one of the 00007 triggers, whose message
// contains fragment. A row-level security refusal has the same code but another message.
func isGuardViolation(err error, fragment string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "42501" && strings.Contains(pgErr.Message, fragment)
}

const (
	assignGuard     = "client created in the same transaction"
	assignEditGuard = "only staff may change or remove client assignments"
	spotGuard       = "a guest may only accept an invited spot"
	createdAtGuard  = "only staff may set clients.created_at"
)

// guestWriteWorld is one studio with a guest G, an existing client and spots of G's.
type guestWriteWorld struct {
	d        testdb.DB
	r        *rls.Runner
	tenant   uuid.UUID
	guest    rls.Scope // active guest G
	inactive rls.Scope // G outside every window
	client   uuid.UUID // created by staff, not assigned to G
}

func newGuestWriteWorld(t *testing.T) guestWriteWorld {
	t.Helper()
	d := testdb.New(t)
	a, _ := seedTenantPair(t, d)
	g := seedGuest(t, d, a)
	w := guestWriteWorld{
		d: d, r: rls.New(d.Runtime), tenant: a,
		guest:    rls.Scope{TenantID: a, UserID: g, Role: rls.RoleGuest},
		inactive: rls.Scope{TenantID: a, UserID: g, Role: rls.RoleGuestInactive},
	}
	w.client = w.staffClient(t)
	return w
}

// staffClient creates an unassigned client as the system scope.
func (w guestWriteWorld) staffClient(t *testing.T) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := w.r.WithTenant(context.Background(), rls.System(w.tenant), func(q *sqlc.Queries) error {
		c, err := q.CreateClient(context.Background(), sqlc.CreateClientParams{TenantID: w.tenant, Name: "Existing"})
		id = c.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

// spot creates a spot of G's with status, as the system scope.
func (w guestWriteWorld) spot(t *testing.T, status string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var id uuid.UUID
	if err := w.r.WithTenant(ctx, rls.System(w.tenant), func(q *sqlc.Queries) error {
		s, err := q.CreateGuestSpot(ctx, sqlc.CreateGuestSpotParams{
			TenantID: w.tenant, UserID: w.guest.UserID, GuestName: "G",
			StartsOn: time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC), EndsOn: time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC),
		})
		id = s.ID
		if err == nil && status == "cancelled" {
			_, err = q.CancelGuestSpot(ctx, s.ID)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

// exec runs sql in scope s in a transaction that commits, so a deferred trigger runs too.
func (w guestWriteWorld) exec(t *testing.T, s rls.Scope, sql string, args ...any) error {
	t.Helper()
	ctx := context.Background()
	tx, err := w.d.Runtime.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	setScope(t, tx, s)
	if _, err := tx.Exec(ctx, sql, args...); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (w guestWriteWorld) clientIDs(t *testing.T, s rls.Scope) []uuid.UUID {
	t.Helper()
	return idsIn(t, w.d, s, fixture{table: "clients"})
}

func (w guestWriteWorld) spotStatus(t *testing.T, id uuid.UUID) (status string, endsOn time.Time) {
	t.Helper()
	if err := inTenantTx(t, w.d.Runtime, w.tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), "SELECT status, ends_on FROM guest_spots WHERE id = $1", id).Scan(&status, &endsOn)
	}); err != nil {
		t.Fatal(err)
	}
	return status, endsOn
}

// TestGuestCannotAssignThemselvesToAnExistingClient: RLS lets a guest insert their own
// client_artists row, and the deferred foreign key is an RI check that RLS does not
// cover, so only the 00007 constraint trigger stops this. It runs at COMMIT, where the
// transaction-local app.role is still guest: the insert itself succeeds, and the commit
// fails.
func TestGuestCannotAssignThemselvesToAnExistingClient(t *testing.T) {
	w := newGuestWriteWorld(t)
	ctx := context.Background()

	inserted := false
	err := w.r.WithTenant(ctx, w.guest, func(q *sqlc.Queries) error {
		if err := q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: w.tenant, ClientID: w.client, UserID: w.guest.UserID}); err != nil {
			return err
		}
		inserted = true
		return nil
	})
	if !inserted {
		t.Fatalf("the insert itself failed (%v); want it to pass RLS and fail only at commit", err)
	}
	if !isGuardViolation(err, assignGuard) || !strings.Contains(err.Error(), "rls: commit") {
		t.Fatalf("err = %v, want the 00007 guard failing the commit with 42501", err)
	}
	if ids := w.clientIDs(t, w.guest); len(ids) != 0 {
		t.Fatalf("guest sees clients %v after the refused self-assignment, want none", ids)
	}
	if n := countAs(t, w.d.Runtime, w.tenant, "client_artists"); n != 0 {
		t.Fatalf("client_artists has %d rows, want 0", n)
	}

	// guest_inactive is refused by RLS before the trigger matters.
	err = w.r.WithTenant(ctx, w.inactive, func(q *sqlc.Queries) error {
		return q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: w.tenant, ClientID: w.client, UserID: w.guest.UserID})
	})
	if !isRLSViolation(err) {
		t.Fatalf("inactive guest self-assigning: err = %v, want a row-level security violation", err)
	}
}

// TestGuestCreatesClientWithOwnAssignment: the path clients.Service.Create will use
// (ruling 6) still works: the assignment first, then the new client, one transaction.
func TestGuestCreatesClientWithOwnAssignment(t *testing.T) {
	w := newGuestWriteWorld(t)
	ctx := context.Background()
	id := uuid.New()
	if err := w.r.WithTenant(ctx, w.guest, func(q *sqlc.Queries) error {
		if err := q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: w.tenant, ClientID: id, UserID: w.guest.UserID}); err != nil {
			return err
		}
		_, err := q.CreateClientWithID(ctx, sqlc.CreateClientWithIDParams{TenantID: w.tenant, ID: id, Name: "Mine"})
		return err
	}); err != nil {
		t.Fatalf("guest creating a client with their own assignment: %v", err)
	}
	if ids := w.clientIDs(t, w.guest); len(ids) != 1 || ids[0] != id {
		t.Fatalf("guest sees %v, want only their new client %s", ids, id)
	}
}

// TestGuestCannotForgeClientCreatedAt: the same-transaction test reads clients.created_at,
// so a guest may neither choose it on insert nor change it on update.
func TestGuestCannotForgeClientCreatedAt(t *testing.T) {
	w := newGuestWriteWorld(t)
	ctx := context.Background()

	id := uuid.New()
	err := w.exec(t, w.guest, `
		WITH a AS (INSERT INTO client_artists (tenant_id, client_id, user_id) VALUES ($1, $2, $3))
		INSERT INTO clients (tenant_id, id, name, created_at) VALUES ($1, $2, 'Backdated', now() - interval '1 day')`,
		w.tenant, id, w.guest.UserID)
	if !isGuardViolation(err, createdAtGuard) {
		t.Fatalf("guest inserting a client with created_at: err = %v, want the 00007 guard", err)
	}

	// A guest's own client, then an attempt to move its created_at.
	mine := uuid.New()
	if err := w.r.WithTenant(ctx, w.guest, func(q *sqlc.Queries) error {
		if err := q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: w.tenant, ClientID: mine, UserID: w.guest.UserID}); err != nil {
			return err
		}
		_, err := q.CreateClientWithID(ctx, sqlc.CreateClientWithIDParams{TenantID: w.tenant, ID: mine, Name: "Mine"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.exec(t, w.guest, `UPDATE clients SET created_at = now() WHERE id = $1`, mine); !isGuardViolation(err, createdAtGuard) {
		t.Fatalf("guest changing created_at: err = %v, want the 00007 guard", err)
	}
	if err := w.exec(t, w.guest, `UPDATE clients SET name = 'Renamed' WHERE id = $1`, mine); err != nil {
		t.Fatalf("guest renaming their own client: %v", err)
	}

	// Staff may set it.
	if err := w.exec(t, rls.System(w.tenant), `UPDATE clients SET created_at = now() - interval '2 days' WHERE id = $1`, w.client); err != nil {
		t.Fatalf("system setting created_at: %v", err)
	}
}

// TestGuestCannotEditOrRemoveAssignments: a guest's own client_artists row is theirs to
// see, not to move or delete.
func TestGuestCannotEditOrRemoveAssignments(t *testing.T) {
	w := newGuestWriteWorld(t)
	if err := w.exec(t, rls.System(w.tenant), `INSERT INTO client_artists (tenant_id, client_id, user_id) VALUES ($1, $2, $3)`,
		w.tenant, w.client, w.guest.UserID); err != nil {
		t.Fatalf("system assigning the guest: %v", err)
	}
	other := w.staffClient(t)
	if err := w.exec(t, w.guest, `UPDATE client_artists SET client_id = $1 WHERE client_id = $2`, other, w.client); !isGuardViolation(err, assignEditGuard) {
		t.Fatalf("guest moving their assignment: err = %v, want the 00007 guard", err)
	}
	if err := w.exec(t, w.guest, `DELETE FROM client_artists WHERE client_id = $1`, w.client); !isGuardViolation(err, assignEditGuard) {
		t.Fatalf("guest deleting their assignment: err = %v, want the 00007 guard", err)
	}
	if ids := w.clientIDs(t, w.guest); len(ids) != 1 || ids[0] != w.client {
		t.Fatalf("guest sees %v, want the client staff assigned (%s)", ids, w.client)
	}
	// Staff may do both.
	if err := w.exec(t, rls.System(w.tenant), `DELETE FROM client_artists WHERE client_id = $1`, w.client); err != nil {
		t.Fatalf("system unassigning: %v", err)
	}
}

// TestGuestSpotWrites: a guest, active or not, may only move their own spot from invited
// to confirmed, with nothing else changed.
func TestGuestSpotWrites(t *testing.T) {
	w := newGuestWriteWorld(t)
	ctx := context.Background()

	t.Run("insert", func(t *testing.T) {
		for _, s := range []rls.Scope{w.guest, w.inactive} {
			err := w.r.WithTenant(ctx, s, func(q *sqlc.Queries) error {
				_, err := q.CreateGuestSpot(ctx, sqlc.CreateGuestSpotParams{
					TenantID: w.tenant, UserID: w.guest.UserID, GuestName: "Self",
					StartsOn: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), EndsOn: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
				})
				return err
			})
			if !isGuardViolation(err, spotGuard) {
				t.Errorf("%s inserting their own spot: err = %v, want the 00007 guard", s.Role, err)
			}
		}
	})

	t.Run("stretch ends_on", func(t *testing.T) {
		id := w.spot(t, "invited")
		for _, s := range []rls.Scope{w.guest, w.inactive} {
			err := w.exec(t, s, `UPDATE guest_spots SET ends_on = ends_on + 30 WHERE id = $1`, id)
			if !isGuardViolation(err, spotGuard) {
				t.Errorf("%s stretching ends_on: err = %v, want the 00007 guard", s.Role, err)
			}
		}
		// Accepting and stretching in one statement is refused too.
		err := w.exec(t, w.guest, `UPDATE guest_spots SET status = 'confirmed', ends_on = ends_on + 30 WHERE id = $1`, id)
		if !isGuardViolation(err, spotGuard) {
			t.Errorf("accept and stretch: err = %v, want the 00007 guard", err)
		}
		if status, _ := w.spotStatus(t, id); status != "invited" {
			t.Errorf("status = %s after refused writes, want invited", status)
		}
	})

	t.Run("reconfirm a cancelled spot", func(t *testing.T) {
		id := w.spot(t, "cancelled")
		for _, s := range []rls.Scope{w.guest, w.inactive} {
			err := w.exec(t, s, `UPDATE guest_spots SET status = 'confirmed', cancelled_at = NULL WHERE id = $1`, id)
			if !isGuardViolation(err, spotGuard) {
				t.Errorf("%s re-confirming: err = %v, want the 00007 guard", s.Role, err)
			}
			err = w.exec(t, s, `UPDATE guest_spots SET status = 'confirmed' WHERE id = $1`, id)
			if !isGuardViolation(err, spotGuard) {
				t.Errorf("%s re-confirming (status only): err = %v, want the 00007 guard", s.Role, err)
			}
		}
	})

	t.Run("delete", func(t *testing.T) {
		id := w.spot(t, "invited")
		if err := w.exec(t, w.inactive, `DELETE FROM guest_spots WHERE id = $1`, id); !isGuardViolation(err, spotGuard) {
			t.Errorf("guest deleting their spot: err = %v, want the 00007 guard", err)
		}
	})

	t.Run("accept", func(t *testing.T) {
		for _, s := range []rls.Scope{w.guest, w.inactive} {
			id := w.spot(t, "invited")
			var n int64
			if err := w.r.WithTenant(ctx, s, func(q *sqlc.Queries) error {
				var err error
				n, err = q.AcceptGuestSpot(ctx, id)
				return err
			}); err != nil || n != 1 {
				t.Fatalf("%s accepting: %d rows, %v", s.Role, n, err)
			}
			if status, _ := w.spotStatus(t, id); status != "confirmed" {
				t.Fatalf("%s accepted, status = %s", s.Role, status)
			}
		}
	})

	t.Run("staff unaffected", func(t *testing.T) {
		id := w.spot(t, "cancelled")
		for _, s := range []rls.Scope{rls.System(w.tenant), {TenantID: w.tenant, UserID: uuid.New(), Role: rls.RoleOwner}} {
			if err := w.exec(t, s, `UPDATE guest_spots SET status = 'confirmed', cancelled_at = NULL, ends_on = ends_on + 1 WHERE id = $1`, id); err != nil {
				t.Errorf("%s editing a spot: %v", s.Role, err)
			}
		}
		if status, endsOn := w.spotStatus(t, id); status != "confirmed" || !endsOn.Equal(time.Date(2026, 10, 22, 0, 0, 0, 0, time.UTC)) {
			t.Errorf("after staff edits: %s, %s", status, endsOn)
		}
		if err := w.exec(t, rls.Scope{TenantID: w.tenant, UserID: uuid.New(), Role: rls.RoleOwner}, `DELETE FROM guest_spots WHERE id = $1`, id); err != nil {
			t.Errorf("owner deleting a spot: %v", err)
		}
		// Staff assigning the guest to an existing client commits.
		if err := w.r.WithTenant(ctx, rls.Scope{TenantID: w.tenant, UserID: uuid.New(), Role: rls.RoleOwner}, func(q *sqlc.Queries) error {
			return q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: w.tenant, ClientID: w.client, UserID: w.guest.UserID})
		}); err != nil {
			t.Errorf("owner assigning the guest to an existing client: %v", err)
		}
	})
}

// TestClientEventsGuestWrites proves client_events' own policy, which the fixture cannot
// reach (its client insert is refused first): a guest may insert an event for a client
// assigned to them and for no other, another studio may not insert one carrying this
// studio's id, and nobody, a guest included, may change or remove an event.
func TestClientEventsGuestWrites(t *testing.T) {
	w := newGuestWriteWorld(t)
	ctx := context.Background()
	mine := uuid.New()
	if err := w.r.WithTenant(ctx, rls.System(w.tenant), func(q *sqlc.Queries) error {
		if err := q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: w.tenant, ClientID: mine, UserID: w.guest.UserID}); err != nil {
			return err
		}
		_, err := q.CreateClientWithID(ctx, sqlc.CreateClientWithIDParams{TenantID: w.tenant, ID: mine, Name: "Mine"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	const insert = `INSERT INTO client_events (tenant_id, client_id, kind, occurred_at) VALUES ($1, $2, 'reply', now())`

	if err := w.exec(t, w.guest, insert, w.tenant, w.client); !isRLSViolation(err) {
		t.Errorf("guest inserting an event for an unassigned client: err = %v, want a row-level security violation", err)
	}
	if err := w.exec(t, w.inactive, insert, w.tenant, mine); !isRLSViolation(err) {
		t.Errorf("inactive guest inserting an event: err = %v, want a row-level security violation", err)
	}
	other := seedTenant(t, w.d, "other-"+strings.ReplaceAll(uuid.NewString(), "-", "")[:8])
	if err := w.exec(t, rls.System(other), insert, w.tenant, w.client); !isRLSViolation(err) {
		t.Errorf("another studio inserting an event with this studio's id: err = %v, want a row-level security violation", err)
	}
	if err := w.exec(t, w.guest, insert, w.tenant, mine); err != nil {
		t.Fatalf("guest inserting an event for their own client: %v", err)
	}
	for _, sql := range []string{`UPDATE client_events SET kind = 'session'`, `DELETE FROM client_events`} {
		if err := w.exec(t, w.guest, sql); !isPermissionDenied(err) {
			t.Errorf("guest: %s: err = %v, want permission denied", sql, err)
		}
	}
	if n := countIn(t, w.d.Runtime, rls.System(w.tenant), "client_events"); n != 1 {
		t.Fatalf("%d events, want the guest's 1", n)
	}
}

// TestConsentsGuestWrites: consents is scoped through client_artists, exactly as
// client_events. A guest records consent only for a client assigned to them, an inactive
// guest and another studio record none, and nobody on app_runtime edits or deletes one:
// the table is append-only.
func TestConsentsGuestWrites(t *testing.T) {
	w := newGuestWriteWorld(t)
	ctx := context.Background()
	mine := uuid.New()
	if err := w.r.WithTenant(ctx, rls.System(w.tenant), func(q *sqlc.Queries) error {
		if err := q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: w.tenant, ClientID: mine, UserID: w.guest.UserID}); err != nil {
			return err
		}
		_, err := q.CreateClientWithID(ctx, sqlc.CreateClientWithIDParams{TenantID: w.tenant, ID: mine, Name: "Mine"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	const insert = `INSERT INTO consents (tenant_id, client_id, channel, status, proof, wording_version)
		VALUES ($1, $2, 'email', 'granted', 'Paper form', 'consent-v1')`

	if err := w.exec(t, w.guest, insert, w.tenant, w.client); !isRLSViolation(err) {
		t.Errorf("guest recording consent for an unassigned client: err = %v, want a row-level security violation", err)
	}
	if err := w.exec(t, w.inactive, insert, w.tenant, mine); !isRLSViolation(err) {
		t.Errorf("inactive guest recording consent: err = %v, want a row-level security violation", err)
	}
	other := seedTenant(t, w.d, "other-"+strings.ReplaceAll(uuid.NewString(), "-", "")[:8])
	if err := w.exec(t, rls.System(other), insert, w.tenant, w.client); !isRLSViolation(err) {
		t.Errorf("another studio recording consent with this studio's id: err = %v, want a row-level security violation", err)
	}
	if err := w.exec(t, w.guest, insert, w.tenant, mine); err != nil {
		t.Fatalf("guest recording consent for their own client: %v", err)
	}
	for _, s := range []rls.Scope{w.guest, rls.System(w.tenant)} {
		for _, sql := range []string{`UPDATE consents SET status = 'withdrawn'`, `DELETE FROM consents`} {
			if err := w.exec(t, s, sql); !isPermissionDenied(err) {
				t.Errorf("%s: %s: err = %v, want permission denied", s.Role, sql, err)
			}
		}
	}
	if n := countIn(t, w.d.Runtime, rls.System(w.tenant), "consents"); n != 1 {
		t.Fatalf("%d consents, want the guest's 1", n)
	}
}

// TestUnsubscribeTokensPrivileges: unsubscribe_tokens is global (no RLS) and holds ids
// only. app_runtime may read and insert tokens and stamp used_at, nothing else: a token
// never moves to another client, studio or channel, and is never deleted by the API (it
// goes with its client, by the cascade).
func TestUnsubscribeTokensPrivileges(t *testing.T) {
	w := newGuestWriteWorld(t)
	ctx := context.Background()
	hash := make([]byte, 32)
	hash[0] = 1
	if _, err := w.d.Runtime.Exec(ctx,
		`INSERT INTO unsubscribe_tokens (token_hash, studio_id, client_id, channel) VALUES ($1, $2, $3, 'email')`,
		hash, w.tenant, w.client); err != nil {
		t.Fatalf("app_runtime inserting a token: %v", err)
	}
	if _, err := w.d.Runtime.Exec(ctx, `UPDATE unsubscribe_tokens SET used_at = now() WHERE token_hash = $1`, hash); err != nil {
		t.Fatalf("app_runtime stamping used_at: %v", err)
	}
	other := seedTenant(t, w.d, "other-"+strings.ReplaceAll(uuid.NewString(), "-", "")[:8])
	for _, tc := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE unsubscribe_tokens SET client_id = $1`, []any{uuid.New()}},
		{`UPDATE unsubscribe_tokens SET studio_id = $1`, []any{other}},
		{`UPDATE unsubscribe_tokens SET channel = 'whatsapp'`, nil},
		{`UPDATE unsubscribe_tokens SET token_hash = $1`, []any{make([]byte, 32)}},
		{`DELETE FROM unsubscribe_tokens`, nil},
	} {
		if _, err := w.d.Runtime.Exec(ctx, tc.sql, tc.args...); !isPermissionDenied(err) {
			t.Errorf("%s: err = %v, want permission denied", tc.sql, err)
		}
	}
	// The token must name a client of its studio.
	if _, err := w.d.Runtime.Exec(ctx,
		`INSERT INTO unsubscribe_tokens (token_hash, studio_id, client_id, channel) VALUES ($1, $2, $3, 'email')`,
		append(make([]byte, 31), 2), other, w.client); err == nil {
		t.Error("a token naming another studio's client was inserted, want a foreign key error")
	}
	var n int
	if err := w.d.Runtime.QueryRow(ctx, `SELECT count(*) FROM unsubscribe_tokens WHERE used_at IS NOT NULL`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("%d used tokens (err %v), want 1", n, err)
	}
}
