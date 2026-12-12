package ui

import (
	"fmt"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

func TestRouteMatch(t *testing.T) {
	route := func(p string) *Route { return &Route{segments: pathParts(p)} }
	for _, c := range []struct {
		path, pattern string
		match         bool
		params        map[string]string
	}{
		{"/", "/", true, nil},
		{"/", "/notes", false, nil},
		{"/notes", "/notes", true, nil},
		{"/notes", "/notes/", true, nil},
		{"/notes/42", "/notes", false, nil},
		{"/notes/42", "/notes/{id}", true, map[string]string{"id": "42"}},
		{"/notes/42/edit", "/notes/{id}", false, nil},
		{"/notes/42/edit", "/notes/{id}/edit", true, map[string]string{"id": "42"}},
		{"/files", "/files/{path...}", true, map[string]string{"path": ""}},
		{"/files/docs/a.txt", "/files/{path...}", true, map[string]string{"path": "docs/a.txt"}},
		{"/users/ada/files/x", "/users/{name}/files/{rest...}", true, map[string]string{"name": "ada", "rest": "x"}},
		{"/a b", "/a b", true, nil},
	} {
		r := route(c.path)
		if got := r.Match(c.pattern); got != c.match {
			t.Errorf("%q matching %q: %v", c.path, c.pattern, got)
			continue
		}
		for k, v := range c.params {
			if got := r.Param(k); got != v {
				t.Errorf("%q matching %q: %s is %q", c.path, c.pattern, k, got)
			}
		}
	}
	// A pattern that does not match leaves the parameters of the last that
	// did.
	r := route("/notes/42")
	r.Match("/notes/{id}")
	if r.Match("/notes/{id}/edit") || r.Param("id") != "42" {
		t.Errorf("after a miss, id is %q", r.Param("id"))
	}
	defer func() {
		if recover() == nil {
			t.Error("{rest...} before the end did not panic")
		}
	}()
	r.Match("/{rest...}/edit")
}

func TestRouterHistory(t *testing.T) {
	var zero Router
	if zero.Path() != "/" || zero.CanGoBack() || zero.CanGoForward() {
		t.Fatalf("the zero router: %q", zero.Path())
	}
	r := NewRouter("/notes")
	steps := []struct {
		do        func()
		loc       string
		back, fwd bool
	}{
		{func() {}, "/notes", false, false},
		{func() { r.Push("/notes/42") }, "/notes/42", true, false},
		// Relative to the page, as links in web pages.
		{func() { r.Push("edit") }, "/notes/edit", true, false},
		{func() { r.Push("../settings/") }, "/settings", true, false},
		{func() { r.Push("?tab=fonts") }, "/settings?tab=fonts", true, false},
		{func() { r.Push("/settings?tab=fonts") }, "/settings?tab=fonts", true, false}, // the page shown
		{func() { r.Back() }, "/settings", true, true},
		{func() { r.Go(-2) }, "/notes/42", true, true},
		{func() { r.Forward() }, "/notes/edit", true, true},
		// Pushing forgets the pages after.
		{func() { r.Push("/a%20b") }, "/a%20b", true, false},
		{func() { r.Replace("/c") }, "/c", true, false},
		{func() { r.Back() }, "/notes/edit", true, true},
		{func() { r.Go(-10) }, "/notes", false, true},
		{func() { r.Go(10) }, "/c", true, false},
	}
	for i, s := range steps {
		s.do()
		if r.Location() != s.loc || r.CanGoBack() != s.back || r.CanGoForward() != s.fwd {
			t.Fatalf("step %d: at %q, back %v, forward %v", i, r.Location(), r.CanGoBack(), r.CanGoForward())
		}
	}
	r.Push("/search?q=go%20ui")
	if r.Path() != "/search" || r.Query("q") != "go ui" {
		t.Errorf("path %q, q %q", r.Path(), r.Query("q"))
	}
	r.Push("/a%20b")
	if r.Path() != "/a b" {
		t.Errorf("an escaped path: %q", r.Path())
	}
	// An escaped slash stays inside its part, going on from it too, and the
	// path is not the one of two parts.
	r.Push("/notes/a%2Fb")
	if r.Location() != "/notes/a%2Fb" || r.Path() != "/notes/a/b" {
		t.Errorf("an escaped slash: at %q, path %q", r.Location(), r.Path())
	}
	if got := segmentsOf(r.Location()); !slices.Equal(got, []string{"notes", "a/b"}) {
		t.Errorf("an escaped slash: parts %q", got)
	}
	r.pageAt(r.current(), 0)
	r.Push("/notes/a/b")
	if len(r.current().pages) != 0 {
		t.Error("/notes/a/b has the page of /notes/a%2Fb")
	}
	r.Back()
	r.Push("?x=1")
	if r.Location() != "/notes/a%2Fb?x=1" || len(r.current().pages) != 1 {
		t.Errorf("a query after an escaped slash: at %q, %d pages", r.Location(), len(r.current().pages))
	}
	r.Push("%2E%2E/%63%2fd")
	if r.Location() != "/c%2Fd" {
		t.Errorf("a relative path with an escaped slash: at %q", r.Location())
	}
	// Pages of the same path are one; replacing with another path is a
	// new page.
	page := r.pageAt(r.current(), 0)
	r.Push("?x=1")
	r.Replace("?x=2")
	if r.pageAt(r.current(), 0) != page {
		t.Error("another query made another page")
	}
	r.Replace("/other")
	if r.pageAt(r.current(), 0) == page {
		t.Error("replacing with another path kept the page")
	}
	// The history holds a hundred entries.
	for i := range 150 {
		r.Push(fmt.Sprintf("/n/%d", i))
	}
	r.Go(-1000)
	if len(r.entries) != maxHistory || r.Location() != "/n/50" {
		t.Errorf("%d entries, the first %q", len(r.entries), r.Location())
	}
}

// backKey and forwardKey go back and forward in a router.
func backKey() (Modifiers, Key) {
	if runtime.GOOS == "darwin" {
		return Super, KeyBracketLeft
	}
	return Alt, KeyLeft
}

func forwardKey() (Modifiers, Key) {
	if runtime.GOOS == "darwin" {
		return Super, KeyBracketRight
	}
	return Alt, KeyRight
}

// focused reports whether the element labeled or showing s, or the
// nearest around it that takes the focus, has the keyboard focus.
func focused(tt *Tester, s string) bool {
	id := tt.find(s)
	for id != 0 && id != tt.e.focused {
		id = tt.e.n(id).parent
	}
	return id != 0
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return n
}

func TestRouterView(t *testing.T) {
	r := NewRouter("/")
	r.Transition = PageNone
	var note string
	made := 0
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Row().Children(func() {
				BackButton(r)
				ForwardButton(r)
				Text(r.Title).Label("title")
			})
			r.View(func(rt *Route) {
				made++
				switch {
				case rt.Match("/"):
					rt.Title("Home")
					Text("Welcome")
					Link("First note", "/notes/1")
					Link("Site", "https://example.com")
				case rt.Match("/notes/{id}"):
					n := rt.Param("id")
					note = n
					rt.Title("Note " + n)
					Text("Note " + n)
					Link("Next "+n, fmt.Sprint(atoi(n)+1))
					// Shown again, the page is the one made for it: its
					// path is its own, which the app follows on showing.
					Effect(func() {
						if r.Path() == "/notes/"+n {
							note = n
						}
					})
				default:
					Text("Not found")
				}
			})
		})
	}, 400, 300)
	if !tt.HasText("Welcome") || r.Title() != "Home" || !tt.HasText("Home") {
		t.Fatalf("shows %q, titled %q", tt.Texts(), r.Title())
	}
	// Links go to paths in the router, and open URLs.
	tt.Click("Site")
	tt.Click("First note")
	if !tt.HasText("Note 1") || tt.HasText("Welcome") || r.Location() != "/notes/1" {
		t.Fatalf("after the link: %q at %q", tt.Texts(), r.Location())
	}
	if got := tt.OpenedURLs(); !slices.Equal(got, []string{"https://example.com"}) {
		t.Errorf("opened %q", got)
	}
	if !tt.HasText("Note 1") || !slices.Contains(tt.Texts(), "Note 1") || r.Title() != "Note 1" {
		t.Errorf("the title follows the page: %q", r.Title())
	}
	tt.Click("Next 1")
	tt.Click("Next 2")
	if note != "3" {
		t.Fatalf("two relative links: note %q", note)
	}
	// The keys and the buttons go back and forward, to the pages kept.
	before := made
	tt.Key(backKey())
	if note != "2" || !tt.HasText("Note 2") || tt.HasText("Note 3") {
		t.Fatalf("back: note %q, shows %q", note, tt.Texts())
	}
	tt.Key(0, KeyBack)
	if note != "1" {
		t.Fatalf("the back button of a mouse: note %q", note)
	}
	tt.Key(forwardKey())
	tt.Key(0, KeyForward)
	if note != "3" || r.CanGoForward() {
		t.Fatalf("forward twice: note %q", note)
	}
	tt.Click("Back")
	if note != "2" {
		t.Fatalf("the Back button: note %q", note)
	}
	tt.Click("Forward")
	if note != "3" {
		t.Fatalf("the Forward button: note %q", note)
	}
	if made != before {
		t.Errorf("going through the history made %d pages, want those kept", made-before)
	}
	// A right click lists the pages before, the nearest first.
	tt.RightClick("Back")
	if got := tt.Menu(); !slices.Equal(got, []string{"Note 2", "Note 1", "Home"}) {
		t.Fatalf("the Back button's menu: %q", got)
	}
	if err := tt.ChooseMenuItem("Home"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Welcome") || r.CanGoBack() {
		t.Fatalf("back home: %q", tt.Texts())
	}
	tt.RightClick("Forward")
	if got := tt.Menu(); !slices.Equal(got, []string{"Note 1", "Note 2", "Note 3"}) {
		t.Fatalf("the Forward button's menu: %q", got)
	}
	tt.Key(0, KeyEscape)
	acc := tt.Access()
	if n := accessNode(t, acc, platform.RoleButton, "Back"); n.States&platform.AccessDisabled == 0 {
		t.Error("Back is not disabled at the start of the history")
	}
	if n := accessNode(t, acc, platform.RoleButton, "Forward"); n.States&platform.AccessDisabled != 0 {
		t.Error("Forward is disabled with pages after")
	}
	accessNode(t, acc, platform.RoleGroup, "Home")
	// Pages change from outside a handler, as after a menu item.
	r.Push("/nowhere")
	tt.Frame()
	if !tt.HasText("Not found") || tt.HasText("Welcome") {
		t.Errorf("a push outside a handler shows %q", tt.Texts())
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Errorf("untracked reads: %q", got)
	}
}

