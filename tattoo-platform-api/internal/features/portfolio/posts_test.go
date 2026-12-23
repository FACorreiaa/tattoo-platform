package portfolio_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/portfolio"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/storage"
)

// imageIn is one image of a post in a request.
type imageIn struct {
	MediaID uuid.UUID `json:"mediaId"`
	Alt     string    `json:"alt,omitempty"`
}

func images(ids ...uuid.UUID) []imageIn {
	out := make([]imageIn, 0, len(ids))
	for _, id := range ids {
		out = append(out, imageIn{MediaID: id})
	}
	return out
}

// postBody is a post as the console API answers it.
type postBody struct {
	ID           uuid.UUID  `json:"id"`
	Title        *string    `json:"title"`
	Caption      string     `json:"caption"`
	Credit       *string    `json:"credit"`
	State        string     `json:"state"`
	PublishedAt  *time.Time `json:"publishedAt"`
	ArtistUserID uuid.UUID  `json:"artistUserId"`
	Media        []struct {
		MediaID uuid.UUID `json:"mediaId"`
		Alt     *string   `json:"alt"`
		State   string    `json:"state"`
		Sources []source  `json:"sources"`
	} `json:"media"`
}

// mediaIDs is the post's media in order.
func (p postBody) mediaIDs() []uuid.UUID {
	out := make([]uuid.UUID, 0, len(p.Media))
	for _, m := range p.Media {
		out = append(out, m.MediaID)
	}
	return out
}

// mediaRow stores a media row of kind for user in tenant, in state, as the system scope.
// No file is stored. A ready one has the variants of a 1000 × 750 JPEG: 400 and 800.
func (s studio) mediaRow(t *testing.T, tenant, user uuid.UUID, kind, state string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var id uuid.UUID
	if err := s.sys.WithTenant(ctx, rls.System(tenant), func(q *sqlc.Queries) error {
		m, err := q.CreateMedia(ctx, sqlc.CreateMediaParams{
			TenantID: tenant, Kind: kind, ContentType: "image/jpeg", Bytes: 1000, CreatedBy: &user,
		})
		if err != nil {
			return err
		}
		id = m.ID
		if state == "pending" {
			return nil
		}
		if _, err := q.MarkMediaProcessing(ctx, id); err != nil {
			return err
		}
		if state == "ready" {
			return markReady(ctx, q, id)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

func markReady(ctx context.Context, q *sqlc.Queries, id uuid.UUID) error {
	w, h, ext := int32(1000), int32(750), "jpg"
	n, err := q.MarkMediaReady(ctx, sqlc.MarkMediaReadyParams{
		Width: &w, Height: &h, Widths: []int32{400, 800}, VariantWidths: []int32{400, 800},
		VariantHeights: []int32{300, 600}, VariantFormat: &ext, ID: id,
	})
	if err == nil && n != 1 {
		err = errors.New("media not processing")
	}
	return err
}

// setReady makes a processing media of alpha ready.
func (s studio) setReady(t *testing.T, id uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	if err := s.sys.WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
		return markReady(ctx, q, id)
	}); err != nil {
		t.Fatal(err)
	}
}

// ready is a ready post media of alpha uploaded by user.
func (s studio) ready(t *testing.T, user uuid.UUID) uuid.UUID {
	t.Helper()
	return s.mediaRow(t, s.a.ID, user, portfolio.KindPost, "ready")
}

// asSystem runs sql in tenant as the system scope, on the owner pool.
func (s studio) asSystem(t *testing.T, tenant uuid.UUID, sql string, args ...any) {
	t.Helper()
	ctx := context.Background()
	tx, err := s.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)", tenant.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, sql, args...); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

// createPostIn sends createPost as session in tenant.
func (s studio) createPostIn(t *testing.T, session string, tenant uuid.UUID, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	return s.call(t, http.MethodPost, "/posts", session, tenant, body)
}

// newPost creates a post of ids as session in alpha; it must be 201.
func (s studio) newPost(t *testing.T, session string, publish bool, ids ...uuid.UUID) postBody {
	t.Helper()
	rec := s.createPostIn(t, session, s.a.ID, map[string]any{"caption": "work", "media": images(ids...), "publish": publish})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create post: %d %s", rec.Code, rec.Body)
	}
	return decodeJSON[postBody](t, rec)
}

func (s studio) patchPost(t *testing.T, session string, id uuid.UUID, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	return s.call(t, http.MethodPatch, "/posts/"+id.String(), session, s.a.ID, body)
}

// postAction sends POST /posts/{id}/{action} (publish, unpublish) as session in alpha.
func (s studio) postAction(t *testing.T, session string, id uuid.UUID, action string) *httptest.ResponseRecorder {
	t.Helper()
	return s.call(t, http.MethodPost, "/posts/"+id.String()+"/"+action, session, s.a.ID, nil)
}

func (s studio) getPost(t *testing.T, session string, id uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	return s.call(t, http.MethodGet, "/posts/"+id.String(), session, uuid.Nil, nil)
}

func (s studio) listPosts(t *testing.T, session, query string) []postBody {
	t.Helper()
	rec := s.call(t, http.MethodGet, "/posts"+query, session, uuid.Nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list posts: %d %s", rec.Code, rec.Body)
	}
	body := decodeJSON[struct {
		Items []postBody `json:"items"`
		Total int        `json:"total"`
	}](t, rec)
	if body.Total != len(body.Items) {
		t.Fatalf("total %d, items %d", body.Total, len(body.Items))
	}
	return body.Items
}

func wantOK(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d, want %d: %s", rec.Code, status, rec.Body)
	}
}

