package agenda_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
	"tt-platform-api/internal/platform/rls"
)

type publicService struct {
	ID              uuid.UUID `json:"id"`
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	PriceCents      int       `json:"priceCents"`
	PriceFrom       bool      `json:"priceFrom"`
	DurationMinutes int       `json:"durationMinutes"`
	DepositCents    int       `json:"depositCents"`
	BookableOnline  bool      `json:"bookableOnline"`
}

type offerBody struct {
	Open     bool             `json:"open"`
	TimeZone string           `json:"timeZone"`
	Services []publicService  `json:"services"`
	Artists  []map[string]any `json:"artists"` // every field, to see that none is more than it says
	Policies *policiesBody    `json:"policies"`
}

type slotsBody struct {
	Slots []time.Time `json:"slots"`
}

// visit is a GET by someone who is not signed in.
func (s site) visit(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	return s.visitFrom(t, "192.0.2.1:1234", path)
}

// visitFrom is visit from an address of its own.
func (s site) visitFrom(t *testing.T, remote, path string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
	r.RemoteAddr = remote
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	if strings.Contains(rec.Body.String(), "@") {
		t.Errorf("GET %s has an email in it: %s", path, rec.Body)
	}
	return rec
}

func (s site) offer(t *testing.T) offerBody {
	t.Helper()
	return want[offerBody](t, s.visit(t, "/public/studios/alpha/booking"), http.StatusOK)
}

func slotsPath(service, artist uuid.UUID, from string, days int) string {
	return "/public/studios/alpha/booking/slots?" + url.Values{
		"serviceId": {service.String()}, "artistId": {artist.String()}, "from": {from}, "days": {fmt.Sprint(days)},
	}.Encode()
}

// starts are the free starts of a service with alpha's artist, as 01-02 15:04 in UTC, which
// is Lisbon's time in January.
func (s site) starts(t *testing.T, service uuid.UUID, from string, days int) []string {
	t.Helper()
	got := want[slotsBody](t, s.visit(t, slotsPath(service, s.artist.id, from, days)), http.StatusOK)
	if got.Slots == nil {
		t.Fatal("slots is null, want a list")
	}
	return utc(got.Slots)
}

func utc(starts []time.Time) []string {
	out := []string{}
	for _, at := range starts {
		out = append(out, at.UTC().Format("01-02 15:04"))
	}
	return out
}

// day is the half hours of a day of January 2027 from hour first to hour last, both
// included, as starts gives them.
func day(d, first, last int) []string {
	out := []string{}
	for at := time.Date(2027, 1, d, first, 0, 0, 0, time.UTC); at.Hour() < last || (at.Hour() == last && at.Minute() == 0); at = at.Add(30 * time.Minute) {
		out = append(out, at.Format("01-02 15:04"))
	}
	return out
}

// on14 is an hour of the 14th, which is a Thursday.
func on14(hour int) time.Time { return time.Date(2027, 1, 14, hour, 0, 0, 0, time.UTC) }

func (s site) settings(t *testing.T, open bool, notice, horizon int) {
	t.Helper()
	want[settingsBody](t, s.call(t, s.owner, http.MethodPut, "/agenda/settings", settingsBody{open, notice, horizon}), http.StatusOK)
}

// everyDay is 09:00 to 18:00 on all seven days.
func everyDay() []rule {
	var week []rule
	for weekday := 1; weekday <= 7; weekday++ {
		week = append(week, rule{weekday, 540, 1080})
	}
	return week
}

// openBooking makes alpha take bookings, on the default notice and horizon, for an hour's
// service that it returns, with its artist from 09:00 to 18:00 every day.
func (s site) openBooking(t *testing.T) uuid.UUID {
	t.Helper()
	s.settings(t, true, 24, 60)
	want[artistBody](t, s.call(t, s.artist, http.MethodPut, artistPath(s.artist), artistInput("Rui", everyDay()...)), http.StatusOK)
	return s.service(t, map[string]any{"name": "Flash", "durationMinutes": 60, "bookableOnline": true})
}

// guestHours gives alpha's guest a public name and hours but no spot, as after a visit.
func (s site) guestHours(t *testing.T) {
	t.Helper()
	s.system(t, s.a.ID, func(ctx context.Context, q *sqlc.Queries) error {
		if _, err := q.UpsertAgendaArtist(ctx, sqlc.UpsertAgendaArtistParams{
			TenantID: s.a.ID, UserID: s.guest.id, DisplayName: "Guest", BookableOnline: true,
		}); err != nil {
			return err
		}
		_, err := q.CreateAvailabilityRule(ctx, sqlc.CreateAvailabilityRuleParams{
			TenantID: s.a.ID, ArtistUserID: s.guest.id, Weekday: 3, StartsMin: 540, EndsMin: 1080,
		})
		return err
	})
}

