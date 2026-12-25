//go:build linux && !android && (amd64 || arm64 || loong64)

package video

import (
	"bytes"
	_ "embed"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// rgb.webm is rgb.mp4 in WebM, VP9 with Opus, a keyframe at each colour,
// made with ffmpeg (libvpx-vp9 -g 4, libopus): its index is at its end,
// as ffmpeg writes a file's.
//
//go:embed testdata/rgb.webm
var rgbWebM []byte

// TestDownloadsOverHTTP checks that a video over HTTP is buffered in a
// file, which GStreamer's demuxers read where they ask, and one from a
// file is not.
func TestDownloadsOverHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "rgb.webm", time.Time{}, bytes.NewReader(rgbWebM))
	}))
	t.Cleanup(srv.Close)
	path := filepath.Join(t.TempDir(), "rgb.webm")
	if err := os.WriteFile(path, rgbWebM, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct {
		name      string
		src       source
		downloads bool
	}{
		{"OpenURL", source{url: srv.URL + "/rgb.webm"}, true},
		{"Open", source{url: fileURL(path), path: path}, false},
	} {
		t.Run(v.name, func(t *testing.T) {
			eng, err := newEngine(v.src)
			if err != nil {
				t.Skip(err)
			}
			defer eng.Close()
			e := eng.(*gstEngine)
			var g gValue
			gValueInit(&g, gTypeFromName("GstPlayFlags"))
			gObjectGetProperty(e.pipe, "flags", &g)
			flags := gValueGetFlags(&g)
			gValueUnset(&g)
			if got := flags&gstPlayFlagDownload != 0; got != v.downloads {
				t.Errorf("download buffering %v (flags %#x), want %v", got, flags, v.downloads)
			}
		})
	}
}

// TestShortWebMSeeksOverHTTP checks that a short WebM over HTTP shows the
// picture a first seek asks for: GStreamer's Matroska demuxer, reading it
// as it came, failed 1 in 5 of those, "Could not demultiplex stream", as
// it sought for the index at the file's end, all of which it had, and
// again for the picture while the first seek still flushed. Only a first
// seek looks for the index, so each try opens the video anew.
func TestShortWebMSeeksOverHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "rgb.webm", time.Time{}, bytes.NewReader(rgbWebM))
	}))
	t.Cleanup(srv.Close)
	for range 20 {
		p, tt, shows := played(t, func() (*ui.VideoPlayer, error) { return OpenURL(srv.URL + "/rgb.webm") })
		p.Pause()
		p.Seek(600 * time.Millisecond)
		wait.Until(t, "the picture at 600ms", func() bool {
			tt.Frame()
			checkErr(t, p)
			return near(shows(), green)
		})
		p.Close()
	}
}

// TestStaleDownloadBuffering checks that a video over HTTP plays when the
// last buffering message of its download is a stale one, under 100%,
// after the download buffer stopped buffering: that element posts its
// messages after it lets go of its lock, so two of its threads can post
// theirs in the wrong order, as for a short AVI whose index, at its end,
// the demuxer reads as the last of it comes. It posts no other after it.
func TestStaleDownloadBuffering(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "rgb.webm", time.Time{}, bytes.NewReader(rgbWebM))
	}))
	t.Cleanup(srv.Close)
	eng, err := newEngine(source{url: srv.URL + "/rgb.webm"})
	if err != nil {
		t.Skip(err)
	}
	defer eng.Close()
	e := eng.(*gstEngine)
	dl := elementOfType(t, e.pipe, "GstDownloadBuffer")
	wait.Until(t, "the first picture, and the whole video downloaded", func() bool {
		st, err := e.State()
		if err != nil {
			t.Fatal(err)
		}
		e.mu.Lock()
		buffering := e.buffering
		e.mu.Unlock()
		busy, ok := downloadBufferingOf(dl)
		return st == ui.VideoReady && !buffering && ok && !busy
	})
	var newBuffering func(src uintptr, percent int32) uintptr
	var setStats func(msg uintptr, mode, avgIn, avgOut int32, left int64)
	var post func(el, msg uintptr) bool
	lib := gstLib(t)
	purego.RegisterLibFunc(&newBuffering, lib, "gst_message_new_buffering")
	purego.RegisterLibFunc(&setStats, lib, "gst_message_set_buffering_stats")
	purego.RegisterLibFunc(&post, lib, "gst_element_post_message")
	msg := newBuffering(dl, 1)
	setStats(msg, gstBufferingDownload, 0, 0, -1)
	post(dl, msg)
	eng.Play()
	wait.Until(t, "the end", func() bool {
		st, err := e.State()
		if err != nil {
			t.Fatal(err)
		}
		return st == ui.VideoEnded
	})
}

