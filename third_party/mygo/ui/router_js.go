//go:build js

package ui

import (
	"net/url"
	"path"
	"strings"
	"syscall/js"
	"time"

	"github.com/egoist/mygo/internal/reactive"
)

// maxHistory is how many entries a history holds: what Chrome and Firefox
// keep; Safari keeps 100.
const maxHistory = 50

// WebKit takes 100 changes of a page's history in 10 seconds, in 30 in its
// older versions, and throws at the next, which would end the app: a Router
// whose query follows a slider, or a key held in a search field, makes
// more. So past writeBurst at once the router's are written each
// writeEvery, as they are by then.
const (
	writeBurst = 60
	writeEvery = 750 * time.Millisecond
)

// browserHistory is the tab's history, which only a Router reaches
// (getBrowserHistory): set in an init function, every app would link it.
var browserHistory = &tabHistory{}

func getBrowserHistory() browserHistoryStore { return browserHistory }

// tabHistory is the history of the browser's tab: the router following
// it keeps its location in the URL (in the fragment by default, or in the
// path under BasePath and the query with HistoryPath) and the number of its
// entry (Router.base + Router.at) in the state of the browser's entry,
// which tells where the browser's back and forward buttons go among the
// router's entries. The router moves first and the browser follows (sync),
// or the browser moves and the router follows or, as BeforeNavigate says,
// stays, which takes the browser back (popped).
type tabHistory struct {
	r *Router
	e *engine
	// at is the number of the browser's entry, and last the highest it is
	// known to have.
	at, last int
	// going tells that the browser was asked to go to entry to, which its
	// popstate says it did: what the router does meanwhile waits for it.
	going bool
	to    int
	// again tells that it was asked to a second time, from a standstill, as
	// it went elsewhere.
	again bool
	// pops counts the popstates, and later runs a function once none came
	// for a moment.
	pops  int
	later func(fn func())
	// due is when the writes so far would be done had they come evenly, each
	// writeEvery, and waiting tells that sync goes on later, once it may
	// write again (mayWrite).
	due     time.Time
	waiting bool
	// popping tells that the router follows the browser (popped).
	popping  bool
	popstate js.Func
}

// stateKey is the property of history.state holding an entry's number.
const stateKey = "mygoEntry"

// query returns a query, from its "?", as the browser's URL gives it back,
// for the locations of popstate to be those of the router's entries: the
// path's and the fragment's escape other characters.
func (*tabHistory) query(mode HistoryMode, query string) string {
	if mode == HistoryMemory {
		return query
	}
	u := js.Global().Get("URL").New("https://localhost/")
	if mode == HistoryPath {
		u.Set("search", query)
		return u.Get("search").String()
	}
	u.Set("hash", query)
	return strings.TrimPrefix(u.Get("hash").String(), "#")
}

// claim has r, shown in e, follow the history when no open window's
// router does: it shows the page of the URL, if any, and takes
// over the browser's entry.
func (h *tabHistory) claim(r *Router, e *engine) {
	if h.r == r || r.HistoryMode == HistoryMemory {
		return
	}
	// A Tester's routers leave the page's history alone, as do those of
	// an app in a frame of another page, whose history the tab's is too.
	if _, ok := e.host.(*windowHost); !ok || !js.Global().Get("top").Equal(js.Global().Get("self")) {
		return
	}
	if h.r != nil && h.e != nil && !h.e.closed {
		return
	}
	h.r, h.e = r, e
	h.later = func(fn func()) {
		pops := h.pops
		time.AfterFunc(100*time.Millisecond, func() {
			e.host.post(func() {
				if h.r == r && h.pops == pops && !e.closed {
					e.handle(fn)
				}
			})
		})
	}
	if h.popstate.IsUndefined() {
		h.popstate = js.FuncOf(func(js.Value, []js.Value) any {
			r, e := h.r, h.e
			if r == nil || e == nil || e.closed {
				return nil
			}
			state, loc := historyState(), r.browserLocation(js.Global().Get("location"))
			e.host.post(func() {
				if h.r == r {
					e.handle(func() { h.popped(state, loc) })
				}
			})
			return nil
		})
		js.Global().Call("addEventListener", "popstate", h.popstate)
	}
	r.current()
	for _, en := range r.entries {
		if loc, _, ok := r.resolve(en.loc); ok {
			en.loc = loc
		}
	}
	state := historyState()
	// After a reload, the browser's entry has its number: anchor the
	// router's opening entry there before BeforeNavigate may redirect.
	n, _ := entryNumber(state)
	h.at, h.last, h.going, h.waiting = n, n, false, false
	r.base = max(0, n-r.at)
	if loc := r.firstLocation(js.Global().Get("location"), state); loc != "" {
		h.popping = true
		// BeforeNavigate may write the app's signals, as in a handler.
		reactive.Handle(func() { r.Replace(loc) })
		h.popping = false
	}
	h.sync()
}