// The offer names only the artists who can be booked, and nothing public ever holds an
// email: visit checks every answer.
func TestPublicOfferHidesEmail(t *testing.T) {
	s := newSite(t)
	if got := s.offer(t); got.Open || got.TimeZone != "Europe/Lisbon" || got.Services == nil || len(got.Services) != 0 ||
		got.Artists == nil || len(got.Artists) != 0 || got.Policies != nil {
		t.Fatalf("a studio that never saved = %+v", got)
	}

	flash := s.openBooking(t)
	quote := s.service(t, map[string]any{"name": "Sleeve", "description": "Big", "priceCents": 45000, "priceFrom": true, "durationMinutes": 300, "depositCents": 10000, "bookableOnline": false})
	archived := s.service(t, map[string]any{"name": "Old", "bookableOnline": true})
	want[serviceBody](t, s.call(t, s.owner, http.MethodPost, "/agenda/services/"+archived.String()+"/archive", nil), http.StatusOK)
	// The guest has everything but a visit, the other artist no hours, and the owner did not
	// say they take bookings.
	s.guestHours(t)
	want[artistBody](t, s.call(t, s.other, http.MethodPut, artistPath(s.other), artistInput("No hours")), http.StatusOK)
	off := artistInput("Not online", everyDay()...)
	off["bookableOnline"] = false
	want[artistBody](t, s.call(t, s.owner, http.MethodPut, artistPath(s.owner), off), http.StatusOK)
	policies := s.savePolicies(t, s.owner, nil)

	got := s.offer(t)
	if !got.Open || len(got.Services) != 2 || got.Policies == nil || *got.Policies != policies {
		t.Fatalf("offer = %+v", got)
	}
	if one := got.Services[0]; one.ID != flash || !one.BookableOnline {
		t.Errorf("first service = %+v, want the one to book", one)
	}
	if one := got.Services[1]; one != (publicService{quote, "Sleeve", "Big", 45000, true, 300, 10000, false}) {
		t.Errorf("second service = %+v, want the one to ask a quote for", one)
	}
	if len(got.Artists) != 1 || len(got.Artists[0]) != 2 || got.Artists[0]["id"] != s.artist.id.String() || got.Artists[0]["displayName"] != "Rui" {
		t.Errorf("artists = %v, want Rui with an id and a name alone", got.Artists)
	}

	// The name is what orders them, not the email nor its case.
	want[artistBody](t, s.call(t, s.other, http.MethodPut, artistPath(s.other), artistInput("ana", rule{1, 0, 60})), http.StatusOK)
	if got := s.offer(t); len(got.Artists) != 2 || got.Artists[0]["displayName"] != "ana" {
		t.Errorf("artists = %v, want ana first", got.Artists)
	}

	// Closed, it still sells and still has its policies. Saved empty, those are gone.
	s.settings(t, false, 24, 60)
	if got := s.offer(t); got.Open || len(got.Services) != 2 || got.Policies == nil || got.Artists == nil || len(got.Artists) != 0 {
		t.Errorf("closed = %+v", got)
	}
	s.savePolicies(t, s.owner, map[string]any{"deposit": "", "cancellation": "", "minAge": 0, "preCare": "", "aftercare": ""})
	if got := s.offer(t); got.Policies != nil {
		t.Errorf("empty policies = %+v, want none", got.Policies)
	}

	for _, slug := range []string{"ghost", "app", "%00alpha"} {
		wantError(t, s.visit(t, "/public/studios/"+slug+"/booking"), http.StatusNotFound, "studio_not_found")
		wantError(t, s.visit(t, strings.Replace(slotsPath(flash, s.artist.id, "2027-01-13", 1), "alpha", slug, 1)), http.StatusNotFound, "studio_not_found")
	}
	if rec := s.visit(t, "/public/studios/ALPHA/booking"); rec.Code != http.StatusOK {
		t.Errorf("the slug in capitals: %d %s", rec.Code, rec.Body)
	}
}

