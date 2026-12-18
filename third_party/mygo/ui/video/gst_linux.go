//go:build linux && !android && (amd64 || arm64 || loong64)

package video

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/media"
	"github.com/egoist/mygo/internal/scene"
)

// On Linux, GStreamer plays the video: a playbin, which demuxes, decodes
// (in hardware through VA-API where its plugins are installed), plays the
// sound and keeps the clock, with an appsink as its video sink taking
// NV12. The appsink hands each frame over as its time comes, on the clock
// the sound plays by; a goroutine of the engine's takes it, copies its
// planes into memory of its own, 1.5 bytes a pixel, and wakes the window,
// whose renderer uploads them as they are and converts them in its
// shader. Another goroutine reads the pipeline's messages. No GLib
// callback is made, so nothing of Go runs on GStreamer's threads.
//
// libgstreamer, libgstapp and libgstvideo are loaded with the first video
// opened.

var (
	gstOnce sync.Once
	gstErr  error

	gstInit                  func(argc, argv uintptr)
	gstElementFactoryMake    func(factory, name string) uintptr
	gstElementSetState       func(el uintptr, state int32) int32
	gstElementGetBus         func(el uintptr) uintptr
	gstBusTimedPopFiltered   func(bus uintptr, timeout uint64, types uint32) uintptr
	gstBusSetFlushing        func(bus uintptr, flushing bool)
	gstMessageParseError     func(msg uintptr, err, debug *uintptr)
	gstMessageParseBuffering func(msg uintptr, percent *int32)
	gstMiniObjectUnref       func(obj uintptr)
	gstObjectUnref           func(obj uintptr)
	gstElementSeek           func(el uintptr, rate float64, format, flags, startType int32, start int64, stopType int32, stop int64) bool
	gstElementQueryPosition  func(el uintptr, format int32, cur *int64) bool
	gstElementQueryDuration  func(el uintptr, format int32, dur *int64) bool
	gstCapsFromString        func(s string) uintptr
	gstSampleGetBuffer       func(sample uintptr) uintptr
	gstSampleGetCaps         func(sample uintptr) uintptr
	gstBufferMap             func(buf uintptr, info *gstMapInfo, flags int32) bool
	gstBufferUnmap           func(buf uintptr, info *gstMapInfo)
	gstAppSinkSetCaps        func(sink, caps uintptr)
	gstAppSinkSetMaxBuffers  func(sink uintptr, n uint32)
	gstAppSinkSetDrop        func(sink uintptr, drop bool)
	gstAppSinkTryPullSample  func(sink uintptr, timeout uint64) uintptr
	gstSampleGetType         func() uintptr
	gstAppSinkIsEOS          func(sink uintptr) bool
	gObjectGetProperty       func(obj uintptr, name string, v *gValue)
	gValueDupBoxed           func(v *gValue) uintptr
	gValueGetInt             func(v *gValue) int32
	gstMessageGetStructure   func(msg uintptr) uintptr
	gstStructureHasName      func(s uintptr, name string) bool
	gstStructureGetString    func(s uintptr, field string) uintptr
	gstStructureGetValue     func(s uintptr, field string) uintptr
	gstStructureGetName      func(s uintptr) uintptr
	gstValueGetCaps          func(v uintptr) uintptr
	gstCapsGetStructure      func(caps uintptr, index uint32) uintptr
	gstBufferGetVideoMeta    func(buf uintptr) uintptr
	gstVideoInfoNew          func() uintptr
	gstVideoInfoFromCaps     func(info, caps uintptr) bool
	gstVideoInfoFree         func(info uintptr)
	gObjectSetProperty       func(obj uintptr, name string, v *gValue)
	gValueInit               func(v *gValue, t uintptr) *gValue
	gValueUnset              func(v *gValue)
	gValueSetString          func(v *gValue, s string)
	gValueSetObject          func(v *gValue, obj uintptr)
	gValueSetDouble          func(v *gValue, d float64)
	gValueSetBoolean         func(v *gValue, b bool)
	gValueSetUint64          func(v *gValue, n uint64)
	gValueGetFlags           func(v *gValue) uint32
	gValueSetFlags           func(v *gValue, f uint32)
	gTypeFromName            func(name string) uintptr
	gErrorFree               func(err uintptr)
	gFree                    func(p uintptr)
)

