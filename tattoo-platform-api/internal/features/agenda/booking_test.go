package agenda_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/sharing"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/contact"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/token"
	"tt-platform-api/internal/platform/webapp"
)

const bookings = "/public/studios/alpha/bookings"

var callers atomic.Int64

// address is a caller no other request of the tests came from, so that one test's requests
// never meet the rate limit.
func address() string {
	n := callers.Add(1)
	return fmt.Sprintf("203.0.%d.%d:1000", n/250, n%250+1)
}

// asked is a visitor's valid request for alpha's artist, with changes on top; nil takes a
// field away. Every call is another person.
func (s site) asked(service uuid.UUID, start time.Time, change map[string]any) map[string]any {
	in := map[string]any{
		"serviceId": service, "artistId": s.artist.id, "startsAt": start, "asKnownClient": false, "locale": "en",
		"name": "Eva Sol", "phone": fmt.Sprintf("+35192%07d", callers.Add(1)),
	}
	maps.Copy(in, change)
	maps.DeleteFunc(in, func(_ string, v any) bool { return v == nil })
	return in
}

// ask sends body from an address of its own, with the tp_c cookie unless it is empty.
func (s site) ask(t *testing.T, cookie string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	return s.postFrom(t, address(), bookings, cookie, body)
}

// postFrom is a POST by someone who is not signed in, with the tp_c cookie unless it is empty.
func (s site) postFrom(t *testing.T, remote, path, cookie string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Error(err)
		}
	}
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path, &buf)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if cookie != "" {
		r.Header.Set("Cookie", "tp_c="+cookie)
	}
	r.RemoteAddr = remote
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	return rec
}

// booked is ask for a request the studio must take, and its row.
func (s site) booked(t *testing.T, cookie string, body map[string]any) (api.BookingRequested, sqlc.Appointment) {
	t.Helper()
	got := want[api.BookingRequested](t, s.ask(t, cookie, body), http.StatusCreated)
	return got, s.row(t, s.opens(t, got.Token))
}

// opens is the session alpha's link raw is stored for.
func (s site) opens(t *testing.T, raw string) uuid.UUID {
	t.Helper()
	return uuid.MustParse(s.text(t, `SELECT coalesce((SELECT appointment_id FROM appointment_links WHERE token_hash = $1), $2)::text`,
		token.Hash(raw), uuid.Nil))
}

func (s site) look(t *testing.T, raw string) api.PublicAppointment {
	t.Helper()
	return want[api.PublicAppointment](t, s.visit(t, bookings+"/"+raw), http.StatusOK)
}

func (s site) callOff(t *testing.T, raw string) *httptest.ResponseRecorder {
	t.Helper()
	return s.postFrom(t, address(), bookings+"/"+raw+"/cancel", "", nil)
}

// clear answers every open request, so that the caps start again.
func (s site) clear(t *testing.T) {
	t.Helper()
	s.hold(t, `UPDATE appointments SET status = 'declined', expires_at = NULL WHERE status = 'requested'`)()
}

