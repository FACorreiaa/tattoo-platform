package main

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/features/vip"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

func input() studio {
	return studio{Slug: "Casa-Negra", Name: " Casa Negra ", Owner: " Dona@Casa.Test", Locale: "es", TimeZone: "Europe/Madrid"}
}

// tiers are a studio's tiers, read as the system scope.
func tiers(t *testing.T, r *rls.Runner, id uuid.UUID) []sqlc.VipTier {
	t.Helper()
	var out []sqlc.VipTier
	err := r.WithTenant(context.Background(), rls.System(id), func(q *sqlc.Queries) error {
		var err error
		out, err = q.ListVipTiers(context.Background())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Everything here runs on the runtime pool: a production pod holds no other credentials.
func TestCreate(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)

	got, err := create(ctx, r, input())
	if err != nil {
		t.Fatal(err)
	}
	if !got.Created || got.Slug != "casa-negra" || got.Owner != "dona@casa.test" {
		t.Fatalf("create = %+v, want a new casa-negra owned by dona@casa.test", got)
	}

	var name, locale, zone, role string
	err = d.Owner.QueryRow(ctx, `SELECT t.name, t.default_locale, t.time_zone, m.role
		FROM tenants t JOIN memberships m ON m.tenant_id = t.id JOIN users u ON u.id = m.user_id
		WHERE t.slug = 'casa-negra' AND u.email = 'dona@casa.test'`).Scan(&name, &locale, &zone, &role)
	if err != nil {
		t.Fatal(err)
	}
	if name != "Casa Negra" || locale != "es" || zone != "Europe/Madrid" || role != "owner" {
		t.Errorf("stored %q, %s, %s, %s", name, locale, zone, role)
	}

	wantDefaultTiers(t, tiers(t, r, got.ID), "es")
}

// wantDefaultTiers fails unless have is the default tiers with perks in locale.
func wantDefaultTiers(t *testing.T, have []sqlc.VipTier, locale string) {
	t.Helper()
	want := vip.DefaultTiers(locale)
	if len(have) != len(want) {
		t.Fatalf("%d tiers, want the %d defaults", len(have), len(want))
	}
	slices.SortFunc(have, func(a, b sqlc.VipTier) int { return int(a.Rank) - int(b.Rank) })
	for i, w := range want {
		if h := have[i]; h.Name != w.Name || int(h.MinScore) != w.MinScore || h.Perks != w.Perks {
			t.Errorf("tier %d = %+v, want %+v", i+1, h, w)
		}
	}
}

// A run that stopped between the studio and its tiers is finished by running it again.
func TestCreateAgainFinishesTheTiers(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)

	in, err := input().normalize()
	if err != nil {
		t.Fatal(err)
	}
	first, err := ensureStudio(ctx, r, in) // the first step alone, as if the second had failed
	if err != nil {
		t.Fatal(err)
	}
	if n := len(tiers(t, r, first.ID)); n != 0 {
		t.Fatalf("%d tiers after the first step, want none", n)
	}

	again := input()
	again.Name = "Another Name"
	again.Locale = "en" // the studio keeps its own, es, and its tiers follow it
	got, err := create(ctx, r, again)
	if err != nil {
		t.Fatal(err)
	}
	if got.Created || got.ID != first.ID {
		t.Fatalf("second run = %+v, want the existing studio %s", got, first.ID)
	}
	wantDefaultTiers(t, tiers(t, r, first.ID), "es")
	var name string
	if err := d.Owner.QueryRow(ctx, `SELECT name FROM tenants WHERE id = $1`, first.ID).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "Casa Negra" {
		t.Errorf("the second run renamed the studio to %q", name)
	}
}

// A slug that belongs to someone else is refused, and nothing is written: no user, no
// membership in the other studio.
func TestCreateRefusesATakenSlug(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	if _, err := create(ctx, r, input()); err != nil {
		t.Fatal(err)
	}
	other := input()
	other.Owner = "intruso@x.test"
	if _, err := create(ctx, r, other); !errors.Is(err, errSlugTaken) {
		t.Fatalf("err = %v, want errSlugTaken", err)
	}
	var users, members int
	if err := d.Owner.QueryRow(ctx, `SELECT (SELECT count(*) FROM users), (SELECT count(*) FROM memberships)`).Scan(&users, &members); err != nil {
		t.Fatal(err)
	}
	if users != 1 || members != 1 {
		t.Errorf("%d users and %d memberships, want only the first studio's", users, members)
	}
}

// Working at a studio is not owning it: an artist there cannot "finish" it as its owner.
func TestCreateRefusesAMemberWhoIsNotTheOwner(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	got, err := create(ctx, r, input())
	if err != nil {
		t.Fatal(err)
	}
	artist := input()
	artist.Owner = "artista@casa.test"
	err = r.Global(ctx, func(q *sqlc.Queries) error {
		id, err := q.EnsureUserByEmail(ctx, artist.Owner)
		if err != nil {
			return err
		}
		return q.EnsureMembership(ctx, sqlc.EnsureMembershipParams{UserID: id, TenantID: got.ID, Role: "artist"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := create(ctx, r, artist); !errors.Is(err, errSlugTaken) {
		t.Fatalf("err = %v, want errSlugTaken", err)
	}
}

func TestCreateRefusesBadInput(t *testing.T) {
	d := testdb.New(t)
	for name, c := range map[string]struct {
		change func(*studio)
		want   error
	}{
		"reserved slug":  {func(s *studio) { s.Slug = "app" }, tenancy.ErrReservedSlug},
		"malformed slug": {func(s *studio) { s.Slug = "casa negra" }, tenancy.ErrInvalidSlug},
		"blank name":     {func(s *studio) { s.Name = "  " }, errBadName},
		"bad email":      {func(s *studio) { s.Owner = "dona" }, errBadOwner},
		"bad locale":     {func(s *studio) { s.Locale = "pt-BR" }, errBadLocale},
		"no zone":        {func(s *studio) { s.TimeZone = "" }, errBadTimeZone},
		"server's zone":  {func(s *studio) { s.TimeZone = "Local" }, errBadTimeZone},
		"unknown zone":   {func(s *studio) { s.TimeZone = "Europe/Porto" }, errBadTimeZone},
	} {
		t.Run(name, func(t *testing.T) {
			in := input()
			c.change(&in)
			if _, err := create(context.Background(), rls.New(d.Runtime), in); !errors.Is(err, c.want) {
				t.Errorf("err = %v, want %v", err, c.want)
			}
		})
	}
	var n int
	if err := d.Owner.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM tenants) + (SELECT count(*) FROM users)`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("%d rows written by refused input, want none", n)
	}
}

// The studio starts with the ten default styles, named in its locale, and a second run adds none.
func TestCreateStudioAddsStyles(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	for range 2 {
		got, err := create(ctx, r, input())
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		err = r.WithTenant(ctx, rls.System(got.ID), func(q *sqlc.Queries) error {
			rows, err := q.ListStyles(ctx)
			for _, s := range rows {
				names = append(names, s.Name)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(names) != 10 || names[2] != "Realismo" || names[4] != "Neotradicional" {
			t.Fatalf("styles = %v, want ten in es", names)
		}
	}
}

// A studio that exists from before the styles feature (migration 00015) gets its ten defaults
// when the operator runs create-studio again with its slug and owner.
func TestCreateAgainGivesAnExistingStudioItsStyles(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	first, err := create(ctx, r, input())
	if err != nil {
		t.Fatal(err)
	}
	// Back to how the studio was before the styles existed, on the owner pool: app_runtime
	// may not delete styles.
	tx, err := d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, first.ID.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM styles`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := create(ctx, r, input())
	if err != nil {
		t.Fatal(err)
	}
	if got.Created || got.ID != first.ID {
		t.Fatalf("second run = %+v, want the same studio, not created", got)
	}
	var n int
	err = r.WithTenant(ctx, rls.System(got.ID), func(q *sqlc.Queries) error {
		rows, err := q.ListStyles(ctx)
		n = len(rows)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != 10 {
		t.Errorf("%d styles after the second run, want the ten defaults", n)
	}
}
