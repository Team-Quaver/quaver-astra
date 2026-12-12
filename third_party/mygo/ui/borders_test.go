package ui

import (
	"testing"

	sty "github.com/egoist/mygo/style"
)

// Each side of a border takes its own width, which the content box
// keeps inside, and a dashed border alternates along its sides with a
// dash at both ends.
func TestBorderWidths(t *testing.T) {
	red := sty.RGB(220, 0, 0)
	tt := NewTester(func() {
		Box().Style(sty.Width(100), sty.Height(60), sty.Background(sty.RGB(255, 255, 255)),
			sty.BorderColor(red), sty.Padding(4), sty.BorderWidth(2, 0, 6, 10)).Children(func() {
			cellBox("inner", sty.Of(sty.Width(sty.Fill), sty.Height(sty.Fill)))
		})
		Box().Style(sty.Width(100), sty.Height(60), sty.Margin(10, 0, 0, 0), sty.BorderWidth(2), sty.BorderColor(red), sty.BorderStyle(sty.Dashed))
		Box().Style(sty.Width(100), sty.Height(20), sty.BorderColor(red), sty.BorderWidth(sty.Pad(0, 0, 0, 3).Logical()))
	}, 120, 200)
	if inner := box(t, tt, "inner"); !nearRect(inner, Rect{14, 6, 82, 44}) {
		t.Errorf("the content box is %v inside a border of 2, 0, 6, 10", inner)
	}
	img := tt.Image()
	isRed := func(x, y int) bool { c := img.RGBAAt(x, y); return c.R > 200 && c.G < 40 }
	for _, p := range []struct {
		x, y int
		red  bool
	}{{5, 30, true}, {50, 0, true}, {50, 56, true}, {98, 30, false}, {50, 30, false}, {1, 140, true}, {98, 140, false}} {
		if isRed(p.x, p.y) != p.red {
			t.Errorf("pixel (%d, %d) red: %v", p.x, p.y, !p.red)
		}
	}
	// The dashed border alternates along its top.
	changes, last := 0, isRed(0, 71)
	for x := 1; x < 100; x++ {
		if r := isRed(x, 71); r != last {
			changes, last = changes+1, r
		}
	}
	if changes < 10 {
		t.Errorf("a dashed border changes %d times along its top", changes)
	}
	if !isRed(1, 71) || !isRed(98, 71) {
		t.Error("a dashed border does not start and end with a dash")
	}
	// Right to left, the box goes to the right, and its start's border
	// to its right.
	tt.SetDirection(RightToLeft)
	img = tt.Image()
	if !isRed(118, 140) || isRed(21, 140) {
		t.Error("right to left, the start's border is not at the right")
	}
}

// A scroll container clips its children inside each side of its border.
func TestBorderSidesClip(t *testing.T) {
	blue := sty.RGB(0, 0, 255)
	tt := NewTester(func() {
		Box().Style(sty.Width(60), sty.Height(60), sty.BorderColor(sty.RGB(255, 0, 0)), sty.Overflow(sty.Clip), sty.BorderWidth(0, 0, 0, 10)).Children(func() {
			Box().Style(sty.Position(sty.Absolute), sty.Left(-20), sty.Top(-20), sty.Width(100), sty.Height(100), sty.Background(blue))
		})
	}, 100, 100)
	img := tt.Image()
	if c := img.RGBAAt(5, 30); !isColor(c, sty.RGB(255, 0, 0)) {
		t.Errorf("the left border paints %v", c)
	}
	if c := img.RGBAAt(30, 0); !isColor(c, blue) {
		t.Errorf("at the top, without a border, paints %v", c)
	}
}