func str(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

// A request keeps what the service said at that moment, and what the visitor typed.
func TestRequestBooking(t *testing.T) {
	s := newSite(t)
	s.openBooking(t)
	change := map[string]any{"name": "Big flash", "priceCents": 8000, "priceFrom": true, "depositCents": 2000, "durationMinutes": 90, "bookableOnline": true}
	service := s.service(t, change)
	got, row := s.booked(t, "", s.asked(service, on(14, 10), map[string]any{
		"name": " Eva  Sol ", "phone": "+351 912 345 678", "email": "Eva@Example.PT", "instagram": "@Eva.Sol", "note": " Two\r\nlines ",
		"locale": "es", "website": "",
	}))
	if row.Status != "requested" || row.ArtistUserID != s.artist.id || row.ClientID != nil || row.IntakeID != nil ||
		row.ServiceID == nil || *row.ServiceID != service || row.ServiceName != "Big flash" || row.PriceCents == nil || *row.PriceCents != 8000 ||
		!row.PriceFrom || row.DepositCents != 2000 || row.DepositPaidAt != nil || !row.StartsAt.Equal(on(14, 10)) ||
		!row.EndsAt.Equal(on(14, 11).Add(30*time.Minute)) || row.ConfirmedAt != nil || !row.TimeSetAt.Equal(testNow) || row.Revision != 1 {
		t.Errorf("stored %+v", row)
	}
	if str(row.Name) != "Eva  Sol" || str(row.PhoneE164) != "+351912345678" || str(row.Email) != "eva@example.pt" || str(row.InstagramHandle) != "eva.sol" ||
		str(row.ClientNote) != "Two\nlines" || row.InternalNote != nil || str(row.Locale) != "es" {
		t.Errorf("contact %s, %s, %s, %s, note %q, internal %v, locale %s", str(row.Name), str(row.PhoneE164), str(row.Email),
			str(row.InstagramHandle), str(row.ClientNote), row.InternalNote, str(row.Locale))
	}
	if !same(row.ExpiresAt, &got.ExpiresAt) {
		t.Errorf("answered until %v, stored until %v", got.ExpiresAt, row.ExpiresAt)
	}

	// The service changes; the request does not.
	change["name"], change["priceCents"], change["depositCents"] = "Other", 9000, 0
	want[serviceBody](t, s.call(t, s.owner, http.MethodPut, "/agenda/services/"+service.String(), serviceInput(change)), http.StatusOK)
	policies := s.savePolicies(t, s.owner, nil)
	seen := s.look(t, got.Token)
	if seen.Status != "requested" || seen.ServiceName != "Big flash" || str(seen.ArtistName) != "Rui" || !seen.StartsAt.Equal(row.StartsAt) ||
		!seen.EndsAt.Equal(row.EndsAt) || seen.TimeZone != "Europe/Lisbon" || seen.DepositCents != 2000 || seen.DepositPaid || !seen.CanCancel ||
		seen.Policies == nil || seen.Policies.Version != policies.Version || seen.Policies.Deposit != policies.Deposit {
		t.Errorf("the link shows %+v", seen)
	}
	// Nothing about who it is for.
	if body := s.visit(t, bookings+"/"+got.Token).Body.String(); strings.Contains(strings.ToLower(body), "eva") || strings.Contains(body, "912345678") {
		t.Errorf("the link shows the contact: %s", body)
	}
	// Its time is gone from the free ones, and asking again does not get a second.
	if free := s.starts(t, service, "2027-01-14", 1); slices.Contains(free, "01-14 10:00") {
		t.Errorf("still free: %v", free)
	}
}

// Two visitors ask for one time at once: one gets it, the other is told, and nobody waits for
// a deadlock to be found.
func TestTwoRequestsOneSlot(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	s.align(t)
	for round := range 20 {
		start := on(14, 10).AddDate(0, 0, round)
		recs := make([]*httptest.ResponseRecorder, 2)
		send := func(i int) func() error {
			body := s.asked(flash, start, nil)
			return func() error {
				recs[i] = s.ask(t, "", body)
				return nil
			}
		}
		_, took := together(send(0), send(1))
		if recs[0].Code > recs[1].Code {
			slices.Reverse(recs)
		}
		want[api.BookingRequested](t, recs[0], http.StatusCreated)
		wantError(t, recs[1], http.StatusConflict, "slot_taken")
		if took > roundLimit {
			t.Fatalf("round %d took %v", round, took)
		}
		if n := s.text(t, `SELECT count(*)::text FROM appointments WHERE starts_at = $1`, start); n != "1" {
			t.Fatalf("round %d: %s rows, want 1", round, n)
		}
	}
	if n := s.text(t, `SELECT count(*)::text FROM appointment_links`); n != "20" {
		t.Fatalf("%s links, want one for each session", n)
	}
}

// The server gives the day's times again and takes only one of them, whatever was sent.
func TestRequestNotAnOfferedSlot(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	s.settings(t, true, 24, 7)
	// Sundays off, and an hour off on the 14th.
	want[artistBody](t, s.call(t, s.artist, http.MethodPut, artistPath(s.artist), artistInput("Rui", everyDay()[:6]...)), http.StatusOK)
	want[blockBody](t, s.call(t, s.artist, http.MethodPost, "/agenda/busy-blocks", blockInput(s.artist, on(14, 11), on(14, 12), nil)), http.StatusCreated)
	for name, start := range map[string]any{
		"10:07":                   on(14, 10).Add(7 * time.Minute),
		"a nanosecond past":       on(14, 10).Add(1),
		"a day off":               on(17, 10),
		"before the hours":        on(14, 8),
		"it would end after them": on(14, 17).Add(30 * time.Minute),
		"over time off":           on(14, 10).Add(30 * time.Minute),
		"inside the notice":       on(13, 11),
		"past the horizon":        on(20, 10),
		"in the past":             on(11, 10),
		"no start":                nil,
		"the last there could be": time.Date(9999, 12, 31, 10, 0, 0, 0, time.UTC),
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, s.ask(t, "", s.asked(flash, on(14, 10), map[string]any{"startsAt": start})), http.StatusConflict, "slot_taken")
		})
	}
	if n := s.text(t, `SELECT count(*)::text FROM appointments`); n != "0" {
		t.Fatalf("%s rows, want none", n)
	}
	// The same instant written in another zone is the same time.
	if _, row := s.booked(t, "", s.asked(flash, on(14, 10).In(time.FixedZone("", 9*3600)), nil)); !row.StartsAt.Equal(on(14, 10)) {
		t.Errorf("stored %v", row.StartsAt)
	}
	s.booked(t, "", s.asked(flash, on(13, 12), nil)) // exactly the notice
	s.booked(t, "", s.asked(flash, on(19, 17), nil)) // the last of the horizon
}

// In summer a time just after midnight in Lisbon is still the day before in UTC.
func TestRequestJustAfterMidnight(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	// The 2nd of July 2027 is a Friday, the only day with hours.
	want[artistBody](t, s.call(t, s.artist, http.MethodPut, artistPath(s.artist), artistInput("Rui", rule{5, 0, 120})), http.StatusOK)
	s.offset.Store(int64(time.Date(2027, 6, 28, 12, 0, 0, 0, time.UTC).Sub(testNow)))
	start := time.Date(2027, 7, 1, 23, 30, 0, 0, time.UTC)
	if _, row := s.booked(t, "", s.asked(flash, start, nil)); !row.StartsAt.Equal(start) {
		t.Errorf("stored %v, want %v", row.StartsAt, start)
	}
}

func TestRequestClosed(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	quote := s.service(t, map[string]any{"bookableOnline": false})
	for name, change := range map[string]map[string]any{
		"a service to ask a quote for": {"serviceId": quote},
		"an unknown service":           {"serviceId": uuid.New()},
		"no service":                   {"serviceId": nil},
		"an artist with no hours":      {"artistId": s.other.id},
		"another studio's artist":      {"artistId": s.bArtist.id},
		"no artist":                    {"artistId": nil},
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, s.ask(t, "", s.asked(flash, on(14, 10), change)), http.StatusNotFound, "booking_closed")
		})
	}
	wantError(t, s.postFrom(t, address(), "/public/studios/ghost/bookings", "", s.asked(flash, on(14, 10), nil)),
		http.StatusNotFound, "studio_not_found")
	wantError(t, s.postFrom(t, address(), "/public/studios/beta/bookings", "", s.asked(flash, on(14, 10), nil)),
		http.StatusNotFound, "booking_closed")
	s.settings(t, false, 24, 60)
	wantError(t, s.ask(t, "", s.asked(flash, on(14, 10), nil)), http.StatusNotFound, "booking_closed")
}

