//go:build !js

package e2e

import (
	"strconv"
	"sync/atomic"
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

// TestContentSizeBelowMenuBar checks that a window sized by its content
// gives the page the size asked for below the application's menu bar, which
// it gets as it is made.
func TestContentSizeBelowMenuBar(t *testing.T) {
	prev := mygo.App.Menu()
	defer mygo.App.SetMenu(prev)
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Label: "App", Submenu: []*mygo.MenuItem{{Label: "Item"}}}}))
	w := newWindow(t, mygo.WindowOptions{X: 120, Y: 140, Width: 360, Height: 260, UseContentSize: true})
	if width, height := w.ContentSize(); width != 360 || height != 260 {
		t.Errorf("content size = %dx%d, want 360x260", width, height)
	}
}

// Numbers the runs of the test below (go test -count), as windowStateRuns.
var restoredLimitsRuns atomic.Int32

// TestSizeLimitsOfRestoredContent checks that a window sized by its content
// keeps its limits for its page area when its state (StateKey) gives it
// back the size of its frame (#4271): it comes back at the size it had, at
// its smallest here, and its limits, those of its options and those it is
// given later, mean what they did at the first launch. A menu bar gives it
// something around its content without a window manager too.
func TestSizeLimitsOfRestoredContent(t *testing.T) {
	run := strconv.Itoa(int(restoredLimitsRuns.Add(1)))
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	defer mygo.App.SetPath(mygo.PathUserData, "")
	prev := mygo.App.Menu()
	defer mygo.App.SetMenu(prev)
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Label: "App", Submenu: []*mygo.MenuItem{{Label: "Item"}}}}))

	for name, opts := range map[string]mygo.WindowOptions{
		"title bar":        {},
		"hidden title bar": {TitleBarStyle: mygo.TitleBarHidden},
		"frameless":        {Frameless: true},
	} {
		t.Run(name, func(t *testing.T) {
			opts.StateKey = "e2e-limits-" + run + "-" + name
			opts.X, opts.Y, opts.Width, opts.Height = 120, 140, 320, 240
			opts.UseContentSize, opts.MinWidth, opts.MinHeight = true, 320, 240
			var w *mygo.Window
			contentIs := func(width, height int) func() bool {
				return func() bool { cw, ch := w.ContentSize(); return cw == width && ch == height }
			}
			defer func() {
				if t.Failed() {
					cw, ch := w.ContentSize()
					t.Logf("the window: %+v, its page area %d by %d", w.Bounds(), cw, ch)
				}
			}()
			open := func() {
				w = newWindow(t, opts)
				w.Page().LoadHTML("<p>limits</p>", "")
				eventually(t, "the window shown", w.IsVisible)
			}
			closeWindow := func() {
				closed := make(chan struct{})
				w.OnClosed(func() { close(closed) })
				w.Close()
				<-closed
			}

			open()
			eventually(t, "a page area of 320 by 240, the minimum", contentIs(320, 240))
			closeWindow()

			open()
			eventually(t, "a restored page area of 320 by 240", contentIs(320, 240))
			// AppKit lets the app's own sizes past the limits: giving it one
			// more has the window kept within all of them there too.
			w.SetContentSize(200, 150)
			w.SetMaximumSize(900, 700)
			eventually(t, "a page area no smaller than 320 by 240", contentIs(320, 240))
			w.SetMinimumSize(400, 300)
			eventually(t, "a page area of 400 by 300", contentIs(400, 300))
			w.SetMinimumSize(0, 0)
			w.SetMaximumSize(360, 220)
			eventually(t, "a page area of 360 by 220", contentIs(360, 220))
		})
	}
}
