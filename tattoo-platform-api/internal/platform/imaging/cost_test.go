package imaging_test

import (
	"encoding/binary"
	"errors"
	"runtime"
	"testing"

	"tt-platform-api/internal/platform/imaging"
	"tt-platform-api/internal/platform/media"
)

// TestMakeVariantsDecodeCost refuses, from the header and before any decode, every
// layout whose decode would hold more than media.MaxDecodeBytes, however the header is
// dressed, and lets the cheap ones through. A refused file allocates nothing to speak
// of. A header-only file that passes fails to decode as ErrUnsupported, having no
// image data, which shows it got past the checks.
func TestMakeVariantsDecodeCost(t *testing.T) {
	adobeAfterScan := func(w, h int) []byte {
		// JFIF, frame, an empty scan, then an APP14 saying RGB: the decoder still honours it.
		out := jpegHeader(sof0, w, h, yCbCr444)
		out = out[:len(out)-2]
		out = append(out, 0xFF, 0xDA, 0, 12, 3, 1, 0, 2, 0, 3, 0, 0, 63, 0)
		out = append(out, adobeSegment(0)...)
		return append(out, 0xFF, 0xD9)
	}
	tooLarge, unsupported := imaging.ErrTooLarge, imaging.ErrUnsupported
	refused := []struct {
		name string
		data []byte
		want error
	}{
		// JPEG
		{"progressive 4:2:0, 25 MP", jpegHeader(sof2, 5000, 5000, yCbCr420), tooLarge},
		{"progressive 4:2:0, 48 MP, a stray byte after SOI", jpegHeader(sof2, 8000, 6000, yCbCr420, []byte{0}), tooLarge},
		{"progressive 4:2:0, 48 MP, FF 00 before the frame", jpegHeader(sof2, 8000, 6000, yCbCr420, []byte{0xFF, 0x00, 0x12}), tooLarge},
		{"progressive 4:4:4, 24 MP", jpegHeader(sof2, 6000, 4000, yCbCr444), tooLarge},
		{"CMYK, 48 MP", jpegHeader(sof0, 8000, 6000, cmyk444, adobeSegment(0)), tooLarge},
		{"RGB by component ids, 24 MP", jpegHeader(sof0, 6000, 4000, rgb444), tooLarge},
		{"RGB by an Adobe segment after the scan, 24 MP", adobeAfterScan(6000, 4000), tooLarge},
		// PNG
		{"16-bit RGBA, 25 MP", pngHeader(5000, 5000, 16, 6, 0), tooLarge},
		{"16-bit RGBA, 48 MP, an empty chunk before IHDR", append(append([]byte(pngSignature), pngChunk("abCd", nil)...),
			pngHeader(8000, 6000, 16, 6, 0)[len(pngSignature):]...), tooLarge},
		{"8-bit grey with tRNS, 45 MP", pngHeader(9000, 5000, 8, 0, 0, pngChunk("tRNS", []byte{0, 0})), tooLarge},
		{"8-bit RGBA, 48 MP", pngHeader(8000, 6000, 8, 6, 0), tooLarge},
		{"8-bit RGBA interlaced, 48 MP", pngHeader(8000, 6000, 8, 6, 1), tooLarge},
		// WebP: lossless coding and animation are refused whatever their size (R2e).
		{"lossless, 64x48", losslessWebP(t, 64, 48), unsupported},
		{"lossless, 48 MP", losslessWebP(t, 8000, 6000), unsupported},
		{"animated", riff([]byte("VP8X"), vp8x(64, 48, vp8xAnimation),
			[]byte("ANIM"), make([]byte, 6)), unsupported},
		{"ANMF without the VP8X flag", riff([]byte("VP8X"), vp8x(64, 48, 0), []byte("ANMF"), make([]byte, 16)), unsupported},
		{"lossy frame larger than its canvas", riff([]byte("VP8X"), vp8x(64, 48, 0), []byte("VP8 "), vp8Header(6400, 4800)), unsupported},
		// Shape (any format)
		{"1600x31250, orientation 3", buildJPEG(t, 1600, 31250, sof0, yCbCr420, exifSegment(3, binary.BigEndian)), unsupported},
		{"900x100", buildJPEG(t, 900, 100, sof0, yCbCr420), unsupported},
		{"100x900 PNG", pngHeader(100, 900, 8, 6, 0), unsupported},
	}
	for _, tc := range refused {
		t.Run("refused/"+tc.name, func(t *testing.T) {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			_, _, err := imaging.MakeVariants(tc.data, widths, media.MaxPixels)
			runtime.ReadMemStats(&after)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if grew := after.TotalAlloc - before.TotalAlloc; grew >= 1<<20 {
				t.Errorf("allocated %d bytes refusing a header", grew)
			}
		})
	}

	passes := []struct {
		name string
		data []byte
	}{
		{"baseline 4:2:0, 48 MP", jpegHeader(sof0, 8000, 6000, yCbCr420)},
		{"baseline 4:4:4, 48 MP", jpegHeader(sof0, 8000, 6000, yCbCr444)},
		{"progressive 4:4:4, 10 MP", jpegHeader(sof2, 4000, 2500, yCbCr444)},
		{"CMYK, 18 MP", jpegHeader(sof0, 6000, 3000, cmyk444, adobeSegment(0))},
		{"YCbCr 4:4:4, 24 MP", jpegHeader(sof0, 6000, 4000, yCbCr444)},
		{"16-bit grey, 25 MP", pngHeader(5000, 5000, 16, 0, 0)},
		{"8-bit grey, 45 MP", pngHeader(9000, 5000, 8, 0, 0)},
		{"8-bit RGBA, 39 MP", pngHeader(6000, 6500, 8, 6, 0)},
		{"8-bit RGBA interlaced, 24 MP", pngHeader(6000, 4000, 8, 6, 1)},
		{"lossy, 30 MP", riff([]byte("VP8 "), vp8Header(6000, 5000))},
		{"lossy with raw alpha, 30 MP", riff([]byte("VP8X"), vp8x(6000, 5000, vp8xAlpha),
			[]byte("ALPH"), []byte{0, 0}, []byte("VP8 "), vp8Header(6000, 5000))},
	}
	for _, tc := range passes {
		t.Run("passes/"+tc.name, func(t *testing.T) {
			_, _, err := imaging.MakeVariants(tc.data, widths, media.MaxPixels)
			if !errors.Is(err, imaging.ErrUnsupported) || errors.Is(err, imaging.ErrTooLarge) {
				t.Fatalf("err = %v, want the decoder's ErrUnsupported", err)
			}
		})
	}
}

