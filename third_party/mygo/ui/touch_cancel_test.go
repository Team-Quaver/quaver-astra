package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// Pre-1.0's tests of fingers the system takes away, and of what fingers
// leave behind (ui/touch_cancel_test.go at 53e31139c).

// tallScroller is a scroll view filling a window over content h tall.
func tallScroller(sv *Element, h float32) func() {
	return func() {
		*sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(h), style.NoShrink(true))
		})
	}
}

// A finger the system takes away throws nothing, however fast it went.
func TestTouchCancelThrowsNothing(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	var sv Element
	tt := NewTester(tallScroller(&sv, 5000), 200, 200)
	tt.FingerDown(Point{100, 150})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{100, 140})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 60})
	tt.Frame()
	at, _ := scrollOf(tt, sv)
	if at <= 0 {
		t.Fatalf("panning: at %v", at)
	}
	tt.FingerCancel()
	for range 30 {
		tt.Advance(16 * time.Millisecond)
	}
	if y, _ := scrollOf(tt, sv); y != at {
		t.Errorf("taken away at %v, it went on to %v", at, y)
	}
}

// Nor does it refresh, however far it pulled.
func TestTouchCancelRefreshesNothing(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	refreshing := NewSignal(false)
	refreshes := 0
	tt := NewTester(func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).PullToRefresh(refreshing, func() { refreshes++ }).Children(func() {
			Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 200, 200)
	tt.FingerDown(Point{100, 10})
	tt.Advance(time.Millisecond)
	for y := float32(30); y <= 190; y += 20 {
		tt.FingerMove(Point{100, y})
		tt.Frame()
		tt.Advance(16 * time.Millisecond)
	}
	tt.FingerCancel()
	for range 60 {
		tt.Advance(16 * time.Millisecond)
	}
	if refreshes != 0 || refreshing.Peek() {
		t.Errorf("refreshed %d times, refreshing %v", refreshes, refreshing.Peek())
	}
}

// Going back as the system's gesture ends leaves the page where it
// belongs.
func TestBackGestureCommits(t *testing.T) {
	r := NewRouter("/a")
	tt := swipeTester(r)
	r.Push("/a/b")
	tt.Advance(time.Second)
	gesture := func(phase string, progress float64) {
		tt.send(platform.SurfaceEvent{Kind: platform.SurfaceBackGesture, Text: phase, Scale: progress})
	}
	gesture("started", 0)
	gesture("progress", 0.5)
	tt.Frame()
	v := r.views[0]
	if v.peek == nil || v.peekX == 0 {
		t.Fatalf("following: %v, %v of the way", v.peek != nil, v.peekX)
	}
	r.Back()
	for range 60 {
		tt.Advance(16 * time.Millisecond)
	}
	if r.Path() != "/a" || v.peek != nil || tt.HasText("page /a/b") || shownX(tt, "page /a") != 0 {
		t.Errorf("gone back: at %s, peeking %v, showing %q", r.Path(), v.peek != nil, tt.Texts())
	}
}

// A tap while something springs back doesn't leave it stretched.
func TestTapCatchingBounceLetsItGo(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	var sv Element
	tt := NewTester(tallScroller(&sv, 1000), 200, 200)
	tt.FingerDown(Point{100, 50})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{100, 60})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 150})
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.FingerUp(Point{100, 150})
	tt.Advance(32 * time.Millisecond)
	if _, over := scrollOf(tt, sv); over >= 0 {
		t.Fatalf("springing back: over %v", over)
	}
	tt.FingerDown(Point{100, 100})
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(Point{100, 100})
	for range 200 {
		tt.Advance(16 * time.Millisecond)
	}
	if y, over := scrollOf(tt, sv); y != 0 || over != 0 || tt.FingersMoving() {
		t.Errorf("after the tap: at %v, over %v, moving %v", y, over, tt.FingersMoving())
	}
}

// Something else in the place of what pulled to refresh doesn't refresh
// it, as two tabs at the same place of the tree.
func TestPullToRefreshGoesWithIt(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	refreshing := NewSignal(false)
	pulls := NewSignal(true)
	fired := 0
	tt := NewTester(func() {
		content := func() { Box().Style(style.Height(50), style.NoShrink(true)) }
		Show(pulls, func() {
			ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).PullToRefresh(refreshing, func() { fired++ }).Children(content)
		}, func() {
			ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(content)
		})
	}, 200, 200)
	pulls.Set(false)
	tt.Frame()
	tt.FingerDown(Point{100, 20})
	tt.Advance(time.Millisecond)
	for y := float32(40); y <= 190; y += 15 {
		tt.FingerMove(Point{100, y})
		tt.Advance(16 * time.Millisecond)
	}
	tt.Advance(200 * time.Millisecond)
	tt.FingerUp(Point{100, 190})
	tt.Frame()
	if fired != 0 || refreshing.Peek() {
		t.Errorf("a pull on what took its place refreshed it: fired %d, refreshing %v", fired, refreshing.Peek())
	}
}

