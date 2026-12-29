package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// scrubLabel returns the middle of the box of the text s.
func scrubLabel(t *testing.T, tt *Tester, s string) Point {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("no %q", s)
	}
	return Point{r.X + r.W/2, r.Y + r.H/2}
}

// Dragging a label across changes the value a step every 2 DIPs, which
// the number input beside it shows as it goes; past a bound it holds,
// and turns back as soon as the pointer does; the release ends one
// scrub, which tells its first and last values.
func TestScrub(t *testing.T) {
	width := NewSignal(10.0)
	scrubbing := NewSignal(false)
	var ends [][2]float64
	tt := NewTester(func() {
		Row().Style(style.Gap(8)).Children(func() {
			Text("W").Scrub(width, 0, 100, 1, ScrubOptions{
				Scrubbing:  scrubbing,
				OnScrubEnd: func(from, to float64) { ends = append(ends, [2]float64{from, to}) },
			})
			NumberInput(width, 0, 100, 1).Label("Width")
		})
	}, 400, 100)
	tt.Frame()
	p := scrubLabel(t, tt, "W")
	tt.PressButton(p, 0, 1)
	if !scrubbing.Peek() {
		t.Error("not scrubbing once pressed")
	}
	tt.MoveTo(Point{p.X + 1, p.Y})
	if width.Peek() != 10 {
		t.Errorf("1 DIP: %v, want 10", width.Peek())
	}
	tt.MoveTo(Point{p.X + 10, p.Y + 30}) // down is no matter
	if width.Peek() != 15 {
		t.Errorf("10 DIPs: %v, want 15", width.Peek())
	}
	if in, _ := tt.AccessByRole(RoleTextField, "Width"); in.Value != "15" {
		t.Errorf("the input shows %q while scrubbing, want 15", in.Value)
	}
	// Far past the window's edge, the drag goes on, held at 0.
	tt.MoveTo(Point{p.X - 500, p.Y})
	if width.Peek() != 0 {
		t.Errorf("past the edge: %v, want 0", width.Peek())
	}
	tt.MoveTo(Point{p.X - 496, p.Y})
	if width.Peek() != 2 {
		t.Errorf("back from the bound: %v, want 2", width.Peek())
	}
	tt.ReleaseButton(Point{p.X - 496, p.Y}, 0)
	if scrubbing.Peek() {
		t.Error("scrubbing once released")
	}
	if len(ends) != 1 || ends[0] != [2]float64{10, 2} {
		t.Errorf("ends %v, want [[10 2]]", ends)
	}
	if in, _ := tt.AccessByRole(RoleTextField, "Width"); in.Value != "2" {
		t.Errorf("the input shows %q, want 2", in.Value)
	}
	// A press without a move ends nothing.
	tt.PressButton(p, 0, 1)
	tt.ReleaseButton(p, 0)
	if len(ends) != 1 {
		t.Errorf("a press alone ended a scrub: %v", ends)
	}
}

// Shift scrubs ten steps at a time, Alt ten times slower; the value keeps
// step's decimals, with no error of floating point.
func TestScrubModifiers(t *testing.T) {
	v := NewSignal(0.5)
	tt := NewTester(func() {
		Text("Opacity").Scrub(v, 0, 1, 0.05)
	}, 300, 100)
	tt.Frame()
	p := scrubLabel(t, tt, "Opacity")
	tt.PressButton(p, 0, 1)
	tt.MoveTo(Point{p.X + 6, p.Y})
	if v.Peek() != 0.65 {
		t.Errorf("6 DIPs: %v, want 0.65", v.Peek())
	}
	tt.HoldModifiers(Shift)
	tt.MoveTo(Point{p.X + 8, p.Y})
	if v.Peek() != 1 {
		t.Errorf("2 DIPs with Shift from 0.65: %v, want 1 (held at hi)", v.Peek())
	}
	tt.MoveTo(Point{p.X + 6, p.Y})
	if v.Peek() != 0.5 {
		t.Errorf("2 DIPs back with Shift: %v, want 0.5", v.Peek())
	}
	tt.HoldModifiers(Alt)
	tt.MoveTo(Point{p.X + 16, p.Y})
	if v.Peek() != 0.5 {
		t.Errorf("10 DIPs with Alt: %v, want 0.5", v.Peek())
	}
	tt.MoveTo(Point{p.X + 26, p.Y})
	if v.Peek() != 0.55 {
		t.Errorf("20 DIPs with Alt: %v, want 0.55", v.Peek())
	}
	tt.HoldModifiers(0)
	tt.MoveTo(Point{p.X + 32, p.Y})
	if v.Peek() != 0.7 {
		t.Errorf("6 DIPs more: %v, want 0.7", v.Peek())
	}
	tt.ReleaseButton(Point{p.X + 32, p.Y}, 0)
}

