// Package webapp serves the built web app and the API from one origin, in one process. The
// API's own routes have no prefix and some of them are also pages (/clients, /auth/…), so the
// browser reaches the API under /api/, as it does through Vite's proxy in development.
package webapp

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"
)

const (
	apiPrefix    = "/api"
	linkPrefix   = "/c/"      // a client's personal link, answered by the API as it is (no /api)
	healthPath   = "/healthz" // the cluster's probes, which do not go through the ingress
	indexFile    = "index.html"
	assetsPrefix = "assets/" // Vite puts a content hash in every name below it
)

// buildTheme is the attribute the web build writes on <html>, from VITE_THEME (studio-ink unless
// the build said otherwise).
var buildTheme = regexp.MustCompile(`data-theme="[a-z0-9-]*"`)

// bookingPage is a client's private page about their booking, /{slug}/booking/{token}, and
// whatever is under it: the address itself lets a person in.
var bookingPage = regexp.MustCompile(`^/[^/]+/booking/[^/]`)

// file is one built file, ready to send. gzipped is nil when compression does not help.
type file struct {
	plain, gzipped []byte
	contentType    string
	etag           string
	cacheControl   string
}

// New returns a handler that gives /healthz and /api/… (without the prefix) to api and
// answers everything else from files, the output of the web build. A path that is no file is
// a page of the single-page app and gets index.html.
//
// The files are read once, here: a request can only name something already in memory. A
// theme, when given, replaces the build's own on the shell's <html data-theme> (config
// checks that it is a slug); a shell without that attribute is refused.
//
// A page in the build's page-files.json gets a shell that also names the page's own files.
//
// pages, when not nil, writes what a public page is about into its shell, and draws cards.
func New(api http.Handler, files fs.FS, theme string, pages Pages) (http.Handler, error) {
	site, err := load(files, theme)
	if err != nil {
		return nil, err
	}
	if pages != nil {
		if err := checkTitle(site[indexFile].plain); err != nil {
			return nil, err
		}
	}
	listed, err := site.takePageFiles()
	if err != nil {
		return nil, err
	}
	stripped := http.StripPrefix(apiPrefix, api)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == healthPath:
			api.ServeHTTP(w, r)
		// With its slash: /cxyz is the page of a studio.
		case strings.HasPrefix(r.URL.Path, linkPrefix):
			api.ServeHTTP(w, r)
		// With its slash: /api-tattoo is the page of a studio.
		case strings.HasPrefix(r.URL.Path, apiPrefix+"/"):
			stripped.ServeHTTP(w, r)
		default:
			site.serve(w, r, pages, listed)
		}
	}), nil
}

type site map[string]file

func load(files fs.FS, theme string) (site, error) {
	s := site{}
	err := fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		if name == indexFile && theme != "" {
			if b, err = withTheme(b, theme); err != nil {
				return err
			}
		}
		f, err := newFile(name, b)
		if err != nil {
			return err
		}
		s[name] = f
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("webapp: read the web build: %w", err)
	}
	if _, ok := s[indexFile]; !ok {
		return nil, errors.New("webapp: the web build has no " + indexFile)
	}
	return s, nil
}

// withTheme sets the shell's theme, once, at boot.
func withTheme(shell []byte, theme string) ([]byte, error) {
	if len(buildTheme.FindAllIndex(shell, 2)) != 1 {
		return nil, errors.New("webapp: " + indexFile + " has no single data-theme attribute to set WEB_THEME on")
	}
	return buildTheme.ReplaceAllLiteral(shell, []byte(`data-theme="`+theme+`"`)), nil
}

func newFile(name string, b []byte) (file, error) {
	f := file{plain: b, contentType: contentType(name), etag: etagOf(b), cacheControl: "no-cache"}
	if strings.HasPrefix(name, assetsPrefix) {
		f.cacheControl = "public, max-age=31536000, immutable"
	}
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return file{}, err
	}
	if _, err := zw.Write(b); err != nil {
		return file{}, err
	}
	if err := zw.Close(); err != nil {
		return file{}, err
	}
	// Fonts and images are compressed already and gain next to nothing.
	if buf.Len() < len(b)*9/10 {
		f.gzipped = buf.Bytes()
	}
	return f, nil
}

func etagOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:12])
}

// contentType does not rely on the system's MIME table: the runtime image has none, and a
// browser refuses a script or a style with the wrong type.
func contentType(name string) string {
	switch ext := path.Ext(name); ext {
	case ".woff2":
		return "font/woff2"
	case ".webmanifest":
		return "application/manifest+json"
	case ".ico":
		return "image/x-icon"
	case ".txt":
		return "text/plain; charset=utf-8"
	default:
		if t := mime.TypeByExtension(ext); t != "" {
			return t
		}
		return "application/octet-stream"
	}
}

func (s site) serve(w http.ResponseWriter, r *http.Request, pages Pages, listed []listedPage) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	f, ok := s[name]
	if !ok {
		// A script of an earlier release, not a page: the shell in its place would reach the
		// browser as a broken module.
		if strings.HasPrefix(name, assetsPrefix) {
			http.NotFound(w, r)
			return
		}
		if bookingPage.MatchString(r.URL.Path) {
			// The page says both in its <meta> tags too, for a browser that got here from another
			// page of the app and never asked for this address.
			w.Header().Set("Referrer-Policy", "same-origin")
			w.Header().Set("X-Robots-Tag", "noindex")
		}
		f = s.shellOf(r.URL.Path, listed)
		if pages != nil {
			if strings.HasSuffix(r.URL.Path, cardFile) {
				serveCard(w, r, pages)
				return
			}
			if servePage(w, r, pages, f) {
				return
			}
		}
	}
	f.serve(w, r)
}

func (f file) serve(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", f.contentType)
	h.Set("Cache-Control", f.cacheControl)
	content, etag := f.plain, f.etag
	if f.gzipped != nil {
		h.Set("Vary", "Accept-Encoding")
		if acceptsGzip(r.Header.Get("Accept-Encoding")) {
			h.Set("Content-Encoding", "gzip")
			content, etag = f.gzipped, etag+"-gzip"
		}
	}
	h.Set("ETag", `"`+etag+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(content))
}

func acceptsGzip(header string) bool {
	for entry := range strings.SplitSeq(header, ",") {
		coding, params, _ := strings.Cut(entry, ";")
		if strings.EqualFold(strings.TrimSpace(coding), "gzip") {
			q := strings.ReplaceAll(params, " ", "")
			return q != "q=0" && !strings.HasPrefix(q, "q=0.0")
		}
	}
	return false
}