const (
	gstStateNull    = 1
	gstStatePaused  = 3
	gstStatePlaying = 4

	gstStateChangeAsync = 2

	gstFormatTime    = 3
	gstFormatPercent = 5

	gstBufferingDownload = 1

	gstSeekFlagFlush    = 1
	gstSeekFlagAccurate = 2
	gstSeekTypeNone     = 0
	gstSeekTypeSet      = 1

	gstMessageEOS             = 1 << 0
	gstMessageError           = 1 << 1
	gstMessageBuffering       = 1 << 5
	gstMessageElement         = 1 << 15
	gstMessageDurationChanged = 1 << 18
	gstMessageAsyncDone       = 1 << 21

	gTypeBoolean = 5 << 2
	gTypeInt     = 6 << 2
	gTypeUint64  = 11 << 2
	gTypeDouble  = 15 << 2
	gTypeString  = 16 << 2
	gTypeObject  = 20 << 2

	gstMapRead = 1

	// gstMessageTypeOffset is where a GstMessage keeps its type, after
	// its GstMiniObject (GST_MESSAGE_TYPE).
	gstMessageTypeOffset = 64
	// gstMessageSrcOffset is where it keeps its source, after its type
	// and timestamp (GST_MESSAGE_SRC).
	gstMessageSrcOffset = gstMessageTypeOffset + 16
	// gstBufferPTSOffset is where a GstBuffer keeps its PTS, after its
	// GstMiniObject and pool (GST_BUFFER_PTS).
	gstBufferPTSOffset = 72
)

// Asked for a download's buffering, as a buffering message of one may be
// stale (downloadBuffering).
var (
	gstMessageParseBufferingStats func(msg uintptr, mode, avgIn, avgOut *int32, left *int64)
	gstQueryNewBuffering          func(format int32) uintptr
	gstQueryParseBufferingPercent func(query uintptr, busy, percent *int32)
	gstElementQuery               func(el, query uintptr) bool
)

// gValue is a GValue: its type, and two words of value.
type gValue struct {
	typ  uintptr
	data [2]uint64
}

// gstMapInfo is a GstMapInfo.
type gstMapInfo struct {
	memory   uintptr
	flags    int32
	_        int32
	data     unsafe.Pointer
	size     uintptr
	maxsize  uintptr
	user     [4]uintptr
	reserved [4]uintptr
}

