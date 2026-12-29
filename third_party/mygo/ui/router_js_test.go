//go:build js

package ui

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"syscall/js"
	"testing"
	"time"
)

func TestRouterBrowserLocation(t *testing.T) {
	u := js.Global().Get("URL").New("https://example.com/app/auth/callback?code=a%2Bb&state=ok#/notes/42")
	r := NewRouter("/")
	r.Replace(r.browserLocation(u))
	if r.Location() != "/notes/42" || r.browserURL() != "#/notes/42" {
		t.Fatalf("fragment: %q at %q", r.Location(), r.browserURL())
	}
	r.HistoryMode, r.BasePath = HistoryPath, "app/"
	r.Replace(r.browserLocation(u))
	if r.Path() != "/auth/callback" || r.Query("code") != "a+b" || r.Query("state") != "ok" {
		t.Fatalf("callback: %q", r.Location())
	}
	r.Push("edit")
	r.Push("?tab=2")
	if got := r.browserURL(); got != "/app/auth/edit?tab=2" {
		t.Errorf("relative navigation: %q", got)
	}
	r.Back()
	r.Back()
	if got := r.browserURL(); got != "/app/auth/callback?code=a%2Bb&state=ok" {
		t.Errorf("back: %q", got)
	}
}

func TestRouterBrowserQuery(t *testing.T) {
	fb, r, h := routerInBrowserMode(t, HistoryPath, "", "/start")
	r.Push("/search?name=O'Reilly&code=a%2Bb%26c&title=Go UI")
	u := js.Global().Get("URL").New(r.browserURL(), "https://example.com")
	r.Push("/more")
	fb.visit(h, -1)
	if got := r.browserLocation(u); got != r.Location() {
		t.Fatalf("browserLocation %q != router location %q", got, r.Location())
	}
	if r.Query("name") != "O'Reilly" || r.Query("code") != "a+b&c" || r.Query("title") != "Go UI" {
		t.Fatalf("search after browser back: %q", r.Location())
	}
	r.Back()
	fb.settle(h)
	inStep(t, fb, r, h)
	if r.Location() != "/start" {
		t.Errorf("router back after browser back: %q", r.Location())
	}
}

// A query the browser escapes is still the entry's as the browser goes back
// to it in the fragment too.
func TestRouterBrowserFragmentQuery(t *testing.T) {
	fb, r, h := routerInBrowserMode(t, HistoryHash, "", "/start")
	r.Push("/search?name=O'Reilly&title=Go UI")
	u := js.Global().Get("URL").New(r.browserURL(), "https://example.com")
	r.Push("/more")
	fb.visit(h, -1)
	if got := r.browserLocation(u); got != r.Location() {
		t.Fatalf("browserLocation %q != router location %q", got, r.Location())
	}
	if r.Query("name") != "O'Reilly" || r.Query("title") != "Go UI" || !r.CanGoBack() || !r.CanGoForward() {
		t.Fatalf("after browser back: %q, back %v, forward %v", r.Location(), r.CanGoBack(), r.CanGoForward())
	}
}

// The app opened at its root shows the router's own first page, as without
// a fragment, and "/" where the router went there itself.
func TestRouterBrowserFirstLocation(t *testing.T) {
	entry := js.ValueOf(map[string]any{stateKey: 3})
	for _, tc := range []struct {
		url   string
		state js.Value
		want  string
	}{
		{"/app/", js.Null(), "/notes"},
		{"/app", js.Null(), "/notes"},
		{"/app/", entry, "/"},
		{"/app/?code=1", js.Null(), "/?code=1"},
		{"/app/settings", js.Null(), "/settings"},
	} {
		r := NewRouter("/notes")
		r.HistoryMode, r.BasePath = HistoryPath, "/app"
		u := js.Global().Get("URL").New(tc.url, "https://example.com")
		if got := r.firstLocation(u, tc.state); got != tc.want {
			t.Errorf("at %s: got %q, want %q", tc.url, got, tc.want)
		}
	}
	r := NewRouter("/notes")
	if got := r.firstLocation(js.Global().Get("URL").New("https://example.com/app/"), js.Null()); got != "" {
		t.Errorf("without a fragment: got %q", got)
	}
}

func TestRouterBasePath(t *testing.T) {
	for _, tc := range []struct{ base, path, want string }{
		{"", "/notes/a%2Fb", "/notes/a%2Fb"},
		{"/", "/notes", "/notes"},
		{"/app/", "/app", "/"},
		{"app", "/app/", "/"},
		{"/app", "/apple/42", "/apple/42"},
		{"/app", "/%61pp/auth/callback", "/auth/callback"},
		{"/app", "/%61pp/notes/a%2fb", "/notes/a%2Fb"},
		{"my app", "/my%20app/42", "/42"},
	} {
		r := &Router{HistoryMode: HistoryPath, BasePath: tc.base}
		u := js.Global().Get("URL").New("https://example.com" + tc.path + "?q=1")
		if got := r.browserLocation(u); got != tc.want+"?q=1" {
			t.Errorf("base %q, path %q: got %q", tc.base, tc.path, got)
		}
	}
}

// A browser's history in memory, whose go waits for settle, as browsers go
// through theirs later.
type fakeBrowserEntry struct {
	state any
	url   string
}

type fakeBrowser struct {
	entries []fakeBrowserEntry
	at      int
	goCalls []int
	// max is how many entries it keeps, 0 for all. evict, if set, chooses
	// the one forgotten in place of the first, as in Chrome, which keeps a
	// page before the app.
	max       int
	evict     func() int
	pendingGo []int
	// user tells the user's own moves from those asked for, which never
	// leave the app.
	user bool
	// later is what waits for it to stand still.
	later func()
	// writes counts the changes of its history.
	writes int
}

func normalizeFakeURL(raw, base string) string {
	u := js.Global().Get("URL").New(raw, "https://example.com"+base)
	return u.Get("pathname").String() + u.Get("search").String() + u.Get("hash").String()
}

