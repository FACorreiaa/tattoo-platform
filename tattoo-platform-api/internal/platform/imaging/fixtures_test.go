package imaging_test

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"testing"
)

// Hand-built files for the decode-cost tests. Go's encoders write only baseline 4:2:0
// JPEG, non-interlaced PNG and no WebP, so the layouts that cost more to decode are
// written here: tiny files whose decode allocates exactly what a real photo of that
// layout makes the decoder allocate.

const (
	sof0 = 0xC0 // baseline
	sof2 = 0xC2 // progressive
)

type jpegComp struct{ id, hv byte }

var (
	yCbCr420 = []jpegComp{{1, 0x22}, {2, 0x11}, {3, 0x11}}
	yCbCr444 = []jpegComp{{1, 0x11}, {2, 0x11}, {3, 0x11}}
	rgb444   = []jpegComp{{'R', 0x11}, {'G', 0x11}, {'B', 0x11}}
	cmyk444  = []jpegComp{{'C', 0x11}, {'M', 0x11}, {'Y', 0x11}, {'K', 0x11}}
)

func appendFrameHeader(out []byte, sof byte, w, h int, comps []jpegComp) []byte {
	out = append(out, 0xFF, sof)
	out = binary.BigEndian.AppendUint16(out, uint16(8+3*len(comps)))
	out = append(out, 8)
	out = binary.BigEndian.AppendUint16(out, uint16(h))
	out = binary.BigEndian.AppendUint16(out, uint16(w))
	out = append(out, byte(len(comps)))
	for _, c := range comps {
		out = append(out, c.id, c.hv, 0)
	}
	return out
}

// jfif is an APP0 JFIF segment. With it, DecodeConfig stops at the frame header.
var jfif = []byte{0xFF, 0xE0, 0, 16, 'J', 'F', 'I', 'F', 0, 1, 1, 0, 0, 1, 0, 1, 0, 0}

// adobeSegment is an APP14 Adobe segment with the given colour transform: 0 is RGB
// or CMYK, 1 YCbCr, 2 YCCK.
func adobeSegment(transform byte) []byte {
	return []byte{0xFF, 0xEE, 0, 14, 'A', 'd', 'o', 'b', 'e', 0, 100, 0, 0, 0, 0, transform}
}

// jpegHeader is SOI, the given bytes, a JFIF APP0, a frame header and EOI: enough for
// DecodeConfig, with no scan to decode.
func jpegHeader(sof byte, w, h int, comps []jpegComp, before ...[]byte) []byte {
	out := []byte{0xFF, 0xD8}
	for _, b := range before {
		out = append(out, b...)
	}
	out = append(out, jfif...)
	out = appendFrameHeader(out, sof, w, h, comps)
	return append(out, 0xFF, 0xD9)
}

// buildJPEG writes a whole w×h JPEG with the given frame type and components, the
// given segments after SOI, and one interleaved scan in which every block is zero: a
// 1-bit DC code for "no change" and, for a baseline frame, a 1-bit AC code for "end of
// block". A progressive frame gets only its first (DC) scan, which image/jpeg accepts;
// it still keeps a coefficient block for every 8×8 block, which is what makes
// progressive decoding dear.
func buildJPEG(t testing.TB, w, h int, sof byte, comps []jpegComp, segs ...[]byte) []byte {
	t.Helper()
	out := []byte{0xFF, 0xD8}
	for _, s := range segs {
		out = append(out, s...)
	}
	out = append(out, 0xFF, 0xDB, 0, 67, 0) // DQT, table 0, all ones
	out = append(out, bytes.Repeat([]byte{1}, 64)...)
	out = appendFrameHeader(out, sof, w, h, comps)
	oneCode := []byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0} // one 1-bit code, for symbol 0
	out = append(append(out, 0xFF, 0xC4, 0, 20, 0x00), oneCode...)       // DHT: DC table 0
	baseline := sof == sof0
	se, bitsPerBlock := byte(0), 1
	if baseline {
		out = append(append(out, 0xFF, 0xC4, 0, 20, 0x10), oneCode...) // DHT: AC table 0, symbol 0 is EOB
		se, bitsPerBlock = 63, 2
	}
	out = append(out, 0xFF, 0xDA)
	out = binary.BigEndian.AppendUint16(out, uint16(6+2*len(comps)))
	out = append(out, byte(len(comps)))
	for _, c := range comps {
		out = append(out, c.id, 0x00)
	}
	out = append(out, 0, se, 0)

	maxH, maxV, perMCU := 1, 1, 0
	for _, c := range comps {
		maxH, maxV = max(maxH, int(c.hv>>4)), max(maxV, int(c.hv&0x0F))
		perMCU += int(c.hv>>4) * int(c.hv&0x0F)
	}
	if len(comps) == 1 {
		maxH, maxV, perMCU = 1, 1, 1
	}
	mcus := ((w + 8*maxH - 1) / (8 * maxH)) * ((h + 8*maxV - 1) / (8 * maxV))
	bits := mcus * perMCU * bitsPerBlock
	data := make([]byte, (bits+7)/8)
	if rest := bits % 8; rest != 0 {
		data[len(data)-1] = 0xFF >> rest // pad with 1 bits
	}
	out = append(out, data...)
	return append(out, 0xFF, 0xD9)
}

func pngChunk(typ string, body []byte) []byte {
	out := binary.BigEndian.AppendUint32(nil, uint32(len(body)))
	out = append(out, typ...)
	out = append(out, body...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(append([]byte(typ), body...)))
}

const pngSignature = "\x89PNG\r\n\x1a\n"