func loadGStreamer() error {
	gstOnce.Do(func() {
		var libs [5]uintptr
		for i, name := range []string{"libgstreamer-1.0.so.0", "libgstapp-1.0.so.0", "libgstvideo-1.0.so.0", "libgobject-2.0.so.0", "libglib-2.0.so.0"} {
			h, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
			if err != nil {
				gstErr = fmt.Errorf("%w: %v", ErrUnsupported, err)
				return
			}
			libs[i] = h
		}
		defer func() {
			if v := recover(); v != nil {
				gstErr = fmt.Errorf("%w: %v", ErrUnsupported, v)
			}
		}()
		gst, app, video, gobject, glib := libs[0], libs[1], libs[2], libs[3], libs[4]
		purego.RegisterLibFunc(&gstInit, gst, "gst_init")
		purego.RegisterLibFunc(&gstElementFactoryMake, gst, "gst_element_factory_make")
		purego.RegisterLibFunc(&gstElementSetState, gst, "gst_element_set_state")
		purego.RegisterLibFunc(&gstElementGetBus, gst, "gst_element_get_bus")
		purego.RegisterLibFunc(&gstBusTimedPopFiltered, gst, "gst_bus_timed_pop_filtered")
		purego.RegisterLibFunc(&gstBusSetFlushing, gst, "gst_bus_set_flushing")
		purego.RegisterLibFunc(&gstMessageParseError, gst, "gst_message_parse_error")
		purego.RegisterLibFunc(&gstMessageParseBuffering, gst, "gst_message_parse_buffering")
		purego.RegisterLibFunc(&gstMessageParseBufferingStats, gst, "gst_message_parse_buffering_stats")
		purego.RegisterLibFunc(&gstQueryNewBuffering, gst, "gst_query_new_buffering")
		purego.RegisterLibFunc(&gstQueryParseBufferingPercent, gst, "gst_query_parse_buffering_percent")
		purego.RegisterLibFunc(&gstElementQuery, gst, "gst_element_query")
		purego.RegisterLibFunc(&gstMiniObjectUnref, gst, "gst_mini_object_unref")
		purego.RegisterLibFunc(&gstObjectUnref, gst, "gst_object_unref")
		purego.RegisterLibFunc(&gstElementSeek, gst, "gst_element_seek")
		purego.RegisterLibFunc(&gstElementQueryPosition, gst, "gst_element_query_position")
		purego.RegisterLibFunc(&gstElementQueryDuration, gst, "gst_element_query_duration")
		purego.RegisterLibFunc(&gstCapsFromString, gst, "gst_caps_from_string")
		purego.RegisterLibFunc(&gstSampleGetBuffer, gst, "gst_sample_get_buffer")
		purego.RegisterLibFunc(&gstSampleGetCaps, gst, "gst_sample_get_caps")
		purego.RegisterLibFunc(&gstBufferMap, gst, "gst_buffer_map")
		purego.RegisterLibFunc(&gstBufferUnmap, gst, "gst_buffer_unmap")
		purego.RegisterLibFunc(&gstAppSinkSetCaps, app, "gst_app_sink_set_caps")
		purego.RegisterLibFunc(&gstAppSinkSetMaxBuffers, app, "gst_app_sink_set_max_buffers")
		purego.RegisterLibFunc(&gstAppSinkSetDrop, app, "gst_app_sink_set_drop")
		purego.RegisterLibFunc(&gstAppSinkTryPullSample, app, "gst_app_sink_try_pull_sample")
		purego.RegisterLibFunc(&gstSampleGetType, gst, "gst_sample_get_type")
		purego.RegisterLibFunc(&gstAppSinkIsEOS, app, "gst_app_sink_is_eos")
		purego.RegisterLibFunc(&gObjectGetProperty, gobject, "g_object_get_property")
		purego.RegisterLibFunc(&gValueDupBoxed, gobject, "g_value_dup_boxed")
		purego.RegisterLibFunc(&gValueGetInt, gobject, "g_value_get_int")
		purego.RegisterLibFunc(&gstMessageGetStructure, gst, "gst_message_get_structure")
		purego.RegisterLibFunc(&gstStructureHasName, gst, "gst_structure_has_name")
		purego.RegisterLibFunc(&gstStructureGetString, gst, "gst_structure_get_string")
		purego.RegisterLibFunc(&gstStructureGetValue, gst, "gst_structure_get_value")
		purego.RegisterLibFunc(&gstStructureGetName, gst, "gst_structure_get_name")
		purego.RegisterLibFunc(&gstValueGetCaps, gst, "gst_value_get_caps")
		purego.RegisterLibFunc(&gstCapsGetStructure, gst, "gst_caps_get_structure")
		purego.RegisterLibFunc(&gstBufferGetVideoMeta, video, "gst_buffer_get_video_meta")
		purego.RegisterLibFunc(&gstVideoInfoNew, video, "gst_video_info_new")
		purego.RegisterLibFunc(&gstVideoInfoFromCaps, video, "gst_video_info_from_caps")
		purego.RegisterLibFunc(&gstVideoInfoFree, video, "gst_video_info_free")
		purego.RegisterLibFunc(&gObjectSetProperty, gobject, "g_object_set_property")
		purego.RegisterLibFunc(&gValueInit, gobject, "g_value_init")
		purego.RegisterLibFunc(&gValueUnset, gobject, "g_value_unset")
		purego.RegisterLibFunc(&gValueSetString, gobject, "g_value_set_string")
		purego.RegisterLibFunc(&gValueSetObject, gobject, "g_value_set_object")
		purego.RegisterLibFunc(&gValueSetDouble, gobject, "g_value_set_double")
		purego.RegisterLibFunc(&gValueSetBoolean, gobject, "g_value_set_boolean")
		purego.RegisterLibFunc(&gValueSetUint64, gobject, "g_value_set_uint64")
		purego.RegisterLibFunc(&gValueGetFlags, gobject, "g_value_get_flags")
		purego.RegisterLibFunc(&gValueSetFlags, gobject, "g_value_set_flags")
		purego.RegisterLibFunc(&gTypeFromName, gobject, "g_type_from_name")
		purego.RegisterLibFunc(&gErrorFree, glib, "g_error_free")
		purego.RegisterLibFunc(&gFree, glib, "g_free")
		gstInit(0, 0)
	})
	return gstErr
}

// setProperty sets a property of a GObject from a GValue of type t that
// set fills.
func setProperty(obj uintptr, name string, t uintptr, set func(*gValue)) {
	var v gValue
	gValueInit(&v, t)
	set(&v)
	gObjectSetProperty(obj, name, &v)
	gValueUnset(&v)
}

// gstPlayFlagDownload is playbin's flag that buffers a progressive
// stream in a file (GST_PLAY_FLAG_DOWNLOAD), and downloadRing the most of
// the stream that file holds, as a ring.
const (
	gstPlayFlagDownload = 1 << 7
	downloadRing        = 32 << 20
)

