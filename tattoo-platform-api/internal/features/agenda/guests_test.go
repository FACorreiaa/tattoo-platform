package agenda_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
	"tt-platform-api/internal/features/vip"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
)

// spot gives alpha's guest, called Gui, a spot from day first to day last of January 2027, the month
// of the tests' clock. It gives no access: that goes by the real clock, and is guestIsHere's.
func (s site) spot(t *testing.T, status string, announce bool, first, last int) {
	t.Helper()
	s.hold(t, `INSERT INTO guest_spots (tenant_id, user_id, guest_name, starts_on, ends_on, status, announce, cancelled_at)
		VALUES ($1, $2, 'Gui', make_date(2027, 1, $3), make_date(2027, 1, $4), $5, $6, CASE WHEN $5 = 'cancelled' THEN now() END)`,
		s.a.ID, s.guest.id, first, last, status, announce)()
}

// guestIsHere gives alpha's guest access, by the real clock.
func (s site) guestIsHere(t *testing.T) {
	t.Helper()
	s.hold(t, `INSERT INTO guest_spots (tenant_id, user_id, guest_name, starts_on, ends_on, status)
		VALUES ($1, $2, 'Gui', CURRENT_DATE - 1, CURRENT_DATE + 1, 'confirmed')`, s.a.ID, s.guest.id)()
}

// guestIsGone takes every access away.
func (s site) guestIsGone(t *testing.T) {
	t.Helper()
	s.hold(t, `UPDATE guest_spots SET status = 'cancelled', cancelled_at = now()`)()
}

// guestBooking is openBooking with a guest who is here, announced from the 14th to the 24th, and has
// hours every day.
func (s site) guestBooking(t *testing.T) uuid.UUID {
	t.Helper()
	flash := s.openBooking(t)
	s.guestIsHere(t)
	s.spot(t, "confirmed", true, 14, 24)
	want[artistBody](t, s.call(t, s.owner, http.MethodPut, artistPath(s.guest), artistInput("Gui Ink", everyDay()...)), http.StatusOK)
	return flash
}

// asGuest is a call of alpha's guest about a session.
func (s site) asGuest(t *testing.T, id uuid.UUID, action string, body any) api.Appointment {
	t.Helper()
	if action == "" {
		return want[api.Appointment](t, s.call(t, s.guest, http.MethodGet, appointments+"/"+id.String(), nil), http.StatusOK)
	}
	rec := s.call(t, s.guest, http.MethodPost, appointments+"/"+id.String()+"/"+action, body)
	if action == "move" {
		return want[api.AppointmentSaved](t, rec, http.StatusOK).Appointment
	}
	return want[api.Appointment](t, rec, http.StatusOK)
}

func (s site) assigned(t *testing.T) string {
	t.Helper()
	return s.text(t, `SELECT count(*)::text FROM client_artists WHERE user_id = $1`, s.guest.id)
}