func installFakeBrowser(t *testing.T, initialURL string) *fakeBrowser {
	t.Helper()
	fb := &fakeBrowser{
		user:    true,
		entries: []fakeBrowserEntry{{state: js.Null(), url: normalizeFakeURL(initialURL, "/")}},
	}
	g := js.Global()
	prevHistory := g.Get("history")
	prevLocation := g.Get("location")
	prevTop := g.Get("top")
	prevSelf := g.Get("self")
	prevAddListener := g.Get("addEventListener")

	loc := g.Get("Object").New()
	hist := g.Get("Object").New()
	addFn := js.FuncOf(func(js.Value, []js.Value) any { return nil })

	syncBrowser := func() {
		cur := fb.entries[fb.at]
		u := g.Get("URL").New(cur.url, "https://example.com")
		loc.Set("pathname", u.Get("pathname"))
		loc.Set("search", u.Get("search"))
		loc.Set("hash", u.Get("hash"))
		hist.Set("state", cur.state)
		hist.Set("length", len(fb.entries))
	}
	syncBrowser()

	var pushFn, repFn, goFn js.Func
	pushFn = js.FuncOf(func(_ js.Value, args []js.Value) any {
		fb.writes++
		st, u := args[0], normalizeFakeURL(args[2].String(), fb.entries[fb.at].url)
		fb.entries = append(fb.entries[:fb.at+1], fakeBrowserEntry{state: st, url: u})
		fb.full()
		fb.at = len(fb.entries) - 1
		syncBrowser()
		return nil
	})
	repFn = js.FuncOf(func(_ js.Value, args []js.Value) any {
		fb.writes++
		st, u := args[0], normalizeFakeURL(args[2].String(), fb.entries[fb.at].url)
		fb.entries[fb.at] = fakeBrowserEntry{state: st, url: u}
		syncBrowser()
		return nil
	})
	goFn = js.FuncOf(func(_ js.Value, args []js.Value) any {
		d := args[0].Int()
		fb.goCalls = append(fb.goCalls, d)
		fb.pendingGo = append(fb.pendingGo, d)
		return nil
	})

	hist.Set("pushState", pushFn)
	hist.Set("replaceState", repFn)
	hist.Set("go", goFn)
	g.Set("history", hist)
	g.Set("location", loc)
	g.Set("top", g)
	g.Set("self", g)
	g.Set("addEventListener", addFn)

	t.Cleanup(func() {
		g.Set("history", prevHistory)
		g.Set("location", prevLocation)
		g.Set("top", prevTop)
		g.Set("self", prevSelf)
		g.Set("addEventListener", prevAddListener)
		addFn.Release()
		pushFn.Release()
		repFn.Release()
		goFn.Release()
	})
	return fb
}

// full forgets an entry past max, and reports whether it did.
func (fb *fakeBrowser) full() bool {
	if fb.max == 0 || len(fb.entries) <= fb.max {
		return false
	}
	i := 0
	if fb.evict != nil {
		i = fb.evict()
	}
	fb.entries = slices.Delete(fb.entries, i, i+1)
	return true
}

// before has the tab show a page before the app's, and the browser have
// the Navigation API and forget the entry evict returns.
func (fb *fakeBrowser) before(t *testing.T, evict func() int) {
	fb.entries = slices.Insert(fb.entries, 0, fakeBrowserEntry{state: js.Null(), url: foreignURL})
	fb.at++
	fb.evict = evict
	g := js.Global()
	g.Get("history").Set("length", len(fb.entries))
	list := js.FuncOf(func(js.Value, []js.Value) any {
		var out []any
		for _, e := range fb.entries {
			out = append(out, map[string]any{"sameDocument": e.url != foreignURL})
		}
		return out
	})
	index := js.FuncOf(func(js.Value, []js.Value) any { return fb.at })
	cur, nav := g.Get("Object").New(), g.Get("Object").New()
	g.Get("Object").Call("defineProperty", cur, "index", map[string]any{"get": index})
	nav.Set("entries", list)
	nav.Set("currentEntry", cur)
	prev := g.Get("navigation")
	g.Set("navigation", nav)
	t.Cleanup(func() {
		g.Set("navigation", prev)
		list.Release()
		index.Release()
	})
}

const foreignURL = "/elsewhere"

// goTo goes d entries on, as the browser's buttons do, and tells h.
func (fb *fakeBrowser) goTo(h *tabHistory, d int) {
	at := fb.at + d
	if d == 0 || at < 0 || at >= len(fb.entries) {
		return
	}
	if fb.entries[at].url == foreignURL {
		if fb.user {
			return
		}
		panic("the router left the app")
	}
	fb.at, fb.later = at, nil
	cur := fb.entries[at]
	u := js.Global().Get("URL").New(cur.url, "https://example.com")
	loc := js.Global().Get("location")
	loc.Set("pathname", u.Get("pathname"))
	loc.Set("search", u.Get("search"))
	loc.Set("hash", u.Get("hash"))
	js.Global().Get("history").Set("state", cur.state)
	h.popped(historyState(), h.r.browserLocation(loc))
}

// settle has the browser go where it was asked to, and take the changes
// that waited (mayWrite), with the time they need.
func (fb *fakeBrowser) settle(h *tabHistory) {
	for i := 0; len(fb.pendingGo) > 0 || fb.later != nil; i++ {
		if i > 1000 {
			panic(fmt.Sprintf("goes on forever: %v, at %d of %v", fb.goCalls[len(fb.goCalls)-10:], fb.at, fb.entries))
		}
		if len(fb.pendingGo) == 0 {
			fn := fb.later
			fb.later, h.due = nil, time.Time{}
			fn()
			continue
		}
		d := fb.pendingGo[0]
		fb.pendingGo = fb.pendingGo[1:]
		fb.user = false
		fb.goTo(h, d)
		fb.user = true
	}
}

// visit is goTo, settled.
func (fb *fakeBrowser) visit(h *tabHistory, d int) {
	fb.goTo(h, d)
	fb.settle(h)
}

// typed goes to a location typed into the address bar.
func (fb *fakeBrowser) typed(h *tabHistory, loc string) {
	u := normalizeFakeURL(h.r.browserURLFor(loc), fb.entries[fb.at].url)
	fb.entries = append(fb.entries[:fb.at+1], fakeBrowserEntry{state: js.Null(), url: u})
	if fb.full() {
		fb.at--
	}
	js.Global().Get("history").Set("length", len(fb.entries))
	fb.goTo(h, 1)
}

func routerInBrowserMode(t *testing.T, mode HistoryMode, basePath string, locs ...string) (*fakeBrowser, *Router, *tabHistory) {
	t.Helper()
	r := NewRouter(locs[0])
	r.HistoryMode, r.BasePath = mode, basePath
	fb := installFakeBrowser(t, r.browserURLFor(locs[0]))
	h := &tabHistory{r: r, later: func(fn func()) { fb.later = fn }}
	prev := browserHistory
	browserHistory = h
	t.Cleanup(func() {
		browserHistory = prev
		if !h.popstate.IsUndefined() {
			h.popstate.Release()
		}
	})
	h.sync()
	for _, loc := range locs[1:] {
		r.Push(loc)
	}
	return fb, r, h
}

// routerInBrowser returns a router that went to locs, following a browser.
func routerInBrowser(t *testing.T, locs ...string) (*fakeBrowser, *Router, *tabHistory) {
	t.Helper()
	return routerInBrowserMode(t, HistoryHash, "", locs...)
}

// reload has a new router follow the browser where it is.
func (fb *fakeBrowser) reload(h *tabHistory) *Router {
	r := NewRouter("/")
	r.HistoryMode, r.BasePath = h.r.HistoryMode, h.r.BasePath
	state := historyState()
	if loc := r.firstLocation(js.Global().Get("location"), state); loc != "" {
		r.Replace(loc)
	}
	n, _ := entryNumber(state)
	r.base = max(0, n-r.at)
	*h = tabHistory{
		r:     r,
		at:    n,
		last:  n,
		later: h.later,
	}
	h.sync()
	return r
}

