package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"

	"github.com/egoist/mygo/style"
)

// Tests of drags and presses ported from before 1.0
// (docs/rfc/pre-1.0-tests/motion.md).

// pointerAt sends a pointer event at (x, y) to tt without a frame.
func pointerAt(tt *Tester, kind platform.SurfaceEventKind, x, y float32) {
	tt.pev(platform.SurfaceEvent{Kind: kind, X: float64(x), Y: float64(y), Clicks: 1})
}

// A drag's velocity is the pointer's over its last moves, told once as it
// lets go; a pointer resting before it lets go throws nothing, and a
// click is no drag.
func TestDragVelocity(t *testing.T) {
	offset := NewSignal(Point{})
	var ended []Point
	clicks := 0
	tt := dragTester(offset, DraggableOptions{OnDragEnd: func(v Point) { ended = append(ended, v) }}, &clicks)
	step := func(d time.Duration) {
		tt.now = tt.now.Add(d)
		tt.h.clock = tt.now
	}
	pointerAt(tt, platform.PointerMove, 10, 10)
	pointerAt(tt, platform.PointerDown, 10, 10)
	for i := 1; i <= 5; i++ {
		step(10 * time.Millisecond)
		pointerAt(tt, platform.PointerMove, 10+float32(i)*5, 10+float32(i)*2)
	}
	step(5 * time.Millisecond)
	pointerAt(tt, platform.PointerUp, 35, 20)
	tt.Frame()
	if len(ended) != 1 {
		t.Fatalf("the drag ended %d times", len(ended))
	}
	closeFloat(t, ended[0].X, 500)
	closeFloat(t, ended[0].Y, 200)
	tt.Advance(5 * time.Second)
	if len(ended) != 1 {
		t.Fatal("the drag ended twice")
	}
	// A pointer resting before it lets go flings nothing.
	ended = nil
	pointerAt(tt, platform.PointerMove, 60, 30)
	pointerAt(tt, platform.PointerDown, 60, 30)
	step(10 * time.Millisecond)
	pointerAt(tt, platform.PointerMove, 80, 30)
	step(200 * time.Millisecond)
	pointerAt(tt, platform.PointerUp, 80, 30)
	tt.Frame()
	if len(ended) != 1 || ended[0] != (Point{}) {
		t.Fatalf("resting, it let go at %v", ended)
	}
	// A click ends no drag.
	ended = nil
	tt.Advance(5 * time.Second)
	at, _ := tt.Find("card")
	tt.ClickAt(Point{at.X + 10, at.Y + 10})
	if len(ended) != 0 || clicks != 1 {
		t.Fatalf("a click ended a drag %d times and clicked %d", len(ended), clicks)
	}
}

// pressTester shows a 200×100 box telling, as the pointer's events come,
// whether it is pressed, how far the pointer moved it pressed, where the
// pointer let go and how many times it was clicked.
type pressBox struct {
	held    bool
	moved   float32
	last    float32
	release float32
	clicks  int
}

func pressTester(b *pressBox) *Tester {
	return NewTester(func() {
		Box().Style(style.Width(200), style.Height(100)).
			OnPress(func(down bool) { b.held = down }).
			OnPointer(func(ev PointerEvent) {
				switch ev.Kind {
				case PointerPress:
					b.last = ev.X
				case PointerMove:
					if b.held {
						b.moved += ev.X - b.last
						b.last = ev.X
					}
				case PointerRelease:
					b.moved += ev.X - b.last
					b.release = ev.X
				}
			}).
			OnClick(func() { b.clicks++ })
	}, 300, 150)
}

// The moves before a release, and the release's own, reach the element
// while it is pressed, though no frame came between them; the press ends
// with the release, and a press after it, before a frame, holds it again.
func TestDraggedBeforeRelease(t *testing.T) {
	var b pressBox
	tt := pressTester(&b)
	tt.PressButton(Point{10, 50}, 0, 1)
	tt.MoveTo(Point{40, 50})
	tt.ReleaseButton(Point{70, 50}, 0)
	if b.moved != 60 || b.held || b.clicks != 1 {
		t.Fatalf("let go 60 DIPs right: moved %v, still pressed %v, %d clicks", b.moved, b.held, b.clicks)
	}
	b.moved = 0
	tt.PressButton(Point{10, 50}, 0, 1)
	pointerAt(tt, platform.PointerMove, 40, 50)
	pointerAt(tt, platform.PointerUp, 70, 50)
	pointerAt(tt, platform.PointerMove, 150, 50)
	tt.Frame()
	if b.moved != 60 || b.held {
		t.Errorf("moved 60 DIPs right and let go before a frame: moved %v, still pressed %v", b.moved, b.held)
	}
	b.moved, b.clicks = 0, 0
	tt.PressButton(Point{10, 50}, 0, 1)
	pointerAt(tt, platform.PointerMove, 40, 50)
	pointerAt(tt, platform.PointerUp, 70, 50)
	pointerAt(tt, platform.PointerDown, 70, 50)
	tt.Frame()
	if b.moved != 60 || !b.held || b.clicks != 1 {
		t.Errorf("pressed again after a release before a frame: moved %v, still pressed %v, %d clicks, want 60, pressed, 1", b.moved, b.held, b.clicks)
	}
	tt.ReleaseButton(Point{70, 50}, 0)
	if b.held || b.clicks != 2 {
		t.Errorf("let go of the second press: still pressed %v, %d clicks, want 2", b.held, b.clicks)
	}
}

// Where the pointer let go of a pressed element is where the element
// hears it let go, though no frame came between the moves and the
// release, nor between the release and a move on.
func TestPressedBeforeRelease(t *testing.T) {
	var b pressBox
	tt := pressTester(&b)
	tt.PressButton(Point{10, 50}, 0, 1)
	pointerAt(tt, platform.PointerMove, 40, 50)
	pointerAt(tt, platform.PointerUp, 70, 50)
	pointerAt(tt, platform.PointerMove, 250, 50)
	tt.Frame()
	if b.release != 70 || b.held {
		t.Errorf("let go at 70 before a frame: let go at %v, still pressed %v", b.release, b.held)
	}
}
