package portfolio_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
)

// group creates a tag group of target ("post" or "photo") in tenant and returns its id.
func (s studio) group(t *testing.T, tenant uuid.UUID, name, target string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var id uuid.UUID
	if err := s.sys.WithTenant(ctx, rls.System(tenant), func(q *sqlc.Queries) error {
		g, err := q.CreateStyleGroup(ctx, sqlc.CreateStyleGroupParams{TenantID: tenant, Name: name, Target: target})
		id = g.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

// styleIn creates an active value in group of tenant.
func (s studio) styleIn(t *testing.T, tenant, group uuid.UUID, name string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var id uuid.UUID
	if err := s.sys.WithTenant(ctx, rls.System(tenant), func(q *sqlc.Queries) error {
		st, err := q.CreateStyle(ctx, sqlc.CreateStyleParams{TenantID: tenant, Name: name, GroupID: &group})
		id = st.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

func (s studio) archiveGroup(t *testing.T, id uuid.UUID) {
	t.Helper()
	s.asSystem(t, s.a.ID, `UPDATE style_groups SET archived_at = now() WHERE id = $1`, id)
}

// photoStyleOf is the Tipo of a media of alpha, nil when none.
func (s studio) photoStyleOf(t *testing.T, id uuid.UUID) *uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var out *uuid.UUID
	if err := s.sys.WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
		m, err := q.GetMedia(ctx, id)
		out = m.PhotoStyleID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// tagRows are the style ids stored on a post of alpha, sorted.
func (s studio) tagRows(t *testing.T, post uuid.UUID) []uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var out []uuid.UUID
	if err := s.sys.WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
		rows, err := q.ListPostStyleIDs(ctx, []uuid.UUID{post})
		for _, r := range rows {
			out = append(out, r.StyleID)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return sorted(out)
}

// tipos is the photoStyleId of each media of a console post answer, by mediaId (nil when
// the field is absent).
func tipos(t *testing.T, rec *httptest.ResponseRecorder) map[uuid.UUID]*uuid.UUID {
	t.Helper()
	var body struct {
		Media []struct {
			MediaID      uuid.UUID  `json:"mediaId"`
			PhotoStyleID *uuid.UUID `json:"photoStyleId"`
		} `json:"media"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v: %s", err, rec.Body)
	}
	out := make(map[uuid.UUID]*uuid.UUID, len(body.Media))
	for _, m := range body.Media {
		out[m.MediaID] = m.PhotoStyleID
	}
	return out
}

// tipoImage is one image of a post in a request, with its Tipo.
type tipoImage struct {
	MediaID      uuid.UUID  `json:"mediaId"`
	PhotoStyleID *uuid.UUID `json:"photoStyleId,omitempty"`
}

func TestPostTagsValidate(t *testing.T) {
	s := newStudio(t)
	estilo, assunto := s.group(t, s.a.ID, "Estilo", "post"), s.group(t, s.a.ID, "Assunto", "post")
	tipo := s.group(t, s.a.ID, "Tipo", "photo")
	var tags []uuid.UUID
	for i := range 5 {
		tags = append(tags, s.styleIn(t, s.a.ID, estilo, fmt.Sprintf("Estilo %d", i)), s.styleIn(t, s.a.ID, assunto, fmt.Sprintf("Assunto %d", i)))
	}
	extra := s.styleIn(t, s.a.ID, assunto, "Assunto extra")
	cicatrizada := s.styleIn(t, s.a.ID, tipo, "Cicatrizada")
	loose := s.style(t, s.a.ID, "Solto", 9) // ungrouped
	gone := s.style(t, s.a.ID, "Old", 10)
	s.archiveStyle(t, gone)
	foreign := s.style(t, s.b.ID, "Fine line", 0)

	create := func(session string, user uuid.UUID, styles any) *httptest.ResponseRecorder {
		body := map[string]any{"caption": "work", "media": images(s.ready(t, user))}
		if styles != nil {
			body["styleIds"] = styles
		}
		return s.createPostIn(t, session, s.a.ID, body)
	}

	// Ten across two groups is the most; eleven is too many.
	wantStyles(t, "no styleIds", create(s.artist, s.artistID, nil), http.StatusCreated)
	rec := create(s.artist, s.artistID, tags)
	wantStyles(t, "ten tags", rec, http.StatusCreated, tags...)
	post := decodeJSON[postBody](t, rec)
	wantError(t, create(s.artist, s.artistID, append(slices.Clone(tags), extra)), http.StatusUnprocessableEntity, "too_many_tags")
	wantStyles(t, "an ungrouped value", create(s.artist, s.artistID, []uuid.UUID{loose, tags[0]}), http.StatusCreated, loose, tags[0])
	for _, ids := range [][]uuid.UUID{
		{tags[0], tags[0]}, // listed twice
		{uuid.New()},       // unknown
		{gone},             // archived
		{foreign},          // another studio's
		{cicatrizada},      // a Tipo value is not a tag
		{tags[0], cicatrizada},
	} {
		wantError(t, create(s.artist, s.artistID, ids), http.StatusUnprocessableEntity, "invalid_style")
	}

	// A guest tags their post, and can read the values to do it.
	rec = create(s.guest, s.guestID, []uuid.UUID{tags[0]})
	wantStyles(t, "guest", rec, http.StatusCreated, tags[0])
	guestPost := decodeJSON[postBody](t, rec)
	wantError(t, create(s.guest, s.guestID, []uuid.UUID{gone}), http.StatusUnprocessableEntity, "invalid_style")
	wantError(t, create(s.guest, s.guestID, []uuid.UUID{cicatrizada}), http.StatusUnprocessableEntity, "invalid_style")
	wantStyles(t, "guest replaces", s.patchPost(t, s.guest, guestPost.ID, map[string]any{"styleIds": []uuid.UUID{tags[1], tags[2]}}), http.StatusOK, tags[1], tags[2])

	// Read back, in the list too.
	wantStyles(t, "get", s.getPost(t, s.artist, post.ID), http.StatusOK, tags...)
	recList := s.call(t, http.MethodGet, "/posts", s.artist, uuid.Nil, nil)
	wantOK(t, recList, http.StatusOK)
	var list struct {
		Items []struct {
			ID       uuid.UUID    `json:"id"`
			StyleIDs *[]uuid.UUID `json:"styleIds"`
		} `json:"items"`
	}
	if err := json.Unmarshal(recList.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	var listed bool
	for _, it := range list.Items {
		if it.StyleIDs == nil {
			t.Fatalf("list: post %s has no styleIds array", it.ID)
		}
		if it.ID == post.ID {
			listed = slices.Equal(sorted(*it.StyleIDs), sorted(tags))
		}
	}
	if !listed {
		t.Errorf("list: the post's styleIds are not its ten tags: %s", recList.Body)
	}

	// Update: left out keeps, given replaces, empty clears.
	wantStyles(t, "patch without styleIds", s.patchPost(t, s.artist, post.ID, map[string]any{"caption": "new"}), http.StatusOK, tags...)
	wantStyles(t, "patch replaces", s.patchPost(t, s.artist, post.ID, map[string]any{"styleIds": tags[:2]}), http.StatusOK, tags[:2]...)
	wantError(t, s.patchPost(t, s.artist, post.ID, map[string]any{"styleIds": append(slices.Clone(tags), extra)}), http.StatusUnprocessableEntity, "too_many_tags")
	for _, id := range []uuid.UUID{gone, foreign, cicatrizada} {
		wantError(t, s.patchPost(t, s.artist, post.ID, map[string]any{"styleIds": []uuid.UUID{id}}), http.StatusUnprocessableEntity, "invalid_style")
	}
	wantStyles(t, "a refused patch changes nothing", s.getPost(t, s.artist, post.ID), http.StatusOK, tags[:2]...)

	// An archived value the post already has stays, and is kept when sent back (ruling 5);
	// a newly added archived one is refused.
	s.archiveStyle(t, tags[1])
	wantStyles(t, "the archived tag listed", s.getPost(t, s.artist, post.ID), http.StatusOK, tags[:2]...)
	wantStyles(t, "sent back with a new one", s.patchPost(t, s.artist, post.ID, map[string]any{"styleIds": []uuid.UUID{tags[0], tags[1], tags[2]}}), http.StatusOK, tags[:3]...)
	wantError(t, s.patchPost(t, s.artist, post.ID, map[string]any{"styleIds": []uuid.UUID{tags[0], gone}}), http.StatusUnprocessableEntity, "invalid_style")
	wantStyles(t, "the archived tag drops", s.patchPost(t, s.artist, post.ID, map[string]any{"styleIds": []uuid.UUID{tags[0], tags[2]}}), http.StatusOK, tags[0], tags[2])
	wantError(t, s.patchPost(t, s.artist, post.ID, map[string]any{"styleIds": []uuid.UUID{tags[0], tags[1]}}), http.StatusUnprocessableEntity, "invalid_style")

	// A value of an archived group counts as archived: kept when the post has it, refused
	// when new.
	s.archiveGroup(t, assunto)
	wantStyles(t, "a tag of an archived group, sent back", s.patchPost(t, s.artist, post.ID, map[string]any{"styleIds": []uuid.UUID{tags[0], tags[2]}}), http.StatusOK, tags[0], tags[2])
	wantError(t, s.patchPost(t, s.artist, post.ID, map[string]any{"styleIds": []uuid.UUID{tags[0], tags[2], tags[3]}}), http.StatusUnprocessableEntity, "invalid_style")
	wantStyles(t, "cleared", s.patchPost(t, s.artist, post.ID, map[string]any{"styleIds": []uuid.UUID{}}), http.StatusOK)

	// Who may change the post is decided before its tags are looked at.
	wantError(t, s.patchPost(t, s.artist2, post.ID, map[string]any{"styleIds": []uuid.UUID{uuid.New()}}), http.StatusForbidden, "not_post_artist")
	wantError(t, s.patchPost(t, s.guest, post.ID, map[string]any{"styleIds": []uuid.UUID{uuid.New()}}), http.StatusNotFound, "post_not_found")

	// A tagged post is deleted with its tags, by a guest too.
	wantOK(t, s.call(t, http.MethodDelete, "/posts/"+guestPost.ID.String(), s.guest, s.a.ID, nil), http.StatusNoContent)
	wantOK(t, s.call(t, http.MethodDelete, "/posts/"+post.ID.String(), s.artist, s.a.ID, nil), http.StatusNoContent)
}

func TestPhotoTipo(t *testing.T) {
	s := newStudio(t)
	estilo := s.group(t, s.a.ID, "Estilo", "post")
	tipo := s.group(t, s.a.ID, "Tipo", "photo")
	fine := s.styleIn(t, s.a.ID, estilo, "Fine line")
	cicatrizada, fresca := s.styleIn(t, s.a.ID, tipo, "Cicatrizada"), s.styleIn(t, s.a.ID, tipo, "Fresca")
	foreignGroup := s.group(t, s.b.ID, "Tipo", "photo")
	foreign := s.styleIn(t, s.b.ID, foreignGroup, "Cicatrizada")

	m1, m2, m3 := s.ready(t, s.artistID), s.ready(t, s.artistID), s.ready(t, s.artistID)
	post := s.newPost(t, s.artist, false, m1, m2, m3)
	for id, got := range tipos(t, s.getPost(t, s.artist, post.ID)) {
		if got != nil {
			t.Errorf("a new post: %s has Tipo %s, want none", id, got)
		}
	}

	set := func(imgs ...tipoImage) *httptest.ResponseRecorder {
		return s.patchPost(t, s.artist, post.ID, map[string]any{"media": imgs})
	}
	wantTipos := func(what string, rec *httptest.ResponseRecorder, want map[uuid.UUID]uuid.UUID) {
		t.Helper()
		if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
			t.Fatalf("%s: status %d: %s", what, rec.Code, rec.Body)
		}
		got := tipos(t, rec)
		for id, g := range got {
			w, ok := want[id]
			switch {
			case ok && (g == nil || *g != w):
				t.Errorf("%s: %s has Tipo %v, want %s", what, id, g, w)
			case !ok && g != nil:
				t.Errorf("%s: %s has Tipo %s, want none", what, id, g)
			}
		}
	}

	// Cicatrizada on the second image shows on that mediaId.
	wantTipos("set", set(tipoImage{MediaID: m1}, tipoImage{m2, &cicatrizada}, tipoImage{MediaID: m3}), map[uuid.UUID]uuid.UUID{m2: cicatrizada})
	wantTipos("get", s.getPost(t, s.artist, post.ID), map[uuid.UUID]uuid.UUID{m2: cicatrizada})
	// A reorder keeps it on the same photo.
	rec := set(tipoImage{MediaID: m3}, tipoImage{m2, &cicatrizada}, tipoImage{MediaID: m1})
	wantTipos("reorder", rec, map[uuid.UUID]uuid.UUID{m2: cicatrizada})
	if got := decodeJSON[postBody](t, rec).mediaIDs(); !slices.Equal(got, []uuid.UUID{m3, m2, m1}) {
		t.Errorf("order = %v, want m3, m2, m1", got)
	}
	// Changing it, on another photo too.
	wantTipos("change", set(tipoImage{m3, &fresca}, tipoImage{m2, &cicatrizada}, tipoImage{m1, &fresca}), map[uuid.UUID]uuid.UUID{m1: fresca, m2: cicatrizada, m3: fresca})

	// A post-group value, an unknown one and another studio's are refused, and nothing
	// changes.
	for _, id := range []uuid.UUID{fine, uuid.New(), foreign} {
		wantError(t, set(tipoImage{m3, &id}, tipoImage{m2, &cicatrizada}, tipoImage{m1, &fresca}), http.StatusUnprocessableEntity, "invalid_photo_style")
	}
	wantTipos("refused", s.getPost(t, s.artist, post.ID), map[uuid.UUID]uuid.UUID{m1: fresca, m2: cicatrizada, m3: fresca})

	// Leaving photoStyleId out on a media write clears it.
	wantTipos("cleared", set(tipoImage{MediaID: m3}, tipoImage{m2, &cicatrizada}, tipoImage{MediaID: m1}), map[uuid.UUID]uuid.UUID{m2: cicatrizada})
	if got := s.photoStyleOf(t, m3); got != nil {
		t.Errorf("m3 stored Tipo = %s, want none", got)
	}
	// A write without media leaves the Tipos alone.
	wantTipos("no media", s.patchPost(t, s.artist, post.ID, map[string]any{"caption": "new"}), map[uuid.UUID]uuid.UUID{m2: cicatrizada})

	// An archived Tipo the photo has is kept when sent back; a new one is refused.
	s.archiveStyle(t, cicatrizada)
	wantTipos("archived, sent back", set(tipoImage{MediaID: m3}, tipoImage{m2, &cicatrizada}, tipoImage{MediaID: m1}), map[uuid.UUID]uuid.UUID{m2: cicatrizada})
	wantError(t, set(tipoImage{m3, &cicatrizada}, tipoImage{m2, &cicatrizada}, tipoImage{MediaID: m1}), http.StatusUnprocessableEntity, "invalid_photo_style")
	// The same for another archived Tipo.
	s.archiveStyle(t, fresca)
	wantError(t, set(tipoImage{m3, &fresca}, tipoImage{m2, &cicatrizada}, tipoImage{MediaID: m1}), http.StatusUnprocessableEntity, "invalid_photo_style")
	wantTipos("clear it", set(tipoImage{MediaID: m3}, tipoImage{MediaID: m2}, tipoImage{MediaID: m1}), map[uuid.UUID]uuid.UUID{})

	// Create takes a Tipo too.
	live := s.styleIn(t, s.a.ID, tipo, "Curada")
	m4 := s.ready(t, s.artistID)
	rec = s.createPostIn(t, s.artist, s.a.ID, map[string]any{"caption": "work", "media": []tipoImage{{m4, &live}}})
	wantTipos("create", rec, map[uuid.UUID]uuid.UUID{m4: live})
	wantError(t, s.createPostIn(t, s.artist, s.a.ID, map[string]any{"caption": "work", "media": []tipoImage{{s.ready(t, s.artistID), &fine}}}), http.StatusUnprocessableEntity, "invalid_photo_style")
}

func TestGuestTagsOnlyOwnPosts(t *testing.T) {
	s := newStudio(t)
	s.activeGuest(t, s.a, "guest2@elsewhere.test")
	guest2 := s.signIn("guest2@elsewhere.test")
	estilo := s.group(t, s.a.ID, "Estilo", "post")
	tipo := s.group(t, s.a.ID, "Tipo", "photo")
	fine, black := s.styleIn(t, s.a.ID, estilo, "Fine line"), s.styleIn(t, s.a.ID, estilo, "Blackwork")
	cicatrizada, fresca := s.styleIn(t, s.a.ID, tipo, "Cicatrizada"), s.styleIn(t, s.a.ID, tipo, "Fresca")

	// A guest tags their own post and sets a Tipo on their own photo.
	g1 := s.ready(t, s.guestID)
	rec := s.createPostIn(t, s.guest, s.a.ID, map[string]any{
		"caption": "mine", "media": []tipoImage{{g1, &cicatrizada}}, "styleIds": []uuid.UUID{fine},
	})
	wantStyles(t, "guest create", rec, http.StatusCreated, fine)
	own := decodeJSON[postBody](t, rec)
	if got := tipos(t, rec)[g1]; got == nil || *got != cicatrizada {
		t.Errorf("guest create: Tipo = %v, want %s", got, cicatrizada)
	}
	wantStyles(t, "guest update", s.patchPost(t, s.guest, own.ID, map[string]any{
		"styleIds": []uuid.UUID{fine, black}, "media": []tipoImage{{g1, &fresca}},
	}), http.StatusOK, fine, black)
	if got := s.photoStyleOf(t, g1); got == nil || *got != fresca {
		t.Errorf("guest update: stored Tipo = %v, want %s", got, fresca)
	}

	// Another guest cannot tag it, or change its photo's Tipo: it does not exist for them.
	before := s.tagRows(t, own.ID)
	rec = s.call(t, http.MethodPatch, "/posts/"+own.ID.String(), guest2, s.a.ID, map[string]any{
		"styleIds": []uuid.UUID{black}, "media": []tipoImage{{g1, &cicatrizada}},
	})
	wantError(t, rec, http.StatusNotFound, "post_not_found")
	if got := s.tagRows(t, own.ID); !slices.Equal(got, before) {
		t.Errorf("post_styles after the other guest's update = %v, want %v", got, before)
	}
	if got := s.photoStyleOf(t, g1); got == nil || *got != fresca {
		t.Errorf("stored Tipo after the other guest's update = %v, want %s", got, fresca)
	}
	// The same for the artist's post.
	a1 := s.ready(t, s.artistID)
	artistPost := s.createPostIn(t, s.artist, s.a.ID, map[string]any{"caption": "work", "media": []tipoImage{{a1, &cicatrizada}}, "styleIds": []uuid.UUID{fine}})
	wantOK(t, artistPost, http.StatusCreated)
	ap := decodeJSON[postBody](t, artistPost)
	wantError(t, s.patchPost(t, s.guest, ap.ID, map[string]any{"styleIds": []uuid.UUID{black}}), http.StatusNotFound, "post_not_found")
	if got := s.tagRows(t, ap.ID); !slices.Equal(got, []uuid.UUID{fine}) {
		t.Errorf("the artist's tags = %v, want %v", got, []uuid.UUID{fine})
	}

	// The owner puts a photo of theirs in the guest's post and gives it a Tipo. The guest
	// cannot see it, and saving their post leaves it as it is.
	h := s.ready(t, s.ownerID)
	wantOK(t, s.patchPost(t, s.owner, own.ID, map[string]any{"media": []tipoImage{{g1, &fresca}, {h, &cicatrizada}}}), http.StatusOK)
	if got := s.photoStyleOf(t, h); got == nil || *got != cicatrizada {
		t.Fatalf("owner's photo Tipo = %v, want %s", got, cicatrizada)
	}
	rec = s.patchPost(t, s.guest, own.ID, map[string]any{"media": []tipoImage{{g1, &cicatrizada}}})
	wantOK(t, rec, http.StatusOK)
	if got := s.photoStyleOf(t, h); got == nil || *got != cicatrizada {
		t.Errorf("the hidden image's Tipo after the guest's save = %v, want %s", got, cicatrizada)
	}
	if got := s.photoStyleOf(t, g1); got == nil || *got != cicatrizada {
		t.Errorf("the guest's own image Tipo = %v, want %s", got, cicatrizada)
	}
	// The guest cannot reach it by naming it either.
	wantError(t, s.patchPost(t, s.guest, own.ID, map[string]any{"media": []tipoImage{{g1, &cicatrizada}, {h, &fresca}}}), http.StatusUnprocessableEntity, "media_not_found")
	if got := s.photoStyleOf(t, h); got == nil || *got != cicatrizada {
		t.Errorf("the hidden image's Tipo after the guest named it = %v, want %s", got, cicatrizada)
	}
}
