package ui

import (
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

var tall = style.Of(style.Height(1000), style.NoShrink(true))

// scrollOf returns how far el scrolled down and what shows past its ends.
func scrollOf(tt *Tester, el Element) (y, over float32) {
	x := tt.e.x(el.id)
	return x.scroll.scrollY, x.scroll.overY
}

func withOverscroll(t *testing.T, k overscroll) {
	old := overscrollKind
	overscrollKind = k
	t.Cleanup(func() { overscrollKind = old })
}

// A finger pans what scrolls under it once it moves, and the press ends
// without a click; lifted as it moves, the content flings on and slows
// down to a stop.
func TestTouchPans(t *testing.T) {
	var sv Element
	clicks := 0
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(tall).OnClick(func() { clicks++ })
		})
	}, 200, 200)
	// A tap clicks.
	tt.FingerDown(Point{100, 150})
	tt.FingerUp(Point{100, 150})
	if y, _ := scrollOf(tt, sv); clicks != 1 || y != 0 {
		t.Fatalf("a tap: %d clicks, scrolled to %v", clicks, y)
	}
	// Moving less than the slop is still a press.
	tt.Advance(time.Second)
	tt.FingerDown(Point{100, 150})
	tt.FingerMove(Point{100, 146})
	if y, _ := scrollOf(tt, sv); y != 0 {
		t.Errorf("within the slop: scrolled to %v", y)
	}
	// Past it, the finger drags the content, which follows it from there.
	tt.FingerMove(Point{100, 140})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 100})
	if y, _ := scrollOf(tt, sv); y != 40 {
		t.Errorf("dragged 40 up: scrolled to %v", y)
	}
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 60})
	at, _ := scrollOf(tt, sv)
	if at != 80 {
		t.Errorf("after the pan: at %v", at)
	}
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(Point{100, 20})
	if clicks != 1 {
		t.Errorf("a pan clicked: %d clicks", clicks)
	}
	// It flings on, slower and slower, until it stops.
	tt.Advance(50 * time.Millisecond)
	if y, _ := scrollOf(tt, sv); y <= at {
		t.Errorf("no fling: at %v, was %v", y, at)
	}
	for range 400 {
		tt.Advance(16 * time.Millisecond)
	}
	if y, _ := scrollOf(tt, sv); tt.FingersMoving() || y <= at || y > 800 {
		t.Errorf("after the fling: at %v, moving %v", y, tt.FingersMoving())
	}
	// Idle: no frames asked for, and a frame paints nothing.
	if tt.FrameRequested() {
		t.Errorf("idle after the fling: a frame requested")
	}
	before := tt.Stats().Painted
	tt.Advance(time.Second)
	if n := tt.Stats().Painted - before; n != 0 {
		t.Errorf("idle after the fling: %d nodes painted", n)
	}
	// A finger stops a fling and taps nothing.
	tt.FingerDown(Point{100, 150})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 100})
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(Point{100, 40})
	tt.Advance(16 * time.Millisecond)
	tt.FingerDown(Point{100, 100})
	tt.FingerUp(Point{100, 100})
	stopped, _ := scrollOf(tt, sv)
	tt.Advance(time.Second)
	if y, _ := scrollOf(tt, sv); y != stopped || clicks != 1 {
		t.Errorf("a tap on a fling: moved from %v to %v, %d clicks", stopped, y, clicks)
	}
}

// A pan paints the container and what moves into view, and runs no
// binding and lays out nothing.
func TestTouchPanBudget(t *testing.T) {
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			for i := range 50 {
				Textf("row %d", i).Style(style.Height(40), style.NoShrink(true))
			}
		})
	}, 200, 200)
	tt.FingerDown(Point{100, 150})
	tt.FingerMove(Point{100, 130})
	before := tt.Stats()
	tt.FingerMove(Point{100, 90})
	s := tt.Stats()
	if y, _ := scrollOf(tt, sv); y != 40 {
		t.Fatalf("scrolled to %v", y)
	}
	if d := s.Bindings - before.Bindings; d != 0 {
		t.Errorf("a pan ran %d bindings", d)
	}
	if d := s.Measured - before.Measured + s.Arranged - before.Arranged; d != 0 {
		t.Errorf("a pan laid out %d nodes", d)
	}
	if d := s.Shaped - before.Shaped; d > 1 {
		t.Errorf("a pan shaped %d texts", d)
	}
	tt.FingerUp(Point{100, 90})
}