// inStep fails unless the browser shows the router's page and has its
// history.
func inStep(t *testing.T, fb *fakeBrowser, r *Router, h *tabHistory) {
	t.Helper()
	var urls, locs []string
	for _, e := range fb.entries {
		urls = append(urls, e.url)
	}
	for _, e := range r.entries {
		locs = append(locs, normalizeFakeURL(r.browserURLFor(e.loc), "/"))
	}
	n, ok := entryNumber(historyState())
	first := fb.at - r.at
	if !ok || n != r.base+r.at || h.going || len(fb.pendingGo) > 0 || first < 0 || first+len(locs) > len(urls) ||
		!slices.Equal(urls[first:first+len(locs)], locs) {
		t.Fatalf("browser at %d of %q, entry %d; router at %d of %q, from %d; going %v", fb.at, urls, n, r.at, locs, r.base, h.going)
	}
}

func TestRouterJSResetAndRestore(t *testing.T) {
	fb, r, h := routerInBrowserMode(t, HistoryPath, "/app", "/a", "/b", "/c")
	r.Back()
	r.Reset("/new")
	fb.settle(h)
	inStep(t, fb, r, h)
	if r.CanGoBack() || r.CanGoForward() {
		t.Fatal("reset kept old history")
	}
	if err := r.UnmarshalJSON([]byte(`{"version":1,"entries":["/a","/b","/c"],"index":1}`)); err != nil {
		t.Fatal(err)
	}
	fb.settle(h)
	inStep(t, fb, r, h)
	if r.Path() != "/b" || !r.CanGoBack() || !r.CanGoForward() {
		t.Fatal("restored history lost its current entry")
	}
	// Restore while a browser history.go is still in flight, shrinking the stack.
	r.Back()
	if err := r.UnmarshalJSON([]byte(`{"version":1,"entries":["/x","/y"],"index":0}`)); err != nil {
		t.Fatal(err)
	}
	fb.settle(h)
	inStep(t, fb, r, h)
	if r.Path() != "/x" || r.CanGoBack() || !r.CanGoForward() {
		t.Fatal("restore during pending browser navigation lost its stack")
	}
}

func TestRouterJSFollows(t *testing.T) {
	fb, r, h := routerInBrowser(t, "/a", "/b", "/c")
	inStep(t, fb, r, h)
	if len(fb.goCalls) != 0 {
		t.Fatalf("pushing went %v", fb.goCalls)
	}
	// What follows going back waits for the browser.
	r.Back()
	r.Back()
	r.Push("/x")
	fb.settle(h)
	inStep(t, fb, r, h)
	if len(fb.entries) != 2 || r.Location() != "/x" {
		t.Fatalf("at %s, %d entries in the browser; want /x, 2", r.Location(), len(fb.entries))
	}
	r.Back()
	r.Replace("/y")
	fb.settle(h)
	inStep(t, fb, r, h)
	fb.typed(h, "/typed")
	inStep(t, fb, r, h)
	if r.Location() != "/typed" || !r.CanGoBack() || r.CanGoForward() {
		t.Fatalf("at %s", r.Location())
	}
	// The browser's entries come back after a reload, the same location
	// twice too.
	r.Push("/z")
	r.Push("/typed")
	fb.visit(h, -1)
	r = fb.reload(h)
	for _, go_ := range []int{1, -1, -1, 1, 1, -3, 3} {
		fb.visit(h, go_)
		inStep(t, fb, r, h)
	}
	if r.Location() != "/typed" {
		t.Fatalf("at %s", r.Location())
	}
	fb.typed(h, "/bad%zz")
	fb.settle(h)
	inStep(t, fb, r, h)
}

func TestRouterJSReset(t *testing.T) {
	fb, r, h := routerInBrowserMode(t, HistoryPath, "/app", "/a", "/b", "/c")
	r.Back()
	r.Reset("/home") // The browser is still on /c.
	fb.settle(h)
	inStep(t, fb, r, h)
	if r.Location() != "/home" || r.CanGoBack() || r.CanGoForward() {
		t.Fatalf("reset at %q, back %v, forward %v", r.Location(), r.CanGoBack(), r.CanGoForward())
	}
	if fb.at != 1 || len(fb.entries) != 3 {
		t.Fatalf("browser at %d of %d entries", fb.at, len(fb.entries))
	}
	// The browser can still visit its other entries, subject to BeforeNavigate.
	r.BeforeNavigate = func(ev NavigationEvent) bool { return ev.To != "/a" }
	fb.visit(h, -1)
	inStep(t, fb, r, h)
	if r.Location() != "/home" || r.CanGoBack() || r.CanGoForward() {
		t.Fatal("a refused browser back changed the reset history")
	}
	r.BeforeNavigate = nil
	fb.visit(h, -1)
	inStep(t, fb, r, h)
	if r.Location() != "/a" {
		t.Fatalf("browser back to %q", r.Location())
	}
	fb.visit(h, 2)
	inStep(t, fb, r, h)
	if r.Location() != "/c" {
		t.Fatalf("browser forward to %q", r.Location())
	}
}

func TestRouterJSBeforeNavigate(t *testing.T) {
	fb, r, h := routerInBrowser(t, "/a", "/b", "/c")
	var asked []NavigationEvent
	ok := false
	guard := func(ev NavigationEvent) bool { asked = append(asked, ev); return ok }
	r.BeforeNavigate = guard
	expect := func(what, at string, want ...NavigationEvent) {
		t.Helper()
		fb.settle(h)
		inStep(t, fb, r, h)
		if r.Location() != at || !slices.Equal(asked, want) {
			t.Fatalf("%s: at %s, asked %+v; want %s, %+v", what, r.Location(), asked, at, want)
		}
		asked = nil
	}
	fb.goTo(h, -2)
	expect("back", "/c", NavigationEvent{"/c", "/a", NavigateBack})
	fb.typed(h, "/typed")
	expect("typed", "/c", NavigationEvent{"/c", "/typed", NavigatePush})
	fb.goTo(h, 1) // the one typed, which the browser still has
	expect("typed again", "/c", NavigationEvent{"/c", "/typed", NavigateForward})
	ok = true
	fb.goTo(h, -1)
	expect("back, allowed", "/b", NavigationEvent{"/c", "/b", NavigateBack})
	ok = false
	fb.typed(h, "/typed") // dropping /c in the browser, not in the router
	expect("typed in the middle", "/b", NavigationEvent{"/b", "/typed", NavigatePush})
	if !r.CanGoForward() {
		t.Fatal("no page after")
	}
	r = fb.reload(h)
	r.BeforeNavigate = guard
	fb.goTo(h, -1)
	expect("back after a reload", "/b", NavigationEvent{"/b", "/a", NavigateBack})
	fb.goTo(h, 1)
	expect("forward after a reload", "/b", NavigationEvent{"/b", "/c", NavigateForward})
	r.BeforeNavigate = func(NavigationEvent) bool { r.Replace("/login"); return false }
	fb.goTo(h, -1)
	expect("redirected", "/login")
	r.BeforeNavigate = func(NavigationEvent) bool { r.Push("/next"); return false }
	fb.goTo(h, 1)
	expect("redirected forward", "/next")
	if fb.at != len(fb.entries)-1 {
		t.Fatalf("the browser still has entries after the one pushed: %v", fb.entries)
	}
}

