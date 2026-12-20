package portfolio_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
)

// style creates an active style at position in tenant and returns its id.
func (s studio) style(t *testing.T, tenant uuid.UUID, name string, position int16) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var id uuid.UUID
	if err := s.sys.WithTenant(ctx, rls.System(tenant), func(q *sqlc.Queries) error {
		st, err := q.CreateStyle(ctx, sqlc.CreateStyleParams{TenantID: tenant, Name: name, Position: position})
		id = st.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

func (s studio) archiveStyle(t *testing.T, id uuid.UUID) {
	t.Helper()
	s.asSystem(t, s.a.ID, `UPDATE styles SET archived_at = now() WHERE id = $1`, id)
}

// styleIDs is the styleIds of a console post answer, sorted. It fails when the field is
// absent or null: the contract says it is always an array.
func styleIDs(t *testing.T, rec *httptest.ResponseRecorder) []uuid.UUID {
	t.Helper()
	var body struct {
		StyleIDs *[]uuid.UUID `json:"styleIds"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v: %s", err, rec.Body)
	}
	if body.StyleIDs == nil {
		t.Fatalf("styleIds is absent or null: %s", rec.Body)
	}
	return sorted(*body.StyleIDs)
}

func sorted(ids []uuid.UUID) []uuid.UUID {
	out := slices.Clone(ids)
	slices.SortFunc(out, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	return out
}

func wantStyles(t *testing.T, what string, rec *httptest.ResponseRecorder, status int, want ...uuid.UUID) {
	t.Helper()
	wantOK(t, rec, status)
	if got := styleIDs(t, rec); !slices.Equal(got, sorted(want)) {
		t.Errorf("%s: styleIds = %v, want %v", what, got, sorted(want))
	}
}

func TestPostStylesValidate(t *testing.T) {
	s := newStudio(t)
	a, b, c, d := s.style(t, s.a.ID, "Fine line", 0), s.style(t, s.a.ID, "Blackwork", 1), s.style(t, s.a.ID, "Realism", 2), s.style(t, s.a.ID, "Lettering", 3)
	gone := s.style(t, s.a.ID, "Old", 4)
	s.archiveStyle(t, gone)
	foreign := s.style(t, s.b.ID, "Fine line", 0)

	create := func(session string, user uuid.UUID, styles any) *httptest.ResponseRecorder {
		body := map[string]any{"caption": "work", "media": images(s.ready(t, user))}
		if styles != nil {
			body["styleIds"] = styles
		}
		return s.createPostIn(t, session, s.a.ID, body)
	}

	// Create: none, some, and what is refused.
	wantStyles(t, "no styleIds", create(s.artist, s.artistID, nil), http.StatusCreated)
	rec := create(s.artist, s.artistID, []uuid.UUID{a, b})
	wantStyles(t, "two styles", rec, http.StatusCreated, a, b)
	post := decodeJSON[postBody](t, rec)
	wantStyles(t, "three styles", create(s.artist, s.artistID, []uuid.UUID{a, b, c}), http.StatusCreated, a, b, c)
	for _, ids := range [][]uuid.UUID{
		{a, b, c, d}, // four
		{a, a},       // listed twice
		{uuid.New()}, // unknown
		{gone},       // archived
		{foreign},    // another studio's
	} {
		wantError(t, create(s.artist, s.artistID, ids), http.StatusUnprocessableEntity, "invalid_style")
	}

	// A guest cannot read the styles table, and still tags their post.
	rec = create(s.guest, s.guestID, []uuid.UUID{a})
	wantStyles(t, "guest", rec, http.StatusCreated, a)
	guestPost := decodeJSON[postBody](t, rec)
	wantError(t, create(s.guest, s.guestID, []uuid.UUID{gone}), http.StatusUnprocessableEntity, "invalid_style")
	wantStyles(t, "guest reads", s.getPost(t, s.guest, guestPost.ID), http.StatusOK, a)
	wantStyles(t, "guest replaces", s.patchPost(t, s.guest, guestPost.ID, map[string]any{"styleIds": []uuid.UUID{b, c}}), http.StatusOK, b, c)

	// Read back.
	wantStyles(t, "get", s.getPost(t, s.artist, post.ID), http.StatusOK, a, b)
	var listed bool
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
	for _, it := range list.Items {
		if it.StyleIDs == nil {
			t.Fatalf("list: post %s has no styleIds array", it.ID)
		}
		if it.ID == post.ID {
			listed = slices.Equal(sorted(*it.StyleIDs), sorted([]uuid.UUID{a, b}))
		}
	}
	if !listed {
		t.Errorf("list: the post's styleIds are not %v: %s", []uuid.UUID{a, b}, recList.Body)
	}

	// Update: left out keeps, given replaces, empty clears.
	wantStyles(t, "patch without styleIds", s.patchPost(t, s.artist, post.ID, map[string]any{"caption": "new"}), http.StatusOK, a, b)
	wantStyles(t, "patch replaces", s.patchPost(t, s.artist, post.ID, map[string]any{"styleIds": []uuid.UUID{b, c}}), http.StatusOK, b, c)
	wantError(t, s.patchPost(t, s.artist, post.ID, map[string]any{"styleIds": []uuid.UUID{a, b, c, d}}), http.StatusUnprocessableEntity, "invalid_style")
	wantError(t, s.patchPost(t, s.artist, post.ID, map[string]any{"styleIds": []uuid.UUID{gone}}), http.StatusUnprocessableEntity, "invalid_style")
	wantError(t, s.patchPost(t, s.artist, post.ID, map[string]any{"styleIds": []uuid.UUID{foreign}}), http.StatusUnprocessableEntity, "invalid_style")
	wantStyles(t, "a refused patch changes nothing", s.getPost(t, s.artist, post.ID), http.StatusOK, b, c)

	// A style archived after the post was tagged stays on it until the tags are sent
	// again: it cannot be sent back, and the refused update leaves the tags as they were.
	s.archiveStyle(t, c)
	wantError(t, s.patchPost(t, s.artist, post.ID, map[string]any{"styleIds": []uuid.UUID{b, c}}), http.StatusUnprocessableEntity, "invalid_style")
	wantStyles(t, "tags after the refused update", s.getPost(t, s.artist, post.ID), http.StatusOK, b, c)
	wantStyles(t, "patch without styleIds keeps the archived tag", s.patchPost(t, s.artist, post.ID, map[string]any{"caption": "newer"}), http.StatusOK, b, c)
	wantStyles(t, "the archived tag drops", s.patchPost(t, s.artist, post.ID, map[string]any{"styleIds": []uuid.UUID{b}}), http.StatusOK, b)
	wantStyles(t, "cleared", s.patchPost(t, s.artist, post.ID, map[string]any{"styleIds": []uuid.UUID{}}), http.StatusOK)

	// Who may change the post is decided before its styles are looked at.
	wantError(t, s.patchPost(t, s.artist2, post.ID, map[string]any{"styleIds": []uuid.UUID{uuid.New()}}), http.StatusForbidden, "not_post_artist")
	wantError(t, s.patchPost(t, s.guest, post.ID, map[string]any{"styleIds": []uuid.UUID{uuid.New()}}), http.StatusNotFound, "post_not_found")

	// A tagged post is deleted with its tags, by a guest too.
	wantOK(t, s.call(t, http.MethodDelete, "/posts/"+guestPost.ID.String(), s.guest, s.a.ID, nil), http.StatusNoContent)
	wantStyles(t, "tag again", s.patchPost(t, s.artist, post.ID, map[string]any{"styleIds": []uuid.UUID{a}}), http.StatusOK, a)
	wantOK(t, s.call(t, http.MethodDelete, "/posts/"+post.ID.String(), s.artist, s.a.ID, nil), http.StatusNoContent)
}

// publicStyles are the styles of a public post answer, as "name" strings in order. It
// fails when the field is absent or null.
func publicStyles(t *testing.T, raw json.RawMessage) []string {
	t.Helper()
	var body struct {
		Styles *[]struct {
			ID   uuid.UUID `json:"id"`
			Name string    `json:"name"`
		} `json:"styles"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("decode: %v: %s", err, raw)
	}
	if body.Styles == nil {
		t.Fatalf("styles is absent or null: %s", raw)
	}
	out := make([]string, 0, len(*body.Styles))
	for _, st := range *body.Styles {
		if st.ID == uuid.Nil {
			t.Fatalf("a style has no id: %s", raw)
		}
		out = append(out, st.Name)
	}
	return out
}

// publicPage is a page of alpha's public posts with query: each post's id and style names.
type publicPage struct {
	ids    []uuid.UUID
	styles map[uuid.UUID][]string
	next   string
}

func (s studio) publicPage(t *testing.T, query string) publicPage {
	t.Helper()
	rec := s.call(t, http.MethodGet, "/public/studios/alpha/posts"+query, "", uuid.Nil, nil)
	wantOK(t, rec, http.StatusOK)
	var body struct {
		Items      []json.RawMessage `json:"items"`
		NextCursor string            `json:"nextCursor"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Items == nil {
		t.Fatalf("items is absent or null: %s", rec.Body)
	}
	page := publicPage{styles: map[uuid.UUID][]string{}, next: body.NextCursor}
	for _, raw := range body.Items {
		var p struct {
			ID uuid.UUID `json:"id"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatal(err)
		}
		page.ids = append(page.ids, p.ID)
		page.styles[p.ID] = publicStyles(t, raw)
	}
	return page
}

func TestGalleryStyleFilter(t *testing.T) {
	s := newStudio(t)
	// Blackwork is first in the studio's order, whatever the order of the tags.
	fine, black := s.style(t, s.a.ID, "Fine line", 1), s.style(t, s.a.ID, "Blackwork", 0)
	unused := s.style(t, s.a.ID, "Realism", 2)
	foreign := s.style(t, s.b.ID, "Fine line", 0)

	publish := func(styles ...uuid.UUID) uuid.UUID {
		rec := s.createPostIn(t, s.artist, s.a.ID, map[string]any{
			"caption": "work", "media": images(s.ready(t, s.artistID)), "publish": true, "styleIds": styles,
		})
		wantOK(t, rec, http.StatusCreated)
		return decodeJSON[postBody](t, rec).ID
	}
	p1 := publish(fine)
	p2 := publish(fine, black)
	p3 := publish()
	draft := s.createPostIn(t, s.artist, s.a.ID, map[string]any{"caption": "work", "media": images(s.ready(t, s.artistID)), "styleIds": []uuid.UUID{fine}})
	wantOK(t, draft, http.StatusCreated)

	all := s.publicPage(t, "")
	if !slices.Equal(all.ids, []uuid.UUID{p3, p2, p1}) {
		t.Fatalf("all = %v, want %v", all.ids, []uuid.UUID{p3, p2, p1})
	}
	if got := all.styles[p2]; !slices.Equal(got, []string{"Blackwork", "Fine line"}) {
		t.Errorf("p2 styles = %v, want Blackwork then Fine line (the studio's order)", got)
	}
	if got := all.styles[p1]; !slices.Equal(got, []string{"Fine line"}) {
		t.Errorf("p1 styles = %v", got)
	}
	if got := all.styles[p3]; len(got) != 0 {
		t.Errorf("p3 styles = %v, want none", got)
	}

	if got := s.publicPage(t, "?style="+fine.String()); !slices.Equal(got.ids, []uuid.UUID{p2, p1}) {
		t.Errorf("fine line = %v, want %v (never the draft)", got.ids, []uuid.UUID{p2, p1})
	}
	if got := s.publicPage(t, "?style="+black.String()); !slices.Equal(got.ids, []uuid.UUID{p2}) {
		t.Errorf("blackwork = %v, want %v", got.ids, []uuid.UUID{p2})
	}
	// The filter keeps the keyset pages.
	first := s.publicPage(t, "?limit=1&style="+fine.String())
	if !slices.Equal(first.ids, []uuid.UUID{p2}) || first.next == "" {
		t.Fatalf("first page = %v next %q, want p2 and a cursor", first.ids, first.next)
	}
	second := s.publicPage(t, "?limit=1&style="+fine.String()+"&cursor="+first.next)
	if !slices.Equal(second.ids, []uuid.UUID{p1}) || second.next != "" {
		t.Errorf("second page = %v next %q, want p1 and no cursor", second.ids, second.next)
	}
	// What matches nothing: a style with no post, another studio's, an unknown one, a
	// malformed one. The studio is still resolved first.
	for _, q := range []string{unused.String(), foreign.String(), uuid.NewString(), "not-a-uuid"} {
		if got := s.publicPage(t, "?style="+q); len(got.ids) != 0 || got.next != "" {
			t.Errorf("style=%s: %v, want no post", q, got.ids)
		}
	}
	wantError(t, s.call(t, http.MethodGet, "/public/studios/nowhere/posts?style=not-a-uuid", "", uuid.Nil, nil), http.StatusNotFound, "studio_not_found")

	// One post.
	rec := s.call(t, http.MethodGet, "/public/studios/alpha/posts/"+p2.String(), "", uuid.Nil, nil)
	wantOK(t, rec, http.StatusOK)
	if got := publicStyles(t, rec.Body.Bytes()); !slices.Equal(got, []string{"Blackwork", "Fine line"}) {
		t.Errorf("post page styles = %v", got)
	}

	// An archived style leaves the public page: no tag shown, no post matched.
	s.archiveStyle(t, black)
	if got := s.publicPage(t, "").styles[p2]; !slices.Equal(got, []string{"Fine line"}) {
		t.Errorf("after archiving: p2 styles = %v, want Fine line alone", got)
	}
	if got := s.publicPage(t, "?style="+black.String()); len(got.ids) != 0 {
		t.Errorf("archived style matches %v, want none", got.ids)
	}
}