// downloads has the playbin buffer a video over HTTP in a file, of at
// most downloadRing bytes, which its demuxer then reads where it asks
// (pull mode), rather than as it comes (push mode). Reading it as it came,
// GStreamer's Matroska demuxer failed the first seek in a short WebM now
// and then, "Could not demultiplex stream": it seeks for the index at the
// file's end, and seeks again for the picture before the first seek has
// flushed. Its MP4 demuxer did not seek in a fragmented MP4 at all. The
// playbin buffers so a file, in the user's cache directory, which it
// removes as it stops, not HLS, which it streams as before.
func (e *gstEngine) downloads() {
	t := gTypeFromName("GstPlayFlags")
	if t == 0 {
		return
	}
	var v gValue
	gValueInit(&v, t)
	gObjectGetProperty(e.pipe, "flags", &v)
	gValueSetFlags(&v, gValueGetFlags(&v)|gstPlayFlagDownload)
	gObjectSetProperty(e.pipe, "flags", &v)
	gValueUnset(&v)
	setProperty(e.pipe, "ring-buffer-max-size", gTypeUint64, func(v *gValue) { gValueSetUint64(v, downloadRing) })
}

// gstEngine plays a video with a playbin.
type gstEngine struct {
	pipe, sink, bus uintptr
	// memfd holds the bytes of OpenData, which the playbin reads as a
	// file of /proc/self/fd; -1 for none.
	memfd    int
	quit     chan struct{}
	msgDone  chan struct{}
	pullDone chan struct{}

	mu sync.Mutex
	// ring are the frames copied out of the samples: shown is the one
	// Frame last returned, latest the newest, which the next Frame
	// returns; the goroutine copies into neither. changed tells latest
	// is not shown yet.
	ring           [3]gstFrame
	shown, latest  int
	changed        bool
	w, h           int
	interval       time.Duration
	state          media.State
	err            error
	wake           func()
	wantPlay, loop bool
	// percent is how full a stream's buffer is, below 100 while it
	// waits for data.
	buffering bool
	// noDecoder is the media type of the video GStreamer has no decoder
	// for, as "video/x-av1", which playbin leaves out, playing the
	// sound: the video fails as it prerolls with no video.
	noDecoder string
	// pending are a seek, and a rate, asked for before the pipeline
	// could take them, once it prerolled (prerolled), or while it
	// prerolls again, after a seek (seeking) or a change of its state
	// that it completes later (changing), as from playing to paused, once
	// it did. A seek waits for those, as a seek asked for while another
	// goes is dropped by matroskademux reading a stream (HTTP, in push
	// mode), and as the pipeline's ASYNC_DONE tells neither which it ends.
	prerolled bool
	seeking   bool
	changing  bool
	// playing is whether the pipeline was last asked to play.
	playing    bool
	seekTo     time.Duration
	seekSet    bool
	rate       float64
	closed     bool
	lastPosNs  int64
	durationNs int64
}

// gstFrame is a frame of the ring: NV12 planes in Go memory.
type gstFrame struct {
	surface scene.Surface
	w, h    int
}

func newEngine(s source) (media.Engine, error) {
	if err := loadGStreamer(); err != nil {
		return nil, err
	}
	e := &gstEngine{
		memfd:    -1,
		shown:    -1,
		latest:   -1,
		quit:     make(chan struct{}),
		msgDone:  make(chan struct{}),
		pullDone: make(chan struct{}),
		rate:     1,
	}
	uri := s.url
	if s.data != nil {
		fd, err := memfd(s.data)
		if err != nil {
			return nil, err
		}
		e.memfd = fd
		uri = fmt.Sprintf("file:///proc/%d/fd/%d", os.Getpid(), fd)
	}
	e.pipe = gstElementFactoryMake("playbin", "")
	e.sink = gstElementFactoryMake("appsink", "")
	if e.pipe == 0 || e.sink == 0 {
		e.free()
		return nil, fmt.Errorf("%w: GStreamer has no playbin or appsink (gst-plugins-base)", ErrUnsupported)
	}
	caps := gstCapsFromString("video/x-raw,format=NV12")
	gstAppSinkSetCaps(e.sink, caps)
	gstMiniObjectUnref(caps)
	gstAppSinkSetMaxBuffers(e.sink, 1)
	gstAppSinkSetDrop(e.sink, true)
	setProperty(e.pipe, "video-sink", gTypeObject, func(v *gValue) { gValueSetObject(v, e.sink) })
	if st := gstElementFactoryMake("scaletempo", ""); st != 0 {
		// The sound at another rate keeps its pitch.
		setProperty(e.pipe, "audio-filter", gTypeObject, func(v *gValue) { gValueSetObject(v, st) })
	}
	setProperty(e.pipe, "uri", gTypeString, func(v *gValue) { gValueSetString(v, uri) })
	if strings.HasPrefix(uri, "http://") || strings.HasPrefix(uri, "https://") {
		e.downloads()
	}
	e.bus = gstElementGetBus(e.pipe)
	gstElementSetState(e.pipe, gstStatePaused)
	go e.pull()
	go e.messages()
	return e, nil
}

