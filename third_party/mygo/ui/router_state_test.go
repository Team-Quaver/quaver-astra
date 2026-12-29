package ui

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/keepstate"
	"github.com/egoist/mygo/style"
)

func TestRouterJSONRoundTrip(t *testing.T) {
	r := NewRouter("/home")
	r.Push("/中文?text=%F0%9F%91%8B")
	r.Push("/edit")
	r.Replace("/中文?text=%F0%9F%91%8B") // duplicate adjacent entries must survive
	r.Back()
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var restored Router
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.Location() != r.Location() || restored.at != 1 || len(restored.entries) != 3 || !restored.CanGoForward() || restored.Query("text") != "👋" {
		t.Fatalf("restored: %s, index=%d, entries=%d", restored.Location(), restored.at, len(restored.entries))
	}
	restored.Forward()
	if restored.at != 2 {
		t.Fatal("duplicate entry was dropped")
	}
	restored.Back()
	restored.Push("/other")
	if restored.CanGoForward() || r.entries[2].loc != "/%E4%B8%AD%E6%96%87?text=%F0%9F%91%8B" {
		t.Fatal("push retained a forward branch or restoration aliased its source")
	}
}

func TestRouterJSONQuerySharingAndLegacy(t *testing.T) {
	var r Router
	if err := json.Unmarshal([]byte(`["/search?q=a","/search?q=b","/detail"]`), &r); err != nil {
		t.Fatal(err)
	}
	if r.at != 2 || r.entries[0].pages[0] != r.entries[1].pages[0] || r.entries[1].pages[0] == r.entries[2].pages[0] {
		t.Fatal("legacy locations lost query sharing or current index")
	}
	r.Go(-1000)
	if r.Query("q") != "a" || r.CanGoBack() || !r.CanGoForward() {
		t.Fatal("restored history cannot traverse")
	}
	for i := range 120 {
		r.Push(fmt.Sprintf("/page/%d", i))
	}
	r.Back()
	data, _ := json.Marshal(&r)
	var bounded Router
	if err := json.Unmarshal(data, &bounded); err != nil || len(bounded.entries) != maxHistory || bounded.at != maxHistory-2 || !bounded.CanGoForward() {
		t.Fatalf("bounded restore: %v, index=%d", err, bounded.at)
	}
}