// The browser goes before BeforeNavigate is asked, and comes back: the
// router's pages stay as they were, one that opted out of being kept too.
func TestRouterJSBeforeNavigateKeepsPages(t *testing.T) {
	for _, limit := range []int{-1, 0, 1} {
		fb, r, h := routerInBrowser(t, "/a")
		k := &keepRouter{r, map[string]int{}, map[string]int{}}
		k.Transition, k.MaxKeepAlive = PageNone, limit
		tt := NewTester(k.view, 400, 300)
		for _, loc := range []string{"/s/drop", "/drop", "/c"} {
			k.Push(loc)
			tt.Frame()
		}
		fb.visit(h, -1)
		tt.Frame()
		mounted, made := maps.Clone(k.mounted), maps.Clone(k.made)
		k.BeforeNavigate = func(NavigationEvent) bool { return false }
		for what, go_ := range map[string]func(){
			"back":  func() { fb.goTo(h, -1) },
			"jump":  func() { fb.goTo(h, -2) },
			"on":    func() { fb.goTo(h, 1) },
			"typed": func() { fb.typed(h, "/typed") },
		} {
			tt.e.handle(go_)
			fb.settle(h)
			tt.Frame()
			inStep(t, fb, r, h)
			if k.Location() != "/drop" || !maps.Equal(k.mounted, mounted) || !maps.Equal(k.made, made) {
				t.Errorf("limit %d, %s refused: at %s, mounted %v, made %v; want %v, %v", limit, what, k.Location(), k.mounted, k.made, mounted, made)
			}
		}
		k.BeforeNavigate = func(NavigationEvent) bool { k.Replace("/login"); return false }
		tt.e.handle(func() { fb.goTo(h, -1) })
		fb.settle(h)
		tt.Frame()
		inStep(t, fb, r, h)
		if k.Location() != "/login" || k.made["/login"] != 1 || k.mounted["/drop"] != 0 || k.made["/s/drop"] != 1 {
			t.Errorf("limit %d, redirected: at %s, mounted %v, made %v", limit, k.Location(), k.mounted, k.made)
		}
		tt.Close()
	}
}