func TestRequestRefusesFields(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	const bad = http.StatusUnprocessableEntity
	for _, c := range []struct {
		name   string
		change map[string]any
		status int
		code   string
	}{
		{"no name", map[string]any{"name": nil}, bad, "invalid_name"},
		{"blank name", map[string]any{"name": " "}, bad, "invalid_name"},
		{"81 runes of name", map[string]any{"name": strings.Repeat("ã", 81)}, bad, "invalid_name"},
		{"two lines of name", map[string]any{"name": "Eva\nSol"}, bad, "invalid_name"},
		{"a phone with no country", map[string]any{"phone": "612345678"}, bad, "invalid_phone"},
		{"bad email", map[string]any{"email": "eva"}, bad, "invalid_email"},
		{"bad handle", map[string]any{"instagram": "a b"}, bad, "invalid_instagram"},
		{"no way to answer", map[string]any{"phone": nil, "email": " "}, bad, "contact_required"},
		{"a known client with no link and no contact", map[string]any{"asKnownClient": true, "name": nil, "phone": nil}, bad, "contact_required"},
		{"a known client with no link and no name", map[string]any{"asKnownClient": true, "name": nil}, bad, "contact_required"},
		{"a known client with no link and a name", map[string]any{"asKnownClient": true, "phone": nil}, bad, "contact_required"},
		{"501 runes of note", map[string]any{"note": strings.Repeat("ã", 501)}, bad, "invalid_note"},
		{"a control character in the note", map[string]any{"note": "a\x1bb"}, bad, "invalid_note"},
		{"no locale", map[string]any{"locale": nil}, http.StatusBadRequest, "invalid_request"},
		{"another locale", map[string]any{"locale": "fr"}, http.StatusBadRequest, "invalid_request"},
		{"a start that is no time", map[string]any{"startsAt": "noon"}, http.StatusBadRequest, "invalid_request"},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantError(t, s.ask(t, "", s.asked(flash, on(14, 10), c.change)), c.status, c.code)
		})
	}
	if rec := s.postFrom(t, address(), bookings, "", nil); rec.Code != http.StatusBadRequest {
		t.Errorf("no body: %d %s", rec.Code, rec.Body)
	}
	if n := s.text(t, `SELECT count(*)::text FROM appointments`); n != "0" {
		t.Fatalf("%s rows, want none", n)
	}
	// Any one of the three contacts is enough, and 500 runes of note.
	for i, contact := range []map[string]any{
		{"note": strings.Repeat("ã", 500)}, {"phone": nil, "email": "eva@example.pt"}, {"phone": nil, "instagram": "eva"},
	} {
		s.booked(t, "", s.asked(flash, on(14, 10+i), contact))
	}
}

// Whether the studio knows an email shows nowhere, not even in the row, until staff confirm.
func TestRequestSameAnswerForKnownEmail(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	email := "ana@example.pt"
	s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Name: "Ana", Email: &email})
	fields := func(rec *httptest.ResponseRecorder) []string {
		return slices.Sorted(maps.Keys(want[map[string]any](t, rec, http.StatusCreated)))
	}
	known := s.ask(t, "", s.asked(flash, on(14, 10), map[string]any{"phone": nil, "email": email}))
	unknown := s.ask(t, "", s.asked(flash, on(14, 12), map[string]any{"phone": nil, "email": "eva@example.pt"}))
	if a, b := fields(known), fields(unknown); !slices.Equal(a, b) || !slices.Equal(a, []string{"expiresAt", "token"}) {
		t.Errorf("known %v, unknown %v", a, b)
	}
	if n := s.text(t, `SELECT count(*)::text FROM appointments WHERE client_id IS NULL`); n != "2" {
		t.Errorf("%s rows with no client, want both", n)
	}
	// The third is refused for either, since only open requests count.
	for i, address := range []string{email, "eva@example.pt"} {
		s.booked(t, "", s.asked(flash, on(15, 10+i), map[string]any{"phone": nil, "email": address}))
		wantError(t, s.ask(t, "", s.asked(flash, on(16, 10), map[string]any{"phone": nil, "email": address})), http.StatusConflict, "too_many_open_requests")
	}
}

func TestKnownVisitorBooks(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	raw, err := s.visitors.MintLink(context.Background(), rls.System(s.a.ID), client)
	if err != nil {
		t.Fatal(err)
	}
	as := map[string]any{"asKnownClient": true, "name": "Someone", "phone": "nonsense", "email": "nonsense", "instagram": "no n"}
	got, row := s.booked(t, raw, s.asked(flash, on(14, 10), as))
	if row.ClientID == nil || *row.ClientID != client || row.Name != nil || row.PhoneE164 != nil || row.Email != nil || row.InstagramHandle != nil ||
		str(row.Locale) != "en" {
		t.Errorf("stored client %v with contact %v, %v, %v, %v", row.ClientID, row.Name, row.PhoneE164, row.Email, row.InstagramHandle)
	}
	if body := s.visit(t, bookings+"/"+got.Token).Body.String(); strings.Contains(body, "Segredo") || strings.Contains(body, client.String()) {
		t.Errorf("the link names the client: %s", body)
	}
	// They did not ask to be the client, so what they typed counts.
	if _, row := s.booked(t, raw, s.asked(flash, on(14, 12), nil)); row.ClientID != nil || str(row.Name) != "Eva Sol" {
		t.Errorf("not as the client: stored client %v and name %v", row.ClientID, row.Name)
	}
	// Two open requests of the client, whatever contact is on them.
	s.booked(t, raw, s.asked(flash, on(14, 14), as))
	wantError(t, s.ask(t, raw, s.asked(flash, on(15, 10), as)), http.StatusConflict, "too_many_open_requests")

	// A link that is no one's, or of another studio's client, is no client's here; and after it
	// is revoked, neither is theirs.
	bare := map[string]any{"asKnownClient": true, "name": nil, "phone": nil}
	unknown, _ := token.New()
	theirs, err := s.visitors.MintLink(context.Background(), rls.System(s.b.ID), s.client(t, s.b.ID, sqlc.CreateClientWithIDParams{}))
	if err != nil {
		t.Fatal(err)
	}
	for _, link := range []string{unknown, theirs} {
		wantError(t, s.ask(t, link, s.asked(flash, on(15, 10), bare)), http.StatusUnprocessableEntity, "contact_required")
	}
	if err := s.visitors.RevokeLinks(context.Background(), rls.System(s.a.ID), client); err != nil {
		t.Fatal(err)
	}
	wantError(t, s.ask(t, raw, s.asked(flash, on(15, 10), bare)), http.StatusUnprocessableEntity, "contact_required")
	if _, row := s.booked(t, raw, s.asked(flash, on(15, 10), map[string]any{"asKnownClient": true})); row.ClientID != nil || str(row.Name) != "Eva Sol" {
		t.Errorf("revoked: stored client %v and name %v, want the typed contact", row.ClientID, row.Name)
	}
}