// memfd returns a file in memory holding data.
func memfd(data []byte) (int, error) {
	name := []byte("mygo-video\x00")
	fd, _, errno := syscall.Syscall(sysMemfdCreate, uintptr(unsafe.Pointer(&name[0])), 1 /* MFD_CLOEXEC */, 0)
	runtime.KeepAlive(name)
	if errno != 0 {
		return -1, fmt.Errorf("video: memfd_create: %w", errno)
	}
	f := os.NewFile(fd, "mygo-video")
	if _, err := f.Write(data); err != nil {
		f.Close()
		return -1, err
	}
	// The file stays open, as its descriptor; f must not close it when
	// collected.
	nfd, err := syscall.Dup(int(fd))
	f.Close()
	if err != nil {
		return -1, err
	}
	return nfd, nil
}

// pull takes the frames the appsink hands over as their times come and,
// while none comes, the frame the sink holds last, which is the one a
// paused pipeline prerolled after loading or a seek: taken once each.
func (e *gstEngine) pull() {
	defer close(e.pullDone)
	var lastBuf uintptr
	lastPTS := ^uint64(0)
	for {
		select {
		case <-e.quit:
			return
		default:
		}
		s := gstAppSinkTryPullSample(e.sink, uint64(20*time.Millisecond))
		select {
		case <-e.quit:
			if s != 0 {
				gstMiniObjectUnref(s)
			}
			return
		default:
		}
		if s == 0 && gstAppSinkIsEOS(e.sink) {
			// Which returns at once: nothing comes until a seek.
			select {
			case <-e.quit:
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
		if s == 0 {
			s = lastSample(e.sink)
		}
		if s == 0 {
			continue
		}
		if buf := gstSampleGetBuffer(s); buf != 0 {
			pts := *(*uint64)(unsafe.Add(cptr(buf), gstBufferPTSOffset))
			if buf != lastBuf || pts != lastPTS {
				lastBuf, lastPTS = buf, pts
				e.take(s)
			}
		}
		gstMiniObjectUnref(s)
	}
}

// sinkHadPicture is whether a picture reached the sink, which pull may
// not have taken yet, as the last of a short video that ended meanwhile.
func (e *gstEngine) sinkHadPicture() bool {
	s := lastSample(e.sink)
	if s == 0 {
		return false
	}
	gstMiniObjectUnref(s)
	return true
}

// lastSample returns a reference to the sample a sink holds last, or 0.
func lastSample(sink uintptr) uintptr {
	var v gValue
	gValueInit(&v, gstSampleGetType())
	gObjectGetProperty(sink, "last-sample", &v)
	s := gValueDupBoxed(&v)
	gValueUnset(&v)
	return s
}

// take copies a sample's planes into a frame of the ring, which becomes
// the latest, and wakes the window.
func (e *gstEngine) take(sample uintptr) {
	buf, caps := gstSampleGetBuffer(sample), gstSampleGetCaps(sample)
	if buf == 0 || caps == 0 {
		return
	}
	info := gstVideoInfoNew()
	defer gstVideoInfoFree(info)
	if !gstVideoInfoFromCaps(info, caps) {
		return
	}
	vi := unsafe.Slice((*byte)(cptr(info)), 152)
	w, h := int(int32(le32(vi[16:]))), int(int32(le32(vi[20:])))
	rng, matrix := le32(vi[40:]), le32(vi[44:])
	fpsN, fpsD := int32(le32(vi[64:])), int32(le32(vi[68:]))
	offset := [2]uintptr{uintptr(le64(vi[72:])), uintptr(le64(vi[80:]))}
	stride := [2]int{int(int32(le32(vi[104:]))), int(int32(le32(vi[108:])))}
	if meta := gstBufferGetVideoMeta(buf); meta != 0 {
		m := unsafe.Slice((*byte)(cptr(meta)), 96)
		offset = [2]uintptr{uintptr(le64(m[48:])), uintptr(le64(m[56:]))}
		stride = [2]int{int(int32(le32(m[80:]))), int(int32(le32(m[84:])))}
	}
	if w <= 0 || h <= 0 {
		return
	}
	var mi gstMapInfo
	if !gstBufferMap(buf, &mi, gstMapRead) {
		return
	}
	defer gstBufferUnmap(buf, &mi)
	cw, ch := (w+1)/2, (h+1)/2
	if offset[0]+uintptr(stride[0]*(h-1)+w) > mi.size || offset[1]+uintptr(stride[1]*(ch-1)+2*cw) > mi.size {
		return
	}
	data := unsafe.Slice((*byte)(mi.data), mi.size)

	e.mu.Lock()
	i := 0
	for i == e.shown || i == e.latest {
		i++
	}
	e.mu.Unlock()
	f := &e.ring[i]
	f.w, f.h = w, h
	s := &f.surface
	s.Format = scene.SurfaceNV12
	s.Matrix = gstMatrix(matrix, h)
	if rng == 1 { // GST_VIDEO_COLOR_RANGE_0_255
		s.Matrix += scene.FullRange
	}
	planes := [2]struct{ rowBytes, rows int }{{w, h}, {2 * cw, ch}}
	for p, pl := range planes {
		n := pl.rowBytes * pl.rows
		if cap(s.Planes[p].Pix) < n {
			s.Planes[p].Pix = make([]byte, n)
		}
		dst := s.Planes[p].Pix[:n]
		for y := range pl.rows {
			copy(dst[y*pl.rowBytes:][:pl.rowBytes], data[offset[p]+uintptr(y*stride[p]):][:pl.rowBytes])
		}
		s.Planes[p] = scene.Plane{Pix: dst, Stride: pl.rowBytes}
	}

	e.mu.Lock()
	e.latest, e.changed = i, true
	e.w, e.h = w, h
	if fpsN > 0 && fpsD > 0 {
		e.interval = time.Duration(int64(time.Second) * int64(fpsD) / int64(fpsN))
	}
	if e.state == media.Loading {
		e.state = media.Ready
	}
	wake := e.wake
	e.mu.Unlock()
	if wake != nil {
		wake()
	}
}

// gstMatrix is the YUV matrix of a GstVideoColorMatrix, or for an unknown
// one that of the video's size, as players guess it.
func gstMatrix(m uint32, h int) scene.YUVMatrix {
	switch m {
	case 3:
		return scene.BT709
	case 4:
		return scene.BT601
	case 6:
		return scene.BT2020
	}
	if h >= 720 {
		return scene.BT709
	}
	return scene.BT601
}

func le32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}
func le64(b []byte) uint64 { return uint64(le32(b)) | uint64(le32(b[4:]))<<32 }

// messages reads what the pipeline reports: that it prerolled, its end,
// an error, a stream's buffering.
func (e *gstEngine) messages() {
	defer close(e.msgDone)
	const types = gstMessageEOS | gstMessageError | gstMessageBuffering | gstMessageDurationChanged | gstMessageAsyncDone | gstMessageElement
	for {
		select {
		case <-e.quit:
			return
		default:
		}
		msg := gstBusTimedPopFiltered(e.bus, uint64(50*time.Millisecond), types)
		if msg == 0 {
			continue
		}
		kind := *(*uint32)(unsafe.Add(cptr(msg), gstMessageTypeOffset))
		e.handle(msg, kind)
		gstMiniObjectUnref(msg)
	}
}

func (e *gstEngine) handle(msg uintptr, kind uint32) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return
	}
	switch kind {
	case gstMessageElement:
		t := missingDecoder(msg)
		if !strings.HasPrefix(t, "video/") {
			return // another element's message, or a missing decoder of sound, which plays without
		}
		e.noDecoder = t
	case gstMessageAsyncDone:
		// Prerolled, after loading or a seek: a seek the pipeline did
		// not take yet goes now, the last of those asked for meanwhile.
		first := !e.prerolled
		e.prerolled, e.seeking, e.changing = true, false, false
		if first && e.noDecoder != "" && e.videoStreams() == 0 {
			// The sound plays, and no picture comes.
			e.state, e.err = media.Failed, errors.New("video: GStreamer has no decoder for "+e.noDecoder)
			gstElementSetState(e.pipe, gstStatePaused)
			break
		}
		if e.seekSet || first && e.rate != 1 {
			e.seekLocked(e.seekTo)
		}
		// It plays once it settled (applyState).
		e.applyState()
	case gstMessageEOS:
		if e.state == media.Loading && !e.sinkHadPicture() {
			// It played to its end, and no picture reached the sink, as
			// for a file of sound alone, or one whose frames GStreamer's AVI
			// demuxer dropped: it never was ready, and fails, as with
			// AVFoundation. One that loops would play again with none.
			e.state, e.err = media.Failed, errors.New("video: the system played the video to its end without a picture")
			e.applyState()
			break
		}
		if e.loop {
			e.seekLocked(0)
		} else {
			e.state = media.Ended
		}
	case gstMessageError:
		var gerr, debug uintptr
		gstMessageParseError(msg, &gerr, &debug)
		text := "GStreamer could not play the video"
		if gerr != 0 {
			if p := *(**byte)(unsafe.Add(cptr(gerr), 8)); p != nil {
				text = goString(p)
			}
			gErrorFree(gerr)
		}
		if debug != 0 {
			gFree(debug)
		}
		e.state, e.err = media.Failed, errors.New("video: "+text)
		e.seeking, e.changing = false, false
	case gstMessageBuffering:
		var percent int32
		gstMessageParseBuffering(msg, &percent)
		e.buffering = percent < 100
		if busy, ok := downloadBuffering(msg); ok {
			e.buffering = busy
		}
		switch {
		case e.buffering && e.state == media.Ready:
			e.state = media.Buffering
		case !e.buffering && e.state == media.Buffering:
			e.state = media.Ready
		}
		e.applyState()
	case gstMessageDurationChanged:
		e.durationNs = 0
	}
	if e.wake != nil {
		go e.wake()
	}
}