func TestRouterJSPathBeforeNavigate(t *testing.T) {
	// Opening at BasePath root uses NewRouter's page without asking BeforeNavigate,
	// whereas opening at a sub-route asks BeforeNavigate as NavigateReplace.
	claimWithURL := func(t *testing.T, initialURL, start string, guard func(*Router, NavigationEvent) bool) (*fakeBrowser, *Router, *tabHistory) {
		t.Helper()
		fb := installFakeBrowser(t, initialURL)
		r := NewRouter(start)
		r.HistoryMode, r.BasePath = HistoryPath, "/app/"
		if guard != nil {
			r.BeforeNavigate = func(ev NavigationEvent) bool { return guard(r, ev) }
		}
		h := &tabHistory{}
		prev := browserHistory
		browserHistory = h
		t.Cleanup(func() {
			browserHistory = prev
			if !h.popstate.IsUndefined() {
				h.popstate.Release()
			}
		})
		w := &windowHost{}
		e := &engine{host: w}
		h.claim(r, e)
		h.later = func(fn func()) { fb.later = fn }
		return fb, r, h
	}

	var rootCalls int
	fb, r, h := claimWithURL(t, "/app/", "/notes", func(*Router, NavigationEvent) bool {
		rootCalls++
		return true
	})
	fb.settle(h)
	inStep(t, fb, r, h)
	if rootCalls != 0 || r.Location() != "/notes" || fb.entries[0].url != "/app/notes" {
		t.Fatalf("open root: calls=%d loc=%q url=%q", rootCalls, r.Location(), fb.entries[0].url)
	}

	var openEvents []NavigationEvent
	fb, r, h = claimWithURL(t, "/app/admin?tab=users", "/notes", func(rt *Router, ev NavigationEvent) bool {
		openEvents = append(openEvents, ev)
		rt.Push("/login")
		return false
	})
	fb.settle(h)
	inStep(t, fb, r, h)
	if !slices.Equal(openEvents, []NavigationEvent{{"/notes", "/admin?tab=users", NavigateReplace}}) {
		t.Fatalf("open sub-route events: %+v", openEvents)
	}
	if r.Location() != "/login" || fb.entries[fb.at].url != "/app/login" || len(fb.entries) != 2 {
		t.Fatalf("open sub-route redirect: loc=%q entries=%v", r.Location(), fb.entries)
	}

	// Browser history traversal under HistoryPath + BasePath + escaped query + reload.
	fb, r, h = routerInBrowserMode(t, HistoryPath, "/app", "/start")
	r.Push("/search?name=O'Reilly&code=a%2Bb%26c&title=Go UI")
	r.Push("/more")
	var asked []NavigationEvent
	allow := false
	guard := func(ev NavigationEvent) bool { asked = append(asked, ev); return allow }
	r.BeforeNavigate = guard
	expect := func(what, at, wantURL string, want ...NavigationEvent) {
		t.Helper()
		fb.settle(h)
		inStep(t, fb, r, h)
		if r.Location() != at || fb.entries[fb.at].url != wantURL || !slices.Equal(asked, want) {
			t.Fatalf("%s: at %q (%q), asked %+v; want %q (%q), %+v",
				what, r.Location(), fb.entries[fb.at].url, asked, at, wantURL, want)
		}
		asked = nil
	}

	wantSearch := "/search?name=O%27Reilly&code=a%2Bb%26c&title=Go%20UI"
	fb.goTo(h, -1)
	expect("blocked query back", "/more", "/app/more", NavigationEvent{"/more", wantSearch, NavigateBack})
	allow = true
	fb.goTo(h, -1)
	expect("allowed query back", wantSearch, "/app"+wantSearch, NavigationEvent{"/more", wantSearch, NavigateBack})
	if r.Query("name") != "O'Reilly" || r.Query("code") != "a+b&c" || r.Query("title") != "Go UI" {
		t.Fatalf("query params after back: %q", r.Location())
	}
	allow = false
	fb.typed(h, "/typed?tab=2")
	expect("blocked typed", wantSearch, "/app"+wantSearch, NavigationEvent{wantSearch, "/typed?tab=2", NavigatePush})
	r = fb.reload(h)
	r.BeforeNavigate = guard
	fb.goTo(h, -1)
	expect("blocked back after reload", wantSearch, "/app"+wantSearch, NavigationEvent{wantSearch, "/start", NavigateBack})
	allow = true
	fb.goTo(h, 1)
	expect("allowed forward after reload", "/more", "/app/more", NavigationEvent{wantSearch, "/more", NavigateForward})

	// Reloading at "/" (when state is numbered) asks BeforeNavigate for "/".
	fbReload := installFakeBrowser(t, "/app/")
	fbReload.entries[0].state = js.ValueOf(map[string]any{stateKey: 3})
	js.Global().Get("history").Set("state", fbReload.entries[0].state)
	var reloadEvents []NavigationEvent
	rReload := NewRouter("/notes")
	rReload.HistoryMode, rReload.BasePath = HistoryPath, "/app/"
	rReload.BeforeNavigate = func(ev NavigationEvent) bool {
		reloadEvents = append(reloadEvents, ev)
		return false
	}
	hReload := &tabHistory{}
	prev := browserHistory
	browserHistory = hReload
	t.Cleanup(func() {
		browserHistory = prev
		if !hReload.popstate.IsUndefined() {
			hReload.popstate.Release()
		}
	})
	hReload.claim(rReload, &engine{host: &windowHost{}})
	if !slices.Equal(reloadEvents, []NavigationEvent{{"/notes", "/", NavigateReplace}}) {
		t.Fatalf("reload at root events: %+v", reloadEvents)
	}
	if rReload.Location() != "/notes" || fbReload.entries[0].url != "/app/notes" {
		t.Fatalf("reload at root vetoed: loc=%q url=%q", rReload.Location(), fbReload.entries[0].url)
	}

	// Opening at root with an apostrophe in NewRouter's query normalizes under
	// HistoryPath before comparing or calling BeforeNavigate.
	fbQuery, rQuery, hQuery := claimWithURL(t, "/app/", "/notes?name=O'Reilly&title=Go UI", func(_ *Router, ev NavigationEvent) bool {
		t.Fatalf("unexpected guard call on NewRouter page: %+v", ev)
		return false
	})
	fbQuery.settle(hQuery)
	inStep(t, fbQuery, rQuery, hQuery)
	if got := rQuery.browserLocation(js.Global().Get("location")); rQuery.Location() != got || rQuery.Query("name") != "O'Reilly" || rQuery.Query("title") != "Go UI" {
		t.Fatalf("root query mismatch: loc=%q browser=%q", rQuery.Location(), got)
	}

	// Vetoing an opening sub-route keeps the normalized initial entry in sync.
	fbVeto, rVeto, hVeto := claimWithURL(t, "/app/other", "/notes?name=O'Reilly&title=Go UI", func(_ *Router, ev NavigationEvent) bool {
		if ev.From != "/notes?name=O%27Reilly&title=Go%20UI" || ev.To != "/other" || ev.Kind != NavigateReplace {
			t.Fatalf("unexpected veto event: %+v", ev)
		}
		return false
	})
	fbVeto.settle(hVeto)
	inStep(t, fbVeto, rVeto, hVeto)
	if got := rVeto.browserLocation(js.Global().Get("location")); rVeto.Location() != got {
		t.Fatalf("vetoed initial query mismatch: loc=%q browser=%q", rVeto.Location(), got)
	}

	// Reloading at a non-root slot with a Push redirect keeps preceding entries intact.
	fbPush, _, _ := routerInBrowserMode(t, HistoryPath, "/app/", "/first", "/keep", "/admin")
	rPush := NewRouter("/home")
	rPush.HistoryMode, rPush.BasePath = HistoryPath, "/app/"
	rPush.BeforeNavigate = func(ev NavigationEvent) bool {
		if ev.To == "/admin" {
			rPush.Push("/login")
		}
		return true
	}
	hPush := &tabHistory{}
	prevPush := browserHistory
	browserHistory = hPush
	t.Cleanup(func() {
		browserHistory = prevPush
		if !hPush.popstate.IsUndefined() {
			hPush.popstate.Release()
		}
	})
	hPush.claim(rPush, &engine{host: &windowHost{}})
	hPush.later = func(fn func()) { fbPush.later = fn }
	fbPush.settle(hPush)
	inStep(t, fbPush, rPush, hPush)
	if len(fbPush.entries) != 4 || fbPush.entries[0].url != "/app/first" || fbPush.entries[1].url != "/app/keep" ||
		fbPush.entries[2].url != "/app/home" || fbPush.entries[3].url != "/app/login" {
		t.Fatalf("reload push corrupted prior entries: %v", fbPush.entries)
	}
	fbPush.visit(hPush, -1)
	fbPush.visit(hPush, -1)
	if rPush.Location() != "/keep" {
		t.Fatalf("back to preserved entry after reload push: %q", rPush.Location())
	}
	fbPush.visit(hPush, 2)
	inStep(t, fbPush, rPush, hPush)
	if rPush.Location() != "/login" {
		t.Fatalf("forward back to login: %q", rPush.Location())
	}
}

func TestRouterJSHistoryMemory(t *testing.T) {
	fb := installFakeBrowser(t, "/app/initial")
	r1 := NewRouter("/mem")
	r1.HistoryMode = HistoryMemory
	var calls int
	r1.BeforeNavigate = func(NavigationEvent) bool {
		calls++
		return calls > 1
	}
	h := &tabHistory{later: func(fn func()) { fb.later = fn }}
	prev := browserHistory
	browserHistory = h
	t.Cleanup(func() {
		browserHistory = prev
		if !h.popstate.IsUndefined() {
			h.popstate.Release()
		}
	})
	e := &engine{host: &windowHost{}}
	h.claim(r1, e)
	if h.r != nil || fb.entries[0].url != "/app/initial" {
		t.Fatalf("HistoryMemory claimed tab history: h.r=%v entries=%v", h.r, fb.entries)
	}
	r1.Push("/blocked")
	if r1.Location() != "/mem" {
		t.Fatalf("HistoryMemory BeforeNavigate did not block: %q", r1.Location())
	}
	r1.Push("/allowed")
	if r1.Location() != "/allowed" || fb.entries[0].url != "/app/initial" || len(fb.entries) != 1 {
		t.Fatalf("HistoryMemory mutated browser: loc=%q entries=%v", r1.Location(), fb.entries)
	}
	// A subsequent path-mode router can still claim the tab's history.
	r2 := NewRouter("/home")
	r2.HistoryMode, r2.BasePath = HistoryPath, "/app"
	h.claim(r2, e)
	if h.r != r2 || r2.Location() != "/initial" || fb.entries[0].url != "/app/initial" {
		t.Fatalf("second router claim: h.r=%v loc=%q entries=%v", h.r, r2.Location(), fb.entries)
	}
}

