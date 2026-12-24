package webapp_test

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"tt-platform-api/internal/platform/webapp"
)

const indexHTML = "<!doctype html><div id=root></div>"

var script = strings.Repeat("console.log('ink');", 200)

func build() fstest.MapFS {
	return fstest.MapFS{
		"index.html":              {Data: []byte(indexHTML)},
		"assets/index-abc.js":     {Data: []byte(script)},
		"assets/hanken-abc.woff2": {Data: []byte("wOF2font")},
		"robots.txt":              {Data: []byte("User-agent: *")},
	}
}

// echoPath answers with the path it was given, so a test sees what reached the API.
var echoPath = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-From", "api")
	_, _ = io.WriteString(w, r.URL.EscapedPath()+"?"+r.URL.RawQuery)
})

func serve(t *testing.T, method, target string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	h, err := webapp.New(echoPath, build(), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(t.Context(), method, target, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAPIRequestsReachTheAPIWithoutThePrefix(t *testing.T) {
	for target, want := range map[string]string{
		"/healthz":                          "/healthz?",
		"/api/healthz":                      "/healthz?",
		"/api/clients?q=ana":                "/clients?q=ana",
		"/api/public/unsubscribe/tok%2Fen_": "/public/unsubscribe/tok%2Fen_?",
		"/api/":                             "/?",
	} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			res := serve(t, method, target)
			if res.Header().Get("X-From") != "api" {
				t.Errorf("%s %s did not reach the API", method, target)
				continue
			}
			if got := res.Body.String(); got != want {
				t.Errorf("%s %s reached the API as %q, want %q", method, target, got, want)
			}
		}
	}
}

func TestPagesGetTheAppShell(t *testing.T) {
	// /auth/verify and /clients are paths of the API too, without its prefix. /api-tattoo is
	// a studio's page, not the API.
	for _, target := range []string{"/", "/casa-negra", "/api-tattoo", "/app/clients", "/auth/verify?token=x", "/clients", "/u/tok", "/index.html"} {
		res := serve(t, http.MethodGet, target)
		if res.Code != http.StatusOK || res.Body.String() != indexHTML {
			t.Errorf("GET %s = %d, want the app shell", target, res.Code)
		}
		if got := res.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
			t.Errorf("GET %s Content-Type = %q", target, got)
		}
		// A cached shell would point at scripts the next release no longer has.
		if got := res.Header().Get("Cache-Control"); got != "no-cache" {
			t.Errorf("GET %s Cache-Control = %q, want no-cache", target, got)
		}
	}
}

func TestAssets(t *testing.T) {
	res := serve(t, http.MethodGet, "/assets/index-abc.js")
	if res.Code != http.StatusOK || res.Body.String() != script {
		t.Fatalf("script = %d, want its content", res.Code)
	}
	if got := res.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("script Cache-Control = %q", got)
	}
	if got := res.Header().Get("Content-Type"); got != "text/javascript; charset=utf-8" {
		t.Errorf("script Content-Type = %q", got)
	}
	if got := serve(t, http.MethodGet, "/assets/hanken-abc.woff2").Header().Get("Content-Type"); got != "font/woff2" {
		t.Errorf("font Content-Type = %q", got)
	}
	if got := serve(t, http.MethodGet, "/robots.txt").Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("robots.txt Cache-Control = %q, want no-cache: its name has no hash", got)
	}
}

// A script of an older release is gone, and says so: the shell in its place would reach the
// browser as a broken module.
func TestMissingAssetIsNotFound(t *testing.T) {
	for _, target := range []string{"/assets/index-old.js", "/assets/"} {
		if res := serve(t, http.MethodGet, target); res.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", target, res.Code)
		}
	}
}

func TestCompression(t *testing.T) {
	res := serve(t, http.MethodGet, "/assets/index-abc.js", "Accept-Encoding", "br, gzip")
	if got := res.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	zr, err := gzip.NewReader(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := io.ReadAll(zr)
	if err != nil || string(plain) != script {
		t.Fatalf("gzip body does not hold the script (err %v)", err)
	}
	for _, accept := range []string{"", "br", "gzip;q=0"} {
		res := serve(t, http.MethodGet, "/assets/index-abc.js", "Accept-Encoding", accept)
		if got := res.Header().Get("Content-Encoding"); got != "" {
			t.Errorf("Accept-Encoding %q: Content-Encoding = %q, want none", accept, got)
		}
		if got := res.Header().Get("Vary"); got != "Accept-Encoding" {
			t.Errorf("Accept-Encoding %q: Vary = %q", accept, got)
		}
	}
	// A font is compressed already.
	if got := serve(t, http.MethodGet, "/assets/hanken-abc.woff2", "Accept-Encoding", "gzip").Header().Get("Content-Encoding"); got != "" {
		t.Errorf("font Content-Encoding = %q, want none", got)
	}
}

func TestRevalidation(t *testing.T) {
	etag := serve(t, http.MethodGet, "/").Header().Get("ETag")
	if etag == "" {
		t.Fatal("the shell has no ETag")
	}
	if res := serve(t, http.MethodGet, "/casa-negra", "If-None-Match", etag); res.Code != http.StatusNotModified {
		t.Errorf("revalidating the shell = %d, want 304", res.Code)
	}
}

func TestPagesAreReadOnly(t *testing.T) {
	res := serve(t, http.MethodPost, "/clients")
	if res.Code != http.StatusMethodNotAllowed || res.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("POST /clients = %d, Allow %q", res.Code, res.Header().Get("Allow"))
	}
	if got := serve(t, http.MethodHead, "/").Body.String(); got != "" {
		t.Errorf("HEAD / has a body: %q", got)
	}
}