// The view lays out inside what covers the window's edges.
func TestInsets(t *testing.T) {
	var top Element
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			top = Box().Style(style.Height(20), style.NoShrink(true))
		})
	}, 200, 400)
	tt.SetInsets(30, 0, 50, 10)
	if r := top.Bounds(); r.Y != 30 || r.X != 10 || r.W != 190 {
		t.Errorf("under the insets: %+v", r)
	}
}

// A finger on what scrolls presses only once pressDelay passed without it
// moving: a pan that starts sooner presses nothing.
func TestTouchPressDelay(t *testing.T) {
	var b Element
	tt := NewTester(func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			b = Box().Style(tall).OnClick(func() {})
		})
	}, 200, 200)
	pressed := func() bool { return tt.e.n(b.id).state&statePressed != 0 }
	tt.FingerDown(Point{100, 100})
	if pressed() {
		t.Error("pressed before the delay")
	}
	tt.Advance(pressDelay + 20*time.Millisecond)
	if !pressed() {
		t.Error("not pressed after the delay")
	}
	tt.FingerUp(Point{100, 100})
	tt.Advance(time.Second)
	tt.FingerDown(Point{100, 150})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 120})
	tt.Advance(pressDelay * 2)
	if pressed() {
		t.Error("a pan pressed")
	}
	tt.FingerUp(Point{100, 100})
}

// A finger keeps to the way it first went, and to the container that
// scrolls that way: a list across inside a list down takes only what goes
// across.
func TestTouchLocksAxis(t *testing.T) {
	var outer, inner Element
	tt := NewTester(func() {
		outer = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			inner = Box().Style(style.Overflow(style.ScrollX), style.Height(100), style.NoShrink(true), style.Direction(style.Horizontal)).Children(func() {
				Box().Style(style.Width(1000), style.Height(100), style.NoShrink(true))
			})
			Box().Style(tall)
		})
	}, 200, 200)
	tt.FingerDown(Point{100, 50})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{70, 52}) // across
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{40, 90}) // then diagonally: it keeps going across
	if ix, oy := tt.e.x(inner.id).scroll.scrollX, tt.e.x(outer.id).scroll.scrollY; ix != 30 || oy != 0 {
		t.Errorf("across: inner %v, outer %v", ix, oy)
	}
	tt.FingerUp(Point{40, 90})
	tt.Advance(5 * time.Second)
	tt.FingerDown(Point{100, 150})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{102, 120}) // down the list, from outside the inner one
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{102, 100})
	if oy := tt.e.x(outer.id).scroll.scrollY; oy != 20 {
		t.Errorf("down: outer %v", oy)
	}
	tt.FingerUp(Point{102, 100})
}

// Past the end the content follows the finger less and less far, and
// springs back as it lifts.
func TestTouchOverscrolls(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	var sv, row Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			row = Box().Style(tall).OnClick(func() {})
		})
	}, 200, 200)
	tt.FingerDown(Point{100, 50})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{100, 60})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 110}) // 50 past the top
	y, over := scrollOf(tt, sv)
	if y != 0 {
		t.Fatalf("scrolled to %v", y)
	}
	if over >= 0 || over <= -50 {
		t.Fatalf("pulled 50 past the top: shows %v", over)
	}
	if r := row.Bounds(); r.Y != -over {
		t.Errorf("the content shows at %v, overscrolled %v", r.Y, over)
	}
	// What the finger pulls hits where it shows.
	if id := tt.e.hit(Point{100, 5}); id == row.id {
		t.Errorf("above the pulled content: hit the row")
	}
	pulled := over
	tt.Advance(200 * time.Millisecond) // a finger at rest throws nothing
	tt.FingerUp(Point{100, 110})
	tt.Advance(100 * time.Millisecond)
	if _, o := scrollOf(tt, sv); o <= pulled {
		t.Errorf("as it lifts, it should spring back: %v from %v", o, pulled)
	}
	for range 200 {
		tt.Advance(16 * time.Millisecond)
	}
	if _, o := scrollOf(tt, sv); o != 0 || tt.FingersMoving() {
		t.Errorf("after the spring, it shows at %v, moving %v", o, tt.FingersMoving())
	}
	// Without overscroll it stops at the end.
	overscrollKind = overscrollNone
	tt.FingerDown(Point{100, 50})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{100, 60})
	tt.FingerMove(Point{100, 110})
	if _, o := scrollOf(tt, sv); o != 0 {
		t.Errorf("without overscroll it shows at %v", o)
	}
	tt.FingerUp(Point{100, 110})
}

