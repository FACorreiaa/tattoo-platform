package intake_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
)

const guestEmail = "guest@alpha.test"

// announcedGuest is activeGuest with their visit on the public page, and their id.
func (s site) announcedGuest(t *testing.T) (session string, id uuid.UUID) {
	t.Helper()
	session = s.activeGuest(t)
	s.spots(t, `announce = true`)
	return session, s.userID(t, guestEmail)
}

// spots changes every guest spot of alpha.
func (s site) spots(t *testing.T, set string) {
	t.Helper()
	ctx := context.Background()
	tx, err := s.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, s.a.ID.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "UPDATE guest_spots SET "+set); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

// A lead can be for a guest whose visit the studio announces, and for nobody else.
func TestSubmitForGuest(t *testing.T) {
	s := newSite(t)
	_, guest := s.announcedGuest(t)
	guests := func() []api.IntakeGuest {
		t.Helper()
		return ok[api.PublicIntake](t, s.call(t, http.MethodGet, "/public/studios/alpha/intake", "", nil)).Guests
	}
	if got := guests(); len(got) != 1 || got[0] != (api.IntakeGuest{Id: guest, Name: "Guest"}) {
		t.Errorf("the form can be for %+v, want the guest", got)
	}
	s.send201(t, s.session(t), "", with("artistId", guest))
	if got := s.text(t, `SELECT artist_user_id::text FROM intakes`); got != guest.String() {
		t.Fatalf("the lead is for %q, want the guest", got)
	}
	if got := s.text(t, `SELECT count(*)::text FROM client_artists`); got != "0" {
		t.Errorf("%s clients were given to a guest for a contact someone typed", got)
	}
	s.send201(t, s.session(t), "", with())
	if got := s.text(t, `SELECT count(*)::text FROM intakes WHERE artist_user_id IS NULL`); got != "1" {
		t.Errorf("%s leads are for the studio, want the one with no artist", got)
	}

	refused := func(name string, artist uuid.UUID) {
		t.Helper()
		rec := s.submit(t, "alpha", s.session(t), "", address(), with("artistId", artist))
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"invalid_artist"`) {
			t.Errorf("%s: %d %s, want 422 invalid_artist", name, rec.Code, rec.Body)
		}
	}
	refused("an id nobody has", uuid.New())
	refused("an artist of the studio", s.userID(t, "artist@alpha.test"))
	for _, c := range []struct{ name, change string }{
		{"a visit that is not announced", `announce = false`},
		{"an invitation", `status = 'invited'`},
		{"a cancelled visit", `status = 'cancelled', cancelled_at = now()`},
		{"a visit that is over", `starts_on = current_date - 9, ends_on = current_date - 3`},
	} {
		s.spots(t, `announce = true, status = 'confirmed', cancelled_at = NULL,
			starts_on = current_date - 1, ends_on = current_date + 1`)
		s.spots(t, c.change)
		refused(c.name, guest)
		if got := guests(); got == nil || len(got) != 0 {
			t.Errorf("%s: the form can be for %+v, want an empty list", c.name, got)
		}
	}
	if got := s.text(t, `SELECT count(*)::text FROM intakes`); got != "2" {
		t.Errorf("%s leads, want the two that were taken", got)
	}
}

// A guest has an inbox of the leads that are for them, and answers them.
func TestGuestLeads(t *testing.T) {
	s := newSite(t)
	session := s.activeGuest(t)
	guest := s.userID(t, guestEmail)
	mine := s.seedLead(t, sqlc.CreateIntakeParams{ArtistUserID: &guest})
	other := s.seedLead(t, sqlc.CreateIntakeParams{})

	l := ok[api.IntakeList](t, s.call(t, http.MethodGet, "/intakes", session, nil))
	if len(l.Items) != 1 || l.Items[0].Id != mine || l.Counts.New != 1 {
		t.Errorf("the guest's inbox %+v, want their lead alone", l)
	}
	path := "/intakes/" + mine.String()
	if in := ok[api.Intake](t, s.call(t, http.MethodGet, path, session, nil)); in.Id != mine || in.Phone == nil && in.Instagram == nil {
		t.Errorf("the guest's lead %+v, want it with the contact", in)
	}
	if in := ok[api.Intake](t, s.call(t, http.MethodPost, path+"/status", session, body{"status": "replied"})); in.Status != "replied" {
		t.Errorf("status %q, want replied", in.Status)
	}
	wantError(t, s.call(t, http.MethodGet, "/intakes/"+other.String(), session, nil), http.StatusNotFound, "intake_not_found")

	// Staff see all of them, and which is whose.
	staff := s.list(t, "")
	names := map[uuid.UUID]*string{}
	for _, it := range staff.Items {
		names[it.Id] = it.ArtistName
	}
	if len(names) != 2 || names[mine] == nil || *names[mine] != "Guest" || names[other] != nil {
		t.Errorf("artists by lead %v, want Guest on theirs alone", names)
	}
	if in := s.intake(t, mine); in.ArtistName == nil || *in.ArtistName != "Guest" {
		t.Errorf("artist %v, want Guest", in.ArtistName)
	}
	if in := s.intake(t, other); in.ArtistName != nil {
		t.Errorf("artist %q on a lead for the studio", *in.ArtistName)
	}

	// Once the visit gives no access, there is no inbox and no lead.
	s.spots(t, `status = 'cancelled', cancelled_at = now()`)
	wantError(t, s.call(t, http.MethodGet, "/intakes", session, nil), http.StatusForbidden, "guest_spot_inactive")
	wantError(t, s.call(t, http.MethodGet, path, session, nil), http.StatusNotFound, "intake_not_found")
	wantError(t, s.call(t, http.MethodPost, path+"/status", session, body{"status": "booked"}), http.StatusNotFound, "intake_not_found")
	if got := s.text(t, `SELECT status FROM intakes WHERE id = $1`, mine); got != "replied" {
		t.Errorf("status %q after a guest with no access asked, want replied", got)
	}
}

// A client who asks for a guest through their personal link is that guest's client from then on.
// One whose contact someone types is not: the guest would learn that the studio knows it.
func TestGuestKnownClientLead(t *testing.T) {
	s := newSite(t)
	session, guest := s.announcedGuest(t)
	clientID, cookie := s.client(t, "Maria Sobrenome", false)
	assigned := func() string {
		return s.text(t, `SELECT count(*)::text FROM client_artists WHERE client_id = $1 AND user_id = $2`, clientID, guest)
	}

	s.send201(t, s.session(t), cookie, with("asKnownClient", true))
	if got := assigned(); got != "0" {
		t.Fatal("a lead for the studio gave the guest its client")
	}
	for range 2 { // again changes nothing
		s.send201(t, s.session(t), cookie, with("asKnownClient", true, "artistId", guest))
		if got := assigned(); got != "1" {
			t.Fatalf("%s assignments of the client to the guest, want 1", got)
		}
	}
	l := ok[api.IntakeList](t, s.call(t, http.MethodGet, "/intakes", session, nil))
	if len(l.Items) != 2 || l.Items[0].Name != "Maria Sobrenome" {
		t.Errorf("the guest's inbox %+v, want two leads of Maria", l)
	}
}

// The images of a guest's lead are theirs to see.
func TestGuestIntakeMedia(t *testing.T) {
	s := newSite(t)
	session, guest := s.announcedGuest(t)
	raw := s.session(t)
	ref := s.send(t, raw, "reference", "image/jpeg", photo(t, 1000, 800))
	s.send201(t, raw, "", with("referenceMediaIds", []uuid.UUID{ref}, "artistId", guest))
	s.work(t, 2) // the image's variants and the new-lead mail

	in := ok[api.Intake](t, s.call(t, http.MethodGet, "/intakes/"+s.lead(t).ID.String(), session, nil))
	if len(in.References) != 1 || len(in.References[0].Sources) == 0 {
		t.Fatalf("references %+v, want the one image", in.References)
	}
	file := strings.TrimPrefix(in.References[0].Sources[0].Url, "/api")
	if rec := s.call(t, http.MethodGet, file, session, nil); rec.Code != http.StatusOK {
		t.Errorf("the image for its guest: %d %s", rec.Code, rec.Body)
	}
	s.spots(t, `status = 'cancelled', cancelled_at = now()`)
	wantError(t, s.call(t, http.MethodGet, file, session, nil), http.StatusNotFound, "media_not_found")
}
