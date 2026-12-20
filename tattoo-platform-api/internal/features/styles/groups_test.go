package styles_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/styles"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// photoGroup gives tn its photo group (Tipo), the way create-studio will, and returns it.
func photoGroup(t *testing.T, d testdb.DB, tn sqlc.Tenant, position int16) sqlc.StyleGroup {
	t.Helper()
	ctx := context.Background()
	var g sqlc.StyleGroup
	err := rls.New(d.Owner).WithTenant(ctx, rls.System(tn.ID), func(q *sqlc.Queries) error {
		var err error
		g, err = q.CreateStyleGroup(ctx, sqlc.CreateStyleGroupParams{TenantID: tn.ID, Name: "Tipo", Target: styles.TargetPhoto, Position: position})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// photoValue adds a value to the photo group, as the seed will.
func photoValue(t *testing.T, d testdb.DB, tn sqlc.Tenant, g sqlc.StyleGroup, name string, position int16) sqlc.Style {
	t.Helper()
	ctx := context.Background()
	var st sqlc.Style
	err := rls.New(d.Owner).WithTenant(ctx, rls.System(tn.ID), func(q *sqlc.Queries) error {
		var err error
		st, err = q.CreateStyle(ctx, sqlc.CreateStyleParams{TenantID: tn.ID, Name: name, Position: position, GroupID: &g.ID})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func names(list []styles.Style) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = s.Name
	}
	return out
}

func TestCatalogueGroupsValues(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	svc := styles.NewService(rls.New(d.Runtime))
	tn := tenant(t, d, "alpha")
	p := owner(tn)

	estilo, err := svc.CreateGroup(ctx, p, "Estilo")
	if err != nil {
		t.Fatal(err)
	}
	assunto, err := svc.CreateGroup(ctx, p, "Assunto")
	if err != nil {
		t.Fatal(err)
	}
	tipo := photoGroup(t, d, tn, 2)
	for _, in := range []struct {
		name string
		g    *uuid.UUID
	}{{"Fineline", &estilo.ID}, {"Blackwork", &estilo.ID}, {"Dragão", &assunto.ID}, {"Solto", nil}} {
		if _, err := svc.Create(ctx, p, in.name, in.g); err != nil {
			t.Fatal(err)
		}
	}
	photoValue(t, d, tn, tipo, "Flash", 0)
	photoValue(t, d, tn, tipo, "Cicatrizada", 1)

	cat, err := svc.Catalogue(ctx, p, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Groups) != 3 {
		t.Fatalf("groups = %+v, want 3", cat.Groups)
	}
	want := []struct {
		name, target string
		values       []string
	}{{"Estilo", "post", []string{"Fineline", "Blackwork"}}, {"Assunto", "post", []string{"Dragão"}}, {"Tipo", "photo", []string{"Flash", "Cicatrizada"}}}
	for i, w := range want {
		g := cat.Groups[i]
		if g.Name != w.name || g.Target != w.target || g.Position != i || g.Archived || fmt.Sprint(names(g.Values)) != fmt.Sprint(w.values) {
			t.Errorf("group %d = %+v, want %+v", i, g, w)
		}
		for _, v := range g.Values {
			if v.GroupID == nil || *v.GroupID != g.ID {
				t.Errorf("value %+v of %s has group %v", v, g.Name, v.GroupID)
			}
		}
	}
	if fmt.Sprint(names(cat.Ungrouped)) != "[Solto]" {
		t.Errorf("ungrouped = %v, want [Solto]", names(cat.Ungrouped))
	}

	// An archived group is hidden with its values, until archived=true.
	if _, err := svc.ArchiveGroup(ctx, p, assunto.ID); err != nil {
		t.Fatal(err)
	}
	cat, _ = svc.Catalogue(ctx, p, false)
	if len(cat.Groups) != 2 || cat.Groups[0].Name != "Estilo" || cat.Groups[1].Name != "Tipo" {
		t.Errorf("without archived: %+v", cat.Groups)
	}
	cat, _ = svc.Catalogue(ctx, p, true)
	if len(cat.Groups) != 3 || cat.Groups[2].Name != "Assunto" || !cat.Groups[2].Archived || len(cat.Groups[2].Values) != 1 {
		t.Errorf("with archived: %+v", cat.Groups)
	}
}

func TestGroupWritesValidate(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	svc := styles.NewService(rls.New(d.Runtime))
	tn := tenant(t, d, "alpha")
	p := owner(tn)

	for name, in := range map[string]string{"empty": "  ", "41 runes": strings.Repeat("é", 41)} {
		if _, err := svc.CreateGroup(ctx, p, in); !errors.Is(err, styles.ErrBadGroupName) {
			t.Errorf("%s: err = %v, want ErrBadGroupName", name, err)
		}
	}
	first, err := svc.CreateGroup(ctx, p, "Estilo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateGroup(ctx, p, " ESTILO "); !errors.Is(err, styles.ErrGroupNameTaken) {
		t.Errorf("duplicate: err = %v, want ErrGroupNameTaken", err)
	}
	if _, err := svc.UpdateGroup(ctx, p, first.ID, ptr("estilo"), nil); err != nil {
		t.Errorf("renaming to its own name in another case: %v", err)
	}
	if _, err := svc.UpdateGroup(ctx, p, uuid.New(), ptr("x"), nil); !errors.Is(err, styles.ErrGroupNotFound) {
		t.Errorf("unknown group: err = %v, want ErrGroupNotFound", err)
	}
	if _, err := svc.UpdateGroup(ctx, p, first.ID, nil, ptr(-1)); !errors.Is(err, styles.ErrBadPosition) {
		t.Errorf("bad position: err = %v, want ErrBadPosition", err)
	}
	for i := 1; i < styles.MaxGroups; i++ {
		if _, err := svc.CreateGroup(ctx, p, fmt.Sprintf("Grupo %d", i)); err != nil {
			t.Fatalf("group %d: %v", i, err)
		}
	}
	if _, err := svc.CreateGroup(ctx, p, "Grupo 11"); !errors.Is(err, styles.ErrTooManyGroups) {
		t.Errorf("11th: err = %v, want ErrTooManyGroups", err)
	}
	// Archiving one frees a place; the restore is then refused at the cap.
	if _, err := svc.ArchiveGroup(ctx, p, first.ID); err != nil {
		t.Fatal(err)
	}
	extra, err := svc.CreateGroup(ctx, p, "Grupo 11")
	if err != nil {
		t.Fatalf("after archiving: %v", err)
	}
	if _, err := svc.RestoreGroup(ctx, p, first.ID); !errors.Is(err, styles.ErrTooManyGroups) {
		t.Errorf("restore at the cap: err = %v, want ErrTooManyGroups", err)
	}
	if got, err := svc.RestoreGroup(ctx, p, extra.ID); err != nil || got.Archived {
		t.Errorf("restoring an active group: %+v, %v", got, err)
	}

	// The photo group is renamed, never archived.
	tipo := photoGroup(t, d, tn, 20)
	if _, err := svc.ArchiveGroup(ctx, p, tipo.ID); !errors.Is(err, styles.ErrPhotoGroupLocked) {
		t.Errorf("archiving the photo group: err = %v, want ErrPhotoGroupLocked", err)
	}
	if g, err := svc.UpdateGroup(ctx, p, tipo.ID, ptr("Tipo de foto"), nil); err != nil || g.Name != "Tipo de foto" {
		t.Errorf("renaming the photo group: %+v, %v", g, err)
	}

	artist := p
	artist.Role = "artist"
	if _, err := svc.CreateGroup(ctx, artist, "Outro"); !errors.Is(err, styles.ErrOwnerOnly) {
		t.Errorf("artist create: err = %v, want ErrOwnerOnly", err)
	}
	if _, err := svc.ArchiveGroup(ctx, artist, first.ID); !errors.Is(err, styles.ErrOwnerOnly) {
		t.Errorf("artist archive: err = %v, want ErrOwnerOnly", err)
	}
}

func ptr[T any](v T) *T { return &v }

func TestMoveStyleBetweenGroups(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	svc := styles.NewService(rls.New(d.Runtime))
	tn := tenant(t, d, "alpha")
	p := owner(tn)

	estilo, _ := svc.CreateGroup(ctx, p, "Estilo")
	assunto, _ := svc.CreateGroup(ctx, p, "Assunto")
	old, _ := svc.CreateGroup(ctx, p, "Antigo")
	if _, err := svc.ArchiveGroup(ctx, p, old.ID); err != nil {
		t.Fatal(err)
	}
	tipo := photoGroup(t, d, tn, 5)
	flash := photoValue(t, d, tn, tipo, "Flash", 0)
	for _, n := range []string{"A", "B"} {
		if _, err := svc.Create(ctx, p, n, &assunto.ID); err != nil {
			t.Fatal(err)
		}
	}
	fine, err := svc.Create(ctx, p, "Fineline", &estilo.ID)
	if err != nil {
		t.Fatal(err)
	}

	moved, err := svc.Update(ctx, p, fine.ID, nil, nil, &assunto.ID)
	if err != nil {
		t.Fatal(err)
	}
	if moved.GroupID == nil || *moved.GroupID != assunto.ID || moved.Position != 2 {
		t.Errorf("moved = %+v, want last (position 2) in Assunto", moved)
	}
	// Staying in the group changes nothing, position included.
	if again, err := svc.Update(ctx, p, fine.ID, nil, nil, &assunto.ID); err != nil || again.Position != 2 {
		t.Errorf("same group: %+v, %v", again, err)
	}

	if _, err := svc.Update(ctx, p, fine.ID, nil, nil, &tipo.ID); !errors.Is(err, styles.ErrPhotoGroupLocked) {
		t.Errorf("into the photo group: err = %v, want ErrPhotoGroupLocked", err)
	}
	if _, err := svc.Update(ctx, p, flash.ID, nil, nil, &estilo.ID); !errors.Is(err, styles.ErrPhotoGroupLocked) {
		t.Errorf("out of the photo group: err = %v, want ErrPhotoGroupLocked", err)
	}
	if _, err := svc.Update(ctx, p, fine.ID, nil, nil, &old.ID); !errors.Is(err, styles.ErrBadGroup) {
		t.Errorf("into an archived group: err = %v, want ErrBadGroup", err)
	}
	unknown := uuid.New()
	if _, err := svc.Update(ctx, p, fine.ID, nil, nil, &unknown); !errors.Is(err, styles.ErrBadGroup) {
		t.Errorf("into an unknown group: err = %v, want ErrBadGroup", err)
	}
	if _, err := svc.Create(ctx, p, "Novo", &old.ID); !errors.Is(err, styles.ErrBadGroup) {
		t.Errorf("create in an archived group: err = %v, want ErrBadGroup", err)
	}
}

func TestCapPerGroup(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	svc := styles.NewService(rls.New(d.Runtime))
	tn := tenant(t, d, "alpha")
	p := owner(tn)

	estilo, _ := svc.CreateGroup(ctx, p, "Estilo")
	assunto, _ := svc.CreateGroup(ctx, p, "Assunto")
	for i := range styles.MaxActive {
		if _, err := svc.Create(ctx, p, fmt.Sprintf("e%d", i), &estilo.ID); err != nil {
			t.Fatalf("estilo %d: %v", i, err)
		}
	}
	if _, err := svc.Create(ctx, p, "a0", &assunto.ID); err != nil {
		t.Errorf("40 in Estilo stopped a value in Assunto: %v", err)
	}
	if _, err := svc.Create(ctx, p, "e40", &estilo.ID); !errors.Is(err, styles.ErrTooMany) {
		t.Errorf("41st in Estilo: err = %v, want ErrTooMany", err)
	}
	// The ungrouped values are a group of their own.
	if _, err := svc.Create(ctx, p, "u0", nil); err != nil {
		t.Errorf("ungrouped: %v", err)
	}
	// A move into a full group is refused.
	a0, _ := svc.Catalogue(ctx, p, false)
	if _, err := svc.Update(ctx, p, a0.Groups[1].Values[0].ID, nil, nil, &estilo.ID); !errors.Is(err, styles.ErrTooMany) {
		t.Errorf("move into a full group: err = %v, want ErrTooMany", err)
	}
}

func TestPublicStylesPostGroupsOnly(t *testing.T) {
	s := newSite(t)
	ctx := context.Background()
	svc := styles.NewService(rls.New(s.d.Runtime))
	p := owner(s.a)

	estilo, _ := svc.CreateGroup(ctx, p, "Estilo")
	assunto, _ := svc.CreateGroup(ctx, p, "Assunto")
	old, _ := svc.CreateGroup(ctx, p, "Antigo")
	tipo := photoGroup(t, s.d, s.a, 9)
	photoValue(t, s.d, s.a, tipo, "Flash", 0)
	for _, in := range []struct {
		name string
		g    *uuid.UUID
	}{{"Realismo", &estilo.ID}, {"Dragão", &assunto.ID}, {"Antiga", &old.ID}, {"Arquivada", &assunto.ID}} {
		if _, err := svc.Create(ctx, p, in.name, in.g); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := svc.List(ctx, p, false)
	for _, st := range list {
		if st.Name == "Arquivada" {
			if _, err := svc.Archive(ctx, p, st.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := svc.ArchiveGroup(ctx, p, old.ID); err != nil {
		t.Fatal(err)
	}
	// The default styles are ungrouped; one of them is archived too.
	var fineline styles.Style
	for _, st := range list {
		if st.Name == "Fineline" {
			fineline = st
		}
	}
	if _, err := svc.Archive(ctx, p, fineline.ID); err != nil {
		t.Fatal(err)
	}

	rec := s.call(t, http.MethodGet, "/public/studios/Alpha/styles", "", nil) // no session, any case
	if rec.Code != http.StatusOK {
		t.Fatalf("public list: %d %s", rec.Code, rec.Body)
	}
	got := names2(decode[listBody](t, rec).Items)
	// Estilo, Assunto, then the ungrouped, each in position order; no Tipo, none archived.
	for _, n := range got {
		switch n {
		case "Flash", "Antiga", "Arquivada", fineline.Name:
			t.Errorf("public list shows %q: %v", n, got)
		}
	}
	if len(got) < 3 || got[0] != "Realismo" || got[1] != "Dragão" {
		t.Errorf("public list = %v, want the groups' values first", got)
	}
	if len(got) != 2+9 {
		t.Errorf("public list has %d, want 11 (2 grouped, 9 ungrouped): %v", len(got), got)
	}
	if strings.Contains(rec.Body.String(), "archived") || strings.Contains(rec.Body.String(), "position") {
		t.Errorf("public list leaks fields: %s", rec.Body)
	}
	wantError(t, s.call(t, http.MethodGet, "/public/studios/nope/styles", "", nil), http.StatusNotFound, "studio_not_found")

	// The staff list is the post groups' too, and the archived ones follow with archived=true.
	staff := names2(decode[listBody](t, s.call(t, http.MethodGet, "/styles", s.owner, nil)).Items)
	if len(staff) != 11 {
		t.Errorf("staff list = %v, want 11", staff)
	}
	all := decode[listBody](t, s.call(t, http.MethodGet, "/styles?archived=true", s.owner, nil)).Items
	if len(all) != 13 || !all[12].Archived || all[11].Name == "Flash" {
		t.Errorf("staff list with archived = %+v, want 13 with the archived last, no Tipo", all)
	}
}

func names2(items []styleBody) []string {
	out := make([]string, len(items))
	for i, s := range items {
		out[i] = s.Name
	}
	return out
}

func TestGuestReadsStyleGroups(t *testing.T) {
	s := newSite(t)
	rec := s.call(t, http.MethodGet, "/style-groups", s.guest, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("guest listStyleGroups: %d %s", rec.Code, rec.Body)
	}
	type groupList struct {
		Items     []struct{ Name string } `json:"items"`
		Ungrouped []styleBody             `json:"ungrouped"`
	}
	if got := decode[groupList](t, rec); len(got.Ungrouped) != 10 || got.Items == nil {
		t.Errorf("guest sees %+v, want the 10 default values ungrouped and an items array", got)
	}
	wantError(t, s.call(t, http.MethodPost, "/style-groups", s.guest, map[string]any{"name": "X"}), http.StatusForbidden, "owner_only")
	wantError(t, s.call(t, http.MethodGet, "/styles", s.guest, nil), http.StatusForbidden, "forbidden_for_guest")
	wantError(t, s.call(t, http.MethodPost, "/style-groups", s.artist, map[string]any{"name": "X"}), http.StatusForbidden, "owner_only")

	// The owner's round trip over HTTP.
	rec = s.call(t, http.MethodPost, "/style-groups", s.owner, map[string]any{"name": " Estilo "})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create group: %d %s", rec.Code, rec.Body)
	}
	g := decode[struct {
		ID     uuid.UUID `json:"id"`
		Name   string    `json:"name"`
		Target string    `json:"target"`
		Values []any     `json:"values"`
	}](t, rec)
	if g.Name != "Estilo" || g.Target != "post" || g.Values == nil {
		t.Fatalf("created group = %+v", g)
	}
	wantError(t, s.call(t, http.MethodPost, "/style-groups", s.owner, map[string]any{"name": "estilo"}), http.StatusUnprocessableEntity, "style_group_name_taken")
	wantError(t, s.call(t, http.MethodPost, "/style-groups", s.owner, map[string]any{"name": ""}), http.StatusUnprocessableEntity, "invalid_style_group_name")
	wantError(t, s.call(t, http.MethodPatch, "/style-groups/"+uuid.NewString(), s.owner, map[string]any{"name": "x"}), http.StatusNotFound, "style_group_not_found")
	wantError(t, s.call(t, http.MethodPost, "/style-groups/"+uuid.NewString()+"/archive", s.owner, nil), http.StatusNotFound, "style_group_not_found")
	wantError(t, s.call(t, http.MethodPost, "/styles", s.owner, map[string]any{"name": "Z", "groupId": uuid.NewString()}), http.StatusUnprocessableEntity, "invalid_style_group")

	tipo := photoGroup(t, s.d, s.a, 5)
	wantError(t, s.call(t, http.MethodPost, "/style-groups/"+tipo.ID.String()+"/archive", s.owner, nil), http.StatusConflict, "photo_group_locked")
	rec = s.call(t, http.MethodPost, "/styles", s.owner, map[string]any{"name": "Fine", "groupId": g.ID})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create in group: %d %s", rec.Code, rec.Body)
	}
	fine := decode[struct {
		ID      uuid.UUID `json:"id"`
		GroupID uuid.UUID `json:"groupId"`
	}](t, rec)
	if fine.GroupID != g.ID {
		t.Errorf("groupId = %v, want %v", fine.GroupID, g.ID)
	}
	wantError(t, s.call(t, http.MethodPatch, "/styles/"+fine.ID.String(), s.owner, map[string]any{"groupId": tipo.ID}), http.StatusConflict, "photo_group_locked")
}
