package ui

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"weak"

	"github.com/egoist/mygo/internal/scene"
)

// weakImage returns a function returning img while something else keeps
// it, and nil once nothing does, for the image types of package image;
// nil for others.
func weakImage(img image.Image) func() image.Image {
	switch m := img.(type) {
	case *image.RGBA:
		return weakOf(m)
	case *image.NRGBA:
		return weakOf(m)
	case *image.RGBA64:
		return weakOf(m)
	case *image.NRGBA64:
		return weakOf(m)
	case *image.Gray:
		return weakOf(m)
	case *image.Gray16:
		return weakOf(m)
	case *image.Alpha:
		return weakOf(m)
	case *image.Alpha16:
		return weakOf(m)
	case *image.CMYK:
		return weakOf(m)
	case *image.Paletted:
		return weakOf(m)
	case *image.YCbCr:
		return weakOf(m)
	case *image.NYCbCrA:
		return weakOf(m)
	}
	return nil
}

func weakOf[T any, P interface {
	*T
	image.Image
}](m P) func() image.Image {
	w := weak.Make((*T)(m))
	return func() image.Image {
		if p := w.Value(); p != nil {
			return P(p)
		}
		return nil
	}
}

// DecodeBitmapScaled decodes as DecodeBitmap, to a bitmap no longer on
// either side than maxSide pixels: a list of thumbnails of photos holds
// the memory of its thumbnails, not of its photos. It does not enlarge.
// Unlike DecodeBitmap it does not keep data, so that its bitmap holds
// only its pixels, and ReleasePixels leaves them.
func DecodeBitmapScaled(data []byte, maxSide int) (*Bitmap, error) {
	if s, ok := decodeBitmapScaledPNG(data, maxSide); ok {
		return &Bitmap{img: s, w: s.W, h: s.H}, nil
	}
	if pngTooShort(data) {
		return nil, png.FormatError("not enough pixel data")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	// Shrunk before it is turned upright, and never whole in RGBA, which for
	// a photo takes several times what its decoder made.
	s := shrinkDecoded(img, maxSide)
	if o := exifOrientation(data); o > 1 {
		s = orient(s, o)
	}
	return &Bitmap{img: s, w: s.W, h: s.H}, nil
}

// ImageSize returns the size Image shows src at by default, in DIPs: a
// bitmap's pixels, the size an SVG says it has, or a texture's. It is
// 0×0 for nil.
func ImageSize(src ImageSource) (w, h float32) {
	s := sizeOf(src)
	return s[0], s[1]
}

// DecodeImage decodes a picture whose format is not known up front, as
// one downloaded: a bitmap of what DecodeBitmap decodes, else an SVG of a
// size, else DecodeBitmap's error.
func DecodeImage(data []byte) (ImageSource, error) {
	b, err := DecodeBitmap(data)
	if err == nil {
		return b, nil
	}
	if s, serr := ParseSVG(data); serr == nil && s.w > 0 && s.h > 0 {
		return s, nil
	}
	return nil, err
}

// shrinkImage shrinks s to no more than maxSide pixels on either side.
func shrinkImage(s *scene.Image, maxSide int) *scene.Image {
	w, h := shrunkSize(s.W, s.H, maxSide)
	if w == s.W && h == s.H {
		return s
	}
	return shrinkTo(s, w, h)
}

// shrunkSize is w×h shrunk to no more than maxSide on either side.
func shrunkSize(w, h, maxSide int) (int, int) {
	switch {
	case maxSide <= 0 || w <= maxSide && h <= maxSide:
		return w, h
	case w > h:
		return maxSide, max(h*maxSide/w, 1)
	}
	return max(w*maxSide/h, 1), maxSide
}

// shrinkDecoded is shrinkImage(scene.NewImage(img), maxSide), converting only
// the rows of img that one row of the result covers at a time.
func shrinkDecoded(img image.Image, maxSide int) *scene.Image {
	b := img.Bounds()
	w, h := shrunkSize(b.Dx(), b.Dy(), maxSide)
	if w == b.Dx() && h == b.Dy() {
		return scene.NewImage(img)
	}
	if _, ok := img.(*image.RGBA); ok {
		return shrinkTo(scene.NewImage(img), w, h)
	}
	out := make([]byte, 4*w*h)
	rows := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()/h+1))
	for y := range h {
		y0, y1 := shrinkSpan(y, h, b.Dy())
		draw.Draw(rows, image.Rect(0, 0, b.Dx(), y1-y0), img, image.Pt(b.Min.X, b.Min.Y+y0), draw.Src)
		shrinkRow(out[4*w*y:4*w*(y+1)], rows.Pix, b.Dx(), y1-y0)
	}
	return scene.NewImageRGBA(w, h, out)
}