// The owner keeps the hours of a guest who is invited or here, and of nobody else who is no artist.
func TestGuestHours(t *testing.T) {
	s := newSite(t)
	put := func(m member) (int, string) {
		rec := s.call(t, m, http.MethodPut, artistPath(s.guest), artistInput("Gui Ink", everyDay()...))
		return rec.Code, rec.Body.String()
	}
	listed := func() *api.AgendaArtist {
		got := want[struct{ Items []api.AgendaArtist }](t, s.call(t, s.owner, http.MethodGet, "/agenda/artists", nil), http.StatusOK)
		for i := range got.Items {
			if got.Items[i].UserId == s.guest.id {
				return &got.Items[i]
			}
		}
		return nil
	}
	if code, body := put(s.owner); code != http.StatusNotFound || listed() != nil {
		t.Fatalf("a guest with no spot: %d %s", code, body)
	}
	s.spot(t, "cancelled", true, 14, 16)
	s.spot(t, "confirmed", true, 1, 3) // the access ends with the 10th
	if code, body := put(s.owner); code != http.StatusNotFound || listed() != nil {
		t.Fatalf("a guest who has left: %d %s", code, body)
	}

	s.spot(t, "invited", false, 14, 16)
	if a := listed(); a == nil || a.GuestName == nil || *a.GuestName != "Gui" || a.DisplayName != nil {
		t.Fatalf("the invited guest is listed as %+v, want Gui with no public name", a)
	}
	if code, body := put(s.artist); code != http.StatusForbidden || !strings.Contains(body, "owner_only") {
		t.Errorf("another artist: %d %s", code, body)
	}
	if code, body := put(s.owner); code != http.StatusOK {
		t.Fatalf("the owner: %d %s", code, body)
	}
	if a := listed(); a == nil || a.DisplayName == nil || *a.DisplayName != "Gui Ink" || len(a.Rules) != 7 {
		t.Errorf("saved as %+v", a)
	}
	s.guestIsHere(t)
	if code, body := put(s.guest); code != http.StatusForbidden || !strings.Contains(body, "forbidden_for_guest") {
		t.Errorf("the guest themselves: %d %s", code, body)
	}
}

// A guest can be booked on the days the studio announces them for, and on no other.
func TestGuestSlotsOnlyInSpot(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	s.spot(t, "confirmed", true, 14, 16)
	s.spot(t, "confirmed", true, 20, 20)
	s.spot(t, "confirmed", false, 18, 18)
	s.spot(t, "invited", true, 22, 22)
	want[artistBody](t, s.call(t, s.owner, http.MethodPut, artistPath(s.guest), artistInput("Gui Ink", everyDay()...)), http.StatusOK)

	got := want[slotsBody](t, s.visit(t, slotsPath(flash, s.guest.id, "2027-01-12", 20)), http.StatusOK)
	expected := slices.Concat(day(14, 9, 17), day(15, 9, 17), day(16, 9, 17), day(20, 9, 17))
	if starts := utc(got.Slots); !slices.Equal(starts, expected) {
		t.Errorf("free times %q, want %q", starts, expected)
	}
	offer := want[api.PublicBooking](t, s.visit(t, "/public/studios/alpha/booking"), http.StatusOK)
	i := slices.IndexFunc(offer.Artists, func(a api.PublicArtist) bool { return a.Id == s.guest.id })
	if i < 0 {
		t.Fatalf("the offer %+v has no guest", offer.Artists)
	}
	if a := offer.Artists[i]; a.DisplayName != "Gui Ink" || a.From == nil || a.From.String() != "2027-01-14" || a.To == nil || a.To.String() != "2027-01-20" {
		t.Errorf("the guest is offered as %+v, want Gui Ink from the 14th to the 20th", a)
	}
	if a := offer.Artists[1-i]; a.Id != s.artist.id || a.From != nil || a.To != nil {
		t.Errorf("the artist is offered as %+v, want no days", a)
	}

	// Asking for a time outside is refused as a taken one, whatever the page showed.
	ask := func(at time.Time) map[string]any { return s.asked(flash, at, map[string]any{"artistId": s.guest.id}) }
	wantError(t, s.ask(t, "", ask(on(17, 10))), http.StatusConflict, "slot_taken")
	s.booked(t, "", ask(on(16, 17)))
}

