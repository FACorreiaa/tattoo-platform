package imaging_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"runtime"
	"sync"
	"testing"
	"time"

	"tt-platform-api/internal/platform/imaging"
	"tt-platform-api/internal/platform/media"
)

var widths = []int{400, 800, 1600}

func decode(t testing.TB, data []byte) image.Image {
	t.Helper()
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func isRed(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r > 0xC000 && g < 0x4000 && b < 0x4000
}

func TestMakeVariantsAppliesOrientation(t *testing.T) {
	// A landscape sensor image of a portrait photo, red block at the raw top-left: a
	// viewer of the upright photo sees it at the top-right.
	jpg := withSegment(encodeJPEG(t, 1600, 1200, 160, 120), exifSegment(6, binary.LittleEndian))
	info, vs, err := imaging.MakeVariants(jpg, widths, 50_000_000)
	if err != nil {
		t.Fatal(err)
	}
	if info != (imaging.Info{Format: "jpeg", Width: 1200, Height: 1600, Ext: "jpg"}) {
		t.Fatalf("info = %+v", info)
	}
	if len(vs) != 2 || vs[0].Width != 400 || vs[0].Height != 533 || vs[1].Width != 800 || vs[1].Height != 1067 {
		t.Fatalf("variants = %v", sizes(vs))
	}
	img := decode(t, vs[0].Data)
	if b := img.Bounds(); b.Dx() != 400 || b.Dy() != 533 {
		t.Fatalf("decoded 400 variant is %v", b)
	}
	if !isRed(img.At(390, 20)) {
		t.Error("top-right is not red")
	}
	if isRed(img.At(10, 20)) || isRed(img.At(390, 520)) || isRed(img.At(10, 520)) {
		t.Error("red outside the top-right")
	}
}

func TestMakeVariantsWidths(t *testing.T) {
	for _, tc := range []struct {
		name string
		w, h int
		want [][2]int
	}{
		{"1000 wide", 1000, 667, [][2]int{{400, 267}, {800, 534}}},
		{"exactly 1600", 1600, 900, [][2]int{{400, 225}, {800, 450}, {1600, 900}}},
		{"halved first", 3400, 2550, [][2]int{{400, 300}, {800, 600}, {1600, 1200}}},
		{"narrower than 400", 300, 200, [][2]int{{300, 200}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info, vs, err := imaging.MakeVariants(encodeJPEG(t, tc.w, tc.h, 8, 8), widths, 50_000_000)
			if err != nil {
				t.Fatal(err)
			}
			if info.Width != tc.w || info.Height != tc.h {
				t.Fatalf("info = %+v", info)
			}
			if len(vs) != len(tc.want) {
				t.Fatalf("variants = %v, want %v", sizes(vs), tc.want)
			}
			for i, v := range vs {
				if v.Width != tc.want[i][0] || v.Height != tc.want[i][1] {
					t.Fatalf("variants = %v, want %v", sizes(vs), tc.want)
				}
				b := decode(t, v.Data).Bounds()
				if b.Dx() != v.Width || b.Dy() != v.Height {
					t.Fatalf("variant %d decodes to %v", v.Width, b)
				}
			}
		})
	}
	// The caller's slice is not reordered.
	ws := []int{1600, 400, 800}
	if _, _, err := imaging.MakeVariants(encodeJPEG(t, 1000, 667, 8, 8), ws, 50_000_000); err != nil {
		t.Fatal(err)
	}
	if ws[0] != 1600 || ws[1] != 400 || ws[2] != 800 {
		t.Errorf("widths reordered: %v", ws)
	}
}

// pngHeader is a PNG signature and an IHDR claiming w×h RGBA at the given bit depth,
// with nothing after it.
func pngHeader(w, h uint32, depth byte) []byte {
	out := []byte("\x89PNG\r\n\x1a\n")
	ihdr := []byte("IHDR")
	ihdr = binary.BigEndian.AppendUint32(ihdr, w)
	ihdr = binary.BigEndian.AppendUint32(ihdr, h)
	ihdr = append(ihdr, depth, 6, 0, 0, 0)
	out = binary.BigEndian.AppendUint32(out, 13)
	out = append(out, ihdr...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(ihdr))
}

func TestMakeVariantsRefusesBeforeDecode(t *testing.T) {
	bomb := pngHeader(20_000, 20_000, 8)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, _, err := imaging.MakeVariants(bomb, widths, 50_000_000)
	runtime.ReadMemStats(&after)
	if !errors.Is(err, imaging.ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
	if grew := after.TotalAlloc - before.TotalAlloc; grew >= 1<<20 {
		t.Errorf("allocated %d bytes refusing a header", grew)
	}
}

// jpegHeader is SOI, a JFIF APP0, a 4:2:0 frame header with the given SOF marker
// claiming w×h, and EOI: enough for DecodeConfig (which, for a JFIF file, stops at the
// frame header), with no scan to decode.
func jpegHeader(sof byte, w, h uint16) []byte {
	out := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 16, 'J', 'F', 'I', 'F', 0, 1, 1, 0, 0, 1, 0, 1, 0, 0}
	out = append(out, 0xFF, sof, 0, 17, 8)
	out = binary.BigEndian.AppendUint16(out, h)
	out = binary.BigEndian.AppendUint16(out, w)
	out = append(out, 3, 1, 0x22, 0, 2, 0x11, 0, 3, 0x11, 0)
	return append(out, 0xFF, 0xD9)
}

// TestMakeVariantsHeavyCap: a progressive JPEG or a 16-bit PNG over
// media.MaxPixelsHeavy is refused from its header, while the same size in a baseline
// JPEG or an 8-bit PNG is not (it then fails as unsupported, having no image data).
func TestMakeVariantsHeavyCap(t *testing.T) {
	const side = 5000 // 25 MP: over MaxPixelsHeavy, under MaxPixels
	if side*side <= media.MaxPixelsHeavy || side*side > media.MaxPixels {
		t.Fatal("side no longer sits between the two limits")
	}
	for _, tc := range []struct {
		name    string
		data    []byte
		refused bool
	}{
		{"progressive JPEG", jpegHeader(0xC2, side, side), true},
		{"baseline JPEG", jpegHeader(0xC0, side, side), false},
		{"16-bit PNG", pngHeader(side, side, 16), true},
		{"8-bit PNG", pngHeader(side, side, 8), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			_, _, err := imaging.MakeVariants(tc.data, widths, media.MaxPixels)
			runtime.ReadMemStats(&after)
			if got := errors.Is(err, imaging.ErrTooLarge); got != tc.refused {
				t.Fatalf("err = %v, refused %v, want %v", err, got, tc.refused)
			}
			if !tc.refused && !errors.Is(err, imaging.ErrUnsupported) {
				t.Fatalf("err = %v, want ErrUnsupported for a header with no image data", err)
			}
			if grew := after.TotalAlloc - before.TotalAlloc; grew >= 1<<20 {
				t.Errorf("allocated %d bytes on a header", grew)
			}
		})
	}
	// A whole progressive file: a small one decodes, one just over the cap does not.
	if _, vs, err := imaging.MakeVariants(progressiveJPEG(t, 640, 480), widths, media.MaxPixels); err != nil || len(vs) != 1 {
		t.Fatalf("small progressive JPEG: %d variants, %v", len(vs), err)
	}
	if _, _, err := imaging.MakeVariants(progressiveJPEG(t, 6000, 4001), widths, media.MaxPixels); !errors.Is(err, imaging.ErrTooLarge) {
		t.Errorf("progressive 6000×4001: err = %v, want ErrTooLarge", err)
	}
	// The caller's lower limit still wins for a heavy kind.
	if _, _, err := imaging.MakeVariants(jpegHeader(0xC2, 100, 100), widths, 9_999); !errors.Is(err, imaging.ErrTooLarge) {
		t.Errorf("progressive under the heavy cap but over maxPixels: err = %v", err)
	}
}

