//go:build !js

package e2e

import (
	"testing"

	"github.com/egoist/mygo"
)

// TestSizeLimitsResizeTheWindow checks that a window outside the limits
// SetMinimumSize and SetMaximumSize give grows or shrinks to them, its
// top-left corner staying put, as an app that needs more room for its
// layout raises its minimum (#3719).
func TestSizeLimitsResizeTheWindow(t *testing.T) {
	w := newWindow(t, mygo.WindowOptions{X: 120, Y: 140, Width: 300, Height: 200})
	w.Page().LoadHTML("<p>limits</p>", "")
	eventually(t, "the window shown", w.IsVisible)
	before := w.Bounds()
	defer func() {
		if t.Failed() {
			cw, ch := w.ContentSize()
			t.Logf("the window: %+v, its page area %d by %d", w.Bounds(), cw, ch)
		}
	}()

	w.SetMinimumSize(420, 360)
	eventually(t, "a window of 420 by 360", func() bool { b := w.Bounds(); return b.Width == 420 && b.Height == 360 })
	if b := w.Bounds(); b.X != before.X || b.Y != before.Y {
		t.Errorf("grown, the window is at %d, %d, want %d, %d", b.X, b.Y, before.X, before.Y)
	}

	w.SetMinimumSize(0, 0)
	w.SetMaximumSize(380, 260)
	eventually(t, "a window of 380 by 260", func() bool { b := w.Bounds(); return b.Width == 380 && b.Height == 260 })
	if b := w.Bounds(); b.X != before.X || b.Y != before.Y {
		t.Errorf("shrunk, the window is at %d, %d, want %d, %d", b.X, b.Y, before.X, before.Y)
	}
}

// TestSizeLimitsOfContent checks that a window sized by its content
// (UseContentSize) has its limits for its page area, those of its options
// and those it is given later, as its Width and Height are.
func TestSizeLimitsOfContent(t *testing.T) {
	w := newWindow(t, mygo.WindowOptions{X: 120, Y: 140, Width: 300, Height: 200, UseContentSize: true, MinWidth: 320, MinHeight: 240})
	w.Page().LoadHTML("<p>limits</p>", "")
	eventually(t, "the window shown", w.IsVisible)
	defer func() {
		if t.Failed() {
			cw, ch := w.ContentSize()
			t.Logf("the window: %+v, its page area %d by %d", w.Bounds(), cw, ch)
		}
	}()
	contentIs := func(width, height int) func() bool {
		return func() bool { cw, ch := w.ContentSize(); return cw == width && ch == height }
	}
	eventually(t, "a page area of 320 by 240, the minimum", contentIs(320, 240))

	w.SetMinimumSize(400, 300)
	eventually(t, "a page area of 400 by 300", contentIs(400, 300))

	w.SetMinimumSize(0, 0)
	w.SetMaximumSize(360, 220)
	eventually(t, "a page area of 360 by 220", contentIs(360, 220))
}
