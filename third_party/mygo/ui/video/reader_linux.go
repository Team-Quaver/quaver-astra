//go:build linux && !android && (amd64 || arm64)

package video

import (
	"errors"
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/ui"
)

// On Linux, a playbin decodes the pictures, video only, into a bin of
// videoconvert, videoscale and an appsink taking NV12 at the size asked,
// as stored, which takes them as fast as they decode (sync=false) rather
// than as they come due; the stream's orientation tag says how Reader
// turns them upright. (Turned in the pipeline by videoflip, which learns
// the orientation after the caps are negotiated, they were scaled for the
// picture before it turned, with borders.) A frame asked for after the last pulls on from it; one
// before it, or far after, seeks there, accurately and flushing, and pulls
// from there. The frames' times are of the stream, through their segment.

var (
	gstReaderOnce sync.Once
	gstReaderErr  error

	gstParseBinFromDescription func(desc string, ghostUnlinked bool, err *uintptr) uintptr
	gstBinGetByName            func(bin uintptr, name string) uintptr
	gstElementGetState         func(el uintptr, state, pending *int32, timeout uint64) int32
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
	gstClockTimeNone      = ^uint64(0)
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
	inf             readerInfo
	// w and h are the size the capsfilter asks for, 0 for the video's.
	w, h int
	// cur is the sample frame returned last, held, curPTS when it starts;
	// next the one pulled after it, held back as it starts after the time
	// asked for. ended says the stream ended; started that the pipeline
	// plays from a seek, and given that frame returned cur.
	cur, next       uintptr
	curPTS, nextPTS time.Duration
	started, given  bool
	ended           bool
}

func newFrameReader(path string) (frameReader, error) {
	if err := loadGStreamerReader(); err != nil {
		return nil, err
	}
	r := &gstReader{path: path}
	// Prerolled once at the video's size, to learn it.
	if err := r.build(0, 0); err != nil {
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
	if gstElementQueryDuration(r.pipe, gstFormatTime, &dur) && dur > 0 {
		r.inf.duration = time.Duration(dur)
	}
	r.inf.rotation = r.orientation()
	if !ok || r.inf.w <= 0 || r.inf.h <= 0 {
		r.close()
		return nil, errors.New("video: no video track in " + path)
	}
	return r, nil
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

// build makes the pipeline, its pictures w×h (0 for the video's size),
// and prerolls it.
func (r *gstReader) build(w, h int) error {
	r.close()
	r.w, r.h = w, h
	caps := "video/x-raw,format=NV12"
	if w > 0 && h > 0 {
		caps += fmt.Sprintf(",width=%d,height=%d,pixel-aspect-ratio=1/1", w, h)
	}
	r.pipe = gstElementFactoryMake("playbin", "")
	var gerr uintptr
	bin := gstParseBinFromDescription("videoconvert ! videoscale add-borders=false ! capsfilter caps="+caps+" ! appsink name=sink sync=false max-buffers=4 drop=false enable-last-sample=false", true, &gerr)
	if gerr != 0 {
		gErrorFree(gerr)
	}
	if r.pipe == 0 || bin == 0 {
		return fmt.Errorf("%w: GStreamer has no playbin, videoconvert, videoscale or appsink (gst-plugins-base)", ErrUnsupported)
	}
	r.sink = gstBinGetByName(bin, "sink")
	// The playbin holds the bin, its video sink, from now on.
	setProperty(r.pipe, "video-sink", gTypeObject, func(v *gValue) { gValueSetObject(v, bin) })
	if t := gTypeFromName("GstPlayFlags"); t != 0 {
		// The picture alone: no sound decoded, no subtitles.
		setProperty(r.pipe, "flags", t, func(v *gValue) { gValueSetFlags(v, gstPlayFlagVideo) })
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

func (r *gstReader) frame(t time.Duration, w, h int) (*ui.YUVImage, time.Duration, error) {
	if w == r.inf.w && h == r.inf.h {
		w, h = 0, 0
	}
	if !r.started || w != r.w || h != r.h || (r.cur != 0 && (t < r.curPTS || t > r.curPTS+farAhead)) || (r.cur == 0 && r.given) {
		if err := r.start(t, w, h); err != nil {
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
	img, err := sampleImage(r.cur)
	if err != nil {
		return nil, 0, err
	}
	r.given = true
	return img, r.curPTS, nil
}

// start plays the pipeline from t, its pictures w×h (0 for the video's
// size), dropping what it held.
func (r *gstReader) start(t time.Duration, w, h int) error {
	r.drop()
	if w != r.w || h != r.h || r.pipe == 0 {
		if err := r.build(w, h); err != nil {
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
	for _, o := range []*uintptr{&r.sink, &r.bus, &r.pipe} {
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

// sampleImage copies a sample's NV12 planes into memory.
func sampleImage(sample uintptr) (*ui.YUVImage, error) {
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
	img := newNV12(w, h, ui.BT709, rng == 1) // GST_VIDEO_COLOR_RANGE_0_255
	switch gstMatrix(matrix, h) {
	case scene.BT601:
		img.Matrix = ui.BT601
	case scene.BT2020:
		img.Matrix = ui.BT2020
	}
	rows := [2]struct{ bytes, n int }{{w, h}, {2 * cw, ch}}
	for p, pl := range rows {
		for y := range pl.n {
			copy(img.Planes[p][y*img.Strides[p]:][:pl.bytes], data[offset[p]+uintptr(y*stride[p]):][:pl.bytes])
		}
	}
	return img, nil
}
