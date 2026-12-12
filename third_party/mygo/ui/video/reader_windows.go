//go:build windows && (amd64 || arm64)

package video

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"github.com/egoist/mygo/internal/gpu/d3d11/device"
	"github.com/egoist/mygo/ui"
)

// On Windows, a Media Foundation Source Reader decodes the pictures of
// the file's first video stream, synchronously, into NV12 by its advanced
// video processing, at the stream's size, which Reader scales; their
// planes are copied out. A frame asked for after the last reads on from it; one
// before it, or far after, sets the reader's position there, which goes to
// the keyframe before, and reads on to it. The stream's MF_MT_VIDEO_ROTATION
// says how Reader turns them upright.

var (
	mfreadwrite = syscall.NewLazyDLL(device.SystemDir() + `\mfreadwrite.dll`)

	procMFCreateSourceReaderFromURL = mfreadwrite.NewProc("MFCreateSourceReaderFromURL")
	procMFCreateMediaType           = mfplat.NewProc("MFCreateMediaType")
	procPropVariantClear            = ole32.NewProc("PropVariantClear")
)

var (
	mfSourceReaderEnableAdvancedVideoProcessing = guid{0x0f81da2c, 0xb537, 0x4672, [8]byte{0xa8, 0xb2, 0xa6, 0x81, 0xb1, 0x73, 0x07, 0xa3}}
	mfMTMajorType                               = guid{0x48eba18e, 0xf8c9, 0x4687, [8]byte{0xbf, 0x11, 0x0a, 0x74, 0xc9, 0xf9, 0x6a, 0x8f}}
	mfMTSubtype                                 = guid{0xf7e34c9a, 0x42e8, 0x4714, [8]byte{0xb7, 0x4b, 0xcb, 0x29, 0xd7, 0x2c, 0x35, 0xe5}}
	mfMTFrameSize                               = guid{0x1652c33d, 0xd6b2, 0x4012, [8]byte{0xb8, 0x34, 0x72, 0x03, 0x08, 0x49, 0xa3, 0x7d}}
	mfMTFrameRate                               = guid{0xc459a2e8, 0x3d2c, 0x4e44, [8]byte{0xb1, 0x32, 0xfe, 0xe5, 0x15, 0x6c, 0x7b, 0xb0}}
	mfMTPixelAspectRatio                        = guid{0xc6376a1e, 0x8d0a, 0x4027, [8]byte{0xbe, 0x45, 0x6d, 0x9a, 0x0a, 0xd3, 0x9b, 0xb6}}
	mfMTDefaultStride                           = guid{0x644b4e48, 0x1e02, 0x4516, [8]byte{0xb0, 0xeb, 0xc0, 0x1c, 0xa9, 0xd4, 0x9a, 0xc6}}
	mfMTVideoRotation                           = guid{0xc380465d, 0x2271, 0x428c, [8]byte{0x9b, 0x83, 0xec, 0xea, 0x3b, 0x4a, 0x85, 0xc1}}
	mfMTMinimumDisplayAperture                  = guid{0xd7388766, 0x18fe, 0x48c6, [8]byte{0xa1, 0x77, 0xee, 0x89, 0x48, 0x67, 0xc8, 0xc4}}
	mfMTYUVMatrix                               = guid{0x3e23d450, 0x2c75, 0x4d25, [8]byte{0xa0, 0x0e, 0xb9, 0x16, 0x70, 0xd1, 0x23, 0x27}}
	mfMTVideoNominalRange                       = guid{0xc21b8ee5, 0xb956, 0x4071, [8]byte{0x8d, 0xaf, 0x32, 0x5e, 0xdf, 0x5c, 0xab, 0x11}}
	mfPDDuration                                = guid{0x6c990d33, 0xbb8e, 0x477a, [8]byte{0x85, 0x98, 0x0d, 0x5d, 0x96, 0xfc, 0xd8, 0x8a}}
	mfMediaTypeVideo                            = guid{0x73646976, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	mfVideoFormatNV12                           = guid{0x3231564e, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	iidIMF2DBuffer                              = guid{0x7dc9d5f9, 0x9ed9, 0x44ec, [8]byte{0x9b, 0xbf, 0x06, 0x00, 0xbb, 0x58, 0x9f, 0xbb}}
	iidIMF2DBuffer2                             = guid{0x33ae5ea6, 0x4316, 0x436f, [8]byte{0x8d, 0xdd, 0xd7, 0x3d, 0x22, 0xf8, 0x29, 0xec}}
	guidNull                                    = guid{}
)

// The methods of the interfaces, by their places in the vtables.
const (
	attrGetUINT32 = 7
	attrGetUINT64 = 8
	attrGetBlob   = 15
	attrSetUINT64 = 22
	attrSetGUID   = 24

	readerSetStreamSelection        = 4
	readerGetNativeMediaType        = 5
	readerGetCurrentMediaType       = 6
	readerSetCurrentMediaType       = 7
	readerSetCurrentPosition        = 8
	readerReadSample                = 9
	readerGetPresentationAttribute  = 12
	sampleConvertToContiguousBuffer = 41
	bufferLock                      = 3
	bufferUnlock                    = 4
	bufferGetCurrentLength          = 5
	buffer2DLock2D                  = 3
	buffer2DUnlock2D                = 4
	buffer2DLock2DSize              = 10 // IMF2DBuffer2, after IMF2DBuffer's seven

	mf2DBufferLockRead = 1 // MF2DBuffer_LockFlags_Read
)

const (
	mfFirstVideoStream = 0xfffffffc // MF_SOURCE_READER_FIRST_VIDEO_STREAM
	mfAllStreams       = 0xfffffffe // MF_SOURCE_READER_ALL_STREAMS
	mfMediaSource      = 0xffffffff // MF_SOURCE_READER_MEDIASOURCE

	mfReaderError       = 0x1 // MF_SOURCE_READERF_ERROR
	mfReaderEndOfStream = 0x2 // MF_SOURCE_READERF_ENDOFSTREAM

	vtI8  = 20
	vtUI8 = 21
)

// propVariant is a PROPVARIANT holding a 64-bit integer.
type propVariant struct {
	vt      uint16
	_, _, _ uint16
	val     int64
	_       int64
}

// mfReader reads a video stream with an IMFSourceReader.
type mfReader struct {
	reader uintptr
	inf    readerInfo
	// w and h are the size the reader decodes at.
	w, h int
	// cur is the sample frame returned last, held, curPTS when it starts;
	// next the one read after it, held back as it starts after the time
	// asked for. ended says the stream ended.
	cur, next       uintptr
	curPTS, nextPTS time.Duration
	positioned      bool
	// origin is when the stream's first picture starts as the reader
	// tells it, which counts as 0: Windows on Arm's MPEG-4 reader ignores
	// edit lists, and an H.264 stream with B-frames starts as late as
	// they reorder (two frames, as x264 writes them).
	origin       time.Duration
	given, ended bool
}

// comThread runs the calling goroutine on its thread, in COM's
// multithreaded apartment, until the function it returns.
func comThread() func() {
	runtime.LockOSThread()
	procCoInitializeEx.Call(0, 0) // COINIT_MULTITHREADED; S_FALSE or a mode taken already are fine
	return runtime.UnlockOSThread
}

func hrError(what string, hr uintptr) error {
	return fmt.Errorf("video: %s: %#x", what, uint32(hr))
}

func newFrameReader(path string) (frameReader, error) {
	if err := loadMediaFoundation(); err != nil {
		return nil, err
	}
	for _, p := range []*syscall.LazyProc{procMFCreateSourceReaderFromURL, procMFCreateMediaType} {
		if err := p.Find(); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
		}
	}
	defer comThread()()
	var attrs uintptr
	if hr, _, _ := procMFCreateAttributes.Call(uintptr(unsafe.Pointer(&attrs)), 1); failed(hr) {
		return nil, hrError("MFCreateAttributes", hr)
	}
	defer free(&attrs)
	call(attrs, attrSetUINT32, uintptr(unsafe.Pointer(&mfSourceReaderEnableAdvancedVideoProcessing)), 1)
	url, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	r := &mfReader{}
	if hr, _, _ := procMFCreateSourceReaderFromURL.Call(uintptr(unsafe.Pointer(url)), attrs, uintptr(unsafe.Pointer(&r.reader))); failed(hr) {
		return nil, hrError("cannot open "+path, hr)
	}
	call(r.reader, readerSetStreamSelection, mfAllStreams, 0)
	if hr := call(r.reader, readerSetStreamSelection, mfFirstVideoStream, 1); failed(hr) {
		r.close()
		return nil, errors.New("video: no video track in " + path)
	}
	var native uintptr
	if hr := call(r.reader, readerGetNativeMediaType, mfFirstVideoStream, 0, uintptr(unsafe.Pointer(&native))); failed(hr) {
		r.close()
		return nil, errors.New("video: no video track in " + path)
	}
	var size, rate uint64
	call(native, attrGetUINT64, uintptr(unsafe.Pointer(&mfMTFrameSize)), uintptr(unsafe.Pointer(&size)))
	r.inf.w, r.inf.h = int(size>>32), int(uint32(size))
	// Decoders pad pictures to whole macroblocks (1088 lines for 1080):
	// the aperture is what shows.
	var area [4]int32 // MFVideoArea: OffsetX, OffsetY, then cx and cy
	var n uint32
	if hr := call(native, attrGetBlob, uintptr(unsafe.Pointer(&mfMTMinimumDisplayAperture)), uintptr(unsafe.Pointer(&area[0])), unsafe.Sizeof(area), uintptr(unsafe.Pointer(&n))); !failed(hr) && area[2] > 0 && area[3] > 0 {
		r.inf.w, r.inf.h = int(area[2]), int(area[3])
	}
	if hr := call(native, attrGetUINT64, uintptr(unsafe.Pointer(&mfMTFrameRate)), uintptr(unsafe.Pointer(&rate))); !failed(hr) && uint32(rate) != 0 {
		r.inf.fps = float64(rate>>32) / float64(uint32(rate))
	}
	var rot uint32
	if hr := call(native, attrGetUINT32, uintptr(unsafe.Pointer(&mfMTVideoRotation)), uintptr(unsafe.Pointer(&rot))); !failed(hr) {
		// How far the stored picture is turned counterclockwise from
		// upright: as far as Reader turns it clockwise to show it (a
		// display matrix turning a quarter counterclockwise is 270).
		r.inf.rotation = int(rot) % 360
	}
	free(&native)
	var pv propVariant
	if hr := call(r.reader, readerGetPresentationAttribute, mfMediaSource, uintptr(unsafe.Pointer(&mfPDDuration)), uintptr(unsafe.Pointer(&pv))); !failed(hr) && pv.vt == vtUI8 {
		r.inf.duration = time.Duration(pv.val) * 100
	}
	procPropVariantClear.Call(uintptr(unsafe.Pointer(&pv)))
	r.origin = r.firstPTS()
	if r.inf.w <= 0 || r.inf.h <= 0 {
		r.close()
		return nil, errors.New("video: the video track of " + path + " has no size")
	}
	return r, nil
}

func (r *mfReader) info() readerInfo { return r.inf }

// firstPTS is when the stream's first picture starts, as the reader tells
// it: of its first sample as stored, which is a keyframe, the first
// picture shown, read before anything is decoded. The reader reads from
// its start again after.
func (r *mfReader) firstPTS() time.Duration {
	var stream, flags uint32
	var ts int64
	var sample uintptr
	for range 8 {
		hr := call(r.reader, readerReadSample, mfFirstVideoStream, 0, uintptr(unsafe.Pointer(&stream)), uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&ts)), uintptr(unsafe.Pointer(&sample)))
		if failed(hr) || flags&(mfReaderError|mfReaderEndOfStream) != 0 {
			break
		}
		if sample != 0 {
			free(&sample)
			if ts > 0 && ts < int64(time.Second/100) {
				return time.Duration(ts) * 100
			}
			break
		}
	}
	return 0
}