// Vertically, up raises the value, and Pixels sets the distance of a
// step.
func TestScrubVertical(t *testing.T) {
	v := NewSignal(50.0)
	tt := NewTester(func() {
		Text("Gain").Scrub(v, 0, 100, 1, ScrubOptions{Axis: style.Vertical, Pixels: 5})
	}, 300, 300)
	tt.Frame()
	p := scrubLabel(t, tt, "Gain")
	tt.Hover("Gain")
	if c := tt.Cursor(); c != style.CursorResizeNS {
		t.Errorf("cursor %v, want CursorResizeNS", c)
	}
	tt.PressButton(p, 0, 1)
	tt.MoveTo(Point{p.X + 40, p.Y - 20})
	if v.Peek() != 54 {
		t.Errorf("20 DIPs up: %v, want 54", v.Peek())
	}
	tt.MoveTo(Point{p.X, p.Y + 10})
	if v.Peek() != 48 {
		t.Errorf("10 DIPs down from where it started: %v, want 48", v.Peek())
	}
	tt.ReleaseButton(Point{p.X, p.Y + 10}, 0)
}

// Right to left, moving left raises the value, toward the end of the
// line.
func TestScrubRightToLeft(t *testing.T) {
	v := NewSignal(50.0)
	tt := NewTester(func() {
		Text("Size").Scrub(v, 0, 100, 1)
	}, 300, 100)
	tt.SetDirection(RightToLeft)
	tt.Frame()
	p := scrubLabel(t, tt, "Size")
	tt.PressButton(p, 0, 1)
	tt.MoveTo(Point{p.X - 10, p.Y})
	if v.Peek() != 55 {
		t.Errorf("10 DIPs left, right to left: %v, want 55", v.Peek())
	}
	tt.ReleaseButton(Point{p.X - 10, p.Y}, 0)
}

// The resize cursor shows over the element and stays while it drags,
// past the element; a press that scrubbed clicks nothing, one that did
// not clicks.
func TestScrubCursorAndClicks(t *testing.T) {
	v := NewSignal(0.0)
	clicks := 0
	tt := NewTester(func() {
		Column().Style(style.Gap(20)).Children(func() {
			Text("X").Scrub(v, -100, 100, 1).OnClick(func() { clicks++ })
			Text("Other")
		})
	}, 300, 200)
	tt.Frame()
	if err := tt.Hover("Other"); err != nil {
		t.Fatal(err)
	}
	if c := tt.Cursor(); c == style.CursorResizeEW {
		t.Error("the resize cursor over another text")
	}
	tt.Hover("X")
	if c := tt.Cursor(); c != style.CursorResizeEW {
		t.Errorf("cursor %v over the scrub area, want CursorResizeEW", c)
	}
	p := scrubLabel(t, tt, "X")
	o := scrubLabel(t, tt, "Other")
	tt.PressButton(p, 0, 1)
	tt.MoveTo(Point{o.X + 30, o.Y})
	if c := tt.Cursor(); c != style.CursorResizeEW {
		t.Errorf("cursor %v while dragging off the element, want CursorResizeEW", c)
	}
	tt.ReleaseButton(Point{o.X + 30, o.Y}, 0)
	if clicks != 0 || v.Peek() == 0 {
		t.Errorf("a scrub to %v clicked %d times", v.Peek(), clicks)
	}
	tt.ClickAt(p)
	if clicks != 1 {
		t.Errorf("a press without a move clicked %d times, want 1", clicks)
	}
	// The secondary button scrubs nothing.
	tt.PressButton(p, 1, 1)
	tt.MoveTo(Point{p.X + 20, p.Y})
	tt.ReleaseButton(Point{p.X + 20, p.Y}, 1)
	if v.Peek() != 15 {
		t.Errorf("the secondary button scrubbed to %v", v.Peek())
	}
}

