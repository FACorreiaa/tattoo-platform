package insights_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
)

// post creates a post in tn, in state, titled title and tagged with styles, and returns
// its id. Its artist is a user nobody is signed in as.
func (s site) post(t *testing.T, tn sqlc.Tenant, state, title string, styles ...uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	s.owned(t, tn, func(ctx context.Context, q *sqlc.Queries) error {
		u, err := q.CreateUser(ctx, sqlc.CreateUserParams{Email: "artist-" + uuid.NewString() + "@example.test"})
		if err != nil {
			return err
		}
		p, err := q.CreatePost(ctx, sqlc.CreatePostParams{TenantID: tn.ID, ArtistUserID: u.ID, Title: &title, Caption: "work"})
		if err != nil {
			return err
		}
		id = p.ID
		if state != "draft" {
			if _, err := q.SetPostState(ctx, sqlc.SetPostStateParams{State: "published", ID: id}); err != nil {
				return err
			}
		}
		if state == "unpublished" {
			if _, err := q.SetPostState(ctx, sqlc.SetPostStateParams{State: state, ID: id}); err != nil {
				return err
			}
		}
		return q.InsertPostStyles(ctx, sqlc.InsertPostStylesParams{TenantID: tn.ID, PostID: id, StyleIds: styles})
	})
	return id
}

func (s site) postView(t *testing.T, slug, cookie string, post uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	return s.public(t, http.MethodPost, "/public/studios/"+slug+"/signals", cookie, map[string]any{"kind": "post_view", "postId": post})
}

// postViews is the anonymous post counter total of tn.
func (s site) postViews(t *testing.T, tn sqlc.Tenant) int {
	t.Helper()
	return s.count(t, tn, `SELECT coalesce(sum(views), 0) FROM post_view_daily`)
}

func (s site) styleViews(t *testing.T, tn sqlc.Tenant, style uuid.UUID) int {
	t.Helper()
	return s.count(t, tn, `SELECT coalesce(sum(views), 0) FROM style_view_daily WHERE style_id = $1`, style)
}

type topPostsBody struct {
	TopPosts *[]struct {
		PostID          uuid.UUID `json:"postId"`
		Title           *string   `json:"title"`
		Clients         int       `json:"clients"`
		AttributedViews int       `json:"attributedViews"`
		AnonymousViews  int       `json:"anonymousViews"`
	} `json:"topPosts"`
}