// TestEndBeforeSeekPassedOver checks that an end the pipeline said before
// a seek, which its bus still held as the seek started, does not end the
// video as it plays on from where it was sought.
func TestEndBeforeSeekPassedOver(t *testing.T) {
	eng, err := newEngine(source{data: rgbWebM})
	if err != nil {
		t.Skip(err)
	}
	defer eng.Close()
	e := eng.(*gstEngine)
	wait.Until(t, "the first picture", func() bool {
		st, err := e.State()
		if err != nil {
			t.Fatal(err)
		}
		return st == ui.VideoReady
	})
	var newEOS func(src uintptr) uintptr
	var post func(el, msg uintptr) bool
	lib := gstLib(t)
	purego.RegisterLibFunc(&newEOS, lib, "gst_message_new_eos")
	purego.RegisterLibFunc(&post, lib, "gst_element_post_message")
	// Under mu, which the bus's reader takes for each message: it reads
	// the end after the seek started.
	e.mu.Lock()
	post(e.pipe, newEOS(e.pipe))
	e.seekLocked(0)
	e.applyState()
	e.mu.Unlock()
	wait.Until(t, "the seek done", func() bool {
		e.mu.Lock()
		defer e.mu.Unlock()
		return !e.seeking && !e.seekSet
	})
	if st, _ := e.State(); st == ui.VideoEnded {
		t.Fatal("an end said before the seek ended it")
	}
}

// downloadBufferingOf asks a download buffer whether it buffers.
func downloadBufferingOf(el uintptr) (busy, ok bool) {
	q := gstQueryNewBuffering(gstFormatPercent)
	defer gstMiniObjectUnref(q)
	if !gstElementQuery(el, q) {
		return false, false
	}
	var b, percent int32
	gstQueryParseBufferingPercent(q, &b, &percent)
	return b != 0, true
}