func TestMakeVariantsWebPInput(t *testing.T) {
	// testdata/opaque-40x30.webp: cwebp -lossless of an opaque 40×30 image.
	data, err := os.ReadFile("testdata/opaque-40x30.webp")
	if err != nil {
		t.Fatal(err)
	}
	info, vs, err := imaging.MakeVariants(data, widths, 50_000_000)
	if err != nil {
		t.Fatal(err)
	}
	if info != (imaging.Info{Format: "webp", Width: 40, Height: 30, Ext: "jpg"}) {
		t.Fatalf("info = %+v", info)
	}
	if len(vs) != 1 || vs[0].Width != 40 || vs[0].Height != 30 {
		t.Fatalf("variants = %v", sizes(vs))
	}
	if _, format, err := image.DecodeConfig(bytes.NewReader(vs[0].Data)); err != nil || format != "jpeg" {
		t.Fatalf("variant format %q, %v", format, err)
	}
}

// TestMakeVariantsWebPLyingCanvas wraps the fixture's 40×30 VP8L frame in a VP8X chunk
// that claims a 1×1 canvas. DecodeConfig reports the canvas, so the pixel check passes;
// the frame must still not be decoded at its own size. x/image's WebP decoder refuses a
// frame that disagrees with the canvas; this pins that, since MakeVariants relies on it.
func TestMakeVariantsWebPLyingCanvas(t *testing.T) {
	data, err := os.ReadFile("testdata/opaque-40x30.webp")
	if err != nil {
		t.Fatal(err)
	}
	if string(data[12:16]) != "VP8L" {
		t.Fatalf("fixture's first chunk is %q", data[12:16])
	}
	vp8l := data[12:]                                                         // the VP8L chunk: id, length, payload (and padding)
	vp8x := append([]byte("VP8X"), 10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) // 1×1, no flags
	body := append(append([]byte("WEBP"), vp8x...), vp8l...)
	lying := append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(len(body)))...)
	lying = append(lying, body...)

	if cfg, _, err := image.DecodeConfig(bytes.NewReader(lying)); err != nil || cfg.Width != 1 || cfg.Height != 1 {
		t.Fatalf("DecodeConfig = %+v, %v; want the 1×1 canvas", cfg, err)
	}
	if _, _, err := imaging.MakeVariants(lying, widths, 100); !errors.Is(err, imaging.ErrUnsupported) {
		t.Fatalf("err = %v, want ErrUnsupported", err)
	}
}

