package portfolio_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/features/portfolio"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/storage"
)

// publicPost is a post as the public API answers it.
type publicPost struct {
	ID          uuid.UUID `json:"id"`
	Title       *string   `json:"title"`
	Caption     string    `json:"caption"`
	Credit      *string   `json:"credit"`
	PublishedAt time.Time `json:"publishedAt"`
	Images      []struct {
		Width   int      `json:"width"`
		Height  int      `json:"height"`
		Alt     string   `json:"alt"`
		Sources []source `json:"sources"`
	} `json:"images"`
}

type publicList struct {
	Items      []publicPost `json:"items"`
	NextCursor *string      `json:"nextCursor"`
}

// publicPosts lists slug's public posts with query, signed out; it must be 200.
func (s studio) publicPosts(t *testing.T, slug, query string) publicList {
	t.Helper()
	rec := s.call(t, http.MethodGet, "/public/studios/"+slug+"/posts"+query, "", uuid.Nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("public posts: %d %s", rec.Code, rec.Body)
	}
	return decodeJSON[publicList](t, rec)
}

// get sends a signed-out GET of path with headers.
func (s studio) get(t *testing.T, path string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	return rec
}

func publicFile(slug string, id uuid.UUID, file string) string {
	return "/public/media/" + slug + "/" + id.String() + "/" + file
}

func TestPublicMediaOnlyWhenPublic(t *testing.T) {
	s := newStudio(t)
	shown := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", photo(t, 900, 600))
	drafted := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", photo(t, 900, 600))
	bravos := s.uploadIn(t, s.ownerB, s.b.ID, photo(t, 900, 600))
	s.work(t, 3)
	post := s.newPost(t, s.artist, true, shown)
	draft := s.newPost(t, s.artist, false, drafted)
	rec := s.createPostIn(t, s.ownerB, s.b.ID, map[string]any{"caption": "b", "media": images(bravos), "publish": true})
	wantOK(t, rec, http.StatusCreated)
	bravoPost := decodeJSON[postBody](t, rec)

	ok := s.get(t, publicFile("alpha", shown, "400.jpg"), nil)
	wantOK(t, ok, http.StatusOK)
	if ok.Header().Get("Content-Type") != "image/jpeg" || ok.Header().Get("Cache-Control") != "public, max-age=86400" || ok.Header().Get("ETag") == "" {
		t.Fatalf("headers %v", ok.Header())
	}
	if cfg, err := jpeg.DecodeConfig(ok.Body); err != nil || cfg.Width != 400 {
		t.Fatalf("variant %+v %v", cfg, err)
	}
	// Bravo's media is served under bravo's slug, so the 404 below is about the slug.
	wantOK(t, s.get(t, publicFile("bravo", bravos, "400.jpg"), nil), http.StatusOK)

	// The public list and post show the published post only.
	list := s.publicPosts(t, "alpha", "")
	if len(list.Items) != 1 || list.Items[0].ID != post.ID {
		t.Fatalf("public list %+v", list.Items)
	}
	wantError(t, s.get(t, "/public/studios/alpha/posts/"+draft.ID.String(), nil), http.StatusNotFound, "post_not_found")
	wantError(t, s.get(t, "/public/studios/alpha/posts/"+bravoPost.ID.String(), nil), http.StatusNotFound, "post_not_found")
	wantOK(t, s.get(t, "/public/studios/alpha/posts/"+post.ID.String(), nil), http.StatusOK)
	// A truncated link is a post that is not there, and an unknown studio is still said first.
	wantError(t, s.get(t, "/public/studios/alpha/posts/not-a-uuid", nil), http.StatusNotFound, "post_not_found")
	wantError(t, s.get(t, "/public/studios/nobody/posts/not-a-uuid", nil), http.StatusNotFound, "studio_not_found")

	notFound := func(name, path string) {
		t.Helper()
		rec := s.get(t, path, nil)
		wantError(t, rec, http.StatusNotFound, "media_not_found")
		if want := s.get(t, publicFile("alpha", uuid.New(), "400.jpg"), nil).Body.String(); rec.Body.String() != want {
			t.Fatalf("%s: body %q, want %q", name, rec.Body, want)
		}
	}
	notFound("original", publicFile("alpha", shown, "original"))
	notFound("a width it does not have", publicFile("alpha", shown, "999.jpg"))
	notFound("1600 of a 900 wide image", publicFile("alpha", shown, "1600.jpg"))
	notFound("another format", publicFile("alpha", shown, "400.png"))
	notFound("a draft's media", publicFile("alpha", drafted, "400.jpg"))
	notFound("another studio's media under this slug", publicFile("alpha", bravos, "400.jpg"))
	notFound("this studio's media under another slug", publicFile("bravo", shown, "400.jpg"))
	notFound("an unknown slug", publicFile("nobody", shown, "400.jpg"))
	notFound("a malformed id", "/public/media/alpha/not-a-uuid/400.jpg")

	wantOK(t, s.postAction(t, s.artist, post.ID, "unpublish"), http.StatusOK)
	notFound("an unpublished post's media", publicFile("alpha", shown, "400.jpg"))
	wantError(t, s.get(t, "/public/studios/alpha/posts/"+post.ID.String(), nil), http.StatusNotFound, "post_not_found")
	if list := s.publicPosts(t, "alpha", ""); len(list.Items) != 0 {
		t.Fatalf("public list after unpublish %+v", list.Items)
	}
}

