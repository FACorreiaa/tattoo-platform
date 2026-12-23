package intake_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/storage"
)

func (s site) erase(t *testing.T, id uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	return s.staff(t, http.MethodDelete, "/intakes/"+id.String(), nil)
}

// wantErased fails unless rec is a 204 and nothing is left of the lead.
func (s site) wantErased(t *testing.T, rec *httptest.ResponseRecorder, id uuid.UUID) {
	t.Helper()
	if rec.Code != http.StatusNoContent {
		t.Fatalf("%d %s; want 204", rec.Code, rec.Body)
	}
	wantError(t, s.staff(t, http.MethodGet, "/intakes/"+id.String(), nil), http.StatusNotFound, "intake_not_found")
	if n := s.text(t, `SELECT count(*)::text FROM intakes WHERE id = $1`, id); n != "0" {
		t.Errorf("%s rows of the lead are left", n)
	}
	if n := s.text(t, `SELECT count(*)::text FROM intake_assets WHERE intake_id = $1`, id); n != "0" {
		t.Errorf("%s images are left in the lead", n)
	}
}

// keysOf are the objects a media of alpha has in the store: its original, and its variants
// under every label a test picture gets.
func (s site) keysOf(t *testing.T, id uuid.UUID) []string {
	t.Helper()
	var out []string
	all := []string{media.OriginalKey(s.a.ID, id)}
	for _, ext := range []string{"jpg", "png"} {
		for _, box := range []int{32, 64, 400, 600, 800, 1600} {
			all = append(all, media.VariantKey(s.a.ID, id, box, ext))
		}
	}
	for _, key := range all {
		if s.isStored(t, key) {
			out = append(out, key)
		}
	}
	return out
}

// wantSecondDeletion fails unless one deletion waits for about an hour from now, and makes
// it due.
func (s site) wantSecondDeletion(t *testing.T) {
	t.Helper()
	var wait float64
	if err := s.d.Owner.QueryRow(context.Background(), `UPDATE river_job j SET state = 'available', scheduled_at = now()
		FROM river_job old WHERE old.id = j.id AND old.kind = 'delete_media_objects' AND old.state = 'scheduled'
		RETURNING extract(epoch FROM old.scheduled_at - now())`).Scan(&wait); err != nil {
		t.Fatal(err)
	}
	if wait < 3000 || wait > 3700 {
		t.Errorf("the second deletion is %.0f s away, want an hour", wait)
	}
}

func (s site) isStored(t *testing.T, key string) bool {
	t.Helper()
	_, err := s.store.Stat(context.Background(), key)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		t.Fatal(err)
	}
	return err == nil
}

// Erasing a lead takes its rows, its images and everything else its sender uploaded, the
// files too, and nothing of another lead.
func TestEraseIntake(t *testing.T) {
	s := newSite(t)
	raw := s.session(t)
	reference := s.send(t, raw, "reference", "image/jpeg", photo(t, 900, 600))
	swapped := s.send(t, raw, "reference", "image/jpeg", photo(t, 64, 64))
	broken := s.send(t, raw, "reference", "image/jpeg", []byte("not a picture"))
	sketch := s.send(t, raw, "croqui", "image/png", drawing(t))
	s.work(t, 4)
	croqui := body{"x": 0.5, "y": 0.5, "scale": 1, "rotation": 0, "opacity": 1, "flipped": false, "artworkMediaId": reference}
	s.send201(t, raw, "", with("referenceMediaIds", []uuid.UUID{reference, broken}, "croqui", croqui, "croquiMediaId", sketch))
	s.work(t, 1) // the owners' mail
	id := s.lead(t).ID

	otherRaw := s.session(t)
	kept := s.send(t, otherRaw, "reference", "image/jpeg", photo(t, 900, 600))
	s.work(t, 1)
	s.send201(t, otherRaw, "", with("referenceMediaIds", []uuid.UUID{kept}))
	s.work(t, 1)

	var keys []string
	for upload, want := range map[uuid.UUID]int{reference: 3, swapped: 2, broken: 1, sketch: 2} {
		got := s.keysOf(t, upload)
		if len(got) != want {
			t.Fatalf("stored before: %v, want %d objects", got, want)
		}
		keys = append(keys, got...)
	}
	keptKeys := s.keysOf(t, kept)

	s.wantErased(t, s.erase(t, id), id)
	if left := s.text(t, `SELECT count(*)::text || ' ' || coalesce(min(id::text), '') FROM media`); left != "1 "+kept.String() {
		t.Errorf("media left %q, want the other lead's only", left)
	}
	s.work(t, 1) // delete_media_objects
	for _, key := range keys {
		if s.isStored(t, key) {
			t.Errorf("%s is still stored", key)
		}
	}
	if got := s.keysOf(t, kept); len(got) != 3 || len(got) != len(keptKeys) {
		t.Errorf("the other lead's objects %v, want %v", got, keptKeys)
	}
	if n := len(s.leads(t)); n != 1 {
		t.Errorf("%d leads left, want the other one", n)
	}

	// Its sender still holds the upload URL, and sends the file once more: the second
	// deletion, an hour later, takes it.
	again := media.OriginalKey(s.a.ID, reference)
	if err := s.store.Put(context.Background(), again, bytes.NewReader([]byte("again")), 5, "image/jpeg"); err != nil {
		t.Fatal(err)
	}
	s.work(t, 0)
	s.wantSecondDeletion(t)
	s.work(t, 1)
	if s.isStored(t, again) {
		t.Errorf("%s came back and stayed", again)
	}

	// Twice is the same as never having had it.
	wantError(t, s.erase(t, id), http.StatusNotFound, "intake_not_found")
	s.work(t, 0)
}