func (h *tabHistory) moved(r *Router) {
	if h.r == r {
		h.sync()
	}
}

// sync has the browser's history follow the router's: it writes the
// entries the browser lacks, in the place of another (replaceState) or
// after the one before, which drops those that follow (pushState), and
// goes to the one shown. Where it has to go through the history, it goes
// on from there once the browser did.
func (h *tabHistory) sync() {
	if h.going || h.popping {
		return
	}
	r := h.r
	// A location typed in drops the browser's entries after it, the
	// router's among them: they follow its last.
	r.base = min(r.base, h.last+1)
	h.forget()
	for i, e := range r.entries {
		if e.inTab {
			continue
		}
		if !h.mayWrite() {
			return
		}
		n, final := r.base+i, i == len(r.entries)-1
		// The browser's entries after the router's last go as it is pushed.
		if h.last >= n && (i == 0 || h.at != n-1 && (!final || h.last == n)) {
			if !h.goTo(n) {
				return
			}
			h.write("replaceState", n, e.loc)
		} else {
			if !h.goTo(n - 1) {
				return
			}
			h.write("pushState", n, e.loc)
			h.drop(n + 1)
		}
		e.inTab = true
	}
	if r.base < h.first() {
		// The browser forgot some as others were pushed.
		h.sync()
		return
	}
	h.goTo(r.base + r.at)
}

// first returns the number of the first entry the browser can go back to
// in the app. Chrome does not always forget its oldest entry: it prefers
// those the user did nothing at, keeping a page before the app. So its
// Navigation API counts the app's; without one, the entries the tab had
// before count too.
func (h *tabHistory) first() int {
	entries, i, ok := tabEntries()
	if !ok {
		return h.last - js.Global().Get("history").Get("length").Int() + 1
	}
	n, numbered := entryNumber(historyState())
	if !numbered {
		n = h.at
	}
	for ; i > 0 && entries.Index(i-1).Get("sameDocument").Bool(); i-- {
		n--
	}
	return n
}

// tabEntries returns the tab's entries around the app's and the index of
// the one shown, in a browser with the Navigation API.
func tabEntries() (entries js.Value, at int, ok bool) {
	nav := js.Global().Get("navigation")
	if !nav.Truthy() || !nav.Get("currentEntry").Truthy() {
		return js.Value{}, 0, false
	}
	return nav.Call("entries"), nav.Get("currentEntry").Get("index").Int(), true
}

// forget drops the router's entries the browser forgot, as a location
// typed in, which BeforeNavigate refused, took the place of its first. If
// the one shown is among them, it and those after it are written anew from
// the browser's first on.
func (h *tabHistory) forget() {
	r, first := h.r, h.first()
	if r.base >= first {
		return
	}
	n := min(first-r.base, r.at)
	r.entries = r.entries[n:]
	r.at -= n
	r.base += n
	if r.base < first {
		r.entries = r.entries[:min(len(r.entries), h.last-first+1)]
		r.base = first
		for _, e := range r.entries {
			e.inTab = false
		}
	}
	r.changed()
}

// goTo takes the browser to entry n and reports whether it is there
// already: else popped goes on, once it is.
func (h *tabHistory) goTo(n int) bool {
	if n == h.at {
		return true
	}
	d := n - h.at
	if entries, i, ok := tabEntries(); ok && i+d >= entries.Length() {
		// The browser forgot some on the way.
		if d = entries.Length() - 1 - i; d <= 0 {
			h.drop(h.at + 1)
			h.sync()
			return false
		}
	}
	h.going, h.to = true, n
	js.Global().Get("history").Call("go", d)
	return false
}

// mayWrite reports whether the browser takes a change of its history now.
// Else sync goes on in a moment, or after the popstate that comes first.
func (h *tabHistory) mayWrite() bool {
	if time.Until(h.due) <= (writeBurst-1)*writeEvery {
		return true
	}
	if !h.waiting {
		h.waiting = true
		h.later(func() { h.waiting = false; h.sync() })
	}
	return false
}