// uploadIn uploads a post image as session in tenant.
func (s studio) uploadIn(t *testing.T, session string, tenant uuid.UUID, data []byte) uuid.UUID {
	t.Helper()
	rec := s.call(t, http.MethodPost, "/media/uploads", session, tenant,
		map[string]any{"kind": portfolio.KindPost, "contentType": "image/jpeg", "bytes": len(data)})
	wantOK(t, rec, http.StatusCreated)
	up := decodeJSON[uploadBody](t, rec)
	s.put(t, up, data)
	wantOK(t, s.call(t, http.MethodPost, "/media/"+up.MediaID.String()+"/complete", session, tenant, nil), http.StatusAccepted)
	return up.MediaID
}

func TestPublicMediaETag(t *testing.T) {
	s := newStudio(t)
	id := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", photo(t, 500, 400))
	s.work(t, 1)
	post := s.newPost(t, s.artist, true, id)
	path := publicFile("alpha", id, "400.jpg")

	first := s.get(t, path, nil)
	wantOK(t, first, http.StatusOK)
	etag := first.Header().Get("ETag")
	if !strings.HasPrefix(etag, `"`) || !strings.HasSuffix(etag, `"`) || len(etag) < 3 {
		t.Fatalf("ETag %q is not a quoted tag", etag)
	}
	again := s.get(t, path, map[string]string{"If-None-Match": etag})
	if again.Code != http.StatusNotModified || again.Body.Len() != 0 || again.Header().Get("ETag") != etag ||
		again.Header().Get("Cache-Control") != "public, max-age=86400" {
		t.Fatalf("conditional: %d %v %q", again.Code, again.Header(), again.Body)
	}
	if rec := s.get(t, path, map[string]string{"If-None-Match": `"other"`}); rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), first.Body.Bytes()) {
		t.Fatalf("stale tag: %d", rec.Code)
	}
	// A tag never tells that an image exists once it is no longer public.
	wantOK(t, s.postAction(t, s.artist, post.ID, "unpublish"), http.StatusOK)
	wantError(t, s.get(t, path, map[string]string{"If-None-Match": etag}), http.StatusNotFound, "media_not_found")
}

// TestPublicMediaNeverCarriesTheSessionCookie: a publicly cacheable answer must not re-issue
// the session cookie when the session slides (review Minor 1), or a shared cache would hand
// one person's session to everyone. The 200 and the 304 both say public; a console route
// still gets the re-issued cookie.
func TestPublicMediaNeverCarriesTheSessionCookie(t *testing.T) {
	s := newStudio(t)
	id := s.upload(t, s.owner, portfolio.KindPost, "image/jpeg", photo(t, 500, 400))
	s.work(t, 1)
	s.newPost(t, s.owner, true, id)
	path := publicFile("alpha", id, "400.jpg")
	slide := func() {
		t.Helper()
		if _, err := s.d.Owner.Exec(context.Background(),
			`UPDATE sessions SET last_seen_at = now() - interval '2 hours', expires_at = now() + interval '1 day'`); err != nil {
			t.Fatal(err)
		}
	}
	cookie := map[string]string{"Cookie": "tp_session=" + s.owner}

	slide()
	first := s.get(t, path, cookie)
	wantOK(t, first, http.StatusOK)
	if cc, sc := first.Header().Get("Cache-Control"), first.Header().Values("Set-Cookie"); !strings.HasPrefix(cc, "public") || len(sc) != 0 {
		t.Fatalf("public media: Cache-Control %q with Set-Cookie %q, want public and no cookie", cc, sc)
	}
	slide()
	again := s.get(t, path, map[string]string{"Cookie": cookie["Cookie"], "If-None-Match": first.Header().Get("ETag")})
	if again.Code != http.StatusNotModified || len(again.Header().Values("Set-Cookie")) != 0 {
		t.Fatalf("conditional public media: %d with Set-Cookie %q, want 304 and no cookie", again.Code, again.Header().Values("Set-Cookie"))
	}

	slide()
	console := s.get(t, "/me", cookie)
	wantOK(t, console, http.StatusOK)
	if sc := console.Header().Get("Set-Cookie"); !strings.Contains(sc, "tp_session="+s.owner+";") {
		t.Fatalf("console route after a slide: Set-Cookie %q, want the re-issued session cookie", sc)
	}
}

