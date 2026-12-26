package imaging

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"

	"golang.org/x/image/draw"

	"tt-platform-api/internal/platform/media"
)

// ErrAspect is a photo Instagram would not take whole enough: bringing it within 4:5 to
// 1.91:1 would cut more than an eighth of one side, or leave it under 320 px wide.
var ErrAspect = errors.New("imaging: the shape does not fit Instagram")

const (
	// instagramMinWidth and instagramMaxWidth are the widths Instagram keeps as they are.
	instagramMinWidth = 320
	instagramMaxWidth = 1440
	// instagramQuality is above the variants' own, because Instagram encodes it again.
	instagramQuality = 90
)

// ratio is a shape, width to height.
type ratio struct{ w, h int }

var (
	instagramTallest = ratio{4, 5}
	instagramWidest  = ratio{191, 100}
)

// instagramRatio is the shape a w×h photo ends with: its own, or the nearest Instagram
// takes.
func instagramRatio(w, h int) ratio {
	switch {
	case w*instagramTallest.h < h*instagramTallest.w:
		return instagramTallest
	case w*instagramWidest.h > h*instagramWidest.w:
		return instagramWidest
	}
	return ratio{w, h}
}

// croppedTo is the largest part of w×h in the shape r. ok is false when that cuts more
// than an eighth of the side it shortens. The part is never beyond r for a rounded pixel:
// a photo too tall comes out a hair wider than r, and one too wide a hair taller.
func croppedTo(r ratio, w, h int) (cw, ch int, ok bool) {
	switch {
	case w*r.h < h*r.w: // too tall
		return w, w * r.h / r.w, 8*w*r.h >= 7*h*r.w
	case w*r.h > h*r.w: // too wide
		return h * r.w / r.h, h, 8*h*r.w >= 7*w*r.h
	}
	return w, h, true
}

// InstagramFits says from a size alone whether Instagram will make a rendition of it.
func InstagramFits(w, h int) bool {
	if w <= 0 || h <= 0 {
		return false
	}
	cw, _, ok := croppedTo(instagramRatio(w, h), w, h)
	return ok && cw >= instagramMinWidth
}

// InstagramFitsWith says whether a w×h photo loses at most an eighth of one side when it
// is cropped to the shape a firstW×firstH photo ends with: Instagram shows every photo of
// a carousel in the shape of the first.
func InstagramFitsWith(firstW, firstH, w, h int) bool {
	if firstW <= 0 || firstH <= 0 || w <= 0 || h <= 0 {
		return false
	}
	_, _, ok := croppedTo(instagramRatio(firstW, firstH), w, h)
	return ok
}

// InstagramShape is the shape, width to height, that a w×h photo ends with at Instagram: its own,
// or the nearest one Instagram takes.
func InstagramShape(w, h int) (width, height int) {
	r := instagramRatio(w, h)
	return r.w, r.h
}

// Instagram makes the JPEG Instagram takes from one of our own variants: within 4:5 to
// 1.91:1 after a centre crop of at most an eighth of one side, at most 1440 px wide and
// never upscaled, with transparency on white and no metadata. A shape that needs more is
// ErrAspect. Anything larger than a variant is ErrTooLarge, before it is decoded.
func Instagram(variant []byte) (rendition []byte, w, h int, err error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(variant))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	box := media.Widths[len(media.Widths)-1]
	if cfg.Width > box || cfg.Height > 2*box {
		return nil, 0, 0, fmt.Errorf("%w: %dx%d is no variant", ErrTooLarge, cfg.Width, cfg.Height)
	}
	if !InstagramFits(cfg.Width, cfg.Height) {
		return nil, 0, 0, fmt.Errorf("%w: %dx%d", ErrAspect, cfg.Width, cfg.Height)
	}
	cw, ch, _ := croppedTo(instagramRatio(cfg.Width, cfg.Height), cfg.Width, cfg.Height)
	w, h = instagramSize(cw, ch)

	src, _, err := image.Decode(bytes.NewReader(variant))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	b := src.Bounds()
	if b.Dx() != cfg.Width || b.Dy() != cfg.Height {
		return nil, 0, 0, fmt.Errorf("%w: decoded %v, header said %dx%d", ErrUnsupported, b, cfg.Width, cfg.Height)
	}
	cropped := image.NewRGBA(image.Rect(0, 0, cw, ch))
	draw.Draw(cropped, cropped.Bounds(), image.White, image.Point{}, draw.Src)
	from := image.Pt(b.Min.X+(b.Dx()-cw)/2, b.Min.Y+(b.Dy()-ch)/2)
	draw.Draw(cropped, cropped.Bounds(), src, from, draw.Over)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, fit(cropped, w, h, 1), &jpeg.Options{Quality: instagramQuality}); err != nil {
		return nil, 0, 0, fmt.Errorf("imaging: encode the instagram rendition: %w", err)
	}
	return buf.Bytes(), w, h, nil
}

// instagramSize is cw×ch brought to at most instagramMaxWidth wide. The height is rounded,
// and kept where the shape is still one Instagram takes.
func instagramSize(cw, ch int) (w, h int) {
	if cw <= instagramMaxWidth {
		return cw, ch
	}
	w = instagramMaxWidth
	h = (2*ch*w + cw) / (2 * cw)
	lowest := (w*instagramWidest.h + instagramWidest.w - 1) / instagramWidest.w
	return w, min(max(h, lowest), w*instagramTallest.h/instagramTallest.w)
}
