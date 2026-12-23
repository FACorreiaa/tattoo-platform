package rlstest

import (
	"context"
	"errors"
	"slices"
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

// TestPortfolioGuestWrites proves the guest policies of media, posts and post_media beyond
// what the fixtures reach (a refused post_media fixture is refused by media's policy). A
// guest uploads media and writes posts only as themselves, cannot hand their post to
// someone else, cannot change or remove a staff post, and links only their own media, only
// into their own posts. An inactive guest and another studio write none of the three.
func TestPortfolioGuestWrites(t *testing.T) {
	w := newGuestWriteWorld(t)
	ctx := context.Background()
	g := w.guest.UserID
	staffUser, err := sqlc.New(w.d.Owner).CreateUser(ctx, sqlc.CreateUserParams{Email: "staff-" + uuid.NewString() + "@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	staff := staffUser.ID
	other := rls.System(seedTenant(t, w.d, "other-"+strings.ReplaceAll(uuid.NewString(), "-", "")[:8]))

	var staffMedia, staffPost uuid.UUID
	if err := w.r.WithTenant(ctx, rls.System(w.tenant), func(q *sqlc.Queries) error {
		var err error
		if staffMedia, err = fixtureMedia(ctx, q, w.tenant, staff); err != nil {
			return err
		}
		staffPost, err = fixturePost(ctx, q, w.tenant, staff)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	const (
		insertMedia     = `INSERT INTO media (tenant_id, kind, content_type, bytes, created_by) VALUES ($1, 'post', 'image/jpeg', 1, $2)`
		insertPost      = `INSERT INTO posts (tenant_id, artist_user_id) VALUES ($1, $2)`
		insertPostMedia = `INSERT INTO post_media (tenant_id, post_id, media_id, position) VALUES ($1, $2, $3, 0)`
	)
	for _, tc := range []struct {
		name string
		s    rls.Scope
		sql  string
		args []any
	}{
		{"guest uploading media as a staff member", w.guest, insertMedia, []any{w.tenant, staff}},
		{"inactive guest uploading media", w.inactive, insertMedia, []any{w.tenant, g}},
		{"another studio uploading media with this studio's id", other, insertMedia, []any{w.tenant, staff}},
		{"guest creating a post credited to a staff member", w.guest, insertPost, []any{w.tenant, staff}},
		{"inactive guest creating a post", w.inactive, insertPost, []any{w.tenant, g}},
		{"another studio creating a post with this studio's id", other, insertPost, []any{w.tenant, staff}},
		{"another studio adding media to this studio's post", other, insertPostMedia, []any{w.tenant, staffPost, staffMedia}},
	} {
		if err := w.exec(t, tc.s, tc.sql, tc.args...); !isRLSViolation(err) {
			t.Errorf("%s: err = %v, want a row-level security violation", tc.name, err)
		}
	}

	// The guest's own media and post, through the queries the API uses.
	var mine1, mine2, myPost uuid.UUID
	if err := w.r.WithTenant(ctx, w.guest, func(q *sqlc.Queries) error {
		var err error
		if mine1, err = fixtureMedia(ctx, q, w.tenant, g); err != nil {
			return err
		}
		if mine2, err = fixtureMedia(ctx, q, w.tenant, g); err != nil {
			return err
		}
		myPost, err = fixturePost(ctx, q, w.tenant, g)
		return err
	}); err != nil {
		t.Fatalf("guest creating their own media and post: %v", err)
	}

	// The post is the guest's own, so only the media decides: a staff member's image put
	// in the guest's post would be public once the post is published.
	if err := w.exec(t, w.guest, insertPostMedia, w.tenant, myPost, staffMedia); !isRLSViolation(err) {
		t.Errorf("guest adding staff media to their own post: err = %v, want a row-level security violation", err)
	}

	// The media is the guest's own, so only the post's artist decides.
	if err := w.exec(t, w.guest, insertPostMedia, w.tenant, staffPost, mine1); !isRLSViolation(err) {
		t.Errorf("guest adding their media to a staff post: err = %v, want a row-level security violation", err)
	}
	if err := w.exec(t, w.guest, `UPDATE posts SET artist_user_id = $1 WHERE id = $2`, staff, myPost); !isRLSViolation(err) {
		t.Errorf("guest handing their post to a staff member: err = %v, want a row-level security violation", err)
	}
	if err := w.exec(t, w.guest, `UPDATE media SET created_by = $1 WHERE id = $2`, staff, mine1); !isRLSViolation(err) {
		t.Errorf("guest handing their media to a staff member: err = %v, want a row-level security violation", err)
	}
	for _, sql := range []string{
		`UPDATE posts SET caption = 'Mine now' WHERE id = $1`,
		`DELETE FROM posts WHERE id = $1`,
		`UPDATE media SET state = 'failed', failure_reason = 'unsupported' WHERE id = $1`,
		`DELETE FROM media WHERE id = $1`,
	} {
		id := staffPost
		if strings.Contains(sql, "media") {
			id = staffMedia
		}
		var n int64
		if err := inScopeTx(t, w.d.Runtime, w.guest, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, sql, id)
			n = tag.RowsAffected()
			return err
		}); err != nil || n != 0 {
			t.Errorf("guest: %s on a staff row: %d rows, err %v; want 0 rows", sql, n, err)
		}
	}

	// The guest links media into their own post, then makes the two trade places in one
	// statement, as the API applies a change of order (ruling T10).
	positions := []int16{0, 1}
	if err := w.r.WithTenant(ctx, w.guest, func(q *sqlc.Queries) error {
		return q.InsertPostLinks(ctx, sqlc.InsertPostLinksParams{
			TenantID: w.tenant, PostID: myPost, MediaIds: []uuid.UUID{mine1, mine2}, Positions: positions, Alts: []string{"", ""},
		})
	}); err != nil {
		t.Fatalf("guest linking their media into their post: %v", err)
	}
	if err := w.r.WithTenant(ctx, w.guest, func(q *sqlc.Queries) error {
		return q.MovePostLinks(ctx, sqlc.MovePostLinksParams{
			PostID: myPost, MediaIds: []uuid.UUID{mine2, mine1}, Positions: positions, Alts: []string{"", ""},
		})
	}); err != nil {
		t.Fatalf("guest reordering their post's media: %v", err)
	}
	var got []uuid.UUID
	if err := w.r.WithTenant(ctx, w.guest, func(q *sqlc.Queries) error {
		rows, err := q.ListPostMedia(ctx, []uuid.UUID{myPost})
		for _, r := range rows {
			got = append(got, r.MediaID)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if want := []uuid.UUID{mine2, mine1}; !slices.Equal(got, want) {
		t.Errorf("post media after reordering = %v, want %v", got, want)
	}
	if err := w.exec(t, w.guest, `UPDATE post_media SET media_id = $1 WHERE post_id = $2 AND position = 0`, staffMedia, myPost); !isRLSViolation(err) {
		t.Errorf("guest swapping staff media into their own post: err = %v, want a row-level security violation", err)
	}
	if err := w.exec(t, w.guest, `UPDATE post_media SET post_id = $1 WHERE post_id = $2`, staffPost, myPost); !isRLSViolation(err) {
		t.Errorf("guest moving their post's media into a staff post: err = %v, want a row-level security violation", err)
	}
}

// TestPostStylesGuestWrites proves post_styles_guest itself, which the fixture cannot reach
// (a guest cannot create the style a fixture needs). A guest tags and untags only their own
// posts, with a style they read but cannot change; an inactive guest and another studio tag
// nothing.
func TestPostStylesGuestWrites(t *testing.T) {
	w := newGuestWriteWorld(t)
	ctx := context.Background()
	g := w.guest.UserID
	staffUser, err := sqlc.New(w.d.Owner).CreateUser(ctx, sqlc.CreateUserParams{Email: "staff-" + uuid.NewString() + "@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	other := rls.System(seedTenant(t, w.d, "other-"+strings.ReplaceAll(uuid.NewString(), "-", "")[:8]))

	var style, style2, staffPost, myPost uuid.UUID
	if err := w.r.WithTenant(ctx, rls.System(w.tenant), func(q *sqlc.Queries) error {
		var err error
		if style, err = fixtureStyle(ctx, q, w.tenant); err != nil {
			return err
		}
		if style2, err = fixtureStyle(ctx, q, w.tenant); err != nil {
			return err
		}
		if staffPost, err = fixturePost(ctx, q, w.tenant, staffUser.ID); err != nil {
			return err
		}
		if myPost, err = fixturePost(ctx, q, w.tenant, g); err != nil {
			return err
		}
		return q.InsertPostStyles(ctx, sqlc.InsertPostStylesParams{TenantID: w.tenant, PostID: staffPost, StyleIds: []uuid.UUID{style}})
	}); err != nil {
		t.Fatal(err)
	}

	const insertTag = `INSERT INTO post_styles (tenant_id, post_id, style_id) VALUES ($1, $2, $3)`
	for _, tc := range []struct {
		name string
		s    rls.Scope
		post uuid.UUID
	}{
		{"guest tagging a staff post", w.guest, staffPost},
		{"inactive guest tagging their own post", w.inactive, myPost},
		{"another studio tagging this studio's post", other, staffPost},
	} {
		if err := w.exec(t, tc.s, insertTag, w.tenant, tc.post, style2); !isRLSViolation(err) {
			t.Errorf("%s: err = %v, want a row-level security violation", tc.name, err)
		}
	}

	// The guest's own post, through the queries the API uses.
	tags := func(s rls.Scope, post uuid.UUID) []uuid.UUID {
		t.Helper()
		var got []uuid.UUID
		if err := w.r.WithTenant(ctx, s, func(q *sqlc.Queries) error {
			rows, err := q.ListPostStyleIDs(ctx, []uuid.UUID{post})
			for _, r := range rows {
				got = append(got, r.StyleID)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if err := w.r.WithTenant(ctx, w.guest, func(q *sqlc.Queries) error {
		return q.InsertPostStyles(ctx, sqlc.InsertPostStylesParams{TenantID: w.tenant, PostID: myPost, StyleIds: []uuid.UUID{style, style2}})
	}); err != nil {
		t.Fatalf("guest tagging their own post: %v", err)
	}
	if got := tags(w.guest, myPost); len(got) != 2 {
		t.Errorf("guest reads %v of their post's tags, want both", got)
	}
	if got := tags(w.guest, staffPost); len(got) != 0 {
		t.Errorf("guest reads a staff post's tags: %v", got)
	}
	if got := tags(w.inactive, myPost); len(got) != 0 {
		t.Errorf("inactive guest reads their post's tags: %v", got)
	}
	if err := w.exec(t, w.guest, `UPDATE post_styles SET post_id = $1 WHERE post_id = $2 AND style_id = $3`, staffPost, myPost, style2); !isRLSViolation(err) {
		t.Errorf("guest moving a tag onto a staff post: err = %v, want a row-level security violation", err)
	}
	// A delete the policy hides is no error and removes nothing.
	if err := w.r.WithTenant(ctx, w.guest, func(q *sqlc.Queries) error {
		if err := q.DeletePostStylesExcept(ctx, sqlc.DeletePostStylesExceptParams{PostID: staffPost, Keep: []uuid.UUID{}}); err != nil {
			return err
		}
		return q.DeletePostStylesExcept(ctx, sqlc.DeletePostStylesExceptParams{PostID: myPost, Keep: []uuid.UUID{style}})
	}); err != nil {
		t.Fatalf("guest untagging: %v", err)
	}
	if got := tags(rls.System(w.tenant), staffPost); len(got) != 1 {
		t.Errorf("the staff post has %d tags after a guest's delete, want its 1", len(got))
	}
	if got := tags(w.guest, myPost); len(got) != 1 || got[0] != style {
		t.Errorf("the guest's post has tags %v after untagging, want %v", got, style)
	}
}

// pinGuard is the message of posts_pin_guest_guard (00019_gallery_tags.sql).
const pinGuard = "only staff may pin a post"

// isConstraintViolation reports a Postgres error of code on the named constraint or index.
func isConstraintViolation(err error, code, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code && pgErr.ConstraintName == constraint
}

// staffUser creates a user nobody is signed in as, through the owner pool (users is global).
func (w guestWriteWorld) staffUser(t *testing.T) uuid.UUID {
	t.Helper()
	u, err := sqlc.New(w.d.Owner).CreateUser(context.Background(), sqlc.CreateUserParams{Email: "staff-" + uuid.NewString() + "@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	return u.ID
}

// publishedPost creates a post credited to artist and publishes it, as the system scope.
func (w guestWriteWorld) publishedPost(t *testing.T, artist uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var id uuid.UUID
	if err := w.r.WithTenant(ctx, rls.System(w.tenant), func(q *sqlc.Queries) error {
		var err error
		id, err = fixturePost(ctx, q, w.tenant, artist)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.exec(t, rls.System(w.tenant), `UPDATE posts SET state = 'published', published_at = now() WHERE id = $1`, id); err != nil {
		t.Fatalf("publish post: %v", err)
	}
	return id
}

// postPin reads a post's state and pin_position, as the system scope.
func (w guestWriteWorld) postPin(t *testing.T, id uuid.UUID) (state string, pin *int16) {
	t.Helper()
	if err := inTenantTx(t, w.d.Runtime, w.tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), "SELECT state, pin_position FROM posts WHERE id = $1", id).Scan(&state, &pin)
	}); err != nil {
		t.Fatal(err)
	}
	return state, pin
}

// TestStyleGroupsGuestRead: styles and style_groups are read tables (planning ruling 2). A
// guest reads the groups and values of their own studio, to tag their own posts, and
// changes neither: archiving a value or renaming a group is a row-level security refusal.
func TestStyleGroupsGuestRead(t *testing.T) {
	w := newGuestWriteWorld(t)
	ctx := context.Background()
	other := rls.System(seedTenant(t, w.d, "other-"+strings.ReplaceAll(uuid.NewString(), "-", "")[:8]))

	var group, style uuid.UUID
	if err := w.r.WithTenant(ctx, rls.System(w.tenant), func(q *sqlc.Queries) error {
		var err error
		if group, err = fixtureStyleGroup(ctx, q, w.tenant); err != nil {
			return err
		}
		style, err = fixtureStyle(ctx, q, w.tenant)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.exec(t, rls.System(w.tenant), `UPDATE styles SET group_id = $1 WHERE id = $2`, group, style); err != nil {
		t.Fatalf("put the style in its group: %v", err)
	}
	// Another studio's group and value, which the guest must not see.
	if err := w.r.WithTenant(ctx, other, func(q *sqlc.Queries) error {
		if _, err := fixtureStyleGroup(ctx, q, other.TenantID); err != nil {
			return err
		}
		_, err := fixtureStyle(ctx, q, other.TenantID)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	if ids := idsIn(t, w.d, w.guest, fixture{table: "style_groups"}); len(ids) != 1 || ids[0] != group {
		t.Errorf("guest reads style_groups %v, want only their studio's %s", ids, group)
	}
	if ids := idsIn(t, w.d, w.guest, fixture{table: "styles"}); len(ids) != 1 || ids[0] != style {
		t.Errorf("guest reads styles %v, want only their studio's %s", ids, style)
	}
	var groupOfStyle uuid.UUID
	if err := inScopeTx(t, w.d.Runtime, w.guest, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT g.id FROM styles s JOIN style_groups g ON g.tenant_id = s.tenant_id AND g.id = s.group_id WHERE s.id = $1`, style).Scan(&groupOfStyle)
	}); err != nil || groupOfStyle != group {
		t.Errorf("guest reading a value's group: %s, err %v; want %s", groupOfStyle, err, group)
	}

	if err := w.exec(t, w.guest, `UPDATE styles SET archived_at = now() WHERE id = $1`, style); !isRLSViolation(err) {
		t.Errorf("guest archiving a value: err = %v, want a row-level security violation", err)
	}
	if err := w.exec(t, w.guest, `UPDATE style_groups SET name = 'Renamed' WHERE id = $1`, group); !isRLSViolation(err) {
		t.Errorf("guest renaming a group: err = %v, want a row-level security violation", err)
	}
	if ids := idsIn(t, w.d, w.inactive, fixture{table: "style_groups"}); len(ids) != 0 {
		t.Errorf("inactive guest reads style_groups %v, want none", ids)
	}
}

// TestPinGuestGuard: RLS cannot restrict a column, so posts_pin_guest_guard keeps a guest's
// hands off pin_position even on their own post (planning ruling 16). The one change a guest
// may make is to clear it while unpublishing, as the service does. Staff pin and unpin.
func TestPinGuestGuard(t *testing.T) {
	w := newGuestWriteWorld(t)
	g := w.guest.UserID
	staff := rls.Scope{TenantID: w.tenant, UserID: w.staffUser(t), Role: rls.RoleOwner}
	mine := w.publishedPost(t, g)

	if err := w.exec(t, w.guest, `UPDATE posts SET pin_position = 0 WHERE id = $1`, mine); !isGuardViolation(err, pinGuard) {
		t.Errorf("guest pinning their own published post: err = %v, want the pin guard", err)
	}
	if err := w.exec(t, w.guest, `INSERT INTO posts (tenant_id, artist_user_id, pin_position) VALUES ($1, $2, 0)`, w.tenant, g); !isGuardViolation(err, pinGuard) {
		t.Errorf("guest inserting a pinned post: err = %v, want the pin guard", err)
	}

	// Staff pin, unpin and pin again.
	for _, sql := range []string{
		`UPDATE posts SET pin_position = 0 WHERE id = $1`,
		`UPDATE posts SET pin_position = NULL WHERE id = $1`,
		`UPDATE posts SET pin_position = 0 WHERE id = $1`,
	} {
		if err := w.exec(t, staff, sql, mine); err != nil {
			t.Fatalf("staff: %s: %v", sql, err)
		}
	}

	for _, tc := range []struct{ name, sql string }{
		{"guest moving their pin", `UPDATE posts SET pin_position = 1 WHERE id = $1`},
		{"guest clearing their pin on a published post", `UPDATE posts SET pin_position = NULL WHERE id = $1`},
	} {
		if err := w.exec(t, w.guest, tc.sql, mine); !isGuardViolation(err, pinGuard) {
			t.Errorf("%s: err = %v, want the pin guard", tc.name, err)
		}
	}

	// Other changes to a pinned post leave the pin alone and are the guest's to make.
	if err := w.exec(t, w.guest, `UPDATE posts SET caption = 'Edited' WHERE id = $1`, mine); err != nil {
		t.Errorf("guest editing the caption of their pinned post: %v", err)
	}
	if _, pin := w.postPin(t, mine); pin == nil || *pin != 0 {
		t.Fatalf("pin after the guest's refused changes = %v, want 0", pin)
	}

	// Unpublishing clears the pin in the same statement.
	if err := w.exec(t, w.guest, `UPDATE posts SET state = 'unpublished', pin_position = NULL WHERE id = $1`, mine); err != nil {
		t.Fatalf("guest unpublishing their pinned post and clearing its pin: %v", err)
	}
	if state, pin := w.postPin(t, mine); state != "unpublished" || pin != nil {
		t.Errorf("after the guest's unpublish: state %s, pin %v; want unpublished, no pin", state, pin)
	}
}

// TestPinUniqueDeferrable: posts_pin is checked at the end of each statement, so two pinned
// posts trade places in one UPDATE, as a reorder does; a duplicate pin is still refused.
func TestPinUniqueDeferrable(t *testing.T) {
	w := newGuestWriteWorld(t)
	sys := rls.System(w.tenant)
	artist := w.staffUser(t)
	p0, p1, p2 := w.publishedPost(t, artist), w.publishedPost(t, artist), w.publishedPost(t, artist)
	if err := w.exec(t, sys, `UPDATE posts SET pin_position = 0 WHERE id = $1`, p0); err != nil {
		t.Fatal(err)
	}
	if err := w.exec(t, sys, `UPDATE posts SET pin_position = 1 WHERE id = $1`, p1); err != nil {
		t.Fatal(err)
	}

	if err := w.exec(t, sys, `UPDATE posts p SET pin_position = u.pin
		FROM unnest($1::uuid[], $2::smallint[]) AS u(id, pin) WHERE p.id = u.id`,
		[]uuid.UUID{p0, p1}, []int16{1, 0}); err != nil {
		t.Fatalf("swapping two pins in one statement: %v", err)
	}
	if _, pin := w.postPin(t, p0); pin == nil || *pin != 1 {
		t.Errorf("first post's pin after the swap = %v, want 1", pin)
	}
	if _, pin := w.postPin(t, p1); pin == nil || *pin != 0 {
		t.Errorf("second post's pin after the swap = %v, want 0", pin)
	}

	if err := w.exec(t, sys, `UPDATE posts SET pin_position = 0 WHERE id = $1`, p2); !isConstraintViolation(err, "23505", "posts_pin") {
		t.Errorf("a second post at pin 0: err = %v, want a unique violation of posts_pin", err)
	}
	if err := w.exec(t, sys, `UPDATE posts SET pin_position = 12 WHERE id = $1`, p2); !isConstraintViolation(err, "23514", "posts_pin_position_check") {
		t.Errorf("pin 12: err = %v, want a check violation of posts_pin_position_check", err)
	}
}

// TestPhotoStyleOnlyOnPostMedia: a Tipo belongs to a photo of a post, never to a logo or a
// cover.
func TestPhotoStyleOnlyOnPostMedia(t *testing.T) {
	w := newGuestWriteWorld(t)
	ctx := context.Background()
	user := w.staffUser(t)
	var style, logo, photo uuid.UUID
	if err := w.r.WithTenant(ctx, rls.System(w.tenant), func(q *sqlc.Queries) error {
		var err error
		if style, err = fixtureStyle(ctx, q, w.tenant); err != nil {
			return err
		}
		m, err := q.CreateMedia(ctx, sqlc.CreateMediaParams{TenantID: w.tenant, Kind: "logo", ContentType: "image/png", Bytes: 1, CreatedBy: &user})
		if err != nil {
			return err
		}
		logo = m.ID
		photo, err = fixtureMedia(ctx, q, w.tenant, user)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	if err := w.exec(t, rls.System(w.tenant), `UPDATE media SET photo_style_id = $1 WHERE id = $2`, style, logo); !isConstraintViolation(err, "23514", "media_photo_style_kind") {
		t.Errorf("a Tipo on a logo: err = %v, want a check violation of media_photo_style_kind", err)
	}
	if err := w.exec(t, rls.System(w.tenant), `UPDATE media SET photo_style_id = $1 WHERE id = $2`, style, photo); err != nil {
		t.Errorf("a Tipo on a post photo: %v", err)
	}
}

// TestOnePhotoGroup: a studio has at most one active photo group, and it cannot be archived.
func TestOnePhotoGroup(t *testing.T) {
	w := newGuestWriteWorld(t)
	ctx := context.Background()
	create := func(name, target string) (uuid.UUID, error) {
		var id uuid.UUID
		err := w.r.WithTenant(ctx, rls.System(w.tenant), func(q *sqlc.Queries) error {
			g, err := q.CreateStyleGroup(ctx, sqlc.CreateStyleGroupParams{TenantID: w.tenant, Name: name, Target: target, Position: 1})
			id = g.ID
			return err
		})
		return id, err
	}

	photo, err := create("Tipo", "photo")
	if err != nil {
		t.Fatalf("the first photo group: %v", err)
	}
	if _, err := create("Estilo", "post"); err != nil {
		t.Fatalf("a post group beside it: %v", err)
	}
	if _, err := create("Outro tipo", "photo"); !isConstraintViolation(err, "23505", "style_groups_one_photo") {
		t.Errorf("a second active photo group: err = %v, want a unique violation of style_groups_one_photo", err)
	}
	if err := w.exec(t, rls.System(w.tenant), `UPDATE style_groups SET archived_at = now() WHERE id = $1`, photo); !isConstraintViolation(err, "23514", "style_groups_photo_active") {
		t.Errorf("archiving the photo group: err = %v, want a check violation of style_groups_photo_active", err)
	}
	if _, err := create("tipo", "post"); !isConstraintViolation(err, "23505", "style_groups_name") {
		t.Errorf("a group named as another, ignoring case: err = %v, want a unique violation of style_groups_name", err)
	}
}
