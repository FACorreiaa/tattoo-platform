package portfolio_test

import (
	"bytes"
	"context"
	"errors"
	"image/jpeg"
	"net/http"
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

// askForRenditions asks for the Instagram copies of ids in alpha, as a cross-post does.
func (s studio) askForRenditions(t *testing.T, ids ...uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	if err := jobstest.Runner(t, s.d.Runtime).WithTenantJobs(ctx, rls.System(s.a.ID), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		return s.svc.AskForRenditions(ctx, q, enq, s.a.ID, ids)
	}); err != nil {
		t.Fatal(err)
	}
}

// rendition reads what alpha's row says of the media's Instagram copy.
func (s studio) rendition(t *testing.T, id uuid.UUID) (w, h int32, failure string) {
	t.Helper()
	ctx := context.Background()
	if err := s.sys.WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
		m, err := q.GetMedia(ctx, id)
		if err != nil {
			return err
		}
		if m.IgWidth != nil {
			w, h = *m.IgWidth, *m.IgHeight
		}
		if m.IgFailure != nil {
			failure = *m.IgFailure
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return w, h, failure
}

func (s studio) stored(t *testing.T, key string) bool {
	t.Helper()
	_, err := s.store.Stat(context.Background(), key)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		t.Fatal(err)
	}
	return err == nil
}

func TestRenditionMadeOnce(t *testing.T) {
	s := newStudio(t)
	id := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", photo(t, 1500, 2000))
	pending := s.mediaRow(t, s.a.ID, s.artistID, portfolio.KindPost, "processing")
	s.work(t, 1)

	s.askForRenditions(t, id, pending, uuid.New())
	s.work(t, 1) // neither the one that is not ready nor the one that does not exist
	if w, h, failure := s.rendition(t, id); w != 800 || h != 1000 || failure != "" {
		t.Fatalf("rendition %d×%d %q, want 800×1000 from the largest variant", w, h, failure)
	}
	rc, obj, err := s.store.Open(context.Background(), media.RenditionKey(s.a.ID, id))
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	if cfg, err := jpeg.DecodeConfig(rc); err != nil || cfg.Width != 800 || cfg.Height != 1000 || obj.Size == 0 {
		t.Fatalf("stored %d×%d, %d bytes (%v)", cfg.Width, cfg.Height, obj.Size, err)
	}

	s.askForRenditions(t, id)
	s.work(t, 0)
}

func TestRenditionFailures(t *testing.T) {
	s := newStudio(t)
	tall := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", photo(t, 900, 1600))
	s.work(t, 1)
	s.askForRenditions(t, tall)
	s.work(t, 1)
	if w, _, failure := s.rendition(t, tall); w != 0 || failure != "aspect" {
		t.Fatalf("9:16: %d wide, %q; want none and aspect", w, failure)
	}
	if s.stored(t, media.RenditionKey(s.a.ID, tall)) {
		t.Error("a refused photo has a copy in the store")
	}

	// A copy that could not be made is made when it is asked for again.
	id := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", photo(t, 900, 900))
	s.work(t, 1)
	s.asSystem(t, s.a.ID, `UPDATE media SET ig_failure = 'processing_failed' WHERE id = $1`, id)
	s.askForRenditions(t, id)
	if _, _, failure := s.rendition(t, id); failure != "" {
		t.Errorf("failure %q once asked for again, want none", failure)
	}
	s.work(t, 1)
	if w, h, failure := s.rendition(t, id); w != 800 || h != 800 || failure != "" {
		t.Fatalf("rendition %d×%d %q, want 800×800", w, h, failure)
	}
}

// TestRenditionLastAttemptFails: the store failing for good is said on the row, so that a
// cross-post does not wait for a copy that never comes.
func TestRenditionLastAttemptFails(t *testing.T) {
	s := newStudioOn(t, storage.Disabled{})
	id := s.ready(t, s.artistID)
	if err := s.svc.MakeRendition(context.Background(), s.a.ID, id, false); err == nil {
		t.Fatal("no error from a store that does not answer: the job would not run again")
	}
	if _, _, failure := s.rendition(t, id); failure != "" {
		t.Fatalf("failure %q before the last attempt", failure)
	}
	if err := s.svc.MakeRendition(context.Background(), s.a.ID, id, true); err == nil {
		t.Fatal("no error from the last attempt")
	}
	if _, _, failure := s.rendition(t, id); failure != "processing_failed" {
		t.Fatalf("failure %q, want processing_failed", failure)
	}
}

