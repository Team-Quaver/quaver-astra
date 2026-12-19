package ui

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"strconv"

	"github.com/egoist/mygo/internal/scene"
)

// Keep malformed dimensions from turning a thumbnail request into an
// unbounded allocation. The normal thumbnail output is much smaller than this
// limit, and the fallback decoder remains available for formats that do not
// use this path.
const maxStreamPNGAllocation = 256 << 20

type streamPNGHeader struct {
	w, h      int
	depth     uint8
	colorType uint8
	interlace uint8
}

type streamPNG struct {
	header streamPNGHeader
	// palette holds the colors of an indexed PNG premultiplied, and opaque
	// black past its PLTE, as image/png reads them.
	palette     *[256][4]byte
	transparent [6]byte
	hasTRNS     bool
	idat        [][]byte
}

type streamPNGIDATReader struct {
	chunks [][]byte
	chunk  int
	offset int
}

func (r *streamPNGIDATReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	read := 0
	for len(p) > 0 && r.chunk < len(r.chunks) {
		chunk := r.chunks[r.chunk]
		if r.offset == len(chunk) {
			r.chunk++
			r.offset = 0
			continue
		}
		n := copy(p, chunk[r.offset:])
		r.offset += n
		read += n
		p = p[n:]
	}
	if read != 0 {
		return read, nil
	}
	return 0, io.EOF
}

func (r *streamPNGIDATReader) ReadByte() (byte, error) {
	for r.chunk < len(r.chunks) {
		chunk := r.chunks[r.chunk]
		if r.offset == len(chunk) {
			r.chunk++
			r.offset = 0
			continue
		}
		b := chunk[r.offset]
		r.offset++
		return b, nil
	}
	return 0, io.EOF
}

func (r *streamPNGIDATReader) remaining() int {
	remaining := 0
	if r.chunk < len(r.chunks) {
		remaining += len(r.chunks[r.chunk]) - r.offset
		for _, chunk := range r.chunks[r.chunk+1:] {
			remaining += len(chunk)
		}
	}
	return remaining
}

// decodeBitmapScaledPNG decodes a PNG that must shrink row by row,
// averaging rows into the result as they come, so that it never holds the
// full image: the pixels of shrinkImage(decodeImage(data), maxSide). It
// reports false for what it leaves to decodeImage: other formats, PNGs
// interlaced or of fewer than 8 bits a sample, and any PNG it finds
// malformed, so that image/png decides what is an error, as DecodeBitmap's.
func decodeBitmapScaledPNG(data []byte, maxSide int) (*scene.Image, bool) {
	header, ok, err := parseStreamPNGHeader(data)
	if !ok || err != nil {
		return nil, false
	}
	if maxSide <= 0 || (header.w <= maxSide && header.h <= maxSide) {
		return nil, false
	}
	if header.interlace != 0 || header.depth != 8 && header.depth != 16 ||
		(header.colorType != 0 && header.colorType != 2 && header.colorType != 3 && header.colorType != 4 && header.colorType != 6) ||
		header.colorType == 3 && header.depth != 8 {
		return nil, false
	}
	p, err := parseStreamPNG(data, header)
	if err != nil {
		return nil, false
	}
	img, err := p.decode(maxSide)
	if err != nil {
		return nil, false
	}
	return img, true
}

