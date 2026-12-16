package imaging_test

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"testing"

	"tt-platform-api/internal/platform/imaging"
)

var (
	red  = color.RGBA{R: 255, A: 255}
	grey = color.RGBA{R: 128, G: 128, B: 128, A: 255}
)

// encodeJPEG draws a w×h grey image with a red block of bw×bh at the raw top-left
// corner and encodes it. Go's encoder writes no EXIF.
func encodeJPEG(t testing.TB, w, h, bw, bh int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Rect, image.NewUniform(grey), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 0, bw, bh), image.NewUniform(red), image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// exifSegment builds an APP1 Exif segment whose IFD0 holds an ImageWidth tag and then
// the Orientation tag, in the given byte order.
func exifSegment(orientation int, bo binary.AppendByteOrder) []byte {
	var tiff []byte
	if bo == binary.AppendByteOrder(binary.LittleEndian) {
		tiff = append(tiff, 'I', 'I')
	} else {
		tiff = append(tiff, 'M', 'M')
	}
	tiff = bo.AppendUint16(tiff, 42)
	tiff = bo.AppendUint32(tiff, 8) // IFD0 right after the header
	tiff = bo.AppendUint16(tiff, 2) // two entries
	// 0x0100 ImageWidth, LONG, 1, 4
	tiff = bo.AppendUint16(tiff, 0x0100)
	tiff = bo.AppendUint16(tiff, 4)
	tiff = bo.AppendUint32(tiff, 1)
	tiff = bo.AppendUint32(tiff, 4)
	// 0x0112 Orientation, SHORT, 1, value padded to 4 bytes
	tiff = bo.AppendUint16(tiff, 0x0112)
	tiff = bo.AppendUint16(tiff, 3)
	tiff = bo.AppendUint32(tiff, 1)
	tiff = bo.AppendUint16(tiff, uint16(orientation))
	tiff = bo.AppendUint16(tiff, 0)
	tiff = bo.AppendUint32(tiff, 0) // no next IFD

	payload := append([]byte("Exif\x00\x00"), tiff...)
	seg := []byte{0xFF, 0xE1}
	seg = binary.BigEndian.AppendUint16(seg, uint16(len(payload)+2))
	return append(seg, payload...)
}

// withSegment inserts seg right after the SOI marker.
func withSegment(jpg, seg []byte) []byte {
	out := append([]byte{}, jpg[:2]...)
	out = append(out, seg...)
	return append(out, jpg[2:]...)
}

func TestOrientationAll8(t *testing.T) {
	jpg := encodeJPEG(t, 4, 2, 1, 1)
	for _, bo := range []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian} {
		for o := 1; o <= 8; o++ {
			if got := imaging.Orientation(withSegment(jpg, exifSegment(o, bo))); got != o {
				t.Errorf("%v orientation %d: got %d", bo, o, got)
			}
		}
	}

	if got := imaging.Orientation(jpg); got != 1 {
		t.Errorf("no APP1: got %d, want 1", got)
	}
	if got := imaging.Orientation([]byte("not a jpeg")); got != 1 {
		t.Errorf("not a JPEG: got %d, want 1", got)
	}
	if got := imaging.Orientation(withSegment(jpg, exifSegment(9, binary.BigEndian))); got != 1 {
		t.Errorf("out of range value: got %d, want 1", got)
	}

	// Every truncation of a JPEG with EXIF reads 1 or 6, never panics.
	full := withSegment(jpg, exifSegment(6, binary.LittleEndian))
	for n := range len(full) {
		if got := imaging.Orientation(full[:n]); got != 1 && got != 6 {
			t.Fatalf("truncated at %d: got %d", n, got)
		}
	}
	// A segment cut inside the IFD reads 1.
	if got := imaging.Orientation(full[:2+4+6+8+2+12]); got != 1 {
		t.Errorf("truncated IFD: got %d, want 1", got)
	}
	// A TIFF header that points IFD0 past the end of the segment reads 1.
	bad := exifSegment(6, binary.BigEndian)
	binary.BigEndian.PutUint32(bad[4+6+4:], 0xFFFFFFF0)
	if got := imaging.Orientation(withSegment(jpg, bad)); got != 1 {
		t.Errorf("IFD offset out of range: got %d, want 1", got)
	}
}

// TestMakeVariantsOrientationTable checks the eight transforms against the EXIF table,
// not against the code: the raw top-left corner shows top-left, top-right, bottom-right
// and bottom-left for 1 to 4, and the same with width and height swapped for 5 to 8.
// The small image is copied without scaling; the large one takes the resize path
// (halving, then one scale-and-orient pass), and its smallest variant is made from the
// largest, already upright.
func TestMakeVariantsOrientationTable(t *testing.T) {
	type corner struct{ right, bottom bool }
	want := map[int]corner{
		1: {false, false}, 2: {true, false}, 3: {true, true}, 4: {false, true},
		5: {false, false}, 6: {true, false}, 7: {true, true}, 8: {false, true},
	}
	for _, size := range []struct {
		w, h, block, variants int
		widths                []int
	}{
		{96, 48, 16, 1, widths},
		// Upright 500 wide (1–4): halved once, then scaled to 200. Upright 250 wide
		// (5–8): scaled and turned in one pass. Small widths keep it quick under -race.
		{500, 250, 50, 2, []int{100, 200}},
	} {
		jpg := encodeJPEG(t, size.w, size.h, size.block, size.block)
		for o := 1; o <= 8; o++ {
			info, vs, err := imaging.MakeVariants(withSegment(jpg, exifSegment(o, binary.BigEndian)), size.widths, 50_000_000)
			if err != nil {
				t.Fatalf("%dx%d orientation %d: %v", size.w, size.h, o, err)
			}
			ow, oh := size.w, size.h
			if o >= 5 {
				ow, oh = size.h, size.w
			}
			if info.Width != ow || info.Height != oh || len(vs) != size.variants {
				t.Fatalf("%dx%d orientation %d: info %+v, %d variants", size.w, size.h, o, info, len(vs))
			}
			for _, v := range []imaging.Variant{vs[0], vs[len(vs)-1]} {
				img := decode(t, v.Data)
				if img.Bounds().Dx() != v.Width || img.Bounds().Dy() != v.Height {
					t.Fatalf("orientation %d: variant %d decodes to %v", o, v.Width, img.Bounds())
				}
				// The middle of the red block, scaled to this variant.
				in := size.block / 2 * v.Width / ow
				x, y := in, in
				if want[o].right {
					x = v.Width - 1 - in
				}
				if want[o].bottom {
					y = v.Height - 1 - in
				}
				if !isRed(img.At(x, y)) {
					t.Errorf("%dx%d orientation %d, variant %d: (%d,%d) is not red", size.w, size.h, o, v.Width, x, y)
				}
				if isRed(img.At(v.Width-1-x, v.Height-1-y)) {
					t.Errorf("%dx%d orientation %d, variant %d: the opposite corner is red too", size.w, size.h, o, v.Width)
				}
			}
		}
	}
}
