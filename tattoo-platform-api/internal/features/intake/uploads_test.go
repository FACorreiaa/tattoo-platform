package intake_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/intake"
	"tt-platform-api/internal/features/portfolio"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/storage"
)

const baseURL = "http://app.test"

// uploads is the intake.Uploads port over portfolio for these tests, as cmd/server's
// adapter, whose error mapping is tested there.
type uploads struct{ svc *portfolio.Service }

func (u uploads) Create(ctx context.Context, tenantID, sessionID uuid.UUID, kind, contentType string, size int64) (intake.Upload, error) {
	up, err := u.svc.CreateIntakeUpload(ctx, tenantID, sessionID, kind, contentType, size)
	return intake.Upload{MediaID: up.MediaID, URL: up.URL, Headers: up.Headers, ExpiresAt: up.ExpiresAt}, portErr(err)
}

func (u uploads) Complete(ctx context.Context, tenantID, sessionID, mediaID uuid.UUID) (string, error) {
	m, err := u.svc.CompleteIntakeUpload(ctx, tenantID, sessionID, mediaID)
	return m.State, portErr(err)
}

func (u uploads) Delete(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID uuid.UUID, mediaIDs []uuid.UUID) error {
	_, err := u.svc.DeleteMedia(ctx, q, enq, tenantID, mediaIDs)
	return err
}

func portErr(err error) error {
	for from, to := range map[error]error{
		portfolio.ErrInvalidKind: intake.ErrInvalidKind, portfolio.ErrInvalidType: intake.ErrInvalidType,
		portfolio.ErrInvalidSize: intake.ErrInvalidSize, portfolio.ErrTooManyUploads: intake.ErrTooManyUploads,
		storage.ErrUnavailable: intake.ErrUnavailable, portfolio.ErrNotFound: intake.ErrMediaNotFound,
		portfolio.ErrIncomplete: intake.ErrIncomplete,
	} {
		if errors.Is(err, from) {
			return to
		}
	}
	return err
}

// visit sends method path with body as JSON and, unless raw is empty, X-Tp-Intake.
func (s site) visit(t *testing.T, method, path, raw string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequestWithContext(context.Background(), method, path, bytes.NewReader(b))
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if raw != "" {
		r.Header.Set("X-Tp-Intake", raw)
	}
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	return rec
}

func (s site) createUpload(t *testing.T, slug, raw, kind, contentType string, size int) *httptest.ResponseRecorder {
	t.Helper()
	return s.visit(t, http.MethodPost, "/public/studios/"+slug+"/intake/uploads", raw,
		map[string]any{"kind": kind, "contentType": contentType, "bytes": size})
}

func (s site) completeUpload(t *testing.T, slug, raw string, id uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	return s.visit(t, http.MethodPost, "/public/studios/"+slug+"/intake/uploads/"+id.String()+"/complete", raw, nil)
}

type uploadBody struct {
	MediaID       uuid.UUID         `json:"mediaId"`
	UploadURL     string            `json:"uploadUrl"`
	UploadHeaders map[string]string `json:"uploadHeaders"`
}

// started is the upload of a 201.
func started(t *testing.T, rec *httptest.ResponseRecorder) uploadBody {
	t.Helper()
	var b uploadBody
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &b) != nil {
		t.Fatalf("got %d %s; want 201", rec.Code, rec.Body)
	}
	return b
}

// put sends data to the presigned URL the way the browser does.
func (s site) put(t *testing.T, up uploadBody, data []byte) {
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

// send uploads data as a session's media and completes it.
func (s site) send(t *testing.T, raw, kind, contentType string, data []byte) uuid.UUID {
	t.Helper()
	up := started(t, s.createUpload(t, "alpha", raw, kind, contentType, len(data)))
	s.put(t, up, data)
	wantState(t, s.completeUpload(t, "alpha", raw, up.MediaID), "processing")
	return up.MediaID
}

func wantState(t *testing.T, rec *httptest.ResponseRecorder, state string) {
	t.Helper()
	var b struct{ State string }
	if rec.Code != http.StatusAccepted || json.Unmarshal(rec.Body.Bytes(), &b) != nil || b.State != state {
		t.Fatalf("got %d %s; want 202 %s", rec.Code, rec.Body, state)
	}
}

func (s site) work(t *testing.T, want int) {
	t.Helper()
	if n := jobstest.WorkAvailable(t, s.d.Runtime, s.workers); n != want {
		t.Fatalf("worked %d jobs, want %d", n, want)
	}
}

// mediaCount is alpha's media rows; none of them is in a post, profile or lead here.
func (s site) mediaCount(t *testing.T) int {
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

func picture(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: uint8(x ^ y), A: 255})
		}
	}
	return img
}

