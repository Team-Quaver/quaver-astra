//go:build darwin && !ios

package e2e

import (
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/darwin"
)

// orderedIn reports whether AppKit has w ordered in.
func orderedIn(w *mygo.Window) (in bool) {
	mygo.RunOnMain(func() { in = darwin.TestOrderedIn(w.NativeHandle()) })
	return in
}

// TestHideInFullScreen hides a window in full screen, as an app that keeps
// running once its window closes does (#3090): ordered out there, the
// window would leave its Space empty on screen, so it leaves full screen
// first and orders out once out. It is hidden from Hide on, and shows
// again out of full screen. Hidden on its way into full screen, it comes
// out again and hides too.
func TestHideInFullScreen(t *testing.T) {
	w := newWindow(t, mygo.WindowOptions{Title: "Hidden in full screen", Width: 400, Height: 300})
	waitOnScreen(w)
	var entered, left, hidden atomic.Int32
	w.OnEnterFullScreen(func() { entered.Add(1) })
	w.OnLeaveFullScreen(func() { left.Add(1) })
	w.OnHide(func() { hidden.Add(1) })

	w.SetFullScreen(true)
	eventually(t, "the window in full screen", func() bool { return entered.Load() == 1 && onActiveSpace(w) })
	w.Hide()
	if w.IsVisible() {
		t.Error("IsVisible right after Hide in full screen")
	}
	if hidden.Load() != 1 {
		t.Errorf("OnHide ran %d times after Hide, want 1", hidden.Load())
	}
	eventually(t, "the window out of full screen, ordered out", func() bool {
		return left.Load() == 1 && !w.IsFullScreen() && !orderedIn(w)
	})
	w.Hide() // hidden already: nothing to do
	if hidden.Load() != 1 {
		t.Errorf("OnHide ran %d times after a second Hide, want 1", hidden.Load())
	}

	w.Show()
	eventually(t, "the window shown again, out of full screen", func() bool {
		return w.IsVisible() && orderedIn(w) && onActiveSpace(w) && !w.IsFullScreen()
	})
	waitOnScreen(w)

	// Hidden on its way in.
	w.SetFullScreen(true)
	w.Hide()
	if w.IsVisible() {
		t.Error("IsVisible right after Hide on the way into full screen")
	}
	eventually(t, "the window hidden on its way into full screen out of it, ordered out", func() bool {
		return left.Load() == 2 && !w.IsFullScreen() && !orderedIn(w)
	})

	// Shown again while it leaves full screen, it stays.
	w.Show()
	waitOnScreen(w)
	w.SetFullScreen(true)
	eventually(t, "the window in full screen again", func() bool { return entered.Load() == 3 && onActiveSpace(w) })
	w.Hide()
	w.Show()
	eventually(t, "the window shown as it leaves full screen, out of it", func() bool { return left.Load() == 3 })
	if !w.IsVisible() || !orderedIn(w) {
		t.Error("the window shown again as it left full screen hid once out")
	}
}
