package sharing

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed" // the fonts
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/text/unicode/norm"

	"tt-platform-api/internal/features/tenancy"
)

// The card is the picture of a studio that has no photo yet: its name, on paper, beside a
// strip of ink. 1200 × 630 is the shape the apps show in full.
const (
	cardWidth, cardHeight = 1200, 630

	cardLeft   = 96
	cardRight  = 80
	cardStrip  = 20
	kindLine   = 118 // baselines
	bottomLine = 534
	nameMiddle = 300
	maxCards   = 200 // about 30 KB each

	cardDesign = "1" // change it with the drawing: the apps keep a picture by its address
)

// Studio Ink, light (packages/ui-tokens/themes/studio-ink.css).
var (
	paper     = color.RGBA{0xf5, 0xf0, 0xe8, 0xff}
	ink       = color.RGBA{0x1a, 0x16, 0x12, 0xff}
	softInk   = color.RGBA{0x55, 0x4b, 0x40, 0xff}
	vermilion = color.RGBA{0xec, 0x5a, 0x33, 0xff}
)

// nameSizes are tried largest first; the last one takes any name, cut short if need be.
var nameSizes = []struct {
	size  float64
	lines int
}{{104, 2}, {88, 2}, {72, 3}, {56, 3}}

var (
	//go:embed fonts/bodoni-moda.ttf
	bodoniTTF []byte
	//go:embed fonts/hanken-grotesk.ttf
	hankenTTF []byte

	serif = sync.OnceValues(func() (*opentype.Font, error) { return opentype.Parse(bodoniTTF) })
	sans  = sync.OnceValues(func() (*opentype.Font, error) { return opentype.Parse(hankenTTF) })
)

func cardKey(st tenancy.Studio) string {
	return strings.Join([]string{cardDesign, st.DefaultLocale, st.Slug, st.Name}, "\x00")
}

func cardVersion(st tenancy.Studio) string {
	sum := sha256.Sum256([]byte(cardKey(st)))
	return hex.EncodeToString(sum[:4])
}

// Card is the studio card at path, /{slug}/card.png, or nil when no studio has that slug.
func (s *Service) Card(ctx context.Context, path string) ([]byte, error) {
	slug, ok := strings.CutSuffix(strings.TrimPrefix(path, "/"), "/card.png")
	if !ok || slug == "" || strings.Contains(slug, "/") {
		return nil, nil
	}
	st, err := s.studios.PublicPage(ctx, slug)
	if errors.Is(err, tenancy.ErrStudioNotFound) {
		return nil, nil
	}
	if err != nil {
		report(ctx, "card", err)
		return nil, err
	}
	b, err := s.card(st.Studio)
	if err != nil {
		report(ctx, "card", err)
	}
	return b, err
}

// card draws st's card once and keeps it. The lock is held while drawing, so requests from
// outside cannot make this process draw more than one at a time.
func (s *Service) card(st tenancy.Studio) ([]byte, error) {
	key := cardKey(st)
	s.mu.Lock()
	defer s.mu.Unlock()
	if b, ok := s.cards[key]; ok {
		return b, nil
	}
	b, err := drawCard(st)
	if err != nil {
		return nil, fmt.Errorf("sharing: draw card: %w", err)
	}
	if len(s.cards) >= maxCards {
		clear(s.cards)
	}
	s.cards[key] = b
	return b, nil
}

func drawCard(st tenancy.Studio) ([]byte, error) {
	nameFont, err := serif()
	if err != nil {
		return nil, err
	}
	textFont, err := sans()
	if err != nil {
		return nil, err
	}
	msg := messages{locale: st.DefaultLocale}
	kind, line := msg.text("share.card.kind"), msg.text("share.card.line")
	if msg.err != nil {
		return nil, msg.err
	}

	img := image.NewRGBA(image.Rect(0, 0, cardWidth, cardHeight))
	draw.Draw(img, img.Bounds(), image.NewUniform(paper), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 0, cardStrip, cardHeight), image.NewUniform(vermilion), image.Point{}, draw.Src)

	small, err := face(textFont, 32)
	if err != nil {
		return nil, err
	}
	write(img, small, ink, kindLine, kind)
	large, err := face(textFont, 40)
	if err != nil {
		return nil, err
	}
	write(img, large, softInk, bottomLine, line)

	name := writable(nameFont, st)
	for i, try := range nameSizes {
		f, err := face(nameFont, try.size)
		if err != nil {
			return nil, err
		}
		lines, fits := wrap(f, name, try.lines)
		if !fits && i < len(nameSizes)-1 {
			continue
		}
		step := int(try.size * 1.1)
		y := nameMiddle - step*(len(lines)-1)/2 + int(try.size*0.35)
		for _, l := range lines {
			write(img, f, ink, y, l)
			y += step
		}
		break
	}

	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func face(f *opentype.Font, size float64) (font.Face, error) {
	return opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
}

func write(img draw.Image, f font.Face, c color.Color, baseline int, s string) {
	d := font.Drawer{Dst: img, Src: image.NewUniform(c), Face: f, Dot: fixed.P(cardLeft, baseline)}
	d.DrawString(s)
}

// writable is the studio's name without what f cannot write (an emoji, say). When a letter
// is missing the rest would be another name, so the card shows the slug.
func writable(f *opentype.Font, st tenancy.Studio) string {
	var b strings.Builder
	for _, r := range norm.NFC.String(st.Name) {
		if unicode.IsSpace(r) {
			b.WriteByte(' ')
			continue
		}
		if i, err := f.GlyphIndex(nil, r); err == nil && i != 0 {
			b.WriteRune(r)
		} else if unicode.IsLetter(r) {
			return st.Slug
		}
	}
	if name := strings.Join(strings.Fields(b.String()), " "); name != "" {
		return name
	}
	return st.Slug
}

// wrap breaks s at its spaces into at most limit lines that fit the card. When it cannot, fits is
// false and the last line, or a word too long for its line, ends in an ellipsis.
func wrap(f font.Face, s string, limit int) (lines []string, fits bool) {
	const room = cardWidth - cardLeft - cardRight
	wide := func(s string) bool { return font.MeasureString(f, s).Ceil() > room }
	fits = true
	words := strings.Fields(s)
	for i := 0; i < len(words); {
		line := words[i]
		i++
		for i < len(words) && !wide(line+" "+words[i]) {
			line += " " + words[i]
			i++
		}
		last := len(lines) == limit-1 && i < len(words)
		if last || wide(line) {
			fits = false
			r := []rune(line)
			for len(r) > 0 && wide(string(r)+"…") {
				r = r[:len(r)-1]
			}
			line = strings.TrimRight(string(r), " ") + "…"
		}
		lines = append(lines, line)
		if last {
			break
		}
	}
	return lines, fits
}