func TestRestoredRouterSharedLayouts(t *testing.T) {
	paths := []string{"/list/group/a?q=1", "/list/group/a?q=2", "/list/group/b", "/list/other/c", "/away", "/list/group/a"}
	for _, legacy := range []bool{false, true} {
		for _, start := range []int{0, 1, 2} {
			t.Run(fmt.Sprintf("legacy=%v/index=%d", legacy, start), func(t *testing.T) {
				var data []byte
				if legacy {
					data, _ = json.Marshal(paths)
				} else {
					data, _ = json.Marshal(routerSnapshot{Version: 1, Entries: paths, Index: start})
				}
				var r Router
				if err := json.Unmarshal(data, &r); err != nil {
					t.Fatal(err)
				}
				if legacy {
					r.Go(start - r.at)
				}
				r.Transition = PageNone
				outerSigs := map[uint64]*Signal[string]{}
				innerSigs := map[uint64]*Signal[string]{}
				leafSigs := map[uint64]*Signal[string]{}
				tt := NewTester(func() {
					r.View(func(p *Route) {
						if !p.Match("/list/{rest...}") {
							Text("Other root")
							return
						}
						outer := NewSignal("outer")
						outerSigs[p.page.id] = outer
						TextInput(outer).Label("Outer editor").Style(style.Width(250))
						p.View(func(p *Route) {
							if !p.Match("/group/{rest...}") {
								Text("Other section")
								return
							}
							inner := NewSignal("inner")
							innerSigs[p.page.id] = inner
							TextInput(inner).Label("Inner editor").Style(style.Width(250))
							p.View(func(p *Route) {
								leaf := NewSignal("leaf")
								leafSigs[p.page.id] = leaf
								TextInput(leaf).Label("Leaf editor").Style(style.Width(250))
							})
						})
					})
				}, 375, 480)
				curVals := func() [3]string {
					e := r.current()
					var v [3]string
					if len(e.pages) > 0 {
						if s := outerSigs[e.pages[0]]; s != nil {
							v[0] = s.Peek()
						}
					}
					if len(e.pages) > 1 {
						if s := innerSigs[e.pages[1]]; s != nil {
							v[1] = s.Peek()
						}
					}
					if len(e.pages) > 2 {
						if s := leafSigs[e.pages[2]]; s != nil {
							v[2] = s.Peek()
						}
					}
					return v
				}
				edit := func(label string) {
					t.Helper()
					if err := tt.Click(label); err != nil {
						t.Fatal(err)
					}
					tt.Type(" edited")
				}
				goTo := func(index int) { r.Go(index - r.at); tt.Frame() }
				edit("Outer editor")
				edit("Inner editor")
				v0 := curVals()
				outer, inner := v0[0], v0[1]
				for _, index := range []int{2, 1, 0, 2, 0} {
					goTo(index)
					got := curVals()
					if got[0] != outer || got[1] != inner {
						t.Fatalf("history index %d recreated shared layouts: %v", index, got)
					}
				}
				edit("Leaf editor")
				leaf := curVals()[2]
				goTo(1)
				if curVals()[2] != leaf {
					t.Fatal("query navigation recreated a nested leaf")
				}
				goTo(2)
				if curVals()[2] != "leaf" {
					t.Fatal("different leaf paths shared editor state")
				}
				goTo(3)
				got := curVals()
				if got[0] != outer || got[1] != "" {
					t.Fatal("another section lost the outer layout or reused its nested layout")
				}
				goTo(5)
				if curVals() != [3]string{"outer", "inner", "leaf"} {
					t.Fatal("independent history branch reused a previous layout")
				}
				goTo(0)
				if curVals() != [3]string{outer, inner, leaf} {
					t.Fatal("returning to the original branch lost its state")
				}
			})
		}
	}
}

func TestRestoredRouterNavigationBeforeFirstView(t *testing.T) {
	for _, replace := range []bool{false, true} {
		t.Run(fmt.Sprint("replace=", replace), func(t *testing.T) {
			var r Router
			if err := json.Unmarshal([]byte(`["/list/a","/list/b"]`), &r); err != nil {
				t.Fatal(err)
			}
			if replace {
				r.Replace("/list/c")
			} else {
				r.Push("/list/c")
			}
			r.Transition = PageNone
			drafts := map[uint64]*Signal[string]{}
			tt := NewTester(func() {
				r.View(func(p *Route) {
					if p.Match("/list/{rest...}") {
						draft := NewSignal("default")
						drafts[p.page.id] = draft
						TextInput(draft).Label("Draft").Style(style.Width(250))
						p.View(func(p *Route) { Text(p.Path()) })
					}
				})
			}, 320, 240)
			if err := tt.Click("Draft"); err != nil {
				t.Fatal(err)
			}
			tt.Type(" edited")
			want := drafts[r.current().pages[0]].Peek()
			r.Back()
			tt.Frame()
			if drafts[r.current().pages[0]].Peek() != want {
				t.Fatal("navigation before the first restored frame lost a shared layout")
			}
		})
	}
}

func TestRouterJSONRejectsInvalidStateAtomically(t *testing.T) {
	bad := []string{
		`null`, `{}`, `{"version":2,"entries":["/"]}`, `{"version":1,"entries":[]}`, `[]`,
		`{"version":1,"entries":["/"],"index":-1}`, `{"version":1,"entries":["/"],"index":1}`,
		`["relative"]`, `["https://example.com"]`, `["//example.com"]`, `["/bad%ZZ"]`, `["/a/../b"]`, `["/a#fragment"]`,
	}
	tooMany := make([]string, maxHistory+1)
	for i := range tooMany {
		tooMany[i] = "/"
	}
	oversized, _ := json.Marshal(tooMany)
	bad = append(bad, string(oversized))
	for _, input := range bad {
		t.Run(input, func(t *testing.T) {
			r := NewRouter("/original")
			r.Push("/original/detail")
			r.Transition = PageFade
			original, _ := json.Marshal(r)
			if err := json.Unmarshal([]byte(input), r); err == nil {
				t.Fatal("invalid state accepted")
			}
			after, _ := json.Marshal(r)
			if string(original) != string(after) || r.Transition != PageFade {
				t.Fatal("invalid restore changed the live router")
			}
		})
	}
}