func parseStreamPNGHeader(data []byte) (streamPNGHeader, bool, error) {
	var header streamPNGHeader
	if len(data) < len(pngSignature) || !bytes.Equal(data[:len(pngSignature)], pngSignature) {
		return header, false, nil
	}
	if len(data) < len(pngSignature)+12 {
		return header, true, io.ErrUnexpectedEOF
	}
	off := len(pngSignature)
	length := binary.BigEndian.Uint32(data[off : off+4])
	if length != 13 {
		return header, true, fmt.Errorf("png: invalid IHDR length %d", length)
	}
	if string(data[off+4:off+8]) != "IHDR" {
		return header, true, fmt.Errorf("png: IHDR must be first chunk")
	}
	payloadEnd := off + 8 + int(length)
	if payloadEnd < off || payloadEnd+4 > len(data) {
		return header, true, io.ErrUnexpectedEOF
	}
	payload := data[off+8 : payloadEnd]
	if !validPNGCRC(data[off+4:off+8], payload, data[payloadEnd:payloadEnd+4]) {
		return header, true, fmt.Errorf("png: invalid checksum")
	}
	w, h := binary.BigEndian.Uint32(payload), binary.BigEndian.Uint32(payload[4:])
	if w == 0 || h == 0 || uint64(w) > uint64(maxInt()) || uint64(h) > uint64(maxInt()) {
		return header, true, fmt.Errorf("png: invalid dimensions %d×%d", w, h)
	}
	if payload[10] != 0 {
		return header, true, fmt.Errorf("png: unsupported compression method")
	}
	if payload[11] != 0 {
		return header, true, fmt.Errorf("png: unsupported filter method")
	}
	if payload[12] != 0 && payload[12] != 1 {
		return header, true, fmt.Errorf("png: invalid interlace method")
	}
	header = streamPNGHeader{w: int(w), h: int(h), depth: payload[8], colorType: payload[9], interlace: payload[12]}
	return header, true, nil
}

func parseStreamPNG(data []byte, header streamPNGHeader) (streamPNG, error) {
	p := streamPNG{header: header}
	off := len(pngSignature)
	seenIHDR, seenPLTE, seenTRNS, seenIDAT, endedIDAT, seenIEND := false, false, false, false, false, false
	for off < len(data) {
		if len(data)-off < 12 {
			return p, io.ErrUnexpectedEOF
		}
		length := binary.BigEndian.Uint32(data[off : off+4])
		if uint64(length) > uint64(len(data)-off-12) {
			return p, io.ErrUnexpectedEOF
		}
		if length > uint32(maxInt()) {
			return p, fmt.Errorf("png: chunk length overflow")
		}
		chunkType := data[off+4 : off+8]
		payloadStart := off + 8
		payloadEnd := payloadStart + int(length)
		crcEnd := payloadEnd + 4
		payload := data[payloadStart:payloadEnd]
		if !validPNGCRC(chunkType, payload, data[payloadEnd:crcEnd]) {
			return p, fmt.Errorf("png: invalid checksum")
		}
		off = crcEnd

		switch string(chunkType) {
		case "IHDR":
			if seenIHDR || len(payload) != 13 || binary.BigEndian.Uint32(payload) != uint32(header.w) || binary.BigEndian.Uint32(payload[4:]) != uint32(header.h) || payload[8] != header.depth || payload[9] != header.colorType || payload[12] != header.interlace {
				return p, fmt.Errorf("png: invalid IHDR")
			}
			seenIHDR = true
		case "PLTE":
			if seenTRNS || seenIDAT || seenPLTE || (header.colorType != 2 && header.colorType != 3 && header.colorType != 6) || len(payload) == 0 || len(payload)%3 != 0 || len(payload) > 3*256 {
				return p, fmt.Errorf("png: invalid PLTE")
			}
			if len(payload)/3 > 1<<header.depth {
				return p, fmt.Errorf("png: invalid PLTE length")
			}
			seenPLTE = true
			if header.colorType == 3 {
				p.palette = new([256][4]byte)
				for i := range p.palette {
					p.palette[i] = [4]byte{0, 0, 0, 255}
				}
				for i := range len(payload) / 3 {
					p.palette[i] = [4]byte{payload[3*i], payload[3*i+1], payload[3*i+2], 255}
				}
			}
		case "tRNS":
			if seenIDAT || seenTRNS || header.colorType == 4 || header.colorType == 6 {
				return p, fmt.Errorf("png: invalid tRNS")
			}
			switch header.colorType {
			case 0:
				if len(payload) != 2 {
					return p, fmt.Errorf("png: invalid tRNS length")
				}
			case 2:
				if len(payload) != 6 {
					return p, fmt.Errorf("png: invalid tRNS length")
				}
			case 3:
				if !seenPLTE || len(payload) > 256 {
					return p, fmt.Errorf("png: invalid tRNS length")
				}
			default:
				return p, fmt.Errorf("png: invalid tRNS")
			}
			copy(p.transparent[:], payload)
			p.hasTRNS = true
			if header.colorType == 3 {
				for i, a := range payload {
					e := &p.palette[i]
					e[0], e[1], e[2], e[3] = premultiplyPNG8(e[0], a), premultiplyPNG8(e[1], a), premultiplyPNG8(e[2], a), a
				}
			}
			seenTRNS = true
		case "IDAT":
			if endedIDAT || (header.colorType == 3 && !seenPLTE) {
				return p, fmt.Errorf("png: IDAT out of order")
			}
			seenIDAT = true
			p.idat = append(p.idat, payload)
		case "IEND":
			if !seenIDAT || len(payload) != 0 {
				return p, fmt.Errorf("png: invalid IEND")
			}
			seenIEND = true
		default:
			if chunkType[0]&0x20 == 0 {
				return p, fmt.Errorf("png: unknown critical chunk %q", chunkType)
			}
			if seenIDAT {
				endedIDAT = true
			}
		}
		if seenIDAT && string(chunkType) != "IDAT" && string(chunkType) != "IEND" {
			endedIDAT = true
		}
		if seenIEND {
			break
		}
	}
	if !seenIEND {
		return p, io.ErrUnexpectedEOF
	}
	if !seenIHDR {
		return p, fmt.Errorf("png: missing IHDR")
	}
	if header.colorType == 3 && !seenPLTE {
		return p, fmt.Errorf("png: missing PLTE")
	}
	if !seenIDAT {
		return p, fmt.Errorf("png: missing IDAT")
	}
	return p, nil
}

