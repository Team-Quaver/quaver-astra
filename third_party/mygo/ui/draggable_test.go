package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

func dragTester(offset *Signal[Point], o DraggableOptions, clicks *int) *Tester {
	return NewTester(func() {
		Box().Style(style.Width(400), style.Height(200)).Children(func() {
			Box().Label("card").Style(style.Width(50), style.Height(50), style.Background(style.RGB(255, 0, 0))).
				OnClick(func() { *clicks++ }).
				Draggable(offset, o)
		})
	}, 400, 200)
}

func TestDraggableFollowsThePointerAndRests(t *testing.T) {
	offset := NewSignal(Point{})
	dragging := NewSignal(false)
	clicks := 0
	tt := dragTester(offset, DraggableOptions{Dragging: dragging}, &clicks)
	tt.PressButton(Point{25, 25}, 0, 1)
	tt.MoveTo(Point{40, 30})
	if !dragging.Peek() || offset.Peek() != (Point{15, 5}) {
		t.Fatalf("dragged, the offset is %v, dragging %v", offset.Peek(), dragging.Peek())
	}
	before := tt.Stats()
	tt.MoveTo(Point{75, 35})
	d := tt.Stats()
	if d.Bindings-before.Bindings != 1 || d.Measured != before.Measured || d.Arranged != before.Arranged {
		t.Fatalf("a move of the drag ran %d bindings, measured %d, arranged %d",
			d.Bindings-before.Bindings, d.Measured-before.Measured, d.Arranged-before.Arranged)
	}
	if px := tt.Image().RGBAAt(95, 45); px.G != 0 {
		t.Fatalf("the card does not show where the pointer took it: %+v", px)
	}
	// It rests a moment, then is let go: no throw.
	tt.Advance(200 * time.Millisecond)
	tt.ReleaseButton(Point{75, 35}, 0)
	if clicks != 0 {
		t.Fatal("the drag clicked the card")
	}
	if offset.Peek() != (Point{50, 10}) || dragging.Peek() {
		t.Fatalf("let go, the offset is %v", offset.Peek())
	}
	tt.Frame()
	if tt.Animating() || tt.FrameRequested() {
		t.Fatal("at rest, the card asks for frames")
	}
	// A click without a move clicks.
	tt.ClickAt(Point{75, 35})
	if clicks != 1 {
		t.Fatal("a click on the card did not click it")
	}
}

func TestDraggableThrowsToASnap(t *testing.T) {
	offset := NewSignal(Point{})
	var thrown Point
	clicks := 0
	tt := dragTester(offset, DraggableOptions{
		Axis: style.Horizontal, Bounds: &Rect{W: 300},
		Snap:      Nearest(Point{}, Point{X: 300}),
		OnDragEnd: func(v Point) { thrown = v },
	}, &clicks)
	tt.PressButton(Point{25, 25}, 0, 1)
	tt.MoveTo(Point{35, 40})
	tt.MoveTo(Point{55, 40})
	tt.MoveTo(Point{75, 40})
	tt.ReleaseButton(Point{95, 40}, 0)
	if thrown.X < 500 || thrown.Y != 0 {
		t.Fatalf("thrown at %v", thrown)
	}
	if offset.Peek() != (Point{X: 300}) {
		t.Fatalf("the throw rests at %v, not the far snap", offset.Peek())
	}
	if !tt.Animating() {
		t.Fatal("the card jumped to rest")
	}
	before := tt.Stats()
	tt.Frame()
	if d := tt.Stats(); d.Bindings != before.Bindings || d.Measured != before.Measured {
		t.Fatal("a frame going to rest ran bindings or laid out")
	}
	for tt.Animating() {
		tt.Frame()
	}
	if r := tt.e.absRect(tt.find("card")); r.X != 0 {
		t.Fatalf("the drag moved the card's layout to %v", r.X)
	}
	if r, _ := tt.Find("card"); r.X != 300 {
		t.Fatalf("the card shows at %v, not where its offset rests", r.X)
	}
	tt.Frame()
	if tt.FrameRequested() {
		t.Fatal("at rest, it asks for frames")
	}
	if px := tt.Image().RGBAAt(320, 25); px.G != 0 {
		t.Fatalf("at rest, the card shows %+v at its snap", px)
	}
}

func TestDraggableRubberbandsPastItsBounds(t *testing.T) {
	offset := NewSignal(Point{})
	clicks := 0
	tt := dragTester(offset, DraggableOptions{Bounds: &Rect{W: 100}}, &clicks)
	tt.PressButton(Point{25, 25}, 0, 1)
	tt.MoveTo(Point{25, 125})
	if y := offset.Peek().Y; y <= 0 || y >= 100 {
		t.Fatalf("pulled 100 past its bounds, it goes %v", y)
	}
	tt.Advance(200 * time.Millisecond)
	tt.ReleaseButton(Point{25, 125}, 0)
	if offset.Peek() != (Point{}) {
		t.Fatalf("let go past its bounds, it rests at %v", offset.Peek())
	}
	for tt.Animating() {
		tt.Frame()
	}
}

