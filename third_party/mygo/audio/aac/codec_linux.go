//go:build linux && !android && (amd64 || arm64 || loong64)

package aac

import (
	"encoding/hex"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo/audio/mp4"
)

// On Linux, raw AAC-LC packets are decoded through GStreamer (avdec_aac or
// faad), avoiding the LGPL go-aac dependency just as macOS uses AudioToolbox
// and Windows uses Media Foundation.

var (
	gstAACOnce sync.Once
	gstAACErr  error

	gstAACInit               func(argc, argv uintptr)
	gstAACParseLaunch        func(desc string, err *uintptr) uintptr
	gstAACBinGetByName       func(bin uintptr, name string) uintptr
	gstAACElementSetState    func(el uintptr, state int32) int32
	gstAACElementGetState    func(el uintptr, state, pending *int32, timeout uint64) int32
	gstAACElementFactoryFind func(name string) uintptr
	gstAACObjectUnref        func(obj uintptr)
	gstAACMiniObjectUnref    func(obj uintptr)
	gstAACBufferNewAllocate  func(alloc uintptr, size uint, params uintptr) uintptr
	gstAACBufferFill         func(buf uintptr, offset uint, src unsafe.Pointer, size uint) uint
	gstAACBufferMap          func(buf uintptr, info unsafe.Pointer, flags int32) bool
	gstAACBufferUnmap        func(buf uintptr, info unsafe.Pointer)
	gstAACAppSrcPushBuffer   func(src, buf uintptr) int32
	gstAACAppSrcEndOfStream  func(src uintptr) int32
	gstAACAppSinkTryPull     func(sink uintptr, timeout uint64) uintptr
	gstAACSampleGetBuffer    func(sample uintptr) uintptr
	gstAACGErrorFree         func(err uintptr)
)

const (
	gstAACStateNull    = 1
	gstAACStateReady   = 2
	gstAACStatePlaying = 4
	gstAACMapRead      = 1
	gstAACPullTimeout  = 500_000_000 // 500 ms
	gstAACDrainTimeout = 50_000_000  // 50 ms
	// GstMapInfo on 64-bit Linux: memory(8) + flags(4+pad4) + data(8) + size(8) + maxsize(8) + user_data[4](32) + _gst_reserved[4](32) = 104 bytes.
	gstAACMapInfoSize = 128
	gstAACMapDataOff  = 16
	gstAACMapSizeOff  = 24
)

func loadGStreamerAAC() error {
	gstAACOnce.Do(func() {
		var libs [3]uintptr
		for i, name := range []string{"libgstreamer-1.0.so.0", "libgstapp-1.0.so.0", "libglib-2.0.so.0"} {
			h, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
			if err != nil {
				gstAACErr = fmt.Errorf("aac: GStreamer unavailable: %w", err)
				return
			}
			libs[i] = h
		}
		defer func() {
			if v := recover(); v != nil {
				gstAACErr = fmt.Errorf("aac: GStreamer: %v", v)
			}
		}()
		gst, app, glib := libs[0], libs[1], libs[2]
		purego.RegisterLibFunc(&gstAACInit, gst, "gst_init")
		purego.RegisterLibFunc(&gstAACParseLaunch, gst, "gst_parse_launch")
		purego.RegisterLibFunc(&gstAACBinGetByName, gst, "gst_bin_get_by_name")
		purego.RegisterLibFunc(&gstAACElementSetState, gst, "gst_element_set_state")
		purego.RegisterLibFunc(&gstAACElementGetState, gst, "gst_element_get_state")
		purego.RegisterLibFunc(&gstAACElementFactoryFind, gst, "gst_element_factory_find")
		purego.RegisterLibFunc(&gstAACObjectUnref, gst, "gst_object_unref")
		purego.RegisterLibFunc(&gstAACMiniObjectUnref, gst, "gst_mini_object_unref")
		purego.RegisterLibFunc(&gstAACBufferNewAllocate, gst, "gst_buffer_new_allocate")
		purego.RegisterLibFunc(&gstAACBufferFill, gst, "gst_buffer_fill")
		purego.RegisterLibFunc(&gstAACBufferMap, gst, "gst_buffer_map")
		purego.RegisterLibFunc(&gstAACBufferUnmap, gst, "gst_buffer_unmap")
		purego.RegisterLibFunc(&gstAACAppSrcPushBuffer, app, "gst_app_src_push_buffer")
		purego.RegisterLibFunc(&gstAACAppSrcEndOfStream, app, "gst_app_src_end_of_stream")
		purego.RegisterLibFunc(&gstAACAppSinkTryPull, app, "gst_app_sink_try_pull_sample")
		purego.RegisterLibFunc(&gstAACSampleGetBuffer, gst, "gst_sample_get_buffer")
		purego.RegisterLibFunc(&gstAACGErrorFree, glib, "g_error_free")
		gstAACInit(0, 0)
	})
	return gstAACErr
}

func gstAACHasElement(name string) bool {
	f := gstAACElementFactoryFind(name)
	if f == 0 {
		return false
	}
	gstAACObjectUnref(f)
	return true
}

func gstAACPtr(a uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&a)) }

