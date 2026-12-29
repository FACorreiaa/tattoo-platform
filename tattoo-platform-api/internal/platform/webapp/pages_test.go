package webapp_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"tt-platform-api/internal/platform/webapp"
)

const pageShell = `<!doctype html><html data-theme="studio-ink"><head><title>Tattoo Platform</title></head><body><div id=root></div></body></html>`

// fakePages knows one page, /casa-negra, and its card.
type fakePages struct{ page webapp.Page }

func (f fakePages) Page(_ context.Context, path string) (webapp.Page, bool) {
	return f.page, path == "/casa-negra"
}

func (fakePages) Card(_ context.Context, path string) ([]byte, error) {
	switch path {
	case "/casa-negra/card.png":
		return []byte("\x89PNG card"), nil
	case "/busy/card.png":
		return nil, errors.New("database down")
	}
	return nil, nil
}

func servePages(t *testing.T, page webapp.Page, method, target string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	h, err := webapp.New(echoPath, fstest.MapFS{"index.html": {Data: []byte(pageShell)}}, "", fakePages{page})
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

var casaNegra = webapp.Page{
	Title: "Casa Negra", Description: "Blackwork in Porto", SiteName: "Casa Negra", Locale: "pt_PT",
	Image: "https://x.test/a.jpg", ImageWidth: 800, ImageHeight: 600, ImageAlt: "A wolf",
}

func TestASharedPageDescribesItself(t *testing.T) {
	res := servePages(t, casaNegra, http.MethodGet, "/casa-negra?tags=x")
	body := res.Body.String()
	for _, want := range []string{
		"<title>Casa Negra</title>",
		`<meta name="description" content="Blackwork in Porto" />`,
		`<meta property="og:type" content="website" />`,
		`<meta property="og:title" content="Casa Negra" />`,
		`<meta property="og:description" content="Blackwork in Porto" />`,
		`<meta property="og:site_name" content="Casa Negra" />`,
		`<meta property="og:locale" content="pt_PT" />`,
		`<meta property="og:image" content="https://x.test/a.jpg" />`,
		`<meta property="og:image:width" content="800" />`,
		`<meta property="og:image:height" content="600" />`,
		`<meta property="og:image:alt" content="A wolf" />`,
		`<meta name="twitter:card" content="summary_large_image" />`,
		"<div id=root></div>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("no %s in the page", want)
		}
	}
	if strings.Contains(body, "Tattoo Platform") {
		t.Error("the shell's own title is still there")
	}
	if res.Code != http.StatusOK || res.Header().Get("Content-Type") != "text/html; charset=utf-8" || res.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("answer = %d %v", res.Code, res.Header())
	}
}

func TestAPageAsksForItsFirstPicture(t *testing.T) {
	p := webapp.Page{Title: "Casa Negra", First: webapp.Picture{SrcSet: `/a/400.jpg 400w, /a/800.jpg" 800w`, Sizes: "(min-width: 64rem) 59vw, 100vw"}}
	body := servePages(t, p, http.MethodGet, "/casa-negra").Body.String()
	want := `<link rel="preload" as="image" imagesrcset="/a/400.jpg 400w, /a/800.jpg&#34; 800w" imagesizes="(min-width: 64rem) 59vw, 100vw" fetchpriority="high" />`
	if !strings.Contains(body, want) {
		t.Errorf("no %s in\n%s", want, body)
	}
	p.First = webapp.Picture{}
	if body := servePages(t, p, http.MethodGet, "/casa-negra").Body.String(); strings.Contains(body, "imagesrcset") {
		t.Errorf("a page without one asks for it:\n%s", body)
	}
}

func TestOtherPagesKeepTheShell(t *testing.T) {
	for _, target := range []string{"/", "/app/clients", "/u/tok", "/auth/verify?token=x", "/ghost"} {
		if got := servePages(t, casaNegra, http.MethodGet, target).Body.String(); got != pageShell {
			t.Errorf("GET %s = %q, want the shell untouched", target, got)
		}
	}
}

func TestPageTextIsEscaped(t *testing.T) {
	p := casaNegra
	p.Title = `</title><script>alert(1)</script>$1`
	p.Description = `" /><script>alert(2)</script>`
	p.ImageAlt = p.Description
	body := servePages(t, p, http.MethodGet, "/casa-negra").Body.String()
	if strings.Contains(body, "<script>") || strings.Count(body, "</title>") != 1 {
		t.Errorf("studio text reached the page as markup: %s", body)
	}
	if !strings.Contains(body, "&lt;/title&gt;&lt;script&gt;alert(1)&lt;/script&gt;$1</title>") {
		t.Errorf("the title was changed: %s", body)
	}
}

func TestASharedPageRevalidatesByItsContent(t *testing.T) {
	first := servePages(t, casaNegra, http.MethodGet, "/casa-negra").Header().Get("ETag")
	if res := servePages(t, casaNegra, http.MethodGet, "/casa-negra", "If-None-Match", first); res.Code != http.StatusNotModified {
		t.Errorf("same page = %d, want 304", res.Code)
	}
	p := casaNegra
	p.Title = "Casa Nova"
	if res := servePages(t, p, http.MethodGet, "/casa-negra", "If-None-Match", first); res.Code != http.StatusOK {
		t.Errorf("a changed page = %d, want 200", res.Code)
	}
}

func TestTheCardIsAnImage(t *testing.T) {
	res := servePages(t, casaNegra, http.MethodGet, "/casa-negra/card.png?v=1")
	h := res.Header()
	if res.Code != http.StatusOK || h.Get("Content-Type") != "image/png" || h.Get("Cache-Control") != "public, max-age=86400" || h.Get("ETag") == "" {
		t.Errorf("card = %d %v", res.Code, h)
	}
	// Not the shell: a crawler would take the page for a picture.
	if res := servePages(t, casaNegra, http.MethodGet, "/ghost/card.png"); res.Code != http.StatusNotFound {
		t.Errorf("no such card = %d, want 404", res.Code)
	}
	if res := servePages(t, casaNegra, http.MethodGet, "/busy/card.png"); res.Code != http.StatusServiceUnavailable {
		t.Errorf("a failed lookup = %d, want 503", res.Code)
	}
	if res := servePages(t, casaNegra, http.MethodPost, "/casa-negra/card.png"); res.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST card = %d, want 405", res.Code)
	}
}

func TestPagesNeedATitleToReplace(t *testing.T) {
	if _, err := webapp.New(echoPath, build(), "", fakePages{}); err == nil {
		t.Error("a shell without a title was accepted")
	}
}
