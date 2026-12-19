package imaging

import (
	"bytes"
	"encoding/binary"
)

// decodeCost estimates the bytes the decoder for format holds at its peak while
// decoding data, which DecodeConfig read as a w×h image. It reads only the header,
// and reads it the way that decoder does, so a file cannot look cheap to this check
// and expensive to the decoder. ok is false when the header cannot be classified;
// MakeVariants then refuses the file, never treating it as cheap.
//
// The figures are the decoders' own buffers (Go 1.27 image/jpeg and image/png,
// golang.org/x/image/webp v0.49): see jpegCost, pngCost and webpCost.
func decodeCost(data []byte, format string, w, h int) (cost int64, ok bool) {
	switch format {
	case "jpeg":
		return jpegCost(data, w, h)
	case "png":
		return pngCost(data, w, h)
	case "webp":
		return webpCost(data, w, h)
	}
	return 0, false
}

type jpegComponent struct {
	id   byte
	h, v int
}

// jpegCost reads the frame header (SOF0, SOF1 or SOF2, the ones image/jpeg decodes)
// and adds up what image/jpeg allocates for it:
//   - the image, sized as makeImg sizes it: Gray for one component; otherwise a YCbCr
//     padded to whole MCUs at its subsampling ratio (4:4:4 for the non-standard "flex"
//     layouts), plus the black plane for four components;
//   - for a progressive frame, a 64-coefficient int32 block for every 8×8 block of
//     every component (progCoeffs), kept until the end of the decode;
//   - for four components (CMYK or YCCK), the 4 B/px image applyBlack makes while all
//     of the above is alive; and the same for three components that may be RGB rather
//     than YCbCr (convertToRGB). That depends on an Adobe APP14 segment anywhere in the
//     file, or on the component ids, so any APP14 that says RGB counts, wherever it is.
func jpegCost(data []byte, w, h int) (int64, bool) {
	var (
		comps       []jpegComponent
		progressive bool
		width       int
		height      int
	)
	walkJPEG(data, func(marker byte, seg []byte) bool {
		switch marker {
		case 0xC0, 0xC1, 0xC2:
			if len(seg) < 6 {
				return false
			}
			height = int(binary.BigEndian.Uint16(seg[1:]))
			width = int(binary.BigEndian.Uint16(seg[3:]))
			n := int(seg[5])
			if (n != 1 && n != 3 && n != 4) || len(seg) != 6+3*n {
				return false
			}
			for c := range n {
				hv := seg[7+3*c]
				comps = append(comps, jpegComponent{id: seg[6+3*c], h: int(hv >> 4), v: int(hv & 0x0F)})
			}
			progressive = marker == 0xC2
			return false
		}
		return true
	})
	if comps == nil || width != w || height != h {
		return 0, false
	}
	if len(comps) == 1 {
		comps[0].h, comps[0].v = 1, 1 // image/jpeg ignores a lone component's factors
	}
	maxH, maxV := 1, 1
	for _, c := range comps {
		if c.h < 1 || c.h > 4 || c.v < 1 || c.v > 4 {
			return 0, false
		}
		maxH, maxV = max(maxH, c.h), max(maxV, c.v)
	}
	mxx := int64((w + 8*maxH - 1) / (8 * maxH))
	myy := int64((h + 8*maxV - 1) / (8 * maxV))

	var cost int64
	if len(comps) == 1 {
		cost = 64 * mxx * myy
	} else {
		yw, yh := 8*int64(maxH)*mxx, 8*int64(maxV)*myy
		cw, ch := chromaSize(comps, maxH, maxV, yw, yh)
		cost = yw*yh + 2*cw*ch
		if len(comps) == 4 {
			cost += 64 * int64(comps[3].h) * mxx * int64(comps[3].v) * myy
		}
	}
	if progressive {
		for _, c := range comps {
			cost += 256 * mxx * myy * int64(c.h) * int64(c.v)
		}
	}
	pixels := int64(w) * int64(h)
	if len(comps) == 4 || (len(comps) == 3 && jpegMaybeRGB(comps, data)) {
		cost += 4 * pixels
	}
	return cost, true
}

// chromaSize is the size of one chroma plane of the YCbCr image makeImg allocates:
// the subsampling ratio is chosen as image/jpeg chooses it, and a layout it does not
// name ("flex") gets full-size planes.
func chromaSize(comps []jpegComponent, maxH, maxV int, yw, yh int64) (cw, ch int64) {
	cb, cr := comps[1], comps[2]
	if cb.h != cr.h || cb.v != cr.v || comps[0].h != maxH || comps[0].v != maxV {
		return yw, yh
	}
	switch (maxH/cb.h)<<4 | maxV/cb.v {
	case 0x11:
		return yw, yh
	case 0x12:
		return yw, (yh + 1) / 2
	case 0x21:
		return (yw + 1) / 2, yh
	case 0x22:
		return (yw + 1) / 2, (yh + 1) / 2
	case 0x41:
		return (yw + 3) / 4, yh
	case 0x42:
		return (yw + 3) / 4, (yh + 1) / 2
	}
	return yw, yh
}