func TestRouterKeepsPages(t *testing.T) {
	r := NewRouter("/list")
	var scroll Element
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/list"):
				count := NewSignal(0)
				scroll = ScrollView().Label("list").Children(func() {
					for i := range 50 {
						Textf("Row %d", i)
					}
				})
				Button(func() string { return fmt.Sprintf("Clicked %d", count.Get()) }).
					OnClick(func() { count.Update(func(n int) int { return n + 1 }) })
			default:
				Text("Page " + rt.Path())
			}
		})
	}, 400, 300)
	scrollY := func() float32 { return tt.e.x(scroll.id).scrollY }
	tt.Scroll(Point{100, 100}, 0, 300)
	tt.Click("Clicked 0")
	if scrollY() != 300 || !tt.HasText("Clicked 1") {
		t.Fatalf("scrolled to %v, %q", scrollY(), tt.Texts())
	}
	// Away and back: the page is as it was.
	r.Push("/other")
	tt.Frame()
	if tt.HasText("Clicked 1") || !tt.HasText("Page /other") {
		t.Fatalf("away: %q", tt.Texts())
	}
	r.Back()
	tt.Frame()
	if scrollY() != 300 || !tt.HasText("Clicked 1") || tt.HasText("Page /other") {
		t.Fatalf("back, scrolled to %v, %q", scrollY(), tt.Texts())
	}
	// More than ten pages away, it is too far to keep.
	for i := range keptPages + 1 {
		r.Push(fmt.Sprintf("/p/%d", i))
		tt.Frame()
	}
	if scroll.Valid() || len(r.live) != keptPages+1 {
		t.Errorf("a page far away is kept: %d pages", len(r.live))
	}
	r.Go(-(keptPages + 1))
	tt.Frame()
	if scrollY() != 0 || !tt.HasText("Clicked 0") {
		t.Fatalf("far back, scrolled to %v, %q", scrollY(), tt.Texts())
	}
	// A page replaced is gone.
	tt.Click("Clicked 0")
	r.Replace("/elsewhere")
	tt.Frame()
	r.Replace("/list")
	tt.Frame()
	if !tt.HasText("Clicked 0") {
		t.Fatalf("a page replaced kept its state: %q", tt.Texts())
	}
}

