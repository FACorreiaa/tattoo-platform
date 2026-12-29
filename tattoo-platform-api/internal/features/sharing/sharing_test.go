package sharing_test

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"strings"
	"testing"

	"github.com/google/uuid"

	"tt-platform-api/internal/features/sharing"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/media"
)

var (
	postID  = uuid.MustParse("0198b2a0-0000-7000-8000-000000000001")
	coverID = uuid.MustParse("0198b2a0-0000-7000-8000-000000000002")
)

// world is a studio, casa-negra, and its posts, as the public lookups give them.
type world struct {
	page    tenancy.PublicPage
	latest  *sharing.Image
	post    sharing.Post
	err     error // of every lookup
	lookups int
}

func (w *world) PublicPage(_ context.Context, slug string) (tenancy.PublicPage, error) {
	w.lookups++
	if w.err != nil {
		return tenancy.PublicPage{}, w.err
	}
	if !strings.EqualFold(slug, "casa-negra") {
		return tenancy.PublicPage{}, tenancy.ErrStudioNotFound
	}
	return w.page, nil
}

func (w *world) LatestImage(context.Context, string) (*sharing.Image, error) { return w.latest, w.err }

func (w *world) Post(_ context.Context, _ string, id uuid.UUID) (sharing.Post, error) {
	if id != postID {
		return sharing.Post{}, sharing.ErrNotFound
	}
	return w.post, w.err
}

func newWorld() *world {
	return &world{page: tenancy.PublicPage{Studio: tenancy.Studio{Slug: "casa-negra", Name: "Casa Negra", DefaultLocale: "pt-PT"}}}
}

func (w *world) service() *sharing.Service { return sharing.NewService(w, w, "https://x.test") }

func TestStudioPage(t *testing.T) {
	w := newWorld()
	w.page.Profile.Bio = "Blackwork\n\nno  Porto."
	w.page.Profile.Cover = &tenancy.Image{MediaID: coverID, Variants: []media.Variant{
		{Box: 400, Width: 400, Height: 300, Ext: "jpg"}, {Box: 800, Width: 800, Height: 600, Ext: "jpg"}, {Box: 1600, Width: 1600, Height: 1200, Ext: "jpg"},
	}}
	p, ok := w.service().Page(t.Context(), "/casa-negra")
	if !ok || p.Title != "Casa Negra" || p.SiteName != "Casa Negra" || p.Description != "Blackwork no Porto." || p.Locale != "pt_PT" {
		t.Errorf("page = %+v, %v", p, ok)
	}
	// 800: WhatsApp drops a picture over 600 KB, which a 1600 photo can pass.
	if want := "https://x.test/api/public/media/casa-negra/" + coverID.String() + "/800.jpg"; p.Image != want || p.ImageWidth != 800 || p.ImageHeight != 600 || p.ImageAlt != "Casa Negra" {
		t.Errorf("image = %s %d×%d %q, want %s", p.Image, p.ImageWidth, p.ImageHeight, p.ImageAlt, want)
	}
}

// The page leads with its cover, so the shell asks for it at once: with the addresses of the API's answer and the
// sizes the page itself gives it (heroSizes in the web app), or the browser fetches a second one.
func TestStudioPageAsksForItsCover(t *testing.T) {
	w := newWorld()
	cover := func(width, height int) *tenancy.Image {
		return &tenancy.Image{MediaID: coverID, Width: width, Height: height, Variants: []media.Variant{
			{Box: 400, Width: 400, Height: 250, Ext: "jpg"}, {Box: 800, Width: 790, Height: 500, Ext: "jpg"},
		}}
	}
	at := "/api/public/media/casa-negra/" + coverID.String()
	for _, tc := range []struct {
		width, height int
		sizes         string
	}{
		// The cases of publicImage.test.ts.
		{1600, 1067, "(min-width: 64rem) 59vw, (min-width: 40rem) 100vw, 188vw"},
		{1000, 1500, "(min-width: 64rem) 59vw, 100vw"},
		{3000, 1000, "(min-width: 64rem) 59vw, (min-width: 40rem) 169vw, 375vw"},
		{1600, 1000, "(min-width: 64rem) 59vw, (min-width: 40rem) 100vw, 200vw"},
	} {
		w.page.Cover = cover(tc.width, tc.height)
		p, _ := w.service().Page(t.Context(), "/casa-negra")
		if want := at + "/400.jpg 400w, " + at + "/800.jpg 790w"; p.First.SrcSet != want || p.First.Sizes != tc.sizes {
			t.Errorf("%d×%d: first = %+v, want %q at %q", tc.width, tc.height, p.First, want, tc.sizes)
		}
	}
	if p, _ := w.service().Page(t.Context(), "/casa-negra/intake"); p.First.SrcSet != "" {
		t.Errorf("the form asks for %+v, a picture it does not show", p.First)
	}
	w.page.Cover = nil
	if p, _ := w.service().Page(t.Context(), "/casa-negra"); p.First.SrcSet != "" {
		t.Errorf("without a cover: %+v", p.First)
	}
}

func TestAPNGIsSharedSmaller(t *testing.T) {
	w := newWorld()
	w.page.Profile.Cover = &tenancy.Image{MediaID: coverID, Variants: []media.Variant{{Box: 400, Ext: "png"}, {Box: 800, Ext: "png"}}}
	if p, _ := w.service().Page(t.Context(), "/casa-negra"); !strings.HasSuffix(p.Image, "/400.png") {
		t.Errorf("image = %s, want the 400 one", p.Image)
	}
}

