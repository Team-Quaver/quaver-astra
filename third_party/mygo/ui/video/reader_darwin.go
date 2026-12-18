//go:build darwin

package video

import (
	"errors"
	"math"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/ui"
)

// On macOS and iOS, an AVAssetReader decodes the pictures, with
// VideoToolbox, into CVPixelBuffers in NV12 at the size asked, whose
// planes are copied out. A reader reads a range of the track from a time
// on: frames asked for after the last decode on from it, and one before
// it, or far after, starts a reader of its own from that time, which
// AVFoundation decodes from the keyframe before.

var (
	readerOnce sync.Once
	readerErr  error

	msgSize       func(obj objc.ID, s objc.SEL) cgSize
	msgTransform  func(obj objc.ID, s objc.SEL) cgAffineTransform
	msgSetRange   func(obj objc.ID, s objc.SEL, r cmTimeRange)
	msgCopySample func(obj objc.ID, s objc.SEL) uintptr

	cmSampleBufferPTS         func(sbuf uintptr) cmTime
	cmSampleBufferImageBuffer func(sbuf uintptr) uintptr
	cfRelease                 func(obj uintptr)
	cvPixelBufferPlaneHeight  func(buf uintptr, plane uint) uint

	cvPixelBufferWidthKey, cvPixelBufferHeightKey uintptr
)

type cgSize struct{ W, H float64 }

type cgAffineTransform struct{ A, B, C, D, Tx, Ty float64 }

type cmTimeRange struct{ Start, Duration cmTime }

const (
	readerReading   = 1 // AVAssetReaderStatusReading
	readerFailed    = 3 // AVAssetReaderStatusFailed
	cmTimeAfterward = 4 // kCMTimeFlags_PositiveInfinity
)

func loadReader() error {
	if err := loadAVFoundation(); err != nil {
		return err
	}
	readerOnce.Do(func() {
		defer func() {
			if v := recover(); v != nil {
				readerErr = errors.Join(ErrUnsupported, errors.New("video: AVFoundation: "+toString(v)))
			}
		}()
		open := func(path string) uintptr {
			h, err := purego.Dlopen(path, purego.RTLD_GLOBAL|purego.RTLD_NOW)
			if err != nil {
				panic(err)
			}
			return h
		}
		cm := open("/System/Library/Frameworks/CoreMedia.framework/CoreMedia")
		cv := open("/System/Library/Frameworks/CoreVideo.framework/CoreVideo")
		cf := open("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation")
		purego.RegisterFunc(&msgSize, msgSend)
		purego.RegisterFunc(&msgTransform, msgSendStret)
		purego.RegisterFunc(&msgSetRange, msgSend)
		purego.RegisterFunc(&msgCopySample, msgSend)
		purego.RegisterLibFunc(&cmSampleBufferPTS, cm, "CMSampleBufferGetPresentationTimeStamp")
		purego.RegisterLibFunc(&cmSampleBufferImageBuffer, cm, "CMSampleBufferGetImageBuffer")
		purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
		purego.RegisterLibFunc(&cvPixelBufferPlaneHeight, cv, "CVPixelBufferGetHeightOfPlane")
		key := func(name string) uintptr {
			p, err := purego.Dlsym(cv, name)
			if err != nil {
				panic(err)
			}
			return *(*uintptr)(cptr(p))
		}
		cvPixelBufferWidthKey = key("kCVPixelBufferWidthKey")
		cvPixelBufferHeightKey = key("kCVPixelBufferHeightKey")
		if class("AVAssetReader") == 0 {
			panic("no AVAssetReader")
		}
	})
	return readerErr
}

// avReader reads a video track with AVAssetReaders.
type avReader struct {
	asset, track objc.ID
	inf          readerInfo
	// reader and output read the track from a time on; w×h is the size
	// their pictures are decoded at.
	reader, output objc.ID
	w, h           int
	// cur is the sample buffer of the picture frame returned last,
	// retained, and curPTS when it starts; next the one read after it,
	// held back as it starts after the time asked for. ended says the
	// reader read to the end.
	cur, next       uintptr
	curPTS, nextPTS time.Duration
	// from is the time the reader started from.
	from  time.Duration
	given bool
	ended bool
}

