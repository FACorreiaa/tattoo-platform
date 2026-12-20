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
