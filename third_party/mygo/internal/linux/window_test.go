//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

type nopResizeHandler struct{ platform.WindowHandler }

func (nopResizeHandler) Resized() {}

// Regression test for window size negotiation on show (#3019).
func TestLaidOutAndWillShowAsked(t *testing.T) {
	savedVisible, savedMapped, savedResizable := gtkWidgetGetVisible, gtkWidgetGetMapped, gtkWindowGetResizable
	savedWidth, savedHeight, savedDefaultSize := gtkWidgetGetWidth, gtkWidgetGetHeight, gtkWindowSetDefaultSize
	savedXlib := xlib
	t.Cleanup(func() {
		gtkWidgetGetVisible, gtkWidgetGetMapped, gtkWindowGetResizable = savedVisible, savedMapped, savedResizable
		gtkWidgetGetWidth, gtkWidgetGetHeight, gtkWindowSetDefaultSize = savedWidth, savedHeight, savedDefaultSize
		xlib = savedXlib
	})

	xlib.ok = true
	xlib.wmName = func(ptr) ptr { return 0 } // goStr(0) != "unknown"
	gtkWidgetGetVisible = func(ptr) bool { return false }
	gtkWidgetGetMapped = func(ptr) bool { return false }
	gtkWindowGetResizable = func(ptr) bool { return true }
	gtkWidgetGetWidth = func(ptr) int32 { return 1280 }
	gtkWidgetGetHeight = func(ptr) int32 { return 775 }

	for _, tc := range []struct {
		name  string
		asked [][2]int32
	}{
		{"clamped on initial show", nil},
		{"stale asked cleared on reshow", [][2]int32{{1280, 775}, {1280, 820}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gtkWindowSetDefaultSize = func(_ ptr, width, height int32) {
				t.Fatalf("unexpected gtkWindowSetDefaultSize(%d, %d)", width, height)
			}
			w := &window{
				b:      &Backend{onX11: true},
				h:      nopResizeHandler{},
				opts:   &platform.WindowOptions{},
				width:  1280,
				height: 820,
				asked:  append([][2]int32(nil), tc.asked...),
			}
			w.willShow()
			if w.requested == nil || len(w.asked) != 0 || !w.placeAgain {
				t.Fatalf("after willShow: requested=%v, asked=%v, placeAgain=%v", w.requested, w.asked, w.placeAgain)
			}
			w.laidOut()
			if w.requested != nil || w.width != 1280 || w.height != 775 {
				t.Fatalf("after laidOut: requested=%v, size=%dx%d", w.requested, w.width, w.height)
			}
		})
	}

	t.Run("pending request keeps asked", func(t *testing.T) {
		w := &window{
			b:         &Backend{onX11: true},
			opts:      &platform.WindowOptions{},
			requested: &platform.Rect{Width: 600, Height: 600},
			asked:     [][2]int32{{600, 450}, {600, 600}},
		}
		w.willShow()
		if len(w.asked) != 2 {
			t.Fatalf("willShow cleared asked while request was pending: %v", w.asked)
		}
	})
}

// A window shown again that the window manager places elsewhere than it
// was is asked once to move back: the places the window manager gave it
// keep the request until it gets there, and a place it never had, the
// user's, ends it.
func TestShownElsewhereMovesBackOnceThenTakesTheUsersPlace(t *testing.T) {
	shown := &window{b: &Backend{}, requested: &platform.Rect{X: 40, Y: 166}, placeAgain: true}
	shown.shownElsewhere(300, 200)
	if shown.requested == nil || !shown.movedAgain {
		t.Fatalf("placed elsewhere: requested=%v, movedAgain=%v", shown.requested, shown.movedAgain)
	}
	shown.shownElsewhere(300, 200)
	shown.shownElsewhere(301, 220) // the same place, the frame's origin reported apart
	shown.shownElsewhere(300, 200)
	if shown.requested == nil {
		t.Fatal("a place the window manager gave the window before dropped the request")
	}
	shown.shownElsewhere(520, 310)
	if shown.requested != nil || shown.placeAgain {
		t.Fatalf("the user's place kept the request %v", *shown.requested)
	}
}

type movedHandler struct {
	platform.WindowHandler
	moved int
}

func (*movedHandler) Resized() {}
func (h *movedHandler) Moved() { h.moved++ }