// newFrameReader opens path with AVFoundation, which chooses the decoder
// itself: ReaderOptions.Software changes nothing.
func newFrameReader(path string, _ ReaderOptions) (frameReader, error) {
	if err := loadReader(); err != nil {
		return nil, err
	}
	defer pooled()()
	url := send(class("NSURL"), "fileURLWithPath:", nsString(path))
	asset := send(send(class("AVURLAsset"), "alloc"), "initWithURL:options:", url, objc.ID(0))
	if asset == 0 {
		return nil, errors.New("video: cannot open " + path)
	}
	tracks := send(asset, "tracksWithMediaType:", avMediaTypeVideo)
	if tracks == 0 || msgInt(tracks, sel("count")) == 0 {
		send(asset, "release")
		return nil, errors.New("video: no video track in " + path)
	}
	track := send(send(tracks, "firstObject"), "retain")
	r := &avReader{asset: asset, track: track}
	size := msgSize(track, sel("naturalSize"))
	r.inf.w, r.inf.h = int(math.Round(size.W)), int(math.Round(size.H))
	r.inf.rotation = rotationOf(msgTransform(track, sel("preferredTransform")))
	r.inf.duration, _ = msgCMTime(asset, sel("duration")).duration()
	r.inf.fps = float64(msgFloat32(track, sel("nominalFrameRate")))
	if r.inf.w <= 0 || r.inf.h <= 0 {
		r.close()
		return nil, errors.New("video: the video track of " + path + " has no size")
	}
	return r, nil
}

// rotationOf is the clockwise turn, in degrees, of a track's preferred
// transform, to the nearest quarter.
func rotationOf(t cgAffineTransform) int {
	deg := math.Atan2(t.B, t.A) * 180 / math.Pi
	return ((int(math.Round(deg/90))*90)%360 + 360) % 360
}

func (r *avReader) info() readerInfo { return r.inf }

func (r *avReader) frame(t time.Duration, w, h int) (*ui.YUVImage, time.Duration, error) {
	defer pooled()()
	if r.reader == 0 || w != r.w || h != r.h || (r.cur != 0 && (t < r.curPTS || t > r.curPTS+farAhead)) || (r.cur == 0 && r.given) {
		if err := r.start(t, w, h); err != nil {
			return nil, 0, err
		}
	}
	moved := false
	for {
		if r.next == 0 && !r.ended {
			r.next = msgCopySample(r.output, sel("copyNextSampleBuffer"))
			if r.next == 0 {
				r.ended = true
				if msgInt(r.reader, sel("status")) == readerFailed {
					return nil, 0, r.failure()
				}
			} else {
				r.nextPTS, _ = cmSampleBufferPTS(r.next).duration()
				if cmSampleBufferImageBuffer(r.next) == 0 {
					cfRelease(r.next) // a sample without a picture
					r.next = 0
					continue
				}
			}
		}
		if r.next == 0 || (r.cur != 0 && r.nextPTS > t) {
			break
		}
		if r.cur != 0 {
			cfRelease(r.cur)
		}
		r.cur, r.curPTS, r.next = r.next, r.nextPTS, 0
		moved = true
	}
	if r.cur == 0 && t > 0 && r.from == t {
		// Past the track's last picture, as within a container that lasts
		// longer than its video (its sound does): the last picture shows,
		// from a reader started before it.
		if err := r.start(max(0, t-farAhead), w, h); err != nil {
			return nil, 0, err
		}
		return r.frame(t, w, h)
	}
	if r.cur == 0 {
		return nil, 0, errors.New("video: no picture at " + t.String())
	}
	if !moved && r.given {
		return nil, r.curPTS, nil
	}
	img, err := copyPicture(cmSampleBufferImageBuffer(r.cur))
	if err != nil {
		return nil, 0, err
	}
	r.given = true
	return img, r.curPTS, nil
}