// downloadBuffering reports whether the element that posted a buffering
// message of a download, as the playbin's download buffer of a video over
// HTTP, buffers now, which the message may no longer tell: that element
// works the message out under its lock and posts it after, so the threads
// that write what came and read what the demuxer asks for can post theirs
// in the wrong order, the last a stale one under 100%, as when a demuxer
// reads the end of a short file the instant all of it came. It posts no
// other, and a video taken as buffering for good would never play.
func downloadBuffering(msg uintptr) (busy, ok bool) {
	var mode, in, out int32
	var left int64
	gstMessageParseBufferingStats(msg, &mode, &in, &out, &left)
	src := *(*uintptr)(unsafe.Add(cptr(msg), gstMessageSrcOffset))
	if mode != gstBufferingDownload || src == 0 {
		return false, false
	}
	q := gstQueryNewBuffering(gstFormatPercent)
	defer gstMiniObjectUnref(q)
	if !gstElementQuery(src, q) {
		return false, false
	}
	var b, percent int32
	gstQueryParseBufferingPercent(q, &b, &percent)
	return b != 0, true
}

// missingDecoder is the media type of a missing-plugin message of a
// decoder, as "video/x-av1", or "" for another message. Its structure
// tells it, as its text is translated.
func missingDecoder(msg uintptr) string {
	s := gstMessageGetStructure(msg)
	if s == 0 || !gstStructureHasName(s, "missing-plugin") {
		return ""
	}
	if t := gstStructureGetString(s, "type"); t == 0 || goString((*byte)(cptr(t))) != "decoder" {
		return ""
	}
	v := gstStructureGetValue(s, "detail")
	if v == 0 {
		return ""
	}
	caps := gstValueGetCaps(v)
	if caps == 0 {
		return ""
	}
	cs := gstCapsGetStructure(caps, 0)
	if cs == 0 {
		return ""
	}
	return goString((*byte)(cptr(gstStructureGetName(cs))))
}