func TestDraggableGoesWhereTheAppSetsIt(t *testing.T) {
	offset := NewSignal(Point{})
	clicks := 0
	tt := dragTester(offset, DraggableOptions{}, &clicks)
	offset.Set(Point{X: 100})
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("set, the card jumped")
	}
	for tt.Animating() {
		tt.Frame()
	}
	if px := tt.Image().RGBAAt(125, 25); px.G != 0 {
		t.Fatalf("set, the card is not at its offset: %+v", px)
	}
	tt.SetReduceMotion(true)
	offset.Set(Point{})
	tt.Frame()
	if tt.Animating() {
		t.Fatal("with less motion, the card moves")
	}
}

func TestProjectAndRubberband(t *testing.T) {
	if p := Project(0, 1000); p < 400 || p > 600 {
		t.Fatalf("a throw at 1000/s goes %v", p)
	}
	if r := Rubberband(150, 0, 100, 200); r <= 100 || r >= 150 {
		t.Fatalf("50 past, it shows %v", r)
	}
	if Rubberband(50, 0, 100, 200) != 50 {
		t.Fatal("within, it moved")
	}
}

// A throw is buildable from the options alone: OnDragEnd tells the
// release's velocity, Snap chooses where the projection rests, Shown
// follows where the element shows as it glides there, frame by frame,
// and OnSettle tells its arrival, once.
func TestDraggableThrowShowsAndSettles(t *testing.T) {
	offset := NewSignal(Point{})
	shown := NewSignal(Point{})
	var thrown Point
	var settled []Point
	shownRuns := 0
	clicks := 0
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(200)).Children(func() {
			Box().Label("card").Style(style.Width(50), style.Height(50)).
				OnClick(func() { clicks++ }).
				Draggable(offset, DraggableOptions{
					Axis: style.Horizontal, Bounds: &Rect{W: 300},
					// Covers 100 apart.
					Snap:      func(p Point) Point { return Point{X: float32(math.Round(float64(p.X)/100)) * 100} },
					Shown:     shown,
					OnDragEnd: func(v Point) { thrown = v },
					OnSettle:  func(at Point) { settled = append(settled, at) },
				})
			Text("").Style(style.Dynamic(func() style.Attr {
				shown.Get()
				shownRuns++
				return style.Attr{}
			}))
		})
	}, 400, 200)
	tt.PressButton(Point{25, 25}, 0, 1)
	tt.MoveTo(Point{35, 25})
	tt.MoveTo(Point{45, 25})
	if shown.Peek() != (Point{X: 20}) {
		t.Fatalf("dragged, it shows at %v", shown.Peek())
	}
	tt.ReleaseButton(Point{65, 25}, 0)
	if thrown.X <= 0 || len(settled) != 0 {
		t.Fatalf("thrown at %v, settled %v at once", thrown, settled)
	}
	to := offset.Peek()
	if to.X < 100 || to.X != float32(math.Round(float64(to.X)/100))*100 {
		t.Fatalf("the throw goes to %v, not a cover past the next", to)
	}
	// Frame by frame, it shows on the way, running the bindings reading
	// Shown and laying nothing out.
	last := shown.Peek()
	frames := 0
	for tt.Animating() {
		before := tt.Stats()
		runs := shownRuns
		tt.Frame()
		frames++
		if tt.Stats().Measured != before.Measured {
			t.Fatal("a frame of the glide laid out")
		}
		if now := shown.Peek(); now != last && shownRuns == runs {
			t.Fatal("Shown moved without running its binding")
		}
		last = shown.Peek()
		if frames > 600 {
			t.Fatal("it never rests")
		}
	}
	if frames < 3 || len(settled) != 1 || settled[0] != to || shown.Peek() != to {
		t.Fatalf("after %d frames, settled %v, shows %v, want %v", frames, settled, shown.Peek(), to)
	}
	if clicks != 0 {
		t.Fatal("the throw clicked it")
	}
	// Sent elsewhere by the app, it settles there; caught on the way, it
	// does not, until let go and at rest.
	offset.Set(Point{})
	tt.Frame()
	tt.Frame()
	r := shown.Peek()
	tt.PressButton(Point{r.X + 25, 25}, 0, 1)
	tt.Frame()
	if tt.Animating() || len(settled) != 1 {
		t.Fatalf("caught, it moves (%v) or settled %v", tt.Animating(), settled)
	}
	// Let go, it goes to the cover nearest where it was caught.
	tt.ReleaseButton(Point{r.X + 25, 25}, 0)
	for tt.Animating() {
		tt.Frame()
	}
	if len(settled) != 2 || settled[1] != offset.Peek() || settled[1] != shown.Peek() {
		t.Fatalf("caught and let go, settled %v, at %v", settled, offset.Peek())
	}
	// Less motion: it jumps there, and settles at once.
	tt.SetReduceMotion(true)
	offset.Set(Point{X: 200})
	tt.Frame()
	if len(settled) != 3 || settled[2] != (Point{X: 200}) || shown.Peek() != (Point{X: 200}) {
		t.Fatalf("with less motion, settled %v, shows %v", settled, shown.Peek())
	}
}