func TestCreatePostValidates(t *testing.T) {
	s := newStudio(t)
	m := s.ready(t, s.artistID)
	logo := s.mediaRow(t, s.a.ID, s.ownerID, portfolio.KindLogo, "ready")
	many := make([]uuid.UUID, 21)
	for i := range many {
		many[i] = uuid.New()
	}
	cases := []struct {
		name string
		body map[string]any
		code string
	}{
		{"no media", map[string]any{"caption": "x", "media": []imageIn{}}, "invalid_media_count"},
		{"21 media", map[string]any{"caption": "x", "media": images(many...)}, "invalid_media_count"},
		{"caption of 2201 runes", map[string]any{"caption": strings.Repeat("é", 2201), "media": images(m)}, "invalid_caption"},
		{"NUL in title", map[string]any{"title": "a\x00b", "caption": "x", "media": images(m)}, "invalid_title"},
		{"credit of 81 runes", map[string]any{"credit": strings.Repeat("c", 81), "caption": "x", "media": images(m)}, "invalid_credit"},
		{"alt of 301 runes", map[string]any{"caption": "x", "media": []imageIn{{MediaID: m, Alt: strings.Repeat("a", 301)}}}, "invalid_alt"},
		{"a logo", map[string]any{"caption": "x", "media": images(logo)}, "invalid_media"},
		{"listed twice", map[string]any{"caption": "x", "media": images(m, m)}, "invalid_media"},
		{"unknown media", map[string]any{"caption": "x", "media": images(uuid.New())}, "media_not_found"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			wantError(t, s.createPostIn(t, s.artist, s.a.ID, c.body), http.StatusUnprocessableEntity, c.code)
		})
	}

	// A caption of 2200 runes with line breaks is fine, and a media goes into one post.
	rec := s.createPostIn(t, s.artist, s.a.ID, map[string]any{
		"caption": strings.Repeat("é", 2190) + "\r\nline two", "media": images(m),
	})
	wantOK(t, rec, http.StatusCreated)
	if p := decodeJSON[postBody](t, rec); p.State != "draft" || p.ArtistUserID != s.artistID || !strings.Contains(p.Caption, "\nline two") {
		t.Fatalf("post %+v", p)
	}
	wantError(t, s.createPostIn(t, s.artist, s.a.ID, map[string]any{"caption": "x", "media": images(m)}),
		http.StatusUnprocessableEntity, "invalid_media")
	// Nothing was created by the refused requests.
	if got := s.listPosts(t, s.artist, ""); len(got) != 1 {
		t.Fatalf("%d posts, want 1", len(got))
	}
}

