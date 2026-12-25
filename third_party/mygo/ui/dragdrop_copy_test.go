package ui

import (
	"fmt"
	"image"
	"testing"
	"time"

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

// TestHeldDragSleeps: a drag held still, once the window showed it, asks
// for no frame and sets no timer, and what is dragged stays in place as it
// was as what is beside it changes afterwards.
func TestHeldDragSleeps(t *testing.T) {
	status := NewSignal("before")
	item := func(i int) {
		if i == 0 {
			Text(status)
		} else {
			tcBox(fmt.Sprint("Item ", i), 60, 20).Style(style.Background(style.RGB(255, 0, 0)))
		}
	}
	row := func(i int, _ ListRow) { item(i) }
	for _, c := range []struct {
		name string
		view func()
	}{
		{"Drag", func() {
			item(0)
			tcBox("Item 1", 60, 20).Drag("item").Style(style.Background(style.RGB(255, 0, 0)))
		}},
		{"List.Reorder", func() { List(ints(4), self, row).RowHeight(30).Reorder(func([]int, int) {}) }},
		{"List.DragRows", func() { List(ints(4), self, row).RowHeight(30).DragRows(func([]int) any { return "item" }) }},
		{"GridView.Reorder", func() { GridView(ints(4), self, row).CellSize(100, 30).Reorder(func([]int, int) {}) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			status.Set("before")
			tt := NewTester(func() { Column().Style(style.Height(200)).Children(c.view) }, 300, 300)
			r := tcRect(tt, "Item 1")
			area := image.Rect(int(r.X), int(r.Y), int(r.X+r.W), int(r.Y+r.H))
			before := tt.Image().SubImage(area).(*image.RGBA)
			at := r.Center()
			tt.Press(at, 0)
			// By whole pixels, as what moved so may paint as it did, moved.
			tt.MoveTo(Point{at.X + 60, at.Y + 20})
			tt.Advance(time.Second)
			tt.Advance(time.Second)
			if tt.FrameRequested() || tt.Animating() {
				t.Error("a drag held still asks for a frame")
			}
			if d, ok := tt.NextTimer(); ok {
				t.Errorf("a drag held still sets a timer, due in %v", d)
			}
			status.Set("after")
			tt.Frame()
			now := tt.Image()
			for y := area.Min.Y; y < area.Max.Y; y++ {
				for x := area.Min.X; x < area.Max.X; x++ {
					if a, b := before.RGBAAt(x, y), now.RGBAAt(x, y); a != b {
						t.Fatalf("what is dragged changed in place at %d,%d: %v, was %v", x, y, b, a)
					}
				}
			}
		})
	}
}
