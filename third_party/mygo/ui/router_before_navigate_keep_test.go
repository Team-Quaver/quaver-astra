package ui

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// keepRouter is a Router whose pages count how often they are made and
// which are mounted: those at "/drop..." opted out of being kept, as the
// page "/s/drop" inside the layout "/s" did.
type keepRouter struct {
	*Router
	made, mounted map[string]int
}

func newKeepRouter(path string, limit int) *keepRouter {
	k := &keepRouter{NewRouter(path), map[string]int{}, map[string]int{}}
	k.Router.Transition, k.MaxKeepAlive = PageSlide, limit
	return k
}

func (k *keepRouter) view() {
	var page func(prefix string) func(*Route)
	page = func(prefix string) func(*Route) {
		return func(rt *Route) {
			p := prefix + rt.Path()
			layout := rt.Match("/s/{rest...}")
			if layout {
				p = "/s"
			}
			k.made[p]++
			k.mounted[p]++
			OnCleanup(func() {
				if k.mounted[p]--; k.mounted[p] == 0 {
					delete(k.mounted, p)
				}
			})
			rt.Title("title " + p)
			rt.KeepAlive(rt.Path() != "/drop")
			if layout {
				rt.View(page("/s"))
				return
			}
			Text("at " + p)
			Box().Style(fillStyle)
		}
	}
	k.View(page(""))
}

// pagesAt returns the pages tt shows.
func pagesAt(tt *Tester) (at []string) {
	for _, s := range tt.Texts() {
		if p, ok := strings.CutPrefix(s, "at "); ok {
			at = append(at, p)
		}
	}
	return at
}

// What BeforeNavigate refuses leaves the pages as they were: the one shown
// is not made anew, though it opted out of being kept, nor is one hidden
// dropped, and a gesture's page before goes again if it would not be kept.
func TestRouterBeforeNavigateRefusedKeepsPages(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	ways := map[string]func(*Tester, *Router){
		"push":    func(_ *Tester, r *Router) { r.Push("/x") },
		"replace": func(_ *Tester, r *Router) { r.Replace("/x") },
		"back":    func(_ *Tester, r *Router) { r.Back() },
		"jump":    func(_ *Tester, r *Router) { r.Go(-2) },
		"forward": func(_ *Tester, r *Router) { r.Forward() },
		"gesture": func(tt *Tester, r *Router) {
			g := r.BeginBack()
			g.Update(0.7)
			tt.Frame()
			g.Finish()
		},
		"swipe": func(tt *Tester, _ *Router) {
			swipeFrom(tt, 300)
			tt.Advance(200 * time.Millisecond)
			tt.FingerUp(Point{300, 200})
		},
		"android": func(tt *Tester, _ *Router) {
			tt.send(platform.SurfaceEvent{Kind: platform.SurfaceBackGesture, Text: "started"})
			tt.send(platform.SurfaceEvent{Kind: platform.SurfaceBackGesture, Text: "progress", Scale: 1})
			tt.Key(0, KeyBack)
		},
	}
	for _, limit := range []int{-1, 0, 2} {
		for _, before := range []string{"/drop", "/b", "/s/drop", "/s/b"} {
			for name, way := range ways {
				t.Run(fmt.Sprintf("%d%s/%s", limit, before, name), func(t *testing.T) {
					k := newKeepRouter("/a", limit)
					tt := phoneTester(nil, k.view, 400, 400)
					defer tt.Close()
					for _, p := range []string{before, "/drop/../drop?q", "/c"} {
						k.Push(p)
						tt.Advance(time.Second)
					}
					k.Back()
					tt.Advance(time.Second)
					mounted, made := maps.Clone(k.mounted), k.made["/drop"]
					asked := 0
					k.BeforeNavigate = func(NavigationEvent) bool { asked++; return false }
					for range 2 {
						way(tt, k.Router)
						tt.Advance(time.Second)
					}
					if asked != 2 || k.Location() != "/drop?q" || !slices.Equal(pagesAt(tt), []string{"/drop"}) || shownX(tt, "at /drop") != 0 {
						t.Fatalf("asked %d times, at %s, showing %q", asked, k.Location(), tt.Texts())
					}
					if !maps.Equal(k.mounted, mounted) || k.made["/drop"] != made {
						t.Errorf("mounted %v, want %v; the page shown made %d times, want %d", k.mounted, mounted, k.made["/drop"], made)
					}
					if n := tt.Timers(); n != 0 || k.views[0].peek != nil {
						t.Errorf("%d timers, gesture %v", n, k.views[0].peek != nil)
					}
				})
			}
		}
	}
}