func gstLib(t *testing.T) uintptr {
	t.Helper()
	lib, err := purego.Dlopen("libgstreamer-1.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

// elementOfType is the element of a type in a bin, or in the bins in it,
// which it waits for: a playbin makes its elements as it learns the
// stream.
func elementOfType(t *testing.T, bin uintptr, typeName string) uintptr {
	t.Helper()
	var iterate func(bin uintptr) uintptr
	var next func(it uintptr, v *gValue) int32
	var free func(it uintptr)
	var getObject func(v *gValue) uintptr
	lib := gstLib(t)
	purego.RegisterLibFunc(&iterate, lib, "gst_bin_iterate_recurse")
	purego.RegisterLibFunc(&next, lib, "gst_iterator_next")
	purego.RegisterLibFunc(&free, lib, "gst_iterator_free")
	gobject, err := purego.Dlopen("libgobject-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	purego.RegisterLibFunc(&getObject, gobject, "g_value_get_object")
	var found uintptr
	wait.Until(t, "the playbin's "+typeName, func() bool {
		want := gTypeFromName(typeName)
		if want == 0 {
			return false
		}
		it := iterate(bin)
		defer free(it)
		for {
			var v gValue
			r := next(it, &v)
			if r != 1 { // GST_ITERATOR_OK; a resync tries again
				return false
			}
			el := getObject(&v)
			// G_OBJECT_TYPE: the first word of its class, its first word.
			typ := *(*uintptr)(cptr(*(*uintptr)(cptr(el))))
			gValueUnset(&v)
			if typ == want {
				found = el // the bin keeps it
				return true
			}
		}
	})
	return found
}

// sound.mp4 is 0.5 s of silent AAC in MP4, with no video, made with
// ffmpeg from lavfi's anullsrc.
//
//go:embed testdata/sound.mp4
var soundMP4 []byte

// TestEndsWithoutPicture checks that a video that plays to its end
// without a picture reaching the sink, as one of sound alone, fails,
// rather than end without ever being ready, or play again for good when
// it loops, and stays failed when played again.
func TestEndsWithoutPicture(t *testing.T) {
	for _, loop := range []bool{false, true} {
		t.Run(map[bool]string{false: "once", true: "looping"}[loop], func(t *testing.T) {
			p, err := OpenData(soundMP4)
			if err != nil {
				t.Skip(err)
			}
			t.Cleanup(p.Close)
			p.SetMuted(true)
			p.SetLoop(loop)
			tt := ui.NewTester(func() { ui.Video(p).Style(style.Width(64), style.Height(48)) }, 64, 48)
			wait.Until(t, "an error", func() bool {
				tt.Frame()
				if p.Ready() {
					t.Fatal("a video of sound alone is ready")
				}
				return p.Err() != nil
			})
			if !strings.Contains(p.Err().Error(), "without a picture") {
				t.Fatalf("error %v, want one of no picture", p.Err())
			}
			p.Play()
			tt.Frame()
			if p.Playing() || p.Ended() {
				t.Errorf("after Play: playing %v, ended %v", p.Playing(), p.Ended())
			}
		})
	}
}

// TestDMABUFFrames checks that where the device the windows draw with
// imports NV12 in DMA-BUFs, and a decoder on the GPU (VA-API's) decodes
// the video, its frames come in DMA-BUFs, which the GPU draws as the
// same frames in memory show, and that the renderer lets go of each frame
// it held once it drew it.
func TestDMABUFFrames(t *testing.T) {
	if len(nv12Modifiers()) == 0 {
		t.Skip("the GPU imports no NV12 in DMA-BUFs")
	}
	first := func(t *testing.T) (*gstEngine, shownFrame) {
		t.Helper()
		eng, err := newEngine(source{data: rgbWebM})
		if err != nil {
			t.Skip(err)
		}
		t.Cleanup(func() { eng.Close() })
		e := eng.(*gstEngine)
		wait.Until(t, "the first picture", func() bool {
			if _, err := e.State(); err != nil {
				t.Fatal(err)
			}
			_, _, ok := e.Frame(time.Now())
			return ok
		})
		return e, e.shownFrame()
	}
	e, pic := first(t)
	if pic.Surface.DMABUF == nil {
		t.Skip("no decoder hands its frames over in DMA-BUFs")
	}
	got := pic.RGBA(nil)
	if got == nil {
		t.Fatal("the frame in DMA-BUFs read back no pixels")
	}
	// The frame read back, and so drawn, was held while the GPU read it,
	// and is held by the engine alone now.
	e.mu.Lock()
	sample := e.ring[e.shown].sample
	e.mu.Unlock()
	if refs := *(*int32)(unsafe.Add(cptr(sample), 8)); refs != 1 {
		t.Errorf("the sample shown has %d references once drawn, want the engine's alone", refs)
	}

	defer func(f func() []uint64) { nv12Modifiers = f }(nv12Modifiers)
	nv12Modifiers = func() []uint64 { return nil }
	_, mem := first(t)
	if mem.Surface.DMABUF != nil || mem.W != pic.W || mem.H != pic.H {
		t.Fatalf("the frame in memory is %d×%d, in DMA-BUFs %v", mem.W, mem.H, mem.Surface.DMABUF != nil)
	}
	want := mem.RGBA(nil)
	worst := 0
	for i := range want {
		worst = max(worst, abs(int(got[i])-int(want[i])))
	}
	// The shader and the CPU round the conversion differently, and filter
	// the chroma a little differently.
	if worst > 6 {
		t.Errorf("the frame in DMA-BUFs differs from it in memory by up to %d", worst)
	}
}

func abs(v int) int { return max(v, -v) }

// shownFrame is the frame the engine's Frame last returned a picture of,
// with the conversion that picture reads its pixels with.
type shownFrame struct {
	Surface *scene.Surface
	W, H    int
	RGBA    func(dst []byte) []byte
}

func (e *gstEngine) shownFrame() shownFrame {
	e.mu.Lock()
	defer e.mu.Unlock()
	f := &e.ring[e.shown]
	s, w, h := &f.surface, f.w, f.h
	rgba := func(dst []byte) []byte { return s.RGBA(dst, w, h) }
	if s.DMABUF != nil {
		rgba = func(dst []byte) []byte { return e.readBack(s, w, h, dst) }
	}
	return shownFrame{s, w, h, rgba}
}
