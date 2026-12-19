//go:build windows && (amd64 || arm64)

package windows

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestDMTracker feeds the tracker of a DirectManipulation viewport what
// Windows tells of a touchpad's gestures: a scroll follows the content's
// moves, goes on as momentum once the fingers leave, and ends with the
// content put back; fingers landing during the inertia begin a new
// scroll; a pinch stays one to its end; a transform that did not change,
// or a scale of 0, sends nothing. A scroll of the fingers begins with its
// first move and ends as they leave, or as it turns into a pinch.
func TestDMTracker(t *testing.T) {
	type want struct {
		g          dmGesture
		phase      platform.ScrollPhase
		dx, dy, by float32
	}
	const (
		none    = platform.ScrollNoPhase
		began   = platform.ScrollBegan
		moved   = platform.ScrollMoved
		ended   = platform.ScrollEnded
		enabled = 1
	)
	tr := newDMTracker()
	content := func(scale, x, y float32, w want) {
		t.Helper()
		g, phase, dx, dy, by := tr.content(scale, x, y)
		if g != w.g || phase != w.phase || dx != w.dx || dy != w.dy || by != w.by {
			t.Errorf("content(%v, %v, %v) = %v, %v, %v, %v, %v, want %+v", scale, x, y, g, phase, dx, dy, by, w)
		}
	}
	status := func(current, previous int32, reset, ended bool) {
		t.Helper()
		if r, e := tr.status(current, previous); r != reset || e != ended {
			t.Errorf("status(%d, %d) resets %v and ends %v, want %v and %v", current, previous, r, e, reset, ended)
		}
	}

	// A scroll, then its inertia, then its end.
	status(dmRunning, enabled, false, false)
	content(1, 0, -10, want{dmScroll, began, 0, -10, 1})
	content(1, 0, -10, want{dmIdle, none, 0, 0, 1}) // unchanged
	content(1, 2, -25, want{dmScroll, moved, 2, -15, 1})
	status(dmInertia, dmRunning, false, true) // the fingers left
	content(1, 2, -40, want{dmFling, none, 0, -15, 1})
	status(dmReady, dmInertia, true, false)
	status(dmReady, dmReady, false, false)
	// Put back, the content starts from 0 again.
	content(1, 0, 5, want{dmScroll, began, 0, 5, 1})
	// Fingers land during the inertia: a new scroll.
	status(dmRunning, enabled, false, false)
	status(dmInertia, dmRunning, false, true)
	content(1, 0, 20, want{dmFling, none, 0, 15, 1})
	status(dmRunning, dmInertia, false, false)
	content(1, 0, 22, want{dmScroll, began, 0, 2, 1})
	status(dmReady, dmRunning, true, true) // left without inertia
	// A ready viewport not moved has nothing to put back, nor fingers
	// that did not scroll a scroll to end.
	status(dmRunning, dmReady, false, false)
	status(dmReady, dmRunning, false, false)

	// A pinch, which may begin as a scroll, which ends, and does not go
	// on as momentum.
	status(dmRunning, dmReady, false, false)
	content(1, 1, 1, want{dmScroll, began, 1, 1, 1})
	content(2, 1, 1, want{dmPinch, ended, 0, 0, 2})
	content(3, 1, 1, want{dmPinch, none, 0, 0, 1.5})
	content(3, 1, 1, want{dmIdle, none, 0, 0, 1})
	status(dmInertia, dmRunning, false, false)
	content(3, 1, 3, want{dmPinch, none, 0, 2, 1})
	content(0, 1, 9, want{dmIdle, none, 0, 0, 1}) // scale 0
	status(dmReady, dmInertia, true, false)
	content(1, 0, 1, want{dmScroll, began, 0, 1, 1})
}