// videoStreams is the video streams the playbin decodes (n-video).
func (e *gstEngine) videoStreams() int32 {
	var v gValue
	gValueInit(&v, gTypeInt)
	gObjectGetProperty(e.pipe, "n-video", &v)
	n := gValueGetInt(&v)
	gValueUnset(&v)
	return n
}

// cptr is the pointer of an address of C memory, which Go's collector
// does not move.
func cptr(a uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&a)) }

func goString(p *byte) string {
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

// applyState plays the pipeline when the player plays it, unless a
// stream fills its buffer.
//
// It plays only once it settled: prerolled, with no seek or change of its
// state under way, whose end applies it again (handle). A pipeline asked
// to play while it prerolls goes on to play by itself once it prerolled,
// on a thread of GStreamer's, and a pause asked for meanwhile, as a
// player paused as soon as it shows its first picture is, could leave it
// waiting for good for a preroll that never came, its seeks with it.
func (e *gstEngine) applyState() {
	if e.closed {
		return
	}
	if e.wantPlay && !e.buffering && e.state != media.Ended && e.state != media.Failed {
		if e.prerolled && !e.seeking && !e.changing {
			e.setState(gstStatePlaying)
		}
		return
	}
	e.setState(gstStatePaused)
}

// setState asks the pipeline for state, noting a change it completes
// later.
func (e *gstEngine) setState(state int32) {
	e.playing = state == gstStatePlaying
	if gstElementSetState(e.pipe, state) == gstStateChangeAsync {
		e.changing = true
	}
}

func (e *gstEngine) SetWake(wake func()) {
	e.mu.Lock()
	e.wake = wake
	e.mu.Unlock()
}

func (e *gstEngine) Frame(time.Time) (media.Picture, bool, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.latest < 0 {
		return media.Picture{}, false, false
	}
	changed := e.changed
	e.shown, e.changed = e.latest, false
	f := &e.ring[e.shown]
	s := &f.surface
	w, h := f.w, f.h
	return media.Picture{Surface: s, W: w, H: h, RGBA: func(dst []byte) []byte { return s.RGBA(dst, w, h) }}, changed, true
}

func (e *gstEngine) Interval() time.Duration { return 0 } // the appsink wakes the window

func (e *gstEngine) State() (media.State, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state, e.err
}

func (e *gstEngine) Size() (int, int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.w, e.h
}

func (e *gstEngine) Duration() time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.durationNs <= 0 && !e.closed {
		var d int64
		if gstElementQueryDuration(e.pipe, gstFormatTime, &d) && d > 0 {
			e.durationNs = d
		}
	}
	return time.Duration(max(e.durationNs, 0))
}