// TestMakeVariantsShapeLimits: exactly 8:1 is accepted, and a variant past the
// encoders' 65535 px is refused before decoding even when the caller allows the pixels.
func TestMakeVariantsShapeLimits(t *testing.T) {
	if _, vs, err := imaging.MakeVariants(buildJPEG(t, 800, 100, sof0, yCbCr420), widths, media.MaxPixels); err != nil || len(vs) != 2 {
		t.Fatalf("800x100: %d variants, %v", len(vs), err)
	}
	if _, _, err := imaging.MakeVariants(pngHeader(70_000, 10_000, 8, 0, 0), []int{70_000}, 1<<40); !errors.Is(err, imaging.ErrUnsupported) {
		t.Errorf("a 70000 px variant: err = %v, want ErrUnsupported", err)
	}
}

// TestHandBuiltFixturesDecode keeps the hand-built layouts honest: each decodes, as
// the layout it claims, so the cost tests and the peak test measure what they say.
func TestHandBuiltFixturesDecode(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
		ext  string
	}{
		{"baseline 4:4:4", buildJPEG(t, 640, 480, sof0, yCbCr444), "jpg"},
		{"progressive 4:2:0", buildJPEG(t, 640, 480, sof2, yCbCr420), "jpg"},
		{"progressive 4:4:4", buildJPEG(t, 640, 480, sof2, yCbCr444), "jpg"},
		{"CMYK", buildJPEG(t, 640, 480, sof0, cmyk444, adobeSegment(0)), "jpg"},
		{"interlaced PNG", interlacedPNG(t, 640, 480), "png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info, vs, err := imaging.MakeVariants(tc.data, widths, media.MaxPixels)
			if err != nil {
				t.Fatal(err)
			}
			if info.Width != 640 || info.Height != 480 || info.Ext != tc.ext || len(vs) != 1 {
				t.Fatalf("info %+v, %d variants", info, len(vs))
			}
		})
	}
}
