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
// order, until the start of scan, the end of b, anything malformed, or fn returning
// false. A payload that runs past the end of b is cut short.
func walkJPEG(b []byte, fn func(marker byte, seg []byte) bool) {
	if len(b) < 2 || b[0] != 0xFF || b[1] != 0xD8 {
		return
	}
	for i := 2; i+4 <= len(b); {
		if b[i] != 0xFF {
			return
		}
		marker := b[i+1]
		switch {
		case marker == 0xFF: // fill byte
			i++
			continue
		case marker == 0xDA || marker == 0xD9: // start of scan, end of image
			return
		case marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7): // no length field
			i += 2
			continue
		}
		n := int(binary.BigEndian.Uint16(b[i+2:])) // counts itself
		if n < 2 {
			return
		}
		end := i + 2 + n
		if !fn(marker, b[i+4:min(end, len(b))]) {
			return
		}
		i = end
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
