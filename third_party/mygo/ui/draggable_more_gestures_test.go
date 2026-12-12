package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// Pre-1.0's tests of Draggable (ui/draggable_test.go at 53e31139c), on
// what the 1.0 tests beside them do not check.

// dragCard returns the card of dragTester and where it shows.
func dragCard(t *testing.T, tt *Tester) Rect {
	t.Helper()
	r, ok := tt.Find("card")
	if !ok {
		t.Fatal("no card")
	}
	return r
}

// dragTrack returns the spring of id's offset going to rest, if any.
func dragTrack(tt *Tester, id nodeID) *track {
	m := tt.e.ext[id].motion
	if m == nil {
		return nil
	}
	return m.tracks[propDrag]
}

// A move of a few DIPs is no drag; past that, the card follows the
// pointer from where it was pressed, the view sees it, and once let go it
// rests there, however fast it went, without Snap.
func TestDraggableFollowsThePointer(t *testing.T) {
	offset := NewSignal(Point{})
	dragging := NewSignal(false)
	var seen Point
	clicks := 0
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(200)).Children(func() {
			Box().Label("card").Style(style.Width(50), style.Height(50)).
				OnClick(func() { clicks++ }).
				Draggable(offset, DraggableOptions{Dragging: dragging})
			Text("").Style(style.Dynamic(func() style.Attr { seen = offset.Get(); return style.Attr{} }))
		})
	}, 400, 200)
	tt.PressButton(Point{25, 25}, 0, 1)
	tt.MoveTo(Point{27, 26})
	if offset.Peek() != (Point{}) || dragging.Peek() {
		t.Fatalf("a move of a few DIPs dragged the card to %v (dragging %v)", offset.Peek(), dragging.Peek())
	}
	tt.MoveTo(Point{55, 35})
	if offset.Peek() != (Point{30, 10}) || !dragging.Peek() || seen != offset.Peek() {
		t.Fatalf("dragged by 30, 10: offset %v, dragging %v, the view saw %v", offset.Peek(), dragging.Peek(), seen)
	}
	if r := dragCard(t, tt); r.X != 30 || r.Y != 10 {
		t.Fatalf("dragged by 30, 10, the card shows at %v", r)
	}
	tt.ReleaseButton(Point{55, 35}, 0)
	if clicks != 0 || dragging.Peek() {
		t.Fatalf("let go: %d clicks, dragging %v", clicks, dragging.Peek())
	}
	tt.Advance(time.Second)
	if r := dragCard(t, tt); offset.Peek() != (Point{30, 10}) || r.X != 30 || tt.Animating() {
		t.Fatalf("at rest, the offset is %v, the card at %v", offset.Peek(), r)
	}
	tt.ClickAt(Point{55, 35})
	if clicks != 1 || offset.Peek() != (Point{30, 10}) {
		t.Fatalf("a click: %d clicks, offset %v", clicks, offset.Peek())
	}
}

// throwCard presses at p and moves the pointer by (dx, dy) in steps,
// one a frame (16 ms), without letting go.
func throwCard(tt *Tester, p Point, dx, dy float32, steps int) {
	tt.PressButton(p, 0, 1)
	for i := 1; i <= steps; i++ {
		k := float32(i) / float32(steps)
		tt.MoveTo(Point{p.X + dx*k, p.Y + dy*k})
	}
}

