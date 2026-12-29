// Package sharing says what a public page is about when its link is shared: the title, the
// text and the picture that WhatsApp, Instagram and the like show. It reads only what those
// pages already show to anyone.
package sharing

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/google/uuid"

	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/i18n"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/webapp"
)

// maxDescription is in characters; the apps show less than this.
const maxDescription = 200

// The largest variants shared. WhatsApp shows no picture over 600 KB (developers.facebook.com,
// WhatsApp link previews), which a 1600 photo can pass, and an 800 PNG too: a drawing with
// transparency is stored as PNG.
const (
	maxImageBox = 800
	maxPNGBox   = 400
)

// ErrNotFound is a post that is not public.
var ErrNotFound = errors.New("sharing: not found")

// Image is a public photo: Path is where this origin serves it.
type Image struct {
	Path          string
	Width, Height int
	Alt           string
}

// Post is a published post.
type Post struct {
	Title, Caption string // empty when none
	Image          Image  // its cover
}

// Studios finds a studio's public page by slug, or tenancy.ErrStudioNotFound.
type Studios interface {
	PublicPage(ctx context.Context, slug string) (tenancy.PublicPage, error)
}

// Posts reads a studio's published posts, and no others.
type Posts interface {
	// LatestImage is the cover of the newest one, nil when there is none.
	LatestImage(ctx context.Context, slug string) (*Image, error)
	// Post is one, or ErrNotFound.
	Post(ctx context.Context, slug string, id uuid.UUID) (Post, error)
}

// Service is the webapp.Pages of the public studio pages.
type Service struct {
	studios Studios
	posts   Posts
	baseURL string

	mu    sync.Mutex
	cards map[string][]byte // by cardKey
}

var _ webapp.Pages = (*Service)(nil)

// NewService returns a Service whose pictures are on baseURL, the public origin.
func NewService(studios Studios, posts Posts, baseURL string) *Service {
	return &Service{studios: studios, posts: posts, baseURL: strings.TrimSuffix(baseURL, "/"), cards: map[string][]byte{}}
}

// The public pages: /{slug}, /{slug}/p/{id}, /{slug}/intake and /{slug}/poll/{id}.
type kind int

const (
	studioPage kind = iota
	postPage
	intakePage
	pollPage
)

// parse is the page at path; ok is false when it is none of the public ones. A console path
// such as /app is a studio's by shape, and tenancy refuses its reserved slug.
func parse(path string) (k kind, slug string, id uuid.UUID, ok bool) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	slug = parts[0]
	switch {
	case slug == "":
		return 0, "", uuid.Nil, false
	case len(parts) == 1:
		return studioPage, slug, uuid.Nil, true
	case len(parts) == 2 && parts[1] == "intake":
		return intakePage, slug, uuid.Nil, true
	case len(parts) == 3 && (parts[1] == "p" || parts[1] == "poll"):
		id, err := uuid.Parse(parts[2])
		if err != nil {
			return 0, "", uuid.Nil, false
		}
		if parts[1] == "p" {
			return postPage, slug, id, true
		}
		return pollPage, slug, id, true
	}
	return 0, "", uuid.Nil, false
}

// Page is what the page at path says about itself. It is false for any other path, for a
// studio or post that is not public, and when a lookup fails: the page then opens without.
func (s *Service) Page(ctx context.Context, path string) (webapp.Page, bool) {
	k, slug, id, ok := parse(path)
	if !ok {
		return webapp.Page{}, false
	}
	p, err := s.page(ctx, k, slug, id)
	if err != nil {
		report(ctx, "page", err)
		return webapp.Page{}, false
	}
	return p, true
}

func (s *Service) page(ctx context.Context, k kind, slug string, id uuid.UUID) (webapp.Page, error) {
	st, err := s.studios.PublicPage(ctx, slug)
	if err != nil {
		return webapp.Page{}, err
	}
	msg := messages{locale: st.DefaultLocale}
	p := webapp.Page{SiteName: st.Name, Locale: ogLocale(st.DefaultLocale)}
	var img *Image
	switch k {
	case postPage:
		post, err := s.posts.Post(ctx, st.Slug, id)
		if err != nil {
			return webapp.Page{}, err
		}
		p.Title = msg.text("share.post.untitled", st.Name)
		if post.Title != "" {
			p.Title = post.Title + " · " + st.Name
		}
		p.Description = post.Caption
		img = &post.Image
	case intakePage:
		p.Title, p.Description = msg.text("share.intake.title", st.Name), msg.text("share.intake.description", st.Name)
	case pollPage:
		p.Title, p.Description = msg.text("share.poll.title", st.Name), msg.text("share.poll.description")
	default:
		p.Title, p.Description = st.Name, st.Profile.Bio
		p.First = heroPicture(st)
	}
	if p.Description = shorten(p.Description); p.Description == "" {
		p.Description = msg.text("share.studio.description", st.Name)
	}
	if img == nil {
		if img, err = s.studioImage(ctx, st); err != nil {
			return webapp.Page{}, err
		}
	}
	p.Image, p.ImageWidth, p.ImageHeight, p.ImageAlt = s.baseURL+img.Path, img.Width, img.Height, img.Alt
	return p, msg.err
}