func validPNGCRC(kind, payload, got []byte) bool {
	if len(got) != 4 {
		return false
	}
	h := crc32.NewIEEE()
	_, _ = h.Write(kind)
	_, _ = h.Write(payload)
	return h.Sum32() == binary.BigEndian.Uint32(got)
}

func (p streamPNG) decode(maxSide int) (*scene.Image, error) {
	w, h := scaledPNGDimensions(p.header.w, p.header.h, maxSide)
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("png: invalid scaled dimensions")
	}
	channels := 1
	switch p.header.colorType {
	case 2:
		channels = 3
	case 4:
		channels = 2
	case 6:
		channels = 4
	}
	bitsPerPixel := channels * int(p.header.depth)
	rowBytes64 := (uint64(p.header.w)*uint64(bitsPerPixel) + 7) / 8
	if rowBytes64 > uint64(maxStreamPNGAllocation) || rowBytes64 > uint64(maxInt()) {
		return nil, fmt.Errorf("png: row allocation too large")
	}
	outputBytes, ok := checkedPNGBytes(w, h, 4)
	if !ok || outputBytes > maxStreamPNGAllocation {
		return nil, fmt.Errorf("png: output allocation too large")
	}
	auxBytes := (rowBytes64+1)*2 + uint64(p.header.w)*4 + uint64(w)*4*8
	if auxBytes > uint64(maxStreamPNGAllocation) || uint64(outputBytes)+auxBytes > uint64(maxStreamPNGAllocation) {
		return nil, fmt.Errorf("png: total allocation too large")
	}
	rowBytes := int(rowBytes64)
	current := make([]byte, rowBytes+1)
	previous := make([]byte, rowBytes+1)
	// rgba is the current row in premultiplied RGBA, as scene.NewImage
	// converts image/png's image, and sums adds up the rows of the
	// current row of the result, column by column.
	rgba := make([]byte, 4*p.header.w)
	sums := make([]uint64, 4*w)
	out := make([]byte, outputBytes)
	x0, x1 := make([]int, w), make([]int, w)
	for x := range w {
		x0[x] = pngBoxEnd(x, w, p.header.w)
		x1[x] = max(pngBoxEnd(x+1, w, p.header.w), x0[x]+1)
	}
	y0, y1 := 0, max(pngBoxEnd(1, h, p.header.h), 1)

	idatReader := &streamPNGIDATReader{chunks: p.idat}
	zr, err := zlib.NewReader(idatReader)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	destY := 0
	for srcY := 0; srcY < p.header.h; srcY++ {
		if _, err := io.ReadFull(zr, current); err != nil {
			return nil, fmt.Errorf("png: not enough pixel data: %w", err)
		}
		if err := unfilterPNGRow(current[1:], previous[1:], current[0], bitsPerPixel/8); err != nil {
			return nil, err
		}
		p.premultipliedRow(rgba, current[1:])
		for dx := range w {
			var s0, s1, s2, s3 uint64
			for px := rgba[4*x0[dx] : 4*x1[dx]]; len(px) >= 4; px = px[4:] {
				s0 += uint64(px[0])
				s1 += uint64(px[1])
				s2 += uint64(px[2])
				s3 += uint64(px[3])
			}
			s := sums[4*dx : 4*dx+4 : 4*dx+4]
			s[0] += s0
			s[1] += s1
			s[2] += s2
			s[3] += s3
		}
		current, previous = previous, current
		if srcY+1 == y1 {
			ny := uint64(y1 - y0)
			row := out[destY*w*4 : (destY+1)*w*4]
			for dx := range w {
				n := uint64(x1[dx]-x0[dx]) * ny
				for k := range 4 {
					row[4*dx+k] = byte((sums[4*dx+k] + n/2) / n)
				}
			}
			clear(sums)
			destY++
			y0 = y1
			if destY < h {
				y1 = max(pngBoxEnd(destY+1, h, p.header.h), y0+1)
			}
		}
	}
	var extra [1]byte
	if n, err := zr.Read(extra[:]); n != 0 {
		return nil, fmt.Errorf("png: too much pixel data")
	} else if err != io.EOF {
		return nil, fmt.Errorf("png: invalid zlib stream: %w", err)
	}
	if idatReader.remaining() != 0 {
		return nil, fmt.Errorf("png: trailing IDAT data")
	}
	if destY != h {
		return nil, fmt.Errorf("png: not enough pixel data")
	}
	return scene.NewImageRGBA(w, h, out), nil
}