func TestMakeVariantsRejectsGIF(t *testing.T) {
	// The test binary registers GIF (image/gif is imported here), as any binary might:
	// MakeVariants must still refuse it.
	var buf bytes.Buffer
	img := image.NewPaletted(image.Rect(0, 0, 10, 10), color.Palette{color.Black, color.White})
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := imaging.MakeVariants(buf.Bytes(), widths, 50_000_000); !errors.Is(err, imaging.ErrUnsupported) {
		t.Errorf("GIF: err = %v, want ErrUnsupported", err)
	}
	if _, _, err := imaging.MakeVariants([]byte("<html></html>"), widths, 50_000_000); !errors.Is(err, imaging.ErrUnsupported) {
		t.Errorf("HTML: err = %v, want ErrUnsupported", err)
	}
	// A JPEG whose header is fine but whose data is cut short is unsupported too, so
	// the job fails it once instead of retrying a decode that cannot succeed.
	jpg := encodeJPEG(t, 800, 600, 8, 8)
	if _, _, err := imaging.MakeVariants(jpg[:len(jpg)/2], widths, 50_000_000); !errors.Is(err, imaging.ErrUnsupported) {
		t.Errorf("truncated JPEG: err = %v, want ErrUnsupported", err)
	}
}

func TestVariantsHaveNoMetadata(t *testing.T) {
	jpg := withSegment(encodeJPEG(t, 1000, 800, 8, 8), exifSegment(6, binary.BigEndian))
	_, vs, err := imaging.MakeVariants(jpg, widths, 50_000_000)
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) == 0 {
		t.Fatal("no variants")
	}
	for _, v := range vs {
		if bytes.Contains(v.Data, []byte("Exif\x00\x00")) {
			t.Errorf("variant %d contains an Exif header", v.Width)
		}
		for _, m := range headerMarkers(t, v.Data) {
			if m == 0xE1 {
				t.Errorf("variant %d has an APP1 segment", v.Width)
			}
		}
	}
}

// headerMarkers lists the markers of a JPEG's segments up to the start of scan.
func headerMarkers(t *testing.T, jpg []byte) []byte {
	t.Helper()
	var markers []byte
	for i := 2; i+4 <= len(jpg); {
		if jpg[i] != 0xFF {
			t.Fatalf("no marker at %d", i)
		}
		m := jpg[i+1]
		markers = append(markers, m)
		if m == 0xDA {
			return markers
		}
		i += 2 + int(binary.BigEndian.Uint16(jpg[i+2:]))
	}
	t.Fatal("no start of scan")
	return nil
}

