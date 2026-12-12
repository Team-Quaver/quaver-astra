package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

func transitionTester(r *Router) *Tester {
	var match *Transition
	if r.Transition == PageMatch {
		match = &Transition{Match: "photo"}
	}
	return NewTester(func() {
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/notes"):
				Text("All notes")
				Box().Label("thumb").Style(style.Width(40), style.Height(40), Animate(match))
			case rt.Match("/notes/{id}"):
				Text("Note " + rt.Param("id"))
				Box().Label("photo").Style(style.Width(200), style.Height(200), Animate(match))
			case rt.Match("/settings"):
				Text("Settings")
			}
		})
	}, 400, 300)
}

// shownX is where the element labeled s shows, after poses.
func shownX(tt *Tester, s string) float32 { return tt.e.shownBox(tt.find(s)).X }

// TestRouterSlides slides a page in going deeper and out going back, the
// page under it moving less, then shows only the page: nothing is laid out
// while they slide, and no frame is asked for once they rest.
func TestRouterSlides(t *testing.T) {
	r := NewRouter("/notes")
	tt := transitionTester(r)
	r.Push("/notes/1")
	tt.Frame()
	if !tt.HasText("All notes") || !tt.HasText("Note 1") {
		t.Fatalf("as it slides, both pages show: %q", tt.Texts())
	}
	x0 := shownX(tt, "Note 1")
	before := tt.Stats()
	tt.Advance(100 * time.Millisecond)
	x1 := shownX(tt, "Note 1")
	if !(x0 > x1 && x1 > 0) || shownX(tt, "All notes") >= 0 {
		t.Errorf("the page comes from the right (%v, then %v), the one under goes left (%v)", x0, x1, shownX(tt, "All notes"))
	}
	if d := tt.Stats(); d.Measured != before.Measured || d.Bindings != before.Bindings {
		t.Errorf("sliding measured %d nodes and ran %d bindings", d.Measured-before.Measured, d.Bindings-before.Bindings)
	}
	// The page going away takes neither the pointer nor the keyboard.
	if tt.e.hit(Point{10, 10}) != 0 && tt.e.within(tt.e.hit(Point{10, 10}), tt.find("All notes")) {
		t.Error("the page going away takes the pointer")
	}
	tt.Advance(slideTime)
	if tt.HasText("All notes") || shownX(tt, "Note 1") != 0 {
		t.Fatalf("at rest: %q, the page at %v", tt.Texts(), shownX(tt, "Note 1"))
	}
	tt.Frame()
	if tt.Animating() || tt.FrameRequested() {
		t.Error("frames are asked for at rest")
	}
	// Back: the page goes out to the right, over the one before.
	r.Back()
	tt.Advance(100 * time.Millisecond)
	if !tt.HasText("Note 1") || shownX(tt, "Note 1") <= 0 || shownX(tt, "All notes") >= 0 {
		t.Errorf("going back: %q, at %v and %v", tt.Texts(), shownX(tt, "Note 1"), shownX(tt, "All notes"))
	}
	tt.Advance(slideTime)
	if tt.HasText("Note 1") || shownX(tt, "All notes") != 0 {
		t.Errorf("back at rest: %q", tt.Texts())
	}
}

// TestRouterFades fades pages across in, the other gone at once, and all
// pages where the desktop asks for less motion; PageNone shows them at once.
func TestRouterFades(t *testing.T) {
	r := NewRouter("/notes")
	tt := transitionTester(r)
	r.Push("/settings")
	tt.Frame()
	if tt.HasText("All notes") || !tt.HasText("Settings") {
		t.Fatalf("across: %q", tt.Texts())
	}
	page := tt.e.n(tt.find("Settings")).parent // the page, in its frame
	frame := tt.e.n(page).parent
	if o, ok := tt.e.ext[frame].motion.style.Opacity.Value(); o >= 1 || !ok {
		t.Errorf("the page does not fade in: %v", o)
	}
	tt.Advance(fadeTime)
	tt.Frame()
	if tt.Animating() {
		t.Error("still fading")
	}

	tt.SetReduceMotion(true)
	r.Push("/notes/2")
	tt.Frame()
	if tt.HasText("Settings") || shownX(tt, "Note 2") != 0 {
		t.Errorf("with less motion, the page fades in place: %q at %v", tt.Texts(), shownX(tt, "Note 2"))
	}
	tt.Advance(time.Second)

	r.Transition = PageNone
	r.Back()
	tt.Frame()
	if tt.Animating() || !slices.Equal(tt.Texts(), []string{"Settings"}) {
		t.Errorf("PageNone: %q, animating %v", tt.Texts(), tt.Animating())
	}
}

