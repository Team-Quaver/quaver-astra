package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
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

func TestRouterExitWithoutKeepAlive(t *testing.T) {
	r := NewRouter("/notes")
	var page Element
	dropped := 0
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			if rt.Match("/notes") {
				rt.KeepAlive(false)
				page = rt.Page()
				OnCleanup(func() { dropped++ })
				OnCleanup(Current().After(time.Hour, func() { t.Error("timer outlived the page") }))
			}
			Text(rt.Path())
		})
	}, 400, 300)
	defer tt.Close()
	r.Push("/notes/1")
	tt.Advance(slideTime / 2)
	if dropped != 0 || !tt.HasExactText("/notes") || !tt.HasExactText("/notes/1") {
		t.Fatalf("during the slide: %q, %d cleanups", tt.Texts(), dropped)
	}
	tt.Advance(slideTime / 2)
	if dropped != 1 || page.Valid() || tt.Timers() != 0 {
		t.Fatalf("after the slide: %d cleanups, mounted %v, %d timers", dropped, page.Valid(), tt.Timers())
	}

	// Going back before the next slide ends makes a fresh page.
	r.Back()
	tt.Advance(slideTime)
	old := page
	r.Forward()
	tt.Frame()
	r.Back()
	tt.Advance(slideTime)
	if old.Valid() || !page.Valid() || dropped != 2 || !tt.HasExactText("/notes") {
		t.Fatalf("back during the slide: %q, %d cleanups", tt.Texts(), dropped)
	}
	r.Forward()
	tt.Advance(slideTime)
	if dropped != 3 || tt.Timers() != 0 {
		t.Errorf("after leaving again: %d cleanups, %d timers", dropped, tt.Timers())
	}
}

func TestRouteTransition(t *testing.T) {
	r := NewRouter("/home")
	r.Transition = PageNone
	r.Animation = &Animation{Duration: time.Second}
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			if rt.Match("/detail") {
				rt.Transition(PageSlide)
				rt.Animation(Animation{Duration: 200 * time.Millisecond, Ease: Linear})
			}
			Text(rt.Path())
		})
	}, 400, 300)
	defer tt.Close()

	r.Push("/detail")
	tt.Advance(34 * time.Millisecond) // 50 ms with Advance's frame
	if x := box(t, tt, "/detail").X; x != 300 {
		t.Fatalf("a quarter of the way in, detail at %v, want 300", x)
	}
	tt.Advance(150 * time.Millisecond)
	r.Back()
	tt.Advance(34 * time.Millisecond)
	if x := box(t, tt, "/detail").X; x != 100 {
		t.Errorf("a quarter of the way back, detail at %v, want 100", x)
	}
}

func TestRouteAnimation(t *testing.T) {
	r := NewRouter("/home")
	r.Transition = PageSlide
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			if rt.Match("/detail") {
				rt.Animation(Animation{Duration: 200 * time.Millisecond, Ease: Linear})
			}
			Text(rt.Path())
		})
	}, 400, 300)
	defer tt.Close()
	r.Push("/detail")
	tt.Advance(84 * time.Millisecond) // 100 ms with Advance's frame
	if x := box(t, tt, "/detail").X; x != 200 {
		t.Fatalf("halfway in at %v, want 200", x)
	}
	tt.Advance(100 * time.Millisecond)
	r.Back()
	tt.Advance(84 * time.Millisecond)
	if x := box(t, tt, "/detail").X; x != 200 {
		t.Errorf("halfway back at %v, want 200", x)
	}
}

func TestRouteBackThenReplaceQuery(t *testing.T) {
	r := NewRouter("/list")
	r.Transition = PageSlide
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			if rt.Match("/detail") {
				rt.Transition(PageNone)
				Button("Save").OnClick(func() {
					r.Back()
					r.Replace("?saved=1")
				})
			} else {
				Text(func() string { return "Saved " + rt.Query("saved") })
			}
		})
	}, 400, 300)
	defer tt.Close()
	r.Push("/detail")
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Saved 1") || tt.Animating() {
		t.Errorf("back with a new query: %q, animating %v", tt.Texts(), tt.Animating())
	}
}