// output has the reader decode NV12 at w×h.
func (r *mfReader) output(w, h int) error {
	var mt uintptr
	if hr, _, _ := procMFCreateMediaType.Call(uintptr(unsafe.Pointer(&mt))); failed(hr) {
		return hrError("MFCreateMediaType", hr)
	}
	defer free(&mt)
	call(mt, attrSetGUID, uintptr(unsafe.Pointer(&mfMTMajorType)), uintptr(unsafe.Pointer(&mfMediaTypeVideo)))
	call(mt, attrSetGUID, uintptr(unsafe.Pointer(&mfMTSubtype)), uintptr(unsafe.Pointer(&mfVideoFormatNV12)))
	call(mt, attrSetUINT64, uintptr(unsafe.Pointer(&mfMTFrameSize)), uintptr(uint64(w)<<32|uint64(h)))
	call(mt, attrSetUINT64, uintptr(unsafe.Pointer(&mfMTPixelAspectRatio)), uintptr(uint64(1)<<32|1))
	if hr := call(r.reader, readerSetCurrentMediaType, mfFirstVideoStream, 0, mt); failed(hr) {
		return hrError("the system cannot decode the video to NV12", hr)
	}
	r.w, r.h = w, h
	return nil
}

func (r *mfReader) frame(t time.Duration, w, h int) (*ui.YUVImage, time.Duration, error) {
	defer comThread()()
	// Decoded at the stream's size, which Reader scales: the video
	// processor's resizing gave black pictures, scaling a turned stream.
	w, h = r.inf.w, r.inf.h
	if w != r.w || h != r.h {
		r.drop()
		if err := r.output(w, h); err != nil {
			return nil, 0, err
		}
		r.positioned = false
	}
	if !r.positioned || (r.cur != 0 && (t < r.curPTS || t > r.curPTS+farAhead)) || (r.cur == 0 && r.given) {
		if err := r.seek(t); err != nil {
			return nil, 0, err
		}
	}
	moved := false
	for {
		if r.next == 0 && !r.ended {
			var stream, flags uint32
			var ts int64
			if hr := call(r.reader, readerReadSample, mfFirstVideoStream, 0, uintptr(unsafe.Pointer(&stream)), uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&ts)), uintptr(unsafe.Pointer(&r.next))); failed(hr) || flags&mfReaderError != 0 {
				return nil, 0, hrError("the system cannot decode the video", hr)
			}
			if flags&mfReaderEndOfStream != 0 && r.next == 0 {
				r.ended = true
			} else if r.next == 0 {
				continue // a gap, or a change of type
			}
			r.nextPTS = time.Duration(ts)*100 - r.origin
		}
		if r.next == 0 || (r.cur != 0 && r.nextPTS > t) {
			break
		}
		if r.cur != 0 {
			free(&r.cur)
		}
		r.cur, r.curPTS, r.next = r.next, r.nextPTS, 0
		moved = true
	}
	if r.cur == 0 {
		return nil, 0, errors.New("video: no picture at " + t.String())
	}
	if !moved && r.given {
		return nil, r.curPTS, nil
	}
	img, err := r.copySample(r.cur)
	if err != nil {
		return nil, 0, err
	}
	r.given = true
	return img, r.curPTS, nil
}

