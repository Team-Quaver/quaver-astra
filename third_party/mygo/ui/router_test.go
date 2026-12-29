package ui

import (
	"fmt"
	"maps"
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
	// The history holds its last entries.
	for i := range 150 {
		r.Push(fmt.Sprintf("/n/%d", i))
	}
	r.Go(-1000)
	if len(r.entries) != maxHistory || r.Location() != fmt.Sprintf("/n/%d", 150-maxHistory) {
		t.Errorf("%d entries, the first %q", len(r.entries), r.Location())
	}
}

func TestRouterReset(t *testing.T) {
	r := NewRouter("/start")
	r.Push("/notes/42")
	r.Push("/end")
	r.Back()
	r.ReplaceForward("43")
	if !r.CanGoBack() || !r.CanGoForward() {
		t.Fatal("ReplaceForward lost the surrounding history")
	}
	r.Reset("44?tab=info")
	if r.Location() != "/notes/44?tab=info" || r.CanGoBack() || r.CanGoForward() {
		t.Fatalf("reset at %q, back %v, forward %v", r.Location(), r.CanGoBack(), r.CanGoForward())
	}
	page := r.pageAt(r.current(), 0)
	r.Push("/more")
	r.Back()
	r.Reset("?tab=edit")
	if r.Query("tab") != "edit" || r.pageAt(r.current(), 0) != page || r.CanGoForward() {
		t.Error("resetting the query should keep the page alone")
	}
}

func TestRouterResetBeforeNavigate(t *testing.T) {
	r := NewRouter("/start")
	r.Push("/notes/42")
	r.Push("/end")
	r.Back()
	cur := r.current()
	var asked []NavigationEvent
	r.BeforeNavigate = func(ev NavigationEvent) bool {
		asked = append(asked, ev)
		return false
	}
	r.Reset("/bad%zz")
	r.Reset("../home")
	want := []NavigationEvent{{"/notes/42", "/home", NavigateReplace}}
	if !slices.Equal(asked, want) || r.current() != cur || !r.CanGoBack() || !r.CanGoForward() {
		t.Fatalf("refused reset at %q, asked %+v", r.Location(), asked)
	}
	r.BeforeNavigate = func(NavigationEvent) bool {
		r.Replace("/login")
		return true
	}
	r.Reset("/home")
	if r.Location() != "/login" || !r.CanGoBack() || !r.CanGoForward() {
		t.Fatal("reset overrode a redirect")
	}
	// Staying on the page forgets both sides without asking again.
	cur = r.current()
	r.BeforeNavigate = func(NavigationEvent) bool { t.Fatal("asked about the current page"); return false }
	r.Reset("/login")
	if r.current() != cur || r.CanGoBack() || r.CanGoForward() {
		t.Fatal("reset to the current location should keep only that entry")
	}
}

