package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// The system's thresholds of touch gestures, as Android's
// ViewConfiguration tells them, stand for MyGo's own: the touch slop, the
// long press's timeout the user sets, and the slowest fling.
func TestTouchSystemThresholds(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	var sv Element
	held := 0
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(5000), style.NoShrink(true)).OnLongPress(func() { held++ })
		})
	}, 200, 400)
	tt.e.enableTouch()
	tt.e.touchCfg = platform.TouchConfig{Slop: 20, LongPress: 1000, MinFling: 2000}
	tt.Frame()

	// 12 DIPs: within the system's slop, though past MyGo's.
	tt.FingerDown(Point{100, 200})
	tt.FingerMove(Point{100, 188})
	if y, _ := scrollOf(tt, sv); y != 0 {
		t.Errorf("12 DIPs within a 20 DIP slop scrolled to %v", y)
	}
	tt.FingerUp(Point{100, 188})
	tt.Advance(time.Second)

	// Held 600 ms of the user's 1000: no long press yet.
	tt.FingerDown(Point{100, 200})
	tt.Advance(600 * time.Millisecond)
	if held != 0 {
		t.Errorf("a long press after 600 ms of a 1000 ms timeout")
	}
	tt.Advance(500 * time.Millisecond)
	if held != 1 {
		t.Errorf("no long press after 1100 ms of a 1000 ms timeout")
	}
	tt.FingerUp(Point{100, 200})
	tt.Advance(time.Second)

	// A lift at about 1000 DIPs a second, slower than the system's
	// slowest fling, flings not.
	tt.FingerDown(Point{100, 300})
	for i := 1; i <= 5; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{100, 300 - float32(i)*25})
	}
	tt.FingerUp(Point{100, 175})
	if tt.e.touch.(*fingers).fl.on {
		t.Errorf("flung slower than the minimum fling speed")
	}
}

// What drags across over a list, as a pager's pages, takes a finger only
// past the paging slop and going twice as far across as down, as
// ViewPager: a slightly diagonal swipe scrolls the list.
func TestTouchPagerTakesFingerAtTwoToOne(t *testing.T) {
	for _, c := range []struct {
		name   string
		dx, dy float32
		drags  bool
	}{
		{"diagonal", 30, 20, false},
		{"across", 40, 10, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			var sv Element
			canceled := false
			tt := NewTester(func() {
				sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					Box().Style(style.Height(5000), style.NoShrink(true), style.Width(style.Fill)).
						DragAxis(style.Horizontal).OnPointer(func(ev PointerEvent) {
						if ev.Kind == PointerCancel {
							canceled = true
						}
					})
				})
			}, 200, 400)
			tt.e.enableTouch()
			tt.Frame()
			tt.FingerDown(Point{100, 200})
			const n = 4
			for i := 1; i <= n; i++ {
				tt.Advance(16 * time.Millisecond)
				tt.FingerMove(Point{100 + c.dx*float32(i)/n, 200 - c.dy*float32(i)/n})
			}
			// The list taking the finger ends the press of what drags.
			y, _ := scrollOf(tt, sv)
			if drags := !canceled && y == 0; drags != c.drags {
				t.Errorf("drags %v, want %v: scrolled to %v", drags, c.drags, y)
			}
			tt.FingerUp(Point{100 + c.dx, 200 - c.dy})
		})
	}
}

// The system's fastest fling caps an Android fling: a fast swipe goes as
// far as the spline of that speed.
func TestTouchSystemMaxFling(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	var sv Element
	tt := NewTester(tallScroller(&sv, 1e5), 200, 2000)
	tt.e.enableTouch()
	tt.e.touchCfg = platform.TouchConfig{MaxFling: 300}
	tt.SetScale(2.75)
	at := swipe(tt, sv, 80, 20)
	for range 1000 {
		tt.Advance(16 * time.Millisecond)
	}
	end, _ := scrollOf(tt, sv)
	if want := androidSpline(300, 2.75).distance; abs32(end-at-want) > 0.01 {
		t.Errorf("a fast swipe flung %v, want the 300 DIPs a second spline's %v", end-at, want)
	}
}