// A guest is on offer only once a visitor can book one of their days: past the notice, within the
// horizon, and one they work on. The days they are offered with are the first and last of those.
func TestGuestOfferedOnlyWhenBookable(t *testing.T) {
	s := newSite(t)
	s.openBooking(t)
	s.spot(t, "confirmed", true, 12, 24)
	monday := []rule{{1, 540, 1080}}
	for _, c := range []struct {
		name            string
		notice, horizon int
		hours           []rule
		from, to        string
	}{
		{"past the notice", 72, 60, everyDay(), "2027-01-15", "2027-01-24"},
		{"within the horizon", 24, 7, everyDay(), "2027-01-13", "2027-01-19"},
		{"on the day they work", 24, 60, monday, "2027-01-18", "2027-01-18"},
		{"all within the notice", 336, 60, everyDay(), "", ""},
		{"on the one Tuesday left", 24, 7, []rule{{2, 540, 600}}, "2027-01-19", "2027-01-19"},
	} {
		s.settings(t, true, c.notice, c.horizon)
		want[artistBody](t, s.call(t, s.owner, http.MethodPut, artistPath(s.guest), artistInput("Gui Ink", c.hours...)), http.StatusOK)
		offer := want[api.PublicBooking](t, s.visit(t, "/public/studios/alpha/booking"), http.StatusOK)
		i := slices.IndexFunc(offer.Artists, func(a api.PublicArtist) bool { return a.Id == s.guest.id })
		if c.from == "" {
			if i >= 0 {
				t.Errorf("%s: offered as %+v, want no guest", c.name, offer.Artists[i])
			}
			continue
		}
		if i < 0 {
			t.Errorf("%s: no guest on offer", c.name)
			continue
		}
		if a := offer.Artists[i]; a.From.String() != c.from || a.To.String() != c.to {
			t.Errorf("%s: from %s to %s, want %s to %s", c.name, a.From, a.To, c.from, c.to)
		}
	}
}

// A guest's days are the studio's, wherever it is: in Auckland, 13 hours ahead, the first and the last
// hour of a visit fall on another day in UTC.
func TestGuestDaysFarFromUTC(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	s.hold(t, `UPDATE tenants SET time_zone = 'Pacific/Auckland' WHERE id = $1`, s.a.ID)()
	s.spot(t, "confirmed", true, 16, 17)
	var hours []rule
	for weekday := 1; weekday <= 7; weekday++ {
		hours = append(hours, rule{weekday, 0, 60}, rule{weekday, 1380, 1440})
	}
	want[artistBody](t, s.call(t, s.owner, http.MethodPut, artistPath(s.guest), artistInput("Gui Ink", hours...)), http.StatusOK)

	got := want[slotsBody](t, s.visit(t, slotsPath(flash, s.guest.id, "2027-01-14", 7)), http.StatusOK)
	// 00:00 and 23:00 of the 16th, then of the 17th.
	if starts, expected := utc(got.Slots), []string{"01-15 11:00", "01-16 10:00", "01-16 11:00", "01-17 10:00"}; !slices.Equal(starts, expected) {
		t.Errorf("free times %q, want %q", starts, expected)
	}
	offer := want[api.PublicBooking](t, s.visit(t, "/public/studios/alpha/booking"), http.StatusOK)
	i := slices.IndexFunc(offer.Artists, func(a api.PublicArtist) bool { return a.Id == s.guest.id })
	if i < 0 || offer.Artists[i].From.String() != "2027-01-16" || offer.Artists[i].To.String() != "2027-01-17" {
		t.Errorf("offered %+v, want the guest from the 16th to the 17th", offer.Artists)
	}
}

// A visit is over or called off, and its sessions stay: staff give them another time, or another artist.
func TestStaffMoveSessionOfGoneGuest(t *testing.T) {
	s := newSite(t)
	s.guestBooking(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Name: "Ana"})
	id := s.seed(t, s.guest, client, "confirmed", on(15, 10))
	s.guestIsGone(t)

	path := appointments + "/" + id.String() + "/move"
	to := map[string]any{"startsAt": on(15, 14), "durationMinutes": 60}
	if got := want[api.AppointmentSaved](t, s.call(t, s.owner, http.MethodPost, path, to), http.StatusOK).Appointment; !got.StartsAt.Equal(on(15, 14)) || got.ArtistId != s.guest.id {
		t.Errorf("moved to %+v, want 14:00 with the guest", got)
	}
	to["artistId"] = s.artist.id
	if got := want[api.AppointmentSaved](t, s.call(t, s.owner, http.MethodPost, path, to), http.StatusOK).Appointment; got.ArtistId != s.artist.id {
		t.Errorf("given to %s, want the studio's artist", got.ArtistId)
	}
	to["artistId"] = s.guest.id
	wantError(t, s.call(t, s.owner, http.MethodPost, path, to), http.StatusNotFound, "artist_not_found")
}