// write records entry n, of location loc, in the browser's current one
// (replaceState) or a new one (pushState).
func (h *tabHistory) write(method string, n int, loc string) {
	if now := time.Now(); h.due.Before(now) {
		h.due = now
	}
	h.due = h.due.Add(writeEvery)
	js.Global().Get("history").Call(method, map[string]any{stateKey: n}, "", h.r.browserURLFor(loc))
	h.at, h.last = n, max(h.last, n)
}

// drop notes that the browser forgot its entries from the n-th on.
func (h *tabHistory) drop(n int) {
	h.last = n - 1
	for _, e := range h.r.entries[min(max(0, n-h.r.base), len(h.r.entries)):] {
		e.inTab = false
	}
}

// popped has the router follow the browser, which went to another of its
// entries, with its own buttons or as sync asked, or to a location typed
// into the address bar, which has no number. Where the router does not
// follow, sync takes the browser back. A user going elsewhere just as the
// browser goes where sync asked is taken back too, once it stands still:
// asked again at once, it could go both ways in turn.
func (h *tabHistory) popped(state js.Value, loc string) {
	if loc == "" {
		loc = "/"
	}
	h.pops++
	h.waiting = false // later drops what waited
	n, numbered := entryNumber(state)
	if numbered && h.going && n != h.to {
		h.at, h.last = n, max(h.last, n)
		if k := h.to - h.r.base; h.again && k >= 0 && k < len(h.r.entries) {
			// Nor did it from a standstill: the browser forgot the entry,
			// which is written here, and sync writes those after it.
			if n > h.to {
				h.write("replaceState", h.to, h.r.entries[k].loc)
				h.drop(h.to + 1)
				h.r.entries[k].inTab = true
			} else {
				h.drop(n + 1)
			}
		}
		h.later(func() { h.going = false; h.sync(); h.again = h.going })
		return
	}
	h.again = false
	asked := h.going
	h.going = false
	if numbered {
		h.at, h.last = n, max(h.last, n)
		if k := n - h.r.base; k >= 0 && k < len(h.r.entries) && h.r.entries[k].loc != loc {
			// One of the same number left from before others were written.
			h.r.entries[k].inTab = false
		}
	} else {
		n = h.at + 1
		h.drop(n)
		h.write("replaceState", n, loc)
	}
	if !numbered || !asked {
		h.popping = true
		if !h.overlayBlocked(n, numbered) {
			h.follow(n, loc, numbered)
		}
		h.popping = false
	}
	h.sync()
}

// overlayBlocked handles a browser Back or Forward while an overlay is open
// above the router: going back closes the topmost overlay that Escape closes,
// and a modal layer holds both Back and Forward from changing the page under
// it, so sync takes the browser back to the current entry.
func (h *tabHistory) overlayBlocked(n int, numbered bool) bool {
	if !numbered || h.e == nil || h.e.closed {
		return false
	}
	cur := h.r.base + h.r.at
	if n == cur {
		return false
	}
	below := h.e.routerLayer(h.r)
	if n < cur {
		if s, l := h.e.overlayForBack(below); s != nil {
			h.e.handle(s.fn)
			return true
		} else if l != nil {
			h.e.handle(l.dismiss)
			return true
		}
	}
	return h.e.topModal() > below
}

// routerLayer returns the index of the topmost layer holding r's view in e,
// or -1 when r is in the window's main content.
func (e *engine) routerLayer(r *Router) int {
	top := -1
	for _, v := range r.views {
		if v.c.e == e && v.level == 0 {
			if i := e.layerIndex(v.box.id); i > top {
				top = i
			}
		}
	}
	return top
}

