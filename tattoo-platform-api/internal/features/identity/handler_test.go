package identity_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/clients"
	"tt-platform-api/internal/features/guests"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/i18n"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
)

// server is the full HTTP server over f, plus a /probe route that reports the
// principal the middleware set, which is what every tenant handler trusts.
func (f fixture) server(t *testing.T, env string) *echo.Echo {
	t.Helper()
	runtime := rls.New(f.d.Runtime)
	e := httpx.NewServer(httpx.Deps{
		Env:      env,
		Tenancy:  tenancy.NewService(runtime),
		Identity: f.svc,
		Clients:  clients.NewHandler(clients.NewService(runtime, time.Now)),
		Guests:   guests.NewHandler(f.guests),
		Outbox:   f.outbox,
	})
	e.GET("/probe", func(c *echo.Context) error {
		p, ok := tenancy.PrincipalFrom(c.Request().Context())
		return c.JSON(http.StatusOK, map[string]any{
			"ok": ok, "user": p.UserID, "tenant": p.TenantID, "role": p.Role, "guestActive": p.GuestActive,
		})
	})
	return e
}

type req struct {
	method, path, body string
	header             map[string]string
}

func do(e http.Handler, r req) *httptest.ResponseRecorder {
	var body *bytes.Reader
	if r.body != "" {
		body = bytes.NewReader([]byte(r.body))
	} else {
		body = bytes.NewReader(nil)
	}
	hr := httptest.NewRequestWithContext(context.Background(), r.method, r.path, body)
	if r.body != "" {
		hr.Header.Set("Content-Type", "application/json")
	}
	for k, v := range r.header {
		hr.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, hr)
	return rec
}

func withCookie(raw string) map[string]string {
	return map[string]string{"Cookie": "tp_session=" + raw}
}

// signIn requests and verifies a link for ana@example.com over HTTP and returns the session cookie value.
func signIn(t *testing.T, f fixture, e http.Handler) string {
	const email = "ana@example.com"
	t.Helper()
	if rec := do(e, req{method: http.MethodPost, path: "/auth/magic-link", body: `{"email":"` + email + `"}`}); rec.Code != http.StatusAccepted {
		t.Fatalf("magic-link: %d %s", rec.Code, rec.Body)
	}
	rec := do(e, req{method: http.MethodPost, path: "/auth/magic-link/verify", body: `{"token":"` + f.linkToken(t, email) + `"}`})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("verify: %d %s", rec.Code, rec.Body)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "tp_session" {
			return c.Value
		}
	}
	t.Fatal("verify set no tp_session cookie")
	return ""
}

func assertError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, status, rec.Body)
	}
	var b struct{ Code, Message string }
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil || b.Code != code || b.Message == "" {
		t.Fatalf("body = %s, want code %q with a message", rec.Body, code)
	}
}

func TestRequestMagicLinkUnknownEmailSameResponse(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	e := f.server(t, "dev")

	for _, body := range []string{
		`{"email":"ana@example.com"}`,
		`{"email":"ghost@example.com"}`,
		`{"email":"nope"}`,
		`{"email":""}`,
		`{"email":"ana@example.com","locale":"xx"}`,
	} {
		rec := do(e, req{method: http.MethodPost, path: "/auth/magic-link", body: body})
		if rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
			t.Errorf("%s: status %d, body %q; want 202 and an empty body", body, rec.Code, rec.Body)
		}
	}
	for _, m := range f.outbox.All() {
		if m.To != "ana@example.com" {
			t.Errorf("sent to %q", m.To)
		}
	}
	if n := len(f.outbox.All()); n != 2 {
		t.Fatalf("outbox has %d messages, want 2 (both to the known address)", n)
	}
}

func TestRequestMagicLinkMalformedBody(t *testing.T) {
	f := newFixture(t)
	e := f.server(t, "dev")
	rec := do(e, req{method: http.MethodPost, path: "/auth/magic-link", body: `{"email":"secret@x.io"`})
	assertError(t, rec, http.StatusBadRequest, "invalid_request")
	if strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("error echoes the input: %s", rec.Body)
	}
}

func TestRequestMagicLinkUsesAcceptLanguage(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	e := f.server(t, "dev")
	rec := do(e, req{method: http.MethodPost, path: "/auth/magic-link", body: `{"email":"ana@example.com"}`, header: map[string]string{"Accept-Language": "es-ES,es;q=0.9"}})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d", rec.Code)
	}
	want, _, _, _ := i18n.Render("es", "login_link", i18n.LoginLinkData{})
	if m, _ := f.outbox.Latest("ana@example.com"); m.Subject != want {
		t.Fatalf("subject %q, want the es subject %q", m.Subject, want)
	}
}

// The caller's address travels from the connection to the stored link, where the
// per-requester limit counts it. httptest connects from 192.0.2.1.
func TestRequestMagicLinkRecordsRequester(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	e := f.server(t, "dev")
	if rec := do(e, req{method: http.MethodPost, path: "/auth/magic-link", body: `{"email":"ana@example.com"}`}); rec.Code != http.StatusAccepted {
		t.Fatalf("status %d", rec.Code)
	}
	if n := f.count(t, `SELECT count(*) FROM magic_links WHERE requested_from = '192.0.2.1'`); n != 1 {
		t.Fatalf("%d links recorded as asked for from 192.0.2.1, want 1", n)
	}
}

