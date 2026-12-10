package main

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

func count(t *testing.T, d testdb.DB, sql string) int {
	t.Helper()
	var n int
	if err := d.Owner.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// clientsOf counts a studio's clients. clients is FORCE RLS, so even the owner role
// needs the tenant setting, and the guest policy needs a staff role; both are set
// transaction-locally.
func clientsOf(t *testing.T, d testdb.DB, slug string) (n int, names []string) {
	t.Helper()
	ctx := context.Background()
	tx, err := d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', (SELECT id::text FROM tenants WHERE slug = $1), true),
		set_config('app.role', 'system', true)`, slug); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(ctx, `SELECT name FROM clients ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	return len(names), names
}

func TestSeedIsIdempotent(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	for range 2 {
		if err := Run(ctx, d.Owner); err != nil {
			t.Fatal(err)
		}
	}

	if n, _ := clientsOf(t, d, "demo"); n != 24 {
		t.Errorf("demo has %d clients, want 24", n)
	}
	if n := count(t, d, `SELECT count(*) FROM memberships m JOIN users u ON u.id = m.user_id JOIN tenants t ON t.id = m.tenant_id
		WHERE u.email = 'demo@estudio.test' AND t.slug = 'demo' AND m.role = 'owner'`); n != 1 {
		t.Errorf("demo owner memberships = %d, want 1", n)
	}
	if n := count(t, d, `SELECT count(*) FROM memberships`); n != 4 {
		t.Errorf("memberships = %d, want 4 (two owners, the guest at demo, the guest as owner of guest-studio)", n)
	}
	n, names := clientsOf(t, d, "outro")
	if n != 1 || names[0] != "Cliente de Outro Estúdio" {
		t.Errorf("outro clients = %v, want [Cliente de Outro Estúdio]", names)
	}
	var demoName, locale string
	if err := d.Owner.QueryRow(ctx, `SELECT name, default_locale FROM tenants WHERE slug = 'demo'`).Scan(&demoName, &locale); err != nil {
		t.Fatal(err)
	}
	if demoName != "Estúdio Tinta Demo" || locale != "pt-PT" {
		t.Errorf("demo tenant = %q %q", demoName, locale)
	}
	if n := count(t, d, `SELECT count(*) FROM tenants WHERE slug = 'outro' AND name = 'Outro Estúdio'`); n != 1 {
		t.Errorf("outro tenant missing or misnamed")
	}
	if n := count(t, d, `SELECT count(*) FROM users WHERE email IN ('demo@estudio.test','outro@estudio.test') AND locale IS NULL`); n != 2 {
		t.Errorf("seed owners = %d, want 2 with null locale", n)
	}
}

// The web end-to-end suite signs in as the seeded owners several times a run, and each
// request counts towards the five-links-an-hour limit. Reseeding clears their links so
// every run starts under it; other users' links are left alone.
func TestSeedClearsSeededUsersMagicLinks(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Owner.Exec(ctx, `INSERT INTO users (email) VALUES ('other@example.test')`); err != nil {
		t.Fatal(err)
	}
	for i, email := range []string{"demo@estudio.test", "demo@estudio.test", "outro@estudio.test", "other@example.test"} {
		if _, err := d.Owner.Exec(ctx, `INSERT INTO magic_links (token_hash, user_id, expires_at)
			SELECT sha256(convert_to($1, 'UTF8')), id, now() + interval '15 minutes' FROM users WHERE email = $2`,
			fmt.Sprintf("token-%d", i), email); err != nil {
			t.Fatal(err)
		}
	}

	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}

	if n := count(t, d, `SELECT count(*) FROM magic_links ml JOIN users u ON u.id = ml.user_id
		WHERE u.email IN ('demo@estudio.test', 'outro@estudio.test')`); n != 0 {
		t.Errorf("seeded users have %d magic links after Run, want 0", n)
	}
	if n := count(t, d, `SELECT count(*) FROM magic_links ml JOIN users u ON u.id = ml.user_id
		WHERE u.email = 'other@example.test'`); n != 1 {
		t.Errorf("other user has %d magic links after Run, want 1", n)
	}
}

func TestSeedDemoClientsAreWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range demoClients {
		if seen[c.Email] {
			t.Errorf("duplicate email %s", c.Email)
		}
		seen[c.Email] = true
	}
	if len(demoClients) != 24 {
		t.Fatalf("%d demo clients, want 24", len(demoClients))
	}
}

// tenantCount counts a tenant table's rows in one studio, as the system role.
func tenantCount(t *testing.T, d testdb.DB, slug, table string) int {
	t.Helper()
	return tenantCountWhere(t, d, slug, table, "true")
}