// Scroll bars don't stay for a finger's hover, however it ended: a lift
// with no word of leaving, or the system taking it. Only a pointer shows
// them by being there, as a mouse on a tablet.
func TestFingerShowsNoHoverBars(t *testing.T) {
	var sv Element
	tt := phoneTester(nil, tallScroller(&sv, 1000), 200, 200)
	shown := func() bool { return tt.e.barsShown(sv.id, tt.e.ext[sv.id]) }
	press := func(x, y float32) {
		tt.send(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(x), Y: float64(y), Touch: true})
		tt.send(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(x), Y: float64(y), Clicks: 1, Touch: true})
	}
	press(100, 100)
	tt.send(platform.SurfaceEvent{Kind: platform.PointerUp, X: 100, Y: 100, Clicks: 1, Touch: true}) // no leave
	tt.Frame()
	if shown() {
		t.Error("after a lift, the bars stay")
	}
	press(100, 100)
	tt.send(platform.SurfaceEvent{Kind: platform.PointerUp, X: -1e6, Y: -1e6, Touch: true, Canceled: true})
	tt.Frame()
	if shown() {
		t.Error("after a finger taken away, the bars stay")
	}
	// A mouse over it, as on a tablet, shows them, and they paint.
	tt.MoveTo(Point{100, 100})
	if !shown() {
		t.Fatal("a pointer over it shows no bars")
	}
	g := tt.e.barGeometry(sv.id, tt.e.absRect(sv.id))
	if !g.vertical {
		t.Fatal("no vertical bar to show")
	}
	c := g.v.Center()
	if got := tt.Image().RGBAAt(int(c.X), int(c.Y)); got == tt.Image().RGBAAt(int(c.X)-30, int(c.Y)) {
		t.Errorf("the thumb at %v paints as the content beside it, %v", c, got)
	}
}

// Nor does it long-press, however long the finger was down: a browser
// takes it, as a system gesture, before the long press is due.
func TestTouchCancelLongPressesNothing(t *testing.T) {
	long, clicks := 0, 0
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).OnClick(func() { clicks++ }).OnLongPress(func() { long++ })
	}, 200, 200)
	tt.FingerDown(Point{50, 50})
	tt.Advance(100 * time.Millisecond)
	tt.FingerCancel()
	tt.Advance(time.Second)
	if long != 0 || clicks != 0 {
		t.Errorf("taken away: %d long presses, %d clicks", long, clicks)
	}
}

// FingerDown, FingerUp and FingerCancel deliver their paired pointer events
// before one frame, as a touch screen does, with no frame drawn between
// PointerUp or PointerCancel and PointerLeave.
func TestFingerBatchDrawsOneFrame(t *testing.T) {
	clicks, frames := 0, 0
	var pointerIn, hovered []bool
	tt := NewTester(func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Label("origo").
				Style(style.Height(600), style.NoShrink(true), style.Hover(style.Background(style.Palette.Accent))).
				OnClick(func() { clicks++ })
		})
	}, 200, 200)
	tt.e.afterFrame(func() {
		frames++
		pointerIn = append(pointerIn, tt.e.pointerIn)
		hovered = append(hovered, tt.e.hovered != 0)
	})
	before := tt.now
	tt.FingerDown(Point{50, 50})
	if frames != 1 || tt.now.Sub(before) != refresh {
		t.Fatalf("FingerDown ran %d frames over %v, want 1 (%v)", frames, tt.now.Sub(before), refresh)
	}
	frames, pointerIn, hovered, before = 0, nil, nil, tt.now
	tt.FingerUp(Point{50, 50})
	if clicks != 1 || frames != 1 || tt.now.Sub(before) != refresh || pointerIn[0] || hovered[0] {
		t.Fatalf("FingerUp: clicks=%d frames=%d elapsed=%v pointerIn=%v hovered=%v", clicks, frames, tt.now.Sub(before), pointerIn, hovered)
	}
	tt.FingerDown(Point{50, 50})
	frames, pointerIn, hovered, before = 0, nil, nil, tt.now
	tt.FingerCancel()
	if frames != 1 || tt.now.Sub(before) != refresh || pointerIn[0] || hovered[0] {
		t.Fatalf("FingerCancel: frames=%d elapsed=%v pointerIn=%v hovered=%v", frames, tt.now.Sub(before), pointerIn, hovered)
	}
}