func TestEraseIntakeAnyStatusWithoutImages(t *testing.T) {
	s := newSite(t)
	for _, status := range []string{"new", "replied", "booked", "archived"} {
		id := s.seedLead(t, sqlc.CreateIntakeParams{})
		s.move(t, id, status)
		s.wantErased(t, s.erase(t, id), id)
	}
	s.work(t, 0) // no image, no job
}

// The image is still being made: its late job makes nothing, and leaves nothing.
func TestEraseIntakeWhileProcessing(t *testing.T) {
	s := newSite(t)
	raw := s.session(t)
	reference := s.send(t, raw, "reference", "image/jpeg", photo(t, 900, 600))
	s.send201(t, raw, "", with("referenceMediaIds", []uuid.UUID{reference}))
	id := s.lead(t).ID
	// An attempt that was killed had stored one variant already.
	early := []byte("early")
	if err := s.store.Put(context.Background(), media.VariantKey(s.a.ID, reference, 400, "jpg"), bytes.NewReader(early), int64(len(early)), "image/jpeg"); err != nil {
		t.Fatal(err)
	}

	s.wantErased(t, s.erase(t, id), id)
	s.work(t, 3) // the variants, the mail and the deletion, in no set order
	if got := s.keysOf(t, reference); len(got) != 0 {
		t.Errorf("still stored: %v", got)
	}
	if n := len(s.mails(t)); n != 0 {
		t.Errorf("%d mails about an erased lead", n)
	}
}

// A lead of a client goes with the client, not by itself.
func TestEraseIntakeWithClient(t *testing.T) {
	s := newSite(t)
	raw := s.session(t)
	reference := s.send(t, raw, "reference", "image/jpeg", photo(t, 900, 600))
	s.work(t, 1)
	s.send201(t, raw, "", with("referenceMediaIds", []uuid.UUID{reference}))
	s.work(t, 1)
	id := s.lead(t).ID
	s.converted(t, id)

	wantError(t, s.erase(t, id), http.StatusConflict, "intake_has_client")
	s.work(t, 0)
	if got := s.intake(t, id); len(got.References) != 1 {
		t.Errorf("references %v, want the lead untouched", got.References)
	}
}

// Of a conversion and an erasure at once, the second sees what the first did.
func TestEraseIntakeWhileConverted(t *testing.T) {
	s := newSite(t)
	id := s.seedLead(t, sqlc.CreateIntakeParams{})
	client, _ := s.client(t, "Ana", false)
	release := s.hold(t, `UPDATE intakes SET client_id = $2 WHERE id = $1`, id, client)
	rec := later(func() *httptest.ResponseRecorder { return s.erase(t, id) })
	s.blocked(t, 1)
	release()
	wantError(t, answer(t, rec), http.StatusConflict, "intake_has_client")

	other := s.seedLead(t, sqlc.CreateIntakeParams{})
	release = s.hold(t, `DELETE FROM intakes WHERE id = $1`, other)
	rec = later(func() *httptest.ResponseRecorder { return s.convert(t, other) })
	s.blocked(t, 1)
	release()
	wantError(t, answer(t, rec), http.StatusNotFound, "intake_not_found")
	if n := s.clients(t); n != "1" {
		t.Errorf("%s clients, want none made from an erased lead", n)
	}
}

func TestEraseIntakeOtherStudio(t *testing.T) {
	s := newSite(t)
	id := s.seedLeadAt(t, s.b.ID, sqlc.CreateIntakeParams{})
	wantError(t, s.erase(t, id), http.StatusNotFound, "intake_not_found")
	wantError(t, s.erase(t, uuid.New()), http.StatusNotFound, "intake_not_found")
}
