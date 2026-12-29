package ui

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// Pre-1.0's tests of the fingers elements hear (ui/touches_test.go at
// 53e31139c), whose Touches, the fingers down at each build, is OnTouch,
// each finger as it lands, moves and lifts.

// Fingers counted as they land and lift: a five-finger tap, as a
// whiteboard clears itself with.
func TestTouchesFiveFingerTap(t *testing.T) {
	down, most, cleared := map[uint64]bool{}, 0, 0
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(400)).OnTouch(func(f Touch) {
			switch f.Phase {
			case TouchBegan:
				down[f.ID] = true
				most = max(most, len(down))
			case TouchEnded, TouchCanceled:
				delete(down, f.ID)
				if len(down) == 0 && most == 5 && f.Phase == TouchEnded {
					cleared++
				}
				if len(down) == 0 {
					most = 0
				}
			}
		})
	}, 400, 400)
	for i := range uint64(5) {
		tt.Touch(i, TouchBegan, Point{float32(50 + 50*i), 200})
	}
	for i := range uint64(5) {
		tt.Touch(i, TouchEnded, Point{float32(50 + 50*i), 200})
	}
	if cleared != 1 {
		t.Errorf("five fingers tapped: cleared %d times", cleared)
	}
}

// Views that ask about no fingers see no difference: touches build no
// frame, and the taps the backend makes of them click as they did.
func TestTouchesUnasked(t *testing.T) {
	clicks := 0
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100)).Label("pad").OnClick(func() { clicks++ })
	}, 200, 200)
	for _, kind := range []platform.SurfaceEventKind{platform.TouchDown, platform.TouchMove, platform.TouchUp} {
		if tt.e.event(platform.SurfaceEvent{Kind: kind, ID: 1, X: 50, Y: 50}); tt.FrameRequested() {
			t.Errorf("touch %d nothing asked about asked for a frame", kind)
		}
	}
	if tt.e.touches != nil {
		t.Error("touches followed while nothing asked")
	}
	tt.FingerDown(Point{50, 50})
	tt.FingerUp(Point{50, 50})
	if clicks != 1 {
		t.Errorf("a tap clicked %d times", clicks)
	}
}

// A disabled element tells of no finger.
func TestTouchesDisabled(t *testing.T) {
	disabled := NewSignal(false)
	var seen []Touch
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100)).Disabled(disabled).OnTouch(func(f Touch) { seen = append(seen, f) })
	}, 200, 200)
	tt.Touch(1, TouchBegan, Point{50, 50})
	tt.Touch(1, TouchMoved, Point{60, 50})
	if len(seen) != 2 {
		t.Fatalf("enabled: %+v", seen)
	}
	disabled.Set(true)
	tt.Frame()
	tt.Touch(1, TouchMoved, Point{70, 50})
	tt.Touch(2, TouchBegan, Point{50, 50})
	if len(seen) != 2 {
		t.Errorf("disabled: %+v", seen[2:])
	}
}

// A disabled ancestor turns its inside off for fingers as it does
// for presses: no touch reaches a handler inside it, and none
// passes through it to a handler around it.
func TestTouchesDisabledAncestor(t *testing.T) {
	var inner, outer []Touch
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(300)).OnTouch(func(f Touch) { outer = append(outer, f) }).Children(func() {
			Box().Style(style.Width(200), style.Height(200)).Disabled(true).Children(func() {
				Box().Style(style.Width(100), style.Height(100)).OnTouch(func(f Touch) { inner = append(inner, f) })
			})
		})
	}, 300, 300)
	tt.Touch(1, TouchBegan, Point{50, 50})
	tt.Touch(1, TouchMoved, Point{60, 50})
	tt.Frame()
	if len(inner) != 0 || len(outer) != 0 {
		t.Errorf("inside a disabled ancestor: inner %+v, outer %+v", inner, outer)
	}
}

// Fingers landing and lifting quickly, as Windows sends a two-finger
// tap once it decided it is no gesture of its own, and one landing with
// the ID of one that lifted, are heard as they come, each from its
// landing to its lifting.
func TestTouchesTapBetweenBuilds(t *testing.T) {
	type heard struct {
		id    uint64
		phase TouchPhase
		x     float32
	}
	var got []heard
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).OnTouch(func(f Touch) { got = append(got, heard{f.ID, f.Phase, f.X}) })
	}, 200, 200)
	for _, ev := range []platform.SurfaceEvent{
		{Kind: platform.TouchDown, ID: 1, X: 50, Y: 50},
		{Kind: platform.TouchDown, ID: 2, X: 90, Y: 50},
		{Kind: platform.TouchUp, ID: 1, X: 50, Y: 50},
		{Kind: platform.TouchCancel, ID: 2},
		// The platform gives the ID to a finger landing before the frame.
		{Kind: platform.TouchDown, ID: 1, X: 120, Y: 50},
	} {
		tt.e.event(ev)
	}
	tt.Frame()
	want := []heard{{1, TouchBegan, 50}, {2, TouchBegan, 90}, {1, TouchEnded, 50}, {2, TouchCanceled, 0}, {1, TouchBegan, 120}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("heard %+v, want %+v", got, want)
	}
}