func TestPublishNeedsReadyMedia(t *testing.T) {
	s := newStudio(t)
	m := s.mediaRow(t, s.a.ID, s.artistID, portfolio.KindPost, "processing")

	wantError(t, s.createPostIn(t, s.artist, s.a.ID, map[string]any{"caption": "x", "media": images(m), "publish": true}),
		http.StatusUnprocessableEntity, "media_not_ready")
	p := s.newPost(t, s.artist, false, m)
	if p.PublishedAt != nil || p.Media[0].State != "processing" || len(p.Media[0].Sources) != 0 {
		t.Fatalf("draft %+v", p)
	}
	wantError(t, s.postAction(t, s.artist, p.ID, "publish"), http.StatusUnprocessableEntity, "media_not_ready")

	s.setReady(t, m)
	rec := s.postAction(t, s.artist, p.ID, "publish")
	wantOK(t, rec, http.StatusOK)
	first := decodeJSON[postBody](t, rec)
	if first.State != "published" || first.PublishedAt == nil {
		t.Fatalf("published %+v", first)
	}
	if src := first.Media[0].Sources; len(src) != 2 || src[0].Box != 400 || src[0].URL != media.ConsolePath(m, 400, "jpg") {
		t.Fatalf("sources %+v", src)
	}

	rec = s.postAction(t, s.artist, p.ID, "unpublish")
	wantOK(t, rec, http.StatusOK)
	if got := decodeJSON[postBody](t, rec); got.State != "unpublished" || !got.PublishedAt.Equal(*first.PublishedAt) {
		t.Fatalf("unpublished %+v", got)
	}
	time.Sleep(10 * time.Millisecond)
	rec = s.postAction(t, s.artist, p.ID, "publish")
	wantOK(t, rec, http.StatusOK)
	if got := decodeJSON[postBody](t, rec); got.State != "published" || !got.PublishedAt.Equal(*first.PublishedAt) {
		t.Fatalf("republished at %v, first %v", got.PublishedAt, first.PublishedAt)
	}

	processing := s.mediaRow(t, s.a.ID, s.artistID, portfolio.KindPost, "processing")
	wantError(t, s.patchPost(t, s.artist, p.ID, map[string]any{"media": images(m, processing)}),
		http.StatusUnprocessableEntity, "media_not_ready")
	// The refused change left the post as it was.
	if got := decodeJSON[postBody](t, s.getPost(t, s.artist, p.ID)); !slices.Equal(got.mediaIDs(), []uuid.UUID{m}) {
		t.Fatalf("media %v after a refused change", got.mediaIDs())
	}
	// A draft takes media that is not ready.
	d := s.newPost(t, s.artist, false, s.ready(t, s.artistID))
	wantOK(t, s.patchPost(t, s.artist, d.ID, map[string]any{"media": images(processing)}), http.StatusOK)
}

func TestOnlyArtistOrOwnerChangesPost(t *testing.T) {
	s := newStudio(t)
	p := s.newPost(t, s.artist, false, s.ready(t, s.artistID))

	wantError(t, s.patchPost(t, s.artist2, p.ID, map[string]any{"caption": "mine now"}), http.StatusForbidden, "not_post_artist")
	wantError(t, s.postAction(t, s.artist2, p.ID, "publish"), http.StatusForbidden, "not_post_artist")
	wantError(t, s.postAction(t, s.artist2, p.ID, "unpublish"), http.StatusForbidden, "not_post_artist")
	wantError(t, s.call(t, http.MethodDelete, "/posts/"+p.ID.String(), s.artist2, s.a.ID, nil), http.StatusForbidden, "not_post_artist")
	// Another artist still reads it.
	wantOK(t, s.getPost(t, s.artist2, p.ID), http.StatusOK)

	rec := s.patchPost(t, s.owner, p.ID, map[string]any{"caption": "by the owner", "title": "Rosa"})
	wantOK(t, rec, http.StatusOK)
	if got := decodeJSON[postBody](t, rec); got.Caption != "by the owner" || got.Title == nil || *got.Title != "Rosa" || got.ArtistUserID != s.artistID {
		t.Fatalf("post %+v", got)
	}
	// An empty title clears it; a field left out is kept.
	rec = s.patchPost(t, s.artist, p.ID, map[string]any{"title": ""})
	wantOK(t, rec, http.StatusOK)
	if got := decodeJSON[postBody](t, rec); got.Title != nil || got.Caption != "by the owner" {
		t.Fatalf("post %+v", got)
	}
	// Another studio's owner does not see it.
	wantError(t, s.call(t, http.MethodGet, "/posts/"+p.ID.String(), s.ownerB, uuid.Nil, nil), http.StatusNotFound, "post_not_found")
	wantError(t, s.call(t, http.MethodPatch, "/posts/"+p.ID.String(), s.ownerB, s.b.ID, map[string]any{"caption": "x"}),
		http.StatusNotFound, "post_not_found")
}