func TestRequestMagicLinkMailFailureIs202(t *testing.T) {
	f := newFixtureWithMailer(t, failingMailer{})
	f.user(t, "ana@example.com", nil)
	e := f.server(t, "dev")
	rec := do(e, req{method: http.MethodPost, path: "/auth/magic-link", body: `{"email":"ana@example.com"}`})
	if rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
		t.Fatalf("status %d, body %q; want 202 and an empty body", rec.Code, rec.Body)
	}
}

func TestVerifySetsSessionCookie(t *testing.T) {
	for _, tc := range []struct {
		env    string
		secure bool
	}{{"dev", false}, {"staging", true}, {"prod", true}} {
		t.Run(tc.env, func(t *testing.T) {
			f := newFixture(t)
			f.user(t, "ana@example.com", nil)
			e := f.server(t, tc.env)
			if err := f.svc.RequestLink(context.Background(), "ana@example.com", "", ""); err != nil {
				t.Fatal(err)
			}
			rec := do(e, req{method: http.MethodPost, path: "/auth/magic-link/verify", body: `{"token":"` + f.linkToken(t, "ana@example.com") + `"}`})
			if rec.Code != http.StatusNoContent {
				t.Fatalf("status %d %s", rec.Code, rec.Body)
			}
			sc := rec.Header().Get("Set-Cookie")
			for _, want := range []string{"tp_session=", "Path=/", "Max-Age=2592000", "HttpOnly", "SameSite=Lax"} {
				if !strings.Contains(sc, want) {
					t.Errorf("Set-Cookie %q lacks %q", sc, want)
				}
			}
			if got := strings.Contains(sc, "Secure"); got != tc.secure {
				t.Errorf("Set-Cookie %q: Secure = %v, want %v", sc, got, tc.secure)
			}
		})
	}
}

func TestVerifyInvalidLinkIs401(t *testing.T) {
	f := newFixture(t)
	e := f.server(t, "dev")
	for _, body := range []string{`{"token":"nope"}`, `{"token":""}`} {
		rec := do(e, req{method: http.MethodPost, path: "/auth/magic-link/verify", body: body})
		assertError(t, rec, http.StatusUnauthorized, "invalid_link")
		if rec.Header().Get("Set-Cookie") != "" {
			t.Fatal("failed verify sets a cookie")
		}
	}
}

func TestAuthRequiredEndpointsAre401WithoutSession(t *testing.T) {
	f := newFixture(t)
	e := f.server(t, "dev")
	for _, r := range []req{
		{method: http.MethodGet, path: "/me"},
		{method: http.MethodPut, path: "/me/active-tenant", body: `{"slug":"demo"}`},
		{method: http.MethodPost, path: "/auth/logout"},
		{method: http.MethodGet, path: "/me", header: withCookie("garbage")},
		{method: http.MethodGet, path: "/me", header: map[string]string{"Authorization": "Bearer garbage"}},
	} {
		assertError(t, do(e, r), http.StatusUnauthorized, "unauthenticated")
	}
}

func TestMeWithoutMembership(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	e := f.server(t, "dev")
	raw := signIn(t, f, e)

	rec := do(e, req{method: http.MethodGet, path: "/me", header: withCookie(raw)})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body)
	}
	want := `{"activeTenant":null,"activeTenantId":null,"email":"ana@example.com","locale":null,"memberships":[]}`
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Fatalf("body = %s, want %s", got, want)
	}
}

func TestMeWithMemberships(t *testing.T) {
	f := newFixture(t)
	u := f.user(t, "ana@example.com", ptr("en"))
	zeta := f.tenant(t, "zeta", "es")
	f.member(t, u, zeta, "owner")
	f.member(t, u, f.tenant(t, "alpha", "pt-PT"), "artist")
	e := f.server(t, "dev")
	raw := signIn(t, f, e)

	rec := do(e, req{method: http.MethodGet, path: "/me", header: withCookie(raw)})
	want := `{"activeTenant":{"defaultLocale":"es","name":"ZETA","slug":"zeta"},"activeTenantId":"` + zeta.ID.String() + `","email":"ana@example.com","locale":"en",` +
		`"memberships":[{"role":"owner","tenant":{"defaultLocale":"es","name":"ZETA","slug":"zeta"}},` +
		`{"role":"artist","tenant":{"defaultLocale":"pt-PT","name":"ALPHA","slug":"alpha"}}]}`
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != want {
		t.Fatalf("status %d body = %s, want %s", rec.Code, got, want)
	}
}

func TestSwitchActiveTenantRequiresMembership(t *testing.T) {
	f := newFixture(t)
	u := f.user(t, "ana@example.com", nil)
	first := f.tenant(t, "first", "pt-PT")
	second := f.tenant(t, "second", "pt-PT")
	f.tenant(t, "other", "pt-PT")
	f.member(t, u, first, "owner")
	f.member(t, u, second, "artist")
	e := f.server(t, "dev")
	raw := signIn(t, f, e)

	rec := do(e, req{method: http.MethodPut, path: "/me/active-tenant", body: `{"slug":" SECOND "}`, header: withCookie(raw)})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("switch to a member studio: %d %s", rec.Code, rec.Body)
	}
	p := probe(t, e, withCookie(raw))
	if p.Tenant != second.ID || p.Role != "artist" {
		t.Fatalf("principal after switch = %+v, want tenant %v role artist", p, second.ID)
	}

	for _, slug := range []string{"other", "ghost"} {
		rec = do(e, req{method: http.MethodPut, path: "/me/active-tenant", body: `{"slug":"` + slug + `"}`, header: withCookie(raw)})
		assertError(t, rec, http.StatusForbidden, "not_a_member")
	}
	if p := probe(t, e, withCookie(raw)); p.Tenant != second.ID {
		t.Fatalf("a rejected switch changed the active tenant to %v", p.Tenant)
	}
}