func encodePNG(t testing.TB, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestMakeVariantsKeepsAlpha(t *testing.T) {
	// A transparent background with an opaque disc in the middle.
	const w, h = 1000, 800
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if dx, dy := x-w/2, y-h/2; dx*dx+dy*dy < 300*300 {
				img.SetNRGBA(x, y, color.NRGBA{R: 200, G: 30, B: 30, A: 255})
			}
		}
	}
	info, vs, err := imaging.MakeVariants(encodePNG(t, img), widths, 50_000_000)
	if err != nil {
		t.Fatal(err)
	}
	if info != (imaging.Info{Format: "png", Width: w, Height: h, Ext: "png"}) {
		t.Fatalf("info = %+v", info)
	}
	for _, v := range vs {
		if _, format, err := image.DecodeConfig(bytes.NewReader(v.Data)); err != nil || format != "png" {
			t.Fatalf("variant %d format %q, %v", v.Width, format, err)
		}
	}
	small := decode(t, vs[0].Data)
	if _, _, _, a := small.At(0, 0).RGBA(); a != 0 {
		t.Errorf("corner alpha = %d, want 0", a)
	}
	if r, _, _, a := small.At(200, 160).RGBA(); a != 0xFFFF || r < 0xC000 {
		t.Errorf("centre = %v, want opaque red", small.At(200, 160))
	}
	// No dark fringe: an edge pixel that is partly transparent keeps the disc's colour.
	for x := range 400 {
		c := color.NRGBAModel.Convert(small.At(x, 160)).(color.NRGBA)
		if c.A >= 32 && c.A < 255 && c.R < 150 {
			t.Errorf("edge pixel %d is %v: darkened by averaging with transparent black", x, c)
		}
	}

	opaque := image.NewRGBA(image.Rect(0, 0, 600, 400))
	for i := range opaque.Pix {
		opaque.Pix[i] = 255
	}
	info, vs, err = imaging.MakeVariants(encodePNG(t, opaque), widths, 50_000_000)
	if err != nil {
		t.Fatal(err)
	}
	if info.Ext != "jpg" || len(vs) != 1 {
		t.Fatalf("opaque PNG: info %+v, %d variants", info, len(vs))
	}
	if _, format, err := image.DecodeConfig(bytes.NewReader(vs[0].Data)); err != nil || format != "jpeg" {
		t.Fatalf("opaque PNG variant format %q, %v", format, err)
	}
}

// syntheticJPEG encodes a w×h 4:2:0 photo-like image. Building it inside a function
// lets the source become garbage before the measurement starts.
func syntheticJPEG(t testing.TB, w, h int) []byte {
	t.Helper()
	img := image.NewYCbCr(image.Rect(0, 0, w, h), image.YCbCrSubsampleRatio420)
	for y := range h {
		row := img.Y[y*img.YStride:]
		for x := range w {
			row[x] = uint8((x*7 + y*3 + (x*y)>>9) & 0xFF)
		}
	}
	for i := range img.Cb {
		img.Cb[i] = uint8(i / 97)
		img.Cr[i] = uint8(255 - i/89)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// syntheticPNG encodes a w×h image with a transparent border, so it takes the
// alpha-keeping path end to end.
func syntheticPNG(t testing.TB, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		row := img.Pix[y*img.Stride:]
		for x := range w {
			p := row[4*x : 4*x+4]
			p[0], p[1], p[2] = uint8(x), uint8(y), uint8(x+y)
			if x > 100 && y > 100 && x < w-100 && y < h-100 {
				p[3] = 255
			}
		}
	}
	return encodePNG(t, img)
}

// progressiveJPEG builds a w×h 4:2:0 progressive JPEG (SOF2) by hand, since Go's
// encoder writes only baseline: one DC scan in which every block's DC difference is 0,
// coded as a single 0 bit. The decoder still keeps a coefficient block per 8×8 block,
// which is what makes progressive JPEGs heavy, so the file is tiny but the decode is
// as costly as a real photo's.
func progressiveJPEG(t testing.TB, w, h int) []byte {
	t.Helper()
	out := []byte{0xFF, 0xD8}
	out = append(out, 0xFF, 0xDB, 0, 67, 0) // DQT, table 0, all ones
	out = append(out, bytes.Repeat([]byte{1}, 64)...)
	out = append(out, 0xFF, 0xC2, 0, 17, 8) // SOF2
	out = binary.BigEndian.AppendUint16(out, uint16(h))
	out = binary.BigEndian.AppendUint16(out, uint16(w))
	out = append(out,
		3, 1, 0x22, 0, 2, 0x11, 0, 3, 0x11, 0, // components: Y 2×2, Cb and Cr 1×1
		0xFF, 0xC4, 0, 20, 0x00, // DHT, DC table 0
		1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, // one code, 1 bit long...
		0,                                               // ...for category 0 (a DC difference of 0)
		0xFF, 0xDA, 0, 12, 3, 1, 0, 2, 0, 3, 0, 0, 0, 0, // SOS: DC first scan, all three
	)
	mcus := ((w + 15) / 16) * ((h + 15) / 16)
	bits := 6 * mcus // four Y blocks, one Cb and one Cr per MCU
	data := make([]byte, (bits+7)/8)
	if rest := bits % 8; rest != 0 {
		data[len(data)-1] = 0xFF >> rest // pad with 1 bits
	}
	out = append(out, data...)
	return append(out, 0xFF, 0xD9)
}

// synthetic16BitPNG encodes an opaque w×h PNG with 16 bits a channel.
func synthetic16BitPNG(t testing.TB, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA64(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = byte(i)
	}
	for i := 6; i < len(img.Pix); i += 8 {
		img.Pix[i], img.Pix[i+1] = 0xFF, 0xFF
	}
	return encodePNG(t, img)
}

// peakHeap runs f while a goroutine samples HeapInuse every 5 ms, and returns the
// highest sample, the heap in use before f, and how long f took.
func peakHeap(f func()) (peak, base uint64, took time.Duration) {
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	base, peak = ms.HeapInuse, ms.HeapInuse

	var mu sync.Mutex
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		tick := time.NewTicker(5 * time.Millisecond)
		defer tick.Stop()
		var s runtime.MemStats
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				runtime.ReadMemStats(&s)
				mu.Lock()
				peak = max(peak, s.HeapInuse)
				mu.Unlock()
			}
		}
	})
	start := time.Now()
	f()
	took = time.Since(start)
	runtime.ReadMemStats(&ms)
	close(stop)
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	return max(peak, ms.HeapInuse), base, took
}

