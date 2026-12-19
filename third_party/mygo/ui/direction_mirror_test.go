package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// Right to left, a range slider fills from the right: its knobs are where
// a left to right one's are, mirrored, pixel for pixel; Left raises the
// knob with the focus, and dragging right lowers it.
func TestRangeSliderRightToLeft(t *testing.T) {
	low, high := NewSignal(20.0), NewSignal(60.0)
	view := func() {
		RangeSlider(low, high, 0, 100, 1).Label("Price").Style(style.Width(220))
	}
	ltr := NewTester(view, 220, 40)
	ltr.Frame()
	rtl := NewTester(view, 220, 40)
	rtl.SetDirection(RightToLeft)
	rtl.Frame()
	// The knobs' middles travel 200 DIPs, from 10 at the right.
	for name, v := range map[string]float64{"minimum": 20, "maximum": 60} {
		k := box(t, rtl, name)
		if want := 220 - along(Rect{0, 0, 220, 0}, v); !near(k.X+k.W/2, want) {
			t.Errorf("right to left, the %s knob's middle is at %v, want %v", name, k.X+k.W/2, want)
		}
	}
	a, b := ltr.Image(), rtl.Image()
	s := a.Bounds().Dx() / 220
	for y := 0; y < 24*s; y++ {
		for x := 0; x < 220*s; x++ {
			p, q := a.RGBAAt(x, y), b.RGBAAt(220*s-1-x, y)
			if d := max(diff8(p.R, q.R), diff8(p.G, q.G), diff8(p.B, q.B), diff8(p.A, q.A)); d > 2 {
				t.Fatalf("at %d, %d: %v left to right, %v mirrored right to left", x, y, p, q)
			}
		}
	}
	// The keys.
	rtl.Key(0, KeyTab)
	rtl.Key(0, KeyLeft)
	if low.Peek() != 21 {
		t.Errorf("Left on the minimum set it to %v, want 21", low.Peek())
	}
	rtl.Key(0, KeyRight)
	if low.Peek() != 20 {
		t.Errorf("Right on the minimum set it to %v, want 20", low.Peek())
	}
	// Both at 100, at the left: dragged right, the minimum moves.
	low.Set(100)
	high.Set(100)
	rtl.Frame()
	rtl.PressButton(Point{10, 10}, 0, 1)
	rtl.MoveTo(Point{50, 10})
	rtl.MoveTo(Point{90, 10})
	rtl.ReleaseButton(Point{90, 10}, 0)
	if low.Peek() != 60 || high.Peek() != 100 {
		t.Errorf("dragged right from where the knobs meet: %v to %v, want 60 to 100", low.Peek(), high.Peek())
	}
}

func diff8(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}

// Right to left, the first pane of a split is on the right: dragging the
// divider left and Left widen it.
func TestSplitRightToLeft(t *testing.T) {
	size := NewSignal[float32](100)
	tt := NewTester(func() {
		Split(size,
			func() { Box().Label("a").Style(style.Width(style.Fill), style.Height(style.Fill)) },
			func() { Box().Label("b").Style(style.Width(style.Fill), style.Height(style.Fill)) },
		).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 400, 200)
	tt.SetDirection(RightToLeft)
	tt.Frame()
	a, b := splitPanes(t, tt)
	if a.X != 300 || a.W != 100 || b.X != 0 || b.W != 299 {
		t.Fatalf("right to left, panes %v and %v", a, b)
	}
	// The divider, at the left of the first pane.
	tt.Drag(Point{299.5, 100}, Point{269.5, 100})
	tt.Frame()
	if size.Peek() != 130 {
		t.Errorf("dragging the divider 30 to the left made the pane %v wide, want 130", size.Peek())
	}
	tt.Key(0, KeyLeft)
	if size.Peek() <= 130 {
		t.Errorf("Left made the pane %v wide, want wider", size.Peek())
	}
	w := size.Peek()
	tt.Key(0, KeyRight)
	if size.Peek() >= w {
		t.Errorf("Right made the pane %v wide, want narrower than %v", size.Peek(), w)
	}
}