// A short inner view leaves the drag to its parent unless it can bounce.
func TestAlwaysBounce(t *testing.T) {
	for _, tc := range []struct {
		name         string
		kind         overscroll
		list, always bool
	}{
		{"default", overscrollBounce, false, false},
		{"scroll view", overscrollBounce, false, true},
		{"virtual list", overscrollStretch, true, true},
		{"no overscroll", overscrollNone, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withOverscroll(t, tc.kind)
			var child Element
			parent := NewScrollState()
			tt := NewTester(func() {
				ScrollView().TrackScroll(parent).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					if tc.list {
						child = List([]int{1}, func(i int) int { return i }, func(i int, _ ListRow) { Textf("item %d", i) }).Element
					} else {
						child = ScrollView().Children(func() { Box().Style(style.Height(50)) })
					}
					child.Style(style.Width(style.Fill), style.Height(160), style.NoShrink(true))
					if tc.always {
						child.AlwaysBounce()
					}
					Box().Style(tall)
				})
			}, 200, 200)
			defer tt.Close()
			tt.FingerDown(Point{100, 120})
			tt.FingerMove(Point{100, 100})
			tt.FingerMove(Point{100, 20})
			over := func() float32 {
				if o := tt.e.touch.(*fingers).overOf(child.id); o != nil {
					return o.over[1]
				}
				return 0
			}
			want := tc.always && tc.kind != overscrollNone
			if (over() > 0) != want || (parent.Y() > 0) == want {
				t.Errorf("child overscroll %v, parent scrolled %v, want child to bounce %v", over(), parent.Y(), want)
			}
			tt.FingerUp(Point{100, 20})
			tt.Advance(2 * time.Second)
			if got := over(); got != 0 {
				t.Errorf("after release, child still overscrolled by %v", got)
			}
			// Pulling past the top bounces in the opposite direction too,
			// while a downward drag at rest still yields to an enclosing sheet.
			if want {
				if tt.SurfaceScrollsAt(Point{100, 80}, 20) {
					t.Errorf("downward drag at top should yield to an enclosing sheet")
				}
				if !tt.SurfaceScrollsAt(Point{100, 80}, -20) {
					t.Errorf("upward drag should claim vertical drag to bounce")
				}
				tt.FingerDown(Point{100, 40})
				tt.FingerMove(Point{100, 60})
				tt.FingerMove(Point{100, 140})
				if got := over(); got >= 0 {
					t.Errorf("pulled past top: child overscroll %v, want < 0", got)
				}
				tt.FingerUp(Point{100, 140})
				tt.Advance(2 * time.Second)
				if got := over(); got != 0 {
					t.Errorf("after top release, child still overscrolled by %v", got)
				}
			}
		})
	}
}

type stubPlacer struct{}

func (stubPlacer) ContentSize() (float32, float32) { return 50, 50 }
func (stubPlacer) Place(w, h float32)              {}