func TestRouterResetDropsClearedPages(t *testing.T) {
	r := NewRouter("/start")
	r.Transition = PageSlide
	mounted := map[string]Element{}
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			if rt.Match("/settings/{section...}") {
				mounted["/settings"] = rt.Page()
				OnCleanup(Current().After(time.Hour, func() {}))
				rt.View(func(in *Route) {
					mounted["/settings"+in.Path()] = in.Page()
					OnCleanup(Current().After(time.Hour, func() {}))
					Text(in.Location)
				})
				return
			}
			mounted[rt.Path()] = rt.Page()
			OnCleanup(Current().After(time.Hour, func() {}))
			Text(rt.Location)
		})
	}, 400, 300)
	defer tt.Close()

	// Resetting to the current location drops pages on both sides while keeping it.
	r.Push("/notes/42")
	tt.Advance(time.Second)
	r.Push("/end")
	tt.Advance(time.Second)
	r.Back()
	tt.Advance(time.Second)
	cur := mounted["/notes/42"]
	r.Reset("/notes/42")
	tt.Frame()
	if !cur.Valid() || mounted["/start"].Valid() || mounted["/end"].Valid() || tt.Timers() != 1 {
		t.Fatalf("reset current: cur=%v start=%v end=%v timers=%d", cur.Valid(), mounted["/start"].Valid(), mounted["/end"].Valid(), tt.Timers())
	}

	// Resetting the query on the same path keeps the page and drops cleared history.
	r.Push("/more")
	tt.Advance(time.Second)
	r.Back()
	tt.Advance(time.Second)
	r.Reset("?tab=edit")
	tt.Frame()
	if !cur.Valid() || mounted["/more"].Valid() || tt.Timers() != 1 || !tt.HasExactText("/notes/42?tab=edit") {
		t.Fatalf("reset query: cur=%v more=%v timers=%d texts=%q", cur.Valid(), mounted["/more"].Valid(), tt.Timers(), tt.Texts())
	}

	// Resetting to the current location during a back-swipe peek ends the peek and drops the previewed page.
	r.Push("/next")
	tt.Advance(time.Second)
	g := r.BeginBack()
	g.Update(0.6)
	tt.Frame()
	r.Reset("/next")
	tt.Frame()
	if r.views[0].peek != nil || mounted["/notes/42"].Valid() || !mounted["/next"].Valid() || shownX(tt, "/next") != 0 || tt.Timers() != 1 {
		t.Fatalf("reset during peek: peek=%v prev=%v next=%v x=%v timers=%d",
			r.views[0].peek != nil, mounted["/notes/42"].Valid(), mounted["/next"].Valid(), shownX(tt, "/next"), tt.Timers())
	}
	g.Finish()
	g.Cancel()

	// Resetting inside a shared layout drops outer and inner pages no longer in history.
	r.Push("/settings/general")
	tt.Advance(time.Second)
	r.Push("/settings/fonts")
	tt.Advance(time.Second)
	layout, fonts := mounted["/settings"], mounted["/settings/fonts"]
	r.Reset("/settings/fonts")
	tt.Frame()
	if !layout.Valid() || !fonts.Valid() || mounted["/next"].Valid() || mounted["/settings/general"].Valid() || tt.Timers() != 2 {
		t.Fatalf("reset inside layout: layout=%v fonts=%v next=%v general=%v timers=%d",
			layout.Valid(), fonts.Valid(), mounted["/next"].Valid(), mounted["/settings/general"].Valid(), tt.Timers())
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
	acc := tt.accessTree()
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
	scrollY := func() float32 { return tt.e.x(scroll.id).scroll.scrollY }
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
	for i := range 10 {
		r.Push(fmt.Sprintf("/p/%d", i))
		tt.Frame()
	}
	if !scroll.Valid() {
		t.Fatal("the tenth page back was dropped")
	}
	r.Push("/far")
	tt.Frame()
	if scroll.Valid() {
		t.Error("the eleventh page back was kept")
	}
	r.Go(-11)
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

// MaxKeepAlive keeps the pages nearest the one shown among those mounted,
// before it first.
func TestRouterMaxKeepAlive(t *testing.T) {
	r := NewRouter("/a")
	r.Transition = PageNone
	r.MaxKeepAlive = 2
	made := map[string]int{}
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			p := rt.Path()
			made[p]++
			OnCleanup(func() { delete(made, p) })
			Text(p)
		})
	}, 400, 300)
	defer tt.Close()
	check := func(want ...string) {
		t.Helper()
		tt.Frame()
		if got := slices.Sorted(maps.Keys(made)); !slices.Equal(got, want) {
			t.Errorf("at %s, %q are mounted, want %q", r.Path(), got, want)
		}
	}
	r.Push("/b")
	r.Push("/c")
	check("/a", "/b", "/c")
	r.Push("/d")
	check("/b", "/c", "/d")
	// Nothing is made ahead: /a, not mounted, takes no room from /d.
	r.Go(-2)
	check("/b", "/c", "/d")
	r.Back()
	check("/a", "/b", "/c")
	r.MaxKeepAlive = -1
	r.Forward()
	check("/b")
}

// Pages that opted out are not kept, so they take no room from those that are.
func TestRouterKeepAliveTakesNoRoom(t *testing.T) {
	for _, limit := range []int{0, 2} {
		r := NewRouter("/")
		r.Transition = PageNone
		r.MaxKeepAlive = limit
		var home Element
		tt := NewTester(func() {
			r.View(func(rt *Route) {
				if rt.Match("/") {
					home = rt.Page()
				} else {
					rt.KeepAlive(false)
				}
				Text(rt.Path())
			})
		}, 400, 300)
		for i := range 12 {
			r.Push(fmt.Sprintf("/edit/%d", i))
			tt.Frame()
		}
		if !home.Valid() {
			t.Errorf("limit %d: pages that opted out pushed home out", limit)
		}
		tt.Close()
	}
}