// start starts reading the track from t, its pictures decoded at w×h.
func (r *avReader) start(t time.Duration, w, h int) error {
	r.stop()
	reader := send(send(class("AVAssetReader"), "alloc"), "initWithAsset:error:", r.asset, objc.ID(0))
	if reader == 0 {
		return errors.New("video: AVAssetReader refused the asset")
	}
	settings := send(class("NSDictionary"), "dictionaryWithObjects:forKeys:count:",
		unsafe.Pointer(&[3]objc.ID{
			send(class("NSNumber"), "numberWithUnsignedInt:", uint32(pixelFormat420v)),
			send(class("NSNumber"), "numberWithInt:", int32(w)),
			send(class("NSNumber"), "numberWithInt:", int32(h)),
		}),
		unsafe.Pointer(&[3]uintptr{cvPixelFormatKey, cvPixelBufferWidthKey, cvPixelBufferHeightKey}), uint(3))
	output := send(send(class("AVAssetReaderTrackOutput"), "alloc"), "initWithTrack:outputSettings:", r.track, settings)
	msgSetBool(output, sel("setAlwaysCopiesSampleData:"), false)
	send(reader, "addOutput:", output)
	msgSetRange(reader, sel("setTimeRange:"), cmTimeRange{
		Start:    cmTimeOf(t),
		Duration: cmTime{Flags: cmTimeValid | cmTimeAfterward, Timescale: 1},
	})
	if !msgBool(reader, sel("startReading")) {
		r.reader, r.output = reader, output
		err := r.failure()
		r.stop()
		return err
	}
	r.reader, r.output, r.w, r.h = reader, output, w, h
	r.ended, r.given, r.from = false, false, t
	return nil
}

// failure is the error that stopped the reader.
func (r *avReader) failure() error {
	msg := "the system cannot decode the video"
	if e := send(r.reader, "error"); e != 0 {
		msg = goString(send(e, "localizedDescription"))
	}
	return errors.New("video: " + msg)
}

// stop stops the reader, releasing what it read.
func (r *avReader) stop() {
	if r.cur != 0 {
		cfRelease(r.cur)
		r.cur = 0
	}
	if r.next != 0 {
		cfRelease(r.next)
		r.next = 0
	}
	if r.reader != 0 {
		if msgInt(r.reader, sel("status")) == readerReading {
			send(r.reader, "cancelReading")
		}
		send(r.reader, "release")
		send(r.output, "release")
		r.reader, r.output = 0, 0
	}
}

func (r *avReader) close() error {
	defer pooled()()
	r.stop()
	send(r.track, "release")
	send(r.asset, "release")
	return nil
}

// copyPicture copies the planes of an NV12 pixel buffer into memory.
func copyPicture(buf uintptr) (*ui.YUVImage, error) {
	if cvPixelBufferGetPixelFormat(buf) != pixelFormat420v {
		return nil, errors.New("video: the decoder gave pictures of format " + fourCC(cvPixelBufferGetPixelFormat(buf)))
	}
	if cvPixelBufferLock(buf, 1) != 0 { // kCVPixelBufferLock_ReadOnly
		return nil, errors.New("video: cannot read the picture")
	}
	defer cvPixelBufferUnlock(buf, 1)
	w, h := int(cvPixelBufferGetWidth(buf)), int(cvPixelBufferGetHeight(buf))
	img := &ui.YUVImage{Format: ui.NV12, Width: w, Height: h}
	switch matrixOf(buf) {
	case scene.BT601:
		img.Matrix = ui.BT601
	case scene.BT2020:
		img.Matrix = ui.BT2020
	default:
		img.Matrix = ui.BT709
	}
	for p := range 2 {
		base := cvPixelBufferPlaneBase(buf, uint(p))
		stride := int(cvPixelBufferPlaneStride(buf, uint(p)))
		rows := int(cvPixelBufferPlaneHeight(buf, uint(p)))
		if base == nil {
			return nil, errors.New("video: the picture has no planes")
		}
		img.Planes[p] = append([]byte(nil), unsafe.Slice((*byte)(base), stride*rows)...)
		img.Strides[p] = stride
	}
	return img, nil
}
