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
	e := httpx.NewServer(httpx.Deps{
		Env:      env,
		Tenancy:  tenancy.NewService(rls.New(f.d.Runtime)),
		Identity: f.svc,
		Outbox:   f.outbox,
	})
	e.GET("/probe", func(c *echo.Context) error {
		p, ok := tenancy.PrincipalFrom(c.Request().Context())
		return c.JSON(http.StatusOK, map[string]any{"ok": ok, "user": p.UserID, "tenant": p.TenantID, "role": p.Role})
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
	OK     bool      `json:"ok"`
	User   uuid.UUID `json:"user"`
	Tenant uuid.UUID `json:"tenant"`
	Role   string    `json:"role"`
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