func tenantCountWhere(t *testing.T, d testdb.DB, slug, table, where string) int {
	t.Helper()
	ctx := context.Background()
	tx, err := d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var n int
	err = tx.QueryRow(ctx, `SELECT count(*) FROM (SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)) s,
		LATERAL (SELECT 1 FROM `+table+` WHERE `+where+`) r`, tenantID(t, d, slug).String()).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

// tenantID is the id of a seeded studio.
func tenantID(t *testing.T, d testdb.DB, slug string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := d.Owner.QueryRow(context.Background(), `SELECT id FROM tenants WHERE slug = $1`, slug).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// snapshot is every seeded row count the second run must leave alone.
func snapshot(t *testing.T, d testdb.DB) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, s := range []string{"demo", "outro", "guest-studio"} {
		out["clients:"+s], _ = clientsOf(t, d, s)
	}
	for table, sql := range map[string]string{
		"tenants":     `SELECT count(*) FROM tenants`,
		"users":       `SELECT count(*) FROM users`,
		"memberships": `SELECT count(*) FROM memberships`,
	} {
		out[table] = count(t, d, sql)
	}
	// guest_spots and client_artists are tenant tables: counted per studio, as system.
	for _, table := range []string{"guest_spots", "client_artists"} {
		for _, s := range []string{"demo", "outro", "guest-studio"} {
			out[table+":"+s] = tenantCount(t, d, s, table)
		}
	}
	return out
}

func TestSeedIsFictionalAndIdempotent(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}
	first := snapshot(t, d)
	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}
	second := snapshot(t, d)
	for k, v := range first {
		if second[k] != v {
			t.Errorf("%s changed on the second run: %d -> %d", k, v, second[k])
		}
	}
	if first["clients:guest-studio"] != 2 || first["guest_spots:demo"] != 2 || first["client_artists:demo"] != 3 {
		t.Errorf("snapshot = %v, want 2 guest-studio clients, 2 spots, 3 assignments", first)
	}

	phone := regexp.MustCompile(`^\+447700900\d{3}$`)
	ctxTx := context.Background()
	for _, slug := range []string{"demo", "outro", "guest-studio"} {
		err := rls.New(d.Owner).WithTenant(ctxTx, rls.System(tenantID(t, d, slug)), func(q *sqlc.Queries) error {
			cs, err := q.ListClients(ctxTx)
			if err != nil {
				return err
			}
			for _, c := range cs {
				if c.PhoneE164 == nil || !phone.MatchString(*c.PhoneE164) {
					t.Errorf("%s: %s phone = %q, want +447700900xxx", slug, c.Name, deref(c.PhoneE164))
				}
				if c.InstagramHandle == nil || !strings.HasPrefix(*c.InstagramHandle, "tp.demo.") {
					t.Errorf("%s: %s handle = %q, want tp.demo. prefix", slug, c.Name, deref(c.InstagramHandle))
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	var guestID uuid.UUID
	if err := d.Owner.QueryRow(ctx, `SELECT id FROM users WHERE email = 'guest@estudio.test'`).Scan(&guestID); err != nil {
		t.Fatal(err)
	}
	var active bool
	err := rls.New(d.Owner).WithTenant(ctx, rls.Scope{TenantID: tenantID(t, d, "demo"), UserID: guestID, Role: rls.RoleGuestInactive}, func(q *sqlc.Queries) error {
		var err error
		active, err = q.GuestAccessActive(ctx, time.Now())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if !active {
		t.Error("GuestAccessActive for the guest at the demo studio = false, want true")
	}
	if n := count(t, d, `SELECT count(*) FROM memberships m JOIN tenants t ON t.id = m.tenant_id
		WHERE m.user_id = '`+guestID.String()+`' AND ((t.slug = 'demo' AND m.role = 'guest') OR (t.slug = 'guest-studio' AND m.role = 'owner'))`); n != 2 {
		t.Errorf("guest memberships = %d, want guest at demo and owner of guest-studio", n)
	}
}

// The demo guest keeps an active and an upcoming spot however late the seed runs again:
// ten days on, the first spot has ended and a new confirmed one is added, the invited one
// is still upcoming and stays, and a same-day re-run adds nothing.
func TestSeedKeepsGuestSpotCurrent(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	real := now
	t.Cleanup(func() { now = real })
	day0 := time.Now()
	spots := func(status string) int {
		return tenantCountWhere(t, d, "demo", "guest_spots", "status = '"+status+"'")
	}

	now = func() time.Time { return day0 }
	for range 2 {
		if err := Run(ctx, d.Owner); err != nil {
			t.Fatal(err)
		}
	}
	if spots("confirmed") != 1 || spots("invited") != 1 {
		t.Fatalf("after day D: confirmed %d, invited %d, want 1 and 1", spots("confirmed"), spots("invited"))
	}

	later := day0.AddDate(0, 0, 10)
	now = func() time.Time { return later }
	for range 2 {
		if err := Run(ctx, d.Owner); err != nil {
			t.Fatal(err)
		}
	}
	if spots("confirmed") != 2 || spots("invited") != 1 {
		t.Errorf("after D+10: confirmed %d, invited %d, want 2 and 1", spots("confirmed"), spots("invited"))
	}
	var guestID uuid.UUID
	if err := d.Owner.QueryRow(ctx, `SELECT id FROM users WHERE email = 'guest@estudio.test'`).Scan(&guestID); err != nil {
		t.Fatal(err)
	}
	var active bool
	err := rls.New(d.Owner).WithTenant(ctx, rls.Scope{TenantID: tenantID(t, d, "demo"), UserID: guestID, Role: rls.RoleGuestInactive}, func(q *sqlc.Queries) error {
		var err error
		active, err = q.GuestAccessActive(ctx, later)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if !active {
		t.Error("GuestAccessActive at D+10 = false, want true")
	}
}