func TestStudioPicture(t *testing.T) {
	w := newWorld()
	w.latest = &sharing.Image{Path: "/api/public/media/a/b/800.jpg", Width: 800, Height: 1000, Alt: "Lobo"}
	if p, _ := w.service().Page(t.Context(), "/casa-negra"); p.Image != "https://x.test/api/public/media/a/b/800.jpg" || p.ImageAlt != "Lobo" {
		t.Errorf("without a cover: %+v, want the newest photo", p)
	}
	w.latest = nil
	p, _ := w.service().Page(t.Context(), "/casa-negra")
	if !strings.HasPrefix(p.Image, "https://x.test/casa-negra/card.png?v=") || p.ImageWidth != 1200 || p.ImageHeight != 630 {
		t.Errorf("without any photo: %+v, want the card", p)
	}
	if p.Description != "Vê os trabalhos de Casa Negra." {
		t.Errorf("without a bio: %q", p.Description)
	}
	// Apps keep a picture by its address, so a renamed studio needs a new one.
	w.page.Name = "Casa Nova"
	if q, _ := w.service().Page(t.Context(), "/casa-negra"); q.Image == p.Image {
		t.Error("the renamed studio's card has the old address")
	}
}

func TestPostPage(t *testing.T) {
	w := newWorld()
	w.post = sharing.Post{Title: "Lobo", Caption: strings.Repeat("palavra ", 60), Image: sharing.Image{Path: "/p.jpg", Width: 800, Height: 900, Alt: "Um lobo"}}
	path := "/casa-negra/p/" + postID.String()
	p, ok := w.service().Page(t.Context(), path)
	if !ok || p.Title != "Lobo · Casa Negra" || p.Image != "https://x.test/p.jpg" || p.ImageAlt != "Um lobo" {
		t.Errorf("post = %+v, %v", p, ok)
	}
	if n := len([]rune(p.Description)); n > 200 || !strings.HasSuffix(p.Description, "palavra…") {
		t.Errorf("a long caption is %d characters: %q", n, p.Description)
	}
	w.post.Title, w.post.Caption = "", ""
	if p, _ = w.service().Page(t.Context(), path); p.Title != "Um trabalho de Casa Negra" || p.Description != "Vê os trabalhos de Casa Negra." {
		t.Errorf("untitled post = %+v", p)
	}
}

func TestFormAndPollPages(t *testing.T) {
	w := newWorld()
	w.page.DefaultLocale = "en"
	for path, title := range map[string]string{
		"/casa-negra/intake":                        "Ask for a quote: Casa Negra",
		"/casa-negra/poll/" + postID.String():       "A poll by Casa Negra",
		"/casa-negra/poll/" + postID.String() + "/": "A poll by Casa Negra",
	} {
		p, ok := w.service().Page(t.Context(), path)
		if !ok || p.Title != title || p.Locale != "en_US" || p.Description == "" || p.Image == "" {
			t.Errorf("%s = %+v, %v", path, p, ok)
		}
	}
}

func TestNothingToSay(t *testing.T) {
	w := newWorld()
	s := w.service()
	for _, path := range []string{
		"/ghost", "/casa-negra/p/" + coverID.String(), // no such studio; a draft or no such post
	} {
		if p, ok := s.Page(t.Context(), path); ok {
			t.Errorf("%s = %+v, want nothing", path, p)
		}
	}
	w.lookups = 0
	for _, path := range []string{
		"/", "/app/clients", "/u/tok", "/auth/verify", "/casa-negra/p/not-an-id", "/casa-negra/poll/not-an-id",
		"/casa-negra/other", "/casa-negra/p/" + postID.String() + "/more",
	} {
		if p, ok := s.Page(t.Context(), path); ok {
			t.Errorf("%s = %+v, want nothing", path, p)
		}
	}
	if w.lookups != 0 {
		t.Errorf("%d lookups for paths that are no public page", w.lookups)
	}
	w.err = errors.New("database down")
	if _, ok := s.Page(t.Context(), "/casa-negra"); ok {
		t.Error("a failed lookup gave a page")
	}
	if b, err := s.Card(t.Context(), "/casa-negra/card.png"); b != nil || err == nil {
		t.Error("a failed lookup passed for a studio without a card")
	}
}

func TestCard(t *testing.T) {
	names := []string{
		"loulopesstudiobeta", "Łukasz & Conceição Tatuagens", "刺青", "🐺", "Ink 🐺", strings.Repeat("muito comprido ", 20), strings.Repeat("x", 200), "",
	}
	seen := map[string]string{}
	for _, name := range names {
		w := newWorld()
		w.page.Name = name
		b, err := w.service().Card(t.Context(), "/casa-negra/card.png")
		if err != nil {
			t.Fatalf("%q: %v", name, err)
		}
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("%q: %v", name, err)
		}
		if s := img.Bounds().Size(); s.X != 1200 || s.Y != 630 || len(b) > 300_000 {
			t.Errorf("%q: %v, %d bytes", name, s, len(b))
		}
		// Nothing is drawn over the right margin, however long the name.
		for y := range 630 {
			for x := 1130; x < 1200; x++ {
				if img.At(x, y) != img.At(1199, 0) {
					t.Fatalf("%q: ink at %d,%d", name, x, y)
				}
			}
		}
		seen[name] = string(b)
	}
	// A name the fonts cannot write shows the slug instead of empty boxes.
	if seen["刺青"] != seen["🐺"] || seen["刺青"] != seen[""] || seen["刺青"] == seen["loulopesstudiobeta"] {
		t.Error("unwritable names do not share the slug's card")
	}
	if b, err := newWorld().service().Card(t.Context(), "/ghost/card.png"); b != nil || err != nil {
		t.Error("a studio that does not exist has a card")
	}
	if b, err := newWorld().service().Card(t.Context(), "/casa-negra"); b != nil || err != nil {
		t.Error("a page is a card")
	}
}
