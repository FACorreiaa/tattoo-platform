// Package media holds the upload limits and the one place that spells out where an
// image and its variants live: the blob keys in the store and the two URL paths the
// API serves them from (the console's, read through RLS, and the public studio page's).
package media

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Upload limits (Phase 2a, Global Constraints).
const (
	// MaxBytes is the largest upload, 20 MiB. Phone photos are 2 to 8 MB.
	MaxBytes = 20 << 20
	// MaxPixels is the most pixels an image may have. Over it the variants job fails
	// the media too_large without decoding it. Set from the peak heap measured in
	// imaging's TestMakeVariantsPeakMemory.
	MaxPixels = 50_000_000
	// MaxPixelsHeavy is the lower limit for the two kinds that decode at several times
	// the usual memory: a progressive JPEG (the decoder keeps every DCT coefficient,
	// about 6 bytes a pixel more) and a 16-bit PNG (8 bytes a pixel). At 48 MP either
	// peaks near 440 MiB; at 24 MP near 220 MiB. imaging.MakeVariants reads the kind
	// from the header and applies this before decoding.
	MaxPixelsHeavy = 24_000_000
	// UploadTTL is how long a presigned upload URL is valid.
	UploadTTL = 15 * time.Minute
)

// Widths are the variant widths in pixels. imaging.MakeVariants never upscales: it
// skips a width larger than the image, and makes one variant at the image's own width
// when it is narrower than all of them.
var Widths = []int{400, 800, 1600}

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

// VariantKey is the blob key of one variant; ext is "jpg" or "png".
func VariantKey(tenantID, mediaID uuid.UUID, width int, ext string) string {
	return fmt.Sprintf("t/%s/m/%s/%d.%s", tenantID, mediaID, width, ext)
}

// ConsolePath is the URL the console reads a variant from.
func ConsolePath(mediaID uuid.UUID, width int, ext string) string {
	return fmt.Sprintf("/api/media/%s/%d.%s", mediaID, width, ext)
}

// PublicPath is the URL the public studio page reads a variant from.
func PublicPath(slug string, mediaID uuid.UUID, width int, ext string) string {
	return fmt.Sprintf("/api/public/media/%s/%s/%d.%s", slug, mediaID, width, ext)
}