// Let go slowly, the card goes to the nearest snap point; thrown, to the
// one the throw reaches, its spring starting at the pointer's velocity;
// moves across its axis do nothing.
func TestDraggableThrowsToSnapPoints(t *testing.T) {
	offset := NewSignal(Point{})
	clicks := 0
	tt := dragTester(offset, DraggableOptions{
		Axis:   style.Horizontal,
		Bounds: &Rect{W: 200},
		Snap:   Nearest(Point{}, Point{X: 200}),
	}, &clicks)
	card := tt.find("card")
	throwCard(tt, Point{25, 25}, 60, 0, 6)
	tt.Advance(200 * time.Millisecond)
	tt.ReleaseButton(Point{85, 25}, 0)
	if offset.Peek() != (Point{}) {
		t.Fatalf("let go slowly at 60, it rests at %v", offset.Peek())
	}
	if !tt.Animating() {
		t.Fatal("let go at 60, it does not go back")
	}
	tt.Advance(2 * time.Second)
	if r := dragCard(t, tt); r.X != 0 || tt.Animating() {
		t.Fatalf("back at rest, the card shows at %v", r)
	}
	// 60 DIPs in 6 moves of 16 ms each: about 625 DIPs per second, which
	// carries it past 100.
	throwCard(tt, Point{25, 25}, 96, 0, 6)
	tt.ReleaseButton(Point{121, 25}, 0)
	if offset.Peek() != (Point{X: 200}) {
		t.Fatalf("thrown from 96, it rests at %v", offset.Peek())
	}
	tr := dragTrack(tt, card)
	if tr == nil {
		t.Fatal("thrown, it jumped to rest")
	}
	if v := tr.velocity[0]; v < 600 || v > 1100 {
		t.Fatalf("thrown at 1000, it goes at %v", v)
	}
	tt.Advance(2 * time.Second)
	throwCard(tt, Point{225, 25}, 0, 50, 5)
	tt.ReleaseButton(Point{225, 75}, 0)
	if r := dragCard(t, tt); offset.Peek() != (Point{X: 200}) || r.Y != 0 {
		t.Fatalf("dragged down, it rests at %v, shows at %v", offset.Peek(), r)
	}
}

// Past its bounds, the card goes less and less far, as far as its
// parent is; let go there, it goes back within them. Rigid bounds stop
// it, and an offset the app sets goes within them.
func TestDraggableBounds(t *testing.T) {
	offset := NewSignal(Point{})
	clicks := 0
	tt := dragTester(offset, DraggableOptions{Bounds: &Rect{W: 100, H: 50}}, &clicks)
	throwCard(tt, Point{25, 25}, 200, -40, 4)
	want := Point{Rubberband(200, 0, 100, 400), Rubberband(-40, 0, 50, 200)}
	closeTo(t, "x", offset.Peek().X, want.X)
	closeTo(t, "y", offset.Peek().Y, want.Y)
	tt.Advance(200 * time.Millisecond)
	tt.ReleaseButton(Point{225, -15}, 0)
	if offset.Peek() != (Point{100, 0}) {
		t.Fatalf("let go past its bounds, it rests at %v", offset.Peek())
	}
	tt.Advance(2 * time.Second)
	if r := dragCard(t, tt); r.X != 100 || r.Y != 0 {
		t.Fatalf("back within its bounds, it shows at %v", r)
	}

	offset = NewSignal(Point{})
	tt = dragTester(offset, DraggableOptions{Bounds: &Rect{W: 100, H: 50}, Rigid: true}, &clicks)
	throwCard(tt, Point{25, 25}, 200, 200, 4)
	if offset.Peek() != (Point{100, 50}) {
		t.Fatalf("dragged past rigid bounds, it is at %v", offset.Peek())
	}
	tt.ReleaseButton(Point{225, 225}, 0)
	tt.Advance(2 * time.Second)
	offset.Set(Point{-50, 20})
	tt.Frame()
	if offset.Peek() != (Point{0, 20}) {
		t.Fatalf("set to -50, 20, the offset is %v", offset.Peek())
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Fatalf("holding the offset within its bounds wrote in a binding: %v", w)
	}
	tt.Advance(2 * time.Second)
	if r := dragCard(t, tt); r.X != 0 || r.Y != 20 {
		t.Fatalf("set to -50, 20, it shows at %v", r)
	}
}

// A press catches the card where it shows on its way, and the pointer
// takes it on from there.
func TestDraggableCatchesItMoving(t *testing.T) {
	offset := NewSignal(Point{})
	clicks := 0
	tt := dragTester(offset, DraggableOptions{Animation: Animation{Duration: 160 * time.Millisecond, Ease: Linear}}, &clicks)
	offset.Set(Point{X: 200})
	tt.Frame()
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	at := dragCard(t, tt).X
	if at <= 0 || at >= 200 || !tt.Animating() {
		t.Fatalf("on its way, the card shows at %v", at)
	}
	tt.PressButton(Point{at + 25, 25}, 0, 1)
	if offset.Peek() != (Point{X: at}) || tt.Animating() {
		t.Fatalf("caught at %v, it rests at %v (moving %v)", at, offset.Peek(), tt.Animating())
	}
	tt.MoveTo(Point{at + 35, 25})
	if offset.Peek() != (Point{X: at + 10}) {
		t.Fatalf("caught at %v and dragged by 10, it is at %v", at, offset.Peek())
	}
	tt.Advance(200 * time.Millisecond)
	tt.ReleaseButton(Point{at + 35, 25}, 0)
	if clicks != 0 {
		t.Fatal("a drag clicked")
	}
	tt.Advance(time.Second)
	if r := dragCard(t, tt); r.X != at+10 {
		t.Fatalf("let go at %v, it shows at %v", at+10, r.X)
	}
}