func gstAACCString(p uintptr) string {
	if p == 0 {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(gstAACPtr(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(gstAACPtr(p)), n))
}

func gstAACGError(gerr uintptr) string {
	if gerr == 0 {
		return ""
	}
	msg := gstAACCString(*(*uintptr)(unsafe.Add(gstAACPtr(gerr), 8)))
	gstAACGErrorFree(gerr)
	return msg
}

type linuxCodec struct {
	mu   sync.Mutex
	cfg  aacConfig
	desc string
	pipe uintptr
	src  uintptr
	sink uintptr
}

// NewCodec returns a decoder of raw AAC-LC packets configured by an
// AudioSpecificConfig, backed by GStreamer on Linux.
func NewCodec(asc []byte) (mp4.Codec, error) {
	cfg, err := parseASC(asc)
	if err != nil {
		return nil, err
	}
	if err := loadGStreamerAAC(); err != nil {
		return nil, err
	}
	dec := ""
	for _, cand := range []string{"avdec_aac", "faad"} {
		if gstAACHasElement(cand) {
			dec = cand
			break
		}
	}
	if dec == "" {
		return nil, errors.New("aac: no GStreamer AAC decoder (install gstreamer1.0-libav or gstreamer1.0-plugins-bad)")
	}
	desc := fmt.Sprintf(
		"appsrc name=src format=time caps=\"audio/mpeg,mpegversion=4,stream-format=raw,rate=%d,channels=%d,codec_data=(buffer)%s\""+
			" ! %s ! audioconvert ! audio/x-raw,format=F32LE,rate=%d,channels=2,layout=interleaved"+
			" ! appsink name=sink sync=false max-buffers=8",
		cfg.rate, cfg.channels, hex.EncodeToString(asc), dec, cfg.rate,
	)
	c := &linuxCodec{cfg: cfg, desc: desc}
	if err := c.start(); err != nil {
		return nil, err
	}
	runtime.SetFinalizer(c, (*linuxCodec).close)
	return c, nil
}

func (c *linuxCodec) start() error {
	var gerr uintptr
	pipe := gstAACParseLaunch(c.desc, &gerr)
	if pipe == 0 || gerr != 0 {
		msg := gstAACGError(gerr)
		if pipe != 0 {
			gstAACObjectUnref(pipe)
		}
		return fmt.Errorf("aac: GStreamer: %s", msg)
	}
	src := gstAACBinGetByName(pipe, "src")
	sink := gstAACBinGetByName(pipe, "sink")
	if src == 0 || sink == 0 {
		if src != 0 {
			gstAACObjectUnref(src)
		}
		if sink != 0 {
			gstAACObjectUnref(sink)
		}
		gstAACObjectUnref(pipe)
		return errors.New("aac: GStreamer pipeline missing appsrc or appsink")
	}
	if gstAACElementSetState(pipe, gstAACStatePlaying) == 0 {
		gstAACElementSetState(pipe, gstAACStateNull)
		gstAACObjectUnref(src)
		gstAACObjectUnref(sink)
		gstAACObjectUnref(pipe)
		return errors.New("aac: GStreamer failed to start")
	}
	c.pipe, c.src, c.sink = pipe, src, sink
	return nil
}

func (c *linuxCodec) stopLocked() {
	if c.pipe != 0 {
		gstAACElementSetState(c.pipe, gstAACStateNull)
	}
	if c.src != 0 {
		gstAACObjectUnref(c.src)
		c.src = 0
	}
	if c.sink != 0 {
		gstAACObjectUnref(c.sink)
		c.sink = 0
	}
	if c.pipe != 0 {
		gstAACObjectUnref(c.pipe)
		c.pipe = 0
	}
}

func (c *linuxCodec) close() {
	c.mu.Lock()
	c.stopLocked()
	c.mu.Unlock()
}

func (c *linuxCodec) SampleRate() int   { return c.cfg.rate }
func (c *linuxCodec) Preroll() int      { return 1 }
func (c *linuxCodec) PacketFrames() int { return FrameLength }

func (c *linuxCodec) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopLocked()
	_ = c.start()
}

func (c *linuxCodec) Decode(dst []float32, packet []byte) ([]float32, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(packet) == 0 {
		return dst, nil
	}
	if c.pipe == 0 {
		if err := c.start(); err != nil {
			return dst, err
		}
	}
	buf := gstAACBufferNewAllocate(0, uint(len(packet)), 0)
	if buf == 0 {
		return dst, errors.New("aac: GStreamer buffer allocation failed")
	}
	gstAACBufferFill(buf, 0, unsafe.Pointer(&packet[0]), uint(len(packet)))
	runtime.KeepAlive(packet)
	if r := gstAACAppSrcPushBuffer(c.src, buf); r != 0 {
		return dst, fmt.Errorf("aac: GStreamer push failed (%d)", r)
	}
	return c.pullSamples(dst, gstAACPullTimeout), nil
}

func (c *linuxCodec) Drain(dst []float32) ([]float32, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pipe == 0 {
		return dst, nil
	}
	gstAACAppSrcEndOfStream(c.src)
	for {
		before := len(dst)
		dst = c.pullSamples(dst, gstAACDrainTimeout)
		if len(dst) == before {
			break
		}
	}
	return dst, nil
}

func (c *linuxCodec) pullSamples(dst []float32, timeout uint64) []float32 {
	sample := gstAACAppSinkTryPull(c.sink, timeout)
	if sample == 0 {
		return dst
	}
	defer gstAACMiniObjectUnref(sample)
	buf := gstAACSampleGetBuffer(sample)
	if buf == 0 {
		return dst
	}
	var info [gstAACMapInfoSize]byte
	if !gstAACBufferMap(buf, unsafe.Pointer(&info[0]), gstAACMapRead) {
		return dst
	}
	defer gstAACBufferUnmap(buf, unsafe.Pointer(&info[0]))
	dataPtr := *(*uintptr)(unsafe.Pointer(&info[gstAACMapDataOff]))
	size := *(*uint)(unsafe.Pointer(&info[gstAACMapSizeOff]))
	n := int(size / 4)
	if dataPtr != 0 && n > 0 {
		floats := unsafe.Slice((*float32)(gstAACPtr(dataPtr)), n)
		dst = append(dst, floats...)
	}
	return dst
}