func TestNewNeedsAnIndex(t *testing.T) {
	if _, err := webapp.New(echoPath, fstest.MapFS{"assets/a.js": {Data: []byte("x")}}, "", nil); err == nil {
		t.Fatal("New accepted a directory with no index.html")
	}
}

// Whatever theme the build wrote (VITE_THEME), WEB_THEME replaces it.
func TestThemeIsSetInTheShellAtBoot(t *testing.T) {
	for _, built := range []string{"studio-ink", "neon-2"} {
		files := build()
		files["index.html"] = &fstest.MapFile{Data: []byte(`<!doctype html><html lang="pt-PT" data-theme="` + built + `"><div id=root></div>`)}
		h, err := webapp.New(echoPath, files, "cyberpunk", nil)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/casa-negra", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if body := rec.Body.String(); !strings.Contains(body, `data-theme="cyberpunk"`) || strings.Contains(body, built) {
			t.Errorf("built %s: shell = %q, want data-theme=\"cyberpunk\" only", built, body)
		}
	}
}

// A build whose shell has no theme attribute to set is a build of another shape: refuse it at boot
// rather than serve a theme nobody asked for.
func TestThemeNeedsTheAttribute(t *testing.T) {
	if _, err := webapp.New(echoPath, build(), "cyberpunk", nil); err == nil {
		t.Error("a shell without data-theme was accepted with a theme")
	}
	files := build()
	files["index.html"] = &fstest.MapFile{Data: []byte(`<html data-theme="a"><body data-theme="b">`)}
	if _, err := webapp.New(echoPath, files, "cyberpunk", nil); err == nil {
		t.Error("a shell with two data-theme attributes was accepted")
	}
}

// Without WEB_THEME the shell is served as built.
func TestNoThemeKeepsTheBuild(t *testing.T) {
	files := build()
	files["index.html"] = &fstest.MapFile{Data: []byte(`<html data-theme="studio-ink">`)}
	h, err := webapp.New(echoPath, files, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	if got := rec.Body.String(); got != `<html data-theme="studio-ink">` {
		t.Errorf("shell = %q, want it unchanged", got)
	}
}

func TestPersonalLinksReachTheAPIUnstripped(t *testing.T) {
	rec := serve(t, http.MethodGet, "/c/abc")
	if rec.Header().Get("X-From") != "api" || !strings.HasPrefix(rec.Body.String(), "/c/abc?") {
		t.Errorf("/c/abc: from %q, body %q; want the API with the path as it is", rec.Header().Get("X-From"), rec.Body)
	}
	// A studio's slug that starts with c is a page.
	for _, target := range []string{"/cxyz", "/c"} {
		if rec := serve(t, http.MethodGet, target); rec.Header().Get("X-From") == "api" || rec.Body.String() != indexHTML {
			t.Errorf("%s reached the API, want the page", target)
		}
	}
}

// The path of a booking's page is its key: it stays out of other sites' logs and of search engines.
func TestABookingsPageKeepsItsAddress(t *testing.T) {
	for _, target := range []string{"/demo/booking/tok3n", "/demo/booking/tok3n/", "/demo/booking/tok3n/later?x=1"} {
		res := serve(t, http.MethodGet, target)
		if res.Code != http.StatusOK || res.Body.String() != indexHTML {
			t.Fatalf("GET %s = %d %q, want the shell", target, res.Code, res.Body)
		}
		if got := res.Header().Get("Referrer-Policy"); got != "same-origin" {
			t.Errorf("GET %s: Referrer-Policy = %q, want same-origin", target, got)
		}
		if got := res.Header().Get("X-Robots-Tag"); got != "noindex" {
			t.Errorf("GET %s: X-Robots-Tag = %q, want noindex", target, got)
		}
	}
}

func TestOtherPagesSetNoReferrerPolicy(t *testing.T) {
	for _, target := range []string{"/", "/demo", "/demo/book", "/demo/booking", "/demo/bookings/x", "/booking/x", "/app/x/booking/y"} {
		res := serve(t, http.MethodGet, target)
		for _, name := range []string{"Referrer-Policy", "X-Robots-Tag"} {
			if got := res.Header().Get(name); got != "" {
				t.Errorf("GET %s: %s = %q, want none", target, name, got)
			}
		}
	}
}