// shrinkTo shrinks s to w×h, no larger on either side, averaging each
// pixel of the result over the pixels it covers.
func shrinkTo(s *scene.Image, w, h int) *scene.Image {
	out := make([]byte, 4*w*h)
	for y := range h {
		y0, y1 := shrinkSpan(y, h, s.H)
		shrinkRow(out[4*w*y:4*w*(y+1)], s.Pix[4*s.W*y0:], s.W, y1-y0)
	}
	return scene.NewImageRGBA(w, h, out)
}

// shrinkSpan is what pixel i of n covers of size pixels.
func shrinkSpan(i, n, size int) (from, to int) {
	from = i * size / n
	return from, max((i+1)*size/n, from+1)
}

// shrinkRow makes out, a row of RGBA pixels, of the rows of pix it covers,
// each width pixels long.
func shrinkRow(out, pix []byte, width, rows int) {
	w := len(out) / 4
	for x := range w {
		x0, x1 := shrinkSpan(x, w, width)
		var sum [4]int
		for sy := range rows {
			row := pix[sy*width*4:]
			for sx := x0; sx < x1; sx++ {
				for k := range 4 {
					sum[k] += int(row[sx*4+k])
				}
			}
		}
		n := (x1 - x0) * rows
		for k := range 4 {
			out[x*4+k] = byte((sum[k] + n/2) / n)
		}
	}
}