func TestGuestCannotAttachOthersMedia(t *testing.T) {
	s := newStudio(t)
	ownerMedia := s.ready(t, s.ownerID)
	wantError(t, s.createPostIn(t, s.guest, s.a.ID, map[string]any{"caption": "x", "media": images(ownerMedia)}),
		http.StatusUnprocessableEntity, "media_not_found")

	own := s.newPost(t, s.guest, false, s.ready(t, s.guestID))
	wantError(t, s.patchPost(t, s.guest, own.ID, map[string]any{"media": images(own.Media[0].MediaID, ownerMedia)}),
		http.StatusUnprocessableEntity, "media_not_found")
	if got := decodeJSON[postBody](t, s.getPost(t, s.owner, own.ID)); len(got.Media) != 1 {
		t.Fatalf("guest post has %d images", len(got.Media))
	}
	// Nor the owner's media in the owner's post: the guest cannot see that post.
	wantError(t, s.getPost(t, s.guest, s.newPost(t, s.owner, false, s.ready(t, s.ownerID)).ID), http.StatusNotFound, "post_not_found")
}

func TestGuestSeesOnlyOwnPosts(t *testing.T) {
	s := newStudio(t)
	artists := s.newPost(t, s.artist, true, s.ready(t, s.artistID))
	guests := s.newPost(t, s.guest, false, s.ready(t, s.guestID))

	got := s.listPosts(t, s.guest, "")
	if len(got) != 1 || got[0].ID != guests.ID {
		t.Fatalf("guest lists %+v", got)
	}
	wantError(t, s.getPost(t, s.guest, artists.ID), http.StatusNotFound, "post_not_found")
	wantError(t, s.patchPost(t, s.guest, artists.ID, map[string]any{"caption": "x"}), http.StatusNotFound, "post_not_found")
	wantError(t, s.postAction(t, s.guest, artists.ID, "unpublish"), http.StatusNotFound, "post_not_found")
	wantError(t, s.call(t, http.MethodDelete, "/posts/"+artists.ID.String(), s.guest, s.a.ID, nil), http.StatusNotFound, "post_not_found")
	// Staff see both; the state filter narrows.
	if got := s.listPosts(t, s.artist2, ""); len(got) != 2 {
		t.Fatalf("staff list %d posts", len(got))
	}
	if got := s.listPosts(t, s.artist2, "?state=published"); len(got) != 1 || got[0].ID != artists.ID {
		t.Fatalf("published %+v", got)
	}
}

// TestGuestKeepsStaffImage: the owner puts their own image in a guest's post (ruling
// T10). The guest cannot see it, but their edits keep it where it is.
func TestGuestKeepsStaffImage(t *testing.T) {
	s := newStudio(t)
	g1, g2, g3 := s.ready(t, s.guestID), s.ready(t, s.guestID), s.ready(t, s.guestID)
	staff := s.ready(t, s.ownerID)
	p := s.newPost(t, s.guest, false, g1, g2)
	wantOK(t, s.patchPost(t, s.owner, p.ID, map[string]any{"media": images(g1, staff, g2)}), http.StatusOK)

	order := func() []uuid.UUID {
		return decodeJSON[postBody](t, s.getPost(t, s.owner, p.ID)).mediaIDs()
	}
	if got := decodeJSON[postBody](t, s.getPost(t, s.guest, p.ID)).mediaIDs(); !slices.Equal(got, []uuid.UUID{g1, g2}) {
		t.Fatalf("guest sees %v", got)
	}
	wantOK(t, s.patchPost(t, s.guest, p.ID, map[string]any{"caption": "only the text"}), http.StatusOK)
	if got := order(); !slices.Equal(got, []uuid.UUID{g1, staff, g2}) {
		t.Fatalf("after a caption edit %v", got)
	}
	// Removing the image before the staff one, reordering and appending.
	wantOK(t, s.patchPost(t, s.guest, p.ID, map[string]any{"media": images(g2, g3)}), http.StatusOK)
	if got := order(); !slices.Equal(got, []uuid.UUID{g2, staff, g3}) {
		t.Fatalf("after the guest's edit %v", got)
	}
	// A post keeps at least one image the editor lists.
	wantError(t, s.patchPost(t, s.guest, p.ID, map[string]any{"media": []imageIn{}}), http.StatusUnprocessableEntity, "invalid_media_count")
	// The removed image is still the guest's, in no post.
	wantOK(t, s.call(t, http.MethodGet, "/media/"+g1.String(), s.guest, uuid.Nil, nil), http.StatusOK)
}