// AlwaysBounce applies to horizontal scroll containers and ignores non-scroll
// Placer boxes without panicking.
func TestAlwaysBounceHorizontalAndPlacer(t *testing.T) {
	t.Run("horizontal", func(t *testing.T) {
		withOverscroll(t, overscrollBounce)
		var child Element
		parent := NewScrollState()
		tt := NewTester(func() {
			Box().TrackScroll(parent).Style(style.Overflow(style.ScrollX), style.Direction(style.Horizontal), style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				child = Box().Style(style.Overflow(style.ScrollX), style.Direction(style.Horizontal), style.Width(160), style.Height(style.Fill), style.NoShrink(true)).AlwaysBounce().Children(func() {
					Box().Style(style.Width(50), style.Height(style.Fill), style.NoShrink(true))
				})
				Box().Style(style.Width(1000), style.Height(style.Fill), style.NoShrink(true))
			})
		}, 200, 200)
		defer tt.Close()
		overX := func() float32 {
			if o := tt.e.touch.(*fingers).overOf(child.id); o != nil {
				return o.over[0]
			}
			return 0
		}
		tt.FingerDown(Point{120, 100})
		tt.FingerMove(Point{100, 100})
		tt.FingerMove(Point{20, 100})
		if overX() <= 0 || parent.X() != 0 {
			t.Errorf("horizontal bounce: child overX %v, parent X %v", overX(), parent.X())
		}
		tt.FingerUp(Point{20, 100})
		tt.Advance(2 * time.Second)
		if got := overX(); got != 0 {
			t.Errorf("after release, horizontal child still overscrolled by %v", got)
		}
	})
	t.Run("placer", func(t *testing.T) {
		withOverscroll(t, overscrollBounce)
		parent := NewScrollState()
		tt := NewTester(func() {
			ScrollView().TrackScroll(parent).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Box().Placer(stubPlacer{}).Style(style.Width(style.Fill), style.Height(160), style.NoShrink(true)).AlwaysBounce()
				Box().Style(tall)
			})
		}, 200, 200)
		defer tt.Close()
		tt.FingerDown(Point{100, 120})
		tt.FingerMove(Point{100, 100})
		tt.FingerMove(Point{100, 20})
		tt.FingerUp(Point{100, 20})
		if parent.Y() <= 0 {
			t.Errorf("non-scroll Placer with AlwaysBounce should leave drag to parent, parent Y=%v", parent.Y())
		}
	})
}

// A virtual list pans, flings and overscrolls as a scroll view does.
func TestTouchPansList(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	items := make([]int, 200)
	for i := range items {
		items[i] = i
	}
	var l Element
	tt := NewTester(func() {
		l = List(items, func(i int) int { return i }, func(i int, _ ListRow) {
			Textf("item %d", i)
		}).Element.Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 200, 200)
	off := func() float64 { o, _, _ := tt.e.x(l.id).scroll.virt.bar(); return o }
	// Past the top.
	tt.FingerDown(Point{100, 10})
	tt.FingerMove(Point{100, 20})
	tt.FingerMove(Point{100, 190})
	if o, over := off(), tt.e.x(l.id).scroll.overY; o != 0 || over >= 0 {
		t.Errorf("pulled past the top: at %v, over %v", o, over)
	}
	tt.FingerUp(Point{100, 190})
	for range 200 {
		tt.Advance(16 * time.Millisecond)
	}
	if over := tt.e.x(l.id).scroll.overY; over != 0 {
		t.Errorf("after the spring: over %v", over)
	}
	// Down, and on.
	tt.FingerDown(Point{100, 150})
	tt.FingerMove(Point{100, 140})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 100})
	if o := off(); o != 40 {
		t.Errorf("dragged 40 up: at %v", o)
	}
	tt.FingerUp(Point{100, 100})
	for range 400 {
		tt.Advance(16 * time.Millisecond)
	}
	if o := off(); o <= 40 || tt.FingersMoving() {
		t.Errorf("after the fling: at %v, moving %v", o, tt.FingersMoving())
	}
}

// A finger held still inside a disabled ancestor long-presses
// nothing: not inside it, and not through it to one around it.
func TestTouchLongPressDisabledAncestor(t *testing.T) {
	long := 0
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).OnLongPress(func() { long++ }).Children(func() {
			Box().Style(style.Width(200), style.Height(200)).Disabled(true).Children(func() {
				Box().Style(style.Width(100), style.Height(100)).OnLongPress(func() { long++ })
			})
		})
	}, 300, 300)
	tt.FingerDown(Point{50, 50})
	tt.Advance(time.Second)
	if long != 0 {
		t.Errorf("long presses inside a disabled ancestor: %d", long)
	}
	tt.FingerUp(Point{50, 50})
}

