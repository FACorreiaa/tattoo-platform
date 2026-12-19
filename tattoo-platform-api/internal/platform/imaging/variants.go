package imaging

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"slices"

	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
	_ "golang.org/x/image/webp" // registers the WebP decoder with image.Decode

	"tt-platform-api/internal/platform/media"
)

var (
	// ErrTooLarge is an image over the pixel limit, refused before it is decoded.
	ErrTooLarge = errors.New("imaging: too many pixels")
	// ErrUnsupported is anything that is not a decodable JPEG, PNG or WebP: another
	// format, or one of those three that is corrupt or cut short. Retrying cannot help.
	ErrUnsupported = errors.New("imaging: not a JPEG, PNG or WebP image")
)

// jpegQuality is the quality of every JPEG variant (ruling 5).
const jpegQuality = 82

// Info describes the uploaded image.
type Info struct {
	// Format is the input format: "jpeg", "png" or "webp".
	Format string
	// Width and Height are the size as a viewer sees it, after the EXIF orientation.
	Width, Height int
	// Ext is the format of every variant: "png" when the image has any pixel that is
	// not fully opaque, "jpg" otherwise.
	Ext string
}

// Variant is one encoded size of the image, upright and without metadata.
type Variant struct {
	// Box is the variant's label in blob keys and URL paths (media.VariantKey): the
	// width W of the W × 2W box it fits in, one of the widths MakeVariants was given.
	// The one variant of an image that fits inside every box is labelled with the
	// image's own width.
	Box int
	// Width and Height are the variant's real size. A tall image is bound by the box's
	// height, so its Width is less than Box.
	Width, Height int
	Data          []byte
}

// MakeVariants decodes data, applies the orientation, and encodes one variant per width W
// it can make without upscaling, all in Info.Ext (ruling 5). Each variant is the image
// scaled, keeping its aspect ratio, to fit a box W wide and 2W high (ruling R2h): a
// landscape or ordinary portrait photo is W wide, a taller image is 2W high and
// narrower. It calls image.DecodeConfig first and returns ErrTooLarge over maxPixels
// without decoding. Downscaling follows ruling 6.
//
// Before decoding it also refuses, from the header alone:
//   - as ErrTooLarge, an image whose decode would hold more than media.MaxDecodeBytes
//     (decodeCost: a progressive, CMYK or 16-bit image costs several times a baseline
//     photo of the same size);
//   - as ErrUnsupported, an image longer than 8 times its width or the other way round
//     (maxAspect), or one whose largest variant would pass the encoders' 65535 px limit,
//     and a header decodeCost cannot classify.
//
// A box the image already fits inside is skipped; an image that fits inside every box
// gets one variant at its own size. Variants come smallest first. The side the box does
// not bind keeps the aspect ratio of the original, rounded.
func MakeVariants(data []byte, widths []int, maxPixels int) (Info, []Variant, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Info{}, nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	// The format registry is process-wide: GIF or BMP may be registered by some other
	// import, so the accepted formats are named here.
	switch format {
	case "jpeg", "png", "webp":
	default:
		return Info{}, nil, fmt.Errorf("%w: %s", ErrUnsupported, format)
	}
	w, h := cfg.Width, cfg.Height
	if w <= 0 || h <= 0 {
		return Info{}, nil, fmt.Errorf("%w: %dx%d", ErrUnsupported, w, h)
	}
	if int64(w)*int64(h) > int64(maxPixels) {
		return Info{}, nil, fmt.Errorf("%w: %dx%d", ErrTooLarge, w, h)
	}
	if int64(max(w, h)) > maxAspect*int64(min(w, h)) {
		return Info{}, nil, fmt.Errorf("%w: %dx%d is longer than %d:1", ErrUnsupported, w, h, maxAspect)
	}
	orientation := 1
	if format == "jpeg" {
		orientation = Orientation(data)
	}
	info := Info{Format: format, Width: w, Height: h, Ext: "jpg"}
	if orientation >= 5 { // the EXIF transposing orientations
		info.Width, info.Height = h, w
	}
	targets := boxTargets(widths, info.Width, info.Height)
	if t := targets[0]; t.w > maxEncodeSide || t.h > maxEncodeSide {
		return Info{}, nil, fmt.Errorf("%w: a %dx%d variant is over %d px", ErrUnsupported, t.w, t.h, maxEncodeSide)
	}
	cost, ok := decodeCost(data, format, w, h)
	if !ok {
		return Info{}, nil, fmt.Errorf("%w: unrecognised %s header", ErrUnsupported, format)
	}
	if cost > media.MaxDecodeBytes {
		return Info{}, nil, fmt.Errorf("%w: %dx%d %s would take %d MiB to decode", ErrTooLarge, w, h, format, cost>>20)
	}

	// The decoded image lives only inside decodeLargest: by the time the first variant
	// is encoded, nothing refers to it or to the halvings made from it, so the garbage
	// collector can take them back while the encoder works.
	cur, opaque, err := decodeLargest(data, w, h, targets[0], orientation)
	if err != nil {
		return Info{}, nil, err
	}
	if !opaque {
		info.Ext = "png"
	}
	variants := make([]Variant, 0, len(targets))
	for i, t := range targets {
		// Each smaller variant is made from the previous one, already upright; cur is
		// the only reference to the previous one, so it is garbage once replaced.
		if i > 0 {
			cur = fit(cur, t.w, t.h, 1)
		}
		enc, err := encode(cur, info.Ext)
		if err != nil {
			return Info{}, nil, err
		}
		variants = append(variants, Variant{Box: t.box, Width: t.w, Height: t.h, Data: enc})
	}
	slices.Reverse(variants)
	return info, variants, nil
}

