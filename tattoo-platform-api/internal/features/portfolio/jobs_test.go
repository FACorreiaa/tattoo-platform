package portfolio_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image/jpeg"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/portfolio"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/storage"
)

// pngBomb is a PNG header that claims w × h pixels and carries none: DecodeConfig reads
// the size from IHDR alone.
func pngBomb(w, h uint32) []byte {
	var buf bytes.Buffer
	buf.WriteString("\x89PNG\r\n\x1a\n")
	body := make([]byte, 13)
	binary.BigEndian.PutUint32(body[0:], w)
	binary.BigEndian.PutUint32(body[4:], h)
	body[8], body[9] = 8, 2 // 8-bit truecolour
	chunk := append([]byte("IHDR"), body...)
	_ = binary.Write(&buf, binary.BigEndian, uint32(len(body)))
	buf.Write(chunk)
	_ = binary.Write(&buf, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	return buf.Bytes()
}

func wantFailed(t *testing.T, m mediaBody, reason string) {
	t.Helper()
	if m.State != "failed" || m.FailureReason == nil || *m.FailureReason != reason {
		t.Fatalf("media %+v, want failed %s", m, reason)
	}
	if len(m.Sources) != 0 {
		t.Fatalf("failed media has sources %+v", m.Sources)
	}
}

func TestVariantsJobReady(t *testing.T) {
	s := newStudio(t)
	id := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", photo(t, 2000, 1500))
	s.work(t, 1)

	m := s.getMedia(t, s.artist, id)
	if m.State != "ready" || m.Width == nil || *m.Width != 2000 || *m.Height != 1500 {
		t.Fatalf("media %+v, want ready 2000×1500", m)
	}
	var widths []int
	for _, src := range m.Sources {
		widths = append(widths, src.Width)
		want := media.ConsolePath(id, src.Width, "jpg")
		if src.URL != want {
			t.Fatalf("source url %q, want %q", src.URL, want)
		}
		rec := s.call(t, http.MethodGet, strings.TrimPrefix(src.URL, "/api"), s.artist, uuid.Nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("variant %d: %d", src.Width, rec.Code)
		}
		cfg, err := jpeg.DecodeConfig(rec.Body)
		if err != nil || cfg.Width != src.Width {
			t.Fatalf("variant %d decodes to %d wide (%v)", src.Width, cfg.Width, err)
		}
	}
	if !slices.Equal(widths, []int{400, 800, 1600}) {
		t.Fatalf("widths %v, want [400 800 1600]", widths)
	}
}

func TestVariantsJobTooLarge(t *testing.T) {
	s := newStudio(t)
	id := s.upload(t, s.artist, portfolio.KindPost, "image/png", pngBomb(8000, 8000)) // 64 MP
	s.work(t, 1)
	wantFailed(t, s.getMedia(t, s.artist, id), "too_large")
}

func TestVariantsJobUnsupported(t *testing.T) {
	s := newStudio(t)
	id := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", []byte("not an image at all"))
	s.work(t, 1)
	wantFailed(t, s.getMedia(t, s.artist, id), "unsupported")
}

func TestVariantsJobTypeMismatch(t *testing.T) {
	s := newStudio(t)
	id := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", pngImage(t, 64, 64))
	s.work(t, 1)
	wantFailed(t, s.getMedia(t, s.artist, id), "upload_mismatch")
	// Nothing was stored for it but the original.
	for _, w := range []int{64, 400} {
		for _, ext := range []string{"jpg", "png"} {
			if _, err := s.store.Stat(context.Background(), media.VariantKey(s.a.ID, id, w, ext)); !errors.Is(err, storage.ErrNotFound) {
				t.Fatalf("variant %d.%s: %v, want not found", w, ext, err)
			}
		}
	}
}

func TestSweepMedia(t *testing.T) {
	s := newStudio(t)
	ctx := context.Background()
	data := photo(t, 64, 64)
	pending := s.startUpload(t, s.artist, portfolio.KindPost, "image/jpeg", len(data))
	s.put(t, pending, data) // sent, never completed
	unused := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", data)
	inPost := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", data)
	logo := s.upload(t, s.owner, portfolio.KindLogo, "image/jpeg", data)
	failed := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", []byte("broken"))
	s.work(t, 4)
	if err := s.sys.WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
		p, err := q.CreatePost(ctx, sqlc.CreatePostParams{TenantID: s.a.ID, ArtistUserID: s.artistID, Caption: "c"})
		if err != nil {
			return err
		}
		if err := q.InsertPostMedia(ctx, sqlc.InsertPostMediaParams{
			TenantID: s.a.ID, PostID: p.ID, Alts: []string{""}, MediaIds: []uuid.UUID{inPost},
		}); err != nil {
			return err
		}
		_, err = q.UpsertStudioProfile(ctx, sqlc.UpsertStudioProfileParams{
			TenantID: s.a.ID, Links: []byte("[]"), LogoMediaID: &logo,
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	unusedKeys := []string{media.OriginalKey(s.a.ID, unused)}
	for _, src := range s.getMedia(t, s.artist, unused).Sources {
		unusedKeys = append(unusedKeys, media.VariantKey(s.a.ID, unused, src.Width, "jpg"))
	}

	exists := func(id uuid.UUID) bool {
		t.Helper()
		rec := s.call(t, http.MethodGet, "/media/"+id.String(), s.owner, uuid.Nil, nil)
		return rec.Code == http.StatusOK
	}
	sweep := func(after time.Duration, wantJobs int) {
		t.Helper()
		s.offset.Store(int64(after))
		if err := s.svc.SweepMedia(ctx, s.a.ID); err != nil {
			t.Fatal(err)
		}
		s.work(t, wantJobs)
	}

	// A day and an hour on: only the upload never completed goes, with its original.
	sweep(25*time.Hour, 1)
	if exists(pending.MediaID) || !exists(unused) || !exists(failed) {
		t.Fatal("after 25 h: want only the pending media gone")
	}
	if _, err := s.store.Stat(ctx, media.OriginalKey(s.a.ID, pending.MediaID)); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("pending original: %v, want deleted", err)
	}

	// Eight days on: failed and unused go; the post's media and the logo stay.
	sweep(8*24*time.Hour, 1)
	if exists(unused) || exists(failed) || !exists(inPost) || !exists(logo) {
		t.Fatal("after 8 days: want unused and failed gone, the post's media and the logo kept")
	}
	for _, k := range unusedKeys {
		if _, err := s.store.Stat(ctx, k); !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("%s: %v, want deleted", k, err)
		}
	}
	if _, err := s.store.Stat(ctx, media.OriginalKey(s.a.ID, inPost)); err != nil {
		t.Fatalf("the post's media lost its original: %v", err)
	}

	// Nothing left to sweep: no job.
	sweep(8*24*time.Hour, 0)
	// Bravo is never touched by alpha's sweep (and has nothing).
	if err := s.svc.SweepMedia(ctx, s.b.ID); err != nil {
		t.Fatal(err)
	}
	s.work(t, 0)
}

func TestSweepFailsStuckMedia(t *testing.T) {
	s := newStudio(t)
	ctx := context.Background()
	data := photo(t, 64, 64)
	// Completed, but its job never runs before the sweep: it stands for one that ran out
	// of attempts or was killed.
	id := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", data)

	s.offset.Store(int64(30 * time.Minute))
	if err := s.svc.SweepMedia(ctx, s.a.ID); err != nil {
		t.Fatal(err)
	}
	if m := s.getMedia(t, s.artist, id); m.State != "processing" {
		t.Fatalf("after 30 min: %q, want still processing", m.State)
	}

	s.offset.Store(int64(61 * time.Minute))
	if err := s.svc.SweepMedia(ctx, s.a.ID); err != nil {
		t.Fatal(err)
	}
	wantFailed(t, s.getMedia(t, s.artist, id), "processing_failed")

	// The late job finds the media final and leaves it so; nothing else was queued.
	s.work(t, 1)
	wantFailed(t, s.getMedia(t, s.artist, id), "processing_failed")

	// It is collected like any failed media, a week after its upload.
	s.offset.Store(int64(8 * 24 * time.Hour))
	if err := s.svc.SweepMedia(ctx, s.a.ID); err != nil {
		t.Fatal(err)
	}
	s.work(t, 1)
	wantError(t, s.call(t, http.MethodGet, "/media/"+id.String(), s.artist, uuid.Nil, nil), 404, "media_not_found")
}

func TestSweepAllTenantsFansOut(t *testing.T) {
	s := newStudio(t)
	ctx := context.Background()
	if err := jobstest.Runner(t, s.d.Runtime).GlobalJobs(ctx, func(_ *sqlc.Queries, enq rls.Enqueuer) error {
		return enq.Enqueue(ctx, portfolio.SweepAllTenantsArgs{}, nil)
	}); err != nil {
		t.Fatal(err)
	}
	s.work(t, 3) // the fan-out and one sweep per studio, alpha and bravo
}