// TestReorderImages: images trade places in place (ruling T10), including a full
// reversal of twenty, and alt text changes with them.
func TestReorderImages(t *testing.T) {
	s := newStudio(t)
	ids := make([]uuid.UUID, 20)
	for i := range ids {
		ids[i] = s.ready(t, s.artistID)
	}
	p := s.newPost(t, s.artist, true, ids...)
	reversed := slices.Clone(ids)
	slices.Reverse(reversed)
	rec := s.patchPost(t, s.artist, p.ID, map[string]any{"media": images(reversed...)})
	wantOK(t, rec, http.StatusOK)
	if got := decodeJSON[postBody](t, rec).mediaIDs(); !slices.Equal(got, reversed) {
		t.Fatalf("reversed %v", got)
	}
	swap := []imageIn{{MediaID: ids[0], Alt: "first"}, {MediaID: ids[19]}}
	rec = s.patchPost(t, s.artist, p.ID, map[string]any{"media": swap})
	wantOK(t, rec, http.StatusOK)
	got := decodeJSON[postBody](t, rec)
	if !slices.Equal(got.mediaIDs(), []uuid.UUID{ids[0], ids[19]}) || got.Media[0].Alt == nil || *got.Media[0].Alt != "first" || got.Media[1].Alt != nil {
		t.Fatalf("swapped %+v", got.Media)
	}
	// A removed image goes back to being unused, and can join another post.
	wantOK(t, s.createPostIn(t, s.artist, s.a.ID, map[string]any{"caption": "x", "media": images(ids[5])}), http.StatusCreated)
}

func TestGuestPostsAfterSpot(t *testing.T) {
	s := newStudio(t)
	m := s.ready(t, s.guestID)
	rec := s.createPostIn(t, s.guest, s.a.ID, map[string]any{
		"caption": "flash day", "credit": "Ana Guest", "media": images(m), "publish": true,
	})
	wantOK(t, rec, http.StatusCreated)
	p := decodeJSON[postBody](t, rec)

	// The spot ends: it was weeks ago.
	s.asSystem(t, s.a.ID, `UPDATE guest_spots SET starts_on = current_date - 60, ends_on = current_date - 40 WHERE user_id = $1`, s.guestID)

	pub := s.publicPosts(t, "alpha", "")
	if len(pub.Items) != 1 || pub.Items[0].ID != p.ID || pub.Items[0].Credit == nil || *pub.Items[0].Credit != "Ana Guest" {
		t.Fatalf("public list %+v", pub.Items)
	}
	// The guest reads nothing now, so their post and media are not found, never 403.
	wantError(t, s.patchPost(t, s.guest, p.ID, map[string]any{"caption": "late"}), http.StatusNotFound, "post_not_found")
	wantError(t, s.getPost(t, s.guest, p.ID), http.StatusNotFound, "post_not_found")
	wantError(t, s.postAction(t, s.guest, p.ID, "unpublish"), http.StatusNotFound, "post_not_found")
	wantError(t, s.postAction(t, s.guest, p.ID, "publish"), http.StatusNotFound, "post_not_found")
	wantError(t, s.call(t, http.MethodDelete, "/posts/"+p.ID.String(), s.guest, s.a.ID, nil), http.StatusNotFound, "post_not_found")
	wantError(t, s.call(t, http.MethodGet, "/media/"+m.String(), s.guest, uuid.Nil, nil), http.StatusNotFound, "media_not_found")
	wantError(t, s.call(t, http.MethodGet, "/media/"+m.String()+"/400.jpg", s.guest, uuid.Nil, nil), http.StatusNotFound, "media_not_found")
	wantError(t, s.complete(t, s.guest, m), http.StatusNotFound, "media_not_found")
	// Operations that name no post or media keep the guard's answer.
	wantError(t, s.call(t, http.MethodGet, "/posts", s.guest, uuid.Nil, nil), http.StatusForbidden, "guest_spot_inactive")
	wantError(t, s.createPostIn(t, s.guest, s.a.ID, map[string]any{"caption": "x", "media": images(m)}), http.StatusForbidden, "guest_spot_inactive")

	// The owner takes it down.
	wantOK(t, s.postAction(t, s.owner, p.ID, "unpublish"), http.StatusOK)
	if pub := s.publicPosts(t, "alpha", ""); len(pub.Items) != 0 {
		t.Fatalf("public list after unpublish %+v", pub.Items)
	}
}