// peakBudget is the most heap one variants job may hold: 60% of the planned 512 MiB pod
// limit (ruling 6), less a little for the rest of the process.
const peakBudget = 300 << 20

func TestMakeVariantsPeakMemory(t *testing.T) {
	if testing.Short() {
		t.Skip("builds 24 and 48 megapixel images")
	}
	if raceEnabled {
		t.Skip("the race detector inflates the heap; CI runs this test on its own without -race")
	}
	for _, tc := range []struct {
		name  string
		build func(testing.TB) []byte
		ext   string
	}{
		{"24MP JPEG", func(t testing.TB) []byte { return syntheticJPEG(t, 6000, 4000) }, "jpg"},
		{"48MP JPEG", func(t testing.TB) []byte { return syntheticJPEG(t, 8000, 6000) }, "jpg"},
		{"24MP PNG", func(t testing.TB) []byte { return syntheticPNG(t, 6000, 4000) }, "png"},
		{"24MP progressive JPEG", func(t testing.TB) []byte { return progressiveJPEG(t, 6000, 4000) }, "jpg"},
		{"24MP 16-bit PNG", func(t testing.TB) []byte { return synthetic16BitPNG(t, 6000, 4000) }, "jpg"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := tc.build(t)
			var (
				info imaging.Info
				vs   []imaging.Variant
				err  error
			)
			peak, base, took := peakHeap(func() {
				info, vs, err = imaging.MakeVariants(data, widths, 50_000_000)
			})
			if err != nil {
				t.Fatal(err)
			}
			if info.Ext != tc.ext || len(vs) != 3 {
				t.Fatalf("info %+v, %d variants", info, len(vs))
			}
			t.Logf("%s (%.1f MiB file): peak HeapInuse %.1f MiB (%.1f MiB above the %.1f MiB before), %v",
				tc.name, mib(uint64(len(data))), mib(peak), mib(peak-base), mib(base), took.Round(time.Millisecond))
			if peak > peakBudget {
				t.Errorf("peak HeapInuse %.1f MiB is over the %.0f MiB budget", mib(peak), mib(peakBudget))
			}
		})
	}
}

func mib(n uint64) float64 { return float64(n) / (1 << 20) }

func sizes(vs []imaging.Variant) [][2]int {
	out := make([][2]int, len(vs))
	for i, v := range vs {
		out[i] = [2]int{v.Width, v.Height}
	}
	return out
}