func TestPostViewAttributedAndAnonymous(t *testing.T) {
	s := newSite(t)
	raw := s.mint(t, s.clientA)
	x, y, gone := s.style(t, s.a, "Fine line"), s.style(t, s.a, "Blackwork"), s.style(t, s.a, "Old")
	post := s.post(t, s.a, "published", "Rosa", x, y, gone)
	s.archive(t, s.a, gone)

	// Anonymous: no cookie, then a known visitor who was never asked.
	want204(t, s.postView(t, "alpha", "", post))
	want204(t, s.postView(t, "alpha", raw, post))
	if n := s.postViews(t, s.a); n != 2 {
		t.Errorf("anonymous post views = %d, want 2", n)
	}
	for name, st := range map[string]uuid.UUID{"Fine line": x, "Blackwork": y} {
		if n := s.styleViews(t, s.a, st); n != 2 {
			t.Errorf("anonymous views of %s = %d, want 2 (one per post view)", name, n)
		}
	}
	if n := s.styleViews(t, s.a, gone); n != 0 {
		t.Errorf("anonymous views of the archived style = %d, want 0", n)
	}
	if n := s.count(t, s.a, `SELECT count(*) FROM client_signals WHERE kind IN ('post_view', 'style_view')`); n != 0 {
		t.Errorf("client signals = %d, want 0 without consent", n)
	}

	// Attributed: with consent, a signal for the post and one style_view per active tag,
	// once a day, and the counters stay.
	want204(t, s.consent(t, "alpha", raw, true))
	for range 3 {
		want204(t, s.postView(t, "alpha", raw, post))
	}
	if n := s.count(t, s.a, `SELECT count(*) FROM client_signals WHERE kind = 'post_view' AND subject_id = $1 AND client_id = $2 AND style_id IS NULL`, post, s.clientA); n != 1 {
		t.Errorf("post_view rows = %d, want 1 for three views in a day", n)
	}
	if n := s.count(t, s.a, `SELECT count(*) FROM client_signals WHERE kind = 'style_view' AND style_id IN ($1, $2) AND subject_id IS NULL`, x, y); n != 2 {
		t.Errorf("style_view rows = %d, want one per active tag", n)
	}
	if n := s.signalRows(t, s.a, "style_view"); n != 2 {
		t.Errorf("style_view rows = %d, want 2: none for the archived tag", n)
	}
	if n := s.postViews(t, s.a) + s.views(t, s.a); n != 2+4 {
		t.Errorf("anonymous counters = %d, want them unchanged by an attributed view (6)", n)
	}

	// The insights overview counts both.
	got := decode[topPostsBody](t, s.call(t, http.MethodGet, "/insights/overview", s.owner))
	if got.TopPosts == nil || len(*got.TopPosts) != 1 {
		t.Fatalf("topPosts = %+v, want the one post", got.TopPosts)
	}
	top := (*got.TopPosts)[0]
	if top.PostID != post || top.Title == nil || *top.Title != "Rosa" || top.Clients != 1 || top.AttributedViews != 1 || top.AnonymousViews != 2 {
		t.Errorf("top post = %+v, want Rosa with 1 client, 1 attributed day, 2 anonymous", top)
	}
}

// A post_view from a cookie that does not name a consenting client of this studio attributes
// nothing: no client_signals row, only the anonymous counters. The three ways it can fail are
// another studio's cookie, a revoked link and a withdrawn consent (as for style_view).
func TestPostViewUnattributedVisitors(t *testing.T) {
	s := newSite(t)
	styleB := s.style(t, s.b, "Blackwork")
	postB := s.post(t, s.b, "published", "Cobra", styleB)

	// A's consenting visitor, under B's slug.
	rawA := s.mint(t, s.clientA)
	want204(t, s.consent(t, "alpha", rawA, true))
	want204(t, s.postView(t, "bravo", rawA, postB))

	// A's own visitor after the link is revoked, and after consent is withdrawn.
	styleA := s.style(t, s.a, "Fine line")
	postA := s.post(t, s.a, "published", "Rosa", styleA)
	revoked := s.mint(t, s.clientA)
	want204(t, s.consent(t, "alpha", revoked, true))
	if rec := s.call(t, http.MethodPost, "/clients/"+s.clientA.String()+"/link/revoke", s.owner); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d", rec.Code)
	}
	want204(t, s.postView(t, "alpha", revoked, postA))
	want204(t, s.postView(t, "alpha", rawA, postA))

	withdrawn := s.mint(t, s.clientA)
	want204(t, s.consent(t, "alpha", withdrawn, true))
	want204(t, s.consent(t, "alpha", withdrawn, false))
	want204(t, s.postView(t, "alpha", withdrawn, postA))

	for name, tn := range map[string]sqlc.Tenant{"A": s.a, "B": s.b} {
		if n := s.count(t, tn, `SELECT count(*) FROM client_signals WHERE kind IN ('post_view', 'style_view')`); n != 0 {
			t.Errorf("%s client signals = %d, want 0", name, n)
		}
	}
	if n := s.postViews(t, s.b); n != 1 {
		t.Errorf("B anonymous post views = %d, want 1", n)
	}
	if n := s.postViews(t, s.a); n != 3 {
		t.Errorf("A anonymous post views = %d, want 3", n)
	}
	if n := s.styleViews(t, s.b, styleB); n != 1 {
		t.Errorf("B anonymous views of the tag = %d, want 1", n)
	}
	if n := s.styleViews(t, s.a, styleA); n != 3 {
		t.Errorf("A anonymous views of the tag = %d, want 3", n)
	}
}