func TestRouterFocus(t *testing.T) {
	r := NewRouter("/")
	r.Transition = PageNone // pages show at once, to click at once
	name := NewSignal("")
	tt := NewTester(func() {
		Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
			Column().Children(func() {
				Button("Open settings").OnClick(func() { r.Push("/settings") })
			})
			r.View(func(rt *Route) {
				switch {
				case rt.Match("/"):
					rt.Title("Home")
					Button("First")
					Link("Profile", "/profile")
				case rt.Match("/profile"):
					rt.Title("Your profile")
					TextInput(name).Label("Name").Focus()
				case rt.Match("/settings"):
					rt.Title("Settings")
					Button("Reset")
					Link("Fonts", "fonts")
				case rt.Match("/fonts"):
					rt.Title("Font settings")
					Button("Bigger")
				}
			})
		})
	}, 500, 300)
	// A link in the page: the focus goes into the new page, to the field
	// that takes it there.
	tt.Click("First")
	tt.Key(0, KeyTab)
	if !focused(tt, "Profile") {
		t.Fatal("Tab did not reach the link")
	}
	tt.Key(0, KeyEnter)
	tt.Type("Ada")
	if name.Peek() != "Ada" {
		t.Fatalf("the new page's field did not take the focus: %q", name.Peek())
	}
	// Back, the focus is where it was; forward, where it was there.
	tt.Key(0, KeyBack)
	if !focused(tt, "Profile") {
		t.Fatal("back, the focus is not on the link")
	}
	tt.Key(0, KeyForward)
	tt.Type("!")
	if name.Peek() != "Ada!" {
		t.Fatalf("forward, the field does not have the focus: %q", name.Peek())
	}
	tt.Key(backKey())
	// A button outside: the focus stays on it.
	tt.Click("Open settings")
	if !focused(tt, "Open settings") || !tt.HasText("Reset") {
		t.Fatal("the button outside lost the focus")
	}
	tt.Click("Reset")
	tt.Key(backKey())
	if !focused(tt, "Profile") {
		t.Fatal("back to Home, the focus is not on the link it left from")
	}
	tt.Key(forwardKey())
	if !focused(tt, "Reset") {
		t.Fatal("forward, the focus is not on Reset")
	}
	// To a page whose elements do not take the focus, it goes to the page,
	// which Tab goes into, and Shift+Tab past.
	tt.Key(0, KeyTab)
	tt.Key(0, KeyEnter)
	if f := tt.e.focused; f == 0 || tt.e.ext[f] == nil || tt.e.ext[f].label != "Font settings" {
		t.Fatal("the focus is not on the new page")
	}
	tt.Key(0, KeyTab)
	if !focused(tt, "Bigger") {
		t.Fatal("Tab from the page did not go into it")
	}
	tt.Key(Shift, KeyTab)
	if !focused(tt, "Open settings") {
		t.Fatal("Shift+Tab did not go past the page")
	}
	accessNode(t, tt.Access(), platform.RoleGroup, "Font settings")
}