func ihdrChunk(w, h uint32, depth, colourType, interlace byte) []byte {
	body := binary.BigEndian.AppendUint32(nil, w)
	body = binary.BigEndian.AppendUint32(body, h)
	return pngChunk("IHDR", append(body, depth, colourType, 0, 0, interlace))
}

// pngHeader is a PNG with an IHDR, the given chunks, an empty IDAT and IEND: enough
// for DecodeConfig, with no image data.
func pngHeader(w, h uint32, depth, colourType, interlace byte, chunks ...[]byte) []byte {
	out := append([]byte(pngSignature), ihdrChunk(w, h, depth, colourType, interlace)...)
	for _, c := range chunks {
		out = append(out, c...)
	}
	out = append(out, pngChunk("IDAT", nil)...)
	return append(out, pngChunk("IEND", nil)...)
}

// interlacedPNG writes a w×h 8-bit RGBA Adam7-interlaced PNG of transparent black.
func interlacedPNG(t testing.TB, w, h int) []byte {
	t.Helper()
	var idat bytes.Buffer
	z, err := zlib.NewWriterLevel(&idat, zlib.BestSpeed)
	if err != nil {
		t.Fatal(err)
	}
	row := make([]byte, 1+4*w) // filter byte "none", then pixels
	for _, p := range [7][4]int{{0, 0, 8, 8}, {4, 0, 8, 8}, {0, 4, 4, 8}, {2, 0, 4, 4}, {0, 2, 2, 4}, {1, 0, 2, 2}, {0, 1, 1, 2}} {
		pw := (w - p[0] + p[2] - 1) / p[2]
		ph := (h - p[1] + p[3] - 1) / p[3]
		if pw <= 0 || ph <= 0 {
			continue
		}
		for range ph {
			if _, err := z.Write(row[:1+4*pw]); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	out := append([]byte(pngSignature), ihdrChunk(uint32(w), uint32(h), 8, 6, 1)...)
	out = append(out, pngChunk("IDAT", idat.Bytes())...)
	return append(out, pngChunk("IEND", nil)...)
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

// bitWriter writes the least significant bit first, as VP8L reads.
type bitWriter struct {
	buf []byte
	acc uint64
	n   uint
}

func (b *bitWriter) write(v uint64, n uint) {
	b.acc |= v << b.n
	for b.n += n; b.n >= 8; b.n -= 8 {
		b.buf = append(b.buf, byte(b.acc))
		b.acc >>= 8
	}
}

func (b *bitWriter) bytes() []byte {
	if b.n > 0 {
		return append(b.buf, byte(b.acc))
	}
	return b.buf
}

// riff wraps chunks (id, body) in a RIFF WEBP container.
func riff(chunks ...[]byte) []byte {
	var body []byte
	for i := 0; i+1 < len(chunks); i += 2 {
		body = append(body, chunks[i]...)
		body = binary.LittleEndian.AppendUint32(body, uint32(len(chunks[i+1])))
		body = append(body, chunks[i+1]...)
		if len(chunks[i+1])%2 == 1 {
			body = append(body, 0)
		}
	}
	out := append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(4+len(body)))...)
	return append(append(out, "WEBP"...), body...)
}

// vp8lImage is a w×h VP8L bitstream: a colour-indexing transform with a 16-colour
// table (so the image is packed two pixels a byte, and unpacking holds the packed and
// the full image at once), and pixels coded with one-symbol codes, which take no bits.
func vp8lImage(w, h int) []byte {
	var b bitWriter
	b.write(0x2F, 8)
	b.write(uint64(w-1), 14)
	b.write(uint64(h-1), 14)
	b.write(0, 1) // alpha hint
	b.write(0, 3) // version
	oneSymbolCodes := func(green, alpha uint64) {
		for _, s := range []uint64{green, 0, 0, alpha, 0} { // green, red, blue, alpha, distance
			b.write(1, 1) // simple code
			b.write(0, 1) // one symbol
			b.write(1, 1) // 8-bit symbol
			b.write(s, 8)
		}
	}
	b.write(1, 1)  // a transform
	b.write(3, 2)  // colour indexing
	b.write(15, 8) // 16 colours
	b.write(0, 1)  // the colour table: no colour cache
	oneSymbolCodes(0, 255)
	b.write(0, 1) // no more transforms
	b.write(0, 1) // no colour cache
	b.write(0, 1) // no meta prefix codes
	oneSymbolCodes(0, 0)
	return b.bytes()
}

// losslessWebP is a w×h lossless WebP of opaque black (colour 0 of the table).
func losslessWebP(t testing.TB, w, h int) []byte {
	t.Helper()
	return riff([]byte("VP8L"), vp8lImage(w, h))
}

// vp8Header is the start of a lossy key frame claiming w×h: enough for DecodeConfig.
func vp8Header(w, h int) []byte {
	out := []byte{0x10, 0, 0, 0x9D, 0x01, 0x2A} // key frame, shown; start code
	out = binary.LittleEndian.AppendUint16(out, uint16(w))
	out = binary.LittleEndian.AppendUint16(out, uint16(h))
	return append(out, make([]byte, 16)...)
}

// VP8X flags.
const (
	vp8xAnimation = 0x02
	vp8xAlpha     = 0x10
)

// vp8x is a VP8X chunk body for a w×h canvas with the given flags.
func vp8x(w, h int, flags byte) []byte {
	out := []byte{flags, 0, 0, 0}
	out = append(out, byte(w-1), byte((w-1)>>8), byte((w-1)>>16))
	return append(out, byte(h-1), byte((h-1)>>8), byte((h-1)>>16))
}