func TestDraftPostViewDropped(t *testing.T) {
	s := newSite(t)
	raw := s.mint(t, s.clientA)
	want204(t, s.consent(t, "alpha", raw, true))
	x := s.style(t, s.a, "Fine line")
	other := s.style(t, s.b, "Fine line")
	draft := s.post(t, s.a, "draft", "Rascunho", x)
	unpublished := s.post(t, s.a, "unpublished", "Retirada", x)
	foreign := s.post(t, s.b, "published", "De outro", other)

	for _, cookie := range []string{"", raw} {
		want204(t, s.postView(t, "alpha", cookie, draft))
		want204(t, s.postView(t, "alpha", cookie, unpublished))
		want204(t, s.postView(t, "alpha", cookie, foreign))    // another studio's post
		want204(t, s.postView(t, "alpha", cookie, uuid.New())) // unknown post
		want204(t, s.postView(t, "nowhere", cookie, foreign))  // unknown studio
		want204(t, s.public(t, http.MethodPost, "/public/studios/alpha/signals", cookie, map[string]any{"kind": "post_view"}))
		want204(t, s.public(t, http.MethodPost, "/public/studios/alpha/signals", cookie, map[string]any{"kind": "post_view", "styleId": x}))
	}
	for _, tn := range []sqlc.Tenant{s.a, s.b} {
		if n := s.postViews(t, tn) + s.views(t, tn); n != 0 {
			t.Errorf("%s: anonymous counters = %d, want every view dropped", tn.Slug, n)
		}
		if n := s.count(t, tn, `SELECT count(*) FROM client_signals WHERE kind IN ('post_view', 'style_view')`); n != 0 {
			t.Errorf("%s: client signals = %d, want every view dropped", tn.Slug, n)
		}
	}
}

// A post_view spends the same allowance as a style_view: a caller over it moves neither
// the post counter nor the style counters.
func TestPostViewRateLimitDrops(t *testing.T) {
	s := newSite(t)
	x := s.style(t, s.a, "Fine line")
	post := s.post(t, s.a, "published", "Rosa", x)
	for range 60 {
		want204(t, s.view(t, "alpha", "", x))
	}
	for range 61 {
		want204(t, s.postView(t, "alpha", "", post))
	}
	if n := s.postViews(t, s.a); n != 60 {
		t.Errorf("anonymous post views = %d, want 60 (the 121st signal is dropped)", n)
	}
	if n := s.styleViews(t, s.a, x); n != 120 {
		t.Errorf("anonymous style views = %d, want 120", n)
	}
}