func (e *gstEngine) Position() time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return time.Duration(e.lastPosNs)
	}
	if e.seeking || e.seekSet && (!e.prerolled || e.changing) {
		return e.seekTo
	}
	var p int64
	if gstElementQueryPosition(e.pipe, gstFormatTime, &p) && p >= 0 {
		e.lastPosNs = p
	}
	return time.Duration(e.lastPosNs)
}

func (e *gstEngine) Play() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.wantPlay = true
	if e.state == media.Ended {
		e.state = media.Ready
		e.seekLocked(0)
	}
	e.applyState()
}

func (e *gstEngine) Pause() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.wantPlay = false
	e.applyState()
}

func (e *gstEngine) Seek(d time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state == media.Ended {
		e.state = media.Ready
	}
	e.seekLocked(d)
	e.applyState()
}

// seekLocked seeks the pipeline to d at the rate, or keeps d for once it
// prerolled, or prerolled again: of the seeks asked for meanwhile, as a
// slider dragged asks for them, the last goes.
//
// A pipeline that plays pauses first: one seeking as it plays prerolls
// again and goes on to play by itself, as one asked to play while it
// prerolls does (applyState). It plays again once the seek ended.
func (e *gstEngine) seekLocked(d time.Duration) {
	if e.closed {
		return
	}
	e.seekTo, e.seekSet = d, true
	e.lastPosNs = int64(d)
	if e.playing {
		e.setState(gstStatePaused)
	}
	if !e.prerolled || e.seeking || e.changing {
		return
	}
	if gstElementSeek(e.pipe, e.rate, gstFormatTime, gstSeekFlagFlush|gstSeekFlagAccurate, gstSeekTypeSet, int64(d), gstSeekTypeNone, -1) {
		e.seekSet, e.seeking = false, true
	}
}

func (e *gstEngine) SetLoop(loop bool) {
	e.mu.Lock()
	e.loop = loop
	e.mu.Unlock()
}

func (e *gstEngine) SetRate(r float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if r == e.rate {
		return
	}
	e.rate = r
	if e.prerolled {
		var p int64
		gstElementQueryPosition(e.pipe, gstFormatTime, &p)
		e.seekLocked(time.Duration(max(p, 0)))
	}
}

func (e *gstEngine) SetVolume(v float64) {
	setProperty(e.pipe, "volume", gTypeDouble, func(g *gValue) { gValueSetDouble(g, v) })
}

func (e *gstEngine) SetMuted(m bool) {
	setProperty(e.pipe, "mute", gTypeBoolean, func(g *gValue) { gValueSetBoolean(g, m) })
}

// Close stops the goroutines and pipeline.
func (e *gstEngine) Close() error {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return nil
	}
	e.closed = true
	e.wake = nil
	e.mu.Unlock()
	close(e.quit)
	gstBusSetFlushing(e.bus, true)
	<-e.msgDone
	gstElementSetState(e.pipe, gstStateNull)
	<-e.pullDone
	e.free()
	return nil
}

// NativePlayer returns the playbin's GstElement, or 0 once it is closed.
func (e *gstEngine) NativePlayer() uintptr {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return 0
	}
	return e.pipe
}

func (e *gstEngine) free() {
	if e.bus != 0 {
		gstObjectUnref(e.bus)
		e.bus = 0
	}
	if e.pipe != 0 {
		gstObjectUnref(e.pipe) // and the sink it took
		e.pipe, e.sink = 0, 0
	} else if e.sink != 0 {
		gstObjectUnref(e.sink)
		e.sink = 0
	}
	if e.memfd >= 0 {
		syscall.Close(e.memfd)
		e.memfd = -1
	}
}

var _ media.NativePlayer = (*gstEngine)(nil)
