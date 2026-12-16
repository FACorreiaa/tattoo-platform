package media_test

import (
	"testing"

	"github.com/google/uuid"

	"tt-platform-api/internal/platform/media"
)

func TestKeysAndPaths(t *testing.T) {
	tenant := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	m := uuid.MustParse("22222222-2222-2222-2222-222222222222")

	cases := []struct{ got, want string }{
		{media.OriginalKey(tenant, m), "t/11111111-1111-1111-1111-111111111111/m/22222222-2222-2222-2222-222222222222/original"},
		{media.VariantKey(tenant, m, 800, "jpg"), "t/11111111-1111-1111-1111-111111111111/m/22222222-2222-2222-2222-222222222222/800.jpg"},
		{media.VariantKey(tenant, m, 400, "png"), "t/11111111-1111-1111-1111-111111111111/m/22222222-2222-2222-2222-222222222222/400.png"},
		{media.ConsolePath(m, 1600, "jpg"), "/api/media/22222222-2222-2222-2222-222222222222/1600.jpg"},
		{media.PublicPath("loulopes", m, 400, "png"), "/api/public/media/loulopes/22222222-2222-2222-2222-222222222222/400.png"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

func TestAllowedType(t *testing.T) {
	for ct, want := range map[string]bool{
		"image/jpeg": true,
		"image/png":  true,
		"image/webp": true,
		"image/heic": false,
		"image/gif":  false,
		"text/html":  false,
		"":           false,
	} {
		if got := media.AllowedType(ct); got != want {
			t.Errorf("AllowedType(%q) = %v, want %v", ct, got, want)
		}
	}
}

func TestLimits(t *testing.T) {
	if media.MaxBytes != 20<<20 {
		t.Errorf("MaxBytes = %d", media.MaxBytes)
	}
	if media.MaxPixels != 50_000_000 {
		t.Errorf("MaxPixels = %d", media.MaxPixels)
	}
	if media.MaxPixelsHeavy != 24_000_000 {
		t.Errorf("MaxPixelsHeavy = %d", media.MaxPixelsHeavy)
	}
	if len(media.Widths) != 3 || media.Widths[0] != 400 || media.Widths[1] != 800 || media.Widths[2] != 1600 {
		t.Errorf("Widths = %v", media.Widths)
	}
}