func TestRouterLiveRestoreAndReset(t *testing.T) {
	r := NewRouter("/old")
	r.Transition = PageNone
	tt := NewTester(func() { r.View(func(p *Route) { Text(p.Path()) }) }, 320, 240)
	oldID, views := r.current().pages[0], len(r.views)
	if err := json.Unmarshal([]byte(`{"version":1,"entries":["/new","/new/detail"],"index":0}`), r); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("/new") || tt.HasText("/old") || r.current().pages[0] == oldID || len(r.views) != views || r.Transition != PageNone {
		t.Fatal("live restore lost configuration, attachment or reused old element state")
	}
	r.Forward()
	tt.Frame()
	r.Reset("../")
	tt.Frame()
	if r.Path() != "/" || r.CanGoBack() || r.CanGoForward() || !tt.HasText("/") {
		t.Fatal("Reset did not clear both history directions")
	}
	r.Push("/child")
	r.Reset("/child")
	if !slices.Equal(r.History(), []string{"/child"}) {
		t.Fatal("Reset of the current location retained history")
	}
}

func TestRouterRestoreKeepsNavigationOptions(t *testing.T) {
	r := NewRouter("/old")
	r.MaxKeepAlive, r.HistoryMode, r.BasePath = 2, HistoryPath, "/app"
	r.DisableEdgeSwipe = true
	var got NavigationEvent
	r.BeforeNavigate = func(ev NavigationEvent) bool {
		got = ev
		return false
	}
	if err := json.Unmarshal([]byte(`["/a","/b"]`), r); err != nil {
		t.Fatal(err)
	}
	if r.MaxKeepAlive != 2 || r.HistoryMode != HistoryPath || r.BasePath != "/app" || !r.DisableEdgeSwipe {
		t.Fatal("restoring history changed navigation options")
	}
	r.Reset("/blocked")
	if got != (NavigationEvent{From: "/b", To: "/blocked", Kind: NavigateReplace}) || !slices.Equal(r.History(), []string{"/a", "/b"}) {
		t.Fatalf("blocked reset: event %+v, history %v", got, r.History())
	}
}

func TestRouterResetTransition(t *testing.T) {
	r := NewRouter("/notes")
	r.Transition = PageSlide
	tt := transitionTester(r)
	defer tt.Close()
	r.Push("/notes/1")
	tt.Advance(time.Second)
	r.Reset("/settings")
	tt.Frame()
	if !r.Transitioning() || !tt.HasText("Note 1") || shownX(tt, "Settings") <= 0 || r.CanGoBack() {
		t.Fatalf("reset should slide the new root in over the old page: %q", tt.Texts())
	}
	tt.Advance(time.Second)
	before := r.current()
	r.Reset("/settings")
	tt.Frame()
	if r.current() != before || r.Transitioning() || tt.Animating() {
		t.Error("reset of the current location replaced or animated it")
	}
	r.Transition = PageAuto
	r.Reset("/notes")
	tt.Frame()
	if tt.HasText("Settings") || shownX(tt, "All notes") != 0 {
		t.Errorf("PageAuto should fade across: %q", tt.Texts())
	}
}

func TestRouterDisabledEdgeSwipeDoesNotTransition(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	r := NewRouter("/a")
	r.Transition = PageSlide
	r.DisableEdgeSwipe = true
	tt := swipeTester(r)
	defer tt.Close()
	r.Push("/b")
	tt.Advance(time.Second)
	swipeFrom(tt, 300)
	if r.Transitioning() {
		t.Fatal("disabled swipe previewed the previous page")
	}
	tt.FingerUp(Point{300, 200})
	if r.Path() != "/b" {
		t.Fatal("disabled swipe went back on release")
	}
	tt.Key(0, KeyBack)
	if r.Path() != "/a" {
		t.Fatal("disabling swipe blocked the back key")
	}
}