// From when a visit is cancelled, or no longer announced, nobody can ask for it.
func TestCancelledSpotStopsSlots(t *testing.T) {
	for _, change := range []string{`status = 'cancelled', cancelled_at = now()`, `announce = false`} {
		s := newSite(t)
		flash := s.guestBooking(t)
		body := s.asked(flash, on(16, 10), map[string]any{"artistId": s.guest.id})
		if got := want[slotsBody](t, s.visit(t, slotsPath(flash, s.guest.id, "2027-01-16", 1)), http.StatusOK); len(got.Slots) == 0 {
			t.Fatal("no free times to begin with")
		}
		s.hold(t, `UPDATE guest_spots SET `+change+` WHERE announce`)()
		wantError(t, s.visit(t, slotsPath(flash, s.guest.id, "2027-01-16", 1)), http.StatusNotFound, "booking_closed")
		wantError(t, s.ask(t, "", body), http.StatusNotFound, "booking_closed")
		if offer := s.offer(t); len(offer.Artists) != 1 {
			t.Errorf("%s: offered %+v, want the studio's artist alone", change, offer.Artists)
		}
	}
}

// A guest has an agenda of their own sessions. Of the others' it says when, and by whom.
func TestGuestAgenda(t *testing.T) {
	s := newSite(t)
	s.guestBooking(t)
	hidden := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Name: "Ana Segredo"})
	mine := s.seed(t, s.guest, hidden, "confirmed", on(15, 10))
	request := s.seed(t, s.guest, hidden, "requested", on(15, 14))
	over := s.seed(t, s.guest, hidden, "confirmed", on(11, 10))
	s.seed(t, s.artist, hidden, "confirmed", on(15, 9))
	s.seed(t, s.other, hidden, "requested", on(16, 9)) // no public name
	s.seed(t, s.artist, hidden, "cancelled", on(16, 12))
	s.stale(t, s.artist, on(16, 15), testNow.Add(-time.Minute))
	s.hold(t, `INSERT INTO busy_blocks (tenant_id, artist_user_id, starts_at, ends_at, source, note)
		VALUES ($1, $2, $4, $5, 'manual', 'Segredo do Rui'), ($1, $3, $4, $5, 'manual', 'mine')`,
		s.a.ID, s.artist.id, s.guest.id, on(17, 9), on(17, 12))()

	path := "/agenda?from=2027-01-14T00:00:00Z&to=2027-01-21T00:00:00Z"
	rec := s.call(t, s.guest, http.MethodGet, path, nil)
	got := want[api.Agenda](t, rec, http.StatusOK)
	ids := func(list []api.Appointment) []uuid.UUID {
		out := []uuid.UUID{}
		for i := range list {
			out = append(out, list[i].Id)
		}
		return out
	}
	if a := ids(got.Appointments); !slices.Equal(a, []uuid.UUID{mine, request}) {
		t.Errorf("sessions %v, want the guest's two", a)
	}
	if a := ids(got.Requests); !slices.Equal(a, []uuid.UUID{request}) {
		t.Errorf("requests %v, want the guest's", a)
	}
	if a := ids(got.NeedsOutcome); !slices.Equal(a, []uuid.UUID{over}) {
		t.Errorf("without outcome %v, want the guest's", a)
	}
	if len(got.Busy) != 1 || got.Busy[0].ArtistId != s.guest.id {
		t.Errorf("time off %+v, want the guest's own", got.Busy)
	}
	if len(got.Artists) != 1 || got.Artists[0].UserId != s.guest.id || got.BookingPauseReason != nil || got.RemindersToSend != 0 {
		t.Errorf("agenda %+v, want the guest as the one artist", got)
	}
	if got.Occupied == nil || len(*got.Occupied) != 2 {
		t.Fatalf("occupied %+v, want the two sessions the others have", got.Occupied)
	}
	one, two := (*got.Occupied)[0], (*got.Occupied)[1]
	if one.ArtistName == nil || *one.ArtistName != "Rui" || !one.StartsAt.Equal(on(15, 9)) || !one.EndsAt.Equal(on(15, 10)) {
		t.Errorf("occupied first %+v, want Rui from 9 to 10", one)
	}
	if two.ArtistName != nil || !two.StartsAt.Equal(on(16, 9)) {
		t.Errorf("occupied then %+v, want someone with no public name", two)
	}
	for _, secret := range []string{"a-owner@", "b-artist@", "c-other@", s.artist.id.String(), s.other.id.String(), "Segredo do Rui"} {
		if strings.Contains(rec.Body.String(), secret) {
			t.Errorf("the guest's agenda has %q in it", secret)
		}
	}
	wantError(t, s.call(t, s.guest, http.MethodGet, path+"&artistId="+s.artist.id.String(), nil), http.StatusNotFound, "artist_not_found")

	// Staff get no such list.
	if staff := want[api.Agenda](t, s.call(t, s.assistant, http.MethodGet, path, nil), http.StatusOK); staff.Occupied != nil || len(staff.Appointments) < 4 {
		t.Errorf("staff get occupied %+v and %d sessions", staff.Occupied, len(staff.Appointments))
	}
	s.guestIsGone(t)
	wantError(t, s.call(t, s.guest, http.MethodGet, path, nil), http.StatusForbidden, "guest_spot_inactive")
}