// premultipliedRow converts an unfiltered row of the PNG into dst, in
// premultiplied RGBA.
func (p streamPNG) premultipliedRow(dst, row []byte) {
	trns := p.hasTRNS
	t := p.transparent
	switch p.header.colorType {
	case 0:
		if p.header.depth == 8 {
			for x, y := range row {
				a := uint8(255)
				if trns && y == t[1] {
					a = 0
				}
				v := premultiplyPNG8(y, a)
				dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = v, v, v, a
			}
		} else {
			ty := binary.BigEndian.Uint16(t[:2])
			for x := range dst[:len(dst)/4] {
				y := binary.BigEndian.Uint16(row[2*x:])
				a := uint16(0xffff)
				if trns && y == ty {
					a = 0
				}
				v := premultiplyPNG16(y, a)
				dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = v, v, v, byte(a>>8)
			}
		}
	case 2:
		if p.header.depth == 8 {
			for x := range dst[:len(dst)/4] {
				r, g, b := row[3*x], row[3*x+1], row[3*x+2]
				a := uint8(255)
				if trns && r == t[1] && g == t[3] && b == t[5] {
					a = 0
				}
				dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = premultiplyPNG8(r, a), premultiplyPNG8(g, a), premultiplyPNG8(b, a), a
			}
		} else {
			tr, tg, tb := binary.BigEndian.Uint16(t[:2]), binary.BigEndian.Uint16(t[2:4]), binary.BigEndian.Uint16(t[4:6])
			for x := range dst[:len(dst)/4] {
				r := binary.BigEndian.Uint16(row[6*x:])
				g := binary.BigEndian.Uint16(row[6*x+2:])
				b := binary.BigEndian.Uint16(row[6*x+4:])
				a := uint16(0xffff)
				if trns && r == tr && g == tg && b == tb {
					a = 0
				}
				dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = premultiplyPNG16(r, a), premultiplyPNG16(g, a), premultiplyPNG16(b, a), byte(a>>8)
			}
		}
	case 3:
		for x, idx := range row {
			copy(dst[4*x:4*x+4], p.palette[idx][:])
		}
	case 4:
		if p.header.depth == 8 {
			for x := range dst[:len(dst)/4] {
				y, a := row[2*x], row[2*x+1]
				v := premultiplyPNG8(y, a)
				dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = v, v, v, a
			}
		} else {
			for x := range dst[:len(dst)/4] {
				y, a := binary.BigEndian.Uint16(row[4*x:]), binary.BigEndian.Uint16(row[4*x+2:])
				v := premultiplyPNG16(y, a)
				dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = v, v, v, byte(a>>8)
			}
		}
	case 6:
		if p.header.depth == 8 {
			for x := range dst[:len(dst)/4] {
				r, g, b, a := row[4*x], row[4*x+1], row[4*x+2], row[4*x+3]
				dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = premultiplyPNG8(r, a), premultiplyPNG8(g, a), premultiplyPNG8(b, a), a
			}
		} else {
			for x := range dst[:len(dst)/4] {
				o := row[8*x : 8*x+8]
				r, g, b, a := binary.BigEndian.Uint16(o), binary.BigEndian.Uint16(o[2:]), binary.BigEndian.Uint16(o[4:]), binary.BigEndian.Uint16(o[6:])
				dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = premultiplyPNG16(r, a), premultiplyPNG16(g, a), premultiplyPNG16(b, a), byte(a>>8)
			}
		}
	}
}