func TestRequestExpiry(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	s.settings(t, true, 0, 60)
	for name, c := range map[string]struct{ start, expires time.Time }{
		"10 days away":    {on(22, 12), on(14, 12)},
		"50 hours away":   {on(14, 14), on(14, 12)},
		"49.5 hours away": {on(14, 13).Add(30 * time.Minute), on(14, 11).Add(30 * time.Minute)},
		"25 hours away":   {on(13, 13), on(13, 11)},
		"3 hours away":    {on(12, 15), on(12, 13)},
	} {
		got, row := s.booked(t, "", s.asked(flash, c.start, nil))
		if !got.ExpiresAt.Equal(c.expires) || !same(row.ExpiresAt, &c.expires) {
			t.Errorf("%s: until %v, stored %v; want %v", name, got.ExpiresAt, row.ExpiresAt, c.expires)
		}
		s.clear(t)
	}
}

func TestOpenRequestCaps(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	slot := 0
	next := func() time.Time { // a free time of its own
		slot++
		return on(14+slot/8, 9+slot%8)
	}
	refused := func(name string, change map[string]any, code string) {
		t.Helper()
		if rec := s.ask(t, "", s.asked(flash, next(), change)); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), code) {
			t.Errorf("%s: %d %s, want %s", name, rec.Code, rec.Body, code)
		}
	}

	// Any of the contacts, however it is written, on either of the two.
	s.booked(t, "", s.asked(flash, next(), map[string]any{"phone": "+351912345678", "instagram": "eva.sol"}))
	s.booked(t, "", s.asked(flash, next(), map[string]any{"phone": "00351 912 345 678", "email": "eva@example.pt", "instagram": "@Eva.Sol"}))
	refused("the phone", map[string]any{"phone": "+351 912 345 678", "email": "other@example.pt"}, "too_many_open_requests")
	refused("the handle", map[string]any{"instagram": "EVA.SOL"}, "too_many_open_requests")
	_, second := s.booked(t, "", s.asked(flash, next(), map[string]any{"email": "Eva@example.pt"}))
	refused("the email", map[string]any{"email": "eva@example.pt"}, "too_many_open_requests")
	s.booked(t, "", s.asked(flash, next(), nil)) // someone else

	// One answered leaves room for another, and so does one past its expiry.
	s.hold(t, `UPDATE appointments SET status = 'declined', expires_at = NULL WHERE id = $1`, second.ID)()
	s.booked(t, "", s.asked(flash, next(), map[string]any{"email": "eva@example.pt"}))
	refused("two again", map[string]any{"email": "eva@example.pt"}, "too_many_open_requests")
	s.offset.Store(int64(48 * time.Hour))
	s.booked(t, "", s.asked(flash, on(20, 9), map[string]any{"email": "eva@example.pt"}))
	s.offset.Store(0)

	// A phone the studio has for a client says nothing: only what is on the requests counts.
	s.clear(t)
	phone := "+351913333333"
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{PhoneE164: &phone})
	s.seed(t, s.other, client, "requested", on(14, 9))
	s.seed(t, s.other, client, "requested", on(14, 10))
	s.booked(t, "", s.asked(flash, next(), map[string]any{"phone": phone}))

	// 20 for the studio. The three above count.
	for range 17 {
		s.booked(t, "", s.asked(flash, next(), nil))
	}
	refused("the 21st", nil, "booking_paused")
	taken := s.asked(flash, on(14+slot/8, 9+(slot-1)%8), nil)
	wantError(t, s.ask(t, "", taken), http.StatusConflict, "slot_taken") // the time comes first
	s.hold(t, `UPDATE appointments SET status = 'declined', expires_at = NULL WHERE id = (SELECT id FROM appointments WHERE status = 'requested' LIMIT 1)`)()
	s.booked(t, "", s.asked(flash, next(), nil))
}