func TestDeletePostRemovesMedia(t *testing.T) {
	s := newStudio(t)
	id := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", photo(t, 900, 600))
	s.work(t, 1)
	m := s.getMedia(t, s.artist, id)
	keys := []string{media.OriginalKey(s.a.ID, id)}
	for _, src := range m.Sources {
		keys = append(keys, media.VariantKey(s.a.ID, id, src.Box, "jpg"))
	}
	if len(keys) != 3 {
		t.Fatalf("keys %v", keys)
	}
	p := s.newPost(t, s.artist, true, id)

	wantError(t, s.call(t, http.MethodDelete, "/posts/"+p.ID.String(), s.guest, s.a.ID, nil), http.StatusNotFound, "post_not_found")
	rec := s.call(t, http.MethodDelete, "/posts/"+p.ID.String(), s.artist, s.a.ID, nil)
	wantOK(t, rec, http.StatusNoContent)
	wantError(t, s.getPost(t, s.artist, p.ID), http.StatusNotFound, "post_not_found")
	wantError(t, s.call(t, http.MethodGet, "/media/"+id.String(), s.artist, uuid.Nil, nil), http.StatusNotFound, "media_not_found")

	ctx := context.Background()
	if err := s.sys.WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
		_, err := q.GetMedia(ctx, id)
		return err
	}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("media row: %v", err)
	}
	s.work(t, 1)
	for _, k := range keys {
		if _, err := s.store.Stat(ctx, k); !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("%s: %v", k, err)
		}
	}
}

// TestGuestDeletePostLeavesStaffMediaToSweep pins what a guest's delete does with the files
// (ruling T14). The guest's own images go at once: their rows in the delete's transaction,
// their objects by delete_media_objects. A staff image the owner put in the guest's post is
// hidden from the guest, so their delete cannot list it: its row and objects stay, in no
// post, and the 7-day sweep collects them like any unused upload.
func TestGuestDeletePostLeavesStaffMediaToSweep(t *testing.T) {
	s := newStudio(t)
	ctx := context.Background()
	own := s.upload(t, s.guest, portfolio.KindPost, "image/jpeg", photo(t, 900, 600))
	staff := s.upload(t, s.owner, portfolio.KindPost, "image/jpeg", photo(t, 900, 600))
	s.work(t, 2)
	keysOf := func(session string, id uuid.UUID) []string {
		t.Helper()
		keys := []string{media.OriginalKey(s.a.ID, id)}
		for _, src := range s.getMedia(t, session, id).Sources {
			keys = append(keys, media.VariantKey(s.a.ID, id, src.Box, "jpg"))
		}
		return keys
	}
	ownKeys, staffKeys := keysOf(s.guest, own), keysOf(s.owner, staff)
	stored := func(keys []string, want bool) {
		t.Helper()
		for _, k := range keys {
			_, err := s.store.Stat(ctx, k)
			if got := !errors.Is(err, storage.ErrNotFound); got != want {
				t.Fatalf("%s stored = %v, want %v (%v)", k, got, want, err)
			}
		}
	}
	p := s.newPost(t, s.guest, false, own)
	wantOK(t, s.patchPost(t, s.owner, p.ID, map[string]any{"media": images(own, staff)}), http.StatusOK)

	wantOK(t, s.call(t, http.MethodDelete, "/posts/"+p.ID.String(), s.guest, s.a.ID, nil), http.StatusNoContent)
	s.work(t, 1) // delete_media_objects, for the guest's image only
	stored(ownKeys, false)
	wantError(t, s.call(t, http.MethodGet, "/media/"+own.String(), s.owner, uuid.Nil, nil), http.StatusNotFound, "media_not_found")
	stored(staffKeys, true)
	if m := s.getMedia(t, s.owner, staff); m.State != "ready" {
		t.Fatalf("staff media state %q, want ready", m.State)
	}

	// Within the week it stays, in case the owner uses it again; after it, the sweep takes it.
	s.offset.Store(int64(6 * 24 * time.Hour))
	if err := s.svc.SweepMedia(ctx, s.a.ID); err != nil {
		t.Fatal(err)
	}
	s.work(t, 0)
	stored(staffKeys, true)
	s.offset.Store(int64(8 * 24 * time.Hour))
	if err := s.svc.SweepMedia(ctx, s.a.ID); err != nil {
		t.Fatal(err)
	}
	s.work(t, 1)
	stored(staffKeys, false)
	wantError(t, s.call(t, http.MethodGet, "/media/"+staff.String(), s.owner, uuid.Nil, nil), http.StatusNotFound, "media_not_found")
}

