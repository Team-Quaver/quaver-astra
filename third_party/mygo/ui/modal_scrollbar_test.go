package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// The thumb of a scroll bar in a modal panel drags, though nothing under
// it takes a click.
func TestModalScrollbarThumbDrags(t *testing.T) {
	var scroll, content Element
	tt := NewTester(func() {
		Overlay(func() {
			Row().Modal().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
				style.Justify(style.Center), style.Align(style.Center)).Children(func() {
				Column().Style(style.Width(200), style.Height(200)).Children(func() {
					scroll = ScrollView().Style(style.Width(200), style.Height(200))
					scroll.Children(func() {
						content = Box().Style(style.Height(1000), style.NoShrink(true))
					})
				})
			})
		})
	}, 400, 300)
	tt.Frame()
	box := scroll.Bounds()
	from := Point{X: box.X + box.W - 5, Y: box.Y + 10}
	tt.MoveTo(from)
	tt.Frame()
	before := content.Bounds().Y
	tt.Drag(from, Point{X: from.X, Y: from.Y + 80})
	if y := content.Bounds().Y; y >= before {
		t.Fatalf("content at %v after dragging the thumb, from %v", y, before)
	}
}