func photo(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, picture(w, h), nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func drawing(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, picture(32, 32)); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const maxBytes = 10 << 20

func TestIntakeUploadLimits(t *testing.T) {
	s := newSite(t)
	raw := s.session(t)

	// Refused requests leave no row and cost none of the session's uploads.
	wantError(t, s.createUpload(t, "alpha", raw, "reference", "image/jpeg", maxBytes+1), 422, "invalid_media_size")
	wantError(t, s.createUpload(t, "alpha", raw, "reference", "image/jpeg", 0), 422, "invalid_media_size")
	wantError(t, s.createUpload(t, "alpha", raw, "croqui", "image/png", maxBytes+1), 422, "invalid_media_size")
	wantError(t, s.createUpload(t, "alpha", raw, "reference", "image/gif", 10), 422, "invalid_media_type")
	wantError(t, s.createUpload(t, "alpha", raw, "croqui", "image/jpeg", 10), 422, "invalid_media_type")
	for _, kind := range []string{"post", "logo", "cover", ""} {
		wantError(t, s.createUpload(t, "alpha", raw, kind, "image/png", 10), 400, "invalid_request")
	}
	if n := s.mediaCount(t); n != 0 {
		t.Fatalf("%d media after refused requests, want none", n)
	}
	if row, _ := s.stored(t, raw); row.ReferenceUploads != 0 || row.CroquiUploads != 0 {
		t.Fatalf("refused requests took uploads: %+v", row)
	}

	first := started(t, s.createUpload(t, "alpha", raw, "reference", "image/jpeg", maxBytes))
	started(t, s.createUpload(t, "alpha", raw, "reference", "image/png", 10))
	started(t, s.createUpload(t, "alpha", raw, "reference", "image/webp", 10))
	// Nine attempts, of which a lead keeps three: images are swapped and sent again.
	for range 6 {
		started(t, s.createUpload(t, "alpha", raw, "reference", "image/jpeg", 10))
	}
	wantError(t, s.createUpload(t, "alpha", raw, "reference", "image/jpeg", 10), 429, "too_many_uploads")
	// The croquis have their own nine.
	for range 9 {
		started(t, s.createUpload(t, "alpha", raw, "croqui", "image/png", 10))
	}
	wantError(t, s.createUpload(t, "alpha", raw, "croqui", "image/png", 10), 429, "too_many_uploads")
	if n := s.mediaCount(t); n != 18 {
		t.Fatalf("%d media, want 18", n)
	}
	// Another session has its own.
	started(t, s.createUpload(t, "alpha", s.session(t), "reference", "image/jpeg", 10))

	wantError(t, s.completeUpload(t, "alpha", raw, first.MediaID), 422, "upload_incomplete")
	s.work(t, 0)
}

// A visitor with three images removes one and adds another: the other two still go.
func TestIntakeSwapReference(t *testing.T) {
	s := newSite(t)
	raw := s.session(t)
	var ids []uuid.UUID
	for range 4 {
		ids = append(ids, s.send(t, raw, "reference", "image/jpeg", photo(t, 64, 64)))
	}
	s.work(t, 4)
	s.send201(t, raw, "", with("referenceMediaIds", []uuid.UUID{ids[0], ids[2], ids[3]}))
	want := []string{"reference 0 " + ids[0].String(), "reference 1 " + ids[2].String(), "reference 2 " + ids[3].String()}
	if got := s.assets(t, s.lead(t).ID); !slices.Equal(got, want) {
		t.Errorf("assets %q, want %q", got, want)
	}
}

func TestIntakeUploadStoreDisabled(t *testing.T) {
	s := newSiteOn(t, storage.Disabled{})
	raw := s.session(t)
	wantError(t, s.createUpload(t, "alpha", raw, "reference", "image/jpeg", 10), 503, "uploads_unavailable")
	if n := s.mediaCount(t); n != 0 {
		t.Fatalf("%d media, want none", n)
	}
	// The slot is taken before the presign, so a failed presign spends it.
	if row, _ := s.stored(t, raw); row.ReferenceUploads != 1 {
		t.Fatalf("%d reference uploads taken, want 1", row.ReferenceUploads)
	}
}

func TestIntakeSessionWrongStudio(t *testing.T) {
	s := newSite(t)
	raw := s.session(t)
	mine := started(t, s.createUpload(t, "alpha", raw, "reference", "image/jpeg", 10))

	want := s.createUpload(t, "bravo", raw, "reference", "image/jpeg", 10)
	wantError(t, want, 401, "intake_session_invalid")
	unknown := strings.Repeat("A", 43)
	same := func(name string, rec *httptest.ResponseRecorder) {
		t.Helper()
		if rec.Code != http.StatusUnauthorized || rec.Body.String() != want.Body.String() {
			t.Errorf("%s: %d %s; want 401 %s", name, rec.Code, rec.Body, want.Body)
		}
	}
	for name, bad := range map[string]string{"unknown": unknown, "missing": "", "malformed": "nope"} {
		same(name+" create", s.createUpload(t, "alpha", bad, "reference", "image/jpeg", 10))
		same(name+" complete", s.completeUpload(t, "alpha", bad, mine.MediaID))
	}
	same("other studio complete", s.completeUpload(t, "bravo", raw, mine.MediaID))

	s.offset.Store(int64(7*24*time.Hour + time.Second))
	same("expired create", s.createUpload(t, "alpha", raw, "reference", "image/jpeg", 10))
	same("expired complete", s.completeUpload(t, "alpha", raw, mine.MediaID))
	if row, _ := s.stored(t, raw); row.ReferenceUploads != 1 {
		t.Fatalf("%d reference uploads taken, want only the first", row.ReferenceUploads)
	}
}

func TestIntakeCompleteOnlyOwnMedia(t *testing.T) {
	s := newSite(t)
	raw, other := s.session(t), s.session(t)
	data := photo(t, 64, 64)
	theirs := started(t, s.createUpload(t, "alpha", other, "reference", "image/jpeg", len(data)))
	s.put(t, theirs, data)

	posts := map[string]uuid.UUID{}
	for kind, session := range map[string]string{"post": s.artist, "logo": s.owner, "cover": s.owner} {
		up := started(t, s.call(t, http.MethodPost, "/media/uploads", session,
			map[string]any{"kind": kind, "contentType": "image/jpeg", "bytes": len(data)}))
		s.put(t, up, data)
		posts[kind] = up.MediaID
	}
	// A studio media that was never sent gets the same 404, not upload_incomplete.
	unsent := started(t, s.call(t, http.MethodPost, "/media/uploads", s.artist,
		map[string]any{"kind": "post", "contentType": "image/jpeg", "bytes": len(data)}))
	posts["unsent post"] = unsent.MediaID
	posts["another session's"] = theirs.MediaID
	posts["unknown"] = uuid.New()
	for name, id := range posts {
		rec := s.completeUpload(t, "alpha", raw, id)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "media_not_found") {
			t.Errorf("%s media: %d %s; want 404 media_not_found", name, rec.Code, rec.Body)
		}
	}
	s.work(t, 0)
	// Its own session still can, once: a second complete changes and queues nothing.
	wantState(t, s.completeUpload(t, "alpha", other, theirs.MediaID), "processing")
	wantState(t, s.completeUpload(t, "alpha", other, theirs.MediaID), "processing")
	s.work(t, 1)
	wantState(t, s.completeUpload(t, "alpha", other, theirs.MediaID), "ready")
	s.work(t, 0)
}

