//go:build linux && !android && (amd64 || arm64 || loong64)

package video

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/ui"
)

// On Linux, a playbin decodes the pictures, video only, into a bin of
// videoconvert and an appsink taking NV12 at the stream's native size
// (sync=false); sampleImage downscales directly out of the mapped buffer
// when smaller pictures are asked for, avoiding pipeline rebuilds and
// scaling skipped frames. The stream's orientation tag says how Reader
// turns them upright. A frame asked for after the last pulls on from it;
// one before it, or past a later keyframe, seeks there accurately and
// flushing, and pulls from there. The frames' times are of the stream,
// through their segment.

var (
	gstReaderOnce sync.Once
	gstReaderErr  error

	gstParseBinFromDescription func(desc string, ghostUnlinked bool, err *uintptr) uintptr
	gstBinGetByName            func(bin uintptr, name string) uintptr
	gstElementGetState         func(el uintptr, state, pending *int32, timeout uint64) int32
	gstElementGetStaticPad     func(el uintptr, name string) uintptr
	gstPadGetCurrentCaps       func(pad uintptr) uintptr
	gstAppSinkTryPullPreroll   func(sink uintptr, timeout uint64) uintptr
	gstSampleGetSegment        func(sample uintptr) uintptr
	gstSegmentToStreamTime     func(segment uintptr, format int32, position uint64) uint64
	gstTagListGetString        func(list uintptr, tag string, value *uintptr) bool
	// gSignalEmitVideoTags is g_signal_emit_by_name for playbin's
	// get-video-tags action: on Linux's amd64 and arm64 a variadic C
	// function takes its arguments as any other does.
	gSignalEmitVideoTags func(instance uintptr, signal string, stream int32, tags *uintptr)
)

const (
	gstStateChangeFailure = 0
	gstPlayFlagVideo      = 1 << 0
	// gstPlayFlagForceSWDecoders is GST_PLAY_FLAG_FORCE_SW_DECODERS.
	gstPlayFlagForceSWDecoders = 1 << 12
	gstClockTimeNone           = ^uint64(0)
	// readerWait is how long the reader waits for the pipeline to preroll
	// or for a picture before it gives up.
	readerWait = 10 * time.Second
)

func loadGStreamerReader() error {
	if err := loadGStreamer(); err != nil {
		return err
	}
	gstReaderOnce.Do(func() {
		defer func() {
			if v := recover(); v != nil {
				gstReaderErr = fmt.Errorf("%w: %v", ErrUnsupported, v)
			}
		}()
		open := func(name string) uintptr {
			h, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
			if err != nil {
				panic(err)
			}
			return h
		}
		gst, app := open("libgstreamer-1.0.so.0"), open("libgstapp-1.0.so.0")
		purego.RegisterLibFunc(&gstParseBinFromDescription, gst, "gst_parse_bin_from_description")
		purego.RegisterLibFunc(&gstBinGetByName, gst, "gst_bin_get_by_name")
		purego.RegisterLibFunc(&gstElementGetState, gst, "gst_element_get_state")
		purego.RegisterLibFunc(&gstElementGetStaticPad, gst, "gst_element_get_static_pad")
		purego.RegisterLibFunc(&gstPadGetCurrentCaps, gst, "gst_pad_get_current_caps")
		purego.RegisterLibFunc(&gstSampleGetSegment, gst, "gst_sample_get_segment")
		purego.RegisterLibFunc(&gstSegmentToStreamTime, gst, "gst_segment_to_stream_time")
		purego.RegisterLibFunc(&gstAppSinkTryPullPreroll, app, "gst_app_sink_try_pull_preroll")
		purego.RegisterLibFunc(&gstTagListGetString, gst, "gst_tag_list_get_string")
		purego.RegisterLibFunc(&gSignalEmitVideoTags, open("libgobject-2.0.so.0"), "g_signal_emit_by_name")
	})
	return gstReaderErr
}

// gstReader reads a video's pictures with a playbin.
type gstReader struct {
	path            string
	pipe, sink, bus uintptr
	vc              uintptr
	alpha           bool
	// software has the playbin take software decoders only.
	software bool
	inf      readerInfo
	// cur is the sample frame returned last, held, curPTS when it starts;
	// next the one pulled after it, held back as it starts after the time
	// asked for. ended says the stream ended; started that the pipeline
	// plays from a seek, and given that frame returned cur.
	cur, next       uintptr
	curPTS, nextPTS time.Duration
	started, given  bool
	ended           bool
	// keyPTS holds MP4/MOV keyframe presentation times, populated lazily
	// on the first forward jump so frame never seeks backwards into a GOP
	// it already decoded.
	keyScanned bool
	keyPTS     []time.Duration
}

