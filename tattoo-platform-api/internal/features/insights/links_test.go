package insights_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/identity/identitytest"
	"tt-platform-api/internal/features/insights"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

const baseURL = "http://app.test"

type site struct {
	server               *echo.Echo
	svc                  *insights.Service
	d                    testdb.DB
	a, b                 sqlc.Tenant
	clientA, clientB     uuid.UUID
	owner, artist, guest string
}

func newSite(t *testing.T) site { return newSiteAt(t, time.Now) }

// newSiteAt is newSite with the insights service on the clock now.
func newSiteAt(t *testing.T, now func() time.Time) site {
	t.Helper()
	ctx := context.Background()
	d := testdb.New(t)
	runtime := jobstest.Runner(t, d.Runtime)
	outbox := mailer.NewOutbox()
	idSvc := identity.NewService(runtime, outbox, identity.Config{PublicBaseURL: baseURL}, time.Now)
	svc := insights.NewService(runtime, now, baseURL)
	s := site{d: d, svc: svc, server: httpx.NewServer(httpx.Deps{
		Env: "dev", Tenancy: tenancy.NewService(runtime), Identity: idSvc, Outbox: outbox,
		Insights: insights.NewHandler(svc, false),
	})}
	q := sqlc.New(d.Owner)
	mk := func(slug string) sqlc.Tenant {
		tn, err := q.CreateTenant(ctx, sqlc.CreateTenantParams{Slug: slug, Name: slug, DefaultLocale: "pt-PT"})
		if err != nil {
			t.Fatal(err)
		}
		return tn
	}
	s.a, s.b = mk("alpha"), mk("bravo")
	client := func(tn sqlc.Tenant) uuid.UUID {
		var id uuid.UUID
		if err := rls.New(d.Owner).WithTenant(ctx, rls.System(tn.ID), func(q *sqlc.Queries) error {
			c, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: tn.ID, Name: "Ana"})
			id = c.ID
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	s.clientA, s.clientB = client(s.a), client(s.b)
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
	s.owner = identitytest.SignIn(t, d, idSvc, outbox, "owner@alpha.test")
	s.artist = identitytest.SignIn(t, d, idSvc, outbox, "artist@alpha.test")
	s.guest = identitytest.SignIn(t, d, idSvc, outbox, "guest@alpha.test")
	return s
}

func (s site) call(t *testing.T, method, path, session string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(context.Background(), method, path, nil)
	if session != "" {
		r.Header.Set("Cookie", "tp_session="+session)
		r.Header.Set("X-Tp-Tenant", s.a.ID.String())
	}
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	return rec
}

// mint returns the raw token of a new link for client, through the staff endpoint.
func (s site) mint(t *testing.T, client uuid.UUID) string {
	t.Helper()
	rec := s.call(t, http.MethodPost, "/clients/"+client.String()+"/link", s.owner)
	var b struct{ URL string }
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &b) != nil || !strings.HasPrefix(b.URL, baseURL+"/c/") {
		t.Fatalf("mint: %d %s", rec.Code, rec.Body)
	}
	return strings.TrimPrefix(b.URL, baseURL+"/c/")
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var b struct{ Code, Message string }
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &b) != nil || b.Code != code || b.Message == "" {
		t.Fatalf("got %d %s; want %d %q", rec.Code, rec.Body, status, code)
	}
}

func TestMintAndFollowLink(t *testing.T) {
	s := newSite(t)
	raw := s.mint(t, s.clientA)
	rec := s.call(t, http.MethodGet, "/c/"+raw, "")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/alpha" {
		t.Fatalf("follow: %d to %q, want 303 to /alpha", rec.Code, rec.Header().Get("Location"))
	}
	if got := rec.Header().Get("Referrer-Policy"); got != "same-origin" {
		t.Errorf("Referrer-Policy = %q", got)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies = %v, want one", cookies)
	}
	c := cookies[0]
	if c.Name != "tp_c" || c.Value != raw || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.MaxAge != 15552000 {
		t.Errorf("cookie = %+v", c)
	}
	if c.Secure {
		t.Errorf("cookie is Secure in dev")
	}
	v, ok, err := s.svc.Resolve(context.Background(), raw)
	if err != nil || !ok || v.StudioID != s.a.ID || v.ClientID != s.clientA || v.LinkCreated.IsZero() {
		t.Fatalf("Resolve = %+v %v %v", v, ok, err)
	}
}

