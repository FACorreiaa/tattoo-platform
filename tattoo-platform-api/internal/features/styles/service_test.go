package styles_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/styles"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

func tenant(t *testing.T, d testdb.DB, slug string) sqlc.Tenant {
	t.Helper()
	tn, err := sqlc.New(d.Owner).CreateTenant(context.Background(), sqlc.CreateTenantParams{Slug: slug, Name: slug, DefaultLocale: "pt-PT"})
	if err != nil {
		t.Fatal(err)
	}
	return tn
}

func owner(tn sqlc.Tenant) tenancy.Principal {
	return tenancy.Principal{UserID: uuid.New(), TenantID: tn.ID, Role: "owner"}
}

// The ten defaults come once, in order, named in the studio's locale.
func TestEnsureDefaultStylesOnce(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	svc := styles.NewService(rls.New(d.Runtime))
	tn := tenant(t, d, "alpha")
	for range 2 {
		if err := svc.EnsureDefaultStyles(ctx, tn.ID, "pt-PT"); err != nil {
			t.Fatal(err)
		}
	}
	got, err := svc.List(ctx, owner(tn), false)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Fineline", "Blackwork", "Realismo", "Old school", "Neo-tradicional", "Japonês", "Mitologia grega", "Romano", "Freestyle", "Lettering"} //nolint:misspell // pt-PT
	if len(got) != len(want) {
		t.Fatalf("got %d styles, want %d: %+v", len(got), len(want), got)
	}
	for i, s := range got {
		if s.Name != want[i] || s.Position != i || s.Archived {
			t.Errorf("style %d = %+v, want %q at position %d", i, s, want[i], i)
		}
	}
	// A studio with styles of its own is left alone.
	other := tenant(t, d, "bravo")
	if _, err := svc.Create(ctx, owner(other), "Dotwork", nil); err != nil {
		t.Fatal(err)
	}
	if err := svc.EnsureDefaultStyles(ctx, other.ID, "en"); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.List(ctx, owner(other), false); len(got) != 1 {
		t.Fatalf("a studio with a style got %d after EnsureDefaultStyles, want 1", len(got))
	}
}

func TestCreateStyleValidates(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	svc := styles.NewService(rls.New(d.Runtime))
	tn := tenant(t, d, "alpha")
	p := owner(tn)

	for name, in := range map[string]string{"empty": "  ", "41 runes": strings.Repeat("é", 41)} {
		if _, err := svc.Create(ctx, p, in, nil); !errors.Is(err, styles.ErrBadName) {
			t.Errorf("%s: err = %v, want ErrBadName", name, err)
		}
	}
	if _, err := svc.Create(ctx, p, strings.Repeat("é", 40), nil); err != nil {
		t.Fatalf("40 runes: %v", err)
	}
	if _, err := svc.Create(ctx, p, "Dotwork", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, p, " DOTWORK ", nil); !errors.Is(err, styles.ErrNameTaken) {
		t.Errorf("duplicate with other case: err = %v, want ErrNameTaken", err)
	}
	// 2 active so far; fill to 40, the 41st is refused.
	for i := range 38 {
		if _, err := svc.Create(ctx, p, "s"+strings.Repeat("x", i+1), nil); err != nil {
			t.Fatalf("style %d: %v", i, err)
		}
	}
	if _, err := svc.Create(ctx, p, "one too many", nil); !errors.Is(err, styles.ErrTooMany) {
		t.Errorf("41st: err = %v, want ErrTooMany", err)
	}
	// Archiving one frees a place.
	list, _ := svc.List(ctx, p, false)
	if _, err := svc.Archive(ctx, p, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, p, "one too many", nil); err != nil {
		t.Errorf("after archiving: %v", err)
	}
}
