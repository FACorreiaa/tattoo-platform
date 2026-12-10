package main

import (
	"context"
	"fmt"
	"testing"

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
	if n := count(t, d, `SELECT count(*) FROM memberships`); n != 2 {
		t.Errorf("memberships = %d, want 2 (one owner per studio)", n)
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
		t.Errorf("seed users = %d, want 2 with null locale", n)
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
