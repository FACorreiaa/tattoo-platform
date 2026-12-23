package portfolio_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image/jpeg"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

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
		widths = append(widths, src.Box)
		want := media.ConsolePath(id, src.Box, "jpg")
		if src.URL != want {
			t.Fatalf("source url %q, want %q", src.URL, want)
		}
		rec := s.call(t, http.MethodGet, strings.TrimPrefix(src.URL, "/api"), s.artist, uuid.Nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("variant %d: %d", src.Box, rec.Code)
		}
		cfg, err := jpeg.DecodeConfig(rec.Body)
		if err != nil || cfg.Width != src.Width || cfg.Height != src.Height {
			t.Fatalf("variant %d decodes to %d×%d, source says %d×%d (%v)", src.Box, cfg.Width, cfg.Height, src.Width, src.Height, err)
		}
	}
	if !slices.Equal(widths, []int{400, 800, 1600}) {
		t.Fatalf("widths %v, want [400 800 1600]", widths)
	}
}

// wantFinalVariantsJobs fails unless want make_media_variants jobs exist and every one
// completed on its first attempt with no error. A failed image is final: a job that
// failed the media but returned an error would be retryable instead, and WorkAvailable
// counts it as worked either way.
func wantFinalVariantsJobs(t *testing.T, s studio, want int) {
	t.Helper()
	rows, err := s.d.Owner.Query(context.Background(), `SELECT state, attempt, coalesce(array_length(errors, 1), 0)
		FROM river_job WHERE kind = 'make_media_variants'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var state string
		var attempt, errs int
		if err := rows.Scan(&state, &attempt, &errs); err != nil {
			t.Fatal(err)
		}
		if state != "completed" || attempt != 1 || errs != 0 {
			t.Errorf("variants job %s after %d attempts with %d errors, want completed on the first with none", state, attempt, errs)
		}
		n++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if n != want {
		t.Fatalf("%d variants jobs, want %d", n, want)
	}
}

// wantNoVariants fails if any variant of id, at any of widths, in either format, is stored.
func wantNoVariants(t *testing.T, s studio, id uuid.UUID, widths ...int) {
	t.Helper()
	for _, w := range widths {
		for _, ext := range []string{"jpg", "png"} {
			if _, err := s.store.Stat(context.Background(), media.VariantKey(s.a.ID, id, w, ext)); !errors.Is(err, storage.ErrNotFound) {
				t.Fatalf("variant %d.%s: %v, want not found", w, ext, err)
			}
		}
	}
}

func TestVariantsJobTooLarge(t *testing.T) {
	s := newStudio(t)
	id := s.upload(t, s.artist, portfolio.KindPost, "image/png", pngBomb(8000, 8000)) // 64 MP
	s.work(t, 1)
	wantFailed(t, s.getMedia(t, s.artist, id), "too_large")
	wantFinalVariantsJobs(t, s, 1)
	wantNoVariants(t, s, id, append([]int{8000}, media.Widths...)...)
}

func TestVariantsJobUnsupported(t *testing.T) {
	s := newStudio(t)
	junk := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", []byte("not an image at all"))
	// A real JPEG header whose image data is cut short: DecodeConfig passes, Decode fails.
	// (At 64 × 64 half the file is still header; at 256 × 256 the header is whole.)
	full := photo(t, 256, 256)
	half := full[:len(full)/2]
	if _, err := jpeg.DecodeConfig(bytes.NewReader(half)); err != nil {
		t.Fatalf("the cut JPEG's header does not decode: %v", err)
	}
	cut := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", half)
	s.work(t, 2)
	wantFailed(t, s.getMedia(t, s.artist, junk), "unsupported")
	wantFailed(t, s.getMedia(t, s.artist, cut), "unsupported")
	wantFinalVariantsJobs(t, s, 2)
	wantNoVariants(t, s, cut, 256, 400)
}

func TestVariantsJobTypeMismatch(t *testing.T) {
	s := newStudio(t)
	id := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", pngImage(t, 64, 64))
	s.work(t, 1)
	wantFailed(t, s.getMedia(t, s.artist, id), "upload_mismatch")
	wantFinalVariantsJobs(t, s, 1)
	// Nothing was stored for it but the original.
	wantNoVariants(t, s, id, 64, 400)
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
		if err := q.InsertPostLinks(ctx, sqlc.InsertPostLinksParams{
			TenantID: s.a.ID, PostID: p.ID, Positions: []int16{0}, Alts: []string{""}, MediaIds: []uuid.UUID{inPost},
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
		unusedKeys = append(unusedKeys, media.VariantKey(s.a.ID, unused, src.Box, "jpg"))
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

	// Under a day on, the upload never completed may still be on its way: it stays.
	for _, after := range []time.Duration{2 * time.Hour, 23 * time.Hour} {
		sweep(after, 0)
		if !exists(pending.MediaID) {
			t.Fatalf("after %v: the pending media was swept, want it kept until 24 h", after)
		}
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

// TestSweepSparesMediaInDraft: media in a post, a draft included, is never swept, whatever
// its state (ruling T7); it goes when its post is deleted. A draft may hold media that is
// not ready, and deleting that media would fail on post_media's foreign key and roll back
// the whole sweep, the stuck-media pass and the studio's other media with it.
func TestSweepSparesMediaInDraft(t *testing.T) {
	s := newStudio(t)
	ctx := context.Background()
	data := photo(t, 64, 64)
	pendingInDraft := s.startUpload(t, s.artist, portfolio.KindPost, "image/jpeg", len(data))
	s.put(t, pendingInDraft, data) // sent, never completed
	failedInDraft := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", []byte("broken"))
	unrelated := s.startUpload(t, s.artist, portfolio.KindPost, "image/jpeg", len(data))
	s.put(t, unrelated, data) // sent, never completed, in no post
	s.work(t, 1)
	wantFailed(t, s.getMedia(t, s.artist, failedInDraft), "unsupported")
	if err := s.sys.WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
		p, err := q.CreatePost(ctx, sqlc.CreatePostParams{TenantID: s.a.ID, ArtistUserID: s.artistID, Caption: "draft"})
		if err != nil {
			return err
		}
		return q.InsertPostLinks(ctx, sqlc.InsertPostLinksParams{
			TenantID: s.a.ID, PostID: p.ID, Positions: []int16{0, 1}, Alts: []string{"", ""},
			MediaIds: []uuid.UUID{pendingInDraft.MediaID, failedInDraft},
		})
	}); err != nil {
		t.Fatal(err)
	}

	// Eight days on, past both the pending and the failed age: the sweep succeeds, the
	// unrelated media goes with its original, and the draft's two stay with theirs.
	s.offset.Store(int64(8 * 24 * time.Hour))
	if err := s.svc.SweepMedia(ctx, s.a.ID); err != nil {
		t.Fatalf("sweep with a draft holding pending and failed media: %v", err)
	}
	s.work(t, 1) // delete_media_objects for the unrelated media
	wantError(t, s.call(t, http.MethodGet, "/media/"+unrelated.MediaID.String(), s.owner, uuid.Nil, nil), 404, "media_not_found")
	if _, err := s.store.Stat(ctx, media.OriginalKey(s.a.ID, unrelated.MediaID)); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("unrelated original: %v, want deleted", err)
	}
	if m := s.getMedia(t, s.owner, pendingInDraft.MediaID); m.State != "pending" {
		t.Fatalf("the draft's pending media is %q, want kept pending", m.State)
	}
	wantFailed(t, s.getMedia(t, s.owner, failedInDraft), "unsupported")
	for _, id := range []uuid.UUID{pendingInDraft.MediaID, failedInDraft} {
		if _, err := s.store.Stat(ctx, media.OriginalKey(s.a.ID, id)); err != nil {
			t.Fatalf("the draft's media %s lost its original: %v", id, err)
		}
	}

	// The draft's media stays sweep-proof on the next night too: nothing to delete.
	if err := s.svc.SweepMedia(ctx, s.a.ID); err != nil {
		t.Fatal(err)
	}
	s.work(t, 0)
}

// An attempt that was killed after its Puts leaves variants no row knows; when the media is
// deleted before River rescues the job, the rescued attempt takes them.
func TestVariantsJobDeletedMediaLeavesNothing(t *testing.T) {
	s := newStudio(t)
	ctx := context.Background()
	id := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", photo(t, 900, 600))
	s.asSystem(t, s.a.ID, `DELETE FROM media WHERE id = $1`, id)
	key := media.VariantKey(s.a.ID, id, 400, "jpg")
	if err := s.store.Put(ctx, key, strings.NewReader("early"), 5, "image/jpeg"); err != nil {
		t.Fatal(err)
	}
	s.work(t, 1)
	for _, k := range []string{key, media.OriginalKey(s.a.ID, id)} {
		if _, err := s.store.Stat(ctx, k); !errors.Is(err, storage.ErrNotFound) {
			t.Errorf("%s: %v, want it gone", k, err)
		}
	}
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

// unreadableStore is a store whose objects can be stored and seen but never read back, as
// when the bucket keeps failing: every variants attempt gets a storage error.
type unreadableStore struct{ storage.Store }

func (unreadableStore) Open(context.Context, string) (io.ReadCloser, storage.Object, error) {
	return nil, storage.Object{}, errors.New("store down")
}

// TestVariantsJobLastAttemptFailsMedia: a storage error is retried, and while attempts are
// left the media stays processing; the last attempt fails it as processing_failed at once,
// so the artist is told to upload again rather than wait for the daily sweep (review
// Minor 2).
func TestVariantsJobLastAttemptFailsMedia(t *testing.T) {
	inner, _, err := storage.New(storage.Settings{Dir: t.TempDir()}, "dev", baseURL)
	if err != nil {
		t.Fatal(err)
	}
	s := newStudioOn(t, unreadableStore{inner})
	ctx := context.Background()
	data := photo(t, 64, 64)
	up := s.startUpload(t, s.artist, portfolio.KindPost, "image/jpeg", len(data))
	if err := inner.Put(ctx, media.OriginalKey(s.a.ID, up.MediaID), bytes.NewReader(data), int64(len(data)), "image/jpeg"); err != nil {
		t.Fatal(err)
	}
	wantOK(t, s.complete(t, s.artist, up.MediaID), http.StatusAccepted)

	for attempt := 1; attempt <= 3; attempt++ {
		if attempt > 1 {
			// jobstest puts a retry an hour away; bring it forward.
			if _, err := s.d.Owner.Exec(ctx, `UPDATE river_job SET state = 'available', scheduled_at = now()
				WHERE kind = 'make_media_variants' AND state = 'retryable'`); err != nil {
				t.Fatal(err)
			}
		}
		s.work(t, 1)
		m := s.getMedia(t, s.artist, up.MediaID)
		want, reason := "processing", ""
		if attempt == 3 {
			want, reason = "failed", "processing_failed"
		}
		if m.State != want || (reason != "" && (m.FailureReason == nil || *m.FailureReason != reason)) {
			t.Fatalf("after attempt %d: media %+v, want %s %s", attempt, m, want, reason)
		}
	}
	var state string
	var attempt int
	if err := s.d.Owner.QueryRow(ctx, `SELECT state, attempt FROM river_job WHERE kind = 'make_media_variants'`).Scan(&state, &attempt); err != nil {
		t.Fatal(err)
	}
	if state != "discarded" || attempt != 3 {
		t.Fatalf("job %s after %d attempts, want discarded after 3", state, attempt)
	}
}

// TestSweepKeepsIntakeAssets: a visitor's upload that is in a lead is never swept, one in
// no lead goes after 8 days, and the studio's own media keep their rules (TestSweepMedia).
func TestSweepKeepsIntakeAssets(t *testing.T) {
	s := newStudio(t)
	ctx := context.Background()
	data := photo(t, 64, 64)
	var session uuid.UUID
	if err := s.sys.WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
		row, err := q.CreateIntakeSession(ctx, sqlc.CreateIntakeSessionParams{
			TenantID: s.a.ID, TokenHash: []byte("hash"), ExpiresAt: time.Now().Add(time.Hour),
		})
		session = row.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	send := func() uuid.UUID {
		t.Helper()
		up, err := s.svc.CreateIntakeUpload(ctx, s.a.ID, session, portfolio.KindReference, "image/jpeg", int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		s.put(t, uploadBody{MediaID: up.MediaID, UploadURL: up.URL, UploadHeaders: up.Headers}, data)
		if _, err := s.svc.CompleteIntakeUpload(ctx, s.a.ID, session, up.MediaID); err != nil {
			t.Fatal(err)
		}
		return up.MediaID
	}
	inLead, loose := send(), send()
	s.work(t, 2)
	// Never sent: it goes at the same age, not after a day as a studio's pending upload.
	pending, err := s.svc.CreateIntakeUpload(ctx, s.a.ID, session, portfolio.KindReference, "image/jpeg", int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.sys.WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
		name, phone := "Ana", "+351912345678"
		var width pgtype.Numeric
		if err := width.Scan("5.0"); err != nil {
			return err
		}
		lead, err := q.CreateIntake(ctx, sqlc.CreateIntakeParams{
			TenantID: s.a.ID, Name: &name, PhoneE164: &phone, Locale: "pt-PT", Idea: "a swallow",
			View: "front", Zone: "forearm", Side: "left", WidthCm: width, Mode: "form",
		})
		if err != nil {
			return err
		}
		return q.AddIntakeAsset(ctx, sqlc.AddIntakeAssetParams{
			TenantID: s.a.ID, IntakeID: lead.ID, MediaID: inLead, Kind: portfolio.KindReference,
		})
	}); err != nil {
		t.Fatal(err)
	}
	looseKeys := []string{media.OriginalKey(s.a.ID, loose)}
	for _, src := range s.getMedia(t, s.owner, loose).Sources {
		looseKeys = append(looseKeys, media.VariantKey(s.a.ID, loose, src.Box, "jpg"))
	}

	sweep := func(after time.Duration, wantJobs int) {
		t.Helper()
		s.offset.Store(int64(after))
		if err := s.svc.SweepMedia(ctx, s.a.ID); err != nil {
			t.Fatal(err)
		}
		s.work(t, wantJobs)
	}
	exists := func(id uuid.UUID) bool {
		t.Helper()
		return s.call(t, http.MethodGet, "/media/"+id.String(), s.owner, uuid.Nil, nil).Code == http.StatusOK
	}
	const day = 24 * time.Hour
	for _, after := range []time.Duration{2 * day, 7*day + 12*time.Hour} {
		sweep(after, 0)
		if !exists(inLead) || !exists(loose) || !exists(pending.MediaID) {
			t.Fatalf("after %v: want all three kept", after)
		}
	}
	sweep(9*day, 1)
	if !exists(inLead) || exists(loose) || exists(pending.MediaID) {
		t.Fatal("after 9 days: want only the lead's reference left")
	}
	for _, k := range looseKeys {
		if _, err := s.store.Stat(ctx, k); !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("%s: %v, want deleted", k, err)
		}
	}
	sweep(30*day, 0)
	if !exists(inLead) {
		t.Fatal("after 30 days: the lead's reference was swept")
	}
	if _, err := s.store.Stat(ctx, media.OriginalKey(s.a.ID, inLead)); err != nil {
		t.Fatalf("the lead's reference lost its original: %v", err)
	}
}