func TestRouterKeepAlive(t *testing.T) {
	r := NewRouter("/")
	r.Transition = PageNone
	var home, edit Element
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			switch rt.Path() {
			case "/":
				home = rt.Page()
			case "/edit":
				rt.KeepAlive(false)
				edit = rt.Page()
			}
			Text(rt.Path())
		})
	}, 400, 300)
	defer tt.Close()
	r.Push("/edit")
	first := edit
	r.Push("?tab=2")
	if !first.Valid() {
		t.Fatal("a query change dropped the page")
	}
	r.Replace("/saved")
	if first.Valid() || !home.Valid() {
		t.Fatal("replacing the second entry should drop only the editor")
	}
	r.Back()
	tt.Frame()
	if !edit.Valid() || !tt.HasText("/edit") {
		t.Fatalf("back to the editor: %q", tt.Texts())
	}
	r.Back()
	if edit.Valid() || !home.Valid() {
		t.Fatal("going back should drop the editor and keep home")
	}
}

func TestRouterKeepAliveInsideLayout(t *testing.T) {
	r := NewRouter("/settings/edit")
	r.Transition = PageSlide
	var layout, edit Element
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			if rt.Match("/settings/{section...}") {
				layout = rt.Page()
				rt.View(func(in *Route) {
					in.KeepAlive(false)
					edit = Text(in.Path())
				})
			}
		})
	}, 400, 300)
	defer tt.Close()
	r.Push("/about")
	tt.Frame()
	if !tt.HasText("/edit") {
		t.Fatal("the editor disappeared during the layout's slide")
	}
	tt.Advance(slideTime)
	if !layout.Valid() || edit.Valid() {
		t.Fatal("only the layout should stay mounted")
	}
	r.Back()
	tt.Advance(slideTime)
	if !tt.HasText("/edit") {
		t.Fatal("the editor did not return with its layout")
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
	accessNode(t, tt.accessTree(), platform.RoleGroup, "Font settings")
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

// The Back button's menu names the pages that went by their titles.
func TestRouterMenuTitlesOfDroppedPages(t *testing.T) {
	r := NewRouter("/settings/a")
	r.Transition = PageNone
	r.MaxKeepAlive = -1
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			if rt.Match("/settings/{section...}") {
				rt.Title("Settings")
				rt.View(func(in *Route) { in.Title("Section " + in.Path()) })
				return
			}
			rt.Title("Page " + rt.Path())
		})
	}, 400, 300)
	defer tt.Close()
	r.Push("/settings/b")
	r.Push("/x")
	r.Push("/y")
	tt.Frame()
	for i, want := range []string{"Section /a", "Section /b", "Page /x", "Page /y"} {
		if got := r.peekTitle(r.entries[i]); got != want {
			t.Errorf("entry %d is %q, want %q", i, got, want)
		}
	}
}

