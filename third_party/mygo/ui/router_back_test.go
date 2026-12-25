package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// Android's back reaches a Router in a window, whose Escape nothing
// took and closed nothing (surface.Conn.Escape): #3187.
func TestAndroidsBackGoesBackInAWindow(t *testing.T) {
	r := NewRouter("/")
	tt := NewTester(func() { r.View(func(route *Route) { Text(route.Path()) }) }, 400, 600)
	defer tt.Close()
	tt.e.escape = func() bool { return false } // a window that is no flyout or panel
	tt.FingerDown(Point{10, 10})               // a touch screen's window
	tt.FingerUp(Point{10, 10})
	r.Push("/a")
	tt.Frame()
	// Android's back, as surface.back hands it to the content.
	escapeTaken := tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.KeyEscape})
	tt.e.event(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: platform.KeyEscape})
	if !escapeTaken {
		tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.KeyBack})
		tt.e.event(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: platform.KeyBack})
	}
	tt.Frame()
	if got := r.Path(); got != "/" {
		t.Fatalf("Android's back left the router at %q (Escape taken: %v), want /", got, escapeTaken)
	}
}

// After a DynamicOn runs again, the keys of the Router it shows belong
// to the DynamicOn's group, not to the group the run was built in aside,
// whose id the element made next gets: #3186.
func TestTheBackOfARouterMadeInADynamicOnThatRanAgain(t *testing.T) {
	r := NewRouter("/")
	screen := NewSignal(0)
	more := NewSignal(false)
	tt := NewTester(func() {
		DynamicOn(screen.Get, func(s int) {
			if s == 0 {
				Text("before")
				return
			}
			r.View(func(route *Route) {
				if route.Path() == "/" {
					Column().Children(func() {
						Text("root")
						Show(more.Get, func() { Text("more") })
					})
					return
				}
				Text(route.Path())
			})
		})
	}, 400, 600)
	defer tt.Close()
	tt.Frame()
	screen.Set(1)
	tt.Frame()
	more.Set(true)
	tt.Frame()
	r.Push("/a")
	tt.Frame()
	tt.Key(0, KeyBack)
	tt.Frame()
	if got := r.Path(); got != "/" {
		t.Fatalf("KeyBack from /a left the router at %q, want /", got)
	}
}

// A layer made directly in a later run of a DynamicOn is opened from the
// DynamicOn's group, which stays, as in its first run.
func TestALayerMadeInADynamicOnThatRanAgain(t *testing.T) {
	screen := NewSignal(0)
	tt := NewTester(func() {
		DynamicOn(screen.Get, func(s int) {
			Text("screen")
			Overlay(func() { Text("overlay") })
		})
	}, 400, 600)
	defer tt.Close()
	screen.Set(1)
	tt.Frame()
	if len(tt.e.layers) != 1 {
		t.Fatalf("%d layers, want 1", len(tt.e.layers))
	}
	if l := tt.e.layers[0]; !tt.e.alive(l.from, l.fromGen) {
		t.Errorf("the overlay is from node %d, which went", l.from)
	}
}

// TestRouterArrowKeysDirection checks that Alt and the arrow pointing
// back go back, also once the app's language turned the window under the
// router: Left, or Right right to left.
func TestRouterArrowKeysDirection(t *testing.T) {
	if platform.MacKeys {
		t.Skip("Macs have Cmd+[ and Cmd+], whatever the direction")
	}
	r := NewRouter("/")
	tt := NewTester(func() { r.View(func(route *Route) { Text(route.Path()) }) }, 200, 200)
	defer tt.Close()
	r.Push("/a")
	tt.Frame()
	for _, dir := range []Direction{LeftToRight, RightToLeft, LeftToRight} {
		tt.SetDirection(dir)
		back, forward := KeyLeft, KeyRight
		if dir == RightToLeft {
			back, forward = forward, back
		}
		tt.Key(Alt, back)
		if got := r.Path(); got != "/" {
			t.Fatalf("direction %v: Alt and the arrow pointing back lead to %q, want /", dir, got)
		}
		tt.Key(Alt, forward)
		if got := r.Path(); got != "/a" {
			t.Fatalf("direction %v: Alt and the arrow pointing forward lead to %q, want /a", dir, got)
		}
	}
}