func TestRenditionNeedsPublishedPost(t *testing.T) {
	s := newStudio(t)
	id := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", photo(t, 900, 900))
	other := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", photo(t, 900, 900))
	logo := s.upload(t, s.owner, portfolio.KindLogo, "image/jpeg", photo(t, 900, 900))
	s.work(t, 3)
	file := publicFile("alpha", id, media.RenditionFile)
	want := s.get(t, publicFile("alpha", uuid.New(), "400.jpg"), nil).Body.String()
	hidden := func(name, path string) {
		t.Helper()
		rec := s.get(t, path, nil)
		wantError(t, rec, http.StatusNotFound, "media_not_found")
		if rec.Body.String() != want {
			t.Fatalf("%s: body %q, want %q", name, rec.Body, want)
		}
	}

	p := s.newPost(t, s.artist, false, id)
	s.newPost(t, s.artist, true, other)
	s.asSystem(t, s.a.ID, `INSERT INTO studio_profiles (tenant_id, logo_media_id) VALUES ($1, $2)`, s.a.ID, logo)
	s.askForRenditions(t, id, logo)
	s.work(t, 2)
	hidden("a draft's", file)
	hidden("the logo's", publicFile("alpha", logo, media.RenditionFile))
	data := photo(t, 40, 40)
	if err := s.store.Put(context.Background(), media.RenditionKey(s.a.ID, other), bytes.NewReader(data), int64(len(data)), "image/jpeg"); err != nil {
		t.Fatal(err)
	}
	hidden("one the row does not know", publicFile("alpha", other, media.RenditionFile))

	wantOK(t, s.postAction(t, s.artist, p.ID, "publish"), http.StatusOK)
	rec := s.get(t, file, nil)
	wantOK(t, rec, http.StatusOK)
	if ct := rec.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Errorf("content type %q, want image/jpeg", ct)
	}
	if got := media.PublicRenditionPath("alpha", id); got != "/api"+file {
		t.Errorf("PublicRenditionPath = %q, want /api%s", got, file)
	}
	wantOK(t, s.get(t, file, map[string]string{"If-None-Match": rec.Header().Get("ETag")}), http.StatusNotModified)
	hidden("another studio's address", publicFile("bravo", id, media.RenditionFile))
	// The console's own route has variants alone.
	wantError(t, s.call(t, http.MethodGet, "/media/"+id.String()+"/"+media.RenditionFile, s.artist, uuid.Nil, nil), http.StatusNotFound, "media_not_found")

	wantOK(t, s.postAction(t, s.artist, p.ID, "unpublish"), http.StatusOK)
	hidden("an unpublished post's", file)
}

func TestSweepDeletesRendition(t *testing.T) {
	s := newStudio(t)
	id := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", photo(t, 900, 900))
	s.work(t, 1)
	s.askForRenditions(t, id)
	s.work(t, 1)
	key := media.RenditionKey(s.a.ID, id)
	if !s.stored(t, key) {
		t.Fatal("no copy to sweep")
	}
	s.offset.Store(int64(8 * 24 * time.Hour))
	if err := s.svc.SweepMedia(context.Background(), s.a.ID); err != nil {
		t.Fatal(err)
	}
	s.work(t, 1)
	if s.stored(t, key) {
		t.Error("the copy is still in the store after the sweep")
	}
}

// TestRenditionOfDeletedMedia: a media deleted while its copy is made leaves no copy behind.
func TestRenditionOfDeletedMedia(t *testing.T) {
	s := newStudio(t)
	id := s.upload(t, s.artist, portfolio.KindPost, "image/jpeg", photo(t, 900, 900))
	s.work(t, 1)
	s.askForRenditions(t, id)
	key := media.RenditionKey(s.a.ID, id)
	data := photo(t, 40, 40) // what an attempt that was cut short stored
	if err := s.store.Put(context.Background(), key, bytes.NewReader(data), int64(len(data)), "image/jpeg"); err != nil {
		t.Fatal(err)
	}
	s.asSystem(t, s.a.ID, `DELETE FROM media WHERE id = $1`, id)
	s.work(t, 1)
	if s.stored(t, key) {
		t.Error("the copy of a deleted media is still in the store")
	}
}