func TestListPublicPostsCursor(t *testing.T) {
	s := newStudio(t)
	var ids []uuid.UUID
	for range 30 {
		ids = append(ids, s.newPost(t, s.artist, true, s.ready(t, s.artistID)).ID)
	}
	s.newPost(t, s.artist, false, s.ready(t, s.artistID)) // a draft, never listed
	// Groups of five share a published_at, so pages split ties.
	base := time.Date(2026, 12, 1, 10, 0, 0, 123456000, time.UTC)
	for i, id := range ids {
		s.asSystem(t, s.a.ID, `UPDATE posts SET published_at = $1 WHERE id = $2`, base.Add(time.Duration(i/5)*time.Minute), id)
	}
	want := slices.Clone(ids)
	slices.SortFunc(want, func(a, b uuid.UUID) int {
		ia, ib := slices.Index(ids, a)/5, slices.Index(ids, b)/5
		if ia != ib {
			return ib - ia
		}
		return -strings.Compare(a.String(), b.String())
	})

	var got []uuid.UUID
	var sizes []int
	query := "?limit=12"
	for range 5 {
		page := s.publicPosts(t, "alpha", query)
		sizes = append(sizes, len(page.Items))
		for _, p := range page.Items {
			got = append(got, p.ID)
		}
		if page.NextCursor == nil {
			break
		}
		query = "?limit=12&cursor=" + *page.NextCursor
	}
	if !slices.Equal(sizes, []int{12, 12, 6}) {
		t.Fatalf("page sizes %v", sizes)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("order\n got %v\nwant %v", got, want)
	}

	if page := s.publicPosts(t, "alpha", "?limit=50"); len(page.Items) != 24 || page.NextCursor == nil {
		t.Fatalf("limit 50: %d items", len(page.Items))
	}
	if page := s.publicPosts(t, "alpha", ""); len(page.Items) != 12 {
		t.Fatalf("default: %d items", len(page.Items))
	}
	wantError(t, s.get(t, "/public/studios/alpha/posts?cursor=garbage", nil), http.StatusBadRequest, "invalid_cursor")
	// Well formed, but a time Postgres cannot hold or no post can have: 400, never a 500.
	for _, micros := range []string{"-1000000000000000000", "-1", "9000000000000000000"} {
		cur := base64.RawURLEncoding.EncodeToString([]byte("r." + micros + "." + uuid.NewString()))
		wantError(t, s.get(t, "/public/studios/alpha/posts?cursor="+cur, nil), http.StatusBadRequest, "invalid_cursor")
	}
	wantError(t, s.get(t, "/public/studios/nobody/posts", nil), http.StatusNotFound, "studio_not_found")
	wantError(t, s.get(t, "/public/studios/%00alpha/posts", nil), http.StatusNotFound, "studio_not_found")
	if page := s.publicPosts(t, "bravo", ""); len(page.Items) != 0 || page.NextCursor != nil {
		t.Fatalf("bravo lists %+v", page)
	}
}

