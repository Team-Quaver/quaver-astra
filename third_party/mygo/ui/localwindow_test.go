package ui

import (
	"math"
	"testing"

	"github.com/egoist/mygo/style"
)

func nearPoint(t *testing.T, what string, x, y, wx, wy float32) {
	t.Helper()
	if math.Abs(float64(x-wx)) > 0.01 || math.Abs(float64(y-wy)) > 0.01 {
		t.Errorf("%s: (%v, %v), want (%v, %v)", what, x, y, wx, wy)
	}
}

// A point of a rotated box maps to where the box shows it, which the
// pointer clicks, and back.
func TestLocalToWindowRotated(t *testing.T) {
	clicks := 0
	var box Element
	tt := NewTester(func() {
		box = Box().Style(style.Position(style.Absolute), style.Left(60), style.Top(50), style.Width(80), style.Height(30),
			style.Background(style.RGB(220, 20, 30)), style.Rotate(45)).OnClick(func() { clicks++ })
	}, 220, 180)
	x, y := box.LocalToWindow(15, 10)
	// The box turns around its middle, (100, 65): (15, 10) is (-25, -5)
	// from it, turned 45 degrees clockwise.
	c, s := float32(math.Sqrt2/2), float32(math.Sqrt2/2)
	nearPoint(t, "LocalToWindow(15, 10)", x, y, 100+(-25*c+5*s), 65+(-25*s-5*c))
	if px := tt.Image().RGBAAt(int(x), int(y)); px.R != 220 || px.G != 20 {
		t.Errorf("the box does not show at (%v, %v): %v", x, y, px)
	}
	tt.ClickAt(Point{x, y})
	if clicks != 1 {
		t.Errorf("a click there made %d clicks, want 1", clicks)
	}
	lx, ly, ok := box.WindowToLocal(x, y)
	if !ok {
		t.Fatal("WindowToLocal: no inverse")
	}
	nearPoint(t, "WindowToLocal", lx, ly, 15, 10)
	if box.LayoutBounds() != (Rect{60, 50, 80, 30}) {
		t.Errorf("the pose moved the layout: %v", box.LayoutBounds())
	}
}

// Nested poses compose, a reflection among them.
func TestLocalToWindowNested(t *testing.T) {
	var child Element
	clicks := 0
	corner := style.Transform{OriginX: style.Frac(0), OriginY: style.Frac(0)}
	tt := NewTester(func() {
		outer := corner
		outer.Scale, outer.X, outer.Y = 2, 10, 5
		inner := corner
		inner.ScaleX, inner.Rotate = -1, 90
		Box().Style(style.Position(style.Absolute), style.Left(40), style.Top(30), style.Width(80), style.Height(80), style.Pose(outer)).Children(func() {
			child = Box().Style(style.Position(style.Absolute), style.Left(10), style.Top(15), style.Width(20), style.Height(10),
				style.Background(style.RGB(10, 120, 220)), style.Pose(inner)).OnClick(func() { clicks++ })
		})
	}, 250, 220)
	// The child's (5, 4) reflects to (-5, 4), turns to (-4, -5), and the
	// parent's scale and move take (46, 40) to (62, 55).
	x, y := child.LocalToWindow(5, 4)
	nearPoint(t, "LocalToWindow(5, 4)", x, y, 62, 55)
	tt.ClickAt(Point{x, y})
	if clicks != 1 {
		t.Errorf("a click there made %d clicks, want 1", clicks)
	}
	if px := tt.Image().RGBAAt(int(x), int(y)); px.B != 220 {
		t.Errorf("the child does not show at (%v, %v): %v", x, y, px)
	}
	lx, ly, ok := child.WindowToLocal(x, y)
	if !ok {
		t.Fatal("WindowToLocal: no inverse")
	}
	nearPoint(t, "WindowToLocal", lx, ly, 5, 4)
}