func unfilterPNGRow(row, previous []byte, filter byte, bpp int) error {
	switch filter {
	case 0:
	case 1:
		for i := bpp; i < len(row); i++ {
			row[i] += row[i-bpp]
		}
	case 2:
		for i := range row {
			row[i] += previous[i]
		}
	case 3:
		for i := 0; i < min(bpp, len(row)); i++ {
			row[i] += previous[i] / 2
		}
		for i := bpp; i < len(row); i++ {
			row[i] += byte((int(row[i-bpp]) + int(previous[i])) / 2)
		}
	case 4:
		// Column by column, keeping the left and upper-left neighbors in
		// registers, as image/png's filterPaeth.
		for i := range bpp {
			a, c := 0, 0
			for j := i; j < len(row); j += bpp {
				b := int(previous[j])
				pa, pb := b-c, a-c
				pc := absPNG(pa + pb)
				pa, pb = absPNG(pa), absPNG(pb)
				if pa <= pb && pa <= pc {
				} else if pb <= pc {
					a = b
				} else {
					a = c
				}
				a = (a + int(row[j])) & 0xff
				row[j] = uint8(a)
				c = b
			}
		}
	default:
		return fmt.Errorf("png: bad filter type %d", filter)
	}
	return nil
}

func premultiplyPNG8(c, a uint8) uint8 {
	v := uint32(c)
	v |= v << 8
	return uint8((v * uint32(a) / 255) >> 8)
}

func premultiplyPNG16(c, a uint16) uint8 {
	return uint8((uint32(c) * uint32(a) / 0xffff) >> 8)
}

func scaledPNGDimensions(srcW, srcH, maxSide int) (int, int) {
	if srcW > srcH {
		return maxSide, max(scaledPNGDimension(srcH, maxSide, srcW), 1)
	}
	return max(scaledPNGDimension(srcW, maxSide, srcH), 1), maxSide
}

func scaledPNGDimension(n, maxSide, d int) int {
	if n != 0 && uint64(n) > ^uint64(0)/uint64(maxSide) {
		return maxInt()
	}
	return int(uint64(n) * uint64(maxSide) / uint64(d))
}

func pngBoxEnd(index, destination, source int) int {
	return int(uint64(index) * uint64(source) / uint64(destination))
}

func checkedPNGBytes(w, h, channels int) (int, bool) {
	if w < 0 || h < 0 || channels < 0 || uint64(w) > uint64(maxInt()) || uint64(h) > uint64(maxInt()) {
		return 0, false
	}
	n := uint64(w) * uint64(h)
	if h != 0 && n/uint64(h) != uint64(w) {
		return 0, false
	}
	if channels != 0 && n > ^uint64(0)/uint64(channels) {
		return 0, false
	}
	n *= uint64(channels)
	if n > uint64(maxInt()) {
		return 0, false
	}
	return int(n), true
}

func maxInt() int { return int(^uint(0) >> 1) }

func absPNG(v int) int {
	m := v >> (strconv.IntSize - 1)
	return (v ^ m) - m
}