// What a guest sees of a session staff booked for a client who is not theirs: the name, so that they
// know who comes, and nothing that opens the client or was written for staff.
func TestGuestSession(t *testing.T) {
	s := newSite(t)
	s.guestBooking(t)
	phone, email := "+351912345678", "ana@example.pt"
	hidden := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Name: "Ana Segredo", PhoneE164: &phone, Email: &email})
	id := s.seed(t, s.guest, hidden, "confirmed", on(15, 10))
	studioLead := s.lead(t, s.a.ID, "new", sqlc.CreateIntakeParams{})
	s.hold(t, `UPDATE appointments SET internal_note = 'paga sempre tarde', intake_id = $1`, studioLead)()

	rec := s.call(t, s.guest, http.MethodGet, appointments+"/"+id.String(), nil)
	got := want[api.Appointment](t, rec, http.StatusOK)
	if got.Client != nil || got.Contact == nil || got.Contact.Name != "Ana Segredo" || got.ContactByHand || got.WhatsappUrl != nil {
		t.Errorf("the session %+v, want the name alone", got)
	}
	for _, secret := range []string{hidden.String(), "912345678", email, "paga sempre", studioLead.String()} {
		if strings.Contains(rec.Body.String(), secret) {
			t.Errorf("the guest is told %q", secret)
		}
	}
	staff := want[api.Appointment](t, s.call(t, s.assistant, http.MethodGet, appointments+"/"+id.String(), nil), http.StatusOK)
	if staff.Client == nil || staff.Contact != nil || staff.InternalNote == nil || staff.IntakeId == nil {
		t.Errorf("staff get %+v, want all of it", staff)
	}

	// Once the client is assigned to them they get the client, and a lead that is for them is linked.
	s.hold(t, `INSERT INTO client_artists (tenant_id, client_id, user_id) VALUES ($1, $2, $3)`, s.a.ID, hidden, s.guest.id)()
	s.hold(t, `UPDATE intakes SET artist_user_id = $1`, s.guest.id)()
	if got := s.asGuest(t, id, "", nil); got.Client == nil || got.Client.Id != hidden || got.Contact != nil || got.WhatsappUrl == nil || got.IntakeId == nil {
		t.Errorf("the session of their client %+v", got)
	}

	theirs := s.seed(t, s.artist, hidden, "confirmed", on(15, 12))
	path := appointments + "/" + theirs.String()
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, path, nil},
		{http.MethodGet, path + "/form", nil},
		{http.MethodPost, path + "/confirm", nil},
		{http.MethodPost, path + "/decline", nil},
		{http.MethodPost, path + "/cancel", nil},
		{http.MethodPost, path + "/move", map[string]any{"startsAt": on(16, 12), "durationMinutes": 60}},
		{http.MethodPost, path + "/outcome", map[string]any{"outcome": "completed"}},
	} {
		wantError(t, s.call(t, s.guest, c.method, c.path, c.body), http.StatusNotFound, "appointment_not_found")
	}
}

