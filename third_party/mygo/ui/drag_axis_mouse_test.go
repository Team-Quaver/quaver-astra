package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// A mouse dragged from an element that takes clicks, along the way of what
// drags around it (DragAxis), presses that from where it went down. One
// pressing what drags itself presses it once, and the secondary button,
// a disabled element between and a drag the other way leave it alone.
func TestDragAxisMouse(t *testing.T) {
	for _, tc := range []struct {
		name          string
		child, off    bool
		button        int
		dx, dy        float32
		want          []PointerEventKind
		clicks, press int
	}{
		{"by its child", true, false, 0, 60, 5, []PointerEventKind{PointerPress, PointerMove, PointerMove, PointerRelease}, 0, 1},
		{"by itself", false, false, 0, 60, 5, []PointerEventKind{PointerPress, PointerMove, PointerMove, PointerRelease}, 0, 1},
		{"within the slop", true, false, 0, 5, 0, nil, 1, 0},
		{"the other way", true, false, 0, 5, 60, nil, 1, 0},
		{"the secondary button", true, false, 1, 60, 5, nil, 0, 0},
		{"through a disabled element", true, true, 0, 60, 5, nil, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var heard []PointerEventKind
			clicks := 0
			var from Point
			tt := NewTester(func() {
				Box().Style(style.Width(200), style.Height(200)).DragAxis(style.Horizontal).OnPointer(func(ev PointerEvent) {
					heard = append(heard, ev.Kind)
					if ev.Kind == PointerPress {
						from = ev.Window
					}
				}).Children(func() {
					if !tc.child {
						return
					}
					Box().Disabled(tc.off).Children(func() {
						Box().Style(style.Width(200), style.Height(200)).OnClick(func() { clicks++ })
					})
				})
			}, 200, 200)
			at := Point{100, 100}
			tt.MoveTo(at)
			tt.PressButton(at, tc.button, 1)
			tt.MoveTo(Point{at.X + tc.dx/2, at.Y + tc.dy/2})
			to := Point{at.X + tc.dx, at.Y + tc.dy}
			tt.MoveTo(to)
			tt.ReleaseButton(to, tc.button)
			if !slices.Equal(heard, tc.want) || clicks != tc.clicks {
				t.Errorf("heard %v and %d clicks, want %v and %d", heard, clicks, tc.want, tc.clicks)
			}
			if tc.press > 0 && from != at {
				t.Errorf("pressed from %v, not where the mouse went down", from)
			}
		})
	}
}