type probeResult struct {
	OK          bool      `json:"ok"`
	User        uuid.UUID `json:"user"`
	Tenant      uuid.UUID `json:"tenant"`
	Role        string    `json:"role"`
	GuestActive bool      `json:"guestActive"`
}

func probe(t *testing.T, e http.Handler, header map[string]string) probeResult {
	t.Helper()
	rec := do(e, req{method: http.MethodGet, path: "/probe", header: header})
	var p probeResult
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &p) != nil {
		t.Fatalf("probe: %d %s", rec.Code, rec.Body)
	}
	return p
}

func TestBearerTokenAuthenticates(t *testing.T) {
	f := newFixture(t)
	u := f.user(t, "ana@example.com", nil)
	tn := f.tenant(t, "demo", "pt-PT")
	f.member(t, u, tn, "owner")
	e := f.server(t, "dev")
	raw := signIn(t, f, e)

	bearer := map[string]string{"Authorization": "Bearer " + raw}
	rec := do(e, req{method: http.MethodGet, path: "/me", header: bearer})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"email":"ana@example.com"`) {
		t.Fatalf("/me with bearer: %d %s", rec.Code, rec.Body)
	}
	if p := probe(t, e, bearer); !p.OK || p.User != u.ID || p.Tenant != tn.ID || p.Role != "owner" {
		t.Fatalf("principal = %+v", p)
	}
	if p := probe(t, e, map[string]string{"Authorization": "Basic " + raw}); p.OK {
		t.Fatal("a non-Bearer Authorization scheme authenticated")
	}
}

func TestExpiredSessionIsUnauthenticated(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	e := f.server(t, "dev")
	raw := signIn(t, f, e)
	f.exec(t, `UPDATE sessions SET expires_at = now() - interval '1 second', last_seen_at = now() - interval '2 hours'`)

	assertError(t, do(e, req{method: http.MethodGet, path: "/me", header: withCookie(raw)}), http.StatusUnauthorized, "unauthenticated")
	if p := probe(t, e, withCookie(raw)); p.OK {
		t.Fatal("expired session produced a principal")
	}
	// The sliding update must not revive it.
	if n := f.count(t, `SELECT count(*) FROM sessions WHERE expires_at > now()`); n != 0 {
		t.Fatal("expired session was revived")
	}
}

func TestSlidingExpiry(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	e := f.server(t, "dev")
	raw := signIn(t, f, e)
	expires := func() time.Time {
		var at time.Time
		if err := f.d.Owner.QueryRow(context.Background(), `SELECT expires_at FROM sessions`).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}

	// Seen 10 minutes ago: no write.
	f.exec(t, `UPDATE sessions SET last_seen_at = now() - interval '10 minutes', expires_at = now() + interval '1 day'`)
	before := expires()
	probe(t, e, withCookie(raw))
	if !expires().Equal(before) {
		t.Fatal("session seen 10 minutes ago was extended")
	}

	// Seen 2 hours ago: slides to 30 days from now.
	f.exec(t, `UPDATE sessions SET last_seen_at = now() - interval '2 hours'`)
	probe(t, e, withCookie(raw))
	if n := f.count(t, `SELECT count(*) FROM sessions WHERE expires_at > now() + interval '29 days' AND last_seen_at > now() - interval '1 minute'`); n != 1 {
		t.Fatal("session seen 2 hours ago was not extended to 30 days")
	}
}

func TestLogoutDeletesSession(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	e := f.server(t, "dev")
	raw := signIn(t, f, e)
	other := signIn(t, f, e)

	rec := do(e, req{method: http.MethodPost, path: "/auth/logout", header: withCookie(raw)})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout: %d %s", rec.Code, rec.Body)
	}
	sc := rec.Header().Get("Set-Cookie")
	for _, want := range []string{"tp_session=", "Max-Age=0", "Path=/", "HttpOnly", "SameSite=Lax"} {
		if !strings.Contains(sc, want) {
			t.Errorf("Set-Cookie %q lacks %q", sc, want)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM sessions WHERE token_hash = $1`, identity.HashToken(raw)); n != 0 {
		t.Fatal("session row survives logout")
	}
	assertError(t, do(e, req{method: http.MethodGet, path: "/me", header: withCookie(raw)}), http.StatusUnauthorized, "unauthenticated")
	// Only the current session ends.
	if rec := do(e, req{method: http.MethodGet, path: "/me", header: withCookie(other)}); rec.Code != http.StatusOK {
		t.Fatalf("the user's other session ended too: %d", rec.Code)
	}
}

