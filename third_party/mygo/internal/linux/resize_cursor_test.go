//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// The pointer entering a frameless window's content on a resize edge
// shows the edge's cursor, and leaving it shows the content's own again,
// with no motion after either: KWin sends none until the pointer moves
// (#4123).
func TestResizeCursorFollowsTheCrossings(t *testing.T) {
	saved := []any{gtkWindowGetResizable, gtkWidgetGetWidth, gtkWidgetGetHeight, gtkWidgetComputePoint,
		gtkEventControllerGetWidget, gtkWidgetGetCursor, gtkWidgetSetCursor, gdkCursorNewFromName, gObjectRef, gObjectUnref}
	t.Cleanup(func() {
		gtkWindowGetResizable = saved[0].(func(ptr) bool)
		gtkWidgetGetWidth = saved[1].(func(ptr) int32)
		gtkWidgetGetHeight = saved[2].(func(ptr) int32)
		gtkWidgetComputePoint = saved[3].(func(ptr, ptr, *graphenePoint, *graphenePoint) bool)
		gtkEventControllerGetWidget = saved[4].(func(ptr) ptr)
		gtkWidgetGetCursor = saved[5].(func(ptr) ptr)
		gtkWidgetSetCursor = saved[6].(func(ptr, ptr))
		gdkCursorNewFromName = saved[7].(func(*byte, ptr) ptr)
		gObjectRef = saved[8].(func(ptr) ptr)
		gObjectUnref = saved[9].(func(ptr))
	})
	const (
		page      ptr = 100 // the surface's widget
		area      ptr = 101 // the widget of the motion controller, at the page's origin
		pageArrow ptr = 1   // the cursor the content shows
	)
	names := map[ptr]string{pageArrow: "default"}
	var shown ptr = pageArrow
	gtkWindowGetResizable = func(ptr) bool { return true }
	gtkWidgetGetWidth = func(ptr) int32 { return 400 }
	gtkWidgetGetHeight = func(ptr) int32 { return 300 }
	gtkWidgetComputePoint = func(_, _ ptr, p, out *graphenePoint) bool { *out = *p; return true }
	gtkEventControllerGetWidget = func(ptr) ptr { return area }
	gtkWidgetGetCursor = func(w ptr) ptr {
		if w != page {
			t.Fatalf("the cursor of widget %d, not the page's", w)
		}
		return shown
	}
	gtkWidgetSetCursor = func(w, c ptr) {
		if w != page {
			t.Fatalf("a cursor set on widget %d, not the page", w)
		}
		shown = c
	}
	gdkCursorNewFromName = func(name *byte, _ ptr) ptr {
		c := ptr(len(names) + 1)
		n := 0
		for *(*byte)(unsafe.Add(unsafe.Pointer(name), n)) != 0 {
			n++
		}
		names[c] = string(unsafe.Slice(name, n))
		return c
	}
	gObjectRef = func(o ptr) ptr { return o }
	gObjectUnref = func(ptr) {}

	w := &window{opts: &platform.WindowOptions{Frameless: true}, surface: &surface{area: page}}
	w.releaseCursor()
	for _, step := range []struct {
		name    string
		entered bool
		x, y    float64
		want    string
	}{
		{"onto the left edge", true, 1, 150, "w-resize"},
		{"off it, out of the window", false, 0, 0, "default"},
		{"onto the top edge", true, 200, 2, "n-resize"},
		{"off it", false, 0, 0, "default"},
		{"into the middle", true, 200, 150, "default"},
		{"out of the middle", false, 0, 0, "default"},
		{"onto the bottom right corner", true, 398, 298, "se-resize"},
	} {
		w.pointerCrossed(1, step.entered, step.x, step.y)
		if got := names[shown]; got != step.want {
			t.Errorf("%s: the page shows %q, want %q", step.name, got, step.want)
		}
	}
}
