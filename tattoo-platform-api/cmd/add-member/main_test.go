package main

import (
	"context"
	"errors"
	"testing"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// studio creates the studio casa-negra with its owner, dona@casa.test.
func studio(t *testing.T, d testdb.DB) {
	t.Helper()
	ctx := context.Background()
	q := sqlc.New(d.Owner)
	locale := "pt-PT"
	tn, err := q.CreateTenant(ctx, sqlc.CreateTenantParams{Slug: "casa-negra", Name: "Casa Negra", DefaultLocale: "pt-PT"})
	if err != nil {
		t.Fatal(err)
	}
	u, err := q.CreateUser(ctx, sqlc.CreateUserParams{Email: "dona@casa.test", Locale: &locale})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.CreateMembership(ctx, sqlc.CreateMembershipParams{UserID: u.ID, TenantID: tn.ID, Role: "owner"}); err != nil {
		t.Fatal(err)
	}
}

// roles are the studio's members as "email role", in order.
func roles(t *testing.T, d testdb.DB) []string {
	t.Helper()
	rows, err := d.Owner.Query(context.Background(), `SELECT u.email || ' ' || m.role
		FROM memberships m JOIN users u ON u.id = m.user_id JOIN tenants t ON t.id = m.tenant_id
		WHERE t.slug = 'casa-negra' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func users(t *testing.T, d testdb.DB) int {
	t.Helper()
	var n int
	if err := d.Owner.QueryRow(context.Background(), `SELECT count(*) FROM users`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Everything here runs on the runtime pool: a production pod holds no other credentials.
func TestAdd(t *testing.T) {
	d := testdb.New(t)
	studio(t, d)
	ctx := context.Background()
	r := rls.New(d.Runtime)

	got, err := add(ctx, r, member{Slug: "Casa-Negra", Email: " Artista@Casa.Test", Role: "artist"})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Added || got.Slug != "casa-negra" || got.Email != "artista@casa.test" || got.Role != "artist" {
		t.Errorf("add = %+v, want artista@casa.test added to casa-negra as artist", got)
	}
	// A studio can have two owners.
	if _, err := add(ctx, r, member{Slug: "casa-negra", Email: "socia@casa.test", Role: "owner"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"artista@casa.test artist", "dona@casa.test owner", "socia@casa.test owner"}
	if have := roles(t, d); len(have) != 3 || have[0] != want[0] || have[1] != want[1] || have[2] != want[2] {
		t.Errorf("members = %q, want %q", have, want)
	}

	// Again with the same role changes nothing.
	got, err = add(ctx, r, member{Slug: "casa-negra", Email: "artista@casa.test", Role: "artist"})
	if err != nil || got.Added {
		t.Errorf("second run = %+v, %v, want no error and nothing added", got, err)
	}
}

// Someone with an account elsewhere keeps it, and their language.
func TestAddExistingUser(t *testing.T) {
	d := testdb.New(t)
	studio(t, d)
	ctx := context.Background()
	es := "es"
	if _, err := sqlc.New(d.Owner).CreateUser(ctx, sqlc.CreateUserParams{Email: "ana@x.test", Locale: &es}); err != nil {
		t.Fatal(err)
	}
	if _, err := add(ctx, rls.New(d.Runtime), member{Slug: "casa-negra", Email: "ana@x.test", Role: "assistant"}); err != nil {
		t.Fatal(err)
	}
	var locale string
	if err := d.Owner.QueryRow(ctx, `SELECT locale FROM users WHERE email = 'ana@x.test'`).Scan(&locale); err != nil {
		t.Fatal(err)
	}
	if locale != "es" || users(t, d) != 2 {
		t.Errorf("locale %s and %d users, want es and 2", locale, users(t, d))
	}
}

// A refusal writes nothing: no user, no membership, no change of role.
func TestAddRefuses(t *testing.T) {
	d := testdb.New(t)
	studio(t, d)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	for name, tc := range map[string]struct {
		in   member
		want error
	}{
		"another role":   {member{"casa-negra", "dona@casa.test", "assistant"}, errOtherRole},
		"unknown studio": {member{"casa-branca", "nova@casa.test", "artist"}, errNoStudio},
		"bad address":    {member{"casa-negra", "nova", "artist"}, errBadEmail},
		"no address":     {member{"casa-negra", "", "artist"}, errBadEmail},
		"no role":        {member{"casa-negra", "nova@casa.test", ""}, errBadRole},
		// A guest comes in through a guest spot, which decides when they have access.
		"guest": {member{"casa-negra", "nova@casa.test", "guest"}, errBadRole},
	} {
		if _, err := add(ctx, r, tc.in); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
	if have := roles(t, d); len(have) != 1 || have[0] != "dona@casa.test owner" {
		t.Errorf("members = %q, want the owner alone, still owner", have)
	}
	if n := users(t, d); n != 1 {
		t.Errorf("%d users, want 1", n)
	}
}
