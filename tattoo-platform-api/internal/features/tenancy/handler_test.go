package tenancy_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	d := testdb.New(t)
	_, err := sqlc.New(d.Owner).CreateTenant(context.Background(), sqlc.CreateTenantParams{Slug: "demo", Name: "Demo Ink", DefaultLocale: "pt-PT"})
	if err != nil {
		t.Fatal(err)
	}
	return httpx.NewServer(httpx.Deps{Tenancy: tenancy.NewService(rls.New(d.Runtime))})
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil))
	return rec
}

func TestGetPublicStudio(t *testing.T) {
	h := newTestServer(t)
	for _, path := range []string{"/public/studios/demo", "/public/studios/DEMO"} {
		rec := get(h, path)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, body %s", path, rec.Code, rec.Body)
		}
		// No profile row and no guest spots: the empty profile, never null (ruling 2).
		want := `{"defaultLocale":"pt-PT","guestSpots":[],"name":"Demo Ink","profile":{"bio":"","links":[]},"slug":"demo"}`
		if got := strings.TrimSpace(rec.Body.String()); got != want {
			t.Fatalf("%s: body = %s, want %s", path, got, want)
		}
	}
}

func TestGetPublicStudio404(t *testing.T) {
	h := newTestServer(t)
	// unknown, reserved and invalid slugs all look the same, and so does one Postgres
	// cannot hold as text (a NUL byte, invalid UTF-8): checked before any query.
	for _, slug := range []string{"ghost", "app", "a", "tattoo_studio", "%00demo", "%FFdemo"} {
		rec := get(h, "/public/studios/"+slug)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s: status = %d", slug, rec.Code)
		}
		if got := rec.Body.String(); !strings.Contains(got, `"code":"studio_not_found"`) || !strings.Contains(got, `"message"`) {
			t.Fatalf("%s: body = %s", slug, got)
		}
	}
}
