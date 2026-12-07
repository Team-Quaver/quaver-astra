package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// clipAxisApp is a 40×40 box at (40, 40) clipping along one axis, holding
// a red square 120×120 reaching 40 DIPs past each of its edges, which
// counts its clicks.
func clipAxisApp(mode style.OverflowMode, clicks *int) *Tester {
	return NewTester(func() {
		Box().Style(style.Width(120), style.Height(120), style.Background(gWhite), style.Padding(40)).Children(func() {
			Box().Style(style.Width(40), style.Height(40), style.NoShrink(true), style.Overflow(mode)).Children(func() {
				Box().Style(style.Margin(-40, 0, 0, -40), style.NoShrink(true),
					style.Width(120), style.Height(120), style.Background(gRed)).OnClick(func() { *clicks++ })
			})
		})
	}, 120, 120)
}

// ClipX cuts what is inside at the left and right edges only, and ClipY
// at the top and bottom only, as before 1.0 (Element.ClipX, ClipY): what
// it cuts neither shows nor takes clicks, and what reaches past the other
// edges does both.
func TestClipOneAxis(t *testing.T) {
	for _, c := range []struct {
		mode      style.OverflowMode
		cut, kept Point // outside the box, beside it and above it
	}{
		{style.ClipX, Point{20, 60}, Point{60, 20}},
		{style.ClipY, Point{60, 20}, Point{20, 60}},
	} {
		clicks := 0
		tt := clipAxisApp(c.mode, &clicks)
		img := tt.Image()
		if px := img.RGBAAt(int(c.cut.X), int(c.cut.Y)); !whitePx(px) {
			t.Errorf("mode %d: at %v, cut, %v, want white", c.mode, c.cut, px)
		}
		if px := img.RGBAAt(int(c.kept.X), int(c.kept.Y)); !redPx(px) {
			t.Errorf("mode %d: at %v, kept, %v, want red", c.mode, c.kept, px)
		}
		if px := img.RGBAAt(60, 60); !redPx(px) {
			t.Errorf("mode %d: in the box %v, want red", c.mode, px)
		}
		tt.ClickAt(c.cut)
		if clicks != 0 {
			t.Errorf("mode %d: a click where it is cut reached the square", c.mode)
		}
		tt.ClickAt(c.kept)
		if clicks != 1 {
			t.Errorf("mode %d: a click where it reaches out reached it %d times, want 1", c.mode, clicks)
		}
	}
}

// What clips sideways shrinks in a row below the width of what is inside
// it, as before 1.0 (Clip and ClipX, as CSS's overflow: clip), while
// what does not keeps its content's width.
func TestClipShrinksInRow(t *testing.T) {
	for _, c := range []struct {
		mode style.OverflowMode
		want float32
	}{
		{style.Clip, 100},
		{style.ClipX, 100},
		{style.ClipY, 200},
		{style.Visible, 200},
	} {
		var box Element
		NewTester(func() {
			Row().Style(style.Width(100)).Children(func() {
				box = Box().Style(style.Overflow(c.mode)).Children(func() {
					Box().Style(style.MinWidth(200), style.Height(20))
				})
			})
		}, 300, 100)
		if w := box.LayoutBounds().W; w != c.want {
			t.Errorf("mode %d: %v wide, want %v", c.mode, w, c.want)
		}
	}
}
