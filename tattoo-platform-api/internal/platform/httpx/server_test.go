package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tt-platform-api/internal/platform/httpx"
)

func TestHealthz(t *testing.T) {
	e := httpx.NewServer(httpx.Deps{})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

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
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/nope", nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"code":"not_found","message":"Not Found"}` {
		t.Fatalf("body = %q", got)
	}
}