// TestSourcesCarryRealSize: a tall image's variants are narrower than their box (ruling
// T2). Console and public sources name the box in the URL and give the real size.
func TestSourcesCarryRealSize(t *testing.T) {
	s := newStudio(t)
	id := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", photo(t, 600, 2400))
	s.work(t, 1)
	rec := s.createPostIn(t, s.artist, s.a.ID, map[string]any{"title": "Back piece", "caption": "x", "media": images(id), "publish": true})
	wantOK(t, rec, http.StatusCreated)
	console := decodeJSON[postBody](t, rec).Media[0].Sources

	pub := s.publicPosts(t, "alpha", "").Items[0].Images[0]
	if pub.Width != 600 || pub.Height != 2400 || pub.Alt != "Back piece" {
		t.Fatalf("public image %+v", pub)
	}
	want := []source{{Box: 400, Width: 200, Height: 800}, {Box: 800, Width: 400, Height: 1600}}
	for i, srcs := range [][]source{console, pub.Sources} {
		if len(srcs) != len(want) {
			t.Fatalf("sources %+v", srcs)
		}
		for j, src := range srcs {
			if src.Box != want[j].Box || src.Width != want[j].Width || src.Height != want[j].Height {
				t.Fatalf("source %d: %+v, want %+v", j, src, want[j])
			}
			wantURL := media.ConsolePath(id, src.Box, "jpg")
			rec := s.call(t, http.MethodGet, strings.TrimPrefix(src.URL, "/api"), s.artist, uuid.Nil, nil)
			if i == 1 {
				wantURL = media.PublicPath("alpha", id, src.Box, "jpg")
				rec = s.get(t, strings.TrimPrefix(src.URL, "/api"), nil)
			}
			if src.URL != wantURL {
				t.Fatalf("url %q, want %q", src.URL, wantURL)
			}
			cfg, err := jpeg.DecodeConfig(rec.Body)
			if err != nil || cfg.Width != src.Width || cfg.Height != src.Height {
				t.Fatalf("%s decodes to %d×%d (%v)", src.URL, cfg.Width, cfg.Height, err)
			}
		}
	}
}

// TestPublicAltFallsBack: an image's alt, else the post's title, else the studio's name
// (DESIGN.md §9).
func TestPublicAltFallsBack(t *testing.T) {
	s := newStudio(t)
	a, b := s.ready(t, s.artistID), s.ready(t, s.artistID)
	wantOK(t, s.createPostIn(t, s.artist, s.a.ID, map[string]any{
		"title": "Rosa", "caption": "x", "publish": true,
		"media": []imageIn{{MediaID: a, Alt: "A rose on a forearm"}, {MediaID: b}},
	}), http.StatusCreated)
	wantOK(t, s.createPostIn(t, s.artist, s.a.ID, map[string]any{
		"caption": "y", "publish": true, "media": images(s.ready(t, s.artistID)),
	}), http.StatusCreated)
	items := s.publicPosts(t, "alpha", "").Items
	var alts []string
	for _, p := range items {
		for _, img := range p.Images {
			alts = append(alts, img.Alt)
		}
	}
	slices.Sort(alts)
	if !slices.Equal(alts, []string{"A rose on a forearm", "Rosa", "alpha"}) {
		t.Fatalf("alts %v", alts)
	}
}

// TestPublicMediaStoreErrors: a visible image whose file the store cannot give (a store
// that is not configured, ruling 3, or a missing object) is the same 404, with or
// without If-None-Match.
func TestPublicMediaStoreErrors(t *testing.T) {
	for _, tc := range []struct {
		name  string
		store storage.Store
	}{{"disabled store", storage.Disabled{}}, {"missing object", nil}} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStudioOn(t, tc.store)
			id := s.ready(t, s.artistID) // a ready row with no file stored
			s.newPost(t, s.artist, true, id)
			want := s.get(t, publicFile("alpha", uuid.New(), "400.jpg"), nil).Body.String()
			for _, h := range []map[string]string{nil, {"If-None-Match": `"x"`}, {"If-None-Match": "*"}} {
				rec := s.get(t, publicFile("alpha", id, "400.jpg"), h)
				wantError(t, rec, http.StatusNotFound, "media_not_found")
				if rec.Body.String() != want {
					t.Fatalf("body %q, want %q", rec.Body, want)
				}
			}
		})
	}
}

// plant stores data at a variant key of alpha's media id, as if the job had made it.
func (s studio) plant(t *testing.T, id uuid.UUID, file string) {
	t.Helper()
	box, ext, _ := strings.Cut(file, ".")
	width, err := strconv.Atoi(box)
	if err != nil {
		t.Fatal(err)
	}
	data := photo(t, 40, 30)
	ct := "image/jpeg"
	if ext == "png" {
		data, ct = pngImage(t, 40, 30), "image/png"
	}
	if err := s.store.Put(context.Background(), media.VariantKey(s.a.ID, id, width, ext), bytes.NewReader(data), int64(len(data)), ct); err != nil {
		t.Fatal(err)
	}
}

