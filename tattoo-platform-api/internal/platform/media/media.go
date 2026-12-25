// Package media holds the upload limits and the one place that spells out where an
// image and its variants live: the blob keys in the store and the two URL paths the
// API serves them from (the console's, read through RLS, and the public studio page's).
package media

import (
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
)

// Upload limits (Phase 2a, Global Constraints).
const (
	// MaxBytes is the largest upload, 20 MiB. Phone photos are 2 to 8 MB.
	MaxBytes = 20 << 20
	// MaxIntakeBytes is the largest upload of a visitor with no account (a reference or a
	// croqui), 10 MiB; the media_intake_bytes CHECK says the same.
	MaxIntakeBytes = 10 << 20
	// MaxPixels is the most pixels an image may have. Over it the variants job fails
	// the media too_large without decoding it. Set from the peak heap measured in
	// imaging's TestMakeVariantsPeakMemory.
	MaxPixels = 50_000_000
	// MaxDecodeBytes is the most memory the decode of one upload may take, as
	// imaging.MakeVariants estimates it from the header before decoding: the decoder's
	// own buffers (a baseline 4:2:0 JPEG 1.5 B/px, 4:4:4 3, progressive 7.5 to 15,
	// CMYK 8, an 8-bit PNG 4, 16-bit 8, lossy WebP 1.5). On top of it the job
	// holds the upload (at most MaxBytes), the first halving (at most MaxPixels bytes),
	// the largest variant (at most 1600 × 3200 RGBA, 20 MiB, since variants fit a
	// W × 2W box) and its encoding, and garbage not yet collected. 150 MiB keeps the
	// measured peak of every accepted input under 300 MiB, 60% of the planned 512 Mi
	// pod limit, with high-entropy content whose variants encode large (imaging's
	// TestMakeVariantsPeakMemory).
	//
	// The cost, accepted by ruling R2f: these legitimate but large files are refused
	// as too_large (baseline phone photos up to MaxPixels are not affected):
	//   - progressive 4:2:0 JPEG over about 21 MP, progressive 4:4:4 over about 10.5 MP;
	//   - CMYK or YCCK JPEG over about 19.6 MP, RGB JPEG (4:4:4) over about 22 MP;
	//   - 8-bit colour PNG over about 39 MP, interlaced over about 26 MP;
	//   - 16-bit colour PNG over about 19.6 MP, 8-bit grey with tRNS over about 39 MP.
	// And, whatever the size, as unsupported: anything longer than 8:1 either way, and
	// lossless or animated WebP (ruling R2e).
	MaxDecodeBytes = 150 << 20
	// UploadTTL is how long a presigned upload URL is valid.
	UploadTTL = 15 * time.Minute
)

// Widths are the variant tiers in pixels. Each W is a box W wide and 2W high: the
// variant is the image scaled to fit it, keeping the aspect ratio (ruling R2h), so a
// tall image's variant is narrower than W. W is the label in VariantKey and the URL
// paths; the variant's real size is imaging.Variant's Width and Height.
// imaging.MakeVariants never upscales: it skips a box the image already fits inside,
// and makes one variant at the image's own size, labelled with its own width, when it
// fits inside all of them.
var Widths = []int{400, 800, 1600}

// Variant is one stored size of a ready media.
type Variant struct {
	Box           int // the label in its key and URL: the width of the box it fits in
	Width, Height int // its real size: a tall image's variant is narrower than its box
	Ext           string
}

// Variants are a ready media's variants, smallest box first: each box label in boxes
// with its real size at the same index of widths and heights (the media row's widths,
// variant_widths and variant_heights), all with extension ext. A label with no size at
// its index gets a zero size. Nil when boxes is empty.
func Variants(boxes, widths, heights []int32, ext string) []Variant {
	var out []Variant
	for i, box := range boxes {
		v := Variant{Box: int(box), Ext: ext}
		if i < len(widths) && i < len(heights) {
			v.Width, v.Height = int(widths[i]), int(heights[i])
		}
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b Variant) int { return a.Box - b.Box })
	return out
}

// AllowedType reports whether an upload of this content type is accepted.
func AllowedType(contentType string) bool {
	switch contentType {
	case "image/jpeg", "image/png", "image/webp":
		return true
	}
	return false
}

// OriginalKey is the blob key of the uploaded file, as the browser sent it.
func OriginalKey(tenantID, mediaID uuid.UUID) string {
	return fmt.Sprintf("t/%s/m/%s/original", tenantID, mediaID)
}

// VariantKey is the blob key of one variant; width is its label, imaging.Variant.Box
// (the box width, not always its real width), and ext is "jpg" or "png".
func VariantKey(tenantID, mediaID uuid.UUID, width int, ext string) string {
	return fmt.Sprintf("t/%s/m/%s/%d.%s", tenantID, mediaID, width, ext)
}

// RenditionFile is the file name of a photo's Instagram copy, in its key and its URL.
const RenditionFile = "ig.jpg"

// RenditionKey is the blob key of a photo's Instagram copy.
func RenditionKey(tenantID, mediaID uuid.UUID) string {
	return fmt.Sprintf("t/%s/m/%s/%s", tenantID, mediaID, RenditionFile)
}

// ConsolePath is the URL the console reads a variant from; width is its label, as in
// VariantKey.
func ConsolePath(mediaID uuid.UUID, width int, ext string) string {
	return fmt.Sprintf("/api/media/%s/%d.%s", mediaID, width, ext)
}

// PublicPath is the URL the public studio page reads a variant from; width is its
// label, as in VariantKey.
func PublicPath(slug string, mediaID uuid.UUID, width int, ext string) string {
	return fmt.Sprintf("/api/public/media/%s/%s/%d.%s", slug, mediaID, width, ext)
}

// PublicRenditionPath is the URL Instagram reads a photo's copy from.
func PublicRenditionPath(slug string, mediaID uuid.UUID) string {
	return fmt.Sprintf("/api/public/media/%s/%s/%s", slug, mediaID, RenditionFile)
}