func TestRouteTransitionDefaults(t *testing.T) {
	r := NewRouter("/home")
	r.Transition = PageSlide
	r.Animation = &Animation{Duration: 200 * time.Millisecond, Ease: Linear}
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			switch rt.Path() {
			case "/instant":
				rt.Transition(PageNone)
			case "/settings":
				rt.Transition(PageAuto)
			}
			Text(rt.Path())
		})
	}, 400, 300)
	defer tt.Close()
	r.Push("/instant")
	tt.Frame()
	if tt.Animating() || !slices.Equal(tt.Texts(), []string{"/instant"}) {
		t.Fatalf("PageNone should show the page at once, got %q", tt.Texts())
	}
	r.Push("/other")
	tt.Advance(84 * time.Millisecond)
	if x := box(t, tt, "/other").X; x != 200 {
		t.Fatalf("halfway through the router's slide at %v, want 200", x)
	}
	tt.Advance(100 * time.Millisecond)
	r.Push("/settings")
	tt.Advance(150 * time.Millisecond)
	if !tt.Animating() || box(t, tt, "/settings").X != 0 || tt.HasText("/other") {
		t.Error("PageAuto should fade across with the router's animation")
	}
}

func TestRouteReplaceDuringSlide(t *testing.T) {
	r := NewRouter("/home")
	r.Transition = PageNone
	made := 0
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			switch rt.Path() {
			case "/detail":
				rt.Transition(PageSlide)
				rt.Animation(Animation{Duration: time.Second})
			case "/search":
				made++
				rt.Transition(PageFade)
				rt.Animation(Animation{Duration: 100 * time.Millisecond, Ease: Linear})
				rt.Page().Style(style.Background(style.RGB(255, 0, 0)))
				Text(func() string { return "Search " + rt.Query("q") })
				return
			}
			Text(rt.Path())
		})
	}, 400, 300)
	defer tt.Close()
	r.Push("/detail")
	tt.Advance(100 * time.Millisecond)
	if box(t, tt, "/detail").X <= 0 {
		t.Fatal("detail isn't sliding in")
	}
	r.Replace("/search?q=a")
	tt.Advance(34 * time.Millisecond)
	if !tt.Animating() || !slices.Equal(tt.Texts(), []string{"Search a"}) || box(t, tt, "Search a").X != 0 {
		t.Fatalf("search should fade in alone, got %q", tt.Texts())
	}
	tt.Advance(50 * time.Millisecond)
	if c := pixel(tt, Point{200, 150}); c.R != 255 || c.G != 0 || c.B != 0 || c.A != 255 || tt.Animating() || tt.Timers() != 0 {
		t.Errorf("after the fade, color %v, animating %v, timers %d", c, tt.Animating(), tt.Timers())
	}
	r.Replace("?q=b")
	tt.Frame()
	if made != 1 || !tt.HasText("Search b") || tt.Animating() {
		t.Errorf("query changed, made %d pages, showing %q, animating %v", made, tt.Texts(), tt.Animating())
	}
}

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
	if o, ok := tt.e.ext[frame].more.motion.style.Opacity.Value(); o >= 1 || !ok {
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
	if a := tt.accessTree().Announcements; len(a) != 0 {
		t.Errorf("the first page is announced: %q", a)
	}
	tt.Key(0, KeyTab) // to the button
	tt.Key(0, KeyEnter)
	if a := tt.accessTree().Announcements; !slices.Equal(a, []string{"Settings"}) {
		t.Errorf("announced %q", a)
	}
	tt.Frame()
	if a := tt.accessTree().Announcements; len(a) != 0 {
		t.Errorf("announced again: %q", a)
	}
	r.Back()
	tt.Advance(time.Second)
	tt.Click("Profile")
	if a := tt.accessTree().Announcements; len(a) != 0 {
		t.Errorf("the focus went into the page, which was announced: %q", a)
	}
}

