package guests_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/guests"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/identity/identitytest"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// apiFixture is the real server over a migrated database, with sessions from identity.
type apiFixture struct {
	svcFixture
	server *echo.Echo
	idSvc  *identity.Service
	links  *mailer.Outbox // sign-in links; invitations go to svcFixture.outbox
}

func newAPIFixture(t *testing.T) apiFixture {
	t.Helper()
	return newAPIFixtureWith(t, nil)
}

func newAPIFixtureWith(t *testing.T, mail mailer.Mailer) apiFixture {
	t.Helper()
	d := testdb.New(t)
	sf := newSvcFixtureWith(t, d, mail)
	links := mailer.NewOutbox()
	runtime := jobstest.Runner(t, d.Runtime)
	idSvc := identity.NewService(runtime, links, identity.Config{PublicBaseURL: baseURL}, func() time.Time { return *sf.now })
	e := httpx.NewServer(httpx.Deps{
		Env:      "dev",
		Tenancy:  tenancy.NewService(runtime),
		Identity: idSvc,
		Guests:   guests.NewHandler(sf.svc),
		Outbox:   links,
	})
	return apiFixture{svcFixture: sf, server: e, idSvc: idSvc, links: links}
}

// session signs email in and returns the raw session token.
func (f apiFixture) session(t *testing.T, email string) string {
	t.Helper()
	return identitytest.SignIn(t, f.d, f.idSvc, f.links, email)
}

// call sends method path with body as JSON, the session cookie and, unless studio is
// "", the X-Tp-Tenant header.
func (f apiFixture) call(t *testing.T, method, path, session, studio string, body any) *httptest.ResponseRecorder {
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
	if studio != "" {
		r.Header.Set("X-Tp-Tenant", studio)
	}
	rec := httptest.NewRecorder()
	f.server.ServeHTTP(rec, r)
	return rec
}

func assertError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var b struct{ Code, Message string }
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &b) != nil || b.Code != code || b.Message == "" {
		t.Fatalf("got %d %s; want %d %q", rec.Code, rec.Body, status, code)
	}
}

