package portfolio_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/identity/identitytest"
	"tt-platform-api/internal/features/portfolio"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/storage"
	"tt-platform-api/internal/platform/testdb"
)

const baseURL = "http://app.test"

// studio is a server on a disk store with two studios, alpha and bravo. In alpha an
// owner, two artists and an active guest are signed in; in bravo an owner. Every session
// exists before any upload, because signing in works pending jobs with the identity
// workers alone.
type studio struct {
	d       testdb.DB
	sys     *rls.Runner // the owner pool, for setup and checks as the system scope
	svc     *portfolio.Service
	store   storage.Store
	server  *echo.Echo
	workers *river.Workers
	a, b    sqlc.Tenant
	// offset moves the service's clock forward, for the sweep.
	offset *atomic.Int64
	// sessions
	owner, artist, artist2, guest, ownerB string
	// signIn signs in another user and returns their session. Sign in before any upload:
	// see the comment on studio.
	signIn                               func(email string) string
	ownerID, artistID, guestID, ownerBID uuid.UUID
}

func newStudio(t *testing.T) studio {
	t.Helper()
	return newStudioOn(t, nil)
}

// newStudioOn is newStudio on store, or on a disk store in a temporary directory when
// store is nil.
func newStudioOn(t *testing.T, store storage.Store) studio {
	t.Helper()
	ctx := context.Background()
	d := testdb.New(t)
	if store == nil {
		var err error
		store, _, err = storage.New(storage.Settings{Dir: t.TempDir()}, "dev", baseURL)
		if err != nil {
			t.Fatal(err)
		}
	}
	outbox := mailer.NewOutbox()
	runtime := jobstest.Runner(t, d.Runtime)
	offset := &atomic.Int64{}
	clock := func() time.Time { return time.Now().Add(time.Duration(offset.Load())) }
	idSvc := identity.NewService(runtime, outbox, identity.Config{PublicBaseURL: baseURL}, time.Now)
	tenSvc := tenancy.NewService(runtime)
	svc := portfolio.NewService(runtime, store, tenSvc, clock)
	w := river.NewWorkers()
	svc.AddWorkers(w)
	s := studio{
		d: d, sys: rls.New(d.Owner), svc: svc, store: store, workers: w, offset: offset,
		server: httpx.NewServer(httpx.Deps{
			Env:       "dev",
			Tenancy:   tenSvc,
			Identity:  idSvc,
			Portfolio: portfolio.NewHandler(svc),
			Outbox:    outbox,
			Blobs:     store,
			DevBlobs:  storage.DevHandler(store),
		}),
	}
	q := sqlc.New(d.Owner)
	for _, slug := range []string{"alpha", "bravo"} {
		tn, err := q.CreateTenant(ctx, sqlc.CreateTenantParams{Slug: slug, Name: slug, DefaultLocale: "pt-PT"})
		if err != nil {
			t.Fatal(err)
		}
		if slug == "alpha" {
			s.a = tn
		} else {
			s.b = tn
		}
	}
	s.ownerID = s.member(t, s.a, "owner@alpha.test", "owner")
	s.artistID = s.member(t, s.a, "artist@alpha.test", "artist")
	s.member(t, s.a, "artist2@alpha.test", "artist")
	s.ownerBID = s.member(t, s.b, "owner@bravo.test", "owner")
	s.guestID = s.activeGuest(t, s.a, "guest@elsewhere.test")
	signIn := func(email string) string { return identitytest.SignIn(t, d, idSvc, outbox, email) }
	s.signIn = signIn
	s.owner, s.artist, s.guest, s.ownerB = signIn("owner@alpha.test"), signIn("artist@alpha.test"), signIn("guest@elsewhere.test"), signIn("owner@bravo.test")
	s.artist2 = signIn("artist2@alpha.test")
	return s
}

func (s studio) member(t *testing.T, tn sqlc.Tenant, email, role string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	q := sqlc.New(s.d.Owner)
	id, err := q.EnsureUserByEmail(ctx, email)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.CreateMembership(ctx, sqlc.CreateMembershipParams{UserID: id, TenantID: tn.ID, Role: role}); err != nil {
		t.Fatal(err)
	}
	return id
}