// A disabled element scrubs nothing; a press canceled puts the value
// back, ending no scrub.
func TestScrubDisabledAndCanceled(t *testing.T) {
	v := NewSignal(5.0)
	off := NewSignal(true)
	ended := false
	tt := NewTester(func() {
		Text("D").Scrub(v, 0, 10, 1, ScrubOptions{OnScrubEnd: func(_, _ float64) { ended = true }}).Disabled(off.Get)
	}, 300, 100)
	tt.Frame()
	p := scrubLabel(t, tt, "D")
	tt.Drag(p, Point{p.X + 10, p.Y})
	if v.Peek() != 5 {
		t.Errorf("disabled, scrubbed to %v", v.Peek())
	}
	off.Set(false)
	tt.Frame()
	tt.PressButton(p, 0, 1)
	tt.MoveTo(Point{p.X + 6, p.Y})
	if v.Peek() != 8 {
		t.Fatalf("enabled: %v, want 8", v.Peek())
	}
	tt.CancelPress()
	if v.Peek() != 5 || ended {
		t.Errorf("canceled: %v, ended %v; want 5, no end", v.Peek(), ended)
	}
}

// Assistive technology reads the label as text, which it cannot press:
// the number input is the control.
func TestScrubAccess(t *testing.T) {
	v := NewSignal(1.0)
	tt := NewTester(func() {
		Row().Children(func() {
			Text("Width").Scrub(v, 0, 10, 1)
			NumberInput(v, 0, 10, 1).Label("Width")
		})
	}, 400, 100)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	tt.Frame()
	tree := tt.h.access
	label := accessHaving(t, tree, RoleText, "Width")
	if label.Actions&platform.ActionPress != 0 {
		t.Errorf("the scrub label can be pressed: %+v", label)
	}
	if label.States&platform.AccessFocusable != 0 {
		t.Error("the scrub label takes the focus")
	}
	in, ok := tt.AccessByRole(RoleTextField, "Width")
	if !ok || in.Value != "1" {
		t.Errorf("the input: %+v", in)
	}
}

// On a touch screen a finger moving across the label scrubs it, and one
// moving down scrolls the list around it, changing nothing, however
// narrow the label is.
func TestScrubTouch(t *testing.T) {
	var sv Element
	v := NewSignal(50.0)
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			// Narrower than tall, as a letter: alone, a finger going down
			// would drag it.
			Text("W").Scrub(v, 0, 100, 1).Style(style.Width(30), style.Height(100), style.NoShrink(true))
			Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 200, 200)
	tt.Frame()
	tt.FingerDown(Point{15, 50})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{16, 30})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{16, 20})
	tt.Frame()
	if y, _ := scrollOf(tt, sv); v.Peek() != 50 || y != 10 {
		t.Errorf("down: scrubbed to %v, scrolled %v", v.Peek(), y)
	}
	tt.FingerUp(Point{16, 20})
	tt.Advance(5 * time.Second)
	tt.e.x(sv.id).scrollOf().scrollY = 0
	tt.e.mark(sv.id, dirtyPaint)
	tt.Frame()
	tt.FingerDown(Point{15, 50})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{35, 51})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{55, 51})
	if y, _ := scrollOf(tt, sv); v.Peek() <= 50 || y != 0 {
		t.Errorf("across: scrubbed to %v, scrolled %v", v.Peek(), y)
	}
	tt.FingerUp(Point{55, 51})
}
