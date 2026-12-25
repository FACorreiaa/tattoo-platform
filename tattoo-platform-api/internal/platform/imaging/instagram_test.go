package imaging_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"testing"

	"tt-platform-api/internal/platform/imaging"
)

// solidJPEG is a w×h photo with nothing special about it.
func solidJPEG(t testing.TB, w, h int) []byte { return encodeJPEG(t, w, h, w/10, h/10) }

// TestInstagramRendition: what Instagram takes comes out in its shape and size, what it
// would refuse is ErrAspect, and InstagramFits says the same from the size alone.
func TestInstagramRendition(t *testing.T) {
	for _, tc := range []struct {
		name         string
		w, h         int
		wantW, wantH int // zero: refused
	}{
		{"3:4 phone photo is cropped to 4:5", 1600, 2133, 1440, 1800},
		{"4:5 stays whole", 1600, 2000, 1440, 1800},
		{"4:5 under the largest width is not scaled", 800, 1000, 800, 1000},
		{"square", 1600, 1600, 1440, 1440},
		{"4:3", 1600, 1200, 1440, 1080},
		{"1.91:1 stays whole", 955, 500, 955, 500},
		{"2:1 is cropped to 1.91:1", 1600, 800, 1440, 754},
		{"7:10 is the tallest", 700, 1000, 700, 875},
		{"just taller than 7:10", 699, 1000, 0, 0},
		{"2:3 camera portrait", 1600, 2400, 0, 0},
		{"9:16 screenshot", 1600, 2844, 0, 0},
		{"3:1", 1500, 500, 0, 0},
		{"320 wide", 320, 400, 320, 400},
		{"319 wide", 319, 390, 0, 0},
		{"wide enough, but not once cropped", 330, 165, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fits := tc.wantW != 0
			if got := imaging.InstagramFits(tc.w, tc.h); got != fits {
				t.Errorf("InstagramFits(%d, %d) = %v, want %v", tc.w, tc.h, got, fits)
			}
			out, w, h, err := imaging.Instagram(solidJPEG(t, tc.w, tc.h))
			if !fits {
				if !errors.Is(err, imaging.ErrAspect) || out != nil {
					t.Fatalf("err = %v with %d bytes, want ErrAspect and none", err, len(out))
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if w != tc.wantW || h != tc.wantH {
				t.Errorf("size = %dx%d, want %dx%d", w, h, tc.wantW, tc.wantH)
			}
			cfg, format, err := image.DecodeConfig(bytes.NewReader(out))
			if err != nil || format != "jpeg" || cfg.Width != w || cfg.Height != h {
				t.Errorf("encoded %s %dx%d (%v), want jpeg %dx%d", format, cfg.Width, cfg.Height, err, w, h)
			}
			if 5*w < 4*h || 100*w > 191*h {
				t.Errorf("%dx%d is outside 4:5 to 1.91:1", w, h)
			}
		})
	}
}

// TestInstagramEverySizeAgrees: rounding never takes a rendition outside Instagram's
// limits, and the answer from the size alone is the answer of the size itself.
func TestInstagramEverySizeAgrees(t *testing.T) {
	refused, made := 0, 0
	for w := 318; w <= 420; w += 3 {
		for h := 145; h <= 610; h += 31 {
			_, gw, gh, err := imaging.Instagram(solidJPEG(t, w, h))
			if fits := imaging.InstagramFits(w, h); fits != (err == nil) {
				t.Fatalf("%dx%d: InstagramFits = %v, Instagram: %v", w, h, fits, err)
			}
			if err != nil {
				refused++
				continue
			}
			made++
			if gw < 320 || 5*gw < 4*gh || 100*gw > 191*gh {
				t.Fatalf("%dx%d came out as %dx%d", w, h, gw, gh)
			}
		}
	}
	if refused == 0 || made == 0 {
		t.Fatalf("%d refused and %d made: the sizes prove nothing", refused, made)
	}
}

// TestInstagramCropsTheCentre: what goes is the same amount at the top and the bottom.
func TestInstagramCropsTheCentre(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 400, 560)) // 5:7: 30 px go at each end
	for y := range 560 {
		for x := range 400 {
			c := color.RGBA{A: 255, G: 200}
			if y < 30 || y >= 530 {
				c = color.RGBA{A: 255, R: 255}
			}
			src.SetRGBA(x, y, c)
		}
	}
	out, w, h, err := imaging.Instagram(encodePNG(t, src))
	if err != nil || w != 400 || h != 500 {
		t.Fatalf("%dx%d, %v; want 400x500", w, h, err)
	}
	img := decode(t, out)
	for _, y := range []int{2, 497} {
		if isRed(img.At(200, y)) {
			t.Errorf("row %d is of the part that should have gone", y)
		}
	}
}