type mediaBody struct {
	Kind, State string
	Sources     []struct {
		Box int
		URL string
	}
}

func TestIntakeUploadVariants(t *testing.T) {
	s := newSite(t)
	raw := s.session(t)
	ref := s.send(t, raw, "reference", "image/jpeg", photo(t, 1000, 800))
	croqui := s.send(t, raw, "croqui", "image/png", drawing(t))
	s.work(t, 2)

	for id, kind := range map[uuid.UUID]string{ref: "reference", croqui: "croqui"} {
		m := decode[mediaBody](t, s.call(t, http.MethodGet, "/media/"+id.String(), s.artist, nil))
		if m.State != "ready" || m.Kind != kind || len(m.Sources) == 0 {
			t.Fatalf("media %+v, want a ready %s with variants", m, kind)
		}
		for _, src := range m.Sources {
			rec := s.call(t, http.MethodGet, strings.TrimPrefix(src.URL, "/api"), s.artist, nil)
			if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
				t.Fatalf("variant %d of the %s: %d", src.Box, kind, rec.Code)
			}
		}
	}
}

func TestIntakeMediaNeverPublic(t *testing.T) {
	s := newSite(t)
	id := s.send(t, s.session(t), "reference", "image/jpeg", photo(t, 2000, 1500))
	s.work(t, 1)
	m := decode[mediaBody](t, s.call(t, http.MethodGet, "/media/"+id.String(), s.owner, nil))
	if m.State != "ready" || len(m.Sources) != 3 {
		t.Fatalf("media %+v, want ready with three variants", m)
	}
	for _, src := range m.Sources {
		path := "/public/media/alpha/" + id.String() + "/" + strconv.Itoa(src.Box) + ".jpg"
		wantError(t, s.visit(t, http.MethodGet, path, "", nil), http.StatusNotFound, "media_not_found")
	}
}

