package httpx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/platform/clientip"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/testdb"
)

func TestHealthz(t *testing.T) {
	e := httpx.NewServer(httpx.Deps{})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"status":"ok"}` {
		t.Fatalf("body = %q", got)
	}
	if rec.Header().Get("X-Request-Id") == "" {
		t.Fatal("X-Request-Id header is empty")
	}
}

func TestUnknownRouteUsesErrorShape(t *testing.T) {
	e := httpx.NewServer(httpx.Deps{})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/nope", nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"code":"not_found","message":"Not Found"}` {
		t.Fatalf("body = %q", got)
	}
}

// captureLogs points slog's default logger at a buffer for the test.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestUnknownErrorIs500WithoutLeak(t *testing.T) {
	logs := captureLogs(t)
	e := httpx.NewServer(httpx.Deps{})
	e.GET("/boom", func(*echo.Context) error { return errors.New("secret detail") })
	e.GET("/panic", func(*echo.Context) error { panic("secret detail") })

	for _, path := range []string{"/boom", "/panic"} {
		rec := httptest.NewRecorder()
		r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
		r.Header.Set("X-Request-Id", "rid-"+path[1:])
		e.ServeHTTP(rec, r)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("%s: status = %d, want 500", path, rec.Code)
		}
		if got := strings.TrimSpace(rec.Body.String()); got != `{"code":"internal","message":"internal server error"}` {
			t.Fatalf("%s: body = %q", path, got)
		}
		if !unhandledErrorLogged(logs.String(), "rid-"+path[1:]) {
			t.Fatalf("%s: no unhandled-error log line with request_id rid-%s: %s", path, path[1:], logs)
		}
	}
}

// unhandledErrorLogged reports whether one JSON log line is the unhandled-error line
// and carries requestID. The request logger's own line also has request_id, so the
// two fields must be on the same line.
func unhandledErrorLogged(logs, requestID string) bool {
	for line := range strings.Lines(logs) {
		var rec map[string]any
		if json.Unmarshal([]byte(line), &rec) == nil && rec["msg"] == "unhandled error" && rec["request_id"] == requestID {
			return true
		}
	}
	return false
}

func TestBadRequestIsInvalidRequest(t *testing.T) {
	e := httpx.NewServer(httpx.Deps{})
	e.GET("/bad", func(*echo.Context) error { return echo.ErrBadRequest })
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/bad", nil))
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusBadRequest || got != `{"code":"invalid_request","message":"Bad Request"}` {
		t.Fatalf("status %d body %q", rec.Code, got)
	}
}

func TestRequestIDInContext(t *testing.T) {
	e := httpx.NewServer(httpx.Deps{})
	e.GET("/rid", func(c *echo.Context) error {
		return c.String(http.StatusOK, httpx.RequestIDFrom(c.Request().Context()))
	})

	rec := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/rid", nil)
	r.Header.Set("X-Request-Id", "abc123")
	e.ServeHTTP(rec, r)
	if rec.Body.String() != "abc123" {
		t.Fatalf("RequestIDFrom = %q, want abc123", rec.Body)
	}

	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/rid", nil))
	if got := rec.Body.String(); got == "" || got != rec.Header().Get("X-Request-Id") {
		t.Fatalf("generated id: context %q, header %q", got, rec.Header().Get("X-Request-Id"))
	}
}

// ipOf answers with the caller's address as handlers see it on the context.
func ipOf(t *testing.T, e *echo.Echo, remote, xff string) string {
	t.Helper()
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/ip", nil)
	r.RemoteAddr = remote
	if xff != "" {
		r.Header.Set("X-Forwarded-For", xff)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, r)
	return rec.Body.String()
}

func withIPRoute(e *echo.Echo) *echo.Echo {
	e.GET("/ip", func(c *echo.Context) error {
		return c.String(http.StatusOK, clientip.From(c.Request().Context()))
	})
	return e
}

// With no trusted proxy the connection's address is the caller, whatever headers say.
func TestClientIPDirect(t *testing.T) {
	e := withIPRoute(httpx.NewServer(httpx.Deps{}))
	if got := ipOf(t, e, "203.0.113.9:4321", "198.51.100.1"); got != "203.0.113.9" {
		t.Fatalf("client ip = %q, want the connection's 203.0.113.9", got)
	}
}

// Behind the ingress, X-Forwarded-For is believed only from a trusted proxy, and only
// its last untrusted entry: anything a caller puts in front is ignored.
func TestClientIPBehindTrustedProxy(t *testing.T) {
	e := withIPRoute(httpx.NewServer(httpx.Deps{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("10.42.0.0/16")}}))
	for _, tc := range []struct{ remote, xff, want string }{
		{"10.42.0.7:5000", "198.51.100.1", "198.51.100.1"},
		{"10.42.0.7:5000", "1.2.3.4, 198.51.100.1", "198.51.100.1"},
		// The proxy's own address is no caller's: it is treated as unknown, so a
		// misconfigured ingress cannot put every caller in one bucket.
		{"10.42.0.7:5000", "", ""},
		{"10.42.0.7:5000", "10.42.0.9", ""},
		{"203.0.113.9:4321", "198.51.100.1", "203.0.113.9"},
		{"127.0.0.1:4321", "198.51.100.1", "127.0.0.1"},
		{"10.43.0.1:4321", "198.51.100.1", "10.43.0.1"},
	} {
		if got := ipOf(t, e, tc.remote, tc.xff); got != tc.want {
			t.Errorf("from %s with X-Forwarded-For %q: client ip = %q, want %q", tc.remote, tc.xff, got, tc.want)
		}
	}
}