func TestMembershipRemovedClearsActiveTenant(t *testing.T) {
	f := newFixture(t)
	u := f.user(t, "ana@example.com", nil)
	tn := f.tenant(t, "demo", "pt-PT")
	f.member(t, u, tn, "owner")
	e := f.server(t, "dev")
	raw := signIn(t, f, e)

	if p := probe(t, e, withCookie(raw)); p.Tenant != tn.ID || p.Role != "owner" {
		t.Fatalf("principal before removal = %+v", p)
	}
	f.exec(t, `DELETE FROM memberships WHERE user_id = $1`, u.ID)

	p := probe(t, e, withCookie(raw))
	if !p.OK || p.User != u.ID {
		t.Fatalf("still signed in: principal = %+v", p)
	}
	if p.Tenant != uuid.Nil || p.Role != "" {
		t.Fatalf("principal after removal = %+v, want tenant uuid.Nil and empty role", p)
	}
	rec := do(e, req{method: http.MethodGet, path: "/me", header: withCookie(raw)})
	if !strings.Contains(rec.Body.String(), `"activeTenant":null`) || !strings.Contains(rec.Body.String(), `"memberships":[]`) {
		t.Fatalf("/me after removal: %s", rec.Body)
	}
}

func TestDevOutboxLatest(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	e := f.server(t, "dev")
	do(e, req{method: http.MethodPost, path: "/auth/magic-link", body: `{"email":"ana@example.com"}`})

	rec := do(e, req{method: http.MethodGet, path: "/dev/outbox/latest?email=Ana@Example.com"})
	var b map[string]string
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &b) != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if b["subject"] == "" || !strings.Contains(b["text"], "/auth/verify?token=") || len(b) != 2 {
		t.Fatalf("body = %v, want exactly subject and text", b)
	}
	assertError(t, do(e, req{method: http.MethodGet, path: "/dev/outbox/latest?email=ghost@example.com"}), http.StatusNotFound, "not_found")
}

func TestDevOutboxNotRegisteredInProd(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	e := f.server(t, "prod")
	do(e, req{method: http.MethodPost, path: "/auth/magic-link", body: `{"email":"ana@example.com"}`})
	if n := len(f.outbox.All()); n != 1 {
		t.Fatalf("setup: outbox has %d messages", n)
	}
	assertError(t, do(e, req{method: http.MethodGet, path: "/dev/outbox/latest?email=ana@example.com"}), http.StatusNotFound, "not_found")
}

// blockingMailer holds every send until release is closed.
type blockingMailer struct {
	started chan struct{}
	release chan struct{}
	done    chan struct{}
}

func (b *blockingMailer) Send(ctx context.Context, _ mailer.Message) error {
	b.started <- struct{}{}
	<-b.release
	b.done <- struct{}{}
	return nil
}

// The 202 must not wait for the mail provider: a known address would otherwise answer
// measurably slower than an unknown one.
func TestRequestMagicLinkReturnsBeforeSendCompletes(t *testing.T) {
	bm := &blockingMailer{started: make(chan struct{}, 1), release: make(chan struct{}), done: make(chan struct{}, 1)}
	f := newFixtureWith(t, bm, nil) // nil: the production dispatcher, a goroutine
	f.user(t, "ana@example.com", nil)
	e := f.server(t, "dev")
	released := false
	t.Cleanup(func() {
		if !released {
			close(bm.release)
		}
	})

	responded := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		responded <- do(e, req{method: http.MethodPost, path: "/auth/magic-link", body: `{"email":"ana@example.com"}`})
	}()
	var rec *httptest.ResponseRecorder
	select {
	case rec = <-responded:
	case <-time.After(5 * time.Second): // a timeout, not a sleep: the response should be immediate
		t.Fatal("POST /auth/magic-link is still waiting on the blocked mailer")
	}
	if rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
		t.Fatalf("status %d body %q, want 202 and an empty body", rec.Code, rec.Body)
	}

	<-bm.started // the send was dispatched and is blocked
	select {
	case <-bm.done:
		t.Fatal("send finished before it was released")
	default:
	}
	close(bm.release)
	released = true
	<-bm.done
}

func TestSlidingExpiryReissuesCookie(t *testing.T) {
	for _, tc := range []struct {
		env    string
		secure bool
	}{{"dev", false}, {"staging", true}, {"prod", true}} {
		t.Run(tc.env, func(t *testing.T) {
			f := newFixture(t)
			f.user(t, "ana@example.com", nil)
			e := f.server(t, tc.env)
			raw := signIn(t, f, e)

			// Not due a slide: no cookie.
			if sc := do(e, req{method: http.MethodGet, path: "/probe", header: withCookie(raw)}).Header().Get("Set-Cookie"); sc != "" {
				t.Fatalf("fresh session re-issued the cookie: %q", sc)
			}

			// Slid on a cookie request: the same token with a fresh 30-day Max-Age.
			f.exec(t, `UPDATE sessions SET last_seen_at = now() - interval '2 hours', expires_at = now() + interval '1 day'`)
			sc := do(e, req{method: http.MethodGet, path: "/probe", header: withCookie(raw)}).Header().Get("Set-Cookie")
			for _, want := range []string{"tp_session=" + raw + ";", "Path=/", "Max-Age=2592000", "HttpOnly", "SameSite=Lax"} {
				if !strings.Contains(sc, want) {
					t.Errorf("re-issued Set-Cookie %q lacks %q", sc, want)
				}
			}
			if got := strings.Contains(sc, "Secure"); got != tc.secure {
				t.Errorf("re-issued Set-Cookie %q: Secure = %v, want %v", sc, got, tc.secure)
			}

			// Slid on a Bearer request: the session slides but no cookie is set.
			f.exec(t, `UPDATE sessions SET last_seen_at = now() - interval '2 hours', expires_at = now() + interval '1 day'`)
			rec := do(e, req{method: http.MethodGet, path: "/probe", header: map[string]string{"Authorization": "Bearer " + raw}})
			if sc := rec.Header().Get("Set-Cookie"); sc != "" {
				t.Fatalf("Bearer request was given a cookie: %q", sc)
			}
			if n := f.count(t, `SELECT count(*) FROM sessions WHERE expires_at > now() + interval '29 days'`); n != 1 {
				t.Fatal("Bearer request did not slide the session")
			}
		})
	}
}