// A window manager that places windows itself (Sway centers floating X11
// windows, #3582) answers SetBounds elsewhere than asked: once it answered
// the move, X's origin is the window's, rather than the request's forever.
func TestSetBoundsTakesTheWindowManagersPlace(t *testing.T) {
	saved := []any{gtkWidgetGetVisible, gtkWidgetGetMapped, gtkWindowGetResizable, gtkWidgetGetWidth, gtkWidgetGetHeight,
		gtkWidgetGetNative, gtkNativeGetSurface, gdkDisplayGetDefault}
	savedXlib := xlib
	t.Cleanup(func() {
		gtkWidgetGetVisible = saved[0].(func(ptr) bool)
		gtkWidgetGetMapped = saved[1].(func(ptr) bool)
		gtkWindowGetResizable = saved[2].(func(ptr) bool)
		gtkWidgetGetWidth = saved[3].(func(ptr) int32)
		gtkWidgetGetHeight = saved[4].(func(ptr) int32)
		gtkWidgetGetNative = saved[5].(func(ptr) ptr)
		gtkNativeGetSurface = saved[6].(func(ptr) ptr)
		gdkDisplayGetDefault = saved[7].(func() ptr)
		xlib = savedXlib
	})
	var width, height, originX, originY int32
	gtkWidgetGetVisible = func(ptr) bool { return true }
	gtkWidgetGetMapped = func(ptr) bool { return true }
	gtkWindowGetResizable = func(ptr) bool { return false }
	gtkWidgetGetWidth = func(ptr) int32 { return width }
	gtkWidgetGetHeight = func(ptr) int32 { return height }
	gtkWidgetGetNative = func(ptr) ptr { return 1 }
	gtkNativeGetSurface = func(ptr) ptr { return 1 }
	gdkDisplayGetDefault = func() ptr { return 0 } // X's scale 1
	xlib.ok = true
	// No window manager's frame: _NET_FRAME_EXTENTS is not there.
	savedAtoms := xatoms
	xatoms = map[string]uint64{}
	t.Cleanup(func() { xatoms = savedAtoms })
	xlib.atom = func(ptr, *byte) uint64 { return 1 }
	xlib.errorTrapPush = func(ptr) {}
	xlib.errorTrapPop = func(ptr) int32 { return 0 }
	xlib.getWindowProperty = func(ptr, uint64, uint64, int64, int64, bool, uint64, *uint64, *int32, *uint64, *uint64, *ptr) int32 {
		return 1
	}
	xlib.translateCoordinates = func(_ ptr, _, _ uint64, _, _ int32, x, y *int32, _ *uint64) bool {
		*x, *y = originX, originY
		return true
	}

	// newWindow is a frameless 400x300 window at (520, 300), asked for r
	// with the move of serial 100.
	newWindow := func(r platform.Rect) (*window, *movedHandler) {
		h := &movedHandler{}
		b := &Backend{onX11: true}
		b.x11ID = func(ptr) ptr { return 7 }
		width, height, originX, originY = 400, 300, 520, 300
		w := &window{b: b, h: h, win: 1, opts: &platform.WindowOptions{Frameless: true},
			x: int32(r.X), y: int32(r.Y), width: 400, height: 300, previous: [2]int32{400, 300},
			requested: &r, moveSerial: 100}
		return w, h
	}

	t.Run("moved and resized elsewhere", func(t *testing.T) {
		w, h := newWindow(platform.Rect{X: 245, Y: 624, Width: 949, Height: 280})
		w.asked = [][2]int32{{949, 280}}
		originX, originY = 245, 310
		w.xConfigured(true, 99) // from before the window manager took the move
		w.xConfigured(false, 100)
		if w.requested == nil {
			t.Fatal("the request ended before the window had its size")
		}
		width, height = 949, 280
		w.laidOut()
		if w.requested != nil || h.moved != 1 {
			t.Fatalf("laid out at the size asked for: requested=%v, moved=%d", w.requested, h.moved)
		}
		if got, want := w.Bounds(), (platform.Rect{X: 245, Y: 310, Width: 949, Height: 280}); got != want {
			t.Errorf("Bounds() = %v, want %v", got, want)
		}
	})

	t.Run("moved alone, not there", func(t *testing.T) {
		w, h := newWindow(platform.Rect{X: 245, Y: 624, Width: 400, Height: 300})
		w.xConfigured(true, 99)
		if w.requested == nil {
			t.Fatal("a notify from before the move ended the request")
		}
		w.xConfigured(true, 101)
		if w.requested != nil || h.moved != 1 {
			t.Fatalf("after the window manager's answer: requested=%v, moved=%d", w.requested, h.moved)
		}
		if got, want := w.Bounds(), (platform.Rect{X: 520, Y: 300, Width: 400, Height: 300}); got != want {
			t.Errorf("Bounds() = %v, want %v", got, want)
		}
	})

	t.Run("moved where asked", func(t *testing.T) {
		w, h := newWindow(platform.Rect{X: 245, Y: 624, Width: 400, Height: 300})
		originX, originY = 245, 624
		w.xConfigured(true, 100)
		if w.requested != nil || h.moved != 0 {
			t.Fatalf("requested=%v, moved=%d", w.requested, h.moved)
		}
	})

	t.Run("shown again", func(t *testing.T) {
		// A window shown again is placed by shownElsewhere, not taken
		// where the window manager put it.
		w, _ := newWindow(platform.Rect{X: 245, Y: 624, Width: 400, Height: 300})
		w.placeAgain, w.movedAgain = true, true
		w.placedAt = [][2]int32{{520, 300}}
		w.xConfigured(false, 101)
		if w.requested == nil {
			t.Fatal("a window shown again took the window manager's place")
		}
	})
}