func TestRouterLayouts(t *testing.T) {
	r := NewRouter("/settings/general")
	layouts, general, fonts := 0, 0, 0
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/settings/{section...}"):
				layouts++
				rt.Title("Settings")
				count := NewSignal(0)
				Button(func() string { return fmt.Sprintf("Layout %d", count.Get()) }).
					OnClick(func() { count.Update(func(n int) int { return n + 1 }) })
				Link("To fonts", "/settings/fonts")
				rt.View(func(in *Route) {
					switch {
					case in.Match("/general"):
						general++
						in.Title("General")
						Text("General page")
					case in.Match("/{name}"):
						fonts++
						in.Title("Section " + in.Param("name"))
						Text("Section " + in.Param("name") + " of " + in.Path())
					}
				})
			default:
				Text("Elsewhere")
			}
		})
	}, 400, 300)
	tt.Click("Layout 0")
	tt.Click("To fonts")
	if !tt.HasText("Section fonts of /fonts") || tt.HasText("General page") || !tt.HasText("Layout 1") {
		t.Fatalf("inside the layout: %q", tt.Texts())
	}
	if layouts != 1 || r.Title() != "Section fonts" {
		t.Errorf("made the layout %d times, titled %q", layouts, r.Title())
	}
	r.Back()
	tt.Frame()
	if !tt.HasText("General page") || general != 1 || fonts != 1 {
		t.Errorf("back: %q, general made %d times, fonts %d", tt.Texts(), general, fonts)
	}
	r.Push("/about")
	tt.Frame()
	r.Back()
	tt.Frame()
	if !tt.HasText("General page") || !tt.HasText("Layout 1") || layouts != 1 {
		t.Errorf("back into the layout: %q, made %d times", tt.Texts(), layouts)
	}
	// A query is the same page, which follows it.
	q := ""
	r2 := NewRouter("/search?q=a")
	made := 0
	tt = NewTester(func() {
		r2.View(func(rt *Route) {
			made++
			Text(func() string { q = rt.Query("q"); return "Searching " + q })
		})
	}, 300, 200)
	r2.Replace("?q=b")
	tt.Frame()
	if !tt.HasText("Searching b") || made != 1 {
		t.Errorf("another query: %q, made %d pages", tt.Texts(), made)
	}
}