// decodeLargest decodes data, checks it against the header's w×h, and returns the
// largest variant, upright, and whether every pixel of the decoded image is opaque.
// Keeping the decode in its own frame means the full-size image is unreachable once
// this returns.
func decodeLargest(data []byte, w, h int, t target, orientation int) (image.Image, bool, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, false, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	if b := img.Bounds(); b.Dx() != w || b.Dy() != h {
		return nil, false, fmt.Errorf("%w: decoded %v, header said %dx%d", ErrUnsupported, b, w, h)
	}
	// Decided on the full-size image: averaging could round a lone 254 up to opaque.
	isOpaque := opaque(img)
	return fit(img, t.w, t.h, orientation), isOpaque, nil
}

const (
	// maxAspect is the longest side over the shortest that MakeVariants accepts. Past
	// it the image is a strip, not a photo, and its shape is outside what
	// TestMakeVariantsPeakMemory measures.
	maxAspect = 8
	// maxEncodeSide is the largest width or height image/jpeg and image/png encode.
	maxEncodeSide = 65535
)

// target is one variant to make: its label in keys and paths, and its real size.
type target struct{ box, w, h int }

// boxTargets is the variants to make of an upright uw×uh image, largest first: for
// each width W, the image scaled to fit a W × 2W box, when it does not already fit
// inside it (a box the image only touches is kept: that variant is the image at its
// own size). When it fits inside every box, the one target is the image itself,
// labelled with its own width.
func boxTargets(widths []int, uw, uh int) []target {
	var out []target
	for _, bw := range widths {
		if bw <= 0 || (bw > uw && 2*bw > uh) || slices.ContainsFunc(out, func(t target) bool { return t.box == bw }) {
			continue
		}
		t := target{box: bw}
		if uh <= 2*uw { // the box's width binds
			t.w, t.h = bw, max(1, (2*uh*bw+uw)/(2*uw))
		} else { // its height does
			t.w, t.h = max(1, (2*uw*2*bw+uh)/(2*uh)), 2*bw
		}
		out = append(out, t)
	}
	if len(out) == 0 {
		return []target{{box: uw, w: uw, h: uh}}
	}
	slices.SortFunc(out, func(a, b target) int { return b.box - a.box })
	return out
}

// opaque reports whether every pixel of img is fully opaque.
func opaque(img image.Image) bool {
	// Every image type the three decoders return implements Opaque, and the ones that
	// cannot carry alpha (YCbCr, Gray) answer without scanning.
	if o, ok := img.(interface{ Opaque() bool }); ok {
		return o.Opaque()
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0xFFFF {
				return false
			}
		}
	}
	return true
}