func newFrameReader(path string, o ReaderOptions) (frameReader, error) {
	if err := loadGStreamerReader(); err != nil {
		return nil, err
	}
	r := &gstReader{path: path, software: o.Software}
	// Prerolled once at the video's native NV12 size, reused by frame.
	if err := r.build(); err != nil {
		r.close()
		return nil, err
	}
	s := gstAppSinkTryPullPreroll(r.sink, uint64(readerWait))
	if s == 0 {
		err := r.failure()
		r.close()
		return nil, err
	}
	info := gstVideoInfoNew()
	ok := gstVideoInfoFromCaps(info, gstSampleGetCaps(s))
	if ok {
		vi := unsafe.Slice((*byte)(cptr(info)), 152)
		r.inf.w, r.inf.h = int(int32(le32(vi[16:]))), int(int32(le32(vi[20:])))
		if n, d := int32(le32(vi[64:])), int32(le32(vi[68:])); n > 0 && d > 0 {
			r.inf.fps = float64(n) / float64(d)
		}
	}
	gstVideoInfoFree(info)
	gstMiniObjectUnref(s)
	var dur int64
	if vd, ok := mp4VideoDuration(path); ok {
		r.inf.duration = vd
	} else if (gstElementQueryDuration(r.sink, gstFormatTime, &dur) && dur > 0) ||
		(gstElementQueryDuration(r.pipe, gstFormatTime, &dur) && dur > 0) {
		r.inf.duration = time.Duration(dur)
	}
	r.inf.rotation = r.orientation()
	if !ok || r.inf.w <= 0 || r.inf.h <= 0 {
		r.close()
		return nil, errors.New("video: no video track in " + path)
	}
	// Sources with an alpha channel (such as ProRes 4444 or transparent WebM)
	// drop alpha unpremultiplied when videoconvert converts straight to NV12;
	// decode those to BGRA and composite over black instead.
	if r.sourceHasAlpha() {
		r.alpha = true
		if err := r.build(); err != nil {
			r.close()
			return nil, err
		}
		if ps := gstAppSinkTryPullPreroll(r.sink, uint64(readerWait)); ps != 0 {
			gstMiniObjectUnref(ps)
		}
	}
	return r, nil
}

func (r *gstReader) sourceHasAlpha() bool {
	if r.vc == 0 {
		return false
	}
	pad := gstElementGetStaticPad(r.vc, "sink")
	if pad == 0 {
		return false
	}
	defer gstObjectUnref(pad)
	caps := gstPadGetCurrentCaps(pad)
	if caps == 0 {
		return false
	}
	defer gstMiniObjectUnref(caps)
	st := gstCapsGetStructure(caps, 0)
	if st == 0 {
		return false
	}
	f := gstStructureGetString(st, "format")
	if f == 0 {
		return false
	}
	name := goString((*byte)(cptr(f)))
	return strings.HasPrefix(name, "A444") || strings.HasPrefix(name, "A422") || strings.HasPrefix(name, "A420") ||
		strings.HasPrefix(name, "AYUV") || strings.HasPrefix(name, "YUVA") ||
		strings.HasPrefix(name, "RGBA") || strings.HasPrefix(name, "BGRA") ||
		strings.HasPrefix(name, "ARGB") || strings.HasPrefix(name, "ABGR")
}

// orientation is how far the pictures turn clockwise to show upright, as
// the image-orientation tag of the video stream says: "rotate-90" and the
// like, which the playbin gives once prerolled.
func (r *gstReader) orientation() int {
	var list, value uintptr
	gSignalEmitVideoTags(r.pipe, "get-video-tags", 0, &list)
	if list == 0 {
		return 0
	}
	defer gstMiniObjectUnref(list)
	if !gstTagListGetString(list, "image-orientation", &value) || value == 0 {
		return 0
	}
	defer gFree(value)
	switch goString((*byte)(cptr(value))) {
	case "rotate-90":
		return 90
	case "rotate-180":
		return 180
	case "rotate-270":
		return 270
	}
	return 0
}