func TestRouteActive(t *testing.T) {
	r := NewRouter("/a")
	r.Transition = PageNone
	var states []*Signal[bool]
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			active := NewSignal(false)
			states = append(states, active)
			Watch(rt.Active, func(on, _ bool) { active.Set(on) })
			Text(func() string {
				if rt.Active() {
					return "active " + rt.Path()
				}
				return "idle " + rt.Path()
			})
		})
	}, 400, 300)
	defer tt.Close()

	if len(states) != 1 || !states[0].Peek() || !tt.HasText("active /a") {
		t.Fatalf("initial: %d pages, active=%v, texts=%q", len(states), states[0].Peek(), tt.Texts())
	}
	r.Push("/b")
	tt.Frame()
	if len(states) != 2 || states[0].Peek() || !states[1].Peek() || !tt.HasText("active /b") {
		t.Fatalf("after push /b: %d pages, states=[%v %v], texts=%q", len(states), states[0].Peek(), states[1].Peek(), tt.Texts())
	}
	// Re-entering /a creates a second routePage instance; only the foreground one is active.
	r.Push("/a")
	tt.Frame()
	if len(states) != 3 || states[0].Peek() || states[1].Peek() || !states[2].Peek() {
		t.Fatalf("after second /a: states=[%v %v %v]", states[0].Peek(), states[1].Peek(), states[2].Peek())
	}
	r.Go(-2)
	tt.Frame()
	if !states[0].Peek() || states[1].Peek() || states[2].Peek() {
		t.Fatalf("after Go(-2) to first /a: states=[%v %v %v]", states[0].Peek(), states[1].Peek(), states[2].Peek())
	}

	// Peeking a newly constructed (evicted) previous page keeps it inactive until Finish.
	rPeek := NewRouter("/p0")
	var peekActive []bool
	ttPeek := NewTester(func() {
		rPeek.View(func(rt *Route) {
			if rt.Match("/p0") {
				Effect(func() { peekActive = append(peekActive, rt.Active()) })
			}
			Text("page " + rt.Path())
		})
	}, 400, 300)
	defer ttPeek.Close()
	for i := 1; i <= keptPages+1; i++ {
		rPeek.Push(fmt.Sprintf("/p%d", i))
		ttPeek.Advance(time.Second)
	}
	// Go back until /p1 is shown while /p0 is still evicted, then peek /p0.
	rPeek.Go(-keptPages)
	ttPeek.Advance(time.Second)
	peekActive = nil
	gp := rPeek.BeginBack()
	gp.Update(0.5)
	ttPeek.Frame()
	if len(peekActive) != 1 || peekActive[0] {
		t.Fatalf("peeking evicted /p0 reported active=%v, want [false]", peekActive)
	}
	gp.Cancel()
	ttPeek.Advance(time.Second)
	if len(peekActive) != 1 || peekActive[0] {
		t.Fatalf("after Cancel, evicted /p0 active=%v, want [false]", peekActive)
	}
	gp = rPeek.BeginBack()
	gp.Finish()
	ttPeek.Advance(time.Second)
	if len(peekActive) != 2 || !peekActive[1] {
		t.Fatalf("after Finish, /p0 active=%v, want [false true]", peekActive)
	}

	// Nested Route.View layout cascading (including 3-level nesting).
	r2 := NewRouter("/org/acme/settings/general")
	r2.Transition = PageNone
	var (
		orgActive, settingsActive, generalActive, fontsActive bool
		orgRuns, settingsRuns, generalRuns, fontsRuns         int
	)
	tt2 := NewTester(func() {
		r2.View(func(rt *Route) {
			switch {
			case rt.Match("/org/{id}/{rest...}"):
				Effect(func() { orgRuns++; orgActive = rt.Active() })
				Text("Org " + rt.Param("id"))
				rt.View(func(mid *Route) {
					switch {
					case mid.Match("/settings/{section...}"):
						Effect(func() { settingsRuns++; settingsActive = mid.Active() })
						Text("Settings")
						mid.View(func(in *Route) {
							switch {
							case in.Match("/general"):
								Effect(func() { generalRuns++; generalActive = in.Active() })
								Text("General")
							case in.Match("/fonts"):
								Effect(func() { fontsRuns++; fontsActive = in.Active() })
								Text("Fonts")
							}
						})
					default:
						Text("Org Home")
					}
				})
			default:
				Text("Outside")
			}
		})
	}, 400, 300)
	defer tt2.Close()

	if !orgActive || !settingsActive || !generalActive {
		t.Fatalf("initial nested active: org=%v settings=%v general=%v", orgActive, settingsActive, generalActive)
	}

	// Switch inner page inside same layouts: layouts stay active without re-running.
	orgRunsBefore, settingsRunsBefore := orgRuns, settingsRuns
	r2.Push("/org/acme/settings/fonts")
	tt2.Frame()
	if !orgActive || !settingsActive || generalActive || !fontsActive {
		t.Fatalf("inner switch: org=%v settings=%v general=%v fonts=%v", orgActive, settingsActive, generalActive, fontsActive)
	}
	if orgRuns != orgRunsBefore || settingsRuns != settingsRunsBefore {
		t.Errorf("layouts re-ran on inner switch: orgRuns %d->%d, settingsRuns %d->%d", orgRunsBefore, orgRuns, settingsRunsBefore, settingsRuns)
	}

	// Leave outer /org layout: outer, middle, and current inner page all become inactive.
	// Already-inactive sibling (general) must not spuriously re-run.
	generalRunsBefore := generalRuns
	r2.Push("/outside")
	tt2.Frame()
	if orgActive || settingsActive || generalActive || fontsActive {
		t.Fatalf("outside layout: org=%v settings=%v general=%v fonts=%v, want all false", orgActive, settingsActive, generalActive, fontsActive)
	}
	if generalRuns != generalRunsBefore {
		t.Errorf("inactive sibling general re-ran %d times when outer layout hid", generalRuns-generalRunsBefore)
	}

	// Return via Back: layouts and /fonts recover active=true, while /general remains false.
	r2.Back()
	tt2.Frame()
	if !orgActive || !settingsActive || generalActive || !fontsActive {
		t.Fatalf("back to layout: org=%v settings=%v general=%v fonts=%v", orgActive, settingsActive, generalActive, fontsActive)
	}

	for _, check := range []*Tester{tt, ttPeek, tt2} {
		if got := check.Untracked(); len(got) != 0 {
			t.Errorf("untracked reads: %q", got)
		}
		if got := check.OwnedWrites(); len(got) != 0 {
			t.Errorf("owned writes: %q", got)
		}
		if got := check.StaticEffects(); len(got) != 0 {
			t.Errorf("static effects: %q", got)
		}
		if n := check.Timers(); n != 0 {
			t.Errorf("timers left running: %d", n)
		}
	}
}