// TestRouterSlideCachesLayers checks that a router slide renders each moving
// page into a temporary GPU layer once, reposes those layers without
// re-rendering their contents on subsequent frames, drops the layers once
// settled, and falls back to flat painting if a page contains a hole.
func TestRouterSlideCachesLayers(t *testing.T) {
	cards := func(prefix string) {
		Column().Style(style.Gap(8), style.Padding(12)).Children(func() {
			for i := range 6 {
				Box().Style(
					style.Width(360), style.Height(40),
					style.Radius(16), style.Overflow(style.Clip),
					style.Background(style.RGB(240, 240, 245)),
				).Children(func() {
					Box().Style(
						style.Width(100), style.Height(32),
						style.Radius(10), style.Overflow(style.Clip),
						style.Background(style.RGB(30, 60, 120)),
					).Children(func() {
						Text(prefix)
						_ = i
					})
				})
			}
		})
	}
	r := NewRouter("/home")
	var homeChild Element
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/home"):
				cards("Home")
				homeChild = Box().Style(style.Width(40), style.Height(40), style.Background(style.RGB(50, 50, 200)))
			case rt.Match("/home/detail"):
				cards("Detail")
			case rt.Match("/home/hole"):
				Box().Style(style.Width(100), style.Height(100)).Draw(func(p *Painter, box Rect) {
					p.s.Ops = append(p.s.Ops, scene.Op{Kind: scene.OpHole, Rect: p.snap(box)})
				})
			}
		})
	}, 400, 600)

	r.Push("/home/detail")
	tt.Frame()
	if !layered(tt) {
		t.Fatal("sliding pages should render through temporary GPU layers")
	}
	layersAfterFirst := tt.Stats().Layers
	if layersAfterFirst != 2 {
		t.Fatalf("first slide frame rendered %d layers, want 2", layersAfterFirst)
	}
	slid := slices.Clone(tt.scene().Canvases)
	// Mutating a child inside the outgoing inert page (for example, a button's
	// press-release animation) must not re-render its frozen slide snapshot.
	tt.e.handle(func() {
		homeChild.Style(style.Width(40), style.Height(40), style.Background(style.RGB(200, 50, 50)))
	})
	for range 10 {
		tt.Advance(16 * time.Millisecond)
	}
	if got := tt.Stats().Layers; got != layersAfterFirst {
		t.Errorf("sliding re-rendered layers %d times after the first frame", got-layersAfterFirst)
	}
	tt.Advance(slideTime)
	tt.Frame()
	if layered(tt) {
		t.Error("temporary slide layers were not dropped at rest")
	}
	for _, c := range slid {
		if !c.Transient {
			t.Error("a slide's layer keeps its texture at rest")
		}
	}

	// A page containing a hole falls back to flat painting so the hole shows.
	r.Back()
	tt.Advance(slideTime)
	tt.Frame()
	r.Push("/home/hole")
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("pushing the page with a hole does not slide")
	}
	hasHole := false
	for _, op := range tt.scene().Ops {
		if op.Kind == scene.OpHole {
			hasHole = true
			break
		}
	}
	if !hasHole {
		t.Error("a sliding page with a hole must fall back to flat painting")
	}
	tt.Advance(slideTime)
	tt.Frame()
}

func BenchmarkRouterSlide(b *testing.B) {
	cards := func(prefix string) {
		Column().Style(style.Gap(8), style.Padding(12)).Children(func() {
			for range 8 {
				Box().Style(
					style.Width(360), style.Height(60),
					style.Radius(20), style.Overflow(style.Clip),
					style.Background(style.RGB(240, 240, 245)),
				).Children(func() {
					Box().Style(
						style.Width(120), style.Height(48),
						style.Radius(14), style.Overflow(style.Clip),
						style.Background(style.RGB(30, 60, 120)),
					).Children(func() {
						Text(prefix)
					})
				})
			}
		})
	}
	r := NewRouter("/home")
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/home"):
				cards("Home card")
			case rt.Match("/home/detail"):
				cards("Detail card")
			}
		})
	}, 400, 800)
	var gb gpu.Builder
	gb.NoCull = true
	b.ResetTimer()
	for b.Loop() {
		r.Push("/home/detail")
		tt.Frame()
		gb.Build(tt.scene(), func(img *scene.Image) uintptr { return uintptr(img.ID()) })
		for range 15 {
			tt.Advance(8 * time.Millisecond)
			gb.Build(tt.scene(), func(img *scene.Image) uintptr { return uintptr(img.ID()) })
		}
		tt.Advance(slideTime)
		tt.Frame()
		r.Back()
		tt.Advance(slideTime)
		tt.Frame()
	}
}