// build makes the native-size NV12 (or BGRA for alpha sources) pipeline and prerolls it.
func (r *gstReader) build() error {
	r.close()
	r.pipe = gstElementFactoryMake("playbin", "")
	var gerr uintptr
	fmtName := "NV12"
	if r.alpha {
		fmtName = "BGRA"
	}
	bin := gstParseBinFromDescription("videoconvert name=vc ! capsfilter caps=video/x-raw,format="+fmtName+" ! appsink name=sink sync=false max-buffers=4 drop=false enable-last-sample=false", true, &gerr)
	if gerr != 0 {
		gErrorFree(gerr)
	}
	if r.pipe == 0 || bin == 0 {
		return fmt.Errorf("%w: GStreamer has no playbin, videoconvert or appsink (gst-plugins-base)", ErrUnsupported)
	}
	r.sink = gstBinGetByName(bin, "sink")
	r.vc = gstBinGetByName(bin, "vc")
	// The playbin holds the bin, its video sink, from now on.
	setProperty(r.pipe, "video-sink", gTypeObject, func(v *gValue) { gValueSetObject(v, bin) })
	if t := gTypeFromName("GstPlayFlags"); t != 0 {
		// The picture alone: no sound decoded, no subtitles.
		setProperty(r.pipe, "flags", t, func(v *gValue) { gValueSetFlags(v, gstPlayFlagVideo) })
		if r.software {
			// Set apart: GStreamer before 1.18 does not know the flag and
			// refuses the value, which keeps the flags set above.
			setProperty(r.pipe, "flags", t, func(v *gValue) { gValueSetFlags(v, gstPlayFlagVideo|gstPlayFlagForceSWDecoders) })
		}
	}
	setProperty(r.pipe, "uri", gTypeString, func(v *gValue) { gValueSetString(v, fileURL(r.path)) })
	r.bus = gstElementGetBus(r.pipe)
	gstElementSetState(r.pipe, gstStatePaused)
	if gstElementGetState(r.pipe, nil, nil, uint64(readerWait)) == gstStateChangeFailure {
		return r.failure()
	}
	return nil
}

// failure is the error the pipeline posted, or a general one.
func (r *gstReader) failure() error {
	if r.bus != 0 {
		if msg := gstBusTimedPopFiltered(r.bus, 0, gstMessageError); msg != 0 {
			defer gstMiniObjectUnref(msg)
			var gerr, debug uintptr
			gstMessageParseError(msg, &gerr, &debug)
			text := "the system cannot decode the video"
			if gerr != 0 {
				// A GError: its domain, its code, then its message.
				text = goString(*(**byte)(cptr(gerr + 8)))
				gErrorFree(gerr)
			}
			if debug != 0 {
				gFree(debug)
			}
			return errors.New("video: " + text)
		}
	}
	return errors.New("video: GStreamer cannot read the video")
}

func (r *gstReader) info() readerInfo { return r.inf }