// A contact asks at most 4 times in 24 hours, whatever became of the requests: each one mails
// the address on it, which may be a stranger's.
func TestRequestsPerDay(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	phone := "+351913333333"
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{PhoneE164: &phone})
	raw, err := s.visitors.MintLink(context.Background(), rls.System(s.a.ID), client)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		cookie string
		change map[string]any
	}{
		"an email":  {"", map[string]any{"email": "eva@example.pt", "phone": nil}},
		"a phone":   {"", map[string]any{"phone": "+351914444444"}},
		"a handle":  {"", map[string]any{"instagram": "eva.sol", "phone": nil}},
		"by a link": {raw, map[string]any{"asKnownClient": true}},
	} {
		t.Run(name, func(t *testing.T) {
			s.offset.Store(0)
			ask := func() *httptest.ResponseRecorder { return s.ask(t, c.cookie, s.asked(flash, on(20, 10), c.change)) }
			// The first one is a second older than the others.
			for range 4 {
				got := want[api.BookingRequested](t, ask(), http.StatusCreated)
				want[api.PublicAppointment](t, s.callOff(t, got.Token), http.StatusOK)
				s.offset.Store(int64(time.Second))
			}
			wantError(t, ask(), http.StatusConflict, "too_many_open_requests")
			s.booked(t, "", s.asked(flash, on(20, 12), nil)) // someone else
			s.clear(t)
			s.offset.Store(int64(24*time.Hour - time.Second))
			wantError(t, ask(), http.StatusConflict, "too_many_open_requests")
			s.offset.Store(int64(24 * time.Hour))
			want[api.BookingRequested](t, ask(), http.StatusCreated)
			wantError(t, s.ask(t, c.cookie, s.asked(flash, on(20, 14), c.change)), http.StatusConflict, "too_many_open_requests")
			s.clear(t)
		})
	}

	// What staff book is no request, so four sessions of a client's do not tell a stranger
	// that the studio knows the phone.
	s.offset.Store(0)
	contact := map[string]any{"contact": map[string]any{"name": "Rui", "phone": "+351915555555"}}
	for hour := range 4 {
		want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(22, 10+hour), contact)), http.StatusCreated)
	}
	s.booked(t, "", s.asked(flash, on(23, 10), map[string]any{"phone": "+351915555555"}))
}

// paused is why alpha takes no more requests, as GET /agenda tells staff; "" when it does. Asked
// for one artist, as it is the studio's whichever that is.
func (s site) paused(t *testing.T) api.BookingPauseReason {
	t.Helper()
	path := "/agenda?from=2027-01-11T00:00:00Z&to=2027-01-18T00:00:00Z&artistId=" + s.artist.id.String()
	why := want[api.Agenda](t, s.call(t, s.assistant, http.MethodGet, path, nil), http.StatusOK).BookingPauseReason
	if why == nil {
		return ""
	}
	return *why
}

// A studio takes at most 40 requests in 24 hours, whatever became of them (ruling R52): each one
// mails an address that a program may have typed, from the quota that sign-in links need too.
func TestRequestsPerStudioPerDay(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	ask := func() *httptest.ResponseRecorder { return s.ask(t, "", s.asked(flash, on(20, 10), nil)) } // someone new each time
	// The first one is a second older than the others.
	for i := range 40 {
		got := want[api.BookingRequested](t, ask(), http.StatusCreated)
		want[api.PublicAppointment](t, s.callOff(t, got.Token), http.StatusOK)
		s.offset.Store(int64(time.Second))
		if i == 38 {
			if why := s.paused(t); why != "" {
				t.Errorf("paused with 39 requests: %s", why)
			}
		}
	}
	wantError(t, ask(), http.StatusConflict, "booking_paused")
	if why := s.paused(t); why != api.BookingPauseReasonDailyRequests {
		t.Errorf("why after 40 requests: %s", why)
	}

	// Another studio, and what staff book by hand, go on as before.
	s.settings(t, false, 24, 60)
	if why := s.paused(t); why != "" {
		t.Errorf("a studio that takes no bookings is paused: %s", why)
	}
	s.settings(t, true, 24, 60)
	beta := s
	beta.owner, beta.artist = s.bOwner, s.bArtist
	theirs := beta.openBooking(t)
	want[api.BookingRequested](t, s.postFrom(t, address(), "/public/studios/beta/bookings", "", beta.asked(theirs, on(20, 10), nil)), http.StatusCreated)
	contact := map[string]any{"contact": map[string]any{"name": "Rui", "phone": "+351915555555"}}
	want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(20, 10), contact)), http.StatusCreated)

	s.offset.Store(int64(24*time.Hour - time.Second))
	wantError(t, s.ask(t, "", s.asked(flash, on(20, 12), nil)), http.StatusConflict, "booking_paused")
	s.offset.Store(int64(24 * time.Hour))
	if why := s.paused(t); why != "" {
		t.Errorf("still paused a day after the first: %s", why)
	}
	s.booked(t, "", s.asked(flash, on(20, 12), nil))
	wantError(t, s.ask(t, "", s.asked(flash, on(20, 14), nil)), http.StatusConflict, "booking_paused")
}

// A number typed without its code is one of the studio's country (R49), for a visitor and for
// staff alike: a number of another shape is refused, and so is any where the studio's zone
// names no country we know.
func TestPhoneOfStudioCountry(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	for i, c := range []struct {
		zone, typed, stored string
	}{
		{"Europe/Lisbon", "912 345 678", "+351912345678"},
		{"Europe/Lisbon", "+34 612 345 678", "+34612345678"},
		{"Europe/Lisbon", "612 345 678", ""},
		{"Europe/London", "912 345 678", ""},
		{"Europe/London", "+351 912 345 679", "+351912345679"},
	} {
		if _, err := s.d.Owner.Exec(t.Context(), `UPDATE tenants SET time_zone = $2 WHERE id = $1`, s.a.ID, c.zone); err != nil {
			t.Fatal(err)
		}
		asked := s.ask(t, "", s.asked(flash, on(14, 9+i), map[string]any{"phone": c.typed}))
		contact := map[string]any{"contact": map[string]any{"name": "Rui", "phone": c.typed}}
		typed := s.post(t, "", booking(s.artist, on(22, 9+i), contact))
		if c.stored == "" {
			wantError(t, asked, http.StatusUnprocessableEntity, "invalid_phone")
			wantError(t, typed, http.StatusUnprocessableEntity, "invalid_phone")
			continue
		}
		if got := str(s.row(t, s.opens(t, want[api.BookingRequested](t, asked, http.StatusCreated).Token)).PhoneE164); got != c.stored {
			t.Errorf("%s: a visitor's %q is stored as %s, want %s", c.zone, c.typed, got, c.stored)
		}
		if got := str(want[api.AppointmentSaved](t, typed, http.StatusCreated).Appointment.Contact.Phone); got != c.stored {
			t.Errorf("%s: a %q typed by staff is stored as %s, want %s", c.zone, c.typed, got, c.stored)
		}
	}
}

