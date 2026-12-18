package video

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// A Reader decodes the pictures of a video file at the times asked for,
// for what needs a video's frames rather than its playing: an editor
// exporting an edit frame by frame, a filmstrip of thumbnails, a still of
// one frame. It decodes with the system's media framework, in hardware
// where the system has it, as a player does, and hands each picture over
// in memory as a ui.YUVImage, for Bitmap.UpdateYUV to show or for an
// encoder to take.
//
// Frames asked for in order, as an export asks, decode one after another;
// a time far from the last, before it or well after, starts decoding again
// from the keyframe before it. Pictures come upright, turned as the
// file's display matrix says, as players show them.
//
// A Reader is used by one goroutine at a time, any goroutine: keep it off
// the main thread, as decoding a frame far from the last takes a while.
// It reads with AVFoundation on macOS and iOS, a Media Foundation Source
// Reader on Windows and GStreamer on Linux, which read the formats their
// players play; elsewhere NewReader returns an error wrapping
// ErrUnsupported.
type Reader struct {
	mu   sync.Mutex
	fr   frameReader
	info readerInfo
	// w and h are the size of the pictures given, upright; dw and dh the
	// size asked of the decoder, before turning.
	w, h, dw, dh int
	// last is the picture Frame last gave and the time it starts.
	last      *ui.YUVImage
	lastStart time.Duration
	closed    bool
}

// ReaderOptions choose the pictures a Reader gives.
type ReaderOptions struct {
	// MaxWidth and MaxHeight bound the pictures' size in pixels, upright:
	// pictures larger than either are scaled down to fit, keeping their
	// aspect, as thumbnails want; the decoder scales them where it can.
	// Zero leaves that side unbounded.
	MaxWidth, MaxHeight int
	// Software decodes on the CPU rather than the GPU, for pictures that
	// must come out right more than fast, as thumbnails kept for later
	// do, or to read again what decoding in hardware failed on: some
	// GPUs under heavy load give corrupt pictures without an error. On
	// Windows the Source Reader is given no Direct3D device and no
	// hardware transforms; on Linux the playbin takes software decoders
	// only (GStreamer 1.18 and later). On macOS and iOS, whose
	// AVFoundation chooses its decoder itself, it changes nothing.
	Software bool
}

// readerInfo is what a backend tells of the video before decoding it.
type readerInfo struct {
	// w and h are the pictures' size as stored, before turning.
	w, h int
	// rotation turns them clockwise to show them upright: 0, 90, 180
	// or 270.
	rotation int
	duration time.Duration
	fps      float64
}

// frameReader decodes a file's video track, the backend of a Reader.
type frameReader interface {
	info() readerInfo
	// frame returns the picture showing at t, decoded at w×h as stored
	// (not turned), or as near that size as the decoder scales, and the
	// time it starts: nil for the picture when it is the one frame
	// returned last. The picture's planes are the caller's.
	frame(t time.Duration, w, h int) (*ui.YUVImage, time.Duration, error)
	close() error
}

// farAhead is how far after the last picture a frame may be asked for and
// still be decoded on to, rather than from its keyframe.
const farAhead = time.Second

// ErrClosed reports a Reader used after Close.
var ErrClosed = errors.New("video: reader closed")

// ErrDeviceLost reports that the GPU decoding a Reader's pictures was
// reset or removed while it read one (as Windows does to a GPU that
// stops responding, or for a driver update), whose picture is not to be
// trusted and so is not given. The Reader decodes the next picture asked
// for on a new device; a caller that wants none of this again opens a
// Reader with ReaderOptions.Software.
var ErrDeviceLost = errors.New("video: the GPU decoding the video was reset or removed")

// NewReader opens a video file to read its pictures. It reads the file's
// first video track; one without fails.
func NewReader(path string, o ReaderOptions) (*Reader, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, err
	}
	fr, err := newFrameReader(abs, o)
	if err != nil {
		return nil, err
	}
	r := &Reader{fr: fr, info: fr.info()}
	r.w, r.h = r.info.w, r.info.h
	if r.info.rotation%180 != 0 {
		r.w, r.h = r.h, r.w
	}
	r.w, r.h = fit(r.w, r.h, o.MaxWidth, o.MaxHeight)
	r.dw, r.dh = r.w, r.h
	if r.info.rotation%180 != 0 {
		r.dw, r.dh = r.h, r.w
	}
	return r, nil
}

