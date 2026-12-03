package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

func TestSurfaceResizeDuringFrameSchedulesRelayout(t *testing.T) {
	resize := false
	var tt *repaintTester
	tt = newRepaintTester(func(c *context) {
		coreBox(c).Fill().Draw(func(p *Painter, r Rect) {
			if resize {
				resize = false
				tt.h.w = 340
				tt.rt.event(platform.SurfaceEvent{Kind: platform.SurfaceResize})
			}
		})
	})
	// Native layout can resize the surface during the frame currently drawing.
	resize = true
	tt.rt.requestFrame()
	if _, more := tt.frame(0); !more {
		t.Fatal("surface resize during a frame requested no replacement frame")
	}
	if built, more := tt.frame(0); !built || more || tt.rt.painted[0] != 340 {
		t.Fatalf("without pointer input: rebuilt=%v, viewport=%v", built, tt.rt.painted)
	}
}

func TestSurfaceResizeRelayoutWithoutPointer(t *testing.T) {
	tt := newRepaintTester(func(c *context) { coreBox(c).Fill() })
	tt.h.requested.Store(false)
	tt.h.w = 340
	tt.rt.event(platform.SurfaceEvent{Kind: platform.SurfaceResize})
	if !tt.h.requested.Load() {
		t.Fatal("surface resize requested no frame")
	}
	if built, more := tt.frame(0); !built || more || tt.rt.painted[0] != 340 {
		t.Fatalf("without pointer input: rebuilt=%v, viewport=%v", built, tt.rt.painted)
	}
}