func TestRouterTransitioningReactiveAndFade(t *testing.T) {
	r := NewRouter("/notes")
	r.Transition = PageSlide
	var seen []bool
	tt := NewTester(func() {
		// Binding before Router.View must still see transitions start and settle.
		Watch(r.Transitioning, func(v, _ bool) {
			seen = append(seen, v)
		})
		Button("Next").Disabled(r.Transitioning)
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/notes"):
				Text("All notes")
			case rt.Match("/notes/{id}"):
				Text("Note " + rt.Param("id"))
			case rt.Match("/settings"):
				Text("Settings")
			}
		})
	}, 400, 300)
	defer tt.Close()

	if r.Transitioning() {
		t.Fatal("idle router reported transitioning")
	}
	seen = nil

	// Slide transition: starts true, settles false.
	r.Push("/notes/1")
	tt.Frame()
	if !r.Transitioning() {
		t.Fatal("slide push did not report transitioning")
	}
	if !slices.Equal(seen, []bool{true}) {
		t.Fatalf("slide push reactive updates = %v, want [true]", seen)
	}
	tt.Advance(time.Second)
	if r.Transitioning() {
		t.Fatal("settled slide still reported transitioning")
	}
	if !slices.Equal(seen, []bool{true, false}) {
		t.Fatalf("settled slide reactive updates = %v, want [true false]", seen)
	}

	// Fade transition (PageFade): starts true, settles false.
	seen = nil
	r.Transition = PageFade
	r.Push("/settings")
	tt.Frame()
	if !r.Transitioning() {
		t.Fatal("fade push did not report transitioning")
	}
	if !slices.Equal(seen, []bool{true}) {
		t.Fatalf("fade push reactive updates = %v, want [true]", seen)
	}
	tt.Advance(time.Second)
	if r.Transitioning() {
		t.Fatal("settled fade still reported transitioning")
	}
	if !slices.Equal(seen, []bool{true, false}) {
		t.Fatalf("settled fade reactive updates = %v, want [true false]", seen)
	}

	// Back gesture cancel: starts true on BeginBack, settles false after Cancel.
	seen = nil
	r.Transition = PageSlide
	g := r.BeginBack()
	g.Update(0.3)
	tt.Frame()
	if !r.Transitioning() {
		t.Fatal("back gesture did not report transitioning")
	}
	if !slices.Equal(seen, []bool{true}) {
		t.Fatalf("back gesture start reactive updates = %v, want [true]", seen)
	}
	g.Cancel()
	tt.Advance(time.Second)
	if r.Transitioning() {
		t.Fatal("cancelled back gesture still reported transitioning")
	}
	if !slices.Equal(seen, []bool{true, false}) {
		t.Fatalf("cancelled back gesture reactive updates = %v, want [true false]", seen)
	}

	// Back gesture finish: stays true seamlessly through slide, then false.
	seen = nil
	g = r.BeginBack()
	g.Update(0.6)
	tt.Frame()
	g.Finish()
	tt.Frame()
	if !r.Transitioning() {
		t.Fatal("committed back gesture did not stay transitioning")
	}
	tt.Advance(time.Second)
	if r.Transitioning() {
		t.Fatal("finished back gesture still reported transitioning")
	}
	if !slices.Equal(seen, []bool{true, false}) {
		t.Fatalf("finished back gesture reactive updates = %v, want [true false]", seen)
	}
}

func TestRouterMarshalJSONReactive(t *testing.T) {
	r := NewRouter("/a")
	var snapshots []string
	tt := NewTester(func() {
		Watch(func() string {
			b, err := json.Marshal(r)
			if err != nil {
				t.Error(err)
			}
			return string(b)
		}, func(s, _ string) {
			snapshots = append(snapshots, s)
		})
		r.View(func(rt *Route) { Text(rt.Path()) })
	}, 200, 120)
	defer tt.Close()

	r.Push("/b")
	tt.Frame()
	r.Back()
	tt.Frame()
	if len(snapshots) != 3 {
		t.Fatalf("expected 3 reactive JSON snapshots (initial, push, back), got %d: %v", len(snapshots), snapshots)
	}
}

