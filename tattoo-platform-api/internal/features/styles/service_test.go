package styles_test

import (
	"context"
	"errors"
	"maps"
	"slices"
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

// groupNames maps each group's name to the names of its active values, read as the system scope.
func groupNames(t *testing.T, d testdb.DB, tn sqlc.Tenant) (map[string][]string, []string) {
	t.Helper()
	ctx := context.Background()
	out := map[string][]string{}
	var ungrouped []string
	err := rls.New(d.Runtime).WithTenant(ctx, rls.System(tn.ID), func(q *sqlc.Queries) error {
		groups, err := q.ListStyleGroups(ctx)
		if err != nil {
			return err
		}
		names := map[uuid.UUID]string{}
		for i := range groups {
			g := groups[i]
			names[g.ID] = g.Name
			out[g.Name] = nil
		}
		all, err := q.ListStyles(ctx)
		if err != nil {
			return err
		}
		for _, s := range all {
			if s.GroupID == nil {
				ungrouped = append(ungrouped, s.Name)
				continue
			}
			out[names[*s.GroupID]] = append(out[names[*s.GroupID]], s.Name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out, ungrouped
}

// A new studio gets Estilo, Assunto and Tipo, with every default in its group.
func TestEnsureDefaultGroupsNewStudio(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	svc := styles.NewService(rls.New(d.Runtime))
	tn := tenant(t, d, "groups-new")
	if err := svc.EnsureDefaultStyles(ctx, tn.ID, "pt-PT"); err != nil {
		t.Fatal(err)
	}
	skipped, err := svc.EnsureDefaultGroups(ctx, tn.ID, "pt-PT")
	if err != nil || len(skipped) != 0 {
		t.Fatalf("EnsureDefaultGroups = %v, %v; want nothing skipped", skipped, err)
	}
	got, ungrouped := groupNames(t, d, tn)
	if len(ungrouped) != 0 {
		t.Errorf("ungrouped: %v", ungrouped)
	}
	want := map[string][]string{
		"Estilo":  {"Fineline", "Blackwork", "Realismo", "Old school", "Neo-tradicional", "Japonês", "Freestyle", "Lettering"}, //nolint:misspell // pt-PT
		"Assunto": {"Mitologia grega", "Romano", "Animais"},
		"Tipo":    {"Cicatrizada", "Fresca", "Flash", "Esboço"},
	}
	for g, names := range want {
		slices.Sort(names)
		slices.Sort(got[g])
		if !slices.Equal(got[g], names) {
			t.Errorf("%s = %v, want %v", g, got[g], names)
		}
	}
	if len(got) != 3 {
		t.Errorf("groups = %v, want three", got)
	}
}

// The second call changes nothing, and a value made in between stays ungrouped.
func TestEnsureDefaultGroupsOnce(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	svc := styles.NewService(rls.New(d.Runtime))
	tn := tenant(t, d, "groups-once")
	if err := svc.EnsureDefaultStyles(ctx, tn.ID, "en"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.EnsureDefaultGroups(ctx, tn.ID, "en"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, owner(tn), "Dotwork", nil); err != nil {
		t.Fatal(err)
	}
	skipped, err := svc.EnsureDefaultGroups(ctx, tn.ID, "en")
	if err != nil || len(skipped) != 0 {
		t.Fatalf("second call = %v, %v", skipped, err)
	}
	got, ungrouped := groupNames(t, d, tn)
	if !slices.Equal(ungrouped, []string{"Dotwork"}) {
		t.Errorf("ungrouped = %v, want [Dotwork]", ungrouped)
	}
	if len(got) != 3 || len(got["Type"]) != 4 || len(got["Subject"]) != 3 {
		t.Errorf("groups after the second call = %v", got)
	}
}

// The studio's own groups do not stand in for the photo group: it is added after them, with
// its four values, and nothing else changes. A second run then changes nothing.
func TestEnsureDefaultGroupsAddsAMissingPhotoGroup(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	svc := styles.NewService(rls.New(d.Runtime))
	photo := []string{"Cicatrizada", "Fresca", "Flash", "Esboço"}
	for _, tc := range []struct {
		slug    string
		groups  []string // the owner's own, in order; the last is archived when archive is set
		archive bool
		values  []string // ungrouped, beside the defaults
		want    string   // the photo group's name
		skipped []string
	}{
		{slug: "own-group", groups: []string{"Tamanho"}, want: "Tipo"},
		{slug: "own-tipo", groups: []string{"Tamanho", "tipo"}, want: "Tipo da foto"},
		{slug: "archived-tipo", groups: []string{"Tamanho", "TIPO"}, archive: true, want: "Tipo da foto"},
		{slug: "own-flash", groups: []string{"Tamanho"}, values: []string{"flash"}, want: "Tipo", skipped: []string{"Flash"}},
	} {
		t.Run(tc.slug, func(t *testing.T) {
			tn := tenant(t, d, tc.slug)
			p := owner(tn)
			if err := svc.EnsureDefaultStyles(ctx, tn.ID, "pt-PT"); err != nil {
				t.Fatal(err)
			}
			for _, name := range tc.values {
				if _, err := svc.Create(ctx, p, name, nil); err != nil {
					t.Fatal(err)
				}
			}
			for i, name := range tc.groups {
				g, err := svc.CreateGroup(ctx, p, name)
				if err != nil {
					t.Fatal(err)
				}
				if tc.archive && i == len(tc.groups)-1 {
					if _, err := svc.ArchiveGroup(ctx, p, g.ID); err != nil {
						t.Fatal(err)
					}
				}
			}
			if _, err := svc.Create(ctx, p, "Pequeno", nil); err != nil {
				t.Fatal(err)
			}
			_, before := groupNames(t, d, tn)

			skipped, err := svc.EnsureDefaultGroups(ctx, tn.ID, "pt-PT")
			if err != nil || !slices.Equal(skipped, tc.skipped) {
				t.Fatalf("EnsureDefaultGroups = %v, %v; want %v skipped", skipped, err, tc.skipped)
			}
			got, ungrouped := groupNames(t, d, tn)
			if !slices.Equal(ungrouped, before) {
				t.Errorf("ungrouped = %v, want them untouched: %v", ungrouped, before)
			}
			if len(got) != len(tc.groups)+1 {
				t.Errorf("groups = %v, want the owner's %v and %s", got, tc.groups, tc.want)
			}
			for _, name := range tc.groups {
				if len(got[name]) != 0 {
					t.Errorf("%s = %v, want it untouched", name, got[name])
				}
			}
			want := slices.DeleteFunc(slices.Clone(photo), func(v string) bool { return slices.Contains(tc.skipped, v) })
			if !slices.Equal(got[tc.want], want) {
				t.Errorf("%s = %v, want %v", tc.want, got[tc.want], want)
			}
			wantPhotoGroupLast(t, d, tn, tc.want)

			if skipped, err := svc.EnsureDefaultGroups(ctx, tn.ID, "pt-PT"); err != nil || len(skipped) != 0 {
				t.Fatalf("second run = %v, %v", skipped, err)
			}
			again, ungroupedAgain := groupNames(t, d, tn)
			if !maps.EqualFunc(again, got, slices.Equal[[]string]) || !slices.Equal(ungroupedAgain, ungrouped) {
				t.Errorf("the second run changed the tags: %v %v, then %v %v", got, ungrouped, again, ungroupedAgain)
			}
		})
	}
}

// wantPhotoGroupLast fails unless tn's one photo group is called name and comes after every
// other group.
func wantPhotoGroupLast(t *testing.T, d testdb.DB, tn sqlc.Tenant, name string) {
	t.Helper()
	ctx := context.Background()
	var groups []sqlc.StyleGroup
	if err := rls.New(d.Runtime).WithTenant(ctx, rls.System(tn.ID), func(q *sqlc.Queries) error {
		var err error
		groups, err = q.ListStyleGroups(ctx)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(groups, func(g sqlc.StyleGroup) bool { return g.Target == styles.TargetPhoto })
	if at < 0 || groups[at].Name != name {
		t.Fatalf("groups = %+v, want the photo group %s", groups, name)
	}
	for i := range groups {
		if i != at && groups[i].Position >= groups[at].Position {
			t.Errorf("%s is at position %d, not before the photo group's %d", groups[i].Name, groups[i].Position, groups[at].Position)
		}
	}
}

// With both names taken there is no name to give the photo group: the error says which, and
// nothing is written, on a second run too.
func TestEnsureDefaultGroupsPhotoNamesTaken(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	svc := styles.NewService(rls.New(d.Runtime))
	tn := tenant(t, d, "groups-clash")
	for _, name := range []string{"tipo", "TIPO DA FOTO"} {
		if _, err := svc.CreateGroup(ctx, owner(tn), name); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		_, err := svc.EnsureDefaultGroups(ctx, tn.ID, "pt-PT")
		if err == nil || !strings.Contains(err.Error(), `"Tipo"`) || !strings.Contains(err.Error(), `"Tipo da foto"`) {
			t.Fatalf("err = %v, want one that names Tipo and Tipo da foto", err)
		}
		got, ungrouped := groupNames(t, d, tn)
		if len(got) != 2 || len(got["tipo"])+len(got["TIPO DA FOTO"])+len(ungrouped) != 0 {
			t.Errorf("groups = %v, ungrouped = %v, want nothing written", got, ungrouped)
		}
	}
}