// The console asks for a contact's number as the API takes it, so the agenda says whose need no code.
func TestAgendaPhoneCountry(t *testing.T) {
	s := newSite(t)
	path := "/agenda?from=2027-01-13T00:00:00Z&to=2027-01-14T00:00:00Z"
	for zone, prefix := range map[string]string{"Europe/Lisbon": "+351", "Europe/Madrid": "+34", "Europe/London": ""} {
		if _, err := s.d.Owner.Exec(t.Context(), `UPDATE tenants SET time_zone = $2 WHERE id = $1`, s.a.ID, zone); err != nil {
			t.Fatal(err)
		}
		got := want[api.Agenda](t, s.call(t, s.assistant, http.MethodGet, path, nil), http.StatusOK).PhoneCountry
		if prefix == "" {
			if got != nil {
				t.Errorf("%s: phone country %+v, want none", zone, *got)
			}
			continue
		}
		if got == nil || got.Prefix != prefix || got.National != contact.CountryIn(zone).National() {
			t.Errorf("%s: phone country %+v, want %s", zone, got, prefix)
		}
	}
}

// One number, with its code and without, is one contact: two requests open are its limit.
func TestOpenRequestsCountOneNumber(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	s.booked(t, "", s.asked(flash, on(14, 9), map[string]any{"phone": "912 345 678"}))
	s.booked(t, "", s.asked(flash, on(14, 11), map[string]any{"phone": "+351 912 345 678"}))
	for _, phone := range []string{"912345678", "00351 912 345 678"} {
		wantError(t, s.ask(t, "", s.asked(flash, on(14, 13), map[string]any{"phone": phone})), http.StatusConflict, "too_many_open_requests")
	}
}

// One person asks two artists at once with one request open: the second counts the first.
func TestOpenRequestCapsAtOnce(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	want[artistBody](t, s.call(t, s.other, http.MethodPut, artistPath(s.other), artistInput("Ana", everyDay()...)), http.StatusOK)
	contact := map[string]any{"phone": "+351912345678"}
	s.booked(t, "", s.asked(flash, on(14, 9), contact))
	// LockBookingRequests' own lock: both have their artist's agenda and wait to count.
	release := s.hold(t, `SELECT pg_advisory_xact_lock(hashtextextended('agenda.requests:' || $1::text, 0))`, s.a.ID.String())
	send := func(m member) <-chan *httptest.ResponseRecorder {
		body := s.asked(flash, on(14, 12), map[string]any{"phone": "+351912345678", "artistId": m.id})
		return later(func() *httptest.ResponseRecorder { return s.ask(t, "", body) })
	}
	one, two := send(s.artist), send(s.other)
	s.blocked(t, 2)
	release()
	recs := []*httptest.ResponseRecorder{answer(t, one), answer(t, two)}
	slices.SortFunc(recs, func(a, b *httptest.ResponseRecorder) int { return a.Code - b.Code })
	want[api.BookingRequested](t, recs[0], http.StatusCreated)
	wantError(t, recs[1], http.StatusConflict, "too_many_open_requests")
}

// A program fills the field no person sees: it gets what everyone gets, and the studio nothing.
func TestHoneypot(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	s.offset.Store(1_234_567) // a real clock has nanoseconds, and the database none
	real := s.ask(t, "", s.asked(flash, on(20, 10), nil))
	trapped := s.ask(t, "", s.asked(flash, on(20, 14), map[string]any{"website": "https://spam.example"}))
	a, b := want[api.BookingRequested](t, real, http.StatusCreated), want[api.BookingRequested](t, trapped, http.StatusCreated)
	if !token.WellFormed(b.Token) || !b.ExpiresAt.Equal(a.ExpiresAt) || len(real.Body.String()) != len(trapped.Body.String()) {
		t.Errorf("real %s, trapped %s", real.Body, trapped.Body)
	}
	wantError(t, s.visit(t, bookings+"/"+b.Token), http.StatusNotFound, "appointment_not_found")
	wantError(t, s.callOff(t, b.Token), http.StatusNotFound, "appointment_not_found")
	if n := s.text(t, `SELECT (SELECT count(*) FROM appointments) || ' ' || (SELECT count(*) FROM appointment_links)`); n != "1 1" {
		t.Errorf("rows and links: %s, want the real one's", n)
	}
	// Whatever else it says is not read.
	want[api.BookingRequested](t, s.ask(t, "", s.asked(flash, on(14, 14), map[string]any{"website": "x", "name": nil, "startsAt": nil})), http.StatusCreated)
}