func TestOverviewTopPosts(t *testing.T) {
	r := newReadSite(t)
	before := r.call(t, http.MethodGet, "/insights/overview", r.owner)
	if got := decode[topPostsBody](t, before); got.TopPosts == nil || len(*got.TopPosts) != 0 {
		t.Fatalf("topPosts with no view must be an empty array: %s", before.Body)
	}
	views := func(tn sqlc.Tenant, post uuid.UUID, on string, n int) {
		r.owned(t, tn, func(ctx context.Context, q *sqlc.Queries) error {
			for range n {
				if err := q.IncrementPostView(ctx, sqlc.IncrementPostViewParams{TenantID: tn.ID, PostID: post, Day: day(on)}); err != nil {
					return err
				}
			}
			return nil
		})
	}
	seen := func(tn sqlc.Tenant, client, post uuid.UUID, on string) {
		r.owned(t, tn, func(ctx context.Context, q *sqlc.Queries) error {
			_, err := q.InsertSignal(ctx, sqlc.InsertSignalParams{TenantID: tn.ID, ClientID: client, Kind: "post_view", SubjectID: &post, Day: day(on)})
			return err
		})
	}
	// Rosa: Ana on two days and Dani on one, 4 anonymous inside the 90 days and 50 before
	// them (Sep 19 is the first day). Lobo: 6 anonymous. Old: only views before the window.
	// Gone is deleted. Twelve more with one view each fill the list past ten.
	rosa, lobo := r.post(t, r.a, "published", "Rosa"), r.post(t, r.a, "unpublished", "Lobo")
	old, gone := r.post(t, r.a, "published", "Velha"), r.post(t, r.a, "published", "Apagada")
	seen(r.a, r.ana, rosa, "2026-12-12")
	seen(r.a, r.ana, rosa, "2026-12-13")
	seen(r.a, r.dani, rosa, "2026-09-19")
	views(r.a, rosa, "2026-12-05", 4)
	views(r.a, rosa, "2026-09-18", 50)
	views(r.a, lobo, "2026-12-06", 6)
	views(r.a, old, "2026-09-18", 9)
	seen(r.a, r.bia, old, "2026-09-18")
	views(r.a, gone, "2026-12-06", 30)
	seen(r.a, r.ana, gone, "2026-12-06")
	r.owned(t, r.a, func(ctx context.Context, q *sqlc.Queries) error {
		_, err := q.DeletePost(ctx, gone)
		return err
	})
	for i := range 12 {
		views(r.a, r.post(t, r.a, "published", fmt.Sprintf("Mais %02d", i)), "2026-12-07", 1)
	}
	// Another studio's views count for nothing here.
	other := r.post(t, r.b, "published", "De outro")
	views(r.b, other, "2026-12-06", 99)

	got := decode[topPostsBody](t, r.call(t, http.MethodGet, "/insights/overview", r.owner))
	if got.TopPosts == nil || len(*got.TopPosts) != 10 {
		t.Fatalf("topPosts = %+v, want 10", got.TopPosts)
	}
	first, second := (*got.TopPosts)[0], (*got.TopPosts)[1]
	if first.PostID != rosa || first.Clients != 2 || first.AttributedViews != 3 || first.AnonymousViews != 4 {
		t.Errorf("first = %+v, want Rosa with 2 clients, 3 attributed days, 4 anonymous", first)
	}
	if second.PostID != lobo || second.Clients != 0 || second.AttributedViews != 0 || second.AnonymousViews != 6 {
		t.Errorf("second = %+v, want Lobo with 0, 0, 6", second)
	}
	for _, p := range *got.TopPosts {
		if p.PostID == old || p.PostID == gone || p.PostID == other {
			t.Errorf("topPosts lists %s (%v), which has no view to count here", p.PostID, p.Title)
		}
	}
}

// A post_view counts the post's post-group tags only: a Tipo value or a value of an
// archived group tagged on it (the running image could write one) gets no view.
func TestPostViewCountsPostGroupTagsOnly(t *testing.T) {
	s := newSite(t)
	raw := s.mint(t, s.clientA)
	x := s.style(t, s.a, "Fine line")
	tipo, _ := s.styleIn(t, s.a, "photo", "Cicatrizada")
	inGone, group := s.styleIn(t, s.a, "post", "Tinta")
	post := s.post(t, s.a, "published", "Rosa", x, tipo, inGone)
	s.owned(t, s.a, func(ctx context.Context, q *sqlc.Queries) error {
		_, err := q.ArchiveStyleGroup(ctx, sqlc.ArchiveStyleGroupParams{ID: group, Archived: true})
		return err
	})

	want204(t, s.postView(t, "alpha", "", post))
	if n := s.styleViews(t, s.a, x); n != 1 {
		t.Errorf("views of the post-group tag = %d, want 1", n)
	}
	for name, id := range map[string]uuid.UUID{"Tipo": tipo, "archived group": inGone} {
		if n := s.styleViews(t, s.a, id); n != 0 {
			t.Errorf("views of the %s value = %d, want 0", name, n)
		}
	}
	want204(t, s.consent(t, "alpha", raw, true))
	want204(t, s.postView(t, "alpha", raw, post))
	if n := s.signalRows(t, s.a, "style_view"); n != 1 {
		t.Errorf("style_view signals = %d, want 1 (the post-group tag)", n)
	}
}