// jpegMaybeRGB reports whether image/jpeg might decode a three-component JPEG as RGB
// (isRGB): component ids R, G, B, or an Adobe APP14 segment with transform 0. The
// decoder honours an APP14 wherever it sits, even after the first scan, so every
// "FF EE" followed by "Adobe" in the file counts. Inside entropy-coded data 0xFF is
// always followed by 0x00 or a marker, so a segment cannot hide there.
func jpegMaybeRGB(comps []jpegComponent, data []byte) bool {
	if comps[0].id == 'R' && comps[1].id == 'G' && comps[2].id == 'B' {
		return true
	}
	for i := 0; ; {
		j := bytes.Index(data[i:], []byte{0xFF, 0xEE})
		if j < 0 {
			return false
		}
		seg := data[i+j+2:]
		// Length (2), "Adobe" (5), version (2), flags (4), transform (1).
		if len(seg) >= 14 && binary.BigEndian.Uint16(seg) >= 14 && string(seg[2:7]) == "Adobe" && seg[13] == 0 {
			return true
		}
		i += j + 2
	}
}

// pngCost walks the chunks as image/png does (it ignores unknown chunks, even before
// IHDR) to the IHDR and on to the first IDAT, and prices the image the decoder makes:
// 1 B/px for paletted and 8-bit-or-less grey, 2 for 16-bit grey, 4 for 8-bit colour or
// grey with alpha, 8 for 16-bit colour or grey with alpha; grey with a tRNS chunk gets
// an alpha channel (4, or 8 at 16 bits). An interlaced image also holds its largest
// pass (half the rows) beside the full image.
func pngCost(data []byte, w, h int) (int64, bool) {
	const signature = "\x89PNG\r\n\x1a\n"
	if len(data) < len(signature) || string(data[:len(signature)]) != signature {
		return 0, false
	}
	var ihdr []byte
	trns, seenIDAT := false, false
	for i := len(signature); i+8 <= len(data) && !seenIDAT; {
		n := binary.BigEndian.Uint32(data[i:])
		if n > 0x7FFFFFFF || uint64(i)+12+uint64(n) > uint64(len(data)) {
			break
		}
		body := data[i+8 : i+8+int(n)]
		switch string(data[i+4 : i+8]) {
		case "IHDR":
			if ihdr != nil || n != 13 {
				return 0, false
			}
			ihdr = body
		case "tRNS":
			if ihdr != nil {
				trns = true
			}
		case "IDAT", "IEND":
			seenIDAT = true
		}
		i += 12 + int(n)
	}
	if ihdr == nil || int(binary.BigEndian.Uint32(ihdr)) != w || int(binary.BigEndian.Uint32(ihdr[4:])) != h {
		return 0, false
	}
	if !seenIDAT {
		trns = true // cut short before the image data: assume the dearer layout
	}
	depth, colourType, interlace := ihdr[8], ihdr[9], ihdr[12]
	var bpp int64
	switch colourType {
	case 0: // grey
		bpp = 1
		if depth == 16 {
			bpp = 2
		}
		if trns {
			bpp *= 4
		}
	case 3: // paletted
		bpp = 1
	case 2, 4, 6: // colour, grey with alpha, colour with alpha
		bpp = 4
		if depth == 16 {
			bpp = 8
		}
	default:
		return 0, false
	}
	pixels := int64(w) * int64(h)
	cost := bpp * pixels
	if interlace != 0 {
		cost += bpp * int64(w) * int64(h/2)
	}
	return cost, true
}

// webpCost walks the RIFF chunks as x/image/webp does (unknown chunks are skipped)
// to the first VP8 chunk, and prices a lossy frame: a 4:2:0 YCbCr padded to 16-pixel
// macroblocks (1.5 B/px), plus a 1 B/px plane when it has alpha.
//
// Lossless coding is refused (ok false), as VP8L frames and as losslessly compressed
// alpha, which is VP8L too (ruling R2e): a VP8L stream may declare up to 65,535 groups
// of prefix codes, whose tables grow with the stream's codes rather than with its
// pixels, so no header-based figure bounds that decode. Animation (the VP8X flag, ANIM
// or ANMF) is refused as well; x/image does not decode it. So is a frame whose size is
// not the canvas DecodeConfig reported.
func webpCost(data []byte, w, h int) (int64, bool) {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return 0, false
	}
	end := min(uint64(len(data)), 8+uint64(binary.LittleEndian.Uint32(data[4:])))
	alpha := false
	for i := uint64(12); i+8 <= end; {
		n := uint64(binary.LittleEndian.Uint32(data[i+4:]))
		body := data[i+8 : min(i+8+n, end)]
		switch string(data[i : i+4]) {
		case "VP8X":
			const animationFlag, alphaFlag = 0x02, 0x10
			if len(body) == 0 || body[0]&animationFlag != 0 {
				return 0, false
			}
			alpha = body[0]&alphaFlag != 0
		case "ANIM", "ANMF", "VP8L":
			return 0, false
		case "ALPH":
			if len(body) == 0 || body[0]&0x03 != 0 { // only uncompressed alpha
				return 0, false
			}
		case "VP8 ":
			// Frame tag (3), start code 9D 01 2A, then 14-bit width and height.
			if len(body) < 10 || string(body[3:6]) != "\x9d\x01\x2a" ||
				int(binary.LittleEndian.Uint16(body[6:])&0x3FFF) != w ||
				int(binary.LittleEndian.Uint16(body[8:])&0x3FFF) != h {
				return 0, false
			}
			cost := 384 * int64((w+15)/16) * int64((h+15)/16)
			if alpha {
				cost += int64(w) * int64(h)
			}
			return cost, true
		}
		i += 8 + n + n&1
	}
	return 0, false
}