func TestRouteActiveNoOverlapAndNoFalseWake(t *testing.T) {
	// 1. Deactivate outgoing page before mounting incoming page so synchronous
	// first-run effects never observe two pages active simultaneously.
	rOverlap := NewRouter("/a")
	rOverlap.Transition = PageNone
	var first *Route
	overlaps := 0
	ttOverlap := NewTester(func() {
		rOverlap.View(func(rt *Route) {
			if rt.Match("/a") {
				first = rt
			} else {
				Effect(func() {
					if rt.Active() && first.Active() {
						overlaps++
					}
				})
			}
			Text(rt.Path())
		})
	}, 400, 300)
	defer ttOverlap.Close()
	rOverlap.Push("/b")
	ttOverlap.Frame()
	if overlaps != 0 {
		t.Fatalf("simultaneous active pages observed %d times", overlaps)
	}

	// 2. Jumping directly from /outside to /settings/p0 (both normal and after
	// peekStart+Finish on an evicted /settings/a) must never wake /settings/a or flash true.
	for _, peekEvicted := range []bool{false, true} {
		r := NewRouter("/settings/p0")
		r.Transition = PageAuto
		var aStates []bool
		tt := NewTester(func() {
			r.View(func(rt *Route) {
				if rt.Match("/settings/{rest...}") {
					rt.View(func(in *Route) {
						if in.Match("/a") {
							Effect(func() { aStates = append(aStates, in.Active()) })
						}
						Text("in " + in.Path())
					})
				} else {
					Text("out " + rt.Path())
				}
			})
		}, 400, 300)
		r.Push("/settings/a")
		tt.Advance(time.Second)
		if peekEvicted {
			for i := range keptPages + 1 {
				r.Push(fmt.Sprintf("/settings/k%d", i))
				tt.Advance(time.Second)
			}
			r.Go(-keptPages)
			tt.Advance(time.Second)
			aStates = nil
			g := r.BeginBack()
			g.Update(0.7)
			tt.Frame()
			g.Finish()
			tt.Advance(time.Second)
		}
		r.Push("/outside")
		tt.Advance(time.Second)
		runsBefore := len(aStates)
		aStates = nil
		r.Go(-2)
		tt.Advance(time.Second)
		if len(aStates) != 0 || (peekEvicted && runsBefore == 0) {
			t.Fatalf("peekEvicted=%v: /settings/a woke on /outside -> /settings/p0: states=%v (runsBefore=%d)",
				peekEvicted, aStates, runsBefore)
		}
		tt.Close()
	}

	// 3. Recreating an evicted layout during peekStart activates parent before child
	// (including when Router.View is mounted inside DynamicOn).
	for _, dyn := range []bool{true, false} {
		r := NewRouter("/s/a")
		var violations []string
		var outer, inner *Route
		show := func() {
			r.View(func(rt *Route) {
				if rt.Match("/s/{rest...}") {
					outer = rt
					rt.View(func(in *Route) {
						inner = in
						Effect(func() {
							if in.Active() && !rt.Active() {
								violations = append(violations, in.Location()+" active while parent inactive")
							}
						})
						Text(in.Location)
					})
				} else {
					Text(rt.Path())
				}
			})
		}
		tt := NewTester(func() {
			if dyn {
				DynamicOn(NewSignal(1).Get, func(int) { show() })
			} else {
				show()
			}
		}, 400, 300)
		for i := range keptPages + 1 {
			r.Push(fmt.Sprintf("/p%d", i))
			tt.Advance(time.Second)
		}
		r.Go(-keptPages)
		tt.Advance(time.Second)
		g := r.BeginBack()
		g.Update(0.5)
		tt.Frame()
		g.Finish()
		tt.Advance(time.Second)
		if len(violations) != 0 || !outer.Active() || !inner.Active() {
			t.Fatalf("dyn=%v: violations=%v final active=(%v, %v)", dyn, violations, outer.Active(), inner.Active())
		}
		tt.Close()
	}
}