// Whatever cannot be booked online gets one answer, whether it exists or not.
func TestSlotsClosed(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	s.guestHours(t)
	closed := func(name string, service, artist uuid.UUID) {
		t.Helper()
		rec := s.visit(t, slotsPath(service, artist, "2027-01-14", 1))
		if rec.Code != http.StatusNotFound || strings.TrimSpace(rec.Body.String()) != `{"code":"booking_closed","message":"this cannot be booked online"}` {
			t.Errorf("%s: %d %s, want the one booking_closed", name, rec.Code, rec.Body)
		}
	}
	if got := s.starts(t, flash, "2027-01-14", 1); len(got) != 17 {
		t.Fatalf("open: %v, want 17 starts", got)
	}

	archived := s.service(t, map[string]any{"bookableOnline": true})
	want[serviceBody](t, s.call(t, s.owner, http.MethodPost, "/agenda/services/"+archived.String()+"/archive", nil), http.StatusOK)
	theirs := want[serviceBody](t, s.call(t, s.bOwner, http.MethodPost, "/agenda/services", serviceInput(map[string]any{"bookableOnline": true})), http.StatusCreated)
	closed("a service to ask a quote for", s.service(t, map[string]any{"bookableOnline": false}), s.artist.id)
	closed("an archived service", archived, s.artist.id)
	closed("another studio's service", theirs.ID, s.artist.id)
	closed("an unknown service", uuid.New(), s.artist.id)

	want[artistBody](t, s.call(t, s.bArtist, http.MethodPut, artistPath(s.bArtist), artistInput("Beta", everyDay()...)), http.StatusOK)
	closed("an unknown artist", flash, uuid.New())
	closed("another studio's artist", flash, s.bArtist.id)
	closed("a guest with no visit", flash, s.guest.id)
	closed("the assistant", flash, s.assistant.id)
	closed("an artist with no public name", flash, s.other.id)
	want[artistBody](t, s.call(t, s.other, http.MethodPut, artistPath(s.other), artistInput("No hours")), http.StatusOK)
	closed("an artist with no hours", flash, s.other.id)
	off := artistInput("Not online", everyDay()...)
	off["bookableOnline"] = false
	want[artistBody](t, s.call(t, s.other, http.MethodPut, artistPath(s.other), off), http.StatusOK)
	closed("an artist who takes no bookings", flash, s.other.id)

	s.settings(t, false, 24, 60)
	closed("a closed studio", flash, s.artist.id)
}

// A studio that never saved its settings has the defaults, and those are closed.
func TestSlotsNoSettings(t *testing.T) {
	s := newSite(t)
	flash := s.service(t, map[string]any{"bookableOnline": true})
	want[artistBody](t, s.call(t, s.artist, http.MethodPut, artistPath(s.artist), artistInput("Rui", everyDay()...)), http.StatusOK)
	wantError(t, s.visit(t, slotsPath(flash, s.artist.id, "2027-01-14", 1)), http.StatusNotFound, "booking_closed")
}