type spotBody struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"userId"`
	GuestName string    `json:"guestName"`
	Email     string    `json:"email"`
	StartsOn  string    `json:"startsOn"`
	EndsOn    string    `json:"endsOn"`
	Status    string    `json:"status"`
	Announce  bool      `json:"announce"`
	Access    string    `json:"access"`
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return v
}

func inviteBody(email string) map[string]any {
	return map[string]any{"email": email, "guestName": "Rui", "startsOn": "2026-10-12", "endsOn": "2026-10-20", "announce": true}
}

// studio is a studio with an owner and an artist, both signed in.
type studio struct {
	tn                    sqlc.Tenant
	id                    string // the X-Tp-Tenant value
	owner, artist         tenancy.Principal
	ownerSess, artistSess string
}

func (f apiFixture) studio(t *testing.T) studio {
	t.Helper()
	tn := f.tenant(t, "ink-house", "Ink House", "pt-PT")
	s := studio{tn: tn, id: tn.ID.String()}
	s.owner = f.member(t, "owner@ink.test", tn, "owner")
	s.artist = f.member(t, "artist@ink.test", tn, "artist")
	s.ownerSess = f.session(t, "owner@ink.test")
	s.artistSess = f.session(t, "artist@ink.test")
	return s
}

func TestInviteGuestAPI(t *testing.T) {
	f := newAPIFixture(t)
	s := f.studio(t)

	rec := f.call(t, http.MethodPost, "/guest-spots", s.ownerSess, s.id, inviteBody(" Rui@X.test "))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	got := decode[struct {
		Spot      spotBody `json:"spot"`
		EmailSent bool     `json:"emailSent"`
	}](t, rec)
	if !got.EmailSent || got.Spot.Email != "rui@x.test" || got.Spot.Status != "invited" || got.Spot.Access != "upcoming" ||
		got.Spot.StartsOn != "2026-10-12" || got.Spot.EndsOn != "2026-10-20" || !got.Spot.Announce || got.Spot.GuestName != "Rui" {
		t.Fatalf("body = %+v", got)
	}

	assertError(t, f.call(t, http.MethodPost, "/guest-spots", s.artistSess, s.id, inviteBody("eva@x.test")), http.StatusForbidden, "owner_only")
	assertError(t, f.call(t, http.MethodPost, "/guest-spots", s.ownerSess, s.id, inviteBody("artist@ink.test")), http.StatusConflict, "already_member")

	bad := inviteBody("eva@x.test")
	bad["endsOn"] = "2026-10-11"
	assertError(t, f.call(t, http.MethodPost, "/guest-spots", s.ownerSess, s.id, bad), http.StatusUnprocessableEntity, "invalid_dates")
	bad = inviteBody("eva@x.test")
	bad["startsOn"], bad["endsOn"] = "2027-12-01", "2027-12-02"
	assertError(t, f.call(t, http.MethodPost, "/guest-spots", s.ownerSess, s.id, bad), http.StatusUnprocessableEntity, "invalid_dates")
	assertError(t, f.call(t, http.MethodPost, "/guest-spots", s.ownerSess, s.id, inviteBody("not-an-email")), http.StatusUnprocessableEntity, "invalid_email")
	bad = inviteBody("eva@x.test")
	bad["guestName"] = " "
	assertError(t, f.call(t, http.MethodPost, "/guest-spots", s.ownerSess, s.id, bad), http.StatusUnprocessableEntity, "invalid_guest_name")
	bad = inviteBody("eva@x.test")
	bad["guestName"] = "Eva\x00"
	assertError(t, f.call(t, http.MethodPost, "/guest-spots", s.ownerSess, s.id, bad), http.StatusUnprocessableEntity, "invalid_guest_name")
	assertError(t, f.call(t, http.MethodPost, "/guest-spots", s.ownerSess, s.id, inviteBody("eva\x00@x.test")), http.StatusUnprocessableEntity, "invalid_email")
	// A missing or zero date never reaches the database as year 1.
	for _, drop := range []string{"startsOn", "endsOn"} {
		bad = inviteBody("eva@x.test")
		delete(bad, drop)
		assertError(t, f.call(t, http.MethodPost, "/guest-spots", s.ownerSess, s.id, bad), http.StatusUnprocessableEntity, "invalid_dates")
		bad = inviteBody("eva@x.test")
		bad[drop] = "0001-01-01"
		assertError(t, f.call(t, http.MethodPost, "/guest-spots", s.ownerSess, s.id, bad), http.StatusUnprocessableEntity, "invalid_dates")
	}
	// A spot that ended before today, in the studio's time zone (testNow is 15 October).
	bad = inviteBody("eva@x.test")
	bad["startsOn"], bad["endsOn"] = "2026-10-01", "2026-10-14"
	assertError(t, f.call(t, http.MethodPost, "/guest-spots", s.ownerSess, s.id, bad), http.StatusUnprocessableEntity, "invalid_dates")

	assertError(t, f.call(t, http.MethodPost, "/guest-spots", "", s.id, inviteBody("eva@x.test")), http.StatusUnauthorized, "unauthenticated")
	if n := f.spotCount(t, s.tn.ID); n != 1 {
		t.Fatalf("spots = %d, want only the first", n)
	}
}

func TestInviteGuestAPIEmailFailure(t *testing.T) {
	f := newAPIFixtureWith(t, failingMailer{})
	s := f.studio(t)
	rec := f.call(t, http.MethodPost, "/guest-spots", s.ownerSess, s.id, inviteBody("rui@x.test"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if got := decode[struct {
		EmailSent *bool `json:"emailSent"`
	}](t, rec); got.EmailSent == nil || *got.EmailSent {
		t.Fatalf("emailSent = %v, want false: %s", got.EmailSent, rec.Body)
	}
}

// TestInviteGuestStaleTab is the stale-tab rule end to end, on a real write: a tab
// rendered for another studio is refused before anything is written.
func TestInviteGuestStaleTab(t *testing.T) {
	f := newAPIFixture(t)
	s := f.studio(t)
	assertError(t, f.call(t, http.MethodPost, "/guest-spots", s.ownerSess, uuid.NewString(), inviteBody("rui@x.test")), http.StatusConflict, "studio_changed")
	assertError(t, f.call(t, http.MethodPost, "/guest-spots", s.ownerSess, "", inviteBody("rui@x.test")), http.StatusBadRequest, "studio_header_required")
	if n := f.spotCount(t, s.tn.ID); n != 0 {
		t.Fatalf("spots = %d after stale-tab writes, want 0", n)
	}
	if n := f.count(t, `SELECT count(*) FROM users WHERE email = 'rui@x.test'`); n != 0 {
		t.Fatalf("a stale-tab invite created the user")
	}
}

func TestAcceptAndCancelAPI(t *testing.T) {
	f := newAPIFixture(t)
	s := f.studio(t)
	spot := f.invite(t, s.owner, "rui@x.test", on(10, 12), on(10, 20))
	other := f.invite(t, s.owner, "eva@x.test", on(10, 12), on(10, 20))
	guestSess := f.session(t, "rui@x.test")
	accept := func(sess, studio string, id uuid.UUID) *httptest.ResponseRecorder {
		return f.call(t, http.MethodPost, "/guest-spots/"+id.String()+"/accept", sess, studio, nil)
	}
	cancel := func(sess, studio string, id uuid.UUID) *httptest.ResponseRecorder {
		return f.call(t, http.MethodPost, "/guest-spots/"+id.String()+"/cancel", sess, studio, nil)
	}

	// The guest sees only their own spot, while not yet active.
	rec := f.call(t, http.MethodGet, "/guest-spots", guestSess, "", nil)
	list := decode[struct {
		Items []spotBody `json:"items"`
		Total int        `json:"total"`
	}](t, rec)
	if rec.Code != http.StatusOK || list.Total != 1 || len(list.Items) != 1 || list.Items[0].ID != spot.ID {
		t.Fatalf("guest list %d: %s", rec.Code, rec.Body)
	}
	rec = f.call(t, http.MethodGet, "/guest-spots", s.ownerSess, "", nil)
	if list = decode[struct {
		Items []spotBody `json:"items"`
		Total int        `json:"total"`
	}](t, rec); list.Total != 2 {
		t.Fatalf("owner list: %s", rec.Body)
	}
	assertError(t, f.call(t, http.MethodGet, "/guest-spots", "", "", nil), http.StatusUnauthorized, "unauthenticated")

	assertError(t, accept(guestSess, "", spot.ID), http.StatusBadRequest, "studio_header_required")
	assertError(t, accept(guestSess, uuid.NewString(), spot.ID), http.StatusConflict, "studio_changed")
	assertError(t, accept(s.ownerSess, s.id, spot.ID), http.StatusForbidden, "forbidden")
	assertError(t, accept(guestSess, s.id, other.ID), http.StatusNotFound, "guest_spot_not_found")
	rec = accept(guestSess, s.id, spot.ID)
	if got := decode[spotBody](t, rec); rec.Code != http.StatusOK || got.Status != "confirmed" || got.Access != "active" {
		t.Fatalf("accept %d: %s", rec.Code, rec.Body)
	}
	assertError(t, accept(guestSess, s.id, spot.ID), http.StatusConflict, "spot_not_invited")

	assertError(t, cancel(s.artistSess, s.id, spot.ID), http.StatusForbidden, "owner_only")
	assertError(t, cancel(s.ownerSess, s.id, uuid.New()), http.StatusNotFound, "guest_spot_not_found")
	rec = cancel(s.ownerSess, s.id, spot.ID)
	if got := decode[spotBody](t, rec); rec.Code != http.StatusOK || got.Status != "cancelled" || got.Access != "cancelled" {
		t.Fatalf("cancel %d: %s", rec.Code, rec.Body)
	}
	assertError(t, accept(guestSess, s.id, spot.ID), http.StatusConflict, "spot_not_invited")
}

func TestStudioSettingsAPI(t *testing.T) {
	f := newAPIFixture(t)
	s := f.studio(t)

	rec := f.call(t, http.MethodGet, "/studio/settings", s.ownerSess, "", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != `{"guestAccessDaysAfter":7,"guestAccessDaysBefore":14,"timeZone":"Europe/Lisbon"}`+"\n" {
		t.Fatalf("get %d: %q", rec.Code, rec.Body)
	}
	assertError(t, f.call(t, http.MethodGet, "/studio/settings", s.artistSess, "", nil), http.StatusForbidden, "owner_only")

	body := map[string]any{"guestAccessDaysBefore": 61, "guestAccessDaysAfter": 7, "timeZone": "Europe/Lisbon"}
	assertError(t, f.call(t, http.MethodPatch, "/studio/settings", s.ownerSess, s.id, body), http.StatusUnprocessableEntity, "invalid_settings")
	body = map[string]any{"guestAccessDaysBefore": 14, "guestAccessDaysAfter": 7, "timeZone": "Mars/Base"}
	assertError(t, f.call(t, http.MethodPatch, "/studio/settings", s.ownerSess, s.id, body), http.StatusUnprocessableEntity, "invalid_settings")
	// All three are required: a missing or null day count is refused, never read as 0.
	for _, body := range []map[string]any{
		{"guestAccessDaysAfter": 7, "timeZone": "Europe/Lisbon"},
		{"guestAccessDaysBefore": 14, "timeZone": "Europe/Lisbon"},
		{"guestAccessDaysBefore": nil, "guestAccessDaysAfter": 7, "timeZone": "Europe/Lisbon"},
		{"guestAccessDaysBefore": 14, "guestAccessDaysAfter": nil, "timeZone": "Europe/Lisbon"},
		{"guestAccessDaysBefore": 14, "guestAccessDaysAfter": 7},
	} {
		assertError(t, f.call(t, http.MethodPatch, "/studio/settings", s.ownerSess, s.id, body), http.StatusUnprocessableEntity, "invalid_settings")
	}
	if rec := f.call(t, http.MethodGet, "/studio/settings", s.ownerSess, "", nil); rec.Body.String() != `{"guestAccessDaysAfter":7,"guestAccessDaysBefore":14,"timeZone":"Europe/Lisbon"}`+"\n" {
		t.Fatalf("refused patches changed the settings: %q", rec.Body)
	}
	body = map[string]any{"guestAccessDaysBefore": 30, "guestAccessDaysAfter": 10, "timeZone": "Europe/Madrid"}
	assertError(t, f.call(t, http.MethodPatch, "/studio/settings", s.artistSess, s.id, body), http.StatusForbidden, "owner_only")
	rec = f.call(t, http.MethodPatch, "/studio/settings", s.ownerSess, s.id, body)
	if rec.Code != http.StatusOK || rec.Body.String() != `{"guestAccessDaysAfter":10,"guestAccessDaysBefore":30,"timeZone":"Europe/Madrid"}`+"\n" {
		t.Fatalf("patch %d: %q", rec.Code, rec.Body)
	}

	// A session to come holds the zone, and says so; the other settings can still change.
	err := rls.New(f.d.Owner).WithTenant(context.Background(), rls.System(s.tn.ID), func(q *sqlc.Queries) error {
		name, email := "Ana", "ana@x.test"
		start := time.Date(2100, 1, 4, 10, 0, 0, 0, time.UTC)
		expires := start.Add(-2 * time.Hour)
		_, err := q.CreateAppointment(context.Background(), sqlc.CreateAppointmentParams{
			TenantID: s.tn.ID, ArtistUserID: s.artist.UserID, ServiceName: "Flash", StartsAt: start, EndsAt: start.Add(time.Hour),
			Status: "requested", ExpiresAt: &expires, TimeSetAt: start, Name: &name, Email: &email,
		})
		return err
	})
	if err != nil {
		t.Fatalf("create appointment: %v", err)
	}
	body["timeZone"] = "Europe/Lisbon"
	assertError(t, f.call(t, http.MethodPatch, "/studio/settings", s.ownerSess, s.id, body), http.StatusUnprocessableEntity, "time_zone_in_use")
	body = map[string]any{"guestAccessDaysBefore": 1, "guestAccessDaysAfter": 2, "timeZone": "Europe/Madrid"}
	if rec := f.call(t, http.MethodPatch, "/studio/settings", s.ownerSess, s.id, body); rec.Code != http.StatusOK {
		t.Fatalf("the same zone with a session to come: %d %s", rec.Code, rec.Body)
	}
}
