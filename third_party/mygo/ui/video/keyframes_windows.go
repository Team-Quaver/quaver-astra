//go:build windows && (amd64 || arm64)

package video

import (
	"errors"
	"syscall"
	"time"
	"unsafe"

	"github.com/egoist/mygo/ui"
)

// Keyframes on Windows: for MP4/MOV files, the sync sample table (stss)
// inside moov gives every keyframe's timestamp in under a millisecond
// without reading video payload bytes; for other containers (MKV, WMV,
// WebM, fragmented MP4), a compressed IMFSourceReader scans packet
// headers for MFSampleExtension_CleanPoint. A dedicated low-latency
// hardware-accelerated IMFSourceReader seeks directly to each keyframe
// and decodes only that picture, leaving r.reader untouched so r.Frame
// continues from where it was afterwards.
func (r *mfReader) keyframes(dw, dh int, fn func(*ui.YUVImage, time.Duration) bool) error {
	defer comThread()()

	// Dedicated low-latency decoded reader so r.reader's state is untouched.
	// Decoded at native size and downsampled directly in copySample (avoiding
	// XVP color-range clamping and rotated-stream artifacts).
	dec, err := r.openKeyframeDecoder()
	if err != nil {
		return err
	}
	defer func() {
		dec.drop()
		free(&dec.reader)
	}()

	originTicks := int64(r.origin / 100)

	decodeAt := func(rawTS int64, emitted int) (*ui.YUVImage, time.Duration, error) {
		if emitted > 0 || rawTS > originTicks+1000 {
			pv := propVariant{vt: vtI8, val: rawTS}
			if hr := call(dec.reader, readerSetCurrentPosition, uintptr(unsafe.Pointer(&guidNull)), uintptr(unsafe.Pointer(&pv))); failed(hr) {
				return nil, 0, hrError("the system cannot seek in the video", hr)
			}
		}
		img, decTS, err := dec.readKeyframeAt(rawTS, dw, dh)
		if err != nil || img == nil {
			return nil, 0, err
		}
		at := max(0, time.Duration(decTS)*100-r.origin)
		return img, at, nil
	}

	// Fast path: MP4/MOV moov/stss index gives every keyframe timestamp
	// without reading compressed payload bytes from disk.
	if keys, ok := mp4Keyframes(r.path); ok && len(keys) > 0 {
		for i, k := range keys {
			rawTS := int64((k + r.origin) / 100)
			img, at, err := decodeAt(rawTS, i)
			if err != nil {
				return err
			}
			if img == nil {
				continue
			}
			if !fn(img, at) {
				return nil
			}
		}
		return nil
	}

	// General path: compressed IMFSourceReader scanning CleanPoint flags.
	url, err := syscall.UTF16PtrFromString(r.path)
	if err != nil {
		return err
	}
	var src uintptr
	if hr, _, _ := procMFCreateSourceReaderFromURL.Call(uintptr(unsafe.Pointer(url)), 0, uintptr(unsafe.Pointer(&src))); failed(hr) {
		return hrError("cannot open "+r.path, hr)
	}
	defer free(&src)
	call(src, readerSetStreamSelection, mfAllStreams, 0)
	if hr := call(src, readerSetStreamSelection, mfFirstVideoStream, 1); failed(hr) {
		return hrError("no video track in "+r.path, hr)
	}

	var haveLast bool
	var lastRawTS int64
	emitted := 0

	for {
		var stream, flags uint32
		var rawTS int64
		var pkt uintptr
		if hr := call(src, readerReadSample, mfFirstVideoStream, 0, uintptr(unsafe.Pointer(&stream)), uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&rawTS)), uintptr(unsafe.Pointer(&pkt))); failed(hr) || flags&mfReaderError != 0 {
			return hrError("cannot read the video", hr)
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
		if haveLast && rawTS <= lastRawTS {
			continue
		}
		img, at, err := decodeAt(rawTS, emitted)
		if err != nil {
			return err
		}
		if img == nil {
			continue
		}
		haveLast = true
		lastRawTS = rawTS
		emitted++
		if !fn(img, at) {
			return nil
		}
	}

	// Fallback if a container never tagged samples with CleanPoint.
	if emitted == 0 {
		for at := time.Duration(0); at < r.inf.duration; at += KeyframeSpacing {
			target := int64((at + r.origin) / 100)
			img, gotAt, err := decodeAt(target, emitted)
			if err != nil {
				return err
			}
			if img == nil {
				continue
			}
			emitted++
			if !fn(img, gotAt) {
				return nil
			}
		}
	}
	return nil
}

// openKeyframeDecoder opens a dedicated low-latency MF reader for
// keyframe decoding at native size, on r's device (or in software, as r).
func (r *mfReader) openKeyframeDecoder() (*mfReader, error) {
	dec := &mfReader{
		path:     r.path,
		inf:      r.inf,
		origin:   r.origin,
		decoding: true,
		parent:   r,
	}
	sr, err := dec.openSourceReader(true, false)
	if err != nil {
		return nil, err
	}
	dec.reader = sr
	call(dec.reader, readerSetStreamSelection, mfAllStreams, 0)
	if hr := call(dec.reader, readerSetStreamSelection, mfFirstVideoStream, 1); failed(hr) {
		free(&dec.reader)
		return nil, hrError("no video track in "+r.path, hr)
	}
	if err := dec.output(r.inf.w, r.inf.h); err != nil {
		free(&dec.reader)
		return nil, err
	}
	return dec, nil
}

// readKeyframeAt reads from dec until the decoded sample at or after
// targetTS (within 100 µs) arrives—on the first ReadSample for closed-GOP
// IDR frames—and copies it directly at dw×dh.
func (r *mfReader) readKeyframeAt(targetTS int64, dw, dh int) (*ui.YUVImage, int64, error) {
	var best uintptr
	var bestTS int64
	defer free(&best)

	emptyReads := 0
	for {
		var stream, flags uint32
		var ts int64
		var sample uintptr
		if hr := call(r.reader, readerReadSample, mfFirstVideoStream, 0, uintptr(unsafe.Pointer(&stream)), uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&ts)), uintptr(unsafe.Pointer(&sample))); failed(hr) || flags&mfReaderError != 0 {
			if err := r.lostDevice(hr); err != nil {
				return nil, 0, err
			}
			return nil, 0, hrError("the system cannot decode the video", hr)
		}
		if flags&mfReaderCurrentMediaTypeChanged != 0 {
			r.readOutputInfo()
		}
		if flags&mfReaderEndOfStream != 0 && sample == 0 {
			break
		}
		if sample == 0 {
			emptyReads++
			if emptyReads > maxEmptyReads {
				return nil, 0, errors.New("video: the decoder produced no pictures")
			}
			continue
		}
		emptyReads = 0
		free(&best)
		best, bestTS = sample, ts
		if ts+1000 >= targetTS {
			break
		}
	}
	if best == 0 {
		return nil, 0, nil
	}
	img, err := r.copySample(best, dw, dh)
	if lost := r.lostDevice(0); lost != nil {
		return nil, 0, lost
	}
	if err != nil {
		return nil, 0, err
	}
	return img, bestTS, nil
}