// fit scales w×h down to fit within maxW×maxH, keeping its aspect, to
// even sizes, as 4:2:0 chroma wants; a zero bound bounds nothing.
func fit(w, h, maxW, maxH int) (int, int) {
	s := 1.0
	if maxW > 0 && w > maxW {
		s = min(s, float64(maxW)/float64(w))
	}
	if maxH > 0 && h > maxH {
		s = min(s, float64(maxH)/float64(h))
	}
	if s == 1 {
		return w, h
	}
	even := func(v float64) int { return max(2, int(math.Round(v/2))*2) }
	return even(float64(w) * s), even(float64(h) * s)
}

// Size is the size of the pictures Frame gives, in pixels, upright.
func (r *Reader) Size() (w, h int) { return r.w, r.h }

// Duration is how long the video lasts.
func (r *Reader) Duration() time.Duration { return r.info.duration }

// FrameRate is the video's nominal number of frames a second, 0 where the
// file does not say.
func (r *Reader) FrameRate() float64 { return r.info.fps }

// Frame returns the picture showing at t from the start of the video, the
// last one at or past its end, and the time that picture starts. Asking
// for a time within the picture Frame returned last returns that picture
// again; otherwise the picture is new, its planes the caller's to keep.
func (r *Reader) Frame(t time.Duration) (*ui.YUVImage, time.Duration, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, 0, ErrClosed
	}
	t = max(0, t)
	if d := r.info.duration; d > 0 && t >= d {
		t = d - 1 // the last picture
	}
	img, start, err := r.fr.frame(t, r.dw, r.dh)
	if err != nil {
		return nil, 0, err
	}
	if img == nil {
		if r.last == nil {
			return nil, 0, errors.New("video: the reader gave no picture")
		}
		return r.last, start, nil
	}
	if img.Width != r.dw || img.Height != r.dh {
		img = scaleNV12(img, r.dw, r.dh)
	}
	if r.info.rotation != 0 {
		img = rotateNV12(img, r.info.rotation)
	}
	r.last, r.lastStart = img, start
	return img, start, nil
}

// Keyframes calls fn with the pictures of the video's keyframes, those
// that decode on their own, in order, and the time each starts, until fn
// returns false or the video ends: pictures across a whole video, as
// thumbnails want, many times faster than Frame at times across it, as
// nothing between keyframes decodes. Where a backend does not decode
// keyframes alone, the pictures are Frame's every KeyframeSpacing
// instead. The pictures are the caller's to keep. fn
// must not use the reader: it holds it until Keyframes returns, after
// which Frame goes on from where it was.
func (r *Reader) Keyframes(fn func(img *ui.YUVImage, at time.Duration) bool) error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return ErrClosed
	}
	kf, ok := r.fr.(keyframer)
	if !ok {
		r.mu.Unlock()
		for at := time.Duration(0); at < r.info.duration; at += KeyframeSpacing {
			img, start, err := r.Frame(at)
			if err != nil {
				return err
			}
			if !fn(img, start) {
				return nil
			}
		}
		return nil
	}
	defer r.mu.Unlock()
	return kf.keyframes(r.dw, r.dh, func(img *ui.YUVImage, at time.Duration) bool {
		if img.Width != r.dw || img.Height != r.dh {
			img = scaleNV12(img, r.dw, r.dh)
		}
		if r.info.rotation != 0 {
			img = rotateNV12(img, r.info.rotation)
		}
		return fn(img, at)
	})
}

// KeyframeSpacing is how far apart the pictures Keyframes gives are where
// the system's decoder does not decode keyframes alone.
const KeyframeSpacing = 2 * time.Second

// keyframer is a backend that decodes a video's keyframes alone, at w×h
// as stored, in order, until fn returns false.
type keyframer interface {
	keyframes(w, h int, fn func(*ui.YUVImage, time.Duration) bool) error
}

// Close stops decoding and frees what the reader holds.
func (r *Reader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	r.last = nil
	return r.fr.close()
}

// scaleNV12 scales an NV12 picture to w×h, averaging the samples each
// one covers, for a decoder that does not scale.
func scaleNV12(src *ui.YUVImage, w, h int) *ui.YUVImage {
	dst := newNV12(w, h, src.Matrix, src.FullRange)
	boxLuma(dst.Planes[0], dst.Strides[0], w, h, src.Planes[0], src.Strides[0], src.Width, src.Height)
	boxChroma(dst.Planes[1], dst.Strides[1], (w+1)/2, (h+1)/2, src.Planes[1], src.Strides[1], (src.Width+1)/2, (src.Height+1)/2)
	return dst
}

