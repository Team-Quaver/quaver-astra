package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestDraggableCaught checks that a press catching a Draggable element
// on its way to rest holds it there, offset telling where, and that
// letting go without dragging sends it on to rest, as a throw would
// have, unthrown: it neither stays where it was caught while offset
// tells the rest, nor counts as a drag.
func TestDraggableCaught(t *testing.T) {
	clicks, ends := 0, 0
	off := NewSignal(Point{})
	dragging := NewSignal(false)
	var seen []bool
	tt := NewTester(func() {
		Effect(func() { seen = append(seen, dragging.Get()) })
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Position(style.Absolute), style.Left(20), style.Top(20), style.Width(60), style.Height(40)).
				Draggable(off, DraggableOptions{Axis: style.Horizontal, Bounds: &Rect{W: 200},
					Snap: Nearest(Point{}, Point{X: 200}), Dragging: dragging,
					OnDragEnd: func(Point) { ends++ }}).
				OnClick(func() { clicks++ })
		})
	}, 400, 200)
	tt.Frame()
	shown := func() float32 { return tt.e.ext[3].motion.drag.x }
	settle := func() {
		for i := 0; i < 300; i++ {
			tt.Advance(16 * time.Millisecond)
		}
	}
	// Set, it goes to 200; caught on the way, it holds there.
	off.Set(Point{X: 200})
	for i := 0; i < 5; i++ {
		tt.Advance(16 * time.Millisecond)
	}
	at := shown()
	if at <= 0 || at >= 199 {
		t.Fatalf("5 frames in, it shows at %v: want it on its way", at)
	}
	tt.Press(Point{20 + at + 30, 40}, 0)
	if got := off.Peek(); got != (Point{X: at}) {
		t.Errorf("caught at %v, offset is %v", at, got)
	}
	settle()
	if shown() != at {
		t.Errorf("held at %v, it went on to %v", at, shown())
	}
	tt.Release(Point{20 + at + 30, 40})
	settle()
	if shown() != 200 || off.Peek() != (Point{X: 200}) {
		t.Errorf("let go, it rests at %v with offset %v: want 200", shown(), off.Peek())
	}
	if clicks != 1 || ends != 0 || len(seen) != 1 {
		t.Errorf("the catch clicked %d times, ended %d drags, and Dragging went %v: want a click, no drag", clicks, ends, seen)
	}
}
