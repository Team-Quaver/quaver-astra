package video

import (
	"errors"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo/ui"
)

// Keyframes on macOS and iOS: an AVAssetReader reads the track's samples
// as stored, which costs no decoding, and a VideoToolbox session decodes
// the keyframes alone, one session for all of them, as the samples come
// in order. Seeking to each, as Frame does, costs a reader, a decoder and
// the pictures from the keyframe on, for every picture.

var (
	keysOnce sync.Once
	keysErr  error

	cmSampleBufferNumSamples  func(sbuf uintptr) int
	cmSampleBufferAttachments func(sbuf uintptr, create bool) uintptr
	cmSampleBufferFormat      func(sbuf uintptr) uintptr
	cfArrayCount              func(arr uintptr) int
	cfArrayAt                 func(arr uintptr, i int) uintptr
	cfDictionaryValue         func(dict, key uintptr) uintptr
	vtSessionCreate           func(alloc, format, spec, attrs uintptr, record *vtCallbackRecord, out *uintptr) int32
	vtSessionDecode           func(session, sbuf uintptr, flags uint32, frameRef uintptr, infoOut *uint32) int32
	vtSessionWait             func(session uintptr) int32
	vtSessionInvalidate       func(session uintptr)
	vtSessionAccepts          func(session, format uintptr) bool
	msgTimeMapping            func(obj objc.ID, s objc.SEL) cmTimeMapping

	cmNotSyncKey, cfBooleanTrue uintptr

	// keysDecoded is VideoToolbox's output callback, shared by every
	// session; a session's refcon is its index in keysSessions.
	keysDecoded  uintptr
	keysMu       sync.Mutex
	keysSessions = map[uintptr]*keysDecode{}
	keysNext     uintptr
)

// cmTimeMapping is CMTimeMapping: a segment of a track plays its media's
// source range over the target range of the track's time.
type cmTimeMapping struct{ Source, Target cmTimeRange }

// vtCallbackRecord is VTDecompressionOutputCallbackRecord.
type vtCallbackRecord struct {
	callback, refcon uintptr
}

// keysDecode is what a session's callback hands back: the picture of the
// sample decoded last, copied out, or why there is none.
type keysDecode struct {
	img *ui.YUVImage
	err error
}

