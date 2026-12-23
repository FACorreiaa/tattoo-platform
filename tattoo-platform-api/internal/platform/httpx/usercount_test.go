package httpx_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

const testMetricsSecret = "test-metrics-secret"

func getUserCount(t *testing.T, h http.Handler, authorization string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/internal/metrics", nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// The whole server, with sessions on: the session middleware reads the same header, and must
// not turn the caller away before the route sees it.
func TestUserCount(t *testing.T) {
	d := testdb.New(t)
	runner := jobstest.Runner(t, d.Runtime)
	for _, email := range []string{"one@example.com", "two@example.com"} {
		if err := rls.New(d.Runtime).Global(t.Context(), func(q *sqlc.Queries) error {
			_, err := q.CreateUser(t.Context(), sqlc.CreateUserParams{Email: email})
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	e := httpx.NewServer(httpx.Deps{
		Env:           "dev",
		Tenancy:       tenancy.NewService(runner),
		Identity:      identity.NewService(runner, mailer.NewOutbox(), identity.Config{PublicBaseURL: "http://localhost"}, time.Now),
		MetricsSecret: testMetricsSecret,
	})

	rec := getUserCount(t, e, "Bearer "+testMetricsSecret)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s, want 200", rec.Code, rec.Body)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"users":2}` {
		t.Fatalf("body = %s, want the two users and nothing else", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}

	for name, header := range map[string]string{
		"no header":      "",
		"wrong secret":   "Bearer test-metrics-secreT",
		"prefix":         "Bearer test-metrics",
		"no scheme":      testMetricsSecret,
		"another scheme": "Basic " + testMetricsSecret,
		"empty token":    "Bearer ",
	} {
		t.Run(name, func(t *testing.T) {
			rec := getUserCount(t, e, header)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
			if strings.Contains(rec.Body.String(), "users") {
				t.Fatalf("body = %s, says the count", rec.Body)
			}
		})
	}
}

// Without a secret there is no route: an empty one must never match an empty token.
func TestUserCountOffWithoutSecret(t *testing.T) {
	e := httpx.NewServer(httpx.Deps{})
	for _, header := range []string{"", "Bearer ", "Bearer x"} {
		if rec := getUserCount(t, e, header); rec.Code != http.StatusNotFound {
			t.Errorf("Authorization %q: status = %d, want 404", header, rec.Code)
		}
	}
}