// A guest's yes to someone the studio knows already: the session is that client's, and neither the
// answer nor anything later tells the guest that there was one.
func TestGuestConfirmMatchedClient(t *testing.T) {
	s := newSite(t)
	flash := s.guestBooking(t)
	email := "ana@example.pt"
	hidden := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Name: "Ana Segredo", Email: &email})
	_, row := s.booked(t, "", s.asked(flash, on(16, 10), map[string]any{"artistId": s.guest.id, "name": "Rosa", "email": email}))
	s.worked(t, 2)

	rec := s.call(t, s.guest, http.MethodPost, appointments+"/"+row.ID.String()+"/confirm", nil)
	got := want[api.BookingConfirmed](t, rec, http.StatusOK)
	if got.Client != nil || got.Appointment.Client != nil || got.Appointment.Status != "confirmed" || got.Appointment.Contact == nil || got.Appointment.Contact.Name != "Rosa" {
		t.Errorf("the answer %+v, want the contact alone", got)
	}
	if after := s.row(t, row.ID); after.ClientID == nil || *after.ClientID != hidden {
		t.Errorf("the session is of client %v, want the one with that email", after.ClientID)
	}
	if n := s.assigned(t); n != "0" {
		t.Errorf("%s clients were given to the guest", n)
	}
	wantMails(t, s.worked(t, 1), "appointment_confirmed to "+email)
	for _, body := range []string{rec.Body.String(), s.call(t, s.guest, http.MethodGet, appointments+"/"+row.ID.String(), nil).Body.String()} {
		if strings.Contains(body, "Segredo") || strings.Contains(body, hidden.String()) {
			t.Errorf("the guest is told of the client: %s", body)
		}
	}

	wantError(t, s.call(t, s.guest, http.MethodPost, appointments+"/"+row.ID.String()+"/confirm", nil), http.StatusConflict, "invalid_transition")
}

// A guest's yes to someone new makes them a client, the guest's too. The answer looks as for a client
// the studio knew.
func TestGuestConfirmNewClient(t *testing.T) {
	s := newSite(t)
	flash := s.guestBooking(t)
	_, row := s.booked(t, "", s.asked(flash, on(16, 10), map[string]any{"artistId": s.guest.id, "name": "Rosa", "email": "rosa@example.pt"}))
	got := want[api.BookingConfirmed](t, s.call(t, s.guest, http.MethodPost, appointments+"/"+row.ID.String()+"/confirm", nil), http.StatusOK)
	if got.Client != nil || got.Appointment.Client != nil || got.Appointment.Contact == nil {
		t.Errorf("the answer %+v, want the contact alone", got)
	}
	if name := s.text(t, `SELECT c.name FROM clients c JOIN client_artists a ON a.client_id = c.id WHERE a.user_id = $1`, s.guest.id); name != "Rosa" {
		t.Errorf("the guest's client is %q", name)
	}
	if s.row(t, row.ID).ClientID == nil {
		t.Error("the session has no client")
	}

	// Staff say yes to a guest's request as to any other, and are told whose it is.
	_, row = s.booked(t, "", s.asked(flash, on(17, 10), map[string]any{"artistId": s.guest.id}))
	if got := s.confirm(t, row.ID); got.Client == nil || !got.Client.Created {
		t.Errorf("staff are answered %+v", got.Client)
	}
}

