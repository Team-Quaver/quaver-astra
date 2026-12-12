//go:build windows && (amd64 || arm64)

package windows

import "testing"

// TestDMTracker feeds the tracker of a DirectManipulation viewport what
// Windows tells of a touchpad's gestures: a scroll follows the content's
// moves, goes on as momentum once the fingers leave, and ends with the
// content put back; fingers landing during the inertia begin a new
// scroll; a pinch stays one to its end; a transform that did not change,
// or a scale of 0, sends nothing.
func TestDMTracker(t *testing.T) {
	type want struct {
		g          dmGesture
		dx, dy, by float32
	}
	tr := newDMTracker()
	content := func(scale, x, y float32, w want) {
		t.Helper()
		g, dx, dy, by := tr.content(scale, x, y)
		if g != w.g || dx != w.dx || dy != w.dy || by != w.by {
			t.Errorf("content(%v, %v, %v) = %v, %v, %v, %v, want %+v", scale, x, y, g, dx, dy, by, w)
		}
	}
	status := func(current, previous int32, reset bool) {
		t.Helper()
		if got := tr.status(current, previous); got != reset {
			t.Errorf("status(%d, %d) resets %v, want %v", current, previous, got, reset)
		}
	}
	const enabled = 1

	// A scroll, then its inertia, then its end.
	status(dmRunning, enabled, false)
	content(1, 0, -10, want{dmScroll, 0, -10, 1})
	content(1, 0, -10, want{dmIdle, 0, 0, 1}) // unchanged
	content(1, 2, -25, want{dmScroll, 2, -15, 1})
	status(dmInertia, dmRunning, false)
	content(1, 2, -40, want{dmFling, 0, -15, 1})
	status(dmReady, dmInertia, true)
	status(dmReady, dmReady, false)
	// Put back, the content starts from 0 again.
	content(1, 0, 5, want{dmScroll, 0, 5, 1})
	// Fingers land during the inertia: a new scroll.
	status(dmRunning, enabled, false)
	status(dmInertia, dmRunning, false)
	content(1, 0, 20, want{dmFling, 0, 15, 1})
	status(dmRunning, dmInertia, false)
	content(1, 0, 22, want{dmScroll, 0, 2, 1})
	status(dmReady, dmRunning, true)
	// A ready viewport not moved has nothing to put back.
	status(dmRunning, dmReady, false)
	status(dmReady, dmRunning, false)

	// A pinch, which may begin as a scroll, and does not go on as
	// momentum.
	status(dmRunning, dmReady, false)
	content(1, 1, 1, want{dmScroll, 1, 1, 1})
	content(2, 1, 1, want{dmPinch, 0, 0, 2})
	content(3, 1, 1, want{dmPinch, 0, 0, 1.5})
	content(3, 1, 1, want{dmIdle, 0, 0, 1})
	status(dmInertia, dmRunning, false)
	content(3, 1, 3, want{dmPinch, 0, 2, 1})
	content(0, 1, 9, want{dmIdle, 0, 0, 1}) // scale 0
	status(dmReady, dmInertia, true)
	content(1, 0, 1, want{dmScroll, 0, 1, 1})
}
