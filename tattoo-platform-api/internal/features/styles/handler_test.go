package styles_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/identity/identitytest"
	"tt-platform-api/internal/features/styles"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

type site struct {
	server               *echo.Echo
	a                    sqlc.Tenant
	owner, artist, guest string
}

func newSite(t *testing.T) site {
	t.Helper()
	ctx := context.Background()
	d := testdb.New(t)
	runtime := jobstest.Runner(t, d.Runtime)
	outbox := mailer.NewOutbox()
	idSvc := identity.NewService(runtime, outbox, identity.Config{PublicBaseURL: "http://app.test"}, time.Now)
	svc := styles.NewService(runtime)
	tenSvc := tenancy.NewService(runtime)
	s := site{server: httpx.NewServer(httpx.Deps{
		Env: "dev", Tenancy: tenSvc, Identity: idSvc, Outbox: outbox,
		Styles: styles.NewHandler(svc, tenSvc),
	})}
	s.a = tenant(t, d, "alpha")
	q := sqlc.New(d.Owner)
	member := func(email, role string) uuid.UUID {
		id, err := q.EnsureUserByEmail(ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := q.CreateMembership(ctx, sqlc.CreateMembershipParams{UserID: id, TenantID: s.a.ID, Role: role}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	member("owner@alpha.test", "owner")
	member("artist@alpha.test", "artist")
	activeGuest(t, d, s.a, member("guest@alpha.test", "guest"))
	if err := svc.EnsureDefaultStyles(ctx, s.a.ID, "en"); err != nil {
		t.Fatal(err)
	}
	s.owner = identitytest.SignIn(t, d, idSvc, outbox, "owner@alpha.test")
	s.artist = identitytest.SignIn(t, d, idSvc, outbox, "artist@alpha.test")
	s.guest = identitytest.SignIn(t, d, idSvc, outbox, "guest@alpha.test")
	return s
}

func (s site) call(t *testing.T, method, path, session string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body != nil {
		b, _ := json.Marshal(body)
		r = httptest.NewRequestWithContext(context.Background(), method, path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequestWithContext(context.Background(), method, path, nil)
	}
	if session != "" {
		r.Header.Set("Cookie", "tp_session="+session)
		r.Header.Set("X-Tp-Tenant", s.a.ID.String())
	}
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	return rec
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var b struct{ Code, Message string }
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &b) != nil || b.Code != code || b.Message == "" {
		t.Fatalf("got %d %s; want %d %q", rec.Code, rec.Body, status, code)
	}
}

type styleBody struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Position int       `json:"position"`
	Archived bool      `json:"archived"`
}

type listBody struct {
	Items []styleBody `json:"items"`
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return v
}

func TestArtistCannotCreateStyle(t *testing.T) {
	s := newSite(t)
	wantError(t, s.call(t, http.MethodPost, "/styles", s.artist, map[string]any{"name": "Dotwork"}), http.StatusForbidden, "owner_only")
	wantError(t, s.call(t, http.MethodPatch, "/styles/"+uuid.NewString(), s.artist, map[string]any{"name": "x"}), http.StatusForbidden, "owner_only")
	wantError(t, s.call(t, http.MethodPost, "/styles/"+uuid.NewString()+"/archive", s.artist, nil), http.StatusForbidden, "owner_only")
}

func TestGuestListStylesForbidden(t *testing.T) {
	s := newSite(t)
	wantError(t, s.call(t, http.MethodGet, "/styles", s.guest, nil), http.StatusForbidden, "forbidden_for_guest")
}

// The owner's round trip, and the error codes of each refusal.
func TestStylesOverHTTP(t *testing.T) {
	s := newSite(t)
	rec := s.call(t, http.MethodGet, "/styles", s.artist, nil)
	if rec.Code != http.StatusOK || len(decode[listBody](t, rec).Items) != 10 {
		t.Fatalf("artist list: %d %s", rec.Code, rec.Body)
	}

	rec = s.call(t, http.MethodPost, "/styles", s.owner, map[string]any{"name": " Dotwork "})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	created := decode[styleBody](t, rec)
	if created.Name != "Dotwork" || created.Position != 10 || created.Archived {
		t.Fatalf("created = %+v, want Dotwork at 10", created)
	}
	wantError(t, s.call(t, http.MethodPost, "/styles", s.owner, map[string]any{"name": "dotwork"}), http.StatusUnprocessableEntity, "style_name_taken")
	wantError(t, s.call(t, http.MethodPost, "/styles", s.owner, map[string]any{"name": ""}), http.StatusUnprocessableEntity, "invalid_style_name")

	rec = s.call(t, http.MethodPatch, "/styles/"+created.ID.String(), s.owner, map[string]any{"name": "Dot work", "position": 0})
	if rec.Code != http.StatusOK {
		t.Fatalf("update: %d %s", rec.Code, rec.Body)
	}
	if u := decode[styleBody](t, rec); u.Name != "Dot work" || u.Position != 0 {
		t.Fatalf("updated = %+v", u)
	}
	wantError(t, s.call(t, http.MethodPatch, "/styles/"+created.ID.String(), s.owner, map[string]any{"name": "fineline"}), http.StatusUnprocessableEntity, "style_name_taken")
	wantError(t, s.call(t, http.MethodPatch, "/styles/"+created.ID.String(), s.owner, map[string]any{"position": -1}), http.StatusUnprocessableEntity, "invalid_style_position")
	wantError(t, s.call(t, http.MethodPatch, "/styles/"+uuid.NewString(), s.owner, map[string]any{"name": "x"}), http.StatusNotFound, "style_not_found")

	for range 2 { // archiving twice changes nothing
		rec = s.call(t, http.MethodPost, "/styles/"+created.ID.String()+"/archive", s.owner, nil)
		if rec.Code != http.StatusOK || !decode[styleBody](t, rec).Archived {
			t.Fatalf("archive: %d %s", rec.Code, rec.Body)
		}
	}
	wantError(t, s.call(t, http.MethodPost, "/styles/"+uuid.NewString()+"/archive", s.owner, nil), http.StatusNotFound, "style_not_found")
	if n := len(decode[listBody](t, s.call(t, http.MethodGet, "/styles", s.owner, nil)).Items); n != 10 {
		t.Errorf("active list has %d, want 10", n)
	}
	if n := len(decode[listBody](t, s.call(t, http.MethodGet, "/styles?archived=true", s.owner, nil)).Items); n != 11 {
		t.Errorf("list with archived has %d, want 11", n)
	}
}

// The owner brings an archived style back, unless that would be a 41st active style.
func TestRestoreStyle(t *testing.T) {
	s := newSite(t)
	create := func(name string) styleBody {
		t.Helper()
		rec := s.call(t, http.MethodPost, "/styles", s.owner, map[string]any{"name": name})
		if rec.Code != http.StatusCreated {
			t.Fatalf("create %s: %d %s", name, rec.Code, rec.Body)
		}
		return decode[styleBody](t, rec)
	}
	post := func(session string, id uuid.UUID, action string) *httptest.ResponseRecorder {
		t.Helper()
		return s.call(t, http.MethodPost, "/styles/"+id.String()+"/"+action, session, nil)
	}
	active := func() int {
		t.Helper()
		return len(decode[listBody](t, s.call(t, http.MethodGet, "/styles", s.owner, nil)).Items)
	}

	dot := create("Dotwork")
	if rec := post(s.owner, dot.ID, "archive"); rec.Code != http.StatusOK {
		t.Fatalf("archive: %d %s", rec.Code, rec.Body)
	}
	wantError(t, post(s.artist, dot.ID, "restore"), http.StatusForbidden, "owner_only")
	wantError(t, post(s.guest, dot.ID, "restore"), http.StatusForbidden, "owner_only")
	wantError(t, post(s.owner, uuid.New(), "restore"), http.StatusNotFound, "style_not_found")
	if n := active(); n != 10 {
		t.Fatalf("active = %d before the restore, want 10", n)
	}
	for range 2 { // restoring an active style changes nothing
		rec := post(s.owner, dot.ID, "restore")
		if rec.Code != http.StatusOK {
			t.Fatalf("restore: %d %s", rec.Code, rec.Body)
		}
		if got := decode[styleBody](t, rec); got.ID != dot.ID || got.Name != "Dotwork" || got.Position != dot.Position || got.Archived {
			t.Fatalf("restored = %+v, want Dotwork active at %d", got, dot.Position)
		}
	}
	if n := active(); n != 11 {
		t.Fatalf("active = %d after the restore, want 11", n)
	}

	// With 40 active, an archived style cannot come back; an active one still answers 200.
	if rec := post(s.owner, dot.ID, "archive"); rec.Code != http.StatusOK {
		t.Fatalf("archive: %d %s", rec.Code, rec.Body)
	}
	var last styleBody
	for i := 10; i < 40; i++ {
		last = create(fmt.Sprintf("Estilo %d", i))
	}
	wantError(t, post(s.owner, dot.ID, "restore"), http.StatusUnprocessableEntity, "too_many_styles")
	if rec := post(s.owner, last.ID, "restore"); rec.Code != http.StatusOK || decode[styleBody](t, rec).Archived {
		t.Fatalf("restoring an active style at the cap: %d %s", rec.Code, rec.Body)
	}
	if rec := post(s.owner, last.ID, "archive"); rec.Code != http.StatusOK {
		t.Fatalf("archive: %d %s", rec.Code, rec.Body)
	}
	if rec := post(s.owner, dot.ID, "restore"); rec.Code != http.StatusOK || decode[styleBody](t, rec).Archived {
		t.Fatalf("restore with room again: %d %s", rec.Code, rec.Body)
	}
}

func TestPublicStylesHidesArchived(t *testing.T) {
	s := newSite(t)
	list := decode[listBody](t, s.call(t, http.MethodGet, "/styles", s.owner, nil)).Items
	if rec := s.call(t, http.MethodPost, "/styles/"+list[0].ID.String()+"/archive", s.owner, nil); rec.Code != http.StatusOK {
		t.Fatalf("archive: %d %s", rec.Code, rec.Body)
	}
	rec := s.call(t, http.MethodGet, "/public/studios/Alpha/styles", "", nil) // no session, any case
	if rec.Code != http.StatusOK {
		t.Fatalf("public list: %d %s", rec.Code, rec.Body)
	}
	got := decode[listBody](t, rec).Items
	if len(got) != 9 || got[0].Name != "Blackwork" {
		t.Fatalf("public list = %+v, want 9 starting at Blackwork", got)
	}
	if bytes.Contains(rec.Body.Bytes(), []byte("archived")) || bytes.Contains(rec.Body.Bytes(), []byte("position")) {
		t.Errorf("public list leaks fields: %s", rec.Body)
	}
	wantError(t, s.call(t, http.MethodGet, "/public/studios/nope/styles", "", nil), http.StatusNotFound, "studio_not_found")
}

// activeGuest gives user a confirmed spot from yesterday to tomorrow in tn.
func activeGuest(t *testing.T, d testdb.DB, tn sqlc.Tenant, user uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	sys := rls.New(d.Owner)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	var spot uuid.UUID
	if err := sys.WithTenant(ctx, rls.System(tn.ID), func(q *sqlc.Queries) error {
		sp, err := q.CreateGuestSpot(ctx, sqlc.CreateGuestSpotParams{
			TenantID: tn.ID, UserID: user, GuestName: "Guest", StartsOn: today.AddDate(0, 0, -1), EndsOn: today.AddDate(0, 0, 1),
		})
		spot = sp.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := sys.WithTenant(ctx, rls.Scope{TenantID: tn.ID, UserID: user, Role: rls.RoleGuestInactive}, func(q *sqlc.Queries) error {
		_, err := q.AcceptGuestSpot(ctx, spot)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
