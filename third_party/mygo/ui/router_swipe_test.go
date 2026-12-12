package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// swipeTester shows r's pages, "/a" and the deeper "/a/b", in a phone's
// window 400 wide.
func swipeTester(r *Router) *Tester {
	return phoneTester(nil, func() {
		r.View(func(rt *Route) {
			Text("page " + rt.Path())
			Box().Style(fillStyle)
		})
	}, 400, 400)
}

// swipeFrom moves a finger from the left edge to x, and leaves it there.
func swipeFrom(tt *Tester, x float32) {
	tt.FingerDown(Point{10, 200})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{30, 200})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{x, 200})
}

// A finger from the left edge takes a Router's page back, the page before
// showing beneath it; let go short of half the way, slowly, the page slides
// back over it, and past half the way it goes back, sliding on from where
// the finger left it.
func TestRouterSwipeBack(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	r := NewRouter("/a")
	tt := swipeTester(r)
	r.Push("/a/b")
	tt.Advance(time.Second)
	if tt.HasExactText("page /a") {
		t.Fatalf("at rest, the page before shows: %q", tt.Texts())
	}
	swipeFrom(tt, 110)
	v := r.views[0]
	if v.peek == nil || v.peekX != 0.25 {
		t.Fatalf("following: %v, %v of the way", v.peek != nil, v.peekX)
	}
	if !tt.HasExactText("page /a") || shownX(tt, "page /a/b") != 100 || shownX(tt, "page /a") != -0.75*0.3*400 {
		t.Errorf("following: %q, the page at %v, the one before at %v", tt.Texts(), shownX(tt, "page /a/b"), shownX(tt, "page /a"))
	}
	// The page beneath takes no taps while the finger holds the other.
	if id := tt.e.hit(Point{300, 300}); id != 0 && tt.e.within(id, tt.find("page /a")) {
		t.Error("the page beneath takes the pointer")
	}
	before := tt.Stats()
	tt.FingerMove(Point{150, 200})
	if d := tt.Stats(); d.Measured != before.Measured || d.Bindings != before.Bindings {
		t.Errorf("following measured %d nodes and ran %d bindings", d.Measured-before.Measured, d.Bindings-before.Bindings)
	}
	tt.Advance(200 * time.Millisecond)
	tt.FingerUp(Point{150, 200})
	if r.Path() != "/a/b" {
		t.Fatalf("let go short of half the way: at %s", r.Path())
	}
	tt.Advance(100 * time.Millisecond)
	if x := shownX(tt, "page /a/b"); !(x > 0 && x < 140) {
		t.Errorf("giving up, the page slides back: at %v", x)
	}
	tt.Advance(time.Second)
	if v.peek != nil || tt.HasExactText("page /a") || shownX(tt, "page /a/b") != 0 {
		t.Fatalf("given up: %q, at %v", tt.Texts(), shownX(tt, "page /a/b"))
	}
	tt.Frame()
	if tt.Animating() || tt.FrameRequested() {
		t.Error("frames are asked for at rest")
	}
	// Past half the way: back, the page sliding on from there.
	swipeFrom(tt, 300)
	tt.Advance(200 * time.Millisecond)
	tt.FingerUp(Point{300, 200})
	if r.Path() != "/a" {
		t.Fatalf("past half the way: at %s", r.Path())
	}
	if x := shownX(tt, "page /a/b"); x < 290*0.7 {
		t.Errorf("going back, the page starts from where the finger left it: %v", x)
	}
	tt.Advance(time.Second)
	if tt.HasText("page /a/b") || shownX(tt, "page /a") != 0 || v.peek != nil {
		t.Errorf("gone back: %q, at %v", tt.Texts(), shownX(tt, "page /a"))
	}
}

// A quick swipe goes back however short.
func TestRouterSwipeThrown(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	r := NewRouter("/a")
	tt := swipeTester(r)
	r.Push("/a/b")
	tt.Advance(time.Second)
	tt.FingerDown(Point{10, 200})
	tt.FingerMove(Point{30, 200})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{80, 200})
	tt.FingerUp(Point{80, 200})
	if r.Path() != "/a" {
		t.Errorf("thrown: at %s", r.Path())
	}
}

// A finger the system takes away goes nowhere, however far it went.
func TestRouterSwipeCanceled(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	r := NewRouter("/a")
	tt := swipeTester(r)
	r.Push("/a/b")
	tt.Advance(time.Second)
	swipeFrom(tt, 350)
	tt.FingerCancel()
	tt.Advance(time.Second)
	if r.Path() != "/a/b" || r.views[0].peek != nil || tt.HasExactText("page /a") {
		t.Errorf("taken away: at %s, showing %q", r.Path(), tt.Texts())
	}
}

// Without a page to go back to, an edge swipe is any other finger; with
// one that doesn't slide (PageNone), it goes back as it lifts, showing
// nothing beneath.
func TestRouterSwipeNowhere(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	r := NewRouter("/a")
	tt := swipeTester(r)
	swipeFrom(tt, 300)
	if r.views[0].peek != nil {
		t.Error("swiping with nowhere to go")
	}
	tt.FingerUp(Point{300, 200})
	r.Transition = PageNone
	r.Push("/a/b")
	tt.Frame()
	swipeFrom(tt, 300)
	if r.views[0].peek != nil || tt.HasExactText("page /a") {
		t.Error("a page that does not slide follows the finger")
	}
	tt.FingerUp(Point{300, 200})
	if r.Path() != "/a" {
		t.Errorf("not sliding, the swipe still goes back: at %s", r.Path())
	}
}