// A visitor's image is private: not even staff can publish it.
func TestIntakeReferenceStaysInConsole(t *testing.T) {
	s := newSite(t)
	id := s.send(t, s.session(t), "reference", "image/jpeg", photo(t, 1000, 800))
	s.work(t, 1)
	// Ready, so that the refusals below are for its kind and not its state.
	if m := decode[mediaBody](t, s.call(t, http.MethodGet, "/media/"+id.String(), s.owner, nil)); m.State != "ready" {
		t.Fatalf("media %+v, want ready", m)
	}
	wantError(t, s.call(t, http.MethodPost, "/posts", s.owner,
		map[string]any{"caption": "x", "media": []map[string]any{{"mediaId": id}}}), 422, "invalid_media")
	for _, field := range []string{"logoMediaId", "coverMediaId"} {
		wantError(t, s.call(t, http.MethodPut, "/studio/profile", s.owner,
			map[string]any{"bio": "", "links": []any{}, field: id}), 422, "media_not_found")
	}
}

// A guest at work in the studio reads their own uploads and never a visitor's images.
func TestGuestSeesNoIntakeMedia(t *testing.T) {
	s := newSite(t)
	guest := s.activeGuest(t)
	raw := s.session(t)
	ref := s.send(t, raw, "reference", "image/jpeg", photo(t, 1000, 800))
	s.send201(t, raw, "", with("referenceMediaIds", []uuid.UUID{ref}))
	own := started(t, s.call(t, http.MethodPost, "/media/uploads", guest,
		map[string]any{"kind": "post", "contentType": "image/jpeg", "bytes": 10}))
	s.work(t, 2) // the image's variants and the new-lead mail

	path := "/media/" + ref.String()
	staff := decode[mediaBody](t, s.call(t, http.MethodGet, path, s.artist, nil))
	if staff.State != "ready" || len(staff.Sources) == 0 {
		t.Fatalf("media %+v, want ready with variants", staff)
	}
	file := strings.TrimPrefix(staff.Sources[0].URL, "/api")
	if rec := s.call(t, http.MethodGet, file, s.artist, nil); rec.Code != http.StatusOK {
		t.Fatalf("the variant for staff: %d", rec.Code)
	}
	// The guest is inside their window, so the refusals are about whose image it is.
	decode[mediaBody](t, s.call(t, http.MethodGet, "/media/"+own.MediaID.String(), guest, nil))

	wantError(t, s.call(t, http.MethodGet, path, guest, nil), http.StatusNotFound, "media_not_found")
	wantError(t, s.call(t, http.MethodGet, file, guest, nil), http.StatusNotFound, "media_not_found")
	wantError(t, s.call(t, http.MethodPost, path+"/complete", guest, nil), http.StatusNotFound, "media_not_found")
}