// fit makes the upright w×h image of src, which is stored in the given EXIF
// orientation (1–8), following ruling 6. While src is at least twice the target it is
// halved with a 2×2 box average, which needs only the half-size result; then one pass
// of draw.ApproxBiLinear (no temporary buffer; the kernel scalers allocate w × source
// height × 32 bytes) scales and orients at once, into the only target-size buffer.
// With nothing to scale, draw.NearestNeighbor copies the pixels exactly. src is
// returned as it is when it is already upright and of the target size.
func fit(src image.Image, w, h, orientation int) image.Image {
	rw, rh := w, h // the target as stored, before orientation
	if orientation >= 5 {
		rw, rh = h, w
	}
	for b := src.Bounds(); b.Dx() >= 2*rw && b.Dy() >= 2*rh; b = src.Bounds() {
		src = halve(src)
	}
	b := src.Bounds()
	same := b.Dx() == rw && b.Dy() == rh
	if same && orientation == 1 {
		return src
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	interp := draw.ApproxBiLinear
	if same {
		interp = draw.NearestNeighbor
	}
	interp.Transform(dst, orientTransform(orientation, b, rw, rh), src, b, draw.Src, nil)
	return dst
}

// orientTransform maps the source rectangle b onto an rw×rh image, then applies the EXIF
// orientation in that box (a = rw, b = rh), as an affine transform for draw.Transform:
//
//	1 (u, v)   2 (a-u, v)   3 (a-u, b-v)   4 (u, b-v)
//	5 (v, u)   6 (b-v, u)   7 (b-v, a-u)   8 (v, a-u)
func orientTransform(orientation int, src image.Rectangle, rw, rh int) f64.Aff3 {
	kx := float64(rw) / float64(src.Dx())
	ky := float64(rh) / float64(src.Dy())
	// (u, v) = (kx·(x - x0), ky·(y - y0)), as rows of [u-coefficients | v-coefficients].
	u := [3]float64{kx, 0, -kx * float64(src.Min.X)}
	v := [3]float64{0, ky, -ky * float64(src.Min.Y)}
	a, bb := float64(rw), float64(rh)
	neg := func(r [3]float64, plus float64) [3]float64 { return [3]float64{-r[0], -r[1], plus - r[2]} }
	var x, y [3]float64
	switch orientation {
	case 2:
		x, y = neg(u, a), v
	case 3:
		x, y = neg(u, a), neg(v, bb)
	case 4:
		x, y = u, neg(v, bb)
	case 5:
		x, y = v, u
	case 6:
		x, y = neg(v, bb), u
	case 7:
		x, y = neg(v, bb), neg(u, a)
	case 8:
		x, y = v, neg(u, a)
	default:
		x, y = u, v
	}
	return f64.Aff3{x[0], x[1], x[2], y[0], y[1], y[2]}
}

// halve averages each 2×2 block of src into one pixel (an odd last row or column is
// dropped). Two source rows at a time are converted into a small premultiplied RGBA
// strip by draw.Draw, which has fast paths for the decoders' types (YCbCr of any
// subsampling, NRGBA, Gray); so src is never copied whole, and transparent pixels do
// not darken their neighbours.
func halve(src image.Image) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx()/2, b.Dy()/2
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	strip := image.NewRGBA(image.Rect(0, 0, 2*w, 2))
	top, bottom := strip.Pix[:8*w], strip.Pix[strip.Stride:strip.Stride+8*w]
	for y := range h {
		draw.Draw(strip, strip.Bounds(), src, image.Pt(b.Min.X, b.Min.Y+2*y), draw.Src)
		out := dst.Pix[y*dst.Stride : y*dst.Stride+4*w]
		for x := range w {
			i := 8 * x
			for c := range 4 {
				sum := uint(top[i+c]) + uint(top[i+4+c]) + uint(bottom[i+c]) + uint(bottom[i+4+c])
				out[4*x+c] = uint8((sum + 2) >> 2) //nolint:gosec // G115: four bytes averaged fit in a byte
			}
		}
	}
	return dst
}

// encode writes img as JPEG at quality 82 or as PNG. Neither encoder writes metadata.
func encode(img image.Image, ext string) ([]byte, error) {
	var buf bytes.Buffer
	var err error
	if ext == "png" {
		err = png.Encode(&buf, img)
	} else {
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality})
	}
	if err != nil {
		return nil, fmt.Errorf("imaging: encode %s: %w", ext, err)
	}
	return buf.Bytes(), nil
}