func TestBodyOver64KBIs413(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	e := f.server(t, "dev")
	big := `{"email":"ana@example.com","locale":"` + strings.Repeat("a", 64<<10) + `"}`

	// With a Content-Length, and chunked (no length, so the limit trips while reading).
	for _, chunked := range []bool{false, true} {
		r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/auth/magic-link", strings.NewReader(big))
		r.Header.Set("Content-Type", "application/json")
		if chunked {
			r.ContentLength = -1
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, r)
		if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusRequestEntityTooLarge ||
			got != `{"code":"payload_too_large","message":"Request Entity Too Large"}` {
			t.Fatalf("chunked=%v: status %d body %s, want 413 payload_too_large", chunked, rec.Code, got)
		}
	}
	if n := len(f.outbox.All()); n != 0 {
		t.Fatalf("an oversized request sent %d messages", n)
	}
}

// Logout on a session that is due a slide: the middleware's re-issued cookie must not
// survive next to the clearing one.
func TestLogoutOnSlidingSessionOnlyClearsCookie(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	e := f.server(t, "dev")
	raw := signIn(t, f, e)
	f.exec(t, `UPDATE sessions SET last_seen_at = now() - interval '2 hours'`)

	rec := do(e, req{method: http.MethodPost, path: "/auth/logout", header: withCookie(raw)})
	cookies := rec.Header().Values("Set-Cookie")
	if rec.Code != http.StatusNoContent || len(cookies) != 1 || !strings.Contains(cookies[0], "Max-Age=0") {
		t.Fatalf("status %d, Set-Cookie %q; want 204 and only the clearing cookie", rec.Code, cookies)
	}
}

// The handler answers before any database work: with the dispatcher holding the work
// back, a 202 has gone out and no link row or message exists.
func TestRequestMagicLinkDoesNoDBWorkBeforeResponding(t *testing.T) {
	var pending []func()
	f := newFixtureWith(t, nil, func(fn func()) { pending = append(pending, fn) })
	f.user(t, "ana@example.com", nil)
	e := f.server(t, "dev")

	rec := do(e, req{method: http.MethodPost, path: "/auth/magic-link", body: `{"email":"ana@example.com"}`})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d", rec.Code)
	}
	if c := f.count(t, `SELECT count(*) FROM magic_links`); c != 0 || len(f.outbox.All()) != 0 {
		t.Fatalf("before dispatch: %d links, %d messages; want none", c, len(f.outbox.All()))
	}
	for _, fn := range pending {
		fn()
	}
	if c := f.count(t, `SELECT count(*) FROM magic_links`); c != 1 || len(f.outbox.All()) != 1 {
		t.Fatalf("after dispatch: %d links, %d messages; want 1, 1", c, len(f.outbox.All()))
	}
}

// signalMailer reports each completed send.
type signalMailer struct{ done chan struct{} }

func (m signalMailer) Send(context.Context, mailer.Message) error {
	m.done <- struct{}{}
	return nil
}