// TestRouterPageSlide slides pages in on Push and out on Back even when their
// path segments do not share a prefix, fades on Replace and under reduced
// motion, and supports swipe-back.
func TestRouterPageSlide(t *testing.T) {
	r := NewRouter("/notes")
	r.Transition = PageSlide
	tt := transitionTester(r)

	// Push to unrelated path "/settings" slides in from the right.
	r.Push("/settings")
	tt.Frame()
	if !tt.HasText("All notes") || !tt.HasText("Settings") {
		t.Fatalf("PageSlide Push should show both pages: %q", tt.Texts())
	}
	x0 := shownX(tt, "Settings")
	tt.Advance(100 * time.Millisecond)
	x1 := shownX(tt, "Settings")
	if !(x0 > x1 && x1 > 0) || shownX(tt, "All notes") >= 0 {
		t.Errorf("PageSlide Push: Settings (%v -> %v), All notes (%v)", x0, x1, shownX(tt, "All notes"))
	}
	tt.Advance(slideTime)
	tt.Frame()

	// Back slides Settings out to the right over All notes.
	r.Back()
	tt.Advance(100 * time.Millisecond)
	if !tt.HasText("Settings") || shownX(tt, "Settings") <= 0 || shownX(tt, "All notes") >= 0 {
		t.Errorf("PageSlide Back: %q at %v and %v", tt.Texts(), shownX(tt, "Settings"), shownX(tt, "All notes"))
	}
	tt.Advance(slideTime)
	tt.Frame()

	// Forward slides Settings in again, as Push did.
	r.Forward()
	tt.Advance(100 * time.Millisecond)
	if x := shownX(tt, "Settings"); !(x > 0) || shownX(tt, "All notes") >= 0 {
		t.Errorf("PageSlide Forward: Settings at %v, All notes at %v", x, shownX(tt, "All notes"))
	}
	tt.Advance(slideTime)
	tt.Frame()

	// Replace fades instead of sliding.
	r.Replace("/notes")
	tt.Frame()
	if tt.HasText("Settings") || shownX(tt, "All notes") != 0 {
		t.Errorf("PageSlide Replace should fade in place: %q at %v", tt.Texts(), shownX(tt, "All notes"))
	}
	tt.Advance(fadeTime)
	tt.Frame()

	// Reduced motion fades instead of sliding.
	tt.SetReduceMotion(true)
	r.Push("/settings")
	tt.Frame()
	if tt.HasText("All notes") || shownX(tt, "Settings") != 0 {
		t.Errorf("PageSlide reduced motion should fade in place: %q at %v", tt.Texts(), shownX(tt, "Settings"))
	}
}

// TestRouterPageSlideFade brings a page in from 96 DIPs away as it fades
// in, the page under it moving 96 DIPs the other way, and takes it back
// out the same way, as Android's activities go; mirrored right to left.
func TestRouterPageSlideFade(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		r := NewRouter("/notes")
		r.Transition = PageSlideFade
		tt := transitionTester(r)
		side := float32(1)
		if rtl {
			tt.SetDirection(RightToLeft)
			side = -1
		}
		opacity := func(s string) float32 {
			o, ok := tt.e.ext[tt.e.n(tt.e.n(tt.find(s)).parent).parent].more.motion.style.Opacity.Value()
			if !ok {
				return 1
			}
			return o
		}
		// Settings within (0, 96) DIPs of its place, toward where pages
		// come from, fading; All notes within (-96, 0).
		check := func(when string) {
			t.Helper()
			x, under := side*shownX(tt, "Settings"), side*shownX(tt, "All notes")
			if !(x > 0 && x < slideFadeDistance) || !(under < 0 && under > -slideFadeDistance) {
				t.Errorf("rtl %v, %s: Settings at %v, All notes at %v", rtl, when, x, under)
			}
			if o := opacity("Settings"); !(o > 0 && o < 1) {
				t.Errorf("rtl %v, %s: Settings's opacity %v", rtl, when, o)
			}
			if o := opacity("All notes"); o != 1 {
				t.Errorf("rtl %v, %s: All notes's opacity %v", rtl, when, o)
			}
		}
		r.Push("/settings")
		tt.Frame()
		// The first frame is a step in.
		if x, o := side*shownX(tt, "Settings"), opacity("Settings"); x < 0.95*slideFadeDistance || x > slideFadeDistance || o > 0.05 {
			t.Errorf("rtl %v, starting: Settings at %v (opacity %v), not 96 DIPs out unseen", rtl, x, o)
		}
		tt.Advance(30 * time.Millisecond)
		check("coming")
		tt.Advance(slideFadeTime)
		tt.Frame()
		if tt.HasText("All notes") || shownX(tt, "Settings") != 0 {
			t.Fatalf("rtl %v, at rest: %q, at %v", rtl, tt.Texts(), shownX(tt, "Settings"))
		}
		r.Back()
		tt.Frame()
		tt.Advance(30 * time.Millisecond)
		check("going back")
		tt.Advance(slideFadeTime)
		tt.Frame()
		if tt.HasText("Settings") || shownX(tt, "All notes") != 0 {
			t.Errorf("rtl %v, back at rest: %q", rtl, tt.Texts())
		}
		// Replace fades in place; less motion fades.
		r.Replace("/settings")
		tt.Frame()
		if tt.HasText("All notes") || shownX(tt, "Settings") != 0 {
			t.Errorf("rtl %v, Replace should fade in place: %q at %v", rtl, tt.Texts(), shownX(tt, "Settings"))
		}
		tt.Advance(fadeTime)
		tt.Frame()
		tt.SetReduceMotion(true)
		r.Push("/notes")
		tt.Frame()
		if tt.HasText("Settings") || shownX(tt, "All notes") != 0 {
			t.Errorf("rtl %v, reduced motion should fade in place: %q at %v", rtl, tt.Texts(), shownX(tt, "All notes"))
		}
	}
}