// TestGuestPublishNeedsCredit: a guest's published post shows their credit (ruling 9 with
// P1), so a guest cannot publish with it empty, by any of the three ways a post becomes or
// stays public. A draft may stay without one, and staff may publish without one.
func TestGuestPublishNeedsCredit(t *testing.T) {
	s := newStudio(t)
	noCredit := map[string]any{"caption": "flash", "media": images(s.ready(t, s.guestID)), "publish": true}
	wantError(t, s.createPostIn(t, s.guest, s.a.ID, noCredit), http.StatusUnprocessableEntity, "invalid_credit")
	blank := map[string]any{"caption": "flash", "credit": "  ", "media": images(s.ready(t, s.guestID)), "publish": true}
	wantError(t, s.createPostIn(t, s.guest, s.a.ID, blank), http.StatusUnprocessableEntity, "invalid_credit")

	draft := s.newPost(t, s.guest, false, s.ready(t, s.guestID))
	wantError(t, s.postAction(t, s.guest, draft.ID, "publish"), http.StatusUnprocessableEntity, "invalid_credit")
	wantOK(t, s.patchPost(t, s.guest, draft.ID, map[string]any{"credit": "Ana Guest"}), http.StatusOK)
	wantOK(t, s.postAction(t, s.guest, draft.ID, "publish"), http.StatusOK)
	// Published, the credit cannot be cleared; unpublished, the post may lose it again.
	wantError(t, s.patchPost(t, s.guest, draft.ID, map[string]any{"credit": ""}), http.StatusUnprocessableEntity, "invalid_credit")
	wantOK(t, s.postAction(t, s.guest, draft.ID, "unpublish"), http.StatusOK)
	wantOK(t, s.patchPost(t, s.guest, draft.ID, map[string]any{"credit": ""}), http.StatusOK)

	// The owner may publish a guest's post without a credit: the rule is the guest's own.
	wantOK(t, s.postAction(t, s.owner, draft.ID, "publish"), http.StatusOK)
	s.newPost(t, s.artist, true, s.ready(t, s.artistID))
}

// TestInactiveGuestUpdateIsNotFound: an inactive guest is told their post is not found
// before anything about their request is judged, so an invalid image list is 404, not 422.
func TestInactiveGuestUpdateIsNotFound(t *testing.T) {
	s := newStudio(t)
	p := s.newPost(t, s.guest, false, s.ready(t, s.guestID))
	s.asSystem(t, s.a.ID, `UPDATE guest_spots SET starts_on = current_date - 60, ends_on = current_date - 40 WHERE user_id = $1`, s.guestID)
	for _, body := range []map[string]any{
		{"media": []imageIn{}},
		{"media": images(make([]uuid.UUID, 21)...)},
		{"title": "a\x00b"},
	} {
		wantError(t, s.patchPost(t, s.guest, p.ID, body), http.StatusNotFound, "post_not_found")
	}
}
