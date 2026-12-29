package webapp_test

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"tt-platform-api/internal/platform/webapp"
)

const bookLinks = `  <link rel="modulepreload" crossorigin href="/assets/book-abc.js" />
    <link rel="modulepreload" crossorigin href="/assets/field-abc.js" />
  </head>`

func listedBuild(list string) fstest.MapFS {
	return fstest.MapFS{
		"index.html":          {Data: []byte(pageShell)},
		"page-files.json":     {Data: []byte(list)},
		"assets/book-abc.js":  {Data: []byte("book")},
		"assets/field-abc.js": {Data: []byte("field")},
	}
}

const bookList = `{"/$slug/book": ["assets/book-abc.js", "assets/field-abc.js"]}`

func getFrom(t *testing.T, h http.Handler, target string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAListedPageNamesItsFiles(t *testing.T) {
	h, err := webapp.New(echoPath, listedBuild(bookList), "cyberpunk", fakePages{casaNegra})
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(strings.Replace(pageShell, "studio-ink", "cyberpunk", 1), "</head>", bookLinks, 1)
	for _, target := range []string{"/casa-negra/book", "/casa-negra/book?service=x&artist=y", "/casa-negra/book/"} {
		res := getFrom(t, h, target)
		if got := res.Body.String(); got != want {
			t.Errorf("GET %s =\n%s\nwant\n%s", target, got, want)
		}
		if res.Header().Get("Cache-Control") != "no-cache" || res.Header().Get("Content-Type") != "text/html; charset=utf-8" {
			t.Errorf("GET %s headers = %v", target, res.Header())
		}
		if again := getFrom(t, h, target, "If-None-Match", res.Header().Get("ETag")); again.Code != http.StatusNotModified {
			t.Errorf("GET %s again = %d, want 304", target, again.Code)
		}
	}
	for _, target := range []string{"/", "/book", "/casa-negra", "/casa-negra/intake", "/casa-negra/booking/tok", "/casa-negra/book/x", "/app/clients"} {
		if got := getFrom(t, h, target).Body.String(); strings.Contains(got, "modulepreload") {
			t.Errorf("GET %s names the booking form's files", target)
		}
	}
}

// The list is for the server: what a browser finds at its address is a page, as at any other.
func TestTheListIsNotServed(t *testing.T) {
	h, err := webapp.New(echoPath, listedBuild(bookList), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := getFrom(t, h, "/page-files.json").Body.String(); got != pageShell {
		t.Errorf("GET /page-files.json = %q, want the shell", got)
	}
}

func TestABadListIsRefused(t *testing.T) {
	for name, list := range map[string]string{
		"not JSON":                    `<html>`,
		"a file the build has not":    `{"/$slug/book": ["assets/gone.js"]}`,
		"a page that names no script": `{"/$slug/book": []}`,
	} {
		if _, err := webapp.New(echoPath, listedBuild(list), "", nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	headless := listedBuild(bookList)
	maps.Copy(headless, fstest.MapFS{"index.html": {Data: []byte("<title>x</title>")}})
	if _, err := webapp.New(echoPath, headless, "", nil); err == nil {
		t.Error("a shell with no </head> to write to: accepted")
	}
}