// With the production dispatcher and the auth tables locked exclusively, a known
// address still gets its 202 at once: the request path takes no lock and runs no query.
// The background work waits for the lock and completes once it is released.
func TestRequestMagicLinkRespondsWhileTablesLocked(t *testing.T) {
	sm := signalMailer{done: make(chan struct{}, 1)}
	f := newFixtureWith(t, sm, nil)
	f.user(t, "ana@example.com", nil)
	e := f.server(t, "dev")

	ctx := context.Background()
	tx, err := f.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `LOCK TABLE users, magic_links, memberships IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	unlocked := false
	t.Cleanup(func() {
		if !unlocked {
			_ = tx.Rollback(ctx)
		}
	})

	responded := make(chan int, 1)
	go func() {
		responded <- do(e, req{method: http.MethodPost, path: "/auth/magic-link", body: `{"email":"ana@example.com"}`}).Code
	}()
	select {
	case code := <-responded:
		if code != http.StatusAccepted {
			t.Fatalf("status %d", code)
		}
	case <-time.After(5 * time.Second): // a guard, not a sleep
		t.Fatal("POST /auth/magic-link waited on a locked table")
	}

	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	unlocked = true
	select {
	case <-sm.done:
	case <-time.After(10 * time.Second):
		t.Fatal("background work never completed after the lock was released")
	}
}

// on is a date in 2026, the year of every test spot.
func on(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.UTC) }

// The default spot's window at the studio defaults (14 before, 7 after, Europe/Lisbon),
// Review Focus 2: it opens 2026-09-28T00:00+01:00 and closes 2026-10-28T00:00+00:00.
var (
	spotStarts, spotEnds = on(10, 12), on(10, 20)
	windowOpens          = time.Date(2026, 9, 27, 23, 0, 0, 0, time.UTC)
	windowCloses         = time.Date(2026, 10, 28, 0, 0, 0, 0, time.UTC)
)

// principal creates a user with role in tn and returns them as the principal the
// middleware would build. The guests service checks roles on it, nothing else.
func (f fixture) principal(t *testing.T, email string, tn sqlc.Tenant, role string) tenancy.Principal {
	t.Helper()
	u := f.user(t, email, nil)
	f.member(t, u, tn, role)
	return tenancy.Principal{UserID: u.ID, TenantID: tn.ID, Role: role}
}

// spot has owner invite email for a spot, then brings it to status: the guest accepts it
// for confirmed, the owner cancels it for cancelled. Invite makes the user a guest of
// the studio, creating the user if new.
func (f fixture) spot(t *testing.T, owner tenancy.Principal, email string, starts, ends time.Time, status string) guests.Spot {
	t.Helper()
	ctx := context.Background()
	// Invite refuses a spot that has already ended, so a past spot is invited on its first
	// day; the clock is put back before anything reads it again.
	f.clock.mu.Lock()
	now := f.clock.t
	f.clock.mu.Unlock()
	f.clock.set(starts)
	s, _, err := f.guests.Invite(ctx, owner, guests.InviteInput{Email: email, GuestName: "Guest", StartsOn: starts, EndsOn: ends})
	f.clock.set(now)
	if err != nil {
		t.Fatalf("invite %s: %v", email, err)
	}
	switch status {
	case "confirmed":
		s, err = f.guests.Accept(ctx, tenancy.Principal{UserID: s.UserID, TenantID: owner.TenantID, Role: "guest"}, s.ID)
	case "cancelled":
		s, err = f.guests.Cancel(ctx, owner, s.ID)
	}
	if err != nil {
		t.Fatalf("spot to %s: %v", status, err)
	}
	return s
}

// client creates a client of tn as the system scope, assigned to assignee unless it is
// uuid.Nil, with the queries the client API will use (Task 5): assignment first.
func (f fixture) client(t *testing.T, tn sqlc.Tenant, name string, assignee uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	err := rls.New(f.d.Owner).WithTenant(ctx, rls.System(tn.ID), func(q *sqlc.Queries) error {
		id := uuid.New()
		if assignee != uuid.Nil {
			if err := q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: tn.ID, ClientID: id, UserID: assignee}); err != nil {
				return err
			}
		}
		_, err := q.CreateClientWithID(ctx, sqlc.CreateClientWithIDParams{TenantID: tn.ID, ID: id, Name: name})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// clientNames is GET /clients as session, which must answer 200.
func clientNames(t *testing.T, e http.Handler, session string) []string {
	t.Helper()
	rec := do(e, req{method: http.MethodGet, path: "/clients", header: withCookie(session)})
	var body struct {
		Items []struct{ Name string } `json:"items"`
		Total int                     `json:"total"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
		t.Fatalf("GET /clients: %d %s", rec.Code, rec.Body)
	}
	names := make([]string, 0, len(body.Items))
	for _, c := range body.Items {
		names = append(names, c.Name)
	}
	if body.Total != len(names) {
		t.Fatalf("total %d, items %v", body.Total, names)
	}
	return names
}

func assertNames(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("clients = %q, want %q", got, want)
	}
}

// meMembership is one membership of /me as raw JSON, so a test can tell an omitted
// guestSpot from an empty one.
type meMembership map[string]json.RawMessage

type spotSummary struct {
	ID             uuid.UUID `json:"id"`
	StartsOn       string    `json:"startsOn"`
	EndsOn         string    `json:"endsOn"`
	Status         string    `json:"status"`
	Access         string    `json:"access"`
	AccessOpensAt  time.Time `json:"accessOpensAt"`
	AccessClosesAt time.Time `json:"accessClosesAt"`
	TimeZone       string    `json:"timeZone"`
}

