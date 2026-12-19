//go:build linux && !android && (amd64 || arm64 || loong64)

package render

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"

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
