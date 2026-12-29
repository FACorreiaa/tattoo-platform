package webapp

import (
	"bytes"
	"context"
	"errors"
	"html"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// cardFile is the last part of a page's drawn picture: /{slug}/card.png.
const cardFile = "/card.png"

// pageTimeout bounds the lookups for one page. The page works without them, so a slow
// database must not hold it back.
const pageTimeout = time.Second

// Page is what one address says about itself to the apps that preview a shared link
// (WhatsApp, Instagram, iMessage…). They run no script, so it has to be in the HTML.
type Page struct {
	Title, Description, SiteName string
	Locale                       string // "pt_PT"
	Image                        string // absolute
	ImageWidth, ImageHeight      int
	ImageAlt                     string
	First                        Picture // what the page leads with; the zero Picture for none
}

// Picture is an image in several sizes, as the page's own <img> has it: srcset and sizes, letter for letter, or
// the browser fetches it twice.
type Picture struct {
	SrcSet, Sizes string
}

// Pages describes the public pages. path is the request's, starting with a slash.
type Pages interface {
	// Page is false for a path that has nothing to say, which then gets the shell as built.
	Page(ctx context.Context, path string) (Page, bool)
	// Card is the PNG at path, which ends in /card.png: nil when there is none, an error when
	// it cannot be told now.
	Card(ctx context.Context, path string) ([]byte, error)
}

var shellTitle = regexp.MustCompile(`<title>[^<]*</title>`)

// checkTitle refuses a shell that describe could not write to.
func checkTitle(shell []byte) error {
	if len(shellTitle.FindAllIndex(shell, 2)) != 1 {
		return errors.New("webapp: " + indexFile + " has no single <title> to describe a page in")
	}
	return nil
}

// describe is the shell with p's title, preview tags and first picture in place of its title. Every value
// is text a studio wrote, so every value is escaped. There is no og:url: apps would open it
// in place of the link that was shared, and drop the gallery filter in its query.
func describe(shell []byte, p Page) []byte {
	var b strings.Builder
	b.WriteString("<title>" + html.EscapeString(p.Title) + "</title>")
	tag := func(attr, name, value string) {
		if value != "" {
			b.WriteString("\n    <meta " + attr + `="` + name + `" content="` + html.EscapeString(value) + `" />`)
		}
	}
	tag("name", "description", p.Description)
	tag("property", "og:type", "website")
	tag("property", "og:title", p.Title)
	tag("property", "og:description", p.Description)
	tag("property", "og:site_name", p.SiteName)
	tag("property", "og:locale", p.Locale)
	if p.Image != "" {
		tag("property", "og:image", p.Image)
		if p.ImageWidth > 0 && p.ImageHeight > 0 {
			tag("property", "og:image:width", strconv.Itoa(p.ImageWidth))
			tag("property", "og:image:height", strconv.Itoa(p.ImageHeight))
		}
		tag("property", "og:image:alt", p.ImageAlt)
		tag("name", "twitter:card", "summary_large_image")
	}
	// The page learns of its picture only once the app and the studio are here. Said in the HTML, it is on its way
	// with them, and before the photos below it.
	if p.First.SrcSet != "" {
		b.WriteString("\n    " + `<link rel="preload" as="image" imagesrcset="` + html.EscapeString(p.First.SrcSet) +
			`" imagesizes="` + html.EscapeString(p.First.Sizes) + `" fetchpriority="high" />`)
	}
	return shellTitle.ReplaceAllLiteral(shell, []byte(b.String()))
}

// servePage answers with the described shell, or reports false when path has nothing to say.
// It is not compressed: it is made anew for each request and is under 5 KB, so a gzip writer
// (about 1 MB of memory) would cost more than it saves.
func (s site) servePage(w http.ResponseWriter, r *http.Request, pages Pages) bool {
	ctx, cancel := context.WithTimeout(r.Context(), pageTimeout)
	defer cancel()
	p, ok := pages.Page(ctx, r.URL.Path)
	if !ok {
		return false
	}
	shell := s[indexFile]
	b := describe(shell.plain, p)
	file{plain: b, contentType: shell.contentType, etag: etagOf(b), cacheControl: shell.cacheControl}.serve(w, r)
	return true
}

func serveCard(w http.ResponseWriter, r *http.Request, pages Pages) {
	ctx, cancel := context.WithTimeout(r.Context(), pageTimeout)
	defer cancel()
	card, err := pages.Card(ctx, r.URL.Path)
	if err != nil {
		// Not a 404, which an app would remember.
		w.Header().Set("Retry-After", "5")
		http.Error(w, "try again", http.StatusServiceUnavailable)
		return
	}
	if card == nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "image/png")
	h.Set("Cache-Control", "public, max-age=86400")
	h.Set("ETag", `"`+etagOf(card)+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(card))
}