// With a browser set to keep few entries, the router goes back as far as it.
func TestRouterJSShortHistory(t *testing.T) {
	fb, r, h := routerInBrowser(t, "/a")
	fb.max = 5
	for i := range 20 {
		r.Push(fmt.Sprintf("/p%d", i))
	}
	r.Go(-20)
	fb.settle(h)
	inStep(t, fb, r, h)
	if r.CanGoBack() || fb.at != 0 {
		t.Fatalf("router at %s, browser at %s, going %v", r.Location(), r.browserLocation(js.Global().Get("location")), h.going)
	}
	r.Push("/x")
	fb.settle(h)
	if got := r.browserLocation(js.Global().Get("location")); got != "/x" {
		t.Fatalf("browser at %s", got)
	}
}

// The router keeps no page a browser of 50 entries forgot: the tab's
// buttons go through the router's pages, in their order, after any number.
func TestRouterJSFullHistory(t *testing.T) {
	fb, r, h := routerInBrowserMode(t, HistoryPath, "/app", "/0")
	fb.max = 50
	for i := 1; i <= 60; i++ {
		r.Push(fmt.Sprintf("/%d", i))
	}
	fb.settle(h)
	inStep(t, fb, r, h)
	// A location typed and refused takes an entry the router doesn't have.
	r.BeforeNavigate = func(NavigationEvent) bool { return false }
	fb.typed(h, "/typed")
	fb.settle(h)
	inStep(t, fb, r, h)
	r.BeforeNavigate = nil
	r.Go(-100)
	fb.settle(h)
	inStep(t, fb, r, h)
	first := 61 - fb.max + 1 // of 0 to 60 and the one typed
	if want := fmt.Sprintf("/%d", first); r.Location() != want {
		t.Fatalf("first page %s, want %s", r.Location(), want)
	}
	fb.visit(h, 1)
	inStep(t, fb, r, h)
	if want := fmt.Sprintf("/%d", first+1); r.Location() != want {
		t.Fatalf("after the browser's forward: %s, want %s", r.Location(), want)
	}
}

// WebKit throws at the 101st change of the history in 10 seconds: the
// changes past a burst wait, and the browser gets the last of them, with
// the entries pushed meanwhile.
func TestRouterJSManyChanges(t *testing.T) {
	fb, r, h := routerInBrowserMode(t, HistoryPath, "/app", "/search")
	waits := 0
	h.later = func(fn func()) { waits++; fb.later = fn }
	// A key held in a search field.
	for i := range 500 {
		r.Replace(fmt.Sprintf("/search?q=%d", i))
	}
	r.Push("/result")
	if fb.writes > 60 || waits != 1 {
		t.Fatalf("%d changes of the browser's history at once, and %d waits for the others, want 60 and 1", fb.writes, waits)
	}
	writes := fb.writes
	fb.settle(h)
	if n := fb.writes - writes; n != 2 {
		t.Errorf("%d changes for the last query and the page after it, want 2", n)
	}
	inStep(t, fb, r, h)
	fb.visit(h, -1)
	inStep(t, fb, r, h)
	if r.Location() != "/search?q=499" {
		t.Errorf("back at %s", r.Location())
	}
}

// Whatever the app, its guard and the browser's user do, in whatever
// order, the browser ends up where the router is.
func TestRouterJSRandom(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode HistoryMode
		base string
		// max is how many entries the browser keeps, pages how many the
		// router goes to first, and far how far a move goes.
		max, pages, far int
		seeds           uint64
		// chrome has a page before the app's, which the browser keeps as
		// it forgets the app's first; holes has it forget any of the app's.
		chrome, holes bool
	}{
		{"hash", HistoryHash, "", 0, 3, 3, 3000, false, false},
		{"path", HistoryPath, "/app", 0, 3, 3, 1500, false, false},
		{"full", HistoryPath, "/app", 50, 60, 60, 100, false, false},
		{"short", HistoryPath, "/app", 5, 3, 3, 500, false, false},
		{"chrome", HistoryPath, "/app", 50, 60, 60, 30, true, false},
		{"holes", HistoryPath, "/app", 10, 12, 10, 500, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for seed := range tc.seeds {
				rnd := rand.New(rand.NewPCG(seed, uint64(tc.mode)+uint64(tc.max)*8))
				fb, r, h := routerInBrowserMode(t, tc.mode, tc.base, "/0")
				fb.max = tc.max
				if tc.chrome {
					fb.before(t, func() int {
						if tc.holes {
							return 1 + rnd.IntN(fb.max-1)
						}
						return 1
					})
				}
				page := 0
				for page < tc.pages-1 {
					page++
					r.Push(fmt.Sprintf("/%d", page))
				}
				far := func() int { return rnd.IntN(2*tc.far+1) - tc.far }
				move := func() {
					switch page++; rnd.IntN(5) {
					case 0, 1:
						r.Push(fmt.Sprintf("/%d", page))
					case 2:
						r.Replace(fmt.Sprintf("/%d", page))
					case 3:
						if rnd.IntN(2) == 0 {
							r.Reset(r.Location())
						} else {
							r.Reset(fmt.Sprintf("/%d", page))
						}
					default:
						r.Go(far())
					}
				}
				guard := func(NavigationEvent) bool {
					for range rnd.IntN(3) {
						move()
					}
					return rnd.IntN(2) == 0
				}
				r.BeforeNavigate = guard
				verify := func() {
					t.Helper()
					fb.settle(h)
					if !tc.holes && (tc.max == 0 || tc.max >= maxHistory) {
						inStep(t, fb, r, h)
						return
					}
					n, ok := entryNumber(historyState())
					if !ok || n != r.base+r.at || h.going || len(fb.pendingGo) > 0 ||
						r.browserLocation(js.Global().Get("location")) != r.Location() {
						t.Fatalf("seed %d: browser at %d of %d, entry %d; router at %d of %d, from %d; going %v",
							seed, fb.at, len(fb.entries), n, r.at, len(r.entries), r.base, h.going)
					}
				}
				for range 12 {
					if rnd.IntN(4) == 0 {
						// It takes no more changes for a while (mayWrite).
						h.due = time.Now().Add(time.Hour)
					}
					step := rnd.IntN(8)
					if tc.chrome && step >= 3 && step <= 5 {
						// A user going back just as the router does, by as
						// many pages, would leave the app.
						fb.settle(h)
					}
					switch step {
					case 0, 1, 2:
						move()
					case 3, 4:
						fb.goTo(h, far())
					case 5:
						page++
						fb.typed(h, fmt.Sprintf("/typed%d", page))
					case 6:
						fb.settle(h)
					default:
						verify()
						if rnd.IntN(3) == 0 {
							r = fb.reload(h)
							r.BeforeNavigate = guard
						}
					}
				}
				verify()
			}
		})
	}
}

// After a reload at entry 2 the router has no record of entries 0 and 1.
func TestRouterBrowserBackPastReload(t *testing.T) {
	r := NewRouter("/detail")
	r.base = 2
	r.Transition = PageSlide
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			if rt.Match("/detail") {
				rt.Transition(PageNone)
			}
			Text(rt.Path())
		})
	}, 400, 300)
	defer tt.Close()
	installFakeBrowser(t, "#/home")
	h := tabHistory{r: r}
	h.popped(js.ValueOf(map[string]any{stateKey: 0}), "/home")
	tt.Frame()
	if !tt.HasText("/home") || tt.Animating() {
		t.Errorf("back two entries: %q, animating %v", tt.Texts(), tt.Animating())
	}
}