// TestRouteActiveBetweenLayouts checks that a page inside a layout goes
// inactive with it, before the page inside the next layout is made.
func TestRouteActiveBetweenLayouts(t *testing.T) {
	r := NewRouter("/s/a")
	r.Transition = PageNone
	var inner []*Route
	var seen []string
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			if !rt.Match("/s/{rest...}") && !rt.Match("/t/{rest...}") {
				t.Errorf("no layout for %s", rt.Path())
				return
			}
			rt.View(func(in *Route) {
				inner = append(inner, in)
				Effect(func() {
					if !in.Active() {
						return
					}
					for _, o := range inner {
						if o != in && Untrack(o.Active) {
							seen = append(seen, Untrack(o.Location)+" with "+Untrack(in.Location))
						}
					}
				})
				Text(in.Location)
			})
		})
	}, 400, 300)
	defer tt.Close()
	r.Push("/t/b")
	tt.Frame()
	r.Back()
	tt.Frame()
	if len(seen) != 0 {
		t.Errorf("active at once: %q", seen)
	}
	if len(inner) != 2 || !inner[0].Active() || inner[1].Active() {
		t.Errorf("after going back: %d inner pages, want the first of 2 active", len(inner))
	}
}

func TestRouteLocation(t *testing.T) {
	r := NewRouter("/search?tag=a&tag=b&q=go")
	r.Transition = PageNone
	var (
		searchLocs []string
		searchRuns int
		innerPath  string
		innerLocs  []string
		innerRuns  int
		made       int
	)
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/search"):
				made++
				Effect(func() {
					searchRuns++
					searchLocs = append(searchLocs, rt.Location())
				})
				Text(rt.Location)
			case rt.Match("/settings/{section...}"):
				rt.View(func(in *Route) {
					innerPath = in.Path()
					Effect(func() {
						innerRuns++
						innerLocs = append(innerLocs, in.Location())
					})
					Text(in.Location)
				})
			default:
				Text("Other " + rt.Path())
			}
		})
	}, 400, 300)
	defer tt.Close()

	if made != 1 || searchRuns != 1 || !slices.Equal(searchLocs, []string{"/search?tag=a&tag=b&q=go"}) {
		t.Fatalf("initial: made=%d runs=%d locs=%q", made, searchRuns, searchLocs)
	}
	if !tt.HasExactText("/search?tag=a&tag=b&q=go") {
		t.Fatalf("missing location text: %q", tt.Texts())
	}

	// Same path with different multi-value query reuses the page and updates Location.
	r.Replace("?tag=c&tag=d")
	tt.Frame()
	if made != 1 || searchRuns != 2 || searchLocs[1] != "/search?tag=c&tag=d" {
		t.Fatalf("after Replace query: made=%d runs=%d locs=%q", made, searchRuns, searchLocs)
	}

	// Navigating to unrelated pages keeps /search hidden without recomputing its Location effect.
	runsBefore := searchRuns
	r.Push("/other")
	tt.Frame()
	r.Push("/third")
	tt.Frame()
	if searchRuns != runsBefore {
		t.Fatalf("hidden /search recomputed %d times on unrelated navigation", searchRuns-runsBefore)
	}

	// Nested Route.View preserves full location while Route.Path returns remainder.
	r.Push("/settings/general?tab=x&tab=y")
	tt.Frame()
	if innerPath != "/general" || !slices.Equal(innerLocs, []string{"/settings/general?tab=x&tab=y"}) {
		t.Fatalf("nested: path=%q locs=%q", innerPath, innerLocs)
	}
	innerRunsBefore := innerRuns
	r.Push("/away")
	tt.Frame()
	if innerRuns != innerRunsBefore || searchRuns != runsBefore {
		t.Fatalf("hidden pages recomputed on /away: inner %d->%d, search %d->%d", innerRunsBefore, innerRuns, runsBefore, searchRuns)
	}

	if got := tt.Untracked(); len(got) != 0 {
		t.Errorf("untracked reads: %q", got)
	}
	if got := tt.OwnedWrites(); len(got) != 0 {
		t.Errorf("owned writes: %q", got)
	}
	if got := tt.StaticEffects(); len(got) != 0 {
		t.Errorf("static effects: %q", got)
	}
	if n := tt.Timers(); n != 0 {
		t.Errorf("timers left running: %d", n)
	}
}