// A finger's contact has its size in the element's units, where the
// system tells it, as a whiteboard tells a palm erasing from a finger
// drawing (#1879): a finger growing to a palm where it stands moves.
func TestTouchesContact(t *testing.T) {
	var seen []Touch
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).OnTouch(func(f Touch) { seen = append(seen, f) })
	}, 400, 400)
	last := func() Touch { return seen[len(seen)-1] }
	tt.Touch(1, TouchBegan, Point{50, 50})
	if s := last(); s.Width != 0 || s.Height != 0 {
		t.Errorf("a finger the system tells no contact of: %v x %v, want 0 x 0", s.Width, s.Height)
	}
	tt.e.event(platform.SurfaceEvent{Kind: platform.TouchDown, ID: 2, X: 100, Y: 100, Width: 12, Height: 16})
	if s := last(); s.Width != 12 || s.Height != 16 {
		t.Errorf("landed: %v x %v, want 12 x 16", s.Width, s.Height)
	}
	tt.e.event(platform.SurfaceEvent{Kind: platform.TouchMove, ID: 2, X: 100, Y: 100, Width: 60, Height: 80})
	if s := last(); s.Phase != TouchMoved || s.Width != 60 || s.Height != 80 {
		t.Errorf("grown: %+v, want moved, 60 x 80", s)
	}
	tt.e.event(platform.SurfaceEvent{Kind: platform.TouchUp, ID: 2, X: 100, Y: 100, Width: 60, Height: 80})
	if s := last(); s.Phase != TouchEnded || s.Width != 60 || s.Height != 80 {
		t.Errorf("lifted: %+v, want ended, 60 x 80", s)
	}
}

// In the units of a scaled element, and of zoomed content: where the
// finger is, where it landed, and its contact.
func TestTouchesScaled(t *testing.T) {
	var seen []Touch
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200), style.Pose(style.Transform{Scale: 2, OriginX: style.Frac(0), OriginY: style.Frac(0)})).
			OnTouch(func(f Touch) { seen = append(seen, f) })
	}, 400, 400)
	tt.e.event(platform.SurfaceEvent{Kind: platform.TouchDown, ID: 3, X: 100, Y: 100, Width: 60, Height: 80})
	tt.e.event(platform.SurfaceEvent{Kind: platform.TouchMove, ID: 3, X: 140, Y: 120, Width: 60, Height: 80})
	if s := seen[len(seen)-1]; s.Width != 30 || s.Height != 40 || s.X != 70 || s.Y != 60 || s.StartX != 50 || s.StartY != 50 {
		t.Errorf("on an element scaled by 2: at %v, %v from %v, %v, %v x %v, want at 70, 60 from 50, 50, 30 x 40", s.X, s.Y, s.StartX, s.StartY, s.Width, s.Height)
	}

	seen = nil
	tt = NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).OnTouch(func(f Touch) { seen = append(seen, f) })
	}, 400, 400)
	tt.SetZoom(2)
	tt.e.event(platform.SurfaceEvent{Kind: platform.TouchDown, ID: 4, X: 100, Y: 100, Width: 60, Height: 80})
	if s := seen[len(seen)-1]; s.Width != 30 || s.Height != 40 || s.X != 50 {
		t.Errorf("zoomed by 2: at %v, %v x %v, want at 50, 30 x 40", s.X, s.Width, s.Height)
	}
}

// A real in-contact zero-pressure touch sample survives when PressureKnown is
// set, while an unknown zero while touching still defaults to 0.5.
func TestTouchesZeroPressure(t *testing.T) {
	var seen []Touch
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).OnTouch(func(f Touch) { seen = append(seen, f) })
	}, 200, 200)
	tt.e.event(platform.SurfaceEvent{Kind: platform.TouchDown, ID: 1, X: 50, Y: 50, Pressure: 0, PressureKnown: true})
	tt.e.event(platform.SurfaceEvent{Kind: platform.TouchMove, ID: 1, X: 60, Y: 50, Pressure: 0, PressureKnown: true})
	tt.e.event(platform.SurfaceEvent{Kind: platform.TouchMove, ID: 1, X: 70, Y: 50, Pressure: 0})
	tt.e.event(platform.SurfaceEvent{Kind: platform.TouchUp, ID: 1, X: 70, Y: 50, Pressure: 0})
	if len(seen) != 4 || seen[0].Pressure != 0 || seen[1].Pressure != 0 || seen[2].Pressure != 0.5 || seen[3].Pressure != 0 {
		t.Fatalf("touch pressures: %+v; want began=0, known move=0, unknown move=0.5, ended=0", seen)
	}
}
