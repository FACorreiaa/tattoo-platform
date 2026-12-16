package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// putVia sends a PUT to the dev handler the way the browser would, with the URL's
// /api prefix removed (the proxy does that).
func putVia(t *testing.T, d *Disk, upURL string, headers map[string]string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	u, err := url.Parse(upURL)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(u.Path, "/api/dev/blobs/") {
		t.Fatalf("path = %q, want /api/dev/blobs/ prefix", u.Path)
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPut, strings.TrimPrefix(u.RequestURI(), "/api"), bytes.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	d.handler().ServeHTTP(rec, req)
	return rec
}

func TestDiskPresignedPut(t *testing.T) {
	ctx := context.Background()
	body := []byte("0123456789")
	setup := func(t *testing.T) (*Disk, Upload, *time.Time) {
		d, err := newDisk(t.TempDir(), "http://localhost:5173")
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now()
		d.now = func() time.Time { return now }
		up, err := d.PresignPut(ctx, "t1/m1/orig", "image/png", int64(len(body)), 15*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(up.URL, "http://localhost:5173/api/dev/blobs/t1/m1/orig?") {
			t.Fatalf("URL = %s", up.URL)
		}
		return d, up, &now
	}

	t.Run("accepts the signed upload", func(t *testing.T) {
		d, up, _ := setup(t)
		if rec := putVia(t, d, up.URL, up.Headers, body); rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body %q", rec.Code, rec.Body.String())
		}
		rc, o, err := d.Open(ctx, "t1/m1/orig")
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(rc)
		_ = rc.Close()
		if !bytes.Equal(got, body) || o.ContentType != "image/png" {
			t.Fatalf("stored %q %+v", got, o)
		}
	})
	t.Run("expired is 403", func(t *testing.T) {
		d, up, now := setup(t)
		*now = now.Add(16 * time.Minute)
		if rec := putVia(t, d, up.URL, up.Headers, body); rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
		if _, err := d.Stat(ctx, "t1/m1/orig"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("object written after expiry: %v", err)
		}
	})
	t.Run("one byte longer is 400", func(t *testing.T) {
		d, up, _ := setup(t)
		if rec := putVia(t, d, up.URL, up.Headers, append(body, 'x')); rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
		if _, err := d.Stat(ctx, "t1/m1/orig"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("object written: %v", err)
		}
	})
	t.Run("another content type is 400", func(t *testing.T) {
		d, up, _ := setup(t)
		if rec := putVia(t, d, up.URL, map[string]string{"Content-Type": "image/jpeg"}, body); rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})
	t.Run("tampered signature is 403", func(t *testing.T) {
		d, up, _ := setup(t)
		bad := strings.Replace(up.URL, "sig=", "sig=00", 1)
		if rec := putVia(t, d, bad, up.Headers, body); rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})
	t.Run("signature does not carry to another key", func(t *testing.T) {
		d, up, _ := setup(t)
		other := strings.Replace(up.URL, "t1/m1/orig", "t2/m1/orig", 1)
		if rec := putVia(t, d, other, up.Headers, body); rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})
}

func TestDiskPutLeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	d, err := newDisk(dir, "http://x")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Put(t.Context(), "a/b", strings.NewReader("hi"), 2, "image/png"); err != nil {
		t.Fatal(err)
	}
	if err := d.Put(t.Context(), "a/b", strings.NewReader("hello"), 5, "image/webp"); err != nil {
		t.Fatal(err)
	}
	var names []string
	_ = filepath.WalkDir(dir, func(p string, e fs.DirEntry, _ error) error {
		if !e.IsDir() {
			names = append(names, strings.TrimPrefix(p, dir))
		}
		return nil
	})
	if len(names) != 2 {
		t.Fatalf("files = %v, want just the object and its metadata", names)
	}
	if o, _ := d.Stat(t.Context(), "a/b"); o.Size != 5 || o.ContentType != "image/webp" {
		t.Fatalf("Stat = %+v", o)
	}
}