// activeGuest makes email a guest of tn with a confirmed spot from yesterday to tomorrow.
func (s studio) activeGuest(t *testing.T, tn sqlc.Tenant, email string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	user := s.member(t, tn, email, "guest")
	today := time.Now().UTC().Truncate(24 * time.Hour)
	var spot uuid.UUID
	if err := s.sys.WithTenant(ctx, rls.System(tn.ID), func(q *sqlc.Queries) error {
		sp, err := q.CreateGuestSpot(ctx, sqlc.CreateGuestSpotParams{
			TenantID: tn.ID, UserID: user, GuestName: "Guest", StartsOn: today.AddDate(0, 0, -1), EndsOn: today.AddDate(0, 0, 1),
		})
		spot = sp.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.sys.WithTenant(ctx, rls.Scope{TenantID: tn.ID, UserID: user, Role: rls.RoleGuestInactive}, func(q *sqlc.Queries) error {
		_, err := q.AcceptGuestSpot(ctx, spot)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return user
}

// call sends method path with body as JSON, the session cookie and, unless tenant is
// uuid.Nil, the X-Tp-Tenant header.
func (s studio) call(t *testing.T, method, path, session string, tenant uuid.UUID, body any) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r = httptest.NewRequestWithContext(context.Background(), method, path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequestWithContext(context.Background(), method, path, nil)
	}
	if session != "" {
		r.Header.Set("Cookie", "tp_session="+session)
	}
	if tenant != uuid.Nil {
		r.Header.Set("X-Tp-Tenant", tenant.String())
	}
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	return rec
}

type uploadBody struct {
	MediaID       uuid.UUID         `json:"mediaId"`
	UploadURL     string            `json:"uploadUrl"`
	UploadHeaders map[string]string `json:"uploadHeaders"`
}

// source is one variant in a response: its URL label (box) and its real size.
type source struct {
	Box    int    `json:"box"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	URL    string `json:"url"`
}

type mediaBody struct {
	ID            uuid.UUID `json:"id"`
	Kind          string    `json:"kind"`
	State         string    `json:"state"`
	FailureReason *string   `json:"failureReason"`
	Width         *int      `json:"width"`
	Height        *int      `json:"height"`
	Sources       []source  `json:"sources"`
}

// startUpload asks for an upload of data as session in alpha; it must be 201.
func (s studio) startUpload(t *testing.T, session, kind, contentType string, size int) uploadBody {
	t.Helper()
	rec := s.call(t, http.MethodPost, "/media/uploads", session, s.a.ID,
		map[string]any{"kind": kind, "contentType": contentType, "bytes": size})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create upload: %d %s", rec.Code, rec.Body)
	}
	return decodeJSON[uploadBody](t, rec)
}

// put sends data to the presigned URL the way the browser does: through the dev blob
// route, with the upload's headers. It must be accepted.
func (s studio) put(t *testing.T, up uploadBody, data []byte) {
	t.Helper()
	path := strings.TrimPrefix(up.UploadURL, baseURL+"/api")
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPut, path, bytes.NewReader(data))
	for k, v := range up.UploadHeaders {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	if rec.Code/100 != 2 {
		t.Fatalf("put %s: %d %s", path, rec.Code, rec.Body)
	}
}

// upload starts, sends and completes an upload as session in alpha, and returns its id.
func (s studio) upload(t *testing.T, session, kind, contentType string, data []byte) uuid.UUID {
	t.Helper()
	up := s.startUpload(t, session, kind, contentType, len(data))
	s.put(t, up, data)
	rec := s.complete(t, session, up.MediaID)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("complete: %d %s", rec.Code, rec.Body)
	}
	return up.MediaID
}

func (s studio) complete(t *testing.T, session string, id uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	return s.call(t, http.MethodPost, "/media/"+id.String()+"/complete", session, s.a.ID, nil)
}

func (s studio) getMedia(t *testing.T, session string, id uuid.UUID) mediaBody {
	t.Helper()
	rec := s.call(t, http.MethodGet, "/media/"+id.String(), session, uuid.Nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get media: %d %s", rec.Code, rec.Body)
	}
	return decodeJSON[mediaBody](t, rec)
}

// work works every available job and fails unless it worked want.
func (s studio) work(t *testing.T, want int) {
	t.Helper()
	if n := jobstest.WorkAvailable(t, s.d.Runtime, s.workers); n != want {
		t.Fatalf("worked %d jobs, want %d", n, want)
	}
}

// mediaCount counts alpha's media rows that are in no post or profile (in these tests,
// all of them), read as the system scope: the owner pool reads nothing under FORCE RLS.
func (s studio) mediaCount(t *testing.T) int {
	t.Helper()
	ctx := context.Background()
	n := 0
	if err := s.sys.WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
		rows, err := q.ListSweepableMedia(ctx, time.Now().AddDate(1, 0, 0))
		n = len(rows)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return n
}

func decodeJSON[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return v
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d, want %d: %s", rec.Code, status, rec.Body)
	}
	if got := decodeJSON[struct{ Code string }](t, rec).Code; got != code {
		t.Fatalf("code %q, want %q", got, code)
	}
}

// photo is a w × h JPEG with some detail, so its variants are real images.
func photo(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: uint8(x ^ y), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// pngImage is a small opaque w × h PNG.
func pngImage(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCreateUploadValidates(t *testing.T) {
	s := newStudio(t)
	cases := []struct {
		name    string
		session string
		body    map[string]any
		status  int
		code    string
	}{
		{"gif", s.artist, map[string]any{"kind": "post", "contentType": "image/gif", "bytes": 100}, 422, "invalid_media_type"},
		{"empty", s.artist, map[string]any{"kind": "post", "contentType": "image/jpeg", "bytes": 0}, 422, "invalid_media_size"},
		{"over 20 MiB", s.artist, map[string]any{"kind": "post", "contentType": "image/jpeg", "bytes": media.MaxBytes + 1}, 422, "invalid_media_size"},
		{"unknown kind", s.artist, map[string]any{"kind": "avatar", "contentType": "image/jpeg", "bytes": 100}, 400, "invalid_request"},
		{"logo by an artist", s.artist, map[string]any{"kind": "logo", "contentType": "image/png", "bytes": 100}, 403, "owner_only"},
		{"cover by a guest", s.guest, map[string]any{"kind": "cover", "contentType": "image/png", "bytes": 100}, 403, "owner_only"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			wantError(t, s.call(t, http.MethodPost, "/media/uploads", c.session, s.a.ID, c.body), c.status, c.code)
		})
	}
	if n := s.mediaCount(t); n != 0 {
		t.Fatalf("%d media rows after refused uploads, want 0", n)
	}
	// No X-Tp-Tenant on a write: the access guard refuses it.
	wantError(t, s.call(t, http.MethodPost, "/media/uploads", s.artist, uuid.Nil,
		map[string]any{"kind": "post", "contentType": "image/jpeg", "bytes": 100}), 400, "studio_header_required")

	up := s.startUpload(t, s.owner, portfolio.KindLogo, "image/png", 100)
	if up.UploadHeaders["Content-Type"] != "image/png" {
		t.Fatalf("upload headers %v, want the content type", up.UploadHeaders)
	}
	if m := s.getMedia(t, s.owner, up.MediaID); m.State != "pending" || m.Kind != "logo" || len(m.Sources) != 0 {
		t.Fatalf("new media %+v, want a pending logo with no sources", m)
	}
	// The helper sees rows: the zero counts above are not a blind read.
	if n := s.mediaCount(t); n != 1 {
		t.Fatalf("%d media rows after one upload, want 1", n)
	}
}

func TestCreateUploadUnavailable(t *testing.T) {
	s := newStudioOn(t, storage.Disabled{})
	wantError(t, s.call(t, http.MethodPost, "/media/uploads", s.artist, s.a.ID,
		map[string]any{"kind": "post", "contentType": "image/jpeg", "bytes": 100}), 503, "uploads_unavailable")
	if n := s.mediaCount(t); n != 0 {
		t.Fatalf("%d media rows after an unavailable store, want 0 (the row rolls back)", n)
	}
}

// TestMeSaysWhetherUploadsAreAvailable: GET /me tells the console whether the server has a
// blob store (ruling T26), so it can hide the portfolio before anyone picks a file.
func TestMeSaysWhetherUploadsAreAvailable(t *testing.T) {
	for _, tc := range []struct {
		name  string
		store storage.Store
		want  bool
	}{{"disk", nil, true}, {"disabled", storage.Disabled{}, false}} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStudioOn(t, tc.store)
			for _, session := range []string{s.owner, s.guest} {
				rec := s.call(t, http.MethodGet, "/me", session, uuid.Nil, nil)
				wantOK(t, rec, http.StatusOK)
				got := decodeJSON[struct {
					UploadsAvailable *bool `json:"uploadsAvailable"`
				}](t, rec)
				if got.UploadsAvailable == nil || *got.UploadsAvailable != tc.want {
					t.Fatalf("want uploadsAvailable %v: %s", tc.want, rec.Body)
				}
			}
		})
	}
}

func TestCompleteUploadMissingObject(t *testing.T) {
	s := newStudio(t)
	up := s.startUpload(t, s.artist, portfolio.KindPost, "image/jpeg", 1000)
	wantError(t, s.complete(t, s.artist, up.MediaID), 422, "upload_incomplete")
	wantError(t, s.complete(t, s.artist, uuid.New()), 404, "media_not_found")
	if m := s.getMedia(t, s.artist, up.MediaID); m.State != "pending" {
		t.Fatalf("state %q, want pending", m.State)
	}
	s.work(t, 0)
}

func TestCompleteUploadWrongSize(t *testing.T) {
	s := newStudio(t)
	data := photo(t, 64, 64)
	up := s.startUpload(t, s.artist, portfolio.KindPost, "image/jpeg", len(data))
	// The presigned PUT refuses another length, so store it behind its back.
	key := media.OriginalKey(s.a.ID, up.MediaID)
	short := data[:len(data)-1]
	if err := s.store.Put(context.Background(), key, bytes.NewReader(short), int64(len(short)), "image/jpeg"); err != nil {
		t.Fatal(err)
	}
	wantError(t, s.complete(t, s.artist, up.MediaID), 422, "upload_incomplete")
	s.work(t, 0)
}

func TestCompleteUploadTwiceEnqueuesOnce(t *testing.T) {
	s := newStudio(t)
	data := photo(t, 64, 64)
	up := s.startUpload(t, s.artist, portfolio.KindPost, "image/jpeg", len(data))
	s.put(t, up, data)

	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Go(func() { codes[i] = s.complete(t, s.artist, up.MediaID).Code })
	}
	wg.Wait()
	for i, c := range codes {
		if c != http.StatusAccepted {
			t.Fatalf("complete %d: %d, want 202", i, c)
		}
	}
	rec := s.complete(t, s.artist, up.MediaID)
	if rec.Code != http.StatusAccepted || decodeJSON[mediaBody](t, rec).State != "processing" {
		t.Fatalf("third complete: %d %s, want 202 processing", rec.Code, rec.Body)
	}
	s.work(t, 1)
	if m := s.getMedia(t, s.artist, up.MediaID); m.State != "ready" {
		t.Fatalf("state %q, want ready", m.State)
	}
	// Complete on a ready media answers it as it is and queues nothing.
	if rec := s.complete(t, s.artist, up.MediaID); rec.Code != http.StatusAccepted || decodeJSON[mediaBody](t, rec).State != "ready" {
		t.Fatalf("complete when ready: %d %s", rec.Code, rec.Body)
	}
	s.work(t, 0)
}

func TestGuestSeesOnlyOwnMedia(t *testing.T) {
	s := newStudio(t)
	data := photo(t, 64, 64)
	artistMedia := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", data)
	guestMedia := s.upload(t, s.guest, portfolio.KindPost, "image/jpeg", data)
	s.work(t, 2)

	if m := s.getMedia(t, s.guest, guestMedia); m.State != "ready" {
		t.Fatalf("guest's own media %q, want ready", m.State)
	}
	wantError(t, s.call(t, http.MethodGet, "/media/"+artistMedia.String(), s.guest, uuid.Nil, nil), 404, "media_not_found")
	artistFile := s.getMedia(t, s.artist, artistMedia).Sources[0].URL
	wantError(t, s.call(t, http.MethodGet, strings.TrimPrefix(artistFile, "/api"), s.guest, uuid.Nil, nil), 404, "media_not_found")
	wantError(t, s.complete(t, s.guest, artistMedia), 404, "media_not_found")
	// Staff see the guest's media; another studio sees neither.
	s.getMedia(t, s.owner, guestMedia)
	wantError(t, s.call(t, http.MethodGet, "/media/"+guestMedia.String(), s.ownerB, uuid.Nil, nil), 404, "media_not_found")
}

func TestMediaFileDraft(t *testing.T) {
	s := newStudio(t)
	id := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", photo(t, 900, 600))
	s.work(t, 1)
	m := s.getMedia(t, s.artist, id)
	if len(m.Sources) == 0 {
		t.Fatalf("ready media has no sources: %+v", m)
	}
	path := strings.TrimPrefix(m.Sources[0].URL, "/api")
	rec := s.call(t, http.MethodGet, path, s.artist, uuid.Nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("variant: %d %s", rec.Code, rec.Body)
	}
	if ct, cc := rec.Header().Get("Content-Type"), rec.Header().Get("Cache-Control"); ct != "image/jpeg" || cc != "private, max-age=3600" {
		t.Fatalf("variant headers %q %q", ct, cc)
	}
	if _, err := jpeg.DecodeConfig(rec.Body); err != nil {
		t.Fatalf("variant is not a JPEG: %v", err)
	}
	for _, bad := range []string{"original", "401.jpg", "400.png", "400.webp"} {
		wantError(t, s.call(t, http.MethodGet, "/media/"+id.String()+"/"+bad, s.artist, uuid.Nil, nil), 404, "media_not_found")
	}
	wantError(t, s.call(t, http.MethodGet, path, "", uuid.Nil, nil), 401, "unauthenticated")

	// In no post, the media is not public. The public route is Task 5's.
	var visible bool
	if err := s.sys.WithTenant(context.Background(), rls.System(s.a.ID), func(q *sqlc.Queries) error {
		var err error
		visible, err = q.PublicMediaVisible(context.Background(), sqlc.PublicMediaVisibleParams{
			TenantID: s.a.ID, MediaID: id, Width: int32(m.Sources[0].Box), Ext: "jpg",
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if visible {
		t.Fatal("a media in no post is public")
	}
}

// TestMediaFileOnlyListedVariants: the console serves a variant only when the row lists
// it (ready, that width, that extension), not whenever an object sits at its key. Each
// object below is planted in the store, so a 404 here comes from the row, not from the
// store's not-found.
func TestMediaFileOnlyListedVariants(t *testing.T) {
	s := newStudio(t)
	ctx := context.Background()
	data := photo(t, 900, 600) // variants 400 and 800, as jpg
	ready := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", data)
	s.work(t, 1)
	if m := s.getMedia(t, s.artist, ready); m.State != "ready" || len(m.Sources) != 2 {
		t.Fatalf("media %+v, want ready with two sources", m)
	}
	pending := s.startUpload(t, s.artist, portfolio.KindPost, "image/jpeg", len(data))
	s.put(t, pending, data)

	plant := func(id uuid.UUID, width int, ext string) string {
		t.Helper()
		v := photo(t, 16, 16)
		if err := s.store.Put(ctx, media.VariantKey(s.a.ID, id, width, ext), bytes.NewReader(v), int64(len(v)), "image/jpeg"); err != nil {
			t.Fatal(err)
		}
		return "/media/" + id.String() + "/" + strconv.Itoa(width) + "." + ext
	}
	for name, path := range map[string]string{
		"a width the row does not list":      plant(ready, 1600, "jpg"),
		"a listed width in the other format": plant(ready, 400, "png"),
		"a media that is not ready":          plant(pending.MediaID, 400, "jpg"),
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, s.call(t, http.MethodGet, path, s.artist, uuid.Nil, nil), 404, "media_not_found")
		})
	}
	// The listed variant itself is served: the 404s above are not a blind route.
	if rec := s.call(t, http.MethodGet, "/media/"+ready.String()+"/400.jpg", s.artist, uuid.Nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("listed variant: %d %s", rec.Code, rec.Body)
	}
}
