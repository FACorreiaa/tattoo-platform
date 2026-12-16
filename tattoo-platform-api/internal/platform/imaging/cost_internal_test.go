package imaging

import "testing"

// TestDecodeCostFailsClosed: a header the cost reader cannot classify is not priced,
// so MakeVariants refuses it rather than treating it as cheap.
func TestDecodeCostFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name, format string
		data         []byte
	}{
		{"JPEG with no frame header", "jpeg", []byte{0xFF, 0xD8, 0xFF, 0xD9}},
		{"JPEG frame of another size", "jpeg", []byte{
			0xFF, 0xD8, 0xFF, 0xC0, 0, 11, 8, 0, 10, 0, 10, 1, 1, 0x11, 0, 0xFF, 0xD9,
		}},
		{"PNG with no IHDR", "png", []byte("\x89PNG\r\n\x1a\n")},
		{"WebP with no frame", "webp", []byte("RIFF\x04\x00\x00\x00WEBP")},
		{"another format", "gif", []byte("GIF89a")},
	} {
		if _, ok := decodeCost(tc.data, tc.format, 20, 20); ok {
			t.Errorf("%s: priced, want refused", tc.name)
		}
	}
}