// TestPublicMediaGuardsWithFiles: PublicMediaVisible's own checks refuse a file that
// does exist in the store: one of a media that is not ready, at a width the media does
// not list, or in a format other than its own. Without the planted files these cases
// would pass on the missing object alone.
func TestPublicMediaGuardsWithFiles(t *testing.T) {
	s := newStudio(t)
	m := s.ready(t, s.artistID) // widths 400 and 800, jpg
	s.newPost(t, s.artist, true, m)
	for _, f := range []string{"400.jpg", "800.jpg", "999.jpg", "1600.jpg", "400.png"} {
		s.plant(t, m, f)
	}
	wantOK(t, s.get(t, publicFile("alpha", m, "400.jpg"), nil), http.StatusOK)
	wantOK(t, s.get(t, publicFile("alpha", m, "800.jpg"), nil), http.StatusOK)
	for _, f := range []string{"999.jpg", "1600.jpg", "400.png"} {
		t.Run(f, func(t *testing.T) {
			wantError(t, s.get(t, publicFile("alpha", m, f), nil), http.StatusNotFound, "media_not_found")
		})
	}

	// The same media, no longer ready (widths and format kept), with its files in place.
	s.asSystem(t, s.a.ID, `UPDATE media SET state = 'processing' WHERE id = $1`, m)
	wantError(t, s.get(t, publicFile("alpha", m, "400.jpg"), nil), http.StatusNotFound, "media_not_found")
}

// TestGuestPublishesWithHiddenStaffImage (ruling T15): the owner puts a staff image that
// is not ready into a guest's draft. The guest cannot see it, so publishing does not
// check it; the public side must leave it out, and its URL is 404.
func TestGuestPublishesWithHiddenStaffImage(t *testing.T) {
	s := newStudio(t)
	g := s.ready(t, s.guestID)
	staff := s.mediaRow(t, s.a.ID, s.ownerID, portfolio.KindPost, "processing")
	s.plant(t, staff, "400.jpg")
	p := s.newPost(t, s.guest, false, g)
	wantOK(t, s.patchPost(t, s.owner, p.ID, map[string]any{"media": images(g, staff)}), http.StatusOK)
	wantOK(t, s.patchPost(t, s.guest, p.ID, map[string]any{"credit": "Ana Guest"}), http.StatusOK) // a guest publishes credited

	wantOK(t, s.postAction(t, s.guest, p.ID, "publish"), http.StatusOK)

	rec := s.get(t, "/public/studios/alpha/posts/"+p.ID.String(), nil)
	wantOK(t, rec, http.StatusOK)
	if got := decodeJSON[publicPost](t, rec); len(got.Images) != 1 || !strings.Contains(got.Images[0].Sources[0].URL, g.String()) {
		t.Fatalf("public post images %+v", got.Images)
	}
	list := s.publicPosts(t, "alpha", "")
	if len(list.Items) != 1 || len(list.Items[0].Images) != 1 {
		t.Fatalf("gallery %+v", list.Items)
	}
	wantError(t, s.get(t, publicFile("alpha", staff, "400.jpg"), nil), http.StatusNotFound, "media_not_found")
}

// TestPublicMediaServesLogo pins the logo and cover branch of PublicMediaVisible end to
// end: a ready logo is not public until the owner sets it on the studio profile
// (tenancy's PUT /studio/profile), is served while it is the logo, and is 404 again once
// the owner clears it.
func TestPublicMediaServesLogo(t *testing.T) {
	s := newStudio(t)
	logo := s.upload(t, s.owner, portfolio.KindLogo, "image/jpeg", photo(t, 900, 600))
	s.work(t, 1)
	file := publicFile("alpha", logo, "400.jpg")
	wantError(t, s.get(t, file, nil), http.StatusNotFound, "media_not_found")

	profile := func(logoID any) {
		t.Helper()
		rec := s.call(t, http.MethodPut, "/studio/profile", s.owner, s.a.ID,
			map[string]any{"bio": "", "links": []any{}, "logoMediaId": logoID})
		wantOK(t, rec, http.StatusOK)
	}
	profile(logo)
	ok := s.get(t, file, nil)
	wantOK(t, ok, http.StatusOK)
	if cfg, err := jpeg.DecodeConfig(ok.Body); err != nil || cfg.Width != 400 {
		t.Fatalf("logo variant %+v %v", cfg, err)
	}
	// Only under its own studio's slug.
	wantError(t, s.get(t, publicFile("bravo", logo, "400.jpg"), nil), http.StatusNotFound, "media_not_found")
	// Another studio's ready logo is not one alpha can use.
	bravoLogo := s.mediaRow(t, s.b.ID, s.ownerBID, portfolio.KindLogo, "ready")
	wantError(t, s.call(t, http.MethodPut, "/studio/profile", s.owner, s.a.ID,
		map[string]any{"bio": "", "links": []any{}, "logoMediaId": bravoLogo}), http.StatusUnprocessableEntity, "media_not_found")

	profile(nil)
	wantError(t, s.get(t, file, nil), http.StatusNotFound, "media_not_found")
}