// meMemberships is GET /me as session, keyed by studio slug.
func meMemberships(t *testing.T, e http.Handler, session string) map[string]meMembership {
	t.Helper()
	rec := do(e, req{method: http.MethodGet, path: "/me", header: withCookie(session)})
	var body struct {
		Memberships []meMembership `json:"memberships"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
		t.Fatalf("GET /me: %d %s", rec.Code, rec.Body)
	}
	out := make(map[string]meMembership, len(body.Memberships))
	for _, m := range body.Memberships {
		var tn struct{ Slug string }
		if err := json.Unmarshal(m["tenant"], &tn); err != nil {
			t.Fatal(err)
		}
		out[tn.Slug] = m
	}
	return out
}

// guestSpot is the membership's guestSpot, which must be present.
func (m meMembership) guestSpot(t *testing.T) spotSummary {
	t.Helper()
	raw, ok := m["guestSpot"]
	if !ok {
		t.Fatalf("membership %s has no guestSpot", m["tenant"])
	}
	var s spotSummary
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (m meMembership) role(t *testing.T) string {
	t.Helper()
	var r string
	if err := json.Unmarshal(m["role"], &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// Review Focus 1: a spot that is cancelled, or whose window closes, stops granting access
// on the guest's next request in the same session.
func TestGuestAccessEndsOnNextRequest(t *testing.T) {
	f := newFixture(t)
	e := f.server(t, "dev")

	t.Run("cancelled", func(t *testing.T) {
		tn := f.tenant(t, "ink", "pt-PT")
		owner := f.principal(t, "owner@ink.test", tn, "owner")
		spot := f.spot(t, owner, "guest@x.test", spotStarts, spotEnds, "confirmed")
		f.client(t, tn, "Assigned", spot.UserID)
		guest, ownerSession := f.session(t, "guest@x.test"), f.session(t, "owner@ink.test")

		assertNames(t, clientNames(t, e, guest), "Assigned")
		if p := probe(t, e, withCookie(guest)); p.Role != "guest" || !p.GuestActive {
			t.Fatalf("principal = %+v, want an active guest", p)
		}

		h := withCookie(ownerSession)
		h["X-Tp-Tenant"] = tn.ID.String()
		if rec := do(e, req{method: http.MethodPost, path: "/guest-spots/" + spot.ID.String() + "/cancel", header: h}); rec.Code != http.StatusOK {
			t.Fatalf("cancel: %d %s", rec.Code, rec.Body)
		}

		assertError(t, do(e, req{method: http.MethodGet, path: "/clients", header: withCookie(guest)}), http.StatusForbidden, "guest_spot_inactive")
		s := meMemberships(t, e, guest)["ink"].guestSpot(t)
		if s.ID != spot.ID || s.Status != "cancelled" || s.Access != "cancelled" {
			t.Fatalf("guestSpot = %+v, want spot %s cancelled", s, spot.ID)
		}
	})

	t.Run("window closes", func(t *testing.T) {
		defer f.clock.set(testNow)
		tn := f.tenant(t, "ink-two", "pt-PT")
		owner := f.principal(t, "owner@ink-two.test", tn, "owner")
		spot := f.spot(t, owner, "late@x.test", spotStarts, spotEnds, "confirmed")
		f.client(t, tn, "Assigned", spot.UserID)
		guest := f.session(t, "late@x.test")

		f.clock.set(windowCloses.Add(-time.Second))
		assertNames(t, clientNames(t, e, guest), "Assigned")
		s := meMemberships(t, e, guest)["ink-two"].guestSpot(t)
		if s.Access != "active" || !s.AccessOpensAt.Equal(windowOpens) || !s.AccessClosesAt.Equal(windowCloses) {
			t.Fatalf("guestSpot = %+v, want active from %s to %s", s, windowOpens, windowCloses)
		}

		f.clock.set(windowCloses)
		assertError(t, do(e, req{method: http.MethodGet, path: "/clients", header: withCookie(guest)}), http.StatusForbidden, "guest_spot_inactive")
		if s := meMemberships(t, e, guest)["ink-two"].guestSpot(t); s.ID != spot.ID || s.Access != "ended" {
			t.Fatalf("guestSpot = %+v, want spot %s ended", s, spot.ID)
		}
	})
}

// Review Focus 4: one user owns a studio and guests at another. The active studio
// decides the scope, and neither leaks into the other.
func TestGuestWhoOwnsAStudio(t *testing.T) {
	f := newFixture(t)
	e := f.server(t, "dev")
	defer f.clock.set(testNow)

	own := f.tenant(t, "own-studio", "pt-PT")
	host := f.tenant(t, "host-studio", "pt-PT")
	u := f.principal(t, "u@x.test", own, "owner") // the earliest membership: active at sign-in
	hostOwner := f.principal(t, "host@x.test", host, "owner")
	f.spot(t, hostOwner, "u@x.test", spotStarts, spotEnds, "confirmed")
	f.client(t, own, "Own client", uuid.Nil)
	f.client(t, host, "Assigned to U", u.UserID)
	f.client(t, host, "Host only", uuid.Nil)
	f.client(t, host, "Host's other", hostOwner.UserID)
	session := f.session(t, "u@x.test")

	if p := probe(t, e, withCookie(session)); p.Tenant != own.ID || p.Role != "owner" {
		t.Fatalf("principal = %+v, want owner of %s", p, own.ID)
	}
	assertNames(t, clientNames(t, e, session), "Own client")

	switchTo := func(slug string) {
		t.Helper()
		rec := do(e, req{method: http.MethodPut, path: "/me/active-tenant", body: `{"slug":"` + slug + `"}`, header: withCookie(session)})
		if rec.Code != http.StatusNoContent {
			t.Fatalf("switch to %s: %d %s", slug, rec.Code, rec.Body)
		}
	}

	switchTo("host-studio")
	if p := probe(t, e, withCookie(session)); p.Tenant != host.ID || p.Role != "guest" || !p.GuestActive {
		t.Fatalf("principal = %+v, want an active guest of %s", p, host.ID)
	}
	assertNames(t, clientNames(t, e, session), "Assigned to U")

	f.clock.set(windowCloses)
	if p := probe(t, e, withCookie(session)); p.Role != "guest" || p.GuestActive {
		t.Fatalf("principal = %+v, want an inactive guest", p)
	}
	assertError(t, do(e, req{method: http.MethodGet, path: "/clients", header: withCookie(session)}), http.StatusForbidden, "guest_spot_inactive")

	// Back home, the closed window at the host changes nothing.
	switchTo("own-studio")
	if p := probe(t, e, withCookie(session)); p.Tenant != own.ID || p.Role != "owner" {
		t.Fatalf("principal = %+v, want owner of %s", p, own.ID)
	}
	assertNames(t, clientNames(t, e, session), "Own client")
}

// /me shows, per guest membership, the spot that is active; else the nearest upcoming
// one; else the latest past one. Staff memberships, and a guest with no spot, have none.
func TestMeGuestSpotSummary(t *testing.T) {
	f := newFixture(t)
	e := f.server(t, "dev")
	const g = "g@x.test"
	owner := func(slug string) tenancy.Principal {
		return f.principal(t, "owner@"+slug+".test", f.tenant(t, slug, "pt-PT"), "owner")
	}

	a := owner("has-active")
	f.spot(t, a, g, on(8, 1), on(8, 5), "confirmed") // ended
	active := f.spot(t, a, g, spotStarts, spotEnds, "confirmed")
	f.spot(t, a, g, on(12, 1), on(12, 5), "confirmed") // upcoming

	b := owner("has-upcoming")
	f.spot(t, b, g, on(7, 1), on(7, 3), "confirmed")              // ended
	f.spot(t, b, g, on(11, 1), on(11, 3), "cancelled")            // cancelled, sooner than the rest
	f.spot(t, b, g, on(12, 20), on(12, 28), "confirmed")          // upcoming, later
	nearest := f.spot(t, b, g, on(11, 20), on(11, 25), "invited") // upcoming, nearest

	c := owner("has-past")
	f.spot(t, c, g, on(5, 1), on(5, 2), "cancelled")
	latest := f.spot(t, c, g, on(8, 1), on(8, 10), "confirmed") // ends latest
	f.spot(t, c, g, on(6, 1), on(6, 3), "confirmed")

	// Cancelled and ended rank together, by end date: here the cancelled one ends later, so
	// /me says cancelled, not ended (the web words the two differently).
	d := owner("has-cancelled")
	f.spot(t, d, g, on(8, 1), on(8, 10), "confirmed") // ended
	cancelled := f.spot(t, d, g, on(11, 1), on(11, 3), "cancelled")

	// The invitations created the user; they are also an artist at one studio, and a
	// guest with no spot at another.
	user := sqlc.User{ID: active.UserID}
	f.member(t, user, f.tenant(t, "staff-studio", "pt-PT"), "artist")
	f.member(t, user, f.tenant(t, "no-spots", "pt-PT"), "guest")

	// Each summary carries its own studio's zone, not a shared default.
	f.exec(t, "UPDATE tenants SET time_zone = 'Europe/Madrid' WHERE slug = 'has-upcoming'")

	ms := meMemberships(t, e, f.session(t, g))
	if len(ms) != 6 {
		t.Fatalf("memberships: %d, want 6", len(ms))
	}
	cases := []struct {
		slug         string
		id           uuid.UUID
		start, end   string
		status, want string
		zone         string
	}{
		{"has-active", active.ID, "2026-10-12", "2026-10-20", "confirmed", "active", "Europe/Lisbon"},
		{"has-upcoming", nearest.ID, "2026-11-20", "2026-11-25", "invited", "upcoming", "Europe/Madrid"},
		{"has-past", latest.ID, "2026-08-01", "2026-08-10", "confirmed", "ended", "Europe/Lisbon"},
		{"has-cancelled", cancelled.ID, "2026-11-01", "2026-11-03", "cancelled", "cancelled", "Europe/Lisbon"},
	}
	for _, c := range cases {
		m := ms[c.slug]
		if r := m.role(t); r != "guest" {
			t.Errorf("%s: role %q, want guest", c.slug, r)
		}
		s := m.guestSpot(t)
		if s.ID != c.id || s.StartsOn != c.start || s.EndsOn != c.end || s.Status != c.status || s.Access != c.want {
			t.Errorf("%s: guestSpot = %+v, want %s %s..%s %s %s", c.slug, s, c.id, c.start, c.end, c.status, c.want)
		}
		if s.TimeZone != c.zone {
			t.Errorf("%s: timeZone %q, want %q", c.slug, s.TimeZone, c.zone)
		}
	}
	if s := ms["has-active"].guestSpot(t); !s.AccessOpensAt.Equal(windowOpens) || !s.AccessClosesAt.Equal(windowCloses) {
		t.Errorf("active window %s..%s, want %s..%s", s.AccessOpensAt, s.AccessClosesAt, windowOpens, windowCloses)
	}
	for _, slug := range []string{"staff-studio", "no-spots"} {
		if raw, ok := ms[slug]["guestSpot"]; ok {
			t.Errorf("%s: guestSpot = %s, want the field omitted", slug, raw)
		}
	}
	if r := ms["staff-studio"].role(t); r != "artist" {
		t.Errorf("staff-studio: role %q, want artist", r)
	}
}

// Authentication reads the guest access window only for a guest's active studio: a staff
// request runs no extra query. The window check is the only reader of the clock there.
func TestAuthenticateChecksTheWindowOnlyForGuests(t *testing.T) {
	f := newFixture(t)
	e := f.server(t, "dev")
	tn := f.tenant(t, "ink", "pt-PT")
	owner := f.principal(t, "owner@ink.test", tn, "owner")
	f.principal(t, "artist@ink.test", tn, "artist")
	f.spot(t, owner, "guest@x.test", spotStarts, spotEnds, "confirmed")

	for _, email := range []string{"owner@ink.test", "artist@ink.test"} {
		session := f.session(t, email)
		if n := f.clock.readsDuring(func() { probe(t, e, withCookie(session)) }); n != 0 {
			t.Errorf("%s: authentication read the clock %d times, want 0 (no guest window query)", email, n)
		}
	}
	guest := f.session(t, "guest@x.test")
	var p probeResult
	if n := f.clock.readsDuring(func() { p = probe(t, e, withCookie(guest)) }); n != 1 || !p.GuestActive {
		t.Fatalf("guest: clock read %d times, principal %+v; want 1 read and an active guest", n, p)
	}
}