func TestFollowUnknownRevokedMalformedSame(t *testing.T) {
	s := newSite(t)
	revoked := s.mint(t, s.clientA)
	if rec := s.call(t, http.MethodPost, "/clients/"+s.clientA.String()+"/link/revoke", s.owner); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", rec.Code, rec.Body)
	}
	var first []byte
	for _, tok := range []string{revoked, strings.Repeat("A", 43), "not-a-token"} {
		rec := s.call(t, http.MethodGet, "/c/"+tok, "")
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
			t.Fatalf("%q: %d to %q, want 303 to /", tok, rec.Code, rec.Header().Get("Location"))
		}
		if rec.Header().Get("Set-Cookie") != "" {
			t.Errorf("%q set a cookie: %q", tok, rec.Header().Get("Set-Cookie"))
		}
		if first == nil {
			first = rec.Body.Bytes()
		} else if !bytes.Equal(first, rec.Body.Bytes()) {
			t.Errorf("%q body differs", tok)
		}
	}
}

func TestRevokedCookieStopsResolving(t *testing.T) {
	s := newSite(t)
	raw := s.mint(t, s.clientA)
	other := s.mint(t, s.clientA)
	cookie := s.call(t, http.MethodGet, "/c/"+raw, "").Result().Cookies()[0].Value
	if _, ok, err := s.svc.Resolve(context.Background(), cookie); err != nil || !ok {
		t.Fatalf("before revoke: %v %v", ok, err)
	}
	if rec := s.call(t, http.MethodPost, "/clients/"+s.clientA.String()+"/link/revoke", s.owner); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", rec.Code, rec.Body)
	}
	for _, tok := range []string{cookie, other} {
		if _, ok, err := s.svc.Resolve(context.Background(), tok); err != nil || ok {
			t.Errorf("after revoke: ok=%v err=%v, want false", ok, err)
		}
	}
}

func TestMintForOtherStudiosClient(t *testing.T) {
	s := newSite(t)
	wantError(t, s.call(t, http.MethodPost, "/clients/"+s.clientB.String()+"/link", s.owner), http.StatusNotFound, "client_not_found")
	wantError(t, s.call(t, http.MethodPost, "/clients/"+uuid.NewString()+"/link", s.owner), http.StatusNotFound, "client_not_found")
	wantError(t, s.call(t, http.MethodPost, "/clients/"+s.clientB.String()+"/link/revoke", s.owner), http.StatusNotFound, "client_not_found")
}

func TestRevokeDoesNotTouchOtherStudios(t *testing.T) {
	s := newSite(t)
	ctx := context.Background()
	rawB, err := s.svc.MintLink(ctx, rls.System(s.b.ID), s.clientB)
	if err != nil {
		t.Fatal(err)
	}
	s.mint(t, s.clientA)
	if rec := s.call(t, http.MethodPost, "/clients/"+s.clientA.String()+"/link/revoke", s.owner); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d", rec.Code)
	}
	if _, ok, _ := s.svc.Resolve(ctx, rawB); !ok {
		t.Error("another studio's link was revoked")
	}
}

func TestGuestCannotMint(t *testing.T) {
	s := newSite(t)
	wantError(t, s.call(t, http.MethodPost, "/clients/"+s.clientA.String()+"/link", s.guest), http.StatusForbidden, "forbidden_for_guest")
	wantError(t, s.call(t, http.MethodPost, "/clients/"+s.clientA.String()+"/link/revoke", s.guest), http.StatusForbidden, "forbidden_for_guest")
	if rec := s.call(t, http.MethodPost, "/clients/"+s.clientA.String()+"/link", s.artist); rec.Code != http.StatusCreated {
		t.Errorf("artist mint: %d %s", rec.Code, rec.Body)
	}
}

func TestRawTokenNotStored(t *testing.T) {
	s := newSite(t)
	raw := s.mint(t, s.clientA)
	var n int
	var hash []byte
	rows, err := s.d.Owner.Query(context.Background(), `SELECT token_hash FROM client_links`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		n++
		if err := rows.Scan(&hash); err != nil {
			t.Fatal(err)
		}
	}
	sum := sha256.Sum256([]byte(raw))
	if n != 1 || !bytes.Equal(hash, sum[:]) {
		t.Fatalf("rows = %d, hash = %x, want one row holding sha256(raw) = %x", n, hash, sum)
	}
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