func loadKeyframes() error {
	if err := loadReader(); err != nil {
		return err
	}
	keysOnce.Do(func() {
		defer func() {
			if v := recover(); v != nil {
				keysErr = errors.Join(ErrUnsupported, errors.New("video: VideoToolbox: "+toString(v)))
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
		cf := open("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation")
		vt := open("/System/Library/Frameworks/VideoToolbox.framework/VideoToolbox")
		purego.RegisterLibFunc(&cmSampleBufferNumSamples, cm, "CMSampleBufferGetNumSamples")
		purego.RegisterLibFunc(&cmSampleBufferAttachments, cm, "CMSampleBufferGetSampleAttachmentsArray")
		purego.RegisterLibFunc(&cmSampleBufferFormat, cm, "CMSampleBufferGetFormatDescription")
		purego.RegisterLibFunc(&cfArrayCount, cf, "CFArrayGetCount")
		purego.RegisterLibFunc(&cfArrayAt, cf, "CFArrayGetValueAtIndex")
		purego.RegisterLibFunc(&cfDictionaryValue, cf, "CFDictionaryGetValue")
		purego.RegisterLibFunc(&vtSessionCreate, vt, "VTDecompressionSessionCreate")
		purego.RegisterLibFunc(&vtSessionDecode, vt, "VTDecompressionSessionDecodeFrame")
		purego.RegisterLibFunc(&vtSessionWait, vt, "VTDecompressionSessionWaitForAsynchronousFrames")
		purego.RegisterLibFunc(&vtSessionInvalidate, vt, "VTDecompressionSessionInvalidate")
		purego.RegisterLibFunc(&vtSessionAccepts, vt, "VTDecompressionSessionCanAcceptFormatDescription")
		purego.RegisterFunc(&msgTimeMapping, msgSendStret)
		constant := func(lib uintptr, name string) uintptr {
			p, err := purego.Dlsym(lib, name)
			if err != nil {
				panic(err)
			}
			return *(*uintptr)(cptr(p))
		}
		cmNotSyncKey = constant(cm, "kCMSampleAttachmentKey_NotSync")
		cfBooleanTrue = constant(cf, "kCFBooleanTrue")
		// The callback's CMTimes, after the image buffer, are left unread:
		// the time is the sample's, known before it decodes.
		keysDecoded = purego.NewCallback(func(refcon, frameRef uintptr, status int32, flags uint32, image uintptr) {
			keysMu.Lock()
			d := keysSessions[refcon]
			keysMu.Unlock()
			if d == nil {
				return
			}
			switch {
			case status != 0:
				d.err = errors.New("video: the system cannot decode the video (" + strconv.Itoa(int(status)) + ")")
			case image == 0:
				d.err = errors.New("video: the decoder gave no picture")
			default:
				d.img, d.err = copyPicture(image)
			}
		})
	})
	return keysErr
}

// keyframes decodes the track's keyframes in order, at w×h as stored,
// calling fn with each picture and the time it starts until fn returns
// false.
func (r *avReader) keyframes(w, h int, fn func(*ui.YUVImage, time.Duration) bool) error {
	if err := loadKeyframes(); err != nil {
		return err
	}
	defer pooled()()
	reader := send(send(class("AVAssetReader"), "alloc"), "initWithAsset:error:", r.asset, objc.ID(0))
	if reader == 0 {
		return errors.New("video: AVAssetReader refused the asset")
	}
	defer send(reader, "release")
	// No settings: the samples as stored.
	output := send(send(class("AVAssetReaderTrackOutput"), "alloc"), "initWithTrack:outputSettings:", r.track, objc.ID(0))
	defer send(output, "release")
	msgSetBool(output, sel("setAlwaysCopiesSampleData:"), false)
	send(reader, "addOutput:", output)
	if !msgBool(reader, sel("startReading")) {
		return errors.New("video: the system cannot read the video")
	}
	defer func() {
		if msgInt(reader, sel("status")) == readerReading {
			send(reader, "cancelReading")
		}
	}()

	d := &keysDecode{}
	keysMu.Lock()
	keysNext++
	ref := keysNext
	keysSessions[ref] = d
	keysMu.Unlock()
	defer func() {
		keysMu.Lock()
		delete(keysSessions, ref)
		keysMu.Unlock()
	}()
	var session, format uintptr
	closeSession := func() {
		if session != 0 {
			vtSessionInvalidate(session)
			cfRelease(session)
			session = 0
		}
	}
	defer closeSession()
	attrs := send(class("NSDictionary"), "dictionaryWithObjects:forKeys:count:",
		unsafe.Pointer(&[3]objc.ID{
			send(class("NSNumber"), "numberWithUnsignedInt:", uint32(pixelFormat420v)),
			send(class("NSNumber"), "numberWithInt:", int32(w)),
			send(class("NSNumber"), "numberWithInt:", int32(h)),
		}),
		unsafe.Pointer(&[3]uintptr{cvPixelFormatKey, cvPixelBufferWidthKey, cvPixelBufferHeightKey}), uint(3))
	record := &vtCallbackRecord{callback: keysDecoded, refcon: ref}
	shown := r.presentation()

	for {
		sbuf := msgCopySample(output, sel("copyNextSampleBuffer"))
		if sbuf == 0 {
			if msgInt(reader, sel("status")) == readerFailed {
				r.reader = reader // for failure's message
				err := r.failure()
				r.reader = 0
				return err
			}
			return nil
		}
		img, at, err := func() (*ui.YUVImage, time.Duration, error) {
			defer cfRelease(sbuf)
			if cmSampleBufferNumSamples(sbuf) == 0 || !isSync(sbuf) {
				return nil, 0, nil
			}
			at, _ := cmSampleBufferPTS(sbuf).duration()
			at = shown(at)
			if f := cmSampleBufferFormat(sbuf); session == 0 || f != format && !vtSessionAccepts(session, f) {
				closeSession()
				format = f
				if st := vtSessionCreate(0, f, 0, uintptr(attrs), record, &session); st != 0 {
					return nil, 0, errors.New("video: the system cannot decode the video (" + strconv.Itoa(int(st)) + ")")
				}
			}
			d.img, d.err = nil, nil
			var info uint32
			// Synchronous: the callback runs before it returns.
			if st := vtSessionDecode(session, sbuf, 0, 0, &info); st != 0 {
				return nil, 0, errors.New("video: the system cannot decode the video (" + strconv.Itoa(int(st)) + ")")
			}
			vtSessionWait(session)
			return d.img, at, d.err
		}()
		if err != nil {
			return err
		}
		if img != nil && !fn(img, at) {
			return nil
		}
	}
}

// isSync reports whether a sample decodes on its own: one without the
// NotSync attachment, or with it false.
func isSync(sbuf uintptr) bool {
	arr := cmSampleBufferAttachments(sbuf, false)
	if arr == 0 || cfArrayCount(arr) == 0 {
		return true
	}
	return cfDictionaryValue(cfArrayAt(arr, 0), cmNotSyncKey) != cfBooleanTrue
}

// presentation returns the function mapping a time of the track's media,
// as its samples have them, to when it shows, by the track's segments
// (its edit list), as the pictures of a reader that decodes have them: a
// track whose first frame waits on frames decoded before it, as with
// B-frames, starts its media later than 0.
func (r *avReader) presentation() func(time.Duration) time.Duration {
	type segment struct{ from, to, at time.Duration }
	var segs []segment
	list := send(r.track, "segments")
	for i := range msgInt(list, sel("count")) {
		seg := send(list, "objectAtIndex:", uint(i))
		if msgBool(seg, sel("isEmpty")) {
			continue
		}
		m := msgTimeMapping(seg, sel("timeMapping"))
		from, ok1 := m.Source.Start.duration()
		n, ok2 := m.Source.Duration.duration()
		at, ok3 := m.Target.Start.duration()
		if ok1 && ok2 && ok3 {
			segs = append(segs, segment{from, from + n, at})
		}
	}
	return func(t time.Duration) time.Duration {
		for _, s := range segs {
			if t >= s.from && t < s.to {
				return s.at + t - s.from
			}
		}
		return t
	}
}