// Browser Back with an open sheet, dialog, popover or menu closes the overlay
// and returns the browser to the current entry instead of changing the page
// under it.
func TestRouterJSBackClosesOverlays(t *testing.T) {
	t.Run("modal sheet with OverlayShortcut", func(t *testing.T) {
		fb, r, h := routerInBrowser(t, "/one", "/two")
		open := NewSignal(false)
		var guardCalls int
		r.BeforeNavigate = func(NavigationEvent) bool { guardCalls++; return true }
		tt := NewTester(func() {
			Show(open.Get, func() {
				Overlay(func() {
					Box().Modal().OverlayShortcut(0, KeyEscape, func() { open.Set(false) }).Children(func() { Text("sheet") })
				})
			})
			r.View(func(rt *Route) { Text(rt.Path()) })
		}, 400, 300)
		defer tt.Close()
		h.e = tt.e
		tt.Frame()

		open.Set(true)
		tt.Frame()
		fb.visit(h, -1)
		tt.Frame()
		inStep(t, fb, r, h)
		if open.Get() {
			t.Fatal("browser Back left the sheet open")
		}
		if r.Location() != "/two" {
			t.Fatalf("browser Back changed page under sheet to %q, want /two", r.Location())
		}
		if guardCalls != 0 {
			t.Fatalf("BeforeNavigate ran %d times while closing sheet", guardCalls)
		}

		// Once the sheet is gone, Back goes to the first page.
		fb.visit(h, -1)
		tt.Frame()
		inStep(t, fb, r, h)
		if r.Location() != "/one" {
			t.Fatalf("second browser Back went to %q, want /one", r.Location())
		}
	})

	t.Run("non-dismissible modal sheet stays open and keeps page", func(t *testing.T) {
		fb, r, h := routerInBrowser(t, "/one", "/two")
		open := NewSignal(true)
		tt := NewTester(func() {
			Show(open.Get, func() {
				Overlay(func() {
					// Matches mobile.Sheet with NoDismiss: true.
					Box().Modal().OverlayShortcut(0, KeyEscape, func() {}).Children(func() { Text("locked") })
				})
			})
			r.View(func(rt *Route) { Text(rt.Path()) })
		}, 400, 300)
		defer tt.Close()
		h.e = tt.e
		tt.Frame()

		fb.visit(h, -1)
		tt.Frame()
		inStep(t, fb, r, h)
		if !open.Get() || r.Location() != "/two" {
			t.Fatalf("NoDismiss sheet: open=%v loc=%q, want true /two", open.Get(), r.Location())
		}
	})

	t.Run("modal without Escape blocks Back and Forward", func(t *testing.T) {
		fb, r, h := routerInBrowser(t, "/one", "/two", "/three")
		fb.visit(h, -1) // now on /two with /one behind and /three ahead
		open := NewSignal(true)
		tt := NewTester(func() {
			Show(open.Get, func() {
				Overlay(func() {
					Box().Modal().Children(func() { Text("busy") })
				})
			})
			r.View(func(rt *Route) { Text(rt.Path()) })
		}, 400, 300)
		defer tt.Close()
		h.e = tt.e
		tt.Frame()

		fb.visit(h, -1)
		tt.Frame()
		inStep(t, fb, r, h)
		if !open.Get() || r.Location() != "/two" {
			t.Fatalf("Back under bare modal: open=%v loc=%q, want true /two", open.Get(), r.Location())
		}

		fb.visit(h, 1)
		tt.Frame()
		inStep(t, fb, r, h)
		if !open.Get() || r.Location() != "/two" {
			t.Fatalf("Forward under bare modal: open=%v loc=%q, want true /two", open.Get(), r.Location())
		}
	})

	t.Run("Forward under dismissible modal does not close it or change page", func(t *testing.T) {
		fb, r, h := routerInBrowser(t, "/one", "/two")
		fb.visit(h, -1) // at /one, /two is forward
		open := NewSignal(true)
		tt := NewTester(func() {
			Dialog(open, func(Element) { Text("dialog") })
			r.View(func(rt *Route) { Text(rt.Path()) })
		}, 400, 300)
		defer tt.Close()
		h.e = tt.e
		tt.Frame()

		fb.visit(h, 1)
		tt.Frame()
		inStep(t, fb, r, h)
		if !open.Get() || r.Location() != "/one" {
			t.Fatalf("Forward under dialog: open=%v loc=%q, want true /one", open.Get(), r.Location())
		}

		// Typing a URL in the address bar still navigates.
		fb.typed(h, "/typed")
		fb.settle(h)
		tt.Frame()
		inStep(t, fb, r, h)
		if r.Location() != "/typed" {
			t.Fatalf("typed URL under dialog went to %q, want /typed", r.Location())
		}
	})

	t.Run("Dialog and refused Dialog", func(t *testing.T) {
		fb, r, h := routerInBrowser(t, "/one", "/two")
		open := NewSignal(true)
		busy := NewSignal(true)
		tt := NewTester(func() {
			Watch(open.Get, func(on, _ bool) {
				if !on && busy.Peek() {
					open.Set(true)
				}
			})
			Dialog(open, func(Element) { Text("dialog") })
			r.View(func(rt *Route) { Text(rt.Path()) })
		}, 400, 300)
		defer tt.Close()
		h.e = tt.e
		tt.Frame()

		// While busy, Dialog refuses dismissal and page stays on /two.
		fb.visit(h, -1)
		tt.Frame()
		inStep(t, fb, r, h)
		if !open.Get() || r.Location() != "/two" {
			t.Fatalf("refused dialog: open=%v loc=%q, want true /two", open.Get(), r.Location())
		}

		// Once not busy, Back closes Dialog and keeps /two.
		busy.Set(false)
		fb.visit(h, -1)
		tt.Frame()
		inStep(t, fb, r, h)
		if open.Get() || r.Location() != "/two" {
			t.Fatalf("dialog dismiss: open=%v loc=%q, want false /two", open.Get(), r.Location())
		}

		// Next Back leaves /two for /one.
		fb.visit(h, -1)
		tt.Frame()
		inStep(t, fb, r, h)
		if r.Location() != "/one" {
			t.Fatalf("after dialog closed: loc=%q, want /one", r.Location())
		}
	})

	t.Run("Popover closes on Back and allows Forward", func(t *testing.T) {
		fb, r, h := routerInBrowser(t, "/one", "/two", "/three")
		fb.visit(h, -1) // at /two, /three is forward
		open := NewSignal(false)
		tt := NewTester(func() {
			anchor := Button("More")
			Popover(anchor, open, func(Element) { Text("menu") })
			r.View(func(rt *Route) { Text(rt.Path()) })
		}, 400, 300)
		defer tt.Close()
		h.e = tt.e
		tt.Frame()

		open.Set(true)
		tt.Frame()
		fb.visit(h, -1)
		tt.Frame()
		inStep(t, fb, r, h)
		if open.Get() || r.Location() != "/two" {
			t.Fatalf("popover Back: open=%v loc=%q, want false /two", open.Get(), r.Location())
		}
		if !r.CanGoForward() {
			t.Fatal("popover Back dropped forward history")
		}

		// Non-modal popover does not block Forward.
		open.Set(true)
		tt.Frame()
		fb.visit(h, 1)
		tt.Frame()
		inStep(t, fb, r, h)
		if r.Location() != "/three" {
			t.Fatalf("popover Forward: loc=%q, want /three", r.Location())
		}
	})

	t.Run("stacked overlays close topmost first", func(t *testing.T) {
		fb, r, h := routerInBrowser(t, "/one", "/two")
		sheet := NewSignal(true)
		pop := NewSignal(false)
		tt := NewTester(func() {
			r.View(func(rt *Route) { Text(rt.Path()) })
			Show(sheet.Get, func() {
				Overlay(func() {
					Box().Modal().OverlayShortcut(0, KeyEscape, func() { sheet.Set(false) }).Children(func() {
						btn := Button("More")
						Popover(btn, pop, func(Element) { Text("pop") })
					})
				})
			})
		}, 400, 300)
		defer tt.Close()
		h.e = tt.e
		tt.Frame()

		pop.Set(true)
		tt.Frame()
		// 1st Back closes the Popover above the sheet.
		fb.visit(h, -1)
		tt.Frame()
		inStep(t, fb, r, h)
		if pop.Get() || !sheet.Get() || r.Location() != "/two" {
			t.Fatalf("1st Back: pop=%v sheet=%v loc=%q", pop.Get(), sheet.Get(), r.Location())
		}
		// 2nd Back closes the sheet.
		fb.visit(h, -1)
		tt.Frame()
		inStep(t, fb, r, h)
		if sheet.Get() || r.Location() != "/two" {
			t.Fatalf("2nd Back: sheet=%v loc=%q", sheet.Get(), r.Location())
		}
		// 3rd Back navigates to /one.
		fb.visit(h, -1)
		tt.Frame()
		inStep(t, fb, r, h)
		if r.Location() != "/one" {
			t.Fatalf("3rd Back: loc=%q, want /one", r.Location())
		}
	})

	t.Run("passive overlay and Tooltip do not swallow Back", func(t *testing.T) {
		fb, r, h := routerInBrowser(t, "/one", "/two")
		tt := NewTester(func() {
			Overlay(func() { Text("Offline") })
			Button("Save").Tooltip("Save file")
			r.View(func(rt *Route) { Text(rt.Path()) })
		}, 400, 300)
		defer tt.Close()
		h.e = tt.e
		tt.Frame()
		tt.Hover("Save")
		tt.Advance(time.Second)
		if !tt.HasText("Save file") {
			t.Fatal("tooltip did not open")
		}

		fb.visit(h, -1)
		tt.Frame()
		inStep(t, fb, r, h)
		if r.Location() != "/one" {
			t.Fatalf("Back with passive overlay and tooltip stayed at %q, want /one", r.Location())
		}
	})

	t.Run("Tooltip over sheet still closes sheet on Back", func(t *testing.T) {
		fb, r, h := routerInBrowser(t, "/one", "/two")
		open := NewSignal(true)
		tt := NewTester(func() {
			Show(open.Get, func() {
				Overlay(func() {
					Box().Modal().OverlayShortcut(0, KeyEscape, func() { open.Set(false) }).Children(func() {
						Button("Help").Tooltip("Sheet help")
					})
				})
			})
			r.View(func(rt *Route) { Text(rt.Path()) })
		}, 400, 300)
		defer tt.Close()
		h.e = tt.e
		tt.Frame()
		tt.Hover("Help")
		tt.Advance(time.Second)
		if !tt.HasText("Sheet help") {
			t.Fatal("tooltip inside sheet did not open")
		}

		fb.visit(h, -1)
		tt.Frame()
		inStep(t, fb, r, h)
		if open.Get() || r.Location() != "/two" {
			t.Fatalf("Tooltip over sheet: open=%v loc=%q, want false /two", open.Get(), r.Location())
		}
	})

	t.Run("Back after reload closes open sheet", func(t *testing.T) {
		fb, _, h := routerInBrowser(t, "/one", "/two")
		r := fb.reload(h)
		open := NewSignal(true)
		tt := NewTester(func() {
			Show(open.Get, func() {
				Overlay(func() {
					Box().Modal().OverlayShortcut(0, KeyEscape, func() { open.Set(false) }).Children(func() { Text("sheet") })
				})
			})
			r.View(func(rt *Route) { Text(rt.Path()) })
		}, 400, 300)
		defer tt.Close()
		h.e = tt.e
		tt.Frame()

		fb.visit(h, -1)
		tt.Frame()
		inStep(t, fb, r, h)
		if open.Get() || r.Location() != "/two" {
			t.Fatalf("after reload: open=%v loc=%q, want false /two", open.Get(), r.Location())
		}
		fb.visit(h, -1)
		tt.Frame()
		inStep(t, fb, r, h)
		if r.Location() != "/one" {
			t.Fatalf("second Back after reload: loc=%q, want /one", r.Location())
		}
	})

	t.Run("Escape handler navigating router syncs cleanly", func(t *testing.T) {
		fb, r, h := routerInBrowser(t, "/one", "/two")
		open := NewSignal(true)
		tt := NewTester(func() {
			Show(open.Get, func() {
				Overlay(func() {
					Box().Modal().OverlayShortcut(0, KeyEscape, func() {
						open.Set(false)
						r.Push("/cancelled")
					}).Children(func() { Text("sheet") })
				})
			})
			r.View(func(rt *Route) { Text(rt.Path()) })
		}, 400, 300)
		defer tt.Close()
		h.e = tt.e
		tt.Frame()

		fb.visit(h, -1)
		tt.Frame()
		inStep(t, fb, r, h)
		if open.Get() || r.Location() != "/cancelled" {
			t.Fatalf("Escape handler push: open=%v loc=%q, want false /cancelled", open.Get(), r.Location())
		}
	})

	t.Run("Router inside Dialog still navigates on Back", func(t *testing.T) {
		fb, r, h := routerInBrowser(t, "/step1", "/step2")
		open := NewSignal(true)
		tt := NewTester(func() {
			Dialog(open, func(Element) {
				r.View(func(rt *Route) { Text(rt.Path()) })
			})
		}, 400, 300)
		defer tt.Close()
		h.e = tt.e
		tt.Frame()

		fb.visit(h, -1)
		tt.Frame()
		inStep(t, fb, r, h)
		if !open.Get() || r.Location() != "/step1" {
			t.Fatalf("Router inside Dialog: open=%v loc=%q, want true /step1", open.Get(), r.Location())
		}
	})
}