// Right to left, the swipe comes from the right edge, and the page goes
// to the left.
func TestRouterSwipeRightToLeft(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	r := NewRouter("/a")
	tt := swipeTester(r)
	tt.SetDirection(RightToLeft)
	r.Push("/a/b")
	tt.Advance(time.Second)
	// From the left edge: nothing.
	swipeFrom(tt, 300)
	if r.views[0].peek != nil {
		t.Error("right to left, the left edge swipes back")
	}
	tt.FingerUp(Point{300, 200})
	tt.Advance(time.Second)
	tt.FingerDown(Point{395, 200})
	tt.FingerMove(Point{375, 200})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{295, 200})
	if v := r.views[0]; v.peek == nil || v.peekX != 0.25 || shownX(tt, "page /a/b") != -100 {
		t.Fatalf("from the right edge: following %v, at %v", v.peek != nil, shownX(tt, "page /a/b"))
	}
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 200})
	tt.Advance(200 * time.Millisecond)
	tt.FingerUp(Point{100, 200})
	if r.Path() != "/a" {
		t.Errorf("past half the way: at %s", r.Path())
	}
}

// In a layout, the page inside slides, the layout staying.
func TestRouterSwipeLayout(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	r := NewRouter("/settings/general")
	tt := phoneTester(nil, func() {
		r.View(func(rt *Route) {
			if rt.Match("/settings/{section...}") {
				Text("settings")
				rt.View(func(rt *Route) {
					Text("section " + rt.Path())
					Box().Style(fillStyle)
				})
			}
		})
	}, 400, 400)
	r.Push("/settings/general/more")
	tt.Advance(time.Second)
	swipeFrom(tt, 110)
	v := r.views[len(r.views)-1]
	if v.level != 1 || v.peek == nil || !tt.HasText("section /general") || shownX(tt, "settings") != 0 {
		t.Fatalf("in a layout: level %d following %v, %q", v.level, v.peek != nil, tt.Texts())
	}
	tt.Advance(200 * time.Millisecond)
	tt.FingerUp(Point{110, 200})
	tt.Advance(time.Second)
	if r.Path() != "/settings/general/more" || tt.HasExactText("section /general") {
		t.Errorf("given up: at %s, %q", r.Path(), tt.Texts())
	}
}

// Android's predictive back takes the page part of the way as it goes;
// the back key going back then slides it on from there, and cancelled it
// slides back.
func TestRouterPredictiveBack(t *testing.T) {
	r := NewRouter("/a")
	tt := swipeTester(r)
	r.Push("/a/b")
	tt.Advance(time.Second)
	gesture := func(phase string, progress float64) {
		tt.send(platform.SurfaceEvent{Kind: platform.SurfaceBackGesture, Text: phase, Scale: progress})
	}
	gesture("started", 0)
	gesture("progress", 0.5)
	v := r.views[0]
	if v.peek == nil || v.peekX != 0.5*predictiveReach || !tt.HasExactText("page /a") {
		t.Fatalf("following: %v, %v of the way", v.peek != nil, v.peekX)
	}
	gesture("cancelled", 0)
	tt.Advance(time.Second)
	if r.Path() != "/a/b" || v.peek != nil || tt.HasExactText("page /a") || shownX(tt, "page /a/b") != 0 {
		t.Fatalf("cancelled: at %s, %q", r.Path(), tt.Texts())
	}
	gesture("started", 0)
	gesture("progress", 1)
	at := shownX(tt, "page /a/b")
	// Letting go: Escape, which nothing takes, then Back.
	tt.Key(0, KeyEscape)
	tt.Key(0, KeyBack)
	if r.Path() != "/a" {
		t.Fatalf("committed: at %s", r.Path())
	}
	if x := shownX(tt, "page /a/b"); x < at {
		t.Errorf("going back, the page jumped back from %v to %v", at, x)
	}
	tt.Advance(time.Second)
	if tt.HasText("page /a/b") || shownX(tt, "page /a") != 0 || v.peek != nil {
		t.Errorf("gone back: %q", tt.Texts())
	}
}

// What is open takes the system's back first: the page stays.
func TestRouterPredictiveBackOpen(t *testing.T) {
	r := NewRouter("/a")
	open := NewSignal(false)
	tt := phoneTester(nil, func() {
		Show(open, func() { Shortcut(0, KeyEscape, func() { open.Set(false) }) })
		r.View(func(rt *Route) { Text("page " + rt.Path()) })
	}, 400, 400)
	r.Push("/a/b")
	tt.Advance(time.Second)
	open.Set(true)
	tt.Frame()
	tt.send(platform.SurfaceEvent{Kind: platform.SurfaceBackGesture, Text: "started"})
	if r.views[0].peek != nil {
		t.Error("the page follows the back gesture under what is open")
	}
}

// A Router inside a page goes back first, as its back key does.
func TestRouterSwipeInner(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	outer, inner := NewRouter("/one"), NewRouter("/x")
	tt := phoneTester(nil, func() {
		outer.View(func(rt *Route) {
			Text("outer " + rt.Path())
			inner.View(func(rt *Route) {
				Text("inner " + rt.Path())
				Box().Style(fillStyle)
			})
		})
	}, 400, 400)
	outer.Push("/one/two")
	inner.Push("/x/y")
	tt.Advance(time.Second)
	swipeFrom(tt, 110)
	if inner.views[0].peek == nil || outer.views[0].peek != nil {
		t.Errorf("the inner router doesn't take the swipe")
	}
	tt.FingerCancel()
}
