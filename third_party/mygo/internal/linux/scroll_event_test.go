//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// testScroll is what the accessors of GdkScrollEvent read in these tests.
type testScroll struct {
	direction int32
	state     uint32
	dx, dy    float64
	unit      int32
}

// GdkScrollDirection's values.
const (
	scrollUp, scrollDown, scrollLeft, scrollRight, scrollSmooth int32 = 0, 1, 2, 3, 4
)

// scrollSurface stands in for the library for scroll events, as
// keySurface does for keys.
func scrollSurface(t *testing.T) {
	t.Helper()
	direction, state, deltas, unit := gdkScrollEventGetDirection, gdkEventGetModifierState, gdkScrollEventGetDeltas, gdkScrollEventGetUnit
	t.Cleanup(func() {
		gdkScrollEventGetDirection, gdkEventGetModifierState, gdkScrollEventGetDeltas, gdkScrollEventGetUnit = direction, state, deltas, unit
	})
	read := func(e ptr) *testScroll { return at[testScroll](e, 0) }
	gdkScrollEventGetDirection = func(e ptr) int32 { return read(e).direction }
	gdkEventGetModifierState = func(e ptr) uint32 { return read(e).state }
	gdkScrollEventGetDeltas = func(e ptr, dx, dy *float64) { s := read(e); *dx, *dy = s.dx, s.dy }
	gdkScrollEventGetUnit = func(e ptr) int32 { return read(e).unit }
}

func sendScroll(ev testScroll) platform.SurfaceEvent {
	defer runtime.KeepAlive(&ev)
	return scrollEvent(ptr(unsafe.Pointer(&ev)), 12, 34)
}

// A wheel scrolls by GDK's deltas, as GTK's scroll controller does, not
// by the direction: GDK gives a notch its delta of ±1, a wheel of high
// resolution what it turned of one (value120 / 120), and on Wayland a
// notch to the right the direction left. Notches glide; a fraction of
// one follows the wheel at once, as on Windows.
func TestScrollEventWheel(t *testing.T) {
	scrollSurface(t)
	for _, c := range []struct {
		name    string
		ev      testScroll
		DX, DY  float64
		precise bool
	}{
		{"a notch down", testScroll{direction: scrollDown, dy: 1}, 0, 50, false},
		{"a notch up", testScroll{direction: scrollUp, dy: -1}, 0, -50, false},
		{"two notches at once", testScroll{direction: scrollDown, dy: 2}, 0, 100, false},
		{"a notch right, on Wayland", testScroll{direction: scrollLeft, dx: 1}, 50, 0, false},
		{"a notch left, on Wayland", testScroll{direction: scrollRight, dx: -1}, -50, 0, false},
		{"an eighth of a notch", testScroll{direction: scrollDown, dy: 0.125}, 0, 6.25, true},
		{"0.15 of a notch up", testScroll{direction: scrollUp, dy: -0.15}, 0, -7.5, true},
		{"no deltas: the direction", testScroll{direction: scrollLeft}, -50, 0, false},
	} {
		got := sendScroll(c.ev)
		if got.Kind != platform.PointerScroll || got.X != 12 || got.Y != 34 ||
			got.DX != c.DX || got.DY != c.DY || got.Precise != c.precise {
			t.Errorf("%s: got %+v, want DX %v DY %v Precise %v", c.name, got, c.DX, c.DY, c.precise)
		}
	}
}

// A smooth scroll is a touchpad's, by 2.5 times its pixels in GDK's
// surface unit as GTK scrolls them, or on X11 one in the wheel's unit (a
// touchpad's or a trackpoint's), precise unless it is whole notches.
func TestScrollEventSmooth(t *testing.T) {
	scrollSurface(t)
	for _, c := range []struct {
		name    string
		ev      testScroll
		DX, DY  float64
		precise bool
	}{
		{"a finger", testScroll{direction: scrollSmooth, unit: gdkScrollUnitSurface, dy: 3.25}, 0, 8.125, true},
		{"a finger, whole pixels", testScroll{direction: scrollSmooth, unit: gdkScrollUnitSurface, dx: -4}, -10, 0, true},
		{"X11's touchpad", testScroll{direction: scrollSmooth, dy: 0.3}, 0, 15, true},
		{"X11's whole notch", testScroll{direction: scrollSmooth, dy: 1}, 0, 50, false},
	} {
		got := sendScroll(c.ev)
		if got.DX != c.DX || got.DY != c.DY || got.Precise != c.precise {
			t.Errorf("%s: got %+v, want DX %v DY %v Precise %v", c.name, got, c.DX, c.DY, c.precise)
		}
	}
}

// The fingers' scrolling on a touchpad, on Wayland, begins with its first
// scroll and ends with the one that stops, as GTK's scroll controller
// has it; a wheel's has no phase, nor a stop outside a gesture.
func TestScrollGesture(t *testing.T) {
	var g scrollGesture
	type step struct {
		touchpad, stop bool
		want           platform.ScrollPhase
	}
	for i, st := range []step{
		{true, false, platform.ScrollBegan},
		{true, false, platform.ScrollMoved},
		{false, false, platform.ScrollNoPhase}, // a wheel meanwhile
		{true, false, platform.ScrollMoved},
		{true, true, platform.ScrollEnded},
		{true, true, platform.ScrollNoPhase}, // a stop outside a gesture
		{true, false, platform.ScrollBegan},
		{true, true, platform.ScrollEnded},
	} {
		if got := g.phase(st.touchpad, st.stop); got != st.want {
			t.Errorf("step %d: phase(%v, %v) = %v, want %v", i, st.touchpad, st.stop, got, st.want)
		}
	}
}