// It is noon on Tuesday the 12th (testNow).
func TestSlotsRespectNoticeAndHorizon(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	for _, c := range []struct {
		name            string
		notice, horizon int
		from            string
		days            int
		want            []string
	}{
		{"24 hours' notice", 24, 60, "2027-01-12", 2, day(13, 12, 17)},
		{"none asks for 3 hours", 0, 60, "2027-01-12", 1, day(12, 15, 17)},
		{"2 hours are 3 too", 2, 60, "2027-01-12", 1, day(12, 15, 17)},
		{"4 hours are 4", 4, 60, "2027-01-12", 1, day(12, 16, 17)},
		{"the last day of the horizon, and no more", 24, 7, "2027-01-19", 5, day(19, 9, 17)},
		{"past the horizon", 24, 7, "2027-01-20", 31, []string{}},
		{"before today", 24, 60, "2027-01-01", 11, []string{}},
		{"a from long ago", 24, 60, "0001-01-01", 31, []string{}},
		{"a from far away", 24, 60, "9999-12-31", 31, []string{}},
		{"from the past to past the horizon", 143, 7, "2027-01-01", 31, append(day(18, 11, 17), day(19, 9, 17)...)},
	} {
		t.Run(c.name, func(t *testing.T) {
			s.settings(t, true, c.notice, c.horizon)
			if got := s.starts(t, flash, c.from, c.days); !slices.Equal(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}

	for _, days := range []int{-1, 0, 32} {
		wantError(t, s.visit(t, slotsPath(flash, s.artist.id, "2027-01-14", days)), http.StatusUnprocessableEntity, "invalid_days")
	}
	path := slotsPath(flash, s.artist.id, "2027-01-14", 1)
	for _, bad := range []string{
		strings.Replace(path, "2027-01-14", "14", 1), strings.Replace(path, "days=1", "", 1),
		strings.Replace(path, s.artist.id.String(), "rui", 1), strings.Replace(path, "serviceId", "service", 1),
	} {
		wantError(t, s.visit(t, bad), http.StatusBadRequest, "invalid_request")
	}
}

// A real clock is never on the half hour: the first start is the next one after the notice.
func TestSlotsOffTheHalfHour(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	now := time.Date(2027, 1, 12, 12, 7, 31, 5, time.UTC)
	svc := agenda.NewService(rls.New(s.d.Runtime), func() time.Time { return now }, nil, nil, nil, nil, nil, agenda.Config{})
	got, err := svc.PublicSlots(context.Background(), s.a.ID, flash, s.artist.id, time.Date(2027, 1, 12, 0, 0, 0, 0, time.UTC), 2)
	if err != nil {
		t.Fatal(err)
	}
	if want := day(13, 12, 17)[1:]; !slices.Equal(utc(got), want) {
		t.Errorf("got %v, want %v", utc(got), want)
	}
	for _, at := range got {
		if !at.Equal(at.Truncate(30 * time.Minute)) {
			t.Errorf("%s is not on the half hour", at)
		}
	}
}

// Time off and sessions take the times they overlap, of their own artist only.
func TestSlotsAroundTheAgenda(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	off := func(m member, from, to int) {
		t.Helper()
		want[blockBody](t, s.call(t, m, http.MethodPost, "/agenda/busy-blocks", blockInput(m, on14(from), on14(to), "Dentist")), http.StatusCreated)
	}
	off(s.other, 9, 18)
	if got := s.starts(t, flash, "2027-01-14", 1); !slices.Equal(got, day(14, 9, 17)) {
		t.Fatalf("a colleague's time off: %v", got)
	}
	off(s.artist, 11, 12)
	s.seed(t, s.artist, s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{}), "confirmed", on14(14))
	if got, free := s.starts(t, flash, "2027-01-14", 1), slices.Concat(day(14, 9, 10), day(14, 12, 13), day(14, 15, 17)); !slices.Equal(got, free) {
		t.Errorf("got %v, want %v", got, free)
	}
}

// A day is not free where something that began the day before still runs: time off however
// long ago it began, and a session of the longest there is, which are 12 hours.
func TestSlotsAfterYesterday(t *testing.T) {
	s := newSite(t)
	s.settings(t, true, 0, 60)
	flash := s.service(t, map[string]any{"name": "Flash", "durationMinutes": 60, "bookableOnline": true})
	want[artistBody](t, s.call(t, s.artist, http.MethodPut, artistPath(s.artist), artistInput("Rui", rule{4, 0, 1080})), http.StatusOK)
	at := func(d, hour, minute int) time.Time { return time.Date(2027, 1, d, hour, minute, 0, 0, time.UTC) }

	// The 14th is a Thursday, the only day with hours: read alone, it starts at midnight.
	block := want[blockBody](t, s.call(t, s.artist, http.MethodPost, "/agenda/busy-blocks",
		blockInput(s.artist, at(13, 20, 0), at(14, 10, 0), nil)), http.StatusCreated)
	if got := s.starts(t, flash, "2027-01-14", 1); !slices.Equal(got, day(14, 10, 17)) {
		t.Errorf("time off from the evening before: %v, want from 10:00", got)
	}
	if rec := s.call(t, s.artist, http.MethodDelete, "/agenda/busy-blocks/"+block.ID.String(), nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete the time off: %d %s", rec.Code, rec.Body)
	}

	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, at(13, 12, 15), map[string]any{"clientId": client, "durationMinutes": 720})), http.StatusCreated)
	if got := s.starts(t, flash, "2027-01-14", 1); !slices.Equal(got, day(14, 0, 17)[1:]) {
		t.Errorf("a session of 12 hours until 00:15: %v, want from 00:30", got)
	}
}

