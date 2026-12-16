package httpx_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/storage"
)

// The dev upload route takes a body larger than the global 64 KiB limit, and exists
// only when ENV=dev.
func TestDevBlobsRoute(t *testing.T) {
	st, _, err := storage.New(storage.Settings{Dir: t.TempDir()}, "dev", "http://localhost:5173")
	if err != nil {
		t.Fatal(err)
	}
	body := bytes.Repeat([]byte("x"), 200<<10)
	up, err := st.PresignPut(context.Background(), "t1/m1/orig", "image/jpeg", int64(len(body)), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(up.URL)
	if err != nil {
		t.Fatal(err)
	}
	target := strings.TrimPrefix(u.RequestURI(), "/api") // the web dev proxy strips /api

	put := func(env string) int {
		e := httpx.NewServer(httpx.Deps{Env: env, Blobs: st, DevBlobs: storage.DevHandler(st)})
		r := httptest.NewRequestWithContext(context.Background(), http.MethodPut, target, bytes.NewReader(body))
		r.Header.Set("Content-Type", "image/jpeg")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, r)
		return rec.Code
	}
	if code := put("prod"); code != http.StatusNotFound {
		t.Fatalf("prod status = %d, want 404", code)
	}
	if code := put("dev"); code != http.StatusOK {
		t.Fatalf("dev status = %d, want 200", code)
	}
	if o, err := st.Stat(context.Background(), "t1/m1/orig"); err != nil || o.Size != int64(len(body)) {
		t.Fatalf("Stat = %+v, %v", o, err)
	}
}