// boxLuma scales a 1-byte-per-sample luma plane from sw×sh to dw×dh.
// For downscales up to 4× every source sample in each cell is averaged;
// for larger downscales a uniform sub-grid (at least 4×4 taps per cell)
// keeps full-cell anti-aliasing while bounding memory traffic.
func boxLuma(dst []byte, dstride, dw, dh int, src []byte, sstride, sw, sh int) {
	if dw <= 0 || dh <= 0 || sw <= 0 || sh <= 0 {
		return
	}
	for y := range dh {
		y0 := y * sh / dh
		y1 := max(y0+1, (y+1)*sh/dh)
		stepY := max(1, (y1-y0)/4)
		ny := (y1 - y0 + stepY - 1) / stepY
		drow := dst[y*dstride : y*dstride+dw]
		for x := range dw {
			x0 := x * sw / dw
			x1 := max(x0+1, (x+1)*sw/dw)
			stepX := max(1, (x1-x0)/4)
			nx := (x1 - x0 + stepX - 1) / stepX
			sum := 0
			for sy := y0; sy < y1; sy += stepY {
				row := src[sy*sstride:]
				for sx := x0; sx < x1; sx += stepX {
					sum += int(row[sx])
				}
			}
			cnt := ny * nx
			drow[x] = byte((sum + cnt/2) / cnt)
		}
	}
}

// boxChroma scales an interleaved 2-byte-per-sample NV12 chroma plane
// from sw×sh pairs to dw×dh pairs, accumulating U and V in one pass.
func boxChroma(dst []byte, dstride, dw, dh int, src []byte, sstride, sw, sh int) {
	if dw <= 0 || dh <= 0 || sw <= 0 || sh <= 0 {
		return
	}
	for y := range dh {
		y0 := y * sh / dh
		y1 := max(y0+1, (y+1)*sh/dh)
		stepY := max(1, (y1-y0)/4)
		ny := (y1 - y0 + stepY - 1) / stepY
		drow := dst[y*dstride : y*dstride+dw*2]
		for x := range dw {
			x0 := x * sw / dw
			x1 := max(x0+1, (x+1)*sw/dw)
			stepX := max(1, (x1-x0)/4)
			nx := (x1 - x0 + stepX - 1) / stepX
			sumU, sumV := 0, 0
			for sy := y0; sy < y1; sy += stepY {
				row := src[sy*sstride:]
				for sx := x0; sx < x1; sx += stepX {
					off := sx * 2
					sumU += int(row[off])
					sumV += int(row[off+1])
				}
			}
			cnt := ny * nx
			half := cnt / 2
			drow[x*2] = byte((sumU + half) / cnt)
			drow[x*2+1] = byte((sumV + half) / cnt)
		}
	}
}

// rotateNV12 turns an NV12 picture clockwise by deg, 90, 180 or 270.
func rotateNV12(src *ui.YUVImage, deg int) *ui.YUVImage {
	w, h := src.Width, src.Height
	if deg%180 != 0 {
		w, h = h, w
	}
	dst := newNV12(w, h, src.Matrix, src.FullRange)
	turn(dst.Planes[0], dst.Strides[0], 1, src.Planes[0], src.Strides[0], src.Width, src.Height, deg)
	turn(dst.Planes[1], dst.Strides[1], 2, src.Planes[1], src.Strides[1], (src.Width+1)/2, (src.Height+1)/2, deg)
	return dst
}

// turn turns a plane of sw×sh samples of n bytes each clockwise by deg.
func turn(dst []byte, dstride, n int, src []byte, sstride, sw, sh, deg int) {
	for sy := range sh {
		row := src[sy*sstride:]
		for sx := range sw {
			var dx, dy int
			switch deg {
			case 90:
				dx, dy = sh-1-sy, sx
			case 180:
				dx, dy = sw-1-sx, sh-1-sy
			default: // 270
				dx, dy = sy, sw-1-sx
			}
			copy(dst[dy*dstride+dx*n:dy*dstride+dx*n+n], row[sx*n:sx*n+n])
		}
	}
}

// newNV12 makes an NV12 picture of w×h with tight rows.
func newNV12(w, h int, m ui.YUVMatrix, full bool) *ui.YUVImage {
	cw, ch := (w+1)/2, (h+1)/2
	pix := make([]byte, w*h+cw*2*ch)
	return &ui.YUVImage{
		Format: ui.NV12, Width: w, Height: h,
		Planes:  [3][]byte{pix[: w*h : w*h], pix[w*h:]},
		Strides: [3]int{w, cw * 2},
		Matrix:  m, FullRange: full,
	}
}