func TestBookingRateLimit(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	remote := address()
	send := func(hour int, change map[string]any) *httptest.ResponseRecorder {
		return s.postFrom(t, remote, bookings, "", s.asked(flash, on(14, hour), change))
	}
	for i := range 5 {
		if i > 0 {
			wantError(t, send(9, nil), http.StatusConflict, "slot_taken") // it does not count against the 5
		}
		want[api.BookingRequested](t, send(9+i, nil), http.StatusCreated)
	}
	wantError(t, send(15, nil), http.StatusTooManyRequests, "too_many_bookings")
	s.booked(t, "", s.asked(flash, on(14, 15), nil)) // from another address
	s.offset.Store(int64(time.Hour))
	want[api.BookingRequested](t, send(16, nil), http.StatusCreated)

	// 30 tries, whatever they end in.
	remote = address()
	for i := range 30 {
		if rec := send(16, nil); rec.Code != http.StatusConflict {
			t.Fatalf("try %d: %d %s", i+1, rec.Code, rec.Body)
		}
	}
	wantError(t, send(17, nil), http.StatusTooManyRequests, "too_many_bookings")
}

func TestCancelByLink(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	got, row := s.booked(t, "", s.asked(flash, on(14, 10), nil))
	for range 2 {
		s.look(t, got.Token)
	}
	if after := s.row(t, row.ID); after.Status != "requested" || after.Revision != 1 || !after.UpdatedAt.Equal(row.UpdatedAt) {
		t.Fatalf("reading changed it to %s at revision %d", after.Status, after.Revision)
	}
	for range 2 {
		seen := want[api.PublicAppointment](t, s.callOff(t, got.Token), http.StatusOK)
		if seen.Status != "cancelled" || seen.CanCancel || seen.ServiceName != "Flash" || str(seen.ArtistName) != "Rui" {
			t.Fatalf("answered %+v", seen)
		}
		if after := s.row(t, row.ID); after.Status != "cancelled" || str(after.CancelledBy) != "client" || after.Revision != 2 || after.ExpiresAt != nil {
			t.Fatalf("stored %s by %s at revision %d", after.Status, str(after.CancelledBy), after.Revision)
		}
	}
	if free := s.starts(t, flash, "2027-01-14", 1); !slices.Contains(free, "01-14 10:00") {
		t.Errorf("its time is not free again: %v", free)
	}

	// From each status, and once the session has started.
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	for i, c := range []struct {
		status string
		start  time.Time
		ok     bool
	}{
		{"requested", on(20, 9), true},
		{"confirmed", on(20, 9), true},
		{"confirmed", testNow.Add(time.Second), true},
		{"confirmed", testNow, false},
		{"confirmed", on(11, 9), false},
		{"declined", on(20, 9), false},
		{"expired", on(20, 9), false},
		{"completed", on(11, 9), false},
		{"no_show", on(11, 9), false},
	} {
		t.Run(fmt.Sprintf("%s at %s", c.status, c.start.Format("02 15:04:05")), func(t *testing.T) {
			id := s.seed(t, s.artist, client, c.status, c.start)
			raw := s.link(t, id)
			if seen := s.look(t, raw); seen.CanCancel != c.ok || string(seen.Status) != c.status {
				t.Errorf("case %d: shows %s, can cancel %t", i, seen.Status, seen.CanCancel)
			}
			rec := s.callOff(t, raw)
			after := s.row(t, id)
			if c.ok {
				if want[api.PublicAppointment](t, rec, http.StatusOK).Status != "cancelled" || after.Status != "cancelled" || after.Revision != 2 {
					t.Errorf("stored %s at revision %d", after.Status, after.Revision)
				}
				return
			}
			wantError(t, rec, http.StatusConflict, "invalid_transition")
			if after.Status != c.status || after.Revision != 1 {
				t.Errorf("refused, but stored %s at revision %d", after.Status, after.Revision)
			}
			s.hold(t, `UPDATE appointments SET status = 'declined' WHERE id = $1`, id)() // frees its time
		})
	}

	// The studio's own cancellation stays the studio's, after the start too.
	id := s.seed(t, s.artist, client, "confirmed", on(21, 9))
	raw := s.link(t, id)
	want[api.Appointment](t, s.post(t, "/"+id.String()+"/cancel", nil), http.StatusOK)
	s.offset.Store(int64(on(21, 10).Sub(testNow)))
	want[api.PublicAppointment](t, s.callOff(t, raw), http.StatusOK)
	if after := s.row(t, id); str(after.CancelledBy) != "studio" || after.Revision != 2 {
		t.Errorf("stored as cancelled by %s at revision %d", str(after.CancelledBy), after.Revision)
	}

	unknown, _ := token.New()
	for _, raw := range []string{unknown, "x", raw + "x"} {
		wantError(t, s.visit(t, bookings+"/"+raw), http.StatusNotFound, "appointment_not_found")
		wantError(t, s.callOff(t, raw), http.StatusNotFound, "appointment_not_found")
	}
	for slug, code := range map[string]string{"beta": "appointment_not_found", "ghost": "studio_not_found"} {
		path := "/public/studios/" + slug + "/bookings/" + raw
		wantError(t, s.visit(t, path), http.StatusNotFound, code)
		wantError(t, s.postFrom(t, address(), path+"/cancel", "", nil), http.StatusNotFound, code)
	}
}

// A session cancelled already is answered from the first reading of it: with its artist's
// agenda taken, and at most 10 times a minute for one address.
func TestCancelByLinkAgain(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	raw := s.link(t, s.seed(t, s.artist, client, "cancelled", on(20, 9)))
	s.hold(t, `SELECT pg_advisory_xact_lock(hashtextextended('agenda.artist:' || $1::text || ':' || $2::text, 0))`,
		s.a.ID.String(), s.artist.id.String())
	remote, path := address(), bookings+"/"+raw+"/cancel"
	for range 10 {
		rec := later(func() *httptest.ResponseRecorder { return s.postFrom(t, remote, path, "", nil) })
		if seen := want[api.PublicAppointment](t, answer(t, rec), http.StatusOK); seen.Status != "cancelled" {
			t.Fatalf("answered %+v", seen)
		}
	}
	wantError(t, s.postFrom(t, remote, path, "", nil), http.StatusTooManyRequests, "too_many_requests")
	want[api.PublicAppointment](t, s.callOff(t, raw), http.StatusOK) // from another address
	s.offset.Store(int64(time.Minute))
	want[api.PublicAppointment](t, s.postFrom(t, remote, path, "", nil), http.StatusOK)
}