// A client who asks for the guest through their personal link is the guest's client from then on.
func TestGuestBookedByKnownClient(t *testing.T) {
	s := newSite(t)
	flash := s.guestBooking(t)
	known := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Name: "Ana Segredo"})
	raw, err := s.visitors.MintLink(context.Background(), rls.System(s.a.ID), known)
	if err != nil {
		t.Fatal(err)
	}
	s.booked(t, raw, s.asked(flash, on(15, 10), map[string]any{"asKnownClient": true}))
	if n := s.assigned(t); n != "0" {
		t.Fatal("a request for the studio's artist gave the guest its client")
	}
	_, row := s.booked(t, raw, s.asked(flash, on(16, 10), map[string]any{"asKnownClient": true, "artistId": s.guest.id}))
	if n := s.assigned(t); n != "1" {
		t.Fatalf("%s clients are the guest's, want Ana", n)
	}
	if got := s.asGuest(t, row.ID, "", nil); got.Client == nil || got.Client.Id != known {
		t.Errorf("the request %+v, want it with its client", got)
	}
}

// A guest moves, declines and calls off their own sessions, also of a client they do not see. The
// client is told, the artist's calendar too, and the session stays the guest's.
func TestGuestMovesMatchedClient(t *testing.T) {
	s := newSite(t)
	calendar := &syncs{}
	runner, clock := jobstest.Runner(t, s.d.Runtime), func() time.Time { return testNow }
	svc := agenda.NewService(runner, clock, vip.NewService(runner, clock), nil, s.visitors, calendar, mailer.NewOutbox(), agenda.Config{PublicBaseURL: "http://app.test"})
	s.guestBooking(t)
	email := "ana@example.pt"
	hidden := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Name: "Ana Segredo", Email: &email})
	id := s.seed(t, s.guest, hidden, "confirmed", on(15, 10))

	got := s.asGuest(t, id, "move", map[string]any{"startsAt": on(16, 11), "durationMinutes": 90, "artistId": s.guest.id})
	if !got.StartsAt.Equal(on(16, 11)) || got.Client != nil || got.Contact == nil || got.Contact.Name != "Ana Segredo" {
		t.Errorf("moved to %+v", got)
	}
	wantMails(t, s.worked(t, 1), "appointment_moved to "+email)
	if after := s.row(t, id); after.ClientID == nil || *after.ClientID != hidden || after.ArtistUserID != s.guest.id {
		t.Errorf("the session is now %+v", after)
	}
	for _, artist := range []uuid.UUID{s.artist.id, uuid.New()} {
		wantError(t, s.call(t, s.guest, http.MethodPost, appointments+"/"+id.String()+"/move",
			map[string]any{"startsAt": on(17, 11), "durationMinutes": 60, "artistId": artist}), http.StatusNotFound, "artist_not_found")
	}
	s.seed(t, s.guest, hidden, "confirmed", on(18, 10))
	wantError(t, s.call(t, s.guest, http.MethodPost, appointments+"/"+id.String()+"/move",
		map[string]any{"startsAt": on(18, 10), "durationMinutes": 60}), http.StatusConflict, "slot_taken")

	guest := s.guest.as("guest")
	guest.GuestActive = true
	if _, err := svc.MoveAppointment(context.Background(), guest, id, agenda.MoveInput{StartsAt: on(17, 11), DurationMinutes: 60, Quiet: true}); err != nil {
		t.Fatal(err)
	}
	if len(calendar.got) != 1 || calendar.got[0] != id {
		t.Errorf("the calendar was told of %v, want the moved session", calendar.got)
	}

	if got := s.asGuest(t, id, "cancel", nil); got.Status != "cancelled" {
		t.Errorf("status %q after calling it off", got.Status)
	}
	wantMails(t, s.worked(t, 1), "appointment_cancelled_by_studio to "+email)
	request := s.seed(t, s.guest, hidden, "requested", on(19, 10))
	if got := s.asGuest(t, request, "decline", map[string]any{"message": "Não consigo."}); got.Status != "declined" {
		t.Errorf("status %q after saying no", got.Status)
	}
	wantMails(t, s.worked(t, 1), "appointment_declined to "+email)
}