// Showing a page lays out and paints what the router shows, not what is
// beside it.
func TestRouterSwitchBudget(t *testing.T) {
	r := NewRouter("/a")
	tt := NewTester(func() {
		Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
			Column().Style(style.Width(150)).Children(func() {
				for i := range 200 {
					Textf("Item %d", i)
				}
			})
			r.View(func(rt *Route) {
				for i := range 5 {
					Textf("%s %d", rt.Path(), i)
				}
			})
		})
	}, 600, 400)
	r.Push("/b")
	tt.Frame()
	before := tt.Stats()
	r.Back()
	tt.Frame()
	d := diff(tt.Stats(), before)
	// The page's texts break their lines again, twice: a row measures a
	// child that grows at its own width, then at the width it gives it.
	// The page, fading in, paints into its layer, and again flat where
	// nothing in it overlaps, as one system's fonts have it (group.go).
	// The 200 items beside it are not measured, nor painted.
	if d.Made != 0 || d.Shaped > 10 || d.Measured > 20 || d.Arranged > 10 || d.Painted > 21 {
		t.Errorf("back to a page kept: %+v, want only the router's box and its ancestors", d)
	}
	before = tt.Stats()
	r.Push("/c")
	tt.Frame()
	d = diff(tt.Stats(), before)
	if d.Made > 8 || d.Shaped > 15 || d.Measured > 20 || d.Painted > 21 {
		t.Errorf("to a new page: %+v, want only the page's nodes", d)
	}
}

// TestRouterHiddenPagesWait checks that the pages a router keeps hidden
// run their bindings but lay out nothing until they show again (#3465).
func TestRouterHiddenPagesWait(t *testing.T) {
	for _, tr := range []PageTransition{PageNone, PageAuto} {
		r := NewRouter("/a")
		r.Transition = tr
		word := NewSignal("x")
		tt := NewTester(func() {
			r.View(func(rt *Route) {
				p := rt.Path()
				for i := range 20 {
					Text(func() string { return fmt.Sprintf("%s %d %s", p, i, word.Get()) })
				}
			})
		}, 300, 800)
		r.Push("/b")
		tt.Advance(2 * time.Second)
		before := tt.Stats()
		word.Set("a much longer word")
		tt.Frame()
		after := tt.Stats()
		if m, s := after.Measured-before.Measured, after.Shaped-before.Shaped; m != 20 || s != 20 {
			t.Errorf("transition %v: measured %d, shaped %d texts, want the 20 shown", tr, m, s)
		}
		// Shown again, the page is laid out as its texts are now.
		r.Back()
		tt.Advance(2 * time.Second)
		rect, ok := tt.Find("/a 3 a much longer word")
		if !ok || rect.W < 100 {
			t.Errorf("transition %v: back, the text is at %v (%v)", tr, rect, ok)
		}
		tt.Close()
	}
}
