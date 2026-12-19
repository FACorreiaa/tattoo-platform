// Package imaging makes the web variants of an uploaded photo in pure Go: it decodes a
// JPEG, PNG or WebP, applies the EXIF orientation, downscales without ever running a
// kernel scaler on the full-size image, and encodes JPEG, or PNG when the photo has
// transparency (Phase 2a rulings 5 and 6).
package imaging

import "encoding/binary"

// exifScanLimit bounds the bytes Orientation reads. The Exif segment sits right after
// SOI (and maybe APP0), and an APP1 segment is at most 64 KiB.
const exifScanLimit = 64 << 10

// Orientation reads the EXIF orientation (1–8) of a JPEG; 1 when absent or unreadable.
// It reads the TIFF header of the APP1 Exif segment in either byte order and looks up
// tag 0x0112 in IFD0, within the first 64 KiB of the file.
func Orientation(jpeg []byte) int {
	orientation := 1
	walkJPEG(jpeg[:min(len(jpeg), exifScanLimit)], func(marker byte, seg []byte) bool {
		if marker == 0xE1 && len(seg) >= 6 && string(seg[:6]) == "Exif\x00\x00" {
			orientation = tiffOrientation(seg[6:])
			return false
		}
		return true
	})
	return orientation
}

// walkJPEG calls fn with the marker and payload of each segment of a JPEG header, in
// order, until the start of scan, the end of image, the end of b, a malformed length,
// or fn returning false. A payload that runs past the end of b is cut short.
//
// It finds segments exactly as image/jpeg's decode loop does (reader.go), so it sees
// the segments the decoder will act on: bytes other than 0xFF between segments are
// skipped as extraneous data, "FF 00" is skipped, any run of 0xFF fill bytes may
// precede a marker, and only EOI and RST0–7 have no length. A check that walked
// differently could be steered past a segment the decoder still reads.
func walkJPEG(b []byte, fn func(marker byte, seg []byte) bool) {
	if len(b) < 2 || b[0] != 0xFF || b[1] != 0xD8 {
		return
	}
	i := 2
	next := func() (byte, bool) {
		if i >= len(b) {
			return 0, false
		}
		i++
		return b[i-1], true
	}
	for {
		t0, ok0 := next()
		t1, ok1 := next()
		if !ok0 || !ok1 {
			return
		}
		for t0 != 0xFF { // extraneous data
			c, ok := next()
			if !ok {
				return
			}
			t0, t1 = t1, c
		}
		marker := t1
		if marker == 0x00 { // "FF 00" is extraneous data too
			continue
		}
		for marker == 0xFF { // fill bytes
			c, ok := next()
			if !ok {
				return
			}
			marker = c
		}
		if marker == 0xD9 { // end of image
			return
		}
		if marker >= 0xD0 && marker <= 0xD7 { // restart markers have no length
			continue
		}
		if i+2 > len(b) {
			return
		}
		n := int(binary.BigEndian.Uint16(b[i:])) - 2 // the length counts itself
		i += 2
		if n < 0 || marker == 0xDA { // a bad length, or the start of scan
			return
		}
		if !fn(marker, b[i:min(i+n, len(b))]) {
			return
		}
		i += n
	}
}

// tiffOrientation reads tag 0x0112 from IFD0 of a TIFF structure; 1 when it is
// missing, out of range or cut short.
func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	if bo.Uint16(t[2:]) != 42 {
		return 1
	}
	ifd := uint64(bo.Uint32(t[4:]))
	if ifd+2 > uint64(len(t)) {
		return 1
	}
	entries := t[ifd+2:]
	for n := bo.Uint16(t[ifd:]); n > 0 && len(entries) >= 12; n-- {
		e := entries[:12]
		entries = entries[12:]
		if bo.Uint16(e) != 0x0112 {
			continue
		}
		const typeShort = 3
		if bo.Uint16(e[2:]) != typeShort || bo.Uint32(e[4:]) == 0 {
			return 1
		}
		if v := bo.Uint16(e[8:]); v >= 1 && v <= 8 {
			return int(v)
		}
		return 1
	}
	return 1
}
