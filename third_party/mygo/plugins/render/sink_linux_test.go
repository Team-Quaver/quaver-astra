//go:build linux && !android && (amd64 || arm64 || loong64)

package render

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo/internal/wait"
)

// inNative reports whether a goroutine is in a native call that method,
// one of gstSink's, made.
func inNative(method string) bool {
	buf := make([]byte, 1<<20)
	for g := range strings.SplitSeq(string(buf[:runtime.Stack(buf, true)]), "\n\n") {
		state, _, _ := strings.Cut(g, "\n")
		if strings.Contains(state, "[syscall") && strings.Contains(g, "(*gstSink)."+method+"(") {
			return true
		}
	}
	return false
}

// TestCancelStalledPipeline cancels a video whose pipeline has stalled, as
// one whose encoder stops does: the sink returns, whether it waits for the
// pipeline to take a frame or to end.
func TestCancelStalledPipeline(t *testing.T) {
	if err := loadGStreamer(); err != nil {
		t.Skip(err)
	}
	pix := make([]byte, 16*16*4)
	for _, c := range []struct {
		name   string
		frames int
		// waits is the method that waits for the pipeline, after frames.
		waits string
		wait  func(s *gstSink) error
	}{
		// The first sink holds a frame, and its appsrc the next: the third
		// waits, pushed as the fourth comes.
		{"push", 3, "flush", func(s *gstSink) error {
			if err := s.frame(3, pix); err != nil {
				return err
			}
			return s.close()
		}},
		{"end", 1, "end", (*gstSink).close},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			// The second sink gets nothing, so the pipeline neither plays
			// nor ends.
			pipe := gstParseLaunch("appsrc name=video format=time block=true max-bytes=1 ! fakesink  appsrc ! fakesink", new(uintptr))
			if pipe == 0 {
				t.Fatal("no pipeline")
			}
			s := &gstSink{ctx: ctx, spec: videoSpec{w: 16, h: 16, num: 30, den: 1}, pipe: pipe}
			s.bus, s.video = gstElementGetBus(pipe), gstBinGetByName(pipe, "video")
			s.watch()
			if gstElementSetState(pipe, gstStatePlaying) == 0 {
				t.Fatal("cannot play")
			}
			for i := range c.frames {
				if err := s.frame(i, pix); err != nil {
					t.Fatal(err)
				}
			}
			done := make(chan error, 1)
			go func() { done <- c.wait(s) }()
			wait.Until(t, "the wait for the pipeline", func() bool { return inNative(c.waits) })
			cancel()
			if err := wait.For(t, "the end of the video", done); !errors.Is(err, context.Canceled) {
				t.Errorf("canceled: %v", err)
			}
		})
	}
}

// gstObjectStringProp reads a string GObject property from obj and frees it.
func gstObjectStringProp(t *testing.T, obj uintptr, prop string) string {
	t.Helper()
	lib, err := purego.Dlopen("libgobject-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	var getStr func(obj uintptr, prop string, out *uintptr, end uintptr)
	purego.RegisterLibFunc(&getStr, lib, "g_object_get")
	var ptr uintptr
	getStr(obj, prop, &ptr, 0)
	if ptr == 0 {
		return ""
	}
	defer gFree(ptr)
	return cString(ptr)
}

// TestMP4FaststartFileBesideOutput checks that mp4mux stages its faststart
// temporary file next to the output path instead of /tmp, and removes it
// both after a completed encode and after an abort.
func TestMP4FaststartFileBesideOutput(t *testing.T) {
	if err := loadGStreamer(); err != nil {
		t.Skip(err)
	}
	const w, h = 64, 64
	pix := make([]byte, w*h*4)
	for i := 0; i < len(pix); i += 4 {
		pix[i+2] = 0x80
		pix[i+3] = 0xff
	}

	t.Run("close", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "my out.mp4")
		s, err := newVideoSink(context.Background(), videoSpec{
			path:      out,
			container: mp4,
			codec:     H264,
			w:         w,
			h:         h,
			num:       30,
			den:       1,
			bitrate:   500_000,
		}, nil)
		if errors.Is(err, errors.ErrUnsupported) {
			t.Skip(err)
		}
		if err != nil {
			t.Fatal(err)
		}
		gs := s.(*gstSink)
		wantFaststart := out + ".faststart"
		if gs.faststart != wantFaststart {
			gs.abort()
			t.Fatalf("faststart = %q, want %q", gs.faststart, wantFaststart)
		}
		mux := gstBinGetByName(gs.pipe, "mux")
		if mux == 0 {
			gs.abort()
			t.Fatal("mux element missing from pipeline")
		}
		gotProp := gstObjectStringProp(t, mux, "faststart-file")
		gstObjectUnref(mux)
		if gotProp != wantFaststart {
			gs.abort()
			t.Fatalf("mp4mux faststart-file = %q, want %q", gotProp, wantFaststart)
		}
		for i := range 10 {
			if err := gs.frame(i, pix); err != nil {
				gs.abort()
				t.Fatal(err)
			}
		}
		if err := gs.close(); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(out)
		if err != nil || info.Size() == 0 {
			t.Fatalf("output mp4 missing or empty: info=%v err=%v", info, err)
		}
		if _, err := os.Stat(wantFaststart); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("faststart file not cleaned up after close: %v", err)
		}
	})

	t.Run("abort", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "abort.mp4")
		s, err := newVideoSink(context.Background(), videoSpec{
			path:      out,
			container: mp4,
			codec:     H264,
			w:         w,
			h:         h,
			num:       30,
			den:       1,
			bitrate:   500_000,
		}, nil)
		if errors.Is(err, errors.ErrUnsupported) {
			t.Skip(err)
		}
		if err != nil {
			t.Fatal(err)
		}
		gs := s.(*gstSink)
		for i := range 5 {
			if err := gs.frame(i, pix); err != nil {
				gs.abort()
				t.Fatal(err)
			}
		}
		gs.abort()
		if _, err := os.Stat(out + ".faststart"); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("faststart file leaked after abort: %v", err)
		}
	})
}
