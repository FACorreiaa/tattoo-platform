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
	Width, Height int
	Data          []byte
}

// MakeVariants decodes data, applies the orientation, and encodes one variant per width it
// can make without upscaling, all in Info.Ext (ruling 5). It calls image.DecodeConfig first
// and returns ErrTooLarge over maxPixels without decoding. Downscaling follows ruling 6.
//
// A progressive JPEG or a 16-bit PNG decodes at several times the memory of the
// others, so for those the limit is also at most media.MaxPixelsHeavy, read from the
// header before decoding.
//
// A width larger than the image is skipped; an image narrower than every width gets one
// variant at its own width. Variants come smallest first. Heights keep the aspect ratio
// of the original, rounded.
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
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return Info{}, nil, fmt.Errorf("%w: %dx%d", ErrUnsupported, cfg.Width, cfg.Height)
	}
	limit := maxPixels
	if heavy(data, format) {
		limit = min(limit, media.MaxPixelsHeavy)
	}
	if int64(cfg.Width)*int64(cfg.Height) > int64(limit) {
		return Info{}, nil, fmt.Errorf("%w: %dx%d", ErrTooLarge, cfg.Width, cfg.Height)
	}
	orientation := 1
	if format == "jpeg" {
		orientation = Orientation(data)
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return Info{}, nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	b := img.Bounds()
	info := Info{Format: format, Width: b.Dx(), Height: b.Dy(), Ext: "jpg"}
	// Decided on the full-size image: averaging could round a lone 254 up to opaque.
	if !opaque(img) {
		info.Ext = "png"
	}
	swap := orientation >= 5 // the EXIF transposing orientations
	if swap {
		info.Width, info.Height = info.Height, info.Width
	}

	targets := targetWidths(widths, info.Width)
	variants := make([]Variant, 0, len(targets))
	// The largest variant is made from the decoded image, then rotated; each smaller
	// one is made from the previous variant, already upright. cur is the only
	// reference to the decoded image, so it is garbage once the first variant exists.
	cur, upright := img, false
	for _, w := range targets {
		h := max(1, (2*info.Height*w+info.Width)/(2*info.Width)) // rounded
		if upright {
			cur = resize(cur, w, h)
		} else {
			if swap {
				cur = resize(cur, h, w)
			} else {
				cur = resize(cur, w, h)
			}
			cur, upright = orient(cur, orientation), true
		}
		enc, err := encode(cur, info.Ext)
		if err != nil {
			return Info{}, nil, err
		}
		variants = append(variants, Variant{Width: w, Height: h, Data: enc})
	}
	slices.Reverse(variants)
	return info, variants, nil
}

// heavy reports whether data, which DecodeConfig read as format, is one of the kinds
// that decode at several times the usual memory: a progressive JPEG (any of the
// progressive SOF markers; only SOF2 is decodable, the others fail later as
// unsupported) or a PNG with a bit depth of 16.
func heavy(data []byte, format string) bool {
	switch format {
	case "jpeg":
		progressive := false
		walkJPEG(data, func(marker byte, _ []byte) bool {
			switch marker {
			case 0xC2, 0xC6, 0xCA, 0xCE: // progressive SOFs
				progressive = true
				return false
			case 0xC0, 0xC1, 0xC3, 0xC5, 0xC7, 0xC9, 0xCB, 0xCD, 0xCF: // other SOFs
				return false
			}
			return true
		})
		return progressive
	case "png":
		// Signature (8), IHDR length and type (8), width and height (8), bit depth.
		// DecodeConfig has read this IHDR, so it is there.
		const bitDepthOffset = 24
		return len(data) > bitDepthOffset && data[bitDepthOffset] == 16
	}
	return false
}

// targetWidths is the widths to make for an upright image width, largest first.
func targetWidths(widths []int, width int) []int {
	var out []int
	for _, w := range widths {
		if w > 0 && w <= width && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	if len(out) == 0 {
		return []int{width}
	}
	slices.Sort(out)
	slices.Reverse(out)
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

// resize scales src to w×h (ruling 6). While the image is at least twice the target it
// is halved with a 2×2 box average, which needs only the half-size result; then
// draw.ApproxBiLinear, which allocates no temporary buffer, makes the exact size. The
// kernel scalers are never used: they allocate w × source height × 32 bytes.
func resize(src image.Image, w, h int) image.Image {
	for b := src.Bounds(); b.Dx() >= 2*w && b.Dy() >= 2*h; b = src.Bounds() {
		src = halve(src)
	}
	if b := src.Bounds(); b.Dx() == w && b.Dy() == h {
		return src
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return dst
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

// orient applies an EXIF orientation (1–8) to img, which is at most a variant's size.
func orient(img image.Image, orientation int) image.Image {
	if orientation < 2 || orientation > 8 {
		return img
	}
	src, ok := img.(*image.RGBA)
	if !ok {
		src = image.NewRGBA(img.Bounds())
		draw.Draw(src, src.Rect, img, img.Bounds().Min, draw.Src)
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dw, dh := w, h
	if orientation >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch orientation {
			case 2: // mirrored horizontally
				dx, dy = w-1-x, y
			case 3: // rotated 180°
				dx, dy = w-1-x, h-1-y
			case 4: // mirrored vertically
				dx, dy = x, h-1-y
			case 5: // transposed
				dx, dy = y, x
			case 6: // rotated 90° clockwise
				dx, dy = h-1-y, x
			case 7: // transversed
				dx, dy = h-1-y, w-1-x
			case 8: // rotated 90° anticlockwise
				dx, dy = y, w-1-x
			}
			s := src.PixOffset(src.Rect.Min.X+x, src.Rect.Min.Y+y)
			d := dst.PixOffset(dx, dy)
			copy(dst.Pix[d:d+4], src.Pix[s:s+4])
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