// A finger held still long-presses, which clicks nothing; moved first, it
// does not.
func TestTouchLongPress(t *testing.T) {
	long, clicks := 0, 0
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).OnClick(func() { clicks++ }).OnLongPress(func() { long++ })
	}, 200, 200)
	tt.FingerDown(Point{50, 50})
	tt.Advance(400 * time.Millisecond)
	if long != 0 {
		t.Fatal("too soon")
	}
	tt.Advance(200 * time.Millisecond)
	if long != 1 {
		t.Fatalf("long presses: %d", long)
	}
	tt.FingerUp(Point{50, 50})
	if clicks != 0 {
		t.Errorf("a long press clicked %d times", clicks)
	}
	// A tap clicks, and long-presses nothing.
	tt.Advance(time.Second)
	tt.FingerDown(Point{50, 50})
	tt.Advance(50 * time.Millisecond)
	tt.FingerUp(Point{50, 50})
	tt.Advance(time.Second)
	if long != 1 || clicks != 1 {
		t.Errorf("a tap: %d long, %d clicks", long, clicks)
	}
	// A finger that moves long-presses nothing.
	tt.FingerDown(Point{50, 50})
	tt.FingerMove(Point{50, 90})
	tt.Advance(time.Second)
	tt.FingerUp(Point{50, 90})
	if long != 1 {
		t.Errorf("a moving finger long-pressed: %d", long)
	}
}

// What follows the pointer across, as a slider, in a list takes what goes
// across, and leaves what goes down to the list.
func TestTouchDragAcrossInScroll(t *testing.T) {
	var sv Element
	var moves []float32
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(100), style.NoShrink(true)).OnPointer(func(ev PointerEvent) {
				if ev.Kind == PointerMove {
					moves = append(moves, ev.X)
				}
			})
			Box().Style(tall)
		})
	}, 200, 200)
	// Down: the list.
	tt.FingerDown(Point{100, 50})
	tt.FingerMove(Point{101, 30})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{101, 20})
	if y, _ := scrollOf(tt, sv); len(moves) != 0 || y != 10 {
		t.Errorf("down: moves %v, scrolled %v", moves, y)
	}
	tt.FingerUp(Point{101, 20})
	tt.Advance(5 * time.Second)
	tt.e.x(sv.id).scrollOf().scrollY = 0
	tt.e.mark(sv.id, dirtyPaint)
	tt.Frame()
	// Across: the row.
	tt.FingerDown(Point{100, 50})
	tt.FingerMove(Point{70, 51})
	tt.FingerMove(Point{40, 51})
	if y, _ := scrollOf(tt, sv); len(moves) == 0 || moves[len(moves)-1] != 40 || y != 0 {
		t.Errorf("across: moves %v, scrolled %v", moves, y)
	}
	tt.FingerUp(Point{40, 51})
}

// Pulling a container past its top by enough refreshes it.
func TestPullToRefresh(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	refreshing := NewSignal(false)
	fired := 0
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).PullToRefresh(refreshing, func() { fired++ }).Children(func() {
			Box().Style(style.Height(50), style.NoShrink(true))
		})
	}, 200, 200)
	tt.FingerDown(Point{100, 20})
	tt.FingerMove(Point{100, 30})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 60}) // not far enough
	tt.FingerUp(Point{100, 60})
	for range 100 {
		tt.Advance(16 * time.Millisecond)
	}
	if fired != 0 || refreshing.Peek() {
		t.Fatalf("a short pull fired %d times", fired)
	}
	tt.FingerDown(Point{100, 20})
	tt.FingerMove(Point{100, 30})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 190})
	tt.FingerUp(Point{100, 190})
	if fired != 1 || !refreshing.Peek() {
		t.Fatalf("a long pull: fired %d, refreshing %v", fired, refreshing.Peek())
	}
	// It rests with the indicator showing until the app is done.
	for range 100 {
		tt.Advance(16 * time.Millisecond)
	}
	if _, over := scrollOf(tt, sv); over != -refreshPull {
		t.Fatalf("while refreshing: over %v", over)
	}
	refreshing.Set(false)
	for range 100 {
		tt.Advance(16 * time.Millisecond)
	}
	if _, over := scrollOf(tt, sv); over != 0 || tt.FingersMoving() {
		t.Errorf("after refreshing: over %v, moving %v", over, tt.FingersMoving())
	}
}

// A finger the system takes away clicks nothing and throws nothing, and
// what it pulled springs back.
func TestTouchCancel(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	clicks := 0
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(tall).OnClick(func() { clicks++ })
		})
	}, 200, 200)
	tt.FingerDown(Point{100, 100})
	tt.Advance(pressDelay * 2)
	tt.FingerCancel()
	if clicks != 0 {
		t.Errorf("a canceled press clicked")
	}
	tt.FingerDown(Point{100, 50})
	tt.FingerMove(Point{100, 60})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 150})
	tt.FingerCancel()
	for range 200 {
		tt.Advance(16 * time.Millisecond)
	}
	if y, over := scrollOf(tt, sv); y != 0 || over != 0 || clicks != 0 {
		t.Errorf("after a canceled pull: at %v, over %v, %d clicks", y, over, clicks)
	}
}

