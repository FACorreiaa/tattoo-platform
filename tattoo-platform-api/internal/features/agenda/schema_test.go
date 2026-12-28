package agenda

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

// These tests prove what db/migrations/00022_agenda.sql holds on its own, as app_runtime
// and in raw SQL, so no service or query can be what refuses a write.

// at is the given hour of the day the tests' sessions are on.
func at(hour int) time.Time { return time.Date(2027, 1, 11, hour, 0, 0, 0, time.UTC) }

// inScope runs fn in a transaction of app_runtime in scope s, and commits if fn returns nil.
// It sets the scope as rls.WithTenant does, which only hands out *sqlc.Queries.
func inScope(t *testing.T, d testdb.DB, s rls.Scope, fn func(tx pgx.Tx) error) error {
	t.Helper()
	ctx := context.Background()
	tx, err := d.Runtime.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	user := ""
	if s.UserID != uuid.Nil {
		user = s.UserID.String()
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true),
		set_config('app.user_id', $2, true), set_config('app.role', $3, true)`,
		s.TenantID.String(), user, string(s.Role)); err != nil {
		t.Fatalf("set scope: %v", err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// exec runs one statement in scope s, commits it and returns the rows it affected.
func exec(t *testing.T, d testdb.DB, s rls.Scope, sql string, args ...any) (int64, error) {
	t.Helper()
	var n int64
	err := inScope(t, d, s, func(tx pgx.Tx) error {
		tag, err := tx.Exec(context.Background(), sql, args...)
		n = tag.RowsAffected()
		return err
	})
	return n, err
}

// count is the count(*) that sql selects in scope s.
func count(t *testing.T, d testdb.DB, s rls.Scope, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := inScope(t, d, s, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), sql, args...).Scan(&n)
	}); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func newTenant(t *testing.T, d testdb.DB, slug string) uuid.UUID {
	t.Helper()
	tn, err := sqlc.New(d.Owner).CreateTenant(context.Background(), sqlc.CreateTenantParams{
		Slug: slug, Name: slug, DefaultLocale: "pt-PT",
	})
	if err != nil {
		t.Fatalf("create tenant %s: %v", slug, err)
	}
	return tn.ID
}

func newUser(t *testing.T, d testdb.DB, name string) uuid.UUID {
	t.Helper()
	u, err := sqlc.New(d.Owner).CreateUser(context.Background(), sqlc.CreateUserParams{Email: name + "@example.test"})
	if err != nil {
		t.Fatalf("create user %s: %v", name, err)
	}
	return u.ID
}

// newClient creates a client of tenant as staff, assigned to nobody.
func newClient(t *testing.T, d testdb.DB, tenant uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := exec(t, d, rls.System(tenant),
		`INSERT INTO clients (tenant_id, id, name) VALUES ($1, $2, 'Ana')`, tenant, id); err != nil {
		t.Fatalf("create client: %v", err)
	}
	return id
}

// session is an appointment to insert. A requested one gets an expiry, and one with no
// client a name and a phone, unless anonymous.
type session struct {
	tenant, artist uuid.UUID
	client, intake *uuid.UUID
	status         string
	from, to       time.Time
	anonymous      bool
}

// insert writes the session in scope s and returns its id.
func (a session) insert(t *testing.T, d testdb.DB, s rls.Scope) (uuid.UUID, error) {
	t.Helper()
	id := uuid.New()
	var expires *time.Time
	if a.status == "requested" {
		expires = &a.from
	}
	var name, phone *string
	if a.client == nil && !a.anonymous {
		n, p := "Rui", "+351912345678"
		name, phone = &n, &p
	}
	_, err := exec(t, d, s, `
		INSERT INTO appointments (tenant_id, id, artist_user_id, client_id, intake_id, service_name, status, expires_at,
		                          starts_at, ends_at, name, phone_e164)
		VALUES ($1, $2, $3, $4, $5, 'Tattoo', $6, $7, $8, $9, $10, $11)`,
		a.tenant, id, a.artist, a.client, a.intake, a.status, expires, a.from, a.to, name, phone)
	return id, err
}

// mustInsert is insert as staff, of a session the database must take.
func (a session) mustInsert(t *testing.T, d testdb.DB) uuid.UUID {
	t.Helper()
	id, err := a.insert(t, d, rls.System(a.tenant))
	if err != nil {
		t.Fatalf("insert a %s session: %v", a.status, err)
	}
	return id
}

// wantViolation fails the test unless err is a Postgres error of code from constraint.
func wantViolation(t *testing.T, err error, code, constraint string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code || pgErr.ConstraintName != constraint {
		t.Errorf("err = %v, want SQLSTATE %s of %s", err, code, constraint)
	}
}

const (
	rlsRefusal  = "row-level security"
	clientGuard = "a guest may only book a client they can see"
	artistGuard = "a guest may not give a session to another artist"
)

// wantRefused fails the test unless err is a 42501 whose message contains fragment: that of
// the guard, or of a row-level security refusal.
func wantRefused(t *testing.T, err error, fragment string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" || !strings.Contains(pgErr.Message, fragment) {
		t.Errorf("err = %v, want SQLSTATE 42501 with %q", err, fragment)
	}
}

// TestNoOverlap: an artist's requested and confirmed sessions never overlap. Each case adds
// a session beside a confirmed one, 10:00 to 12:00.
func TestNoOverlap(t *testing.T) {
	d := testdb.New(t)
	tenant, other := newTenant(t, d, "studio-a"), newTenant(t, d, "studio-b")
	artist, colleague := newUser(t, d, "artist"), newUser(t, d, "colleague")
	client := newClient(t, d, tenant)
	session{tenant: tenant, artist: artist, client: &client, status: "confirmed", from: at(10), to: at(12)}.mustInsert(t, d)

	cases := []struct {
		name    string
		add     session
		refused bool
	}{
		{"a request over it", session{tenant: tenant, artist: artist, status: "requested", from: at(11), to: at(13)}, true},
		{"a session inside it", session{tenant: tenant, artist: artist, client: &client, status: "confirmed", from: at(10), to: at(11)}, true},
		{"touching its end", session{tenant: tenant, artist: artist, status: "requested", from: at(12), to: at(13)}, false},
		{"touching its start", session{tenant: tenant, artist: artist, status: "requested", from: at(9), to: at(10)}, false},
		{"another artist", session{tenant: tenant, artist: colleague, status: "requested", from: at(10), to: at(12)}, false},
		{"another studio", session{tenant: other, artist: artist, status: "requested", from: at(10), to: at(12)}, false},
		{"a cancelled one", session{tenant: tenant, artist: artist, status: "cancelled", from: at(10), to: at(12)}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := c.add.insert(t, d, rls.System(c.add.tenant))
			if c.refused {
				wantViolation(t, err, "23P01", "appointments_no_overlap")
			} else if err != nil {
				t.Errorf("err = %v, want the session accepted", err)
			}
		})
	}

	// A move is an UPDATE, and the constraint holds for it too.
	late := session{tenant: tenant, artist: artist, status: "requested", from: at(15), to: at(16)}.mustInsert(t, d)
	_, err := exec(t, d, rls.System(tenant), `UPDATE appointments SET starts_at = $2 WHERE id = $1`, late, at(11))
	wantViolation(t, err, "23P01", "appointments_no_overlap")
}

// TestConfirmedNeedsClient: a session that is or was confirmed has a client; a contact is
// not enough.
func TestConfirmedNeedsClient(t *testing.T) {
	d := testdb.New(t)
	tenant, artist := newTenant(t, d, "studio-a"), newUser(t, d, "artist")
	for _, status := range []string{"confirmed", "completed", "no_show"} {
		_, err := session{tenant: tenant, artist: artist, status: status, from: at(10), to: at(11)}.insert(t, d, rls.System(tenant))
		wantViolation(t, err, "23514", "appointments_confirmed_client")
	}
}

// TestAppointmentChecks pins the other rules on who a session is for, what it is and when.
func TestAppointmentChecks(t *testing.T) {
	d := testdb.New(t)
	tenant, artist := newTenant(t, d, "studio-a"), newUser(t, d, "artist")
	staff := rls.System(tenant)
	request := session{tenant: tenant, artist: artist, status: "requested", from: at(10), to: at(11)}

	nobody := request
	nobody.anonymous = true
	_, err := nobody.insert(t, d, staff)
	wantViolation(t, err, "23514", "appointments_contactable")

	// An empty range overlaps nothing, so it would slip past appointments_no_overlap.
	empty := request
	empty.to = empty.from
	_, err = empty.insert(t, d, staff)
	wantViolation(t, err, "23514", "appointments_ends_after_start")

	// Every request expires, and nothing else does.
	id := request.mustInsert(t, d)
	_, err = exec(t, d, staff, `UPDATE appointments SET status = 'declined' WHERE id = $1`, id)
	wantViolation(t, err, "23514", "appointments_expiry")
	_, err = exec(t, d, staff, `UPDATE appointments SET expires_at = NULL WHERE id = $1`, id)
	wantViolation(t, err, "23514", "appointments_expiry")

	// Every session names its service, in 1 to 80 characters.
	_, err = exec(t, d, staff, `UPDATE appointments SET service_name = NULL WHERE id = $1`, id)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23502" || pgErr.ColumnName != "service_name" {
		t.Errorf("err = %v, want SQLSTATE 23502 of service_name", err)
	}
	for _, name := range []string{"", strings.Repeat("ã", 81)} {
		_, err = exec(t, d, staff, `UPDATE appointments SET service_name = $2 WHERE id = $1`, id, name)
		wantViolation(t, err, "23514", "appointments_service_name_check")
	}
	if _, err = exec(t, d, staff, `UPDATE appointments SET service_name = $2 WHERE id = $1`, id, strings.Repeat("ã", 80)); err != nil {
		t.Errorf("a name of 80 characters: %v", err)
	}
}

// TestGuestAppointmentGuard: a guest sees and writes only their own sessions, and cannot
// name a client they do not see. Foreign keys bypass row-level security, so the policy
// alone would take any client id.
func TestGuestAppointmentGuard(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	tenant := newTenant(t, d, "studio-a")
	g, colleague := newUser(t, d, "guest"), newUser(t, d, "colleague")
	staff := rls.System(tenant)
	guest := rls.Scope{TenantID: tenant, UserID: g, Role: rls.RoleGuest}
	hidden, hidden2 := newClient(t, d, tenant), newClient(t, d, tenant)

	// A client that does not exist gets the same answer as a hidden one, not a foreign key
	// error, so the refusal does not say which ids are clients.
	for _, client := range []uuid.UUID{hidden, uuid.New()} {
		_, err := session{tenant: tenant, artist: g, client: &client, status: "confirmed", from: at(8), to: at(9)}.insert(t, d, guest)
		wantRefused(t, err, clientGuard)
	}

	// Staff matched the guest's session with a client the guest cannot see.
	own := session{tenant: tenant, artist: g, client: &hidden, status: "confirmed", from: at(10), to: at(11)}.mustInsert(t, d)
	theirs := session{tenant: tenant, artist: colleague, client: &hidden, status: "confirmed", from: at(10), to: at(11)}.mustInsert(t, d)

	n, err := exec(t, d, guest, `UPDATE appointments SET starts_at = $2, ends_at = $3, client_id = client_id WHERE id = $1`, own, at(14), at(15))
	if err != nil || n != 1 {
		t.Errorf("a guest moving their own session: %d rows, err = %v, want 1 row", n, err)
	}
	_, err = exec(t, d, guest, `UPDATE appointments SET client_id = $2 WHERE id = $1`, own, hidden2)
	wantRefused(t, err, clientGuard)
	_, err = exec(t, d, guest, `UPDATE appointments SET artist_user_id = $2 WHERE id = $1`, own, colleague)
	wantRefused(t, err, artistGuard)

	if n := count(t, d, staff, `SELECT count(*) FROM appointments`); n != 2 {
		t.Fatalf("staff see %d sessions, want 2", n)
	}
	if n := count(t, d, guest, `SELECT count(*) FROM appointments WHERE id = $1`, theirs); n != 0 {
		t.Error("a guest sees another artist's session")
	}
	if n := count(t, d, guest, `SELECT count(*) FROM appointments`); n != 1 {
		t.Errorf("a guest sees %d sessions, want their own one", n)
	}
	n, err = exec(t, d, guest, `UPDATE appointments SET internal_note = 'x' WHERE id = $1`, theirs)
	if err != nil || n != 0 {
		t.Errorf("a guest updating another artist's session: %d rows, err = %v, want 0 rows", n, err)
	}
	_, err = session{tenant: tenant, artist: colleague, status: "requested", from: at(16), to: at(17)}.insert(t, d, guest)
	wantRefused(t, err, rlsRefusal)

	// A client the guest creates in the same transaction is theirs, so they may book it.
	err = inScope(t, d, guest, func(tx pgx.Tx) error {
		created := uuid.New()
		if _, err := tx.Exec(ctx, `INSERT INTO client_artists (tenant_id, client_id, user_id) VALUES ($1, $2, $3)`, tenant, created, g); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO clients (tenant_id, id, name) VALUES ($1, $2, 'Eva')`, tenant, created); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO appointments (tenant_id, artist_user_id, client_id, service_name, status, starts_at, ends_at)
			VALUES ($1, $2, $3, 'Tattoo', 'confirmed', $4, $5)`, tenant, g, created, at(18), at(19))
		return err
	})
	if err != nil {
		t.Errorf("a guest booking a client they just created: %v", err)
	}
}

// TestGuestScheduleWrites: a guest writes rules and busy blocks of their own and nobody
// else's. The isolation suite cannot prove it for availability_rules: its fixture writes
// agenda_artists first, which refuses the guest before the rule is reached.
func TestGuestScheduleWrites(t *testing.T) {
	d := testdb.New(t)
	tenant := newTenant(t, d, "studio-a")
	g, colleague := newUser(t, d, "guest"), newUser(t, d, "colleague")
	guest := rls.Scope{TenantID: tenant, UserID: g, Role: rls.RoleGuest}
	for _, user := range []uuid.UUID{g, colleague} {
		if _, err := exec(t, d, rls.System(tenant),
			`INSERT INTO agenda_artists (tenant_id, user_id, display_name) VALUES ($1, $2, 'Artist')`, tenant, user); err != nil {
			t.Fatalf("create agenda artist: %v", err)
		}
	}
	for name, sql := range map[string]string{
		"rule": `INSERT INTO availability_rules (tenant_id, artist_user_id, weekday, starts_min, ends_min)
			VALUES ($1, $2, 1, 540, 1080)`,
		"busy block": `INSERT INTO busy_blocks (tenant_id, artist_user_id, starts_at, ends_at, source)
			VALUES ($1, $2, now(), now() + interval '1 hour', 'manual')`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := exec(t, d, guest, sql, tenant, g); err != nil {
				t.Errorf("a guest writing their own: %v", err)
			}
			_, err := exec(t, d, guest, sql, tenant, colleague)
			wantRefused(t, err, rlsRefusal)
		})
	}
}

// TestBusyBlockChecks: a block has a length, and names a connection exactly when it came
// from one.
func TestBusyBlockChecks(t *testing.T) {
	d := testdb.New(t)
	tenant, artist := newTenant(t, d, "studio-a"), newUser(t, d, "artist")
	connection, stranger := uuid.New(), uuid.New()
	if _, err := exec(t, d, rls.System(tenant),
		`INSERT INTO calendar_connections (tenant_id, id, user_id) VALUES ($1, $2, $3)`, tenant, connection, artist); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name       string
		source     string
		connection *uuid.UUID
		to         time.Time
		want       string // the constraint that refuses the row; "" means it is accepted
	}{
		{"manual", "manual", nil, at(11), ""},
		{"google", "google", &connection, at(11), ""},
		{"manual with a connection", "manual", &connection, at(11), "busy_blocks_connection"},
		{"google without one", "google", nil, at(11), "busy_blocks_connection"},
		{"empty", "manual", nil, at(10), "busy_blocks_ends_after_start"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := exec(t, d, rls.System(tenant), `
				INSERT INTO busy_blocks (tenant_id, artist_user_id, starts_at, ends_at, source, connection_id)
				VALUES ($1, $2, $3, $4, $5, $6)`, tenant, artist, at(10), c.to, c.source, c.connection)
			if c.want != "" {
				wantViolation(t, err, "23514", c.want)
			} else if err != nil {
				t.Errorf("err = %v, want the block accepted", err)
			}
		})
	}
	_, err := exec(t, d, rls.System(tenant), `
		INSERT INTO busy_blocks (tenant_id, artist_user_id, starts_at, ends_at, source, connection_id)
		VALUES ($1, $2, $3, $4, 'google', $5)`, tenant, artist, at(10), at(11), stranger)
	wantViolation(t, err, "23503", "busy_blocks_connection_fkey")
}

// TestEraseClientWithLead: erasing a client takes their lead and their sessions with it,
// although a session also points at the lead. A session with no client that came from that
// lead only loses the link.
func TestEraseClientWithLead(t *testing.T) {
	d := testdb.New(t)
	tenant, artist := newTenant(t, d, "studio-a"), newUser(t, d, "artist")
	staff := rls.System(tenant)
	client, intake := newClient(t, d, tenant), uuid.New()
	if _, err := exec(t, d, staff, `
		INSERT INTO intakes (tenant_id, id, client_id, locale, idea, view, zone, side, width_cm, budget_acknowledged, mode)
		VALUES ($1, $2, $3, 'pt-PT', 'A swallow', 'front', 'forearm', 'left', 10, false, 'form')`,
		tenant, intake, client); err != nil {
		t.Fatalf("create lead: %v", err)
	}
	session{tenant: tenant, artist: artist, client: &client, intake: &intake, status: "confirmed", from: at(10), to: at(11)}.mustInsert(t, d)
	unmatched := session{tenant: tenant, artist: artist, intake: &intake, status: "requested", from: at(12), to: at(13)}.mustInsert(t, d)

	if n, err := exec(t, d, staff, `DELETE FROM clients WHERE id = $1`, client); err != nil || n != 1 {
		t.Fatalf("delete client: %d rows, err = %v, want 1 row", n, err)
	}
	if n := count(t, d, staff, `SELECT count(*) FROM intakes`); n != 0 {
		t.Errorf("%d leads left, want 0", n)
	}
	if n := count(t, d, staff, `SELECT count(*) FROM appointments WHERE client_id IS NOT NULL`); n != 0 {
		t.Errorf("%d sessions of the client left, want 0", n)
	}
	if n := count(t, d, staff, `SELECT count(*) FROM appointments WHERE id = $1 AND intake_id IS NULL`, unmatched); n != 1 {
		t.Error("the session with no client is gone, or still names the lead")
	}
}

// TestEraseClientAsOwner: the owner may not delete a session (00023_booking.sql), but
// erasing a client still takes their sessions, and the private links to those and their
// reminders: a foreign key's cascade runs as the table's owner, outside row-level security.
func TestEraseClientAsOwner(t *testing.T) {
	d := testdb.New(t)
	tenant, artist := newTenant(t, d, "studio-a"), newUser(t, d, "artist")
	owner := rls.Scope{TenantID: tenant, UserID: artist, Role: rls.RoleOwner}
	erased, kept := newClient(t, d, tenant), newClient(t, d, tenant)
	for i, client := range []uuid.UUID{erased, kept} {
		id := session{tenant: tenant, artist: artist, client: &client, status: "confirmed", from: at(10 + i), to: at(11 + i)}.mustInsert(t, d)
		if _, err := exec(t, d, owner, `INSERT INTO appointment_links (tenant_id, token_hash, appointment_id) VALUES ($1, $2, $3)`,
			tenant, id[:], id); err != nil {
			t.Fatalf("create link: %v", err)
		}
		if _, err := exec(t, d, owner, `INSERT INTO appointment_reminders (tenant_id, appointment_id, kind, starts_at, state) VALUES ($1, $2, 'h24', $3, 'to_send')`,
			tenant, id, at(10+i)); err != nil {
			t.Fatalf("create reminder: %v", err)
		}
	}
	if n, err := exec(t, d, owner, `DELETE FROM appointments`); err != nil || n != 0 {
		t.Fatalf("the owner deletes %d sessions, err = %v, want 0", n, err)
	}
	if n, err := exec(t, d, owner, `DELETE FROM clients WHERE id = $1`, erased); err != nil || n != 1 {
		t.Fatalf("delete client: %d rows, err = %v, want 1 row", n, err)
	}
	if n := count(t, d, owner, `SELECT count(*) FROM appointments WHERE client_id = $1`, kept); n != 1 {
		t.Errorf("the other client has %d sessions, want 1", n)
	}
	for _, table := range []string{"appointments", "appointment_links", "appointment_reminders"} {
		if n := count(t, d, owner, `SELECT count(*) FROM `+table); n != 1 {
			t.Errorf("%d rows of %s left, want the other client's", n, table)
		}
	}
}