// TestRouterHiddenPageNestedLayout: what changed in a fixed-size box of a
// hidden page, inside others that did not, is laid out as the page shows
// again: a card that lost a row has no room for it.
func TestRouterHiddenPageNestedLayout(t *testing.T) {
	for _, tr := range []PageTransition{PageNone, PageAuto} {
		r := NewRouter("/a")
		r.Transition = tr
		more := NewSignal(true)
		var card Element
		tt := NewTester(func() {
			r.View(func(rt *Route) {
				if rt.Path() != "/a" {
					return
				}
				Column().Style(style.Grow(1)).Children(func() {
					card = Column().Style(style.Padding(6))
					card.Children(func() {
						Show(more, func() { Box().Style(style.Size(20)) })
					})
				})
			})
		}, 300, 300)
		for _, on := range []bool{false, true} {
			r.Push("/b")
			tt.Advance(2 * time.Second)
			more.Set(on)
			tt.Frame()
			r.Back()
			tt.Advance(2 * time.Second)
			want := float32(12)
			if on {
				want = 32
			}
			if h := card.Bounds().H; h != want {
				t.Errorf("transition %v, the row shown %v: back, the card is %v high, want %v", tr, on, h, want)
			}
		}
		tt.Close()
	}
}

// TestHiddenNestedLayout: the same in elements hidden with Hidden, one
// inside the other, shown from the inside out, and in a row of a list.
func TestHiddenNestedLayout(t *testing.T) {
	outer, inner, more := NewSignal(false), NewSignal(false), NewSignal(true)
	var card, row Element
	fixed := func(h float32, f func()) {
		Column().Style(style.Width(200), style.Height(h)).Children(func() {
			Column().Style(style.Grow(1)).Children(f)
		})
	}
	tt := NewTester(func() {
		Column().Hidden(outer).Children(func() {
			fixed(150, func() {
				Column().Hidden(inner).Children(func() {
					fixed(100, func() {
						card = Column().Style(style.Padding(6))
						card.Children(func() {
							Show(more, func() { Box().Style(style.Size(20)) })
						})
					})
				})
			})
			List(func() []int { return []int{1} }, func(i int) int { return i }, func(int, ListRow) {
				fixed(60, func() {
					row = Column().Style(style.Padding(6))
					row.Children(func() {
						Show(more, func() { Box().Style(style.Size(20)) })
					})
				})
			}).Style(style.Height(100))
		})
	}, 300, 300)
	defer tt.Close()
	tt.Frame()
	if c, r := card.Bounds().H, row.Bounds().H; c != 32 || r != 32 {
		t.Fatalf("the card is %v high and the row's %v, want 32", c, r)
	}
	for _, on := range []bool{false, true} {
		outer.Set(true)
		inner.Set(true)
		tt.Frame()
		more.Set(on)
		tt.Frame()
		inner.Set(false)
		tt.Frame()
		outer.Set(false)
		tt.Frame()
		want := float32(12)
		if on {
			want = 32
		}
		if c, r := card.Bounds().H, row.Bounds().H; c != want || r != want {
			t.Errorf("the box shown %v: the card is %v high and the row's %v, want %v", on, c, r, want)
		}
	}
}