// An OnPointer given before or after Draggable runs, and the element
// still drags.
func TestDraggableKeepsOnPointer(t *testing.T) {
	offset := NewSignal(Point{})
	var before, after int
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(200)).Children(func() {
			Box().Label("card").Style(style.Width(50), style.Height(50)).
				OnPointer(func(PointerEvent) { before++ }).
				Draggable(offset, DraggableOptions{}).
				OnPointer(func(PointerEvent) { after++ })
		})
	}, 400, 200)
	tt.Drag(Point{25, 25}, Point{125, 25})
	if before == 0 || before != after || offset.Peek().X != 100 {
		t.Fatalf("the handlers ran %d and %d times, the offset is %v", before, after, offset.Peek())
	}
}

// Draggable times its velocity samples by PointerEvent.Time when the
// platform reports one, so batched historical samples arriving microseconds
// apart do not read as a fast throw; samples of the host and window clocks
// never mix.
func TestDraggableUsesPointerEventTime(t *testing.T) {
	t.Run("batched historical samples", func(t *testing.T) {
		offset := NewSignal(Point{})
		var thrown Point
		clicks := 0
		tt := dragTester(offset, DraggableOptions{
			Axis: style.Horizontal, Bounds: &Rect{W: 300},
			Snap:      Nearest(Point{}, Point{X: 300}),
			OnDragEnd: func(v Point) { thrown = v },
		}, &clicks)
		const (
			startX = 25.0
			travel = 45.0 // 150 DIP/s -> Project(45, 150) ≈ 120 < 150, snaps back to 0
			steps  = 20
			baseMS = 1000.0
			durMS  = 300.0
		)
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: startX, Y: 25, Time: baseMS})
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: startX, Y: 25, Clicks: 1, Time: baseMS})
		for i := 1; i <= steps; i++ {
			tt.h.clock = tt.h.clock.Add(10 * time.Microsecond)
			x := startX + travel*float64(i)/steps
			tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: x, Y: 25, Time: baseMS + durMS*float64(i)/steps})
		}
		tt.h.clock = tt.h.clock.Add(10 * time.Microsecond)
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: startX + travel, Y: 25, Time: baseMS + durMS})
		if want := float32(travel / (durMS / 1000)); math.Abs(float64(thrown.X-want)) > 5 {
			t.Fatalf("velocity = %.1f DIP/s, want ~%.1f DIP/s", thrown.X, want)
		}
		if offset.Peek() != (Point{}) {
			t.Fatalf("slow drag snapped to %v, want {0 0}", offset.Peek())
		}
	})

	t.Run("paused before release on host clock", func(t *testing.T) {
		offset := NewSignal(Point{})
		var thrown Point
		clicks := 0
		tt := dragTester(offset, DraggableOptions{
			Axis:      style.Horizontal,
			OnDragEnd: func(v Point) { thrown = v },
		}, &clicks)
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: 25, Y: 25, Clicks: 1, Time: 1000})
		tt.h.clock = tt.h.clock.Add(16 * time.Millisecond)
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: 45, Y: 25, Time: 1016})
		tt.h.clock = tt.h.clock.Add(16 * time.Millisecond)
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: 65, Y: 25, Time: 1032})
		tt.h.clock = tt.h.clock.Add(time.Millisecond)
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: 65, Y: 25, Time: 1200})
		if thrown != (Point{}) {
			t.Fatalf("velocity after 168 ms pause = %v, want zero", thrown)
		}
	})

	t.Run("host and window clocks never mix", func(t *testing.T) {
		offset := NewSignal(Point{})
		var thrown Point
		clicks := 0
		tt := dragTester(offset, DraggableOptions{
			Axis:      style.Horizontal,
			OnDragEnd: func(v Point) { thrown = v },
		}, &clicks)
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: 25, Y: 25, Clicks: 1, Time: 1000})
		tt.h.clock = tt.h.clock.Add(16 * time.Millisecond)
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: 45, Y: 25, Time: 1016})
		tt.h.clock = tt.h.clock.Add(16 * time.Millisecond)
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: 65, Y: 25, Time: 1032})
		tt.h.clock = tt.h.clock.Add(16 * time.Millisecond)
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: 65, Y: 25, Time: 0})
		if thrown != (Point{}) {
			t.Fatalf("untimed release after host-timed moves = %v, want zero", thrown)
		}
	})
}