// With no offset of the app's, the element keeps its own; while the
// desktop asks for less motion, it goes to rest at once.
func TestDraggableWithoutMotion(t *testing.T) {
	shown := NewSignal(Point{})
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(200)).Children(func() {
			Box().Label("card").Style(style.Width(40), style.Height(40)).
				Draggable(nil, DraggableOptions{Snap: Nearest(Point{}), Shown: shown})
		})
	}, 400, 200)
	throwCard(tt, Point{20, 20}, 50, 30, 5)
	if shown.Peek() != (Point{50, 30}) {
		t.Fatalf("dragged, it shows at %v", shown.Peek())
	}
	tt.SetReduceMotion(true)
	tt.ReleaseButton(Point{70, 50}, 0)
	if r := dragCard(t, tt); shown.Peek() != (Point{}) || r.X != 0 || tt.Animating() {
		t.Fatalf("let go without motion, it shows at %v (%v)", shown.Peek(), r)
	}
}

// In a parent twice as large, 40 DIPs of the window are 20 of the parent.
func TestDraggableInATransformedParent(t *testing.T) {
	offset := NewSignal(Point{})
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(60), style.Pose(style.Transform{Scale: 2, OriginX: style.Frac(0), OriginY: style.Frac(0)})).Children(func() {
			Box().Style(style.Width(20), style.Height(20)).Draggable(offset, DraggableOptions{})
		})
	}, 400, 200)
	throwCard(tt, Point{10, 10}, 40, 20, 4)
	if offset.Peek() != (Point{20, 10}) {
		t.Fatalf("dragged by 40, 20 in a parent twice as large, it is at %v", offset.Peek())
	}
}

// A card lifting as the pointer drags it (a Pose while Dragging) stays
// under the pointer: the offset moves it in its parent's axes, not its
// own.
func TestDraggableWithAPose(t *testing.T) {
	offset := NewSignal(Point{})
	dragging := NewSignal(false)
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(200)).Children(func() {
			Box().Label("card").Style(style.Dynamic(func() style.Attr {
				st := style.Of(style.Width(40), style.Height(40))
				if dragging.Get() {
					st = style.Of(st, style.Scale(2))
				}
				return st
			})).Draggable(offset, DraggableOptions{Dragging: dragging})
		})
	}, 400, 200)
	throwCard(tt, Point{20, 20}, 60, 30, 6)
	if offset.Peek() != (Point{60, 30}) {
		t.Fatalf("lifted and dragged by 60, 30, it is at %v", offset.Peek())
	}
	// Scaled twice around its center (20, 20), moved by 60, 30.
	if r := dragCard(t, tt); r.X != 40 || r.Y != 10 || r.W != 80 {
		t.Fatalf("lifted and dragged, it shows at %v", r)
	}
}

// A throw goes no faster than maxFling, along the direction it went.
func TestFlingVelocity(t *testing.T) {
	at := time.Unix(0, 0)
	d := &dragState{}
	d.sample(at, Point{})
	d.sample(at.Add(10*time.Millisecond), Point{3, 4})
	end := at.Add(10 * time.Millisecond)
	if v := d.velocity(end); v.X < 299 || v.X > 301 || v.Y < 399 || v.Y > 401 {
		t.Errorf("500 DIPs per second went at %v", v)
	}
	d = &dragState{}
	d.sample(at, Point{})
	d.sample(at.Add(10*time.Millisecond), Point{600, 800})
	v := d.velocity(end)
	closeTo(t, "x", v.X, 4800)
	closeTo(t, "y", v.Y, 6400)
}