// overlayForBack returns the Escape overlay shortcut or dismissible layer
// above below that a browser Back closes, or neither when none does.
// Passive no-input layers such as tooltips are ignored.
func (e *engine) overlayForBack(below int) (*overlayShortcut, *layer) {
	floor := max(below+1, e.topModal())
	var esc *layer
	escAt := floor - 1
	for i := len(e.layers) - 1; i >= floor; i-- {
		l := e.layers[i]
		if l.flags&layerEscape != 0 && l.flags&layerNoInput == 0 && l.dismiss != nil && !e.inertTree(l.root) {
			esc, escAt = l, i
			break
		}
	}
	// An OverlayShortcut for Escape on or above esc takes precedence, as
	// in engine.key (overlayKeys before escapeLayer).
	if st, _ := e.inputs.(*inputState); st != nil && st.overlayList != nil {
		minAt := max(floor, escAt)
		best, bestAt := (*overlayShortcut)(nil), minAt-1
		list := *st.overlayList
		for i := len(list) - 1; i >= 0; i-- {
			s := list[i]
			id := s.el.node()
			if id == 0 || s.key != KeyEscape || s.mods != 0 || !e.shown(id) || e.inertTree(id) {
				continue
			}
			if at := e.layerIndex(id); at > bestAt && at >= minAt {
				best, bestAt = s, at
			}
		}
		if best != nil {
			return best, nil
		}
	}
	return nil, esc
}

// follow shows the router's entry n: one it has; next to its first or
// last, as after a reload, where it had none before, a new one there; and
// a location typed, as a page pushed.
func (h *tabHistory) follow(n int, loc string, numbered bool) {
	r := h.r
	k := n - r.base
	if !numbered {
		r.Push(loc)
		return
	}
	if k >= 0 && k < len(r.entries) {
		r.Go(k - r.at)
		return
	}
	kind := NavigateForward
	if k < 0 {
		kind = NavigateBack
	}
	loc, p, ok := r.resolve(loc)
	if !ok || !r.allow(loc, kind) {
		return
	}
	e := &routeEntry{loc: loc, inTab: true}
	switch k {
	case -1:
		e.pages, _ = r.shared(r.entries[0], p)
		r.entries = append([]*routeEntry{e}, r.entries...)
		r.base--
		r.at, r.step = 0, -1
		r.changed()
	case len(r.entries):
		r.at = k - 1
		e.pages, _ = r.shared(r.entries[r.at], p)
		r.add(e)
	default:
		// The entry starts the history anew, but its number still tells
		// which way the browser went.
		r.step = k - r.at
		r.entries, r.at, r.base = []*routeEntry{e}, 0, n
		r.changed()
	}
}

// entryNumber returns the number of the entry with state, if it has one.
func entryNumber(state js.Value) (int, bool) {
	if state.Type() != js.TypeObject || state.Get(stateKey).Type() != js.TypeNumber {
		return 0, false
	}
	return state.Get(stateKey).Int(), true
}

// historyState returns history.state.
func historyState() js.Value { return js.Global().Get("history").Get("state") }

// browserBase returns BasePath as a URL's path starts with it, escaped and
// without the slash at its end: "" for the root.
func (r *Router) browserBase() string {
	u := url.URL{Path: path.Clean("/" + r.BasePath)}
	return strings.TrimSuffix(u.EscapedPath(), "/")
}

// browserURLFor returns the URL of loc, relative to the tab's.
func (r *Router) browserURLFor(loc string) string {
	if r.HistoryMode == HistoryPath {
		return r.browserBase() + loc
	}
	return "#" + loc
}

// browserURL returns the URL of the page shown, relative to the tab's.
func (r *Router) browserURL() string {
	return r.browserURLFor(r.current().loc)
}

// firstLocation returns the location the router starts at as it takes over
// the tab, at URL u with the history.state given: u's, but the router's own
// first page where the app opens at its root, which names no page. An entry
// the router made there, as before a reload, is its page "/".
func (r *Router) firstLocation(u, state js.Value) string {
	loc := r.browserLocation(u)
	if _, ok := entryNumber(state); !ok && r.HistoryMode == HistoryPath && loc == "/" {
		return r.current().loc
	}
	return loc
}

// browserLocation returns the location in URL u, a Location or a URL: its
// path under BasePath and its query with HistoryPath, else the one in its
// fragment, "" without one: "#/notes/42" is "/notes/42".
func (r *Router) browserLocation(u js.Value) string {
	if r.HistoryMode == HistoryPath {
		p := path.Clean(escapeParts(u.Get("pathname").String()))
		base := r.browserBase()
		if p == base {
			p = "/"
		} else if strings.HasPrefix(p, base+"/") {
			p = p[len(base):]
		}
		return p + u.Get("search").String()
	}
	hash := u.Get("hash").String()
	loc, ok := strings.CutPrefix(hash, "#")
	if !ok || !strings.HasPrefix(loc, "/") {
		return ""
	}
	return loc
}
