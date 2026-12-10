package httpx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"tt-platform-api/internal/platform/httpx"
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