// link mints one more private link to alpha's session id.
func (s site) link(t *testing.T, id uuid.UUID) string {
	t.Helper()
	var raw string
	s.system(t, s.a.ID, func(ctx context.Context, q *sqlc.Queries) error {
		var err error
		raw, _, err = s.svc.MintLinkIn(ctx, q, s.a.ID, id)
		return err
	})
	return raw
}

// A request past its expiry is over for whoever has its link, whether or not anything has
// marked it so.
func TestExpiredRequestByLink(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	got, row := s.booked(t, "", s.asked(flash, on(20, 10), nil))
	s.offset.Store(int64(48*time.Hour - time.Second))
	if seen := s.look(t, got.Token); seen.Status != "requested" || !seen.CanCancel {
		t.Errorf("a second before: %+v", seen)
	}
	s.offset.Store(int64(48 * time.Hour))
	if seen := s.look(t, got.Token); seen.Status != "expired" || seen.CanCancel {
		t.Errorf("at its expiry: %+v", seen)
	}
	if after := s.row(t, row.ID); after.Status != "requested" || after.Revision != 1 || !after.UpdatedAt.Equal(row.UpdatedAt) {
		t.Errorf("reading changed it to %s at revision %d", after.Status, after.Revision)
	}
	wantError(t, s.callOff(t, got.Token), http.StatusConflict, "invalid_transition")
	s.isExpired(t, row.ID)
}

// A private link opens a session for whoever has it, so neither the answer that gives it nor any
// it gets is kept by a browser or a proxy.
func TestLinkIsNotStored(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	made := s.ask(t, "", s.asked(flash, on(20, 10), nil))
	link := bookings + "/" + want[api.BookingRequested](t, made, http.StatusCreated).Token
	for name, c := range map[string]struct {
		rec    *httptest.ResponseRecorder
		status int
	}{
		"the token":       {made, http.StatusCreated},
		"the session":     {s.visit(t, link), http.StatusOK},
		"no such session": {s.visit(t, link+"x"), http.StatusNotFound},
		"no such studio":  {s.visit(t, "/public/studios/nobody/bookings/x"), http.StatusNotFound},
		"its form":        {s.visit(t, link+"/form"), http.StatusOK},
		"no such form":    {s.visit(t, link+"x/form"), http.StatusNotFound},
	} {
		if got := c.rec.Header().Get("Cache-Control"); c.rec.Code != c.status || got != "no-store" {
			t.Errorf("%s: %d with Cache-Control %q, want %d with no-store", name, c.rec.Code, got, c.status)
		}
	}
}

// Staff can book a session with an artist who never gave a public name. Nothing stands in for
// it: least of all their email, which visit looks for.
func TestLinkWithNoArtistName(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	raw := s.link(t, s.seed(t, s.other, client, "confirmed", on(14, 10)))
	body := want[map[string]any](t, s.visit(t, bookings+"/"+raw), http.StatusOK)
	if body["serviceName"] != "Tattoo" || body["canCancel"] != true {
		t.Errorf("the link shows %v", body)
	}
	if name, ok := body["artistName"]; ok {
		t.Errorf("artistName = %v, want none", name)
	}
	if _, ok := body["policies"]; ok {
		t.Errorf("policies = %v, want none", body["policies"])
	}
}

// The token is what opens the session, so the log never has it, whatever is asked of it.
func TestBookingTokenRedacted(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	site, err := webapp.New(s.server, fstest.MapFS{"index.html": {Data: []byte("<title>x</title>")}}, "",
		sharing.NewService(tenancy.NewService(rls.New(s.d.Runtime)), nil, "http://app.test"))
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(writer(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return logs.Write(p)
	}), nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	raw := want[api.BookingRequested](t, s.ask(t, "", s.asked(flash, on(14, 10), nil)), http.StatusCreated).Token
	link := "/api" + bookings + "/" + raw
	for _, c := range []struct {
		method, path string
		status       int
	}{
		{http.MethodGet, link, http.StatusOK},
		{http.MethodPost, link + "/cancel", http.StatusOK},
		{http.MethodGet, link + "/form", http.StatusOK},
		// The page the mail links to, and its preview.
		{http.MethodGet, "/alpha/booking/" + raw, http.StatusOK},
		{http.MethodHead, "/alpha/booking/" + raw, http.StatusOK},
		{http.MethodGet, "/alpha/booking/" + raw + "/card.png", http.StatusNotFound},
		// What no route answers.
		{http.MethodGet, link + "/cancel", http.StatusMethodNotAllowed},
		{http.MethodDelete, link, http.StatusMethodNotAllowed},
		{http.MethodGet, link + "/", http.StatusNotFound},
		{http.MethodGet, link + "/more/of/it", http.StatusNotFound},
	} {
		rec := httptest.NewRecorder()
		site.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), c.method, c.path, nil))
		if rec.Code != c.status {
			t.Errorf("%s %s: %d, want %d", c.method, strings.Replace(c.path, raw, "{token}", 1), rec.Code, c.status)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	for line := range strings.Lines(logs.String()) {
		if strings.Contains(line, raw) {
			t.Errorf("logged: %s", strings.ReplaceAll(line, raw, "{token}"))
		}
	}
	if !strings.Contains(logs.String(), bookings+"/[redacted]/cancel") {
		t.Errorf("the requests were not logged: %s", logs.String())
	}
}

type writer func(p []byte) (int, error)

func (w writer) Write(p []byte) (int, error) { return w(p) }