// TestRouterPageSlideFadeBackKey goes back with the fade when Android's
// back gesture starts and ends without moving, as its back key reports it,
// and slides on as PageSlide from where a gesture that moved left the page.
func TestRouterPageSlideFadeBackKey(t *testing.T) {
	r := NewRouter("/a")
	r.Transition = PageSlideFade
	tt := swipeTester(r)
	gesture := func(phase string, progress float64) {
		tt.send(platform.SurfaceEvent{Kind: platform.SurfaceBackGesture, Text: phase, Scale: progress})
	}
	r.Push("/a/b")
	tt.Advance(time.Second)
	gesture("started", 0)
	tt.Key(0, KeyBack)
	tt.Advance(30 * time.Millisecond)
	if r.Path() != "/a" {
		t.Fatalf("the back key: at %s", r.Path())
	}
	if x := shownX(tt, "page /a/b"); !(x > 0 && x < slideFadeDistance) {
		t.Errorf("the back key moves the page to %v, not within 96 DIPs with a fade", x)
	}
	tt.Advance(time.Second)

	r.Push("/a/b")
	tt.Advance(time.Second)
	gesture("started", 0)
	gesture("progress", 1)
	at := shownX(tt, "page /a/b")
	tt.Key(0, KeyBack)
	tt.Advance(30 * time.Millisecond)
	if x := shownX(tt, "page /a/b"); x < at || x <= slideFadeDistance {
		t.Errorf("going back from a gesture, the page jumped back from %v to %v", at, x)
	}
	tt.Advance(time.Second)
	if tt.HasText("page /a/b") || shownX(tt, "page /a") != 0 {
		t.Errorf("gone back: %q", tt.Texts())
	}
}

// TestRouterReplaceForward slides the page in as Push does under PageSlide,
// with nothing to go back to, and shows it as Replace under other transitions.
func TestRouterReplaceForward(t *testing.T) {
	r := NewRouter("/notes")
	r.Transition = PageSlide
	tt := transitionTester(r)

	r.ReplaceForward("/settings")
	tt.Frame()
	if !tt.HasText("All notes") || !tt.HasText("Settings") {
		t.Fatalf("ReplaceForward should show both pages while sliding: %q", tt.Texts())
	}
	x0 := shownX(tt, "Settings")
	tt.Advance(100 * time.Millisecond)
	x1 := shownX(tt, "Settings")
	if !(x0 > x1 && x1 > 0) || shownX(tt, "All notes") >= 0 {
		t.Errorf("ReplaceForward: Settings (%v -> %v), All notes (%v)", x0, x1, shownX(tt, "All notes"))
	}
	tt.Advance(slideTime)
	tt.Frame()
	if tt.HasText("All notes") || shownX(tt, "Settings") != 0 || r.CanGoBack() {
		t.Errorf("ReplaceForward should end on Settings alone, with no way back: %q, back %v", tt.Texts(), r.CanGoBack())
	}

	r.Transition = PageAuto
	r.ReplaceForward("/notes")
	tt.Frame()
	if tt.HasText("Settings") || shownX(tt, "All notes") != 0 {
		t.Errorf("ReplaceForward under PageAuto should fade in place: %q at %v", tt.Texts(), shownX(tt, "All notes"))
	}
}

func TestRouterResetSlide(t *testing.T) {
	r := NewRouter("/notes")
	r.Transition = PageSlide
	tt := transitionTester(r)
	defer tt.Close()
	r.Push("/notes/1")
	tt.Advance(time.Second)
	r.Reset("/settings")
	tt.Frame()
	if !tt.HasText("Note 1") || shownX(tt, "Settings") <= 0 {
		t.Fatalf("reset should slide Settings in over Note 1: %q", tt.Texts())
	}
	tt.Advance(time.Second)
	if tt.HasText("Note 1") || shownX(tt, "Settings") != 0 || r.CanGoBack() {
		t.Fatalf("after reset: %q, back %v", tt.Texts(), r.CanGoBack())
	}
}