// A finger lifting leaves nothing hovered.
func TestTouchLeavesNoHover(t *testing.T) {
	var b Element
	tt := NewTester(func() {
		b = Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Hover(style.Background(style.Palette.Accent))).OnClick(func() {})
	}, 200, 200)
	tt.FingerDown(Point{50, 50})
	tt.FingerUp(Point{50, 50})
	if tt.e.n(b.id).state&stateHover != 0 {
		t.Errorf("hovered after the finger lifted")
	}
}

// A finger that scrolls hovers nothing: not what it went down on, nor the
// rows that come there. It may have pressed nothing, quicker than the
// press delay or on what takes no press.
func TestScrollingFingerHoversNothing(t *testing.T) {
	for _, held := range []time.Duration{0, time.Second} {
		hovered := map[int]bool{}
		tt := NewTester(func() {
			ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				for i := range 40 {
					Box().Style(style.Height(60), style.NoShrink(true)).OnHover(func(on bool) {
						if on {
							hovered[i] = true
						} else {
							delete(hovered, i)
						}
					})
				}
			})
		}, 300, 600)
		tt.FingerDown(Point{150, 330})
		tt.Advance(held)
		if !hovered[5] {
			t.Fatalf("held for %v: hovers %v, not the row under the finger", held, hovered)
		}
		for y := float32(300); y >= 40; y -= 10 {
			tt.FingerMove(Point{150, y})
			tt.Frame()
			if len(hovered) > 0 {
				t.Fatalf("held for %v, then scrolled by %v: hovers %v", held, 330-y, hovered)
			}
		}
		tt.FingerUp(Point{150, 40})
	}
}

// Nor does a finger that goes back from the edge, where the app does so
// itself, without a Router moving the page.
func TestEdgeSwipeHoversNothing(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	hovered := false
	tt := NewTester(func() {
		Shortcut(0, KeyBack, func() {})
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(1000), style.NoShrink(true)).OnHover(func(on bool) { hovered = on })
		})
	}, 300, 600)
	tt.FingerDown(Point{5, 300})
	if !hovered {
		t.Fatal("a finger down hovers nothing")
	}
	tt.FingerMove(Point{60, 300})
	tt.Frame()
	if hovered {
		t.Error("swiping back, the page is hovered")
	}
}

// A finger near a small button, on nothing, takes it.
func TestTouchReach(t *testing.T) {
	clicks := 0
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(50)).Children(func() {
			Box().Style(style.Width(20), style.Height(20)).OnClick(func() { clicks++ })
		})
	}, 200, 200)
	tt.FingerDown(Point{45, 60})
	tt.FingerUp(Point{45, 60})
	if clicks != 1 {
		t.Errorf("a finger 5 DIPs off: %d clicks", clicks)
	}
	tt.FingerDown(Point{20, 20})
	tt.FingerUp(Point{20, 20})
	if clicks != 1 {
		t.Errorf("a finger far off: %d clicks", clicks)
	}
}

// iOS's swipe from the left edge goes back, as its status bar's tap
// scrolls to the top.
func TestTouchEdgeSwipeBack(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	r := NewRouter("/")
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			if rt.Match("/") {
				Text("home")
			} else {
				Text("next")
			}
		})
	}, 200, 200)
	r.Push("/next")
	tt.Frame()
	tt.FingerDown(Point{5, 100})
	tt.FingerMove(Point{20, 100})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{60, 100})
	tt.Advance(200 * time.Millisecond)
	tt.FingerUp(Point{60, 100})
	if r.Path() != "/next" {
		t.Errorf("a short, slow swipe went back to %v", r.Path())
	}
	tt.FingerDown(Point{5, 100})
	tt.FingerMove(Point{20, 100})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{150, 100})
	tt.FingerUp(Point{150, 100})
	if r.Path() != "/" {
		t.Errorf("a long swipe: at %v", r.Path())
	}
}

