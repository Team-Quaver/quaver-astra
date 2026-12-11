//go:build linux && !android && (amd64 || arm64)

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