// TestInstagramTransparencyOnWhite: Instagram takes JPEG alone, which has no
// transparency, and the encoder would make it black.
func TestInstagramTransparencyOnWhite(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 400, 400))
	for y := range 200 {
		for x := range 400 {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
		}
	}
	out, _, _, err := imaging.Instagram(encodePNG(t, src))
	if err != nil {
		t.Fatal(err)
	}
	img := decode(t, out)
	if !isRed(img.At(200, 50)) {
		t.Error("the drawing is gone")
	}
	if r, g, b, _ := img.At(200, 350).RGBA(); r < 0xF000 || g < 0xF000 || b < 0xF000 {
		t.Errorf("the transparent part is %x %x %x, want white", r, g, b)
	}
}

// TestInstagramHasNoMetadata: the photo's own EXIF, GPS included, does not go along.
func TestInstagramHasNoMetadata(t *testing.T) {
	out, _, _, err := imaging.Instagram(withSegment(solidJPEG(t, 800, 1000), exifSegment(1, binary.LittleEndian)))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range headerMarkers(t, out) {
		if m == 0xE1 || m == 0xFE {
			t.Errorf("segment %#x in the rendition", m)
		}
	}
}

// TestInstagramWeight: Instagram takes at most 8 MB, and noise is as heavy as it gets.
func TestInstagramWeight(t *testing.T) {
	out, _, _, err := imaging.Instagram(noiseJPEG(t, 1600, 2000, 1, 255))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > 8_000_000 {
		t.Errorf("%d bytes, want at most 8 MB", len(out))
	}
}

// TestInstagramRefusesWhatIsNoVariant: it is given our own variants alone, so anything
// larger than one is refused from its header, before it is decoded.
func TestInstagramRefusesWhatIsNoVariant(t *testing.T) {
	if _, _, _, err := imaging.Instagram(jpegHeader(sof0, 8000, 8000, yCbCr420)); !errors.Is(err, imaging.ErrTooLarge) {
		t.Errorf("64 MP: err = %v, want ErrTooLarge", err)
	}
	for name, data := range map[string][]byte{"no image": []byte("hello"), "cut short": jpegHeader(sof0, 800, 1000, yCbCr420)} {
		if _, _, _, err := imaging.Instagram(data); !errors.Is(err, imaging.ErrUnsupported) {
			t.Errorf("%s: err = %v, want ErrUnsupported", name, err)
		}
	}
}

// TestInstagramFitsWith: Instagram crops every photo of a carousel to the shape the first
// one ends with, so a photo that would lose more than an eighth of a side does not go.
func TestInstagramFitsWith(t *testing.T) {
	for _, tc := range []struct {
		name           string
		firstW, firstH int
		w, h           int
		want           bool
	}{
		{"4:5 then 3:4", 1600, 2000, 1600, 2133, true},
		{"4:5 then 1:1 loses a fifth", 1600, 2000, 1600, 1600, false},
		{"3:4 ends as 4:5, so 3:4 follows", 1600, 2133, 1600, 2133, true},
		{"1:1 then 4:5 loses a fifth", 1600, 1600, 1600, 2000, false},
		{"1:1 then 8:7 loses exactly an eighth", 1600, 1600, 1600, 1400, true},
		{"1:1 then a little wider", 1600, 1600, 1600, 1399, false},
		{"2:1 ends as 1.91:1, so 2:1 follows", 1600, 800, 1600, 800, true},
		{"4:3 then 3:4", 1600, 1200, 1600, 2133, false},
	} {
		if got := imaging.InstagramFitsWith(tc.firstW, tc.firstH, tc.w, tc.h); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}