// publicCover is the media the public studio page of slug leads with, and its alt text;
// uuid.Nil when it has none.
func (s studio) publicCover(t *testing.T, slug string) (id uuid.UUID, alt string) {
	t.Helper()
	rec := s.get(t, "/public/studios/"+slug, nil)
	wantOK(t, rec, http.StatusOK)
	cover := decodeJSON[struct {
		Profile struct {
			Cover *struct {
				Alt     string   `json:"alt"`
				Sources []source `json:"sources"`
			} `json:"cover"`
		} `json:"profile"`
	}](t, rec).Profile.Cover
	if cover == nil {
		return uuid.Nil, ""
	}
	if len(cover.Sources) == 0 {
		t.Fatalf("a cover without sources: %s", rec.Body)
	}
	// /api/public/media/{slug}/{mediaId}/{file}
	parts := strings.Split(cover.Sources[0].URL, "/")
	return uuid.MustParse(parts[len(parts)-2]), cover.Alt
}

// TestPublicCoverFallsBack pins what the studio's page leads with: the owner's cover, else
// the newest published photo, else nothing. The saved profile never shows the stand-in.
func TestPublicCoverFallsBack(t *testing.T) {
	s := newStudio(t)
	want := func(step string, id uuid.UUID, alt string) {
		t.Helper()
		if gotID, gotAlt := s.publicCover(t, "alpha"); gotID != id || gotAlt != alt {
			t.Fatalf("%s: cover = %s %q, want %s %q", step, gotID, gotAlt, id, alt)
		}
	}
	studioName := s.a.Name

	s.newPost(t, s.artist, false, s.ready(t, s.artistID))
	bravos := s.mediaRow(t, s.b.ID, s.ownerBID, portfolio.KindPost, "ready")
	wantOK(t, s.createPostIn(t, s.ownerB, s.b.ID, map[string]any{"caption": "b", "media": images(bravos), "publish": true}), http.StatusCreated)
	want("a draft and another studio's post", uuid.Nil, "")

	older, first, second := s.ready(t, s.artistID), s.ready(t, s.artistID), s.ready(t, s.artistID)
	s.newPost(t, s.artist, true, older)
	want("one published post", older, studioName)
	newest := s.newPost(t, s.artist, true, first, second)
	want("the newest post's first photo", first, studioName)
	wantOK(t, s.patchPost(t, s.artist, newest.ID, map[string]any{"title": "Rosa"}), http.StatusOK)
	want("a titled post", first, "Rosa")

	rec := s.call(t, http.MethodGet, "/studio/profile", s.owner, s.a.ID, nil)
	wantOK(t, rec, http.StatusOK)
	if strings.Contains(rec.Body.String(), `"cover"`) {
		t.Fatalf("the console's profile shows the stand-in: %s", rec.Body)
	}

	cover := s.mediaRow(t, s.a.ID, s.ownerID, portfolio.KindCover, "ready")
	wantOK(t, s.call(t, http.MethodPut, "/studio/profile", s.owner, s.a.ID,
		map[string]any{"bio": "", "links": []any{}, "coverMediaId": cover}), http.StatusOK)
	want("the owner's own cover", cover, studioName)
	wantOK(t, s.call(t, http.MethodPut, "/studio/profile", s.owner, s.a.ID,
		map[string]any{"bio": "", "links": []any{}, "coverMediaId": nil}), http.StatusOK)

	wantOK(t, s.postAction(t, s.artist, newest.ID, "unpublish"), http.StatusOK)
	want("the newest post unpublished", older, studioName)
}