func TestScrollToTop(t *testing.T) {
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { Box().Style(tall) })
	}, 200, 200)
	tt.e.enableTouch()
	tt.Scroll(Point{100, 100}, 0, 500)
	if y, _ := scrollOf(tt, sv); y != 500 {
		t.Fatalf("scrolled to %v", y)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.SurfaceScrollToTop})
	for range 200 {
		tt.Advance(16 * time.Millisecond)
	}
	if y, _ := scrollOf(tt, sv); y != 0 {
		t.Errorf("after a tap on the status bar: at %v", y)
	}
}

// stripeApp is a scroll view of a red stripe 100 down its content, 10
// tall, over more.
func stripeApp(refreshing *Signal[bool]) (func(), *Element, *Element) {
	sv, stripe := new(Element), new(Element)
	return func() {
		*sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(100), style.NoShrink(true))
			*stripe = Box().Style(style.Height(10), style.NoShrink(true), style.Background(style.RGB(255, 0, 0)))
			Box().Style(style.Height(400), style.NoShrink(true))
		})
		if refreshing != nil {
			sv.PullToRefresh(refreshing, func() {})
		}
	}, sv, stripe
}

func red(c color.RGBA) bool { return c.R > 200 && c.G < 60 && c.B < 60 }

// On Android, content pulled past its end stretches where it is, from
// its other end, rather than moving: it lays out and takes the pointer
// where it was.
func TestTouchStretches(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	app, sv, stripe := stripeApp(nil)
	tt := NewTester(app, 200, 200)
	tt.FingerDown(Point{100, 50})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{100, 60})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 160})
	tt.Frame()
	o := tt.e.touch.(*fingers).overOf(sv.id)
	if o == nil || o.over[1] >= 0 {
		t.Fatalf("pulled past the top, it shows %+v", o)
	}
	if _, over := scrollOf(tt, *sv); over != 0 {
		t.Errorf("the content moved by %v", over)
	}
	if r := stripe.Bounds(); r.Y != 100 {
		t.Errorf("the stripe lays out at %v", r.Y)
	}
	sy := 1 - o.over[1]/200*stretchShare
	img := tt.Image()
	if top := 100 * sy; !red(img.RGBAAt(100, int(top+5))) || red(img.RGBAAt(100, int(top-3))) {
		t.Errorf("stretched by %v, the stripe does not start at %v", sy, top)
	}
	tt.FingerUp(Point{100, 160})
	for range 100 {
		tt.Advance(16 * time.Millisecond)
	}
	if !red(tt.Image().RGBAAt(100, 101)) {
		t.Error("back at rest, the stripe does not show at 100")
	}
}

// On Android, a pull to refresh's indicator comes down over the content,
// which does not move.
func TestPullToRefreshOverContent(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	refreshing := NewSignal(false)
	app, sv, _ := stripeApp(refreshing)
	tt := NewTester(app, 200, 200)
	tt.FingerDown(Point{100, 20})
	tt.FingerMove(Point{100, 30})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 190})
	tt.Frame()
	o := tt.e.touch.(*fingers).overOf(sv.id)
	if o == nil || -o.over[1] < swipeRefreshPull {
		t.Fatalf("pulled, it shows %+v", o)
	}
	img := tt.Image()
	if !red(img.RGBAAt(100, 105)) || !red(img.RGBAAt(5, 105)) {
		t.Error("the content moved as the finger pulled")
	}
	cy := int(swipeTop(-o.over[1]) + swipeDisc/2)
	if img.RGBAAt(100, cy) == img.RGBAAt(5, cy) {
		t.Errorf("no indicator at %v", cy)
	}
	tt.FingerUp(Point{100, 190})
	if !refreshing.Peek() {
		t.Error("the pull did not refresh")
	}
}

func BenchmarkNearestPressable(b *testing.B) {
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).Children(func() {
			Box().Style(style.Position(style.Absolute), style.Left(10), style.Top(10), style.Width(30), style.Height(30)).OnClick(func() {})
		})
	}, 200, 200)
	tt.FingerDown(Point{150, 150})
	tt.FingerUp(Point{150, 150})
	f := tt.e.touch.(*fingers)
	b.ReportAllocs()
	for b.Loop() {
		_, _ = f.nearestPressable(150, 150)
	}
}