func TestRestoredRouterSwipeBackPreservesSharedLayouts(t *testing.T) {
	var r Router
	if err := json.Unmarshal([]byte(`{"version":1,"entries":["/list/group/a","/list/group/b","/other"],"index":2}`), &r); err != nil {
		t.Fatal(err)
	}
	r.Transition = PageSlide
	outerSigs := map[uint64]*Signal[string]{}
	innerSigs := map[uint64]*Signal[string]{}
	tt := NewTester(func() {
		r.View(func(p *Route) {
			if !p.Match("/list/{rest...}") {
				Text("Other")
				return
			}
			outer := NewSignal("outer")
			outerSigs[p.page.id] = outer
			TextInput(outer).Label("Outer").Style(style.Width(250))
			p.View(func(p *Route) {
				if !p.Match("/group/{rest...}") {
					Text("Section")
					return
				}
				inner := NewSignal("inner")
				innerSigs[p.page.id] = inner
				TextInput(inner).Label("Inner").Style(style.Width(250))
				p.View(func(p *Route) { Text(p.Path()) })
			})
		})
	}, 375, 480)
	defer tt.Close()

	g := r.BeginBack()
	g.Update(0.6)
	tt.Frame()
	g.Finish()
	tt.Advance(time.Second)

	if err := tt.Click("Outer"); err != nil {
		t.Fatal(err)
	}
	tt.Type(" edited")
	if err := tt.Click("Inner"); err != nil {
		t.Fatal(err)
	}
	tt.Type(" edited")
	wantOuter := outerSigs[r.current().pages[0]].Peek()
	wantInner := innerSigs[r.current().pages[1]].Peek()

	r.Back()
	tt.Advance(time.Second)
	if got := outerSigs[r.current().pages[0]].Peek(); got != wantOuter {
		t.Fatalf("outer layout lost after swipe-back restore: got %q, want %q", got, wantOuter)
	}
	if got := innerSigs[r.current().pages[1]].Peek(); got != wantInner {
		t.Fatalf("inner layout lost after swipe-back restore: got %q, want %q", got, wantInner)
	}
}

func TestRestoredRouterCachedLayoutAndRightBuiltQueryVariant(t *testing.T) {
	t.Run("cached-outer-layout", func(t *testing.T) {
		var r Router
		if err := json.Unmarshal([]byte(`{"version":1,"entries":["/list/other/a","/list/group/b","/list/group/c","/away"],"index":0}`), &r); err != nil {
			t.Fatal(err)
		}
		r.Transition = PageNone
		innerSigs := map[uint64]*Signal[string]{}
		tt := NewTester(func() {
			r.View(func(p *Route) {
				if !p.Match("/list/{rest...}") {
					Text("Away")
					return
				}
				p.View(func(p *Route) {
					if !p.Match("/group/{rest...}") {
						Text("Other section")
						return
					}
					inner := NewSignal("inner")
					innerSigs[p.page.id] = inner
					TextInput(inner).Label("Inner").Style(style.Width(250))
					p.View(func(p *Route) { Text(p.Path()) })
				})
			})
		}, 375, 480)
		defer tt.Close()

		// Visit /away so the outer /list layout is cached while inactive.
		r.Go(3)
		tt.Frame()
		// Return into /list/group/b, re-activating the cached outer layout.
		r.Go(-2)
		tt.Frame()
		if err := tt.Click("Inner"); err != nil {
			t.Fatal(err)
		}
		tt.Type(" edited")
		want := innerSigs[r.current().pages[1]].Peek()
		r.Forward()
		tt.Frame()
		if got := innerSigs[r.current().pages[1]].Peek(); got != want {
			t.Fatalf("inner layout not shared after cached outer layout reactivation: got %q, want %q", got, want)
		}
	})

	t.Run("right-built-query-variant", func(t *testing.T) {
		r := &Router{
			pages: 20,
			entries: []*routeEntry{
				{loc: "/list/a?q=1", pages: []uint64{10}, restoring: true},
				{loc: "/list/a?q=2", pages: []uint64{10}, restoring: true},
				{loc: "/list/a?q=3", pages: []uint64{10, 20}, restoring: false},
			},
			at: 1,
		}
		id := r.pageAt(r.entries[1], 1)
		if id != 20 || len(r.entries[0].pages) < 2 || r.entries[0].pages[1] != 20 {
			t.Fatalf("left restoring neighbor diverged from right built query variant: got pages %v, %v, %v",
				r.entries[0].pages, r.entries[1].pages, r.entries[2].pages)
		}
	})
}