// A gesture that BeforeNavigate sends elsewhere: a page it opted out of
// keeping goes, the one it goes to is made once, and going back to the very
// page the gesture shows slides on from where the finger left it.
func TestRouterBeforeNavigateRedirectedGestureKeepsPages(t *testing.T) {
	for _, limit := range []int{-1, 0} {
		for name, sc := range map[string]struct {
			guard   func(r *Router)
			to      string
			made    int // of the page it goes to, by then
			mounted map[string]int
		}{
			"replace": {func(r *Router) { r.Replace("/login") }, "/login", 1, map[string]int{"/login": 1, "/a": 1, "/s": 1}},
			"push":    {func(r *Router) { r.Push("/login") }, "/login", 1, map[string]int{"/login": 1, "/c": 1, "/a": 1, "/s": 1}},
			// Made anew for the gesture, and not again for going there.
			"back": {func(r *Router) { r.Back() }, "/s/drop", 2, map[string]int{"/s/drop": 1, "/c": 1, "/a": 1, "/s": 1}},
			"jump": {func(r *Router) { r.Go(-2) }, "/a", 1, map[string]int{"/a": 1, "/c": 1, "/s": 1}},
		} {
			t.Run(fmt.Sprintf("%d/%s", limit, name), func(t *testing.T) {
				k := newKeepRouter("/a", limit)
				tt := NewTester(k.view, 400, 400)
				defer tt.Close()
				k.Push("/s/drop")
				tt.Advance(time.Second)
				k.Push("/c")
				tt.Advance(time.Second)
				k.BeforeNavigate = func(NavigationEvent) bool { sc.guard(k.Router); return false }
				g := k.BeginBack()
				g.Update(0.7)
				tt.Frame()
				tt.e.handle(g.Finish) // as from a pointer's handler
				if x := shownX(tt, "at /c"); name == "back" && x < 0.7*400*0.9 {
					t.Errorf("the page goes on from %v, not where the gesture left it", x)
				}
				tt.Advance(time.Second)
				want, made := sc.mounted, sc.made
				if limit < 0 {
					want = map[string]int{sc.to: 1}
					switch name {
					case "back":
						want["/s"] = 1
					case "jump":
						made = 2 // gone as /s/drop showed
					}
				}
				if k.Location() != sc.to || !slices.Equal(pagesAt(tt), []string{sc.to}) {
					t.Fatalf("at %s, showing %q", k.Location(), tt.Texts())
				}
				if !maps.Equal(k.mounted, want) || k.made[sc.to] != made {
					t.Errorf("mounted %v, want %v; %s made %d times, want %d", k.mounted, want, sc.to, k.made[sc.to], made)
				}
				if n := tt.Timers(); n != 0 || k.views[0].peek != nil {
					t.Errorf("%d timers, gesture %v", n, k.views[0].peek != nil)
				}
			})
		}
	}
}

// UIKit takes a screen off its stack before BeforeNavigate is asked: one
// refused comes back with the page as it was, and the screens under it keep
// the titles of their pages, gone or not.
func TestRouterSystemStackBeforeNavigateKeepsPages(t *testing.T) {
	for _, limit := range []int{-1, 0} {
		k := newKeepRouter("/a", limit)
		k.SystemStack = true
		s := &stackHost{can: true, moves: true}
		tt := phoneTester(s, k.view, 400, 600)
		for _, p := range []string{"/s/drop", "/drop"} {
			k.Push(p)
			tt.Frame()
		}
		before, mounted, made := s.last(), maps.Clone(k.mounted), maps.Clone(k.made)
		k.BeforeNavigate = func(NavigationEvent) bool { return false }
		for _, to := range []int{2, 1} {
			n := len(s.stacks)
			tt.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopped, To: to})
			tt.Frame()
			if len(s.stacks) != n+1 || !slices.Equal(s.last(), before) {
				t.Errorf("limit %d, popped to %d: stack %+v, want %+v", limit, to, s.last(), before)
			}
			if !maps.Equal(k.mounted, mounted) || !maps.Equal(k.made, made) || !slices.Equal(pagesAt(tt), []string{"/drop"}) {
				t.Errorf("limit %d, popped to %d: mounted %v, made %v, want %v, %v", limit, to, k.mounted, k.made, mounted, made)
			}
		}
		k.BeforeNavigate = func(NavigationEvent) bool { k.Replace("/login"); return false }
		tt.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopped, To: 2})
		tt.Frame()
		if got, _ := s.titles(); !slices.Equal(got, []string{"title /a", "title /s/drop", "title /login"}) {
			t.Errorf("limit %d, redirected: %q", limit, got)
		}
		if k.mounted["/drop"] != 0 || k.mounted["/s/drop"] != 0 || k.made["/s/drop"] != 1 || k.mounted["/login"] != 1 {
			t.Errorf("limit %d, redirected: mounted %v, made %v", limit, k.mounted, k.made)
		}
		tt.Close()
	}
}