// TestRouterTransitionStopsMidFlight settles a slide when its transition is
// turned off, animations are disabled, or the desktop asks for less motion.
// A fade is not motion and keeps going.
func TestRouterTransitionStopsMidFlight(t *testing.T) {
	for _, mode := range []string{"none", "disabled", "reduced motion"} {
		t.Run(mode, func(t *testing.T) {
			r := NewRouter("/notes")
			var c *Context
			tt := NewTester(func() {
				c = Current()
				r.View(func(rt *Route) {
					switch {
					case rt.Match("/notes"):
						Text("All notes")
					case rt.Match("/notes/{id}"):
						Text("Note " + rt.Param("id"))
					}
				})
			}, 400, 300)
			r.Push("/notes/1")
			tt.Frame()
			tt.Advance(50 * time.Millisecond)
			if !tt.HasText("All notes") || !tt.HasText("Note 1") || !tt.Animating() {
				t.Fatalf("transition did not start: %q, animating %v", tt.Texts(), tt.Animating())
			}
			switch mode {
			case "none":
				r.Transition = PageNone
			case "disabled":
				tt.e.handle(func() { c.DisableAnimations() })
			default:
				tt.SetReduceMotion(true)
			}
			tt.Frame()
			if tt.HasText("All notes") || shownX(tt, "Note 1") != 0 || tt.Animating() || tt.FrameRequested() {
				t.Errorf("transition did not settle: %q, page at %v, animating %v, frame requested %v", tt.Texts(), shownX(tt, "Note 1"), tt.Animating(), tt.FrameRequested())
			}
		})
	}

	for _, mode := range []string{"none", "disabled"} {
		t.Run(mode+" fade", func(t *testing.T) {
			r := NewRouter("/notes")
			var c *Context
			tt := NewTester(func() {
				c = Current()
				r.View(func(rt *Route) {
					switch {
					case rt.Match("/notes"):
						Text("All notes")
					case rt.Match("/settings"):
						Text("Settings")
					}
				})
			}, 400, 300)
			r.Push("/settings")
			tt.Frame()
			tt.Advance(50 * time.Millisecond)
			if !tt.Animating() {
				t.Fatal("fade did not start")
			}
			if mode == "none" {
				r.Transition = PageNone
			} else {
				tt.e.handle(func() { c.DisableAnimations() })
			}
			tt.Frame()
			if tt.HasText("All notes") || !tt.HasText("Settings") || tt.Animating() || tt.FrameRequested() {
				t.Errorf("fade did not settle: %q, animating %v, frame requested %v", tt.Texts(), tt.Animating(), tt.FrameRequested())
			}
		})
	}

	t.Run("reduced motion fade", func(t *testing.T) {
		r := NewRouter("/notes")
		tt := NewTester(func() {
			r.View(func(rt *Route) {
				switch {
				case rt.Match("/notes"):
					Text("All notes")
				case rt.Match("/settings"):
					Text("Settings")
				}
			})
		}, 400, 300)
		r.Push("/settings")
		tt.Frame()
		tt.Advance(50 * time.Millisecond)
		tt.SetReduceMotion(true)
		tt.Frame()
		if tt.HasText("All notes") || !tt.HasText("Settings") || !tt.Animating() || !tt.FrameRequested() {
			t.Errorf("reduced motion stopped the fade: %q, animating %v, frame requested %v", tt.Texts(), tt.Animating(), tt.FrameRequested())
		}
	})
}

// TestRouterMatch fades the pages into each other, the element of a Match
// growing from its place in the page going away.
func TestRouterMatch(t *testing.T) {
	r := NewRouter("/notes")
	r.Transition = PageMatch
	tt := transitionTester(r)
	r.Push("/notes/3")
	tt.Frame()
	if !tt.HasText("All notes") || !tt.HasText("Note 3") {
		t.Fatalf("both pages show as they fade: %q", tt.Texts())
	}
	tt.Advance(50 * time.Millisecond)
	if b := tt.e.shownRect(tt.find("photo")); b.W >= 200 || b.W <= 40 {
		t.Errorf("the photo grows from the thumbnail: %v", b)
	}
	tt.Advance(2 * time.Second) // the photo's own transition, a spring
	if tt.HasText("All notes") || tt.e.shownRect(tt.find("photo")).W != 200 || tt.Animating() {
		t.Errorf("at rest: %q, %v, animating %v", tt.Texts(), tt.e.shownRect(tt.find("photo")), tt.Animating())
	}
}

// TestRouterAnnouncesTitle reads a page's title out as it shows while the
// focus stays outside the router, as on a sidebar's button; with the
// focus going into the page, the page says itself.
func TestRouterAnnouncesTitle(t *testing.T) {
	r := NewRouter("/")
	tt := NewTester(func() {
		Row().Children(func() {
			Button("Open settings").OnClick(func() { r.Push("/settings") })
			r.View(func(rt *Route) {
				switch {
				case rt.Match("/"):
					rt.Title("Home")
					Link("Profile", "/profile")
				case rt.Match("/settings"):
					rt.Title("Settings")
					Text("Reset")
				case rt.Match("/profile"):
					rt.Title("Profile")
				}
			})
		})
	}, 400, 300)
	if a := tt.Access().Announcements; len(a) != 0 {
		t.Errorf("the first page is announced: %q", a)
	}
	tt.Key(0, KeyTab) // to the button
	tt.Key(0, KeyEnter)
	if a := tt.Access().Announcements; !slices.Equal(a, []string{"Settings"}) {
		t.Errorf("announced %q", a)
	}
	tt.Frame()
	if a := tt.Access().Announcements; len(a) != 0 {
		t.Errorf("announced again: %q", a)
	}
	r.Back()
	tt.Advance(time.Second)
	tt.Click("Profile")
	if a := tt.Access().Announcements; len(a) != 0 {
		t.Errorf("the focus went into the page, which was announced: %q", a)
	}
}