func TestRouterKeepState(t *testing.T) {
	type app struct {
		nav    *Router
		Second *Router
		inline Router
		none   *Router
		same   *Router
		name   *Signal[string]
	}

	nav := NewRouter("/")
	nav.Push("/notes")
	nav.Push("/notes/42?tab=info")
	nav.Back()

	second := NewRouter("/home")
	second.Push("/settings?tab=fonts")

	src := &app{
		nav:    nav,
		Second: second,
		same:   nav,
		name:   NewSignal("alice"),
	}
	src.inline.Push("/inline/a")

	data, err := keepstate.Encode(src)
	if err != nil {
		t.Fatal(err)
	}

	guardCalled := false
	dstNav := NewRouter("/")
	dstNav.Transition = PageSlide
	dstNav.BeforeNavigate = func(NavigationEvent) bool {
		guardCalled = true
		return true
	}
	dst := &app{
		nav:    dstNav,
		Second: NewRouter("/home"),
		same:   NewRouter("/untouched"),
		name:   NewSignal(""),
	}
	if err := keepstate.Decode(data, dst); err != nil {
		t.Fatal(err)
	}

	if guardCalled {
		t.Error("Decode called BeforeNavigate")
	}
	if dst.nav.Location() != "/notes" || !dst.nav.CanGoBack() || !dst.nav.CanGoForward() {
		t.Fatalf("nav = %q (back=%v forward=%v)", dst.nav.Location(), dst.nav.CanGoBack(), dst.nav.CanGoForward())
	}
	if dst.nav.Transition != PageSlide || dst.nav.BeforeNavigate == nil {
		t.Errorf("nav config lost: transition=%v guard=%v", dst.nav.Transition, dst.nav.BeforeNavigate != nil)
	}
	dst.nav.Forward()
	if dst.nav.Location() != "/notes/42?tab=info" || dst.nav.Query("tab") != "info" {
		t.Errorf("nav forward = %q", dst.nav.Location())
	}
	if !guardCalled {
		t.Error("preserved BeforeNavigate was not called on Forward")
	}
	if dst.Second.Location() != "/settings?tab=fonts" || !dst.Second.CanGoBack() {
		t.Errorf("Second = %q (back=%v)", dst.Second.Location(), dst.Second.CanGoBack())
	}
	if dst.inline.Location() != "/inline/a" || !dst.inline.CanGoBack() {
		t.Errorf("inline = %q (back=%v)", dst.inline.Location(), dst.inline.CanGoBack())
	}
	if dst.none != nil {
		t.Errorf("none = %v, want nil", dst.none)
	}
	if dst.same.Location() != "/untouched" {
		t.Errorf("same = %q, want /untouched", dst.same.Location())
	}
	if dst.name.Peek() != "alice" {
		t.Errorf("name = %q, want alice", dst.name.Peek())
	}

	// Top-level Router passed directly to KeepState.
	topData, err := keepstate.Encode(nav)
	if err != nil {
		t.Fatal(err)
	}
	topDst := NewRouter("/")
	if err := keepstate.Decode(topData, topDst); err != nil {
		t.Fatal(err)
	}
	if topDst.Location() != "/notes" || !topDst.CanGoForward() {
		t.Errorf("top = %q (forward=%v)", topDst.Location(), topDst.CanGoForward())
	}
}
