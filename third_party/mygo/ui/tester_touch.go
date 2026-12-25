package ui

import "github.com/egoist/mygo/internal/platform"

// FingerDown puts a finger on a touch screen at p; FingerMove moves it and
// FingerUp lifts it: a press that moves pans what scrolls under it, and
// lifted as it moves it flings it on, which advancing the clock (Advance)
// shows. The window follows fingers from the first, as a phone's does.
func (t *Tester) FingerDown(p Point) {
	t.e.enableTouch()
	t.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(p.X), Y: float64(p.Y), Touch: true, Pointer: platform.PointerTouch})
	t.e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(p.X), Y: float64(p.Y), Clicks: 1, Touch: true, Pointer: platform.PointerTouch})
	t.Frame()
}

// FingerMove moves the finger on the screen to p.
func (t *Tester) FingerMove(p Point) {
	t.send(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(p.X), Y: float64(p.Y), Touch: true, Pointer: platform.PointerTouch})
}

// FingerUp lifts the finger at p.
func (t *Tester) FingerUp(p Point) {
	t.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(p.X), Y: float64(p.Y), Clicks: 1, Touch: true, Pointer: platform.PointerTouch})
	t.e.event(platform.SurfaceEvent{Kind: platform.PointerLeave, Touch: true})
	t.Frame()
}

// CancelPress ends the pointer's press as the system does when it takes
// it (Pointer Events' pointercancel): what was pressed hears a
// PointerCancel and clicks nothing.
func (t *Tester) CancelPress() {
	t.send(platform.SurfaceEvent{Kind: platform.PointerCancel, Canceled: true})
	t.Frame()
}

// FingerCancel ends the finger as the system does when it takes it away:
// as a system gesture starts, or a call comes.
func (t *Tester) FingerCancel() {
	t.e.event(platform.SurfaceEvent{Kind: platform.PointerCancel, Touch: true, Pointer: platform.PointerTouch, Canceled: true})
	t.e.event(platform.SurfaceEvent{Kind: platform.PointerLeave, Touch: true})
	t.Frame()
}

// SetInsets sets how far in from each edge the window is covered, in
// DIPs, as a phone's bars, cutout and keyboard cover its screen: the view
// lays out inside them.
func (t *Tester) SetInsets(top, right, bottom, left float32) {
	t.e.enableTouch()
	t.e.setInsets(platform.Insets{Top: float64(top), Right: float64(right), Bottom: float64(bottom), Left: float64(left)})
	t.Frame()
}

// SetReserved has the window report what the system keeps of it
// (Context.Reserved), as a phone's: in the window's DIPs.
func (t *Tester) SetReserved(r Reserved) {
	t.e.enableTouch()
	rects := func(v []Rect) []platform.RectF {
		var f []platform.RectF
		for _, r := range v {
			f = append(f, platform.RectF{X: float64(r.X), Y: float64(r.Y), W: float64(r.W), H: float64(r.H)})
		}
		return f
	}
	in := platform.Reserved{Divisions: rects(r.Divisions), Occlusions: rects(r.Occlusions)}
	switch r.VerticalBar {
	case SideLeft:
		in.VerticalBar = "left"
	case SideRight:
		in.VerticalBar = "right"
	}
	t.e.setReserved(in)
	t.Frame()
}

// Animating reports whether fingers left something moving, or anything
// else animates: the window asks for frames until it stops.
func (t *Tester) FingersMoving() bool { return t.e.fingersMove }

// testTouch is a Tester's window as a touch screen's surface: it keeps
// the edit menu and the magnifier showing.
type testTouch struct {
	menu      []string
	menuAt    Point
	magnifier *Point
}

func (h *testHost) touchSurface() platform.TouchSurface { return &h.touch }

func (h *testHost) stackSurface() platform.StackSurface { return h.stack }

func (s *testTouch) Haptic(string) {}
func (s *testTouch) ShowEditMenu(x, y float64, actions []string) {
	s.menu, s.menuAt = actions, Point{float32(x), float32(y)}
}
func (s *testTouch) HideEditMenu() { s.menu = nil }
func (s *testTouch) ShowMagnifier(x, y float64) {
	s.magnifier = &Point{float32(x), float32(y)}
}
func (s *testTouch) HideMagnifier()        { s.magnifier = nil }
func (s *testTouch) SetBackAvailable(bool) {}

// EditMenu returns the commands of the system's edit menu showing over
// a text a finger edits ("cut", "copy", "paste", "selectAll"), and
// where, nil while none shows.
func (t *Tester) EditMenu() ([]string, Point) { return t.h.touch.menu, t.h.touch.menuAt }

// Magnifier reports where the system's magnifier shows, as a finger
// drags a text's handle.
func (t *Tester) Magnifier() (Point, bool) {
	if m := t.h.touch.magnifier; m != nil {
		return *m, true
	}
	return Point{}, false
}
