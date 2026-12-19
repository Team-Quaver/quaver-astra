package ui

import (
	"image"
	"testing"

	"github.com/egoist/mygo/style"
)

// The copy of an element dragged inside a Themed takes the Themed's
// theme, as the element does in place, and as before 1.0 (#3205).
func TestDragCopyTakesThemedTheme(t *testing.T) {
	for _, kept := range []bool{false, true} {
		shown := NewSignal(true)
		tt := NewTester(func() {
			th := *DarkTheme()
			th.Accent = style.RGB(255, 0, 0)
			Column().Style(style.Padding(20)).Children(func() {
				Themed(&th).Style(style.Width(200), style.Height(60)).Children(func() {
					Show(shown, func() {
						tcBox("Source", 100, 40).Drag("row").Style(style.Background(style.Palette.Accent))
					})
				})
			})
		}, 400, 400)
		src := tcRect(tt, "Source")
		tt.Press(Point{src.X + 10, src.Y + 10}, 0)
		tt.MoveTo(Point{src.X + 30, src.Y + 30})
		if kept {
			shown.Set(false)
			tt.Frame()
		}
		tt.MoveTo(Point{60, 250})
		if c := tt.Image().RGBAAt(100, 260); c.R < 150 || c.B > 100 {
			t.Errorf("kept %v: the copy takes the window's accent, not the Themed's: %v", kept, c)
		}
		tt.Release(Point{60, 250})
	}
}

// Dragging an element faded as a group (s.Opacity), or blurred, leaves
// it in place as it was: its copy renders into layers of its own, not
// into the element's, which the frame draws in place too (#3204).
func TestDragCopyKeepsLayersInPlace(t *testing.T) {
	for _, look := range []struct {
		name  string
		style style.Attr
	}{
		{"faded", style.Opacity(0.5)},
		{"blurred", style.Blur(2)},
	} {
		tt := NewTester(func() {
			Column().Style(style.Padding(20)).Children(func() {
				tcBox("Source", 100, 40).Drag("row").Style(look.style, style.Background(style.RGB(255, 0, 0)), style.Radius(6)).Children(func() {
					Box().Style(style.Width(60), style.Height(20), style.Background(style.RGB(0, 0, 255)), style.Radius(4))
				})
			})
		}, 400, 400)
		src := tcRect(tt, "Source")
		area := image.Rect(int(src.X)-8, int(src.Y)-8, int(src.X+src.W)+8, int(src.Y+src.H)+8)
		before := tt.Image().SubImage(area).(*image.RGBA)
		tt.Press(Point{src.X + 10, src.Y + 10}, 0)
		tt.MoveTo(Point{src.X + 30, src.Y + 30})
	moves:
		for _, at := range []Point{{60.5, 250.5}, {61.25, 260.75}, {62.5, 270.5}} {
			tt.MoveTo(at)
			now := tt.Image()
			for y := area.Min.Y; y < area.Max.Y; y++ {
				for x := area.Min.X; x < area.Max.X; x++ {
					if a, b := before.RGBAAt(x, y), now.RGBAAt(x, y); a != b {
						t.Errorf("%s: dragged to %v, the element in place changed at %d,%d: %v, was %v", look.name, at, x, y, b, a)
						break moves
					}
				}
			}
		}
		tt.Release(Point{62.5, 270.5})
	}
}