// seek has the reader read from the keyframe before t.
func (r *mfReader) seek(t time.Duration) error {
	r.drop()
	pos := t + r.origin
	if d := r.inf.duration; d > 0 && pos >= d {
		// Within the stream, which the origin may push t past.
		pos = max(0, d-time.Second/10)
	}
	pv := propVariant{vt: vtI8, val: int64(pos / 100)}
	if hr := call(r.reader, readerSetCurrentPosition, uintptr(unsafe.Pointer(&guidNull)), uintptr(unsafe.Pointer(&pv))); failed(hr) {
		return hrError("the system cannot seek in the video", hr)
	}
	r.positioned, r.ended, r.given = true, false, false
	return nil
}

// copySample copies the NV12 planes of a sample into memory.
func (r *mfReader) copySample(sample uintptr) (*ui.YUVImage, error) {
	var buf uintptr
	if hr := call(sample, sampleConvertToContiguousBuffer, uintptr(unsafe.Pointer(&buf))); failed(hr) {
		return nil, hrError("cannot read the picture", hr)
	}
	defer free(&buf)
	// length is how many bytes from data the planes may take: of the
	// buffer's 2D layout, whose rows are pitch apart and may be padded, or
	// of its contiguous one, whose rows are as long as its default stride.
	var length uint32
	var data uintptr
	var pitch int32
	var b2 uintptr
	if hr := call(buf, comQueryInterface, uintptr(unsafe.Pointer(&iidIMF2DBuffer2)), uintptr(unsafe.Pointer(&b2))); !failed(hr) && b2 != 0 {
		defer free(&b2)
		var start uintptr
		if hr := call(b2, buffer2DLock2DSize, mf2DBufferLockRead, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&pitch)), uintptr(unsafe.Pointer(&start)), uintptr(unsafe.Pointer(&length))); failed(hr) {
			return nil, hrError("cannot read the picture", hr)
		}
		defer call(b2, buffer2DUnlock2D)
		if data >= start {
			length -= uint32(data - start)
		}
	} else if hr := call(buf, comQueryInterface, uintptr(unsafe.Pointer(&iidIMF2DBuffer)), uintptr(unsafe.Pointer(&b2))); !failed(hr) && b2 != 0 {
		defer free(&b2)
		if hr := call(b2, buffer2DLock2D, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&pitch))); failed(hr) {
			return nil, hrError("cannot read the picture", hr)
		}
		defer call(b2, buffer2DUnlock2D)
		// The length of its 2D layout is not told: as many rows as the
		// picture, which a decoder padding them still has.
		length = 0
	} else {
		call(buf, bufferGetCurrentLength, uintptr(unsafe.Pointer(&length)))
		var max, cur uint32
		if hr := call(buf, bufferLock, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&max)), uintptr(unsafe.Pointer(&cur))); failed(hr) {
			return nil, hrError("cannot read the picture", hr)
		}
		defer call(buf, bufferUnlock)
		pitch = int32(r.w)
		var mt uintptr
		if hr := call(r.reader, readerGetCurrentMediaType, mfFirstVideoStream, uintptr(unsafe.Pointer(&mt))); !failed(hr) {
			var s uint32
			if hr := call(mt, attrGetUINT32, uintptr(unsafe.Pointer(&mfMTDefaultStride)), uintptr(unsafe.Pointer(&s))); !failed(hr) && int32(s) > 0 {
				pitch = int32(s)
			}
			free(&mt)
		}
	}
	w, h := r.w, r.h
	if pitch < int32(w) || data == 0 {
		return nil, errors.New("video: a picture of a layout not known")
	}
	// The chroma follows the luma's rows, as many as the buffer holds:
	// decoders may pad them to a multiple of 16.
	rows := h
	if length > 0 {
		rows = max(h, int(int64(length)*2/3/int64(pitch)))
	}
	cw, ch := (w+1)/2, (h+1)/2
	need := int(pitch)*rows + int(pitch)*(ch-1) + 2*cw
	if length > 0 && need > int(length) {
		rows = h // a tight buffer
		need = int(pitch)*rows + int(pitch)*(ch-1) + 2*cw
		if need > int(length) {
			return nil, errors.New("video: a picture smaller than its size")
		}
	}
	src := unsafe.Slice((*byte)(cptr(data)), need)
	img := newNV12(w, h, ui.BT709, false)
	if mt := r.currentType(); mt != 0 {
		var m, nr uint32
		if hr := call(mt, attrGetUINT32, uintptr(unsafe.Pointer(&mfMTYUVMatrix)), uintptr(unsafe.Pointer(&m))); !failed(hr) {
			switch m {
			case 2: // MFVideoTransferMatrix_BT601
				img.Matrix = ui.BT601
			case 4, 5: // BT2020
				img.Matrix = ui.BT2020
			}
		} else if h < 720 {
			img.Matrix = ui.BT601
		}
		if hr := call(mt, attrGetUINT32, uintptr(unsafe.Pointer(&mfMTVideoNominalRange)), uintptr(unsafe.Pointer(&nr))); !failed(hr) {
			img.FullRange = nr == 1 // MFNominalRange_0_255
		}
		free(&mt)
	}
	for y := range h {
		copy(img.Planes[0][y*img.Strides[0]:][:w], src[y*int(pitch):][:w])
	}
	chroma := int(pitch) * rows
	for y := range ch {
		copy(img.Planes[1][y*img.Strides[1]:][:2*cw], src[chroma+y*int(pitch):][:2*cw])
	}
	return img, nil
}

// currentType is the reader's output media type, held, or 0.
func (r *mfReader) currentType() uintptr {
	var mt uintptr
	if hr := call(r.reader, readerGetCurrentMediaType, mfFirstVideoStream, uintptr(unsafe.Pointer(&mt))); failed(hr) {
		return 0
	}
	return mt
}

// drop lets go of the samples the reader holds.
func (r *mfReader) drop() {
	free(&r.cur)
	free(&r.next)
}

func (r *mfReader) close() error {
	defer comThread()()
	r.drop()
	free(&r.reader)
	return nil
}