// A guest says how their session ended. What it was worth goes to the ledger of a client they never see.
func TestGuestOutcome(t *testing.T) {
	s := newSite(t)
	s.guestBooking(t)
	hidden := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Name: "Ana Segredo"})
	id := s.seed(t, s.guest, hidden, "confirmed", on(11, 10))
	kept := func() string {
		return s.text(t, `SELECT coalesce(sum(value_cents), 0)::text FROM client_events e WHERE client_id = $1 AND kind = 'session'
			AND NOT EXISTS (SELECT 1 FROM client_events v WHERE v.voids_event_id = e.id)`, hidden)
	}
	if got := s.asGuest(t, id, "outcome", map[string]any{"outcome": "completed", "valueCents": 12000}); got.Status != "completed" || got.Client != nil {
		t.Errorf("completed as %+v", got)
	}
	if got := kept(); got != "12000" {
		t.Errorf("the ledger has %s cents, want 12000", got)
	}
	if got := s.asGuest(t, id, "outcome", map[string]any{"outcome": "no_show"}); got.Status != "no_show" {
		t.Errorf("corrected to %+v", got)
	}
	if got := kept(); got != "0" {
		t.Errorf("the ledger has %s cents after a no-show, want 0", got)
	}
	if n := s.assigned(t); n != "0" {
		t.Errorf("%s clients were given to the guest", n)
	}
}

// The writes that run as the studio ask the guest's own scope first. With no access there is no
// session, and nothing is written or queued.
func TestGuestWithNoAccessWritesNothing(t *testing.T) {
	s := newSite(t)
	s.guestBooking(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	request := s.seed(t, s.guest, client, "requested", on(16, 10))
	over := s.seed(t, s.guest, client, "confirmed", on(11, 10))
	form := s.seed(t, s.guest, client, "confirmed", on(17, 10))
	s.guestIsGone(t)
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, request.String() + "/confirm", nil},
		{http.MethodPost, request.String() + "/decline", nil},
		{http.MethodPost, over.String() + "/outcome", map[string]any{"outcome": "completed"}},
		{http.MethodPost, form.String() + "/cancel", nil},
		{http.MethodPost, form.String() + "/move", map[string]any{"startsAt": on(18, 10), "durationMinutes": 60}},
		{http.MethodGet, form.String(), nil},
		{http.MethodGet, form.String() + "/form", nil},
	} {
		wantError(t, s.call(t, s.guest, c.method, appointments+"/"+c.path, c.body), http.StatusNotFound, "appointment_not_found")
	}
	if a, b, c := s.row(t, request), s.row(t, over), s.row(t, form); a.Status != "requested" || b.Status != "confirmed" || c.Status != "confirmed" || a.Revision+b.Revision+c.Revision != 3 {
		t.Errorf("the sessions are %s, %s and %s", a.Status, b.Status, c.Status)
	}
	s.worked(t, 0)
}

// What stays with staff.
func TestGuestIsNotStaff(t *testing.T) {
	s := newSite(t)
	s.guestBooking(t)
	id := s.seed(t, s.guest, s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{}), "confirmed", on(15, 10))
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/agenda/artists"},
		{http.MethodGet, "/agenda/services"},
		{http.MethodPost, appointments},
		{http.MethodPatch, appointments + "/" + id.String()},
		{http.MethodPost, appointments + "/" + id.String() + "/message"},
		{http.MethodPost, "/agenda/busy-blocks"},
	} {
		wantError(t, s.call(t, s.guest, c.method, c.path, map[string]any{}), http.StatusForbidden, "forbidden_for_guest")
	}
}