// decodeImage decodes the bytes to a premultiplied RGBA bitmap, upright
// as a JPEG's EXIF orientation says.
func decodeImage(data []byte) (*scene.Image, error) {
	if pngTooShort(data) {
		return nil, png.FormatError("not enough pixel data")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	s := scene.NewImage(img)
	if o := exifOrientation(data); o > 1 {
		s = orient(s, o)
	}
	return s, nil
}

// maxDeflateRatio is the most a deflate stream inflates by: a match of
// 258 bytes in 2 bits.
const maxDeflateRatio = 1032

// pngTooShort reports whether data is a PNG whose header claims more
// pixels than all its bytes could inflate to, which image/png would find
// short only after allocating the picture its header sizes: a few bytes
// must not cost a gigabyte. It is image/png's error, without the
// allocation; a PNG that may hold its pixels is left to image/png.
func pngTooShort(data []byte) bool {
	h, ok, err := parseStreamPNGHeader(data)
	if !ok || err != nil {
		return false
	}
	channels := uint64(1)
	switch h.colorType {
	case 2:
		channels = 3
	case 4:
		channels = 2
	case 6:
		channels = 4
	}
	bits := channels * uint64(max(h.depth, 1))
	// Interlaced or not, the inflated data holds every pixel's bits
	// once, and filter bytes besides.
	most := (uint64(len(data))*maxDeflateRatio + 64) * 8
	return uint64(h.w)*uint64(h.h) > most/bits
}

// ReleasePixels drops the CPU pixels of a bitmap, those of its picture and
// of its smaller levels, keeping the copies a GPU renderer uploaded: the
// bitmap draws as before. The pixels are made again when something needs
// them, a renderer that lost its textures or let one go, the CPU
// renderer, or a level for drawing the bitmap smaller, and a GPU
// renderer's upload drops them again: decoded again from the data
// DecodeBitmap took, or converted again from the image NewBitmap took,
// which the bitmap keeps from then on, without a copy. Either must stay
// as it was. A bitmap NewBitmap made of an image the app no longer keeps
// (or of a type other than package image's), a canvas's, or one Update
// changed has nothing else to make them from and keeps them; for one the
// app can make again itself, as one DecodeBitmapScaled made, see
// ReleasePixelsWith. Call it once the bitmap has shown, on the main
// thread, as drawing does.
func (b *Bitmap) ReleasePixels() {
	if b.img.Scene != nil || b.img.Surface != nil {
		return
	}
	if b.remake == nil {
		var img image.Image
		if b.source != nil {
			img = b.source()
		}
		if img == nil {
			return
		}
		b.remake = func() (*scene.Image, error) { return scene.NewImage(img), nil }
		b.source = nil
	}
	b.release()
}

// release drops the pixels of the picture and of the levels, which remake
// makes again.
func (b *Bitmap) release() {
	b.released = true
	b.img.Restore = func() []byte {
		s, err := b.remake()
		if err != nil {
			return nil
		}
		return s.Pix
	}
	b.img.Dropped = func() { b.img.Pix = nil }
	b.img.Pix = nil
	for i, lvl := range b.levels {
		lvl.Restore, lvl.Dropped = b.levelPix(i), func() { lvl.Pix = nil }
		lvl.Pix = nil
	}
}

// ReleasePixelsWith drops the CPU pixels of the bitmap as ReleasePixels
// does, and has restore make them again when something needs them,
// instead of what the bitmap was made of, which it lets go: a bitmap
// NewBitmap made of an image an app decoded itself, or one
// DecodeBitmapScaled made, can drop its pixels too, while the app can
// decode them again, from a file or a cache. Restore returns the picture
// upright, as NewBitmap takes it; one larger than the bitmap is shrunk to
// its size, so that a DecodeBitmapScaled bitmap's restore can decode the
// whole image again. An error, no image, or one of another shape or
// smaller gives no pixels to draw for that time. As with ReleasePixels, a
// canvas's bitmap, a video's, and one Update changed keep their pixels
// (and Update has it keep them from then on). Restore runs as a frame
// draws, so it decodes what is at hand, a file or a cache, rather than
// downloads it. Call it once the bitmap has shown, on the main thread, as
// drawing does.
func (b *Bitmap) ReleasePixelsWith(restore func() (image.Image, error)) {
	if b.img.Scene != nil || b.img.Surface != nil || b.kept || restore == nil {
		return
	}
	w, h := b.w, b.h
	b.remake = func() (*scene.Image, error) {
		img, err := restore()
		if err != nil {
			return nil, err
		}
		if img == nil {
			return nil, errNoRestore
		}
		return fitRestored(scene.NewImage(img), w, h)
	}
	b.source = nil
	b.release()
}

var errNoRestore = errors.New("ui: ReleasePixelsWith's restore returned no image")

// fitRestored returns s, which a bitmap's restore made, at the bitmap's
// size w×h: shrunk when larger, of the same shape to a pixel.
func fitRestored(s *scene.Image, w, h int) (*scene.Image, error) {
	if s.W == w && s.H == h {
		return s, nil
	}
	if s.W < w || s.H < h || absPNG(s.W*h-s.H*w) > max(s.W, s.H) {
		return nil, fmt.Errorf("ui: ReleasePixelsWith's restore made a %d×%d image for a %d×%d bitmap", s.W, s.H, w, h)
	}
	return shrinkTo(s, w, h), nil
}

// levelPix makes again the pixels of levels[i], i+1 halvings of the
// picture made again.
func (b *Bitmap) levelPix(i int) func() []byte {
	return func() []byte {
		s, err := b.remake()
		if err != nil {
			return nil
		}
		for range i + 1 {
			s = halve(s)
		}
		return s.Pix
	}
}

// keepPixels has the bitmap keep the pixels of a picture of its own from
// now on, which Update and video's frames give: nothing makes them again,
// and its levels made of the last picture are made again in place, from
// the next (fresh).
func (b *Bitmap) keepPixels() {
	b.remake, b.source, b.kept = nil, nil, true
	if b.released {
		b.released = false
		b.img.Restore, b.img.Dropped = nil, nil
		for _, lvl := range b.levels {
			lvl.Restore, lvl.Dropped = nil, nil
		}
	}
	b.fresh = 0
}

// smaller returns the smallest of the bitmap and its levels that is no
// smaller than shrink times smaller, for drawing it at that size: a GPU
// sampling a bitmap far larger than it shows sees only some of its
// pixels, which shimmer, where a level averages them all.
func (b *Bitmap) smaller(shrink float32) *scene.Image {
	if b.img.Scene != nil || b.img.Surface != nil || shrink < 2 {
		// A layer's, whose pixels the GPU keeps, or a frame of video,
		// where its decoder left it.
		return b.img
	}
	k := int(math.Log2(float64(shrink))) // halvings that stay as large
	img := b.img
	for i := range k {
		switch {
		case i == len(b.levels):
			if img.W < 2 && img.H < 2 {
				return img
			}
			lvl := halve(img)
			if b.released {
				lvl.Restore, lvl.Dropped = b.levelPix(i), func() { lvl.Pix = nil }
				// The level was made of the larger one's pixels: released,
				// they go again.
				img.Pix = nil
			}
			b.levels = append(b.levels, lvl)
		case i >= b.fresh: // made from an earlier picture
			if lvl := b.levels[i]; lvl.Pix == nil {
				// Released before Update, with no pixels to redo in
				// place: a buffer of its size, which halveInto fills.
				lvl.Pix = make([]byte, 4*lvl.W*lvl.H)
			}
			halveInto(b.levels[i], img)
			b.levels[i].Changed()
		}
		b.fresh = max(b.fresh, i+1)
		img = b.levels[i]
	}
	return img
}

// halve returns img half as large, each pixel the average of the 2×2 it
// covers, of premultiplied colors; an odd last row or column counts twice.
func halve(img *scene.Image) *scene.Image {
	w, h := max(1, (img.W+1)/2), max(1, (img.H+1)/2)
	out := scene.NewImageRGBA(w, h, make([]byte, 4*w*h))
	halveInto(out, img)
	return out
}

// halveInto is halve into dst, an image of halve's size.
func halveInto(dst, img *scene.Image) {
	w, h := dst.W, dst.H
	out := dst.Pix
	src, stride := img.Pixels(), 4*img.W
	if len(src) < stride*img.H || len(out) < 4*w*h {
		return // data that no longer decodes, changed after DecodeBitmap
	}
	for y := range h {
		y0, y1 := 2*y, min(2*y+1, img.H-1)
		r0, r1 := src[y0*stride:], src[y1*stride:]
		o := out[4*w*y:]
		// Load both horizontal neighbors at once. Each 16-bit lane
		// accumulates a single channel without carries into the next.
		for x := range img.W / 2 {
			a := binary.LittleEndian.Uint64(r0[8*x:])
			b := binary.LittleEndian.Uint64(r1[8*x:])
			const mask = 0x00ff00ff00ff00ff
			rb := (a & mask) + (b & mask)
			ga := ((a >> 8) & mask) + ((b >> 8) & mask)
			rb = ((rb + (rb >> 32) + 0x20002) >> 2) & 0xff00ff
			ga = ((ga + (ga >> 32) + 0x20002) >> 2) & 0xff00ff
			binary.LittleEndian.PutUint32(o[4*x:], uint32(rb|ga<<8))
		}
		if img.W%2 != 0 {
			for c := range 4 {
				o[4*(w-1)+c] = byte((uint16(r0[stride-4+c]) + uint16(r1[stride-4+c]) + 1) / 2)
			}
		}
	}
}

// exifOrientation returns the orientation of a JPEG's EXIF data, 1 to 8,
// or 0 without one.
func exifOrientation(jpg []byte) int {
	if len(jpg) < 4 || jpg[0] != 0xff || jpg[1] != 0xd8 {
		return 0
	}
	for i := 2; i+4 <= len(jpg); {
		if jpg[i] != 0xff {
			return 0
		}
		marker, size := jpg[i+1], int(binary.BigEndian.Uint16(jpg[i+2:]))
		if marker == 0xda || size < 2 || i+2+size > len(jpg) { // the image data starts
			return 0
		}
		seg := jpg[i+4 : i+2+size]
		if marker == 0xe1 && len(seg) > 14 && string(seg[:6]) == "Exif\x00\x00" {
			return tiffOrientation(seg[6:])
		}
		i += 2 + size
	}
	return 0
}

// tiffOrientation reads the Orientation tag of the first IFD of TIFF data.
func tiffOrientation(t []byte) int {
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 0
	}
	ifd := int(bo.Uint32(t[4:]))
	if ifd < 8 || ifd+2 > len(t) {
		return 0
	}
	n := int(bo.Uint16(t[ifd:]))
	for e := ifd + 2; e+12 <= len(t) && n > 0; e, n = e+12, n-1 {
		if bo.Uint16(t[e:]) == 0x0112 && bo.Uint16(t[e+2:]) == 3 { // Orientation, a SHORT
			if o := int(bo.Uint16(t[e+8:])); o >= 1 && o <= 8 {
				return o
			}
			return 0
		}
	}
	return 0
}

// orient turns and flips img as EXIF orientation o says it is to show.
func orient(img *scene.Image, o int) *scene.Image {
	w, h := img.W, img.H
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	out := make([]byte, 4*dw*dh)
	for y := range dh {
		for x := range dw {
			var sx, sy int
			switch o {
			case 2:
				sx, sy = w-1-x, y
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sx, sy = x, h-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			default:
				sx, sy = x, y
			}
			copy(out[4*(y*dw+x):4*(y*dw+x)+4], img.Pix[4*(sy*w+sx):])
		}
	}
	return scene.NewImageRGBA(dw, dh, out)
}