func (r *gstReader) frame(t time.Duration, dw, dh int) (*ui.YUVImage, time.Duration, error) {
	if r.shouldSeek(t) {
		if err := r.start(t); err != nil {
			return nil, 0, err
		}
	}
	moved := false
	for {
		if r.next == 0 && !r.ended {
			r.next = gstAppSinkTryPullSample(r.sink, uint64(readerWait))
			if r.next == 0 {
				if !gstAppSinkIsEOS(r.sink) {
					return nil, 0, r.failure()
				}
				r.ended = true
			} else {
				r.nextPTS = samplePTS(r.next)
			}
		}
		if r.next == 0 || (r.cur != 0 && r.nextPTS > t) {
			break
		}
		if r.cur != 0 {
			gstMiniObjectUnref(r.cur)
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
	if r.alpha {
		img, err := sampleImageBGRA(r.cur, dw, dh)
		return img, r.curPTS, err
	}
	img, err := sampleImage(r.cur, dw, dh)
	if err != nil {
		return nil, 0, err
	}
	r.given = true
	return img, r.curPTS, nil
}

// shouldSeek reports whether reaching t is faster by seeking than by
// decoding forward from r.curPTS. It avoids seeking backwards into the
// same GOP when keyframes are farther apart than farAhead.
func (r *gstReader) shouldSeek(t time.Duration) bool {
	if !r.started || (r.cur == 0 && r.given) {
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
	if !r.keyScanned {
		r.keyScanned = true
		if keys, ok := mp4Keyframes(r.path); ok && len(keys) > 0 {
			r.keyPTS = keys
		}
	}
	if len(r.keyPTS) == 0 {
		return t > r.curPTS+farAhead
	}
	return lastKeyAtOrBefore(r.keyPTS, t) > r.curPTS+250*time.Millisecond
}

// start plays the pipeline from t, dropping what it held.
func (r *gstReader) start(t time.Duration) error {
	r.drop()
	if r.pipe == 0 {
		if err := r.build(); err != nil {
			return err
		}
		r.started = false
	}
	if !r.started {
		gstElementSetState(r.pipe, gstStatePlaying)
		r.started = true
	}
	if !gstElementSeek(r.pipe, 1, gstFormatTime, gstSeekFlagFlush|gstSeekFlagAccurate, gstSeekTypeSet, int64(t), gstSeekTypeNone, -1) {
		return errors.New("video: GStreamer cannot seek in the video")
	}
	r.ended, r.given = false, false
	return nil
}

// drop lets go of the samples the reader holds.
func (r *gstReader) drop() {
	for _, s := range []*uintptr{&r.cur, &r.next} {
		if *s != 0 {
			gstMiniObjectUnref(*s)
			*s = 0
		}
	}
}

func (r *gstReader) close() error {
	r.drop()
	if r.pipe != 0 {
		gstElementSetState(r.pipe, gstStateNull)
	}
	for _, o := range []*uintptr{&r.vc, &r.sink, &r.bus, &r.pipe} {
		if *o != 0 {
			gstObjectUnref(*o)
			*o = 0
		}
	}
	return nil
}

// samplePTS is when a sample's picture starts, in the stream's time.
func samplePTS(sample uintptr) time.Duration {
	buf := gstSampleGetBuffer(sample)
	if buf == 0 {
		return 0
	}
	pts := *(*uint64)(unsafe.Add(cptr(buf), gstBufferPTSOffset))
	if pts == gstClockTimeNone {
		return 0
	}
	if seg := gstSampleGetSegment(sample); seg != 0 {
		if st := gstSegmentToStreamTime(seg, gstFormatTime, pts); st != gstClockTimeNone {
			pts = st
		}
	}
	return time.Duration(pts)
}

// sampleImage copies a sample's NV12 planes into memory, downsampling
// directly to dw×dh when smaller than the decoded picture to avoid
// allocating and copying full-resolution planes for thumbnails.
func sampleImage(sample uintptr, dw, dh int) (*ui.YUVImage, error) {
	buf, caps := gstSampleGetBuffer(sample), gstSampleGetCaps(sample)
	if buf == 0 || caps == 0 {
		return nil, errors.New("video: a picture without data")
	}
	info := gstVideoInfoNew()
	defer gstVideoInfoFree(info)
	if !gstVideoInfoFromCaps(info, caps) {
		return nil, errors.New("video: a picture of a format not known")
	}
	vi := unsafe.Slice((*byte)(cptr(info)), 152)
	w, h := int(int32(le32(vi[16:]))), int(int32(le32(vi[20:])))
	rng, matrix := le32(vi[40:]), le32(vi[44:])
	offset := [2]uintptr{uintptr(le64(vi[72:])), uintptr(le64(vi[80:]))}
	stride := [2]int{int(int32(le32(vi[104:]))), int(int32(le32(vi[108:])))}
	if meta := gstBufferGetVideoMeta(buf); meta != 0 {
		m := unsafe.Slice((*byte)(cptr(meta)), 96)
		offset = [2]uintptr{uintptr(le64(m[48:])), uintptr(le64(m[56:]))}
		stride = [2]int{int(int32(le32(m[80:]))), int(int32(le32(m[84:])))}
	}
	if w <= 0 || h <= 0 {
		return nil, errors.New("video: a picture of no size")
	}
	var mi gstMapInfo
	if !gstBufferMap(buf, &mi, gstMapRead) {
		return nil, errors.New("video: cannot read the picture")
	}
	defer gstBufferUnmap(buf, &mi)
	cw, ch := (w+1)/2, (h+1)/2
	if offset[0]+uintptr(stride[0]*(h-1)+w) > mi.size || offset[1]+uintptr(stride[1]*(ch-1)+2*cw) > mi.size {
		return nil, errors.New("video: a picture smaller than its size")
	}
	data := unsafe.Slice((*byte)(mi.data), mi.size)
	mat := ui.BT709
	switch gstMatrix(matrix, h) {
	case scene.BT601:
		mat = ui.BT601
	case scene.BT2020:
		mat = ui.BT2020
	}
	full := rng == 1 // GST_VIDEO_COLOR_RANGE_0_255
	if dw > 0 && dh > 0 && dw <= w && dh <= h && (dw < w || dh < h) {
		img := newNV12(dw, dh, mat, full)
		boxLuma(img.Planes[0], img.Strides[0], dw, dh, data[offset[0]:], stride[0], w, h)
		boxChroma(img.Planes[1], img.Strides[1], (dw+1)/2, (dh+1)/2, data[offset[1]:], stride[1], cw, ch)
		return img, nil
	}
	img := newNV12(w, h, mat, full)
	rows := [2]struct{ bytes, n int }{{w, h}, {2 * cw, ch}}
	for p, pl := range rows {
		for y := range pl.n {
			copy(img.Planes[p][y*img.Strides[p]:][:pl.bytes], data[offset[p]+uintptr(y*stride[p]):][:pl.bytes])
		}
	}
	return img, nil
}

// sampleImageBGRA reads a straight-alpha BGRA sample, composites it over black,
// and converts it into a full-range BT.709 NV12 YUVImage (downsampling to dw×dh
// when smaller).
func sampleImageBGRA(sample uintptr, dw, dh int) (*ui.YUVImage, error) {
	buf, caps := gstSampleGetBuffer(sample), gstSampleGetCaps(sample)
	if buf == 0 || caps == 0 {
		return nil, errors.New("video: a picture without data")
	}
	info := gstVideoInfoNew()
	defer gstVideoInfoFree(info)
	if !gstVideoInfoFromCaps(info, caps) {
		return nil, errors.New("video: a picture of a format not known")
	}
	vi := unsafe.Slice((*byte)(cptr(info)), 152)
	w, h := int(int32(le32(vi[16:]))), int(int32(le32(vi[20:])))
	stride := int(int32(le32(vi[104:])))
	offset := uintptr(le64(vi[72:]))
	if meta := gstBufferGetVideoMeta(buf); meta != 0 {
		m := unsafe.Slice((*byte)(cptr(meta)), 96)
		offset = uintptr(le64(m[48:]))
		stride = int(int32(le32(m[80:])))
	}
	if w <= 0 || h <= 0 {
		return nil, errors.New("video: a picture of no size")
	}
	if stride < w*4 {
		stride = w * 4
	}
	var mi gstMapInfo
	if !gstBufferMap(buf, &mi, gstMapRead) {
		return nil, errors.New("video: cannot read the picture")
	}
	defer gstBufferUnmap(buf, &mi)
	if offset+uintptr(stride*(h-1)+w*4) > mi.size {
		return nil, errors.New("video: a picture smaller than its size")
	}
	data := unsafe.Slice((*byte)(mi.data), mi.size)[offset:]

	ow, oh := w, h
	if dw > 0 && dh > 0 && dw <= w && dh <= h && (dw < w || dh < h) {
		ow, oh = dw, dh
	}
	img := newNV12(ow, oh, ui.BT709, true)
	clamp8 := func(v float64) byte {
		if v <= 0 {
			return 0
		}
		if v >= 255 {
			return 255
		}
		return byte(v + 0.5)
	}
	// Sample premultiplied RGB over black at source pixel corresponding to (x, y).
	pixel := func(x, y int) (r, g, b float64) {
		sx := x * w / ow
		sy := y * h / oh
		off := sy*stride + sx*4
		a := float64(data[off+3]) / 255.0
		return float64(data[off+2]) * a, float64(data[off+1]) * a, float64(data[off]) * a
	}
	for y := range oh {
		row := img.Planes[0][y*img.Strides[0]:]
		for x := range ow {
			r, g, b := pixel(x, y)
			row[x] = clamp8(0.2126*r + 0.7152*g + 0.0722*b)
		}
	}
	cw, ch := (ow+1)/2, (oh+1)/2
	for cy := range ch {
		y0 := cy * 2
		y1 := min(y0+1, oh-1)
		row := img.Planes[1][cy*img.Strides[1]:]
		for cx := range cw {
			x0 := cx * 2
			x1 := min(x0+1, ow-1)
			r0, g0, b0 := pixel(x0, y0)
			r1, g1, b1 := pixel(x1, y0)
			r2, g2, b2 := pixel(x0, y1)
			r3, g3, b3 := pixel(x1, y1)
			r := (r0 + r1 + r2 + r3) * 0.25
			g := (g0 + g1 + g2 + g3) * 0.25
			b := (b0 + b1 + b2 + b3) * 0.25
			row[cx*2] = clamp8(128.0 - 0.114572*r - 0.385428*g + 0.5*b)
			row[cx*2+1] = clamp8(128.0 + 0.5*r - 0.454153*g - 0.045847*b)
		}
	}
	return img, nil
}