// Free slots are the heaviest thing a stranger can ask for.
func TestSlotsRateLimit(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	path := slotsPath(flash, s.artist.id, "2027-01-14", 1)
	for i := range 60 {
		// The addresses of one IPv6 /64 are one caller.
		if rec := s.visitFrom(t, fmt.Sprintf("[2001:db8::%x]:1000", i+1), path); rec.Code != http.StatusOK {
			t.Fatalf("read %d: %d %s", i+1, rec.Code, rec.Body)
		}
	}
	wantError(t, s.visitFrom(t, "[2001:db8::ffff]:1000", path), http.StatusTooManyRequests, "too_many_requests")
	if rec := s.visitFrom(t, "[2001:db8:0:1::1]:1000", path); rec.Code != http.StatusOK {
		t.Errorf("another caller: %d %s", rec.Code, rec.Body)
	}
}

// request writes a visitor's request for an hour on the 14th with alpha's artist, straight to
// the database.
func (s site) request(t *testing.T, hour int, expires time.Time) uuid.UUID {
	t.Helper()
	name, phone := "Eva", "+351912345678"
	var id uuid.UUID
	s.system(t, s.a.ID, func(ctx context.Context, q *sqlc.Queries) error {
		row, err := q.CreateAppointment(ctx, sqlc.CreateAppointmentParams{
			TenantID: s.a.ID, ArtistUserID: s.artist.id, ServiceName: "Flash", StartsAt: on14(hour), EndsAt: on14(hour + 1),
			Status: "requested", ExpiresAt: &expires, TimeSetAt: testNow, Name: &name, PhoneE164: &phone,
		})
		id = row.ID
		return err
	})
	return id
}

// A request holds its time until it expires, whether or not anything has marked it so yet.
// Reading the free times is not what marks it.
func TestExpiredRequestFreesSlot(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	old, waiting := s.request(t, 10, testNow), s.request(t, 14, testNow.Add(time.Second))
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	for hour, status := range map[int]string{12: "declined", 16: "cancelled", 17: "expired"} {
		s.seed(t, s.artist, client, status, on14(hour))
	}

	if got, free := s.starts(t, flash, "2027-01-14", 1), slices.Concat(day(14, 9, 13), day(14, 15, 17)); !slices.Equal(got, free) {
		t.Errorf("got %v, want %v", got, free)
	}
	s.offer(t)
	for _, id := range []uuid.UUID{old, waiting} {
		if row := s.row(t, id); row.Status != "requested" || row.ExpiresAt == nil || row.Revision != 1 {
			t.Errorf("after reading: %s, expires %v, revision %d; want the request as it was", row.Status, row.ExpiresAt, row.Revision)
		}
	}
}

// The days asked for and the horizon are the studio's calendar days: one is 23 hours long
// when Lisbon's clocks go forward and 25 when they go back. Counted as 24, the first would
// let in the Monday's opening at midnight and the second lose the Sunday's last hour.
func TestSlotsClockChangeDays(t *testing.T) {
	s := newSite(t)
	s.settings(t, true, 24, 7)
	flash := s.service(t, map[string]any{"durationMinutes": 60, "bookableOnline": true})
	want[artistBody](t, s.call(t, s.artist, http.MethodPut, artistPath(s.artist),
		artistInput("Rui", rule{6, 1380, 1440}, rule{7, 1320, 1440}, rule{1, 0, 60})), http.StatusOK)
	date := func(m time.Month, d int) time.Time { return time.Date(2027, m, d, 0, 0, 0, 0, time.UTC) }
	spring, autumn := []string{"03-28 21:00", "03-28 21:30", "03-28 22:00"}, []string{"10-31 22:00", "10-31 22:30", "10-31 23:00"}

	for _, c := range []struct {
		name string
		now  time.Time
		from time.Time
		days int
		want []string
	}{
		{"the day of 23 hours", date(time.March, 26), date(time.March, 28), 1, spring},
		{"the day of 25 hours", date(time.October, 28), date(time.October, 31), 1, autumn},
		// The change is on the last day of the horizon, a week after today.
		{"a horizon that ends with 23 hours", date(time.March, 21), date(time.March, 28), 31, spring},
		// 23:30 UTC on the 23rd is already the 24th in Lisbon.
		{"a horizon that ends with 25 hours", time.Date(2027, time.October, 23, 23, 30, 0, 0, time.UTC), date(time.October, 31), 31, autumn},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc := agenda.NewService(rls.New(s.d.Runtime), func() time.Time { return c.now }, nil, nil, nil, nil, nil, agenda.Config{})
			got, err := svc.PublicSlots(context.Background(), s.a.ID, flash, s.artist.id, c.from, c.days)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(utc(got), c.want) {
				t.Errorf("got %v, want %v", utc(got), c.want)
			}
		})
	}
}
