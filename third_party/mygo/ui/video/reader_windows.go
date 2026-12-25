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
// video processing (using DXVA hardware transforms on the Reader's own
// D3D11 video device, unless ReaderOptions.Software), at the stream's
// size; copySample scales directly
// out of the locked buffer when smaller pictures are asked for. A frame
// asked for after the last reads on from it; one before it, or far after,
// sets the reader's position there, which goes to the keyframe before,
// and reads on to it. The stream's MF_MT_VIDEO_ROTATION says how Reader
// turns them upright.

var (
	mfreadwrite = syscall.NewLazyDLL(device.SystemDir() + `\mfreadwrite.dll`)

	procMFCreateSourceReaderFromURL = mfreadwrite.NewProc("MFCreateSourceReaderFromURL")
	procMFCreateMediaType           = mfplat.NewProc("MFCreateMediaType")
	procPropVariantClear            = ole32.NewProc("PropVariantClear")
)

var (
	mfSourceReaderEnableAdvancedVideoProcessing = guid{0x0f81da2c, 0xb537, 0x4672, [8]byte{0xa8, 0xb2, 0xa6, 0x81, 0xb1, 0x73, 0x07, 0xa3}}
	mfReadWriteEnableHardwareTransforms         = guid{0xa634a91c, 0x822b, 0x41b9, [8]byte{0xa4, 0x94, 0x4d, 0xe4, 0x64, 0x36, 0x12, 0xb0}}
	mfLowLatency                                = guid{0x9c27891a, 0xed7a, 0x40e1, [8]byte{0x88, 0xe8, 0xb2, 0x27, 0x27, 0xa0, 0x24, 0xee}}
	mfSourceReaderD3DManager                    = guid{0xec822da2, 0xe1e9, 0x4b29, [8]byte{0xa0, 0xd8, 0x56, 0x3c, 0x71, 0x9f, 0x52, 0x69}}
	mfSampleExtensionCleanPoint                 = guid{0x9cdf01d8, 0xa0f0, 0x43ba, [8]byte{0xb0, 0x77, 0xea, 0xa0, 0x6c, 0xbd, 0x72, 0x8a}}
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
	mfMTMPEG2Profile                            = guid{0xad76a80b, 0x2d5c, 0x4e0b, [8]byte{0xb3, 0x75, 0x64, 0xe5, 0x20, 0x13, 0x70, 0x36}}
	mfMTMPEGSequenceHeader                      = guid{0x3c036de7, 0x3ad0, 0x4c9e, [8]byte{0x92, 0x16, 0xee, 0x6d, 0x6a, 0xc2, 0x1c, 0xb3}}
	mfPDDuration                                = guid{0x6c990d33, 0xbb8e, 0x477a, [8]byte{0x85, 0x98, 0x0d, 0x5d, 0x96, 0xfc, 0xd8, 0x8a}}
	mfMediaTypeVideo                            = guid{0x73646976, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	mfVideoFormatNV12                           = guid{0x3231564e, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	mfVideoFormatH264                           = guid{0x34363248, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	mfVideoFormatH264ES                         = guid{0x3f40f4f0, 0x5622, 0x4ff8, [8]byte{0xb6, 0xd8, 0xa1, 0x7a, 0x58, 0x4b, 0xee, 0x5e}}
	mfVideoFormatAVC1                           = guid{0x31435641, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	mfVideoFormatAVC1Lower                      = guid{0x31637661, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	mfVideoFormatAVC3Lower                      = guid{0x33637661, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	iidIMF2DBuffer                              = guid{0x7dc9d5f9, 0x9ed9, 0x44ec, [8]byte{0x9b, 0xbf, 0x06, 0x00, 0xbb, 0x58, 0x9f, 0xbb}}
	iidIMF2DBuffer2                             = guid{0x33ae5ea6, 0x4316, 0x436f, [8]byte{0x8d, 0xdd, 0xd7, 0x3d, 0x22, 0xf8, 0x29, 0xec}}
	guidNull                                    = guid{}
)

// The methods of the interfaces, by their places in the vtables.
const (
	attrGetUINT32   = 7
	attrGetUINT64   = 8
	attrGetGUID     = 10
	attrGetBlobSize = 14
	attrGetBlob     = 15
	attrSetUINT64   = 22
	attrSetGUID     = 24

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

	mfReaderError                   = 0x1  // MF_SOURCE_READERF_ERROR
	mfReaderEndOfStream             = 0x2  // MF_SOURCE_READERF_ENDOFSTREAM
	mfReaderCurrentMediaTypeChanged = 0x20 // MF_SOURCE_READERF_CURRENTMEDIATYPECHANGED

	// maxEmptyReads bounds consecutive ReadSample calls that return S_OK
	// with neither a sample nor ENDOFSTREAM, guarding against broken MFTs.
	maxEmptyReads = 256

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
	path   string
	reader uintptr
	inf    readerInfo
	// software decodes without a Direct3D device or hardware transforms.
	// d3d is the device the reader decodes on otherwise, its own, made
	// when it first decodes; parent is the reader whose device a reader
	// for keyframes borrows.
	software bool
	d3d      *d3dDevice
	parent   *mfReader
	// w and h are the aperture size of the pictures; codedH is the buffer's
	// luma row count (macroblock-padded, e.g. 1088 for 1080) where chroma
	// begins.
	w, h, codedH int
	// videoProc says MF_SOURCE_READER_ENABLE_ADVANCED_VIDEO_PROCESSING is on;
	// decoding says r.reader has been opened with a decoder (lazy on first Frame).
	videoProc, decoding bool
	// matrix, fullRange and defaultStride are cached from the current
	// output media type so copySample avoids a COM query every frame.
	matrix        ui.YUVMatrix
	fullRange     bool
	defaultStride int32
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
	// keyPTS holds the presentation times of the stream's keyframes
	// (relative to origin), populated lazily on the first forward jump
	// so frame never seeks backwards into a GOP it already decoded.
	keyScanned bool
	keyPTS     []time.Duration
}

// d3dDevice is a Direct3D 11 video device and the multithread-protected
// IMFDXGIDeviceManager that hands it to Media Foundation, for a Source
// Reader to decode in hardware through DXVA.
//
// Each Reader has its own, as each player's media engine has (mf_windows.go):
// a device one process shares makes the readers of every goroutine take
// turns on it, and when the GPU resets, which removes the device, every
// one of them reads from a removed device at once; a Reader's own device
// it finds removed alone, and replaces. Making one takes milliseconds,
// next to the decoder Media Foundation starts for each Reader anyway.
type d3dDevice struct {
	dev, ctx, mt, mgr uintptr
}

// newD3DDevice makes a device for decoding video, or returns nil where
// Direct3D 11 cannot make one, to decode without.
func newD3DDevice() *d3dDevice {
	if err := procMFCreateDXGIDeviceManager.Find(); err != nil {
		return nil
	}
	d := &d3dDevice{}
	var err error
	if d.dev, d.ctx, _, err = device.NewForVideo(); err != nil {
		return nil
	}
	if !failed(call(d.dev, comQueryInterface, uintptr(unsafe.Pointer(&iidID3D10Multithread)), uintptr(unsafe.Pointer(&d.mt)))) && d.mt != 0 {
		call(d.mt, multithreadSetProtected, 1)
	}
	var token uint32
	if hr, _, _ := procMFCreateDXGIDeviceManager.Call(uintptr(unsafe.Pointer(&token)), uintptr(unsafe.Pointer(&d.mgr))); failed(hr) || d.mgr == 0 {
		d.release()
		return nil
	}
	if hr := call(d.mgr, managerResetDevice, d.dev, uintptr(token)); failed(hr) {
		d.release()
		return nil
	}
	return d
}

// removed is the device's GetDeviceRemovedReason: S_OK while it works, a
// failure (DXGI_ERROR_DEVICE_REMOVED, _RESET, _HUNG and others) once the
// GPU was reset or removed, after which it decodes nothing right again.
func (d *d3dDevice) removed() uintptr {
	const getDeviceRemovedReason = 39 // ID3D11Device
	return call(d.dev, getDeviceRemovedReason)
}

// release lets go of the device; the Source Readers made on it hold it
// until they are freed.
func (d *d3dDevice) release() {
	free(&d.mgr)
	free(&d.mt)
	free(&d.ctx)
	free(&d.dev)
}

// deviceLostHR reports the failures a call gives when the GPU it decodes
// on was reset or removed.
func deviceLostHR(hr uintptr) bool {
	switch uint32(hr) {
	case 0x887a0005, // DXGI_ERROR_DEVICE_REMOVED
		0x887a0006, // DXGI_ERROR_DEVICE_HUNG
		0x887a0007, // DXGI_ERROR_DEVICE_RESET
		0x887a0020, // DXGI_ERROR_DRIVER_INTERNAL_ERROR
		0x88760870: // D3DDDIERR_DEVICEREMOVED
		return true
	}
	return false
}

// owner is the reader whose device r decodes on: its parent's, for a
// reader of keyframes.
func (r *mfReader) owner() *mfReader {
	if r.parent != nil {
		return r.parent
	}
	return r
}

// manager is the IMFDXGIDeviceManager of the device r decodes on, made
// now if there is none, or replacing one removed; 0 to decode without
// one, in software or where Direct3D 11 makes no device.
func (r *mfReader) manager() uintptr {
	o := r.owner()
	if o.software {
		return 0
	}
	if o.d3d != nil && failed(o.d3d.removed()) {
		o.lose()
	}
	if o.d3d == nil {
		o.d3d = newD3DDevice()
	}
	if o.d3d == nil {
		return 0
	}
	return o.d3d.mgr
}

// lostDevice returns an error wrapping ErrDeviceLost if the device r
// decodes on was removed, or hr is a failure that says it was, having
// let go of the device and the decoder on it, which the next frame makes
// again; nil otherwise.
func (r *mfReader) lostDevice(hr uintptr) error {
	o := r.owner()
	if o.d3d == nil {
		return nil
	}
	reason := o.d3d.removed()
	if !failed(reason) {
		if !deviceLostHR(hr) {
			return nil
		}
		reason = hr
	}
	o.lose()
	return fmt.Errorf("%w: %#x", ErrDeviceLost, uint32(reason))
}

// lose lets go of r's device, removed, and of its decoder on it, for
// frame to open a decoder again, on a new device, and seek.
func (r *mfReader) lose() {
	r.drop()
	if r.decoding {
		free(&r.reader)
		r.decoding = false
	}
	r.w, r.h = 0, 0
	r.positioned, r.given, r.ended = false, false, false
	if r.d3d != nil {
		r.d3d.release()
		r.d3d = nil
	}
}

// openSourceReader opens an IMFSourceReader on path. When videoProc is true,
// MF_SOURCE_READER_ENABLE_ADVANCED_VIDEO_PROCESSING is enabled for formats
// whose decoder does not output NV12 directly (such as 10-bit P010 or YUY2).
// Unless r decodes in software, hardware transforms are enabled and its
// D3D11 DXGI device manager is attached so Media Foundation can use DXVA
// hardware decoding.
func (r *mfReader) openSourceReader(lowLatency, videoProc bool) (uintptr, error) {
	path := r.path
	software := r.owner().software
	url, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	tryOpen := func(mgr uintptr) (uintptr, uintptr) {
		var attrs uintptr
		if hr, _, _ := procMFCreateAttributes.Call(uintptr(unsafe.Pointer(&attrs)), 4); failed(hr) {
			return 0, hr
		}
		defer free(&attrs)
		if videoProc {
			call(attrs, attrSetUINT32, uintptr(unsafe.Pointer(&mfSourceReaderEnableAdvancedVideoProcessing)), 1)
		}
		if !software {
			call(attrs, attrSetUINT32, uintptr(unsafe.Pointer(&mfReadWriteEnableHardwareTransforms)), 1)
		}
		if lowLatency {
			call(attrs, attrSetUINT32, uintptr(unsafe.Pointer(&mfLowLatency)), 1)
		}
		if mgr != 0 {
			call(attrs, attrSetUnknown, uintptr(unsafe.Pointer(&mfSourceReaderD3DManager)), mgr)
		}
		var sr uintptr
		hr, _, _ := procMFCreateSourceReaderFromURL.Call(uintptr(unsafe.Pointer(url)), attrs, uintptr(unsafe.Pointer(&sr)))
		return sr, hr
	}
	if !software {
		if mgr := r.manager(); mgr != 0 {
			if sr, hr := tryOpen(mgr); !failed(hr) && sr != 0 {
				return sr, nil
			}
		}
	}
	sr, hr := tryOpen(0)
	if failed(hr) {
		return 0, hrError("cannot open "+path, hr)
	}
	return sr, nil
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

func newFrameReader(path string, o ReaderOptions) (frameReader, error) {
	if err := loadMediaFoundation(); err != nil {
		return nil, err
	}
	for _, p := range []*syscall.LazyProc{procMFCreateSourceReaderFromURL, procMFCreateMediaType} {
		if err := p.Find(); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
		}
	}
	defer comThread()()
	url, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	// Open a lightweight demuxer-only reader for probing metadata and
	// firstPTS so NewReader + Size/Duration/Keyframes never pays decoder
	// startup cost and firstPTS reads the stored first sample cleanly.
	var sr uintptr
	if hr, _, _ := procMFCreateSourceReaderFromURL.Call(uintptr(unsafe.Pointer(url)), 0, uintptr(unsafe.Pointer(&sr))); failed(hr) {
		return nil, hrError("cannot open "+path, hr)
	}
	r := &mfReader{path: path, reader: sr, software: o.Software}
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
	if err := checkUnsupportedVideoType(native, path); err != nil {
		free(&native)
		r.close()
		return nil, err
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

// output configures the reader to decode NV12. The first call upgrades
// the probe-only reader to a hardware-accelerated decoder; without video
// processing the decoder outputs NV12 directly with zero extra copy, and
// if the format needs color conversion (e.g. 10-bit P010 or YUY2), the
// reader reopens with advanced video processing enabled.
func (r *mfReader) output(w, h int) error {
	reopen := func(videoProc bool) error {
		sr, err := r.openSourceReader(false, videoProc)
		if err != nil {
			return err
		}
		call(sr, readerSetStreamSelection, mfAllStreams, 0)
		if hr := call(sr, readerSetStreamSelection, mfFirstVideoStream, 1); failed(hr) {
			free(&sr)
			return hrError("no video track in "+r.path, hr)
		}
		r.drop()
		free(&r.reader)
		r.reader = sr
		r.videoProc = videoProc
		r.decoding = true
		return nil
	}
	if !r.decoding {
		if err := reopen(false); err != nil {
			return err
		}
	}
	setNV12 := func(withSize bool) uintptr {
		var mt uintptr
		if hr, _, _ := procMFCreateMediaType.Call(uintptr(unsafe.Pointer(&mt))); failed(hr) {
			return hr
		}
		defer free(&mt)
		call(mt, attrSetGUID, uintptr(unsafe.Pointer(&mfMTMajorType)), uintptr(unsafe.Pointer(&mfMediaTypeVideo)))
		call(mt, attrSetGUID, uintptr(unsafe.Pointer(&mfMTSubtype)), uintptr(unsafe.Pointer(&mfVideoFormatNV12)))
		if withSize {
			call(mt, attrSetUINT64, uintptr(unsafe.Pointer(&mfMTFrameSize)), uintptr(uint64(w)<<32|uint64(h)))
			call(mt, attrSetUINT64, uintptr(unsafe.Pointer(&mfMTPixelAspectRatio)), uintptr(uint64(1)<<32|1))
		}
		return call(r.reader, readerSetCurrentMediaType, mfFirstVideoStream, 0, mt)
	}
	hr := setNV12(r.videoProc)
	if failed(hr) && !r.videoProc {
		if err := reopen(true); err != nil {
			return err
		}
		hr = setNV12(true)
	}
	if failed(hr) {
		return hrError("the system cannot decode the video to NV12", hr)
	}
	r.w, r.h = w, h
	r.readOutputInfo()
	return nil
}

// readOutputInfo caches coded height, color matrix, nominal range and
// default stride from the reader's current output media type.
func (r *mfReader) readOutputInfo() {
	r.codedH = r.h
	r.matrix = ui.BT709
	r.fullRange = false
	r.defaultStride = int32(r.w)
	mt := r.currentType()
	if mt == 0 {
		if r.h < 720 {
			r.matrix = ui.BT601
		}
		return
	}
	defer free(&mt)
	var size uint64
	if hr := call(mt, attrGetUINT64, uintptr(unsafe.Pointer(&mfMTFrameSize)), uintptr(unsafe.Pointer(&size))); !failed(hr) {
		if ch := int(uint32(size)); ch >= r.h {
			r.codedH = ch
		}
	}
	var m, nr, s uint32
	if hr := call(mt, attrGetUINT32, uintptr(unsafe.Pointer(&mfMTYUVMatrix)), uintptr(unsafe.Pointer(&m))); !failed(hr) {
		switch m {
		case 2: // MFVideoTransferMatrix_BT601
			r.matrix = ui.BT601
		case 4, 5: // BT2020
			r.matrix = ui.BT2020
		}
	} else if r.h < 720 {
		r.matrix = ui.BT601
	}
	if hr := call(mt, attrGetUINT32, uintptr(unsafe.Pointer(&mfMTVideoNominalRange)), uintptr(unsafe.Pointer(&nr))); !failed(hr) {
		r.fullRange = nr == 1 // MFNominalRange_0_255
	}
	if hr := call(mt, attrGetUINT32, uintptr(unsafe.Pointer(&mfMTDefaultStride)), uintptr(unsafe.Pointer(&s))); !failed(hr) && int32(s) > 0 {
		r.defaultStride = int32(s)
	}
}

func (r *mfReader) frame(t time.Duration, dw, dh int) (*ui.YUVImage, time.Duration, error) {
	defer comThread()()
	// A device removed since the last picture, decoding none: decode on a
	// new one.
	if o := r.owner(); o.d3d != nil && failed(o.d3d.removed()) {
		r.lose()
	}
	// Decoded at the stream's size and downsampled directly in copySample:
	// the video processor's resizing gave black pictures scaling a turned
	// stream, and decoding at native size avoids scaling skipped frames.
	w, h := r.inf.w, r.inf.h
	if w != r.w || h != r.h {
		r.drop()
		if err := r.output(w, h); err != nil {
			return nil, 0, err
		}
		r.positioned = false
	}
	if r.shouldSeek(t) {
		if err := r.seek(t); err != nil {
			return nil, 0, err
		}
	}
	moved := false
	emptyReads := 0
	for {
		if r.next == 0 && !r.ended {
			var stream, flags uint32
			var ts int64
			if hr := call(r.reader, readerReadSample, mfFirstVideoStream, 0, uintptr(unsafe.Pointer(&stream)), uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&ts)), uintptr(unsafe.Pointer(&r.next))); failed(hr) || flags&mfReaderError != 0 {
				if err := r.lostDevice(hr); err != nil {
					return nil, 0, err
				}
				return nil, 0, hrError("the system cannot decode the video", hr)
			}
			if flags&mfReaderCurrentMediaTypeChanged != 0 {
				r.readOutputInfo()
			}
			if flags&mfReaderEndOfStream != 0 && r.next == 0 {
				r.ended = true
			} else if r.next == 0 {
				emptyReads++
				if emptyReads > maxEmptyReads {
					return nil, 0, errors.New("video: the decoder produced no pictures")
				}
				continue // a gap, or a change of type
			} else {
				emptyReads = 0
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
	img, err := r.copySample(r.cur, dw, dh)
	// A device removed while it decoded or copied the picture may have
	// given one of noise or zeros: it is not given.
	if lost := r.lostDevice(0); lost != nil {
		return nil, 0, lost
	}
	if err != nil {
		return nil, 0, err
	}
	r.given = true
	return img, r.curPTS, nil
}

// shouldSeek reports whether reaching t is faster by seeking than by
// decoding forward from r.curPTS. It avoids seeking backwards into the
// same GOP when keyframes are farther apart than farAhead.
func (r *mfReader) shouldSeek(t time.Duration) bool {
	if !r.positioned || (r.cur == 0 && r.given) {
		return true
	}
	if r.cur == 0 {
		return false
	}
	if t < r.curPTS {
		return true
	}
	const minJumpToCheck = 300 * time.Millisecond
	if t <= r.curPTS+minJumpToCheck {
		return false
	}
	r.ensureKeyIndex()
	if len(r.keyPTS) == 0 {
		return t > r.curPTS+farAhead
	}
	kf := lastKeyAtOrBefore(r.keyPTS, t)
	// Seek only when the keyframe for t is far enough ahead of curPTS
	// that skipping intermediate frames beats the cost of a seek.
	return kf > r.curPTS+250*time.Millisecond
}

// ensureKeyIndex records the presentation timestamps of all keyframes once,
// reading MP4/MOV moov/stss directly in under a millisecond and falling
// back to a compressed IMFSourceReader scan for other containers.
func (r *mfReader) ensureKeyIndex() {
	if r.keyScanned {
		return
	}
	r.keyScanned = true
	if keys, ok := mp4Keyframes(r.path); ok && len(keys) > 0 {
		r.keyPTS = keys
		return
	}
	url, err := syscall.UTF16PtrFromString(r.path)
	if err != nil {
		return
	}
	var src uintptr
	if hr, _, _ := procMFCreateSourceReaderFromURL.Call(uintptr(unsafe.Pointer(url)), 0, uintptr(unsafe.Pointer(&src))); failed(hr) || src == 0 {
		return
	}
	defer free(&src)
	call(src, readerSetStreamSelection, mfAllStreams, 0)
	if hr := call(src, readerSetStreamSelection, mfFirstVideoStream, 1); failed(hr) {
		return
	}
	for {
		var stream, flags uint32
		var ts int64
		var pkt uintptr
		if hr := call(src, readerReadSample, mfFirstVideoStream, 0, uintptr(unsafe.Pointer(&stream)), uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&ts)), uintptr(unsafe.Pointer(&pkt))); failed(hr) || flags&mfReaderError != 0 {
			break
		}
		if flags&mfReaderEndOfStream != 0 && pkt == 0 {
			break
		}
		if pkt == 0 {
			continue
		}
		var clean uint32
		hrClean := call(pkt, attrGetUINT32, uintptr(unsafe.Pointer(&mfSampleExtensionCleanPoint)), uintptr(unsafe.Pointer(&clean)))
		free(&pkt)
		if failed(hrClean) || clean == 0 {
			continue
		}
		at := max(0, time.Duration(ts)*100-r.origin)
		if n := len(r.keyPTS); n == 0 || at > r.keyPTS[n-1] {
			r.keyPTS = append(r.keyPTS, at)
		}
	}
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

// copySample copies the NV12 planes of a sample into memory, downsampling
// directly to dw×dh when smaller than the decoded picture to avoid
// allocating and copying full-resolution planes for thumbnails.
func (r *mfReader) copySample(sample uintptr, dw, dh int) (*ui.YUVImage, error) {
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
		pitch = r.defaultStride
		if pitch <= 0 {
			pitch = int32(r.w)
		}
	}
	w, h := r.w, r.h
	if pitch < int32(w) || data == 0 {
		return nil, errors.New("video: a picture of a layout not known")
	}
	// The chroma follows the luma's rows, as many as the buffer holds:
	// decoders may pad them to a multiple of 16 (e.g. 1088 for 1080).
	rows := max(h, r.codedH)
	if length > 0 {
		rows = max(rows, int(int64(length)*2/3/int64(pitch)))
	}
	cw, ch := (w+1)/2, (h+1)/2
	need := int(pitch)*rows + int(pitch)*(ch-1) + 2*cw
	if length > 0 && need > int(length) {
		rows = max(h, r.codedH)
		need = int(pitch)*rows + int(pitch)*(ch-1) + 2*cw
		if need > int(length) {
			rows = h // a tight buffer
			need = int(pitch)*rows + int(pitch)*(ch-1) + 2*cw
			if need > int(length) {
				return nil, errors.New("video: a picture smaller than its size")
			}
		}
	}
	src := unsafe.Slice((*byte)(cptr(data)), need)
	chroma := int(pitch) * rows
	if dw > 0 && dh > 0 && dw <= w && dh <= h && (dw < w || dh < h) {
		img := newNV12(dw, dh, r.matrix, r.fullRange)
		boxLuma(img.Planes[0], img.Strides[0], dw, dh, src, int(pitch), w, h)
		boxChroma(img.Planes[1], img.Strides[1], (dw+1)/2, (dh+1)/2, src[chroma:], int(pitch), cw, ch)
		return img, nil
	}
	img := newNV12(w, h, r.matrix, r.fullRange)
	for y := range h {
		copy(img.Planes[0][y*img.Strides[0]:][:w], src[y*int(pitch):][:w])
	}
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

func isH264Subtype(sub guid) bool {
	return sub == mfVideoFormatH264 || sub == mfVideoFormatH264ES ||
		sub == mfVideoFormatAVC1 || sub == mfVideoFormatAVC1Lower || sub == mfVideoFormatAVC3Lower
}

// checkUnsupportedVideoType rejects H.264 profiles (10-bit, 4:2:2, 4:4:4) that
// Windows Media Foundation's built-in H.264 decoder does not support and can
// stall indefinitely on during ReadSample.
func checkUnsupportedVideoType(native uintptr, path string) error {
	var sub guid
	if hr := call(native, attrGetGUID, uintptr(unsafe.Pointer(&mfMTSubtype)), uintptr(unsafe.Pointer(&sub))); failed(hr) || !isH264Subtype(sub) {
		return nil
	}
	var prof uint32
	if hr := call(native, attrGetUINT32, uintptr(unsafe.Pointer(&mfMTMPEG2Profile)), uintptr(unsafe.Pointer(&prof))); !failed(hr) && prof != 0 {
		return errUnsupportedWindowsH264(prof)
	}
	var n uint32
	if hr := call(native, attrGetBlobSize, uintptr(unsafe.Pointer(&mfMTMPEGSequenceHeader)), uintptr(unsafe.Pointer(&n))); !failed(hr) && n > 0 && n <= 64<<10 {
		hdr := make([]byte, n)
		var got uint32
		if hr := call(native, attrGetBlob, uintptr(unsafe.Pointer(&mfMTMPEGSequenceHeader)), uintptr(unsafe.Pointer(&hdr[0])), uintptr(len(hdr)), uintptr(unsafe.Pointer(&got))); !failed(hr) && got > 0 {
			if p, ok := h264SequenceHeaderProfile(hdr[:min(int(got), len(hdr))]); ok {
				return errUnsupportedWindowsH264(uint32(p))
			}
		}
	}
	if p, ok := mp4H264Profile(path); ok {
		return errUnsupportedWindowsH264(uint32(p))
	}
	return nil
}

func (r *mfReader) close() error {
	defer comThread()()
	r.drop()
	free(&r.reader)
	if r.d3d != nil {
		r.d3d.release()
		r.d3d = nil
	}
	return nil
}