func askForLink(t *testing.T, e *echo.Echo, remote string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/auth/magic-link",
		strings.NewReader(`{"email":"ana@example.com"}`))
	r.Header.Set("Content-Type", "application/json")
	r.RemoteAddr = remote
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, r)
	return rec
}

// identityWithoutWork is an identity service whose link requests are enqueued and never
// worked: these tests are about the limiter in front of it.
func identityWithoutWork(t *testing.T) *identity.Service {
	t.Helper()
	d := testdb.New(t)
	return identity.NewService(jobstest.Runner(t, d.Runtime), mailer.NewOutbox(), identity.Config{}, time.Now)
}

// One address may ask for 10 links in a burst, whatever the emails; the 11th is a 429
// that says when to try again. Another address is unaffected.
func TestMagicLinkRequestsAreLimitedPerAddress(t *testing.T) {
	e := httpx.NewServer(httpx.Deps{Env: "staging", Identity: identityWithoutWork(t)})
	for i := range 10 {
		if rec := askForLink(t, e, "203.0.113.9:4321"); rec.Code != http.StatusAccepted {
			t.Fatalf("request %d: status %d, want 202", i+1, rec.Code)
		}
	}
	rec := askForLink(t, e, "203.0.113.9:4321")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("11th request: status %d, want 429", rec.Code)
	}
	var body struct{ Code string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Code != "too_many_requests" {
		t.Fatalf("429 body = %s (%v), want code too_many_requests", rec.Body, err)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("429 without Retry-After")
	}
	if rec := askForLink(t, e, "203.0.113.10:4321"); rec.Code != http.StatusAccepted {
		t.Fatalf("another address: status %d, want 202", rec.Code)
	}
	// IPv6 callers share one allowance per /64.
	for i := range 10 {
		askForLink(t, e, fmt.Sprintf("[2001:db8:1:2::%x]:4321", i+1))
	}
	if rec := askForLink(t, e, "[2001:db8:1:2::ff]:4321"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("11th request from one /64: status %d, want 429", rec.Code)
	}
}

// When the resolved address is a trusted proxy, nobody's address is known. Limiting it
// would make every caller share one allowance, so the per-address limit stands aside.
func TestMagicLinkLimiterSkipsAProxyAddress(t *testing.T) {
	e := httpx.NewServer(httpx.Deps{
		Env: "staging", Identity: identityWithoutWork(t),
		TrustedProxies: []netip.Prefix{netip.MustParsePrefix("10.42.0.0/16")},
	})
	for i := range 15 {
		if rec := askForLink(t, e, "10.42.0.7:5000"); rec.Code != http.StatusAccepted {
			t.Fatalf("request %d from the proxy itself: status %d, want 202", i+1, rec.Code)
		}
	}
}

// The warning about a proxy's own address is raised where it changes something, a link
// request, not on every request from inside the trusted range (probes, health checks),
// which would bury it.
func TestProxyAddressWarnsOnlyOnLinkRequests(t *testing.T) {
	logs := captureLogs(t)
	e := httpx.NewServer(httpx.Deps{
		Env: "staging", Identity: identityWithoutWork(t),
		TrustedProxies: []netip.Prefix{netip.MustParsePrefix("10.42.0.0/16")},
	})
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/healthz", nil)
	r.RemoteAddr = "10.42.0.1:5000"
	e.ServeHTTP(httptest.NewRecorder(), r)
	if strings.Contains(logs.String(), `"level":"WARN"`) {
		t.Fatalf("health check from inside the trusted range logged a warning: %s", logs)
	}
	askForLink(t, e, "10.42.0.7:5000")
	if !strings.Contains(logs.String(), "unknown address") {
		t.Fatalf("link request from a proxy's own address logged no warning: %s", logs)
	}
}

// Dev is reached only from the developer's machine, and the e2e suite signs in many
// times from one address against a server it reuses between runs.
func TestMagicLinkRequestsAreNotLimitedPerAddressInDev(t *testing.T) {
	e := httpx.NewServer(httpx.Deps{Env: "dev", Identity: identityWithoutWork(t)})
	for i := range 15 {
		if rec := askForLink(t, e, "127.0.0.1:4321"); rec.Code != http.StatusAccepted {
			t.Fatalf("request %d in dev: status %d, want 202", i+1, rec.Code)
		}
	}
}