// heroPicture is the photo the studio's page leads with, as the web app asks for it: srcSet and heroSizes of
// publicImage.ts, which must say the same. Below 64rem the photo fills a crop of 16:9, and below 40rem of 4:5, so one
// wider than the crop is drawn wider than the screen.
func heroPicture(st tenancy.PublicPage) webapp.Picture {
	c := st.Cover
	if c == nil || len(c.Variants) == 0 || c.Width <= 0 || c.Height <= 0 {
		return webapp.Picture{}
	}
	set := make([]string, 0, len(c.Variants))
	for _, v := range c.Variants {
		set = append(set, fmt.Sprintf("%s %dw", media.PublicPath(st.Slug, c.MediaID, v.Box, v.Ext), v.Width))
	}
	// The width drawn, in hundredths of the screen's, rounded up.
	drawn := func(cropWidth, cropHeight int) int {
		over := cropWidth * c.Height
		return max(100, (100*cropHeight*c.Width+over-1)/over)
	}
	sizes := "(min-width: 64rem) 59vw, "
	tablet, phone := drawn(16, 9), drawn(4, 5)
	if tablet != phone {
		sizes += fmt.Sprintf("(min-width: 40rem) %dvw, ", tablet)
	}
	return webapp.Picture{SrcSet: strings.Join(set, ", "), Sizes: sizes + fmt.Sprintf("%dvw", phone)}
}

// studioImage is the studio's cover, else its newest published photo, else its card.
func (s *Service) studioImage(ctx context.Context, st tenancy.PublicPage) (*Image, error) {
	if c := st.Profile.Cover; c != nil && len(c.Variants) > 0 {
		v := c.Variants[Largest(len(c.Variants), c.Variants[0].Ext == "png", func(i int) int { return c.Variants[i].Box })]
		return &Image{Path: media.PublicPath(st.Slug, c.MediaID, v.Box, v.Ext), Width: v.Width, Height: v.Height, Alt: st.Name}, nil
	}
	img, err := s.posts.LatestImage(ctx, st.Slug)
	if err != nil || img != nil {
		return img, err
	}
	return &Image{
		Path:  "/" + st.Slug + "/card.png?v=" + cardVersion(st.Studio),
		Width: cardWidth, Height: cardHeight, Alt: st.Name,
	}, nil
}

// Largest is the index of the variant to share out of n, smallest box first: the largest
// whose box is at most maxImageBox, or maxPNGBox for a PNG, else the first.
func Largest(n int, isPNG bool, box func(i int) int) int {
	limit := maxImageBox
	if isPNG {
		limit = maxPNGBox
	}
	best := 0
	for i := range n {
		if box(i) <= limit {
			best = i
		}
	}
	return best
}

// shorten is s on one line, cut at a word to at most maxDescription characters.
func shorten(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= maxDescription {
		return s
	}
	cut := string(r[:maxDescription-1])
	if i := strings.LastIndexByte(cut, ' '); i > 0 {
		cut = cut[:i]
	}
	return cut + "…"
}

func ogLocale(locale string) string {
	switch locale {
	case "en":
		return "en_US"
	case "es":
		return "es_ES"
	default:
		return "pt_PT"
	}
}

// messages reads one locale's catalog and keeps the first error.
type messages struct {
	locale string
	err    error
}

func (m *messages) text(key string, args ...any) string {
	s, err := i18n.Message(m.locale, key)
	if err != nil {
		m.err = errors.Join(m.err, err)
		return ""
	}
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, args...)
}

// report logs an error that is not simply "there is no such page".
func report(ctx context.Context, what string, err error) {
	if errors.Is(err, tenancy.ErrStudioNotFound) || errors.Is(err, ErrNotFound) || errors.Is(err, context.Canceled) {
		return
	}
	slog.WarnContext(ctx, "share preview unavailable", "what", what, "err", err)
}
