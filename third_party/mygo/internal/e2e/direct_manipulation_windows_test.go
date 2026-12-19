//go:build windows && (amd64 || arm64)

package e2e

import (
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	win "github.com/egoist/mygo/internal/windows"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestContentWindowDirectManipulationScroll has the surface's
// DirectManipulation viewport move its content by 300 DIPs, animated, as
// its inertia would after a touchpad's flick: the content scrolls by its
// moves, precisely, as far, through the callbacks, the updates at the
// display's refreshes and the reading of the content's transform that a
// touchpad's scrolling goes through, which no test can make (#3201).
func TestContentWindowDirectManipulationScroll(t *testing.T) {
	var frames, precise, notches atomic.Int32
	var began, ends, unbalanced atomic.Int32 // the phases of the touchpad's gestures
	var content ui.Element // main thread only
	w := newWindow(t, mygo.WindowOptions{
		Title: "DirectManipulation", Width: 400, Height: 400,
		Content: ui.View(func() {
			ui.ScrollView().Style(fill).Draw(countFrames(&frames)).
				OnScroll(func(ev ui.ScrollEvent) bool {
					if ev.Precise {
						precise.Add(1)
					} else {
						notches.Add(1)
					}
					switch ev.Phase {
					case ui.ScrollBegan:
						if began.Load() != ends.Load() {
							unbalanced.Add(1)
						}
						began.Add(1)
					case ui.ScrollMoved:
						if began.Load() == ends.Load() {
							unbalanced.Add(1)
						}
					case ui.ScrollEnded, ui.ScrollCanceled:
						ends.Add(1)
						if ev.DX != 0 || ev.DY != 0 || began.Load() != ends.Load() {
							unbalanced.Add(1)
						}
					}
					return false
				}).
				Children(func() { content = ui.Box().Style(s.Width(400), s.Height(20000)) })
		}),
	})
	scrolled := func() float32 { return onMain(func() float32 { return -content.Bounds().Y }) }
	eventually(t, "the native frame built", func() bool { return frames.Load() > 0 })
	viewport := func() (events int, idle, ok bool) {
		mygo.RunOnMain(func() { events, idle, ok = win.TestDirectManipulation(w.NativeHandle()) })
		return events, idle, ok
	}
	var ok bool
	mygo.RunOnMain(func() { ok = win.TestDirectManipulationAnimate(w.NativeHandle(), 300) })
	if !ok {
		t.Fatal("the surface has no DirectManipulation viewport")
	}
	eventually(t, "the viewport's content moved and came to rest", func() bool {
		events, idle, _ := viewport()
		return events > 0 && idle
	})
	events, _, _ := viewport()
	t.Logf("scrolled %.2f DIPs in %d events from the viewport", scrolled(), events)
	if got := scrolled(); got < 298 || got > 302 {
		t.Errorf("the content moved by 300 DIPs scrolled %v DIPs, want 300", got)
	}
	if notches.Load() != 0 || precise.Load() == 0 {
		t.Errorf("%d precise and %d notched scroll events, want only precise ones", precise.Load(), notches.Load())
	}
	// The animation moves the content as inertia does, or as fingers
	// would: either way each gesture that began ended, once.
	t.Logf("%d gestures began, %d ended", began.Load(), ends.Load())
	if began.Load() != ends.Load() || unbalanced.Load() != 0 {
		t.Errorf("%d gestures began and %d ended, %d phases out of order", began.Load(), ends.Load(), unbalanced.Load())
	}
}
