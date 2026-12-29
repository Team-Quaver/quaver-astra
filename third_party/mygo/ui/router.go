package ui

import (
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
)

// Router keeps the history of the pages of a window, or of a part of one,
// as a browser does for a tab: the page shown, those before it that Back
// returns to, and those after it that Forward goes to again. A page is a
// path, as "/notes/42?tab=info", and View makes the one shown. Make a
// router once, in the app's state, and show its pages in the view:
//
//	app := &notesApp{router: ui.NewRouter("/notes")}
//
//	func (app *notesApp) view() {
//		app.router.View(func(r *ui.Route) {
//			switch {
//			case r.Match("/notes"):
//				r.Title("Notes")
//				app.notes()
//			case r.Match("/notes/{id}"):
//				r.Title("Note")
//				app.note(r.Param("id"))
//			default:
//				ui.Text("Not found")
//			}
//		})
//	}
//
// The function given to View runs once for each page, as the router first
// shows it, and makes its elements: a page's path does not change, and
// what changes in it follows signals, as anywhere in a view. Push goes to
// a page and Back comes back, as do Cmd+[ and Cmd+] on macOS, Alt+Left and
// Alt+Right elsewhere, the back and forward buttons of a mouse,
// BackButton and ForwardButton, and Links to paths in its pages.
//
// A page can be a layout around the pages of the rest of the path, which
// Route.View shows: the layout stays, keeping its state, as they change
// inside it.
//
// By default the router keeps the elements of the ten hidden pages
// nearest the one shown in the history, on both sides: going back to one
// finds it scrolled where it was, with what was typed, and the keyboard
// focus where it was. Going to a page moves the focus into it, unless the focus
// is outside the router, as in a sidebar choosing the pages, where it
// stays. Showing a page lays out and paints only the router's box.
//
// The zero Router shows "/". Its methods that read where it is (Path,
// Location, Query, Title, CanGoBack, CanGoForward) are read as signals
// are: a binding reading them follows the router. Change it on the main
// thread: from another goroutine, in Context.Post.
//
// Pages slide or fade in (Transition). On phones a finger takes the page
// shown back as it swipes from the screen's edge on iOS, and as Android's
// predictive back goes, the page before showing beneath it.
type Router struct {
	// Transition is how pages replace each other, and Animation, if set,
	// how they move: by default easing out over 250 ms as they slide,
	// 150 ms as they fade, and 300 ms as they fade into each other
	// (PageMatch). Route.Transition and Route.Animation override them
	// for a page.
	Transition PageTransition
	Animation  *Animation

	// HistoryMode chooses how the router follows the browser's history.
	// BasePath is the directory holding the app with HistoryPath, as
	// "/app" (default "/"). Set both before View. Elsewhere they have no effect.
	HistoryMode HistoryMode
	BasePath    string

	// MaxKeepAlive is how many pages each View keeps besides the one
	// shown, those nearest it in the history: ten when zero, none when
	// negative.
	MaxKeepAlive int

	// SystemStack has phones show the pages as the system's own stack of
	// screens: the history up to the page shown is the stack, under the
	// system's navigation bar, which shows the title of the page
	// (Route.Title) and a back button. On iOS the system moves the pages,
	// as UIKit's navigation controller does, with its swipe back from the
	// left edge; on Android the bar is Material's toolbar, over the pages
	// as the router moves them. Set it before the View of the window's
	// first router, which fills the window, and show no bar of your own
	// while InSystemStack reports it:
	//
	//	app.router.SystemStack = true
	//	if !app.router.InSystemStack() {
	//		ui.Row().Children(func() {
	//			ui.BackButton(app.router)
	//			ui.Text(app.router.Title)
	//		})
	//	}
	//	app.router.View(app.page)
	//
	// Elsewhere, as on desktops and in browsers, it changes nothing.
	SystemStack bool

	// DisableEdgeSwipe leaves drags from the leading edge to the page,
	// for example to open a drawer. It turns off only MyGo's swipe back.
	// The back key, BeginBack and the system's own gestures still work.
	DisableEdgeSwipe bool

	// BeforeNavigate, when set, is asked before the router goes to another
	// page, whatever asks for it: Push and the router's other methods,
	// Links, BackButton and ForwardButton, the keys, a swipe back, the
	// system's stack (SystemStack) and a browser's own buttons and address
	// bar. Returning false stays on the page shown. Going to another page
	// in it, as to a sign-in, which does not ask again, takes the place of
	// what it was asked about, whatever it returns.
	BeforeNavigate func(NavigationEvent) bool

	entries []*routeEntry
	at      int
	// base numbers entries[0] among all the entries the history had, as
	// the oldest go.
	base  int
	pages uint64
	// rev changes as the router does, waking what reads it, and made as
	// it makes and drops pages.
	rev, made *reactive.Signal[uint64]
	// live are the pages made, by id, at every level; layouts the parts
	// of the path the pages holding a Route.View take.
	live    map[uint64]*routePage
	layouts map[uint64]int
	// views are the views showing the router's pages, at every level,
	// which a gesture going back finds the page it moves in.
	views []*routeView
	// stacked is set while the window shows the pages as the system's
	// stack (router_stack.go), stackMoves while the system moves them
	// itself.
	stacked, stackMoves bool
	// popChanged wakes the stack when a page adds or removes a PreventPop binding.
	popChanged *reactive.Signal[struct{}]
	// moving tracks Transitioning lazily once read.
	moving *reactive.Signal[bool]
	// step is the way the latest page change went in the history, which
	// PageSlide slides by. Push, Forward, ReplaceForward and Reset go
	// forward (above 0), Back goes back (below 0) and Replace stays at 0.
	step int
	// asking is set while BeforeNavigate runs.
	asking bool
}

// NavigationEvent is where a Router is about to go (Router.BeforeNavigate).
type NavigationEvent struct {
	// From and To are the locations of the page shown and of the one asked
	// for, as "/notes/42?tab=info".
	From, To string
	Kind     NavigationKind
}

// NavigationKind is how a Router goes to a page.
type NavigationKind uint8

const (
	// NavigatePush goes to a page after the one shown: Push, a Link, or an
	// address typed into a browser.
	NavigatePush NavigationKind = iota
	// NavigateReplace shows a page in place of the one shown, as Replace,
	// ReplaceForward, Reset or a browser opening the app at an address.
	NavigateReplace
	// NavigateBack and NavigateForward go through the history.
	NavigateBack
	NavigateForward
)

// HistoryMode chooses how a Router uses the browser tab's history.
type HistoryMode uint8

const (
	HistoryHash   HistoryMode = iota // Keep the location in the URL's fragment, as "#/notes/42".
	HistoryPath                      // Use the URL's path and query, as "/notes/42?tab=info".
	HistoryMemory                    // Leave the tab's history to another router.
)

// PageTransition is how a Router's pages replace each other.
type PageTransition uint8

const (
	// PageAuto slides a page in from the right going deeper, as from
	// "/notes" to "/notes/42", and out to the right going back; pages
	// across, as from "/notes" to "/settings", fade in. Where the desktop
	// asks for less motion, they all fade.
	PageAuto PageTransition = iota
	// PageFade fades pages in.
	PageFade
	// PageNone shows pages at once.
	PageNone
	// PageMatch fades the page going out as the page coming fades in,
	// while the elements of a Transition's Match in the page coming move
	// from where those of the same key showed in the page going out, as
	// a photo of a grid growing into the photo's own page. Only elements
	// the page makes as it comes match: a page kept in the history fades.
	PageMatch
	// PageSlide slides a page in from the right going forward in the
	// history, whatever the paths, as from "/explore" to "/item/42", and
	// out to the right going back, as a navigation stack does; a page
	// replacing another fades in with Replace and slides in with
	// ReplaceForward or Reset. Where the desktop asks for less motion,
	// they all fade.
	PageSlide
	// PageSlideFade goes as PageSlide, but as Android's own activities
	// do: the page in front comes in from 96 DIPs away as it fades in, the
	// page under it moving 96 DIPs the other way, and goes back out the
	// same way. A gesture going back slides as PageSlide, following the
	// finger; Android's back key goes back with the fade.
	PageSlideFade
)

// How long pages take to slide, to fade in, and to fade into each other.
const (
	slideTime     = 250 * time.Millisecond
	slideFadeTime = 450 * time.Millisecond
	fadeTime      = 150 * time.Millisecond
	matchTime     = 300 * time.Millisecond
)

// slideFadeDistance is how far PageSlideFade moves pages, in DIPs, as
// Android's activity_open_enter and activity_close_exit do.
const slideFadeDistance = 96

// routeEntry is an entry of the history: a location of a page.
type routeEntry struct {
	loc string // the path, escaped, and the query
	// pages are the pages showing the entry: View's, then those of each
	// Route.View inside, given as they are first shown. An entry pushed
	// shares the pages of the layouts whose part of the path it keeps,
	// and all of them for the same path with another query.
	pages []uint64
	// key tells the entry's screen apart in the system's stack, 0 until it
	// goes onto it, as it asks whether it hides the bar of tabs; title is
	// the last title of its innermost page, kept as the page goes.
	key        uint64
	hideTabs   bool
	preventPop bool
	title      string
	// inTab says the browser's history has the entry (tabHistory).
	inTab bool
	// restoring is set on entries unmarshaled from JSON until their pages
	// are first built and their shared layouts rediscovered.
	restoring bool
}

// keptPages is how many pages of the history besides the one shown keep
// their elements.
const keptPages = 10

// NewRouter returns a router showing the page at path.
func NewRouter(path string) *Router {
	r := &Router{}
	r.Replace(path)
	return r
}

// allow asks BeforeNavigate whether to go from the page shown to the one
// at to: not when it says no, nor once it went to another page itself.
func (r *Router) allow(to string, kind NavigationKind) bool {
	if r.BeforeNavigate == nil || r.asking {
		return true
	}
	rev := r.signal().Peek()
	cur := r.current()
	from := cur.loc
	if keep, samePath := r.shared(cur, escapedPathOf(to)); !samePath {
		r.commitComposition(keep)
		if r.signal().Peek() != rev {
			return false
		}
	}
	ev := NavigationEvent{From: from, To: to, Kind: kind}
	r.asking = true
	defer func() { r.asking = false }()
	ok := reactive.Untrack(func() bool { return r.BeforeNavigate(ev) })
	return ok && r.signal().Peek() == rev
}

// commitComposition keeps the word an input method composes in a text
// input of a page that is leaving (those not in keep), as leaving the
// page would: what is asked about leaving it finds the word in the
// input's value. The input keeps the focus, for the page may stay. It
// reports whether a composition was committed.
func (r *Router) commitComposition(keep []uint64) (committed bool) {
	for _, v := range r.views {
		e := v.c.e
		if v.level > 0 || e.focused == 0 || !e.within(e.focused, v.box.id) {
			continue
		}
		if len(keep) > 0 {
			if pg := r.pageOf(e, e.focused); pg != nil && slices.Contains(keep, pg.id) {
				continue
			}
		}
		if ed, ok := e.editor().(interface{ finishComposition() bool }); ok {
			var did bool
			e.handle(func() { did = ed.finishComposition() })
			if did {
				committed = true
			}
		}
	}
	return committed
}

// pageOf returns the innermost page of r containing id, nil if none.
func (r *Router) pageOf(e *engine, id nodeID) *routePage {
	for ; id != 0; id = e.n(id).parent {
		if x := e.ext[id]; x != nil {
			if pg, ok := x.widget.(*routePage); ok && pg.view.r == r {
				return pg
			}
		}
	}
	return nil
}

// signal returns the signal that changes with the router.
func (r *Router) signal() *reactive.Signal[uint64] {
	if r.rev == nil {
		r.rev = reactive.NewSignal[uint64](0).OwnedWrite()
	}
	return r.rev
}

// madeSignal returns the signal that changes as pages are made and
// dropped, which titles follow.
func (r *Router) madeSignal() *reactive.Signal[uint64] {
	if r.made == nil {
		r.made = reactive.NewSignal[uint64](0).OwnedWrite()
	}
	return r.made
}

// Only the stack follows these changes. A Dynamic that reads Title can
// itself register a PreventPop binding each time it runs.
func (r *Router) popSignal() *reactive.Signal[struct{}] {
	if r.popChanged == nil {
		r.popChanged = reactive.NewSignalFunc(struct{}{}, nil).OwnedWrite()
	}
	return r.popChanged
}

// track subscribes what is being bound to the router's changes.
func (r *Router) track() { r.signal().Get() }

// changed wakes what follows the router.
func (r *Router) changed() {
	s := r.signal()
	s.Set(s.Peek() + 1)
}

// current returns the entry shown, "/" for the zero Router.
func (r *Router) current() *routeEntry {
	if len(r.entries) == 0 {
		r.entries, r.at = []*routeEntry{{loc: "/"}}, 0
	}
	return r.entries[r.at]
}

// pageAt returns the page showing entry e at a level, giving it one the
// first time.
func (r *Router) pageAt(e *routeEntry, level int) uint64 {
	for len(e.pages) <= level {
		r.pages++
		e.pages = append(e.pages, r.pages)
		if e.restoring {
			r.restoreSharing(e, len(e.pages)-1, -1)
		}
	}
	return e.pages[level]
}

// resolve returns the location of target, relative to the page shown as
// a link in a web page is: its path made absolute and clean, and its
// query. p is the path, escaped.
func (r *Router) resolve(target string) (loc, p string, ok bool) {
	ref, err := url.Parse(target)
	if err != nil {
		return "", "", false
	}
	base := &url.URL{Path: "/"}
	if len(r.entries) > 0 {
		base, _ = url.Parse(r.entries[r.at].loc)
	}
	u := base.ResolveReference(ref)
	p = path.Clean("/" + escapeParts(u.EscapedPath()))
	loc = p
	if u.RawQuery != "" {
		query := "?" + u.RawQuery
		if h := getBrowserHistory(); h != nil {
			query = h.query(r.HistoryMode, query)
		}
		loc += query
	}
	return loc, p, true
}

// escapeParts escapes each part of an escaped path anew, all the same way
// however they were, an escaped slash staying one.
func escapeParts(escaped string) string {
	parts := strings.Split(escaped, "/")
	for i, s := range parts {
		if s, err := url.PathUnescape(s); err == nil {
			u := url.URL{Path: "/" + s}
			parts[i] = strings.ReplaceAll(u.EscapedPath()[1:], "/", "%2F")
		}
	}
	return strings.Join(parts, "/")
}

// shared returns the pages of entry e that an entry of path p, escaped,
// shares, and whether the path is the same. A change of query alone
// keeps all pages, a change of path only the layouts the paths share.
func (r *Router) shared(e *routeEntry, p string) ([]uint64, bool) {
	old := escapedPathOf(e.loc)
	if p == old {
		return slices.Clone(e.pages), true
	}
	parts, from := pathParts(p), pathParts(old)
	n := 0
	for n < len(e.pages) {
		k, ok := r.layouts[e.pages[n]]
		if !ok || k > len(parts) || k > len(from) || !slices.Equal(parts[:k], from[:k]) {
			break
		}
		n++
	}
	return slices.Clone(e.pages[:n]), false
}

// Push goes to the page at target, after the page shown, whose later
// pages it forgets: an absolute path, as "/notes/42", or one relative to
// the page shown, as a link in a web page, as "?tab=info" or "../". Going
// to the page shown does nothing. The same path with another query is
// the same page, keeping its elements, in another entry of the history,
// and layouts whose part of the path stays stay too.
func (r *Router) Push(target string) {
	cur := r.current()
	loc, p, ok := r.resolve(target)
	if !ok || loc == cur.loc || !r.allow(loc, NavigatePush) {
		return
	}
	e := &routeEntry{loc: loc, restoring: cur.restoring}
	e.pages, _ = r.shared(cur, p)
	r.add(e)
}

// add shows entry e after the one shown, forgetting those after it.
func (r *Router) add(e *routeEntry) {
	r.entries = append(r.entries[:r.at+1], e)
	if n := len(r.entries) - maxHistory; n > 0 {
		r.entries = r.entries[n:]
		r.base += n
	}
	r.at = len(r.entries) - 1
	r.step = 1
	r.changed()
	if h := getBrowserHistory(); h != nil {
		h.moved(r)
	}
}

// Replace shows the page at target in place of the page shown, in its
// entry of the history, as after a page moved: Back does not return to
// the page replaced. The same path with another query is the same page,
// keeping its elements, as a search page following what is typed.
func (r *Router) Replace(target string) { r.replace(target, 0) }

// ReplaceForward is Replace with the forward motion of Push for PageSlide
// and PageSlideFade, as for the first page after a splash or a sign-in.
// Other transitions show it as Replace does.
func (r *Router) ReplaceForward(target string) { r.replace(target, 1) }

func (r *Router) replace(target string, step int) {
	loc, p, ok := r.resolve(target)
	if !ok || len(r.entries) > 0 && r.entries[r.at].loc == loc || !r.allow(loc, NavigateReplace) {
		return
	}
	e := &routeEntry{loc: loc}
	if len(r.entries) == 0 {
		r.entries = []*routeEntry{e}
	} else {
		e.restoring = r.entries[r.at].restoring
		var samePath bool
		e.pages, samePath = r.shared(r.entries[r.at], p)
		if samePath {
			// Back and a change of query in one handler still go back.
			step = r.step
		}
		r.entries[r.at] = e
	}
	r.step = step
	r.changed()
	if h := getBrowserHistory(); h != nil {
		h.moved(r)
	}
}

// Reset shows target as ReplaceForward does and forgets the router's
// entries before and after it, even when target is the location shown.
// In a browser the tab keeps its other entries.
func (r *Router) Reset(target string) {
	loc, p, ok := r.resolve(target)
	if !ok {
		return
	}
	cur := r.current()
	e := cur
	if loc == cur.loc {
		if len(r.entries) == 1 {
			return
		}
	} else {
		if !r.allow(loc, NavigateReplace) {
			return
		}
		e = &routeEntry{loc: loc}
		var samePath bool
		e.pages, samePath = r.shared(cur, p)
		if !samePath {
			r.step = 1
		}
	}
	// Keep the number of the current entry in the browser tab.
	r.base += r.at
	r.entries, r.at = []*routeEntry{e}, 0
	r.changed()
	if h := getBrowserHistory(); h != nil {
		h.moved(r)
	}
}

// Back shows the page before, if any.
func (r *Router) Back() { r.Go(-1) }

// userBack goes back n pages as the user asks to, unless a page on the way
// prevents it (Route.PreventPop): the page shown, if it does, hears of the
// attempt.
func (r *Router) userBack(n int) {
	if r.at > 0 && n > 0 {
		cur := r.current()
		at := max(0, r.at-n)
		shared, samePath := r.shared(cur, escapedPathOf(r.entries[at].loc))
		if !samePath || r.hasPreventPop(n) {
			var keep []uint64
			for _, id := range shared {
				if pg := r.live[id]; pg == nil || pg.preventPop.current() == nil {
					keep = append(keep, id)
				}
			}
			rev := r.signal().Peek()
			if r.commitComposition(keep) {
				// PreventPop's bindings follow the value.
				reactive.Flush()
				if r.signal().Peek() != rev {
					r.giveUpPeek()
					return
				}
			}
		}
	}
	if cur := r.current(); r.at > 0 && r.prevents(cur) {
		r.popAttempt()
		r.giveUpPeek()
		return
	}
	for i := r.at - 1; i > max(0, r.at-n); i-- {
		if r.prevents(r.entries[i]) {
			r.giveUpPeek()
			return
		}
	}
	r.Go(-n)
}

// hasPreventPop reports whether any live page being popped by userBack(n)
// has a PreventPop binding.
func (r *Router) hasPreventPop(n int) bool {
	for i := r.at; i > max(0, r.at-n); i-- {
		for _, id := range r.entries[i].pages {
			if pg := r.live[id]; pg != nil && pg.preventPop.current() != nil {
				return true
			}
		}
	}
	return false
}

// giveUpPeek slides back any back gesture whose previewed entry is not the
// one now shown.
func (r *Router) giveUpPeek() {
	for _, v := range r.views {
		if v.giveUp != nil && v.peek.entry != r.entries[r.at] {
			v.giveUp()
		}
	}
}

// preventingPop returns the innermost page that prevents a pop of e and
// whether any page of e is live.
func (r *Router) preventingPop(e *routeEntry, read func(*reactive.Signal[bool]) bool) (*routePage, bool) {
	live := false
	for _, id := range slices.Backward(e.pages) {
		if pg := r.live[id]; pg != nil {
			live = true
			if on := pg.preventPop.current(); on != nil && read(on) {
				return pg, true
			}
		}
	}
	return nil, live
}

// prevents reports whether a page of entry e prevents its pop now.
func (r *Router) prevents(e *routeEntry) bool {
	pg, _ := r.preventingPop(e, (*reactive.Signal[bool]).Peek)
	return pg != nil
}

// popAttempt tells the page shown that the user tried to leave it, if it
// prevents that.
func (r *Router) popAttempt() {
	if pg, _ := r.preventingPop(r.current(), (*reactive.Signal[bool]).Peek); pg != nil {
		r.commitComposition(nil)
		if fn := pg.onPopAttempt.current(); fn != nil {
			fn()
		}
	}
}

// Forward shows the page after, which Back left, if any.
func (r *Router) Forward() { r.Go(1) }

// Go moves n pages through the history: back for a negative n, forward
// for a positive one, as far as it goes.
func (r *Router) Go(n int) {
	r.current()
	at := max(0, min(r.at+n, len(r.entries)-1))
	if at == r.at {
		return
	}
	kind := NavigateBack
	if at > r.at {
		kind = NavigateForward
	}
	if !r.allow(r.entries[at].loc, kind) {
		// A gesture that asked to go back slides its page back, unless
		// BeforeNavigate went to the page it shows: it goes on from there.
		r.giveUpPeek()
		return
	}
	r.step = at - r.at
	r.at = at
	r.changed()
	if h := getBrowserHistory(); h != nil {
		h.moved(r)
	}
}

// History returns a copy of the locations up to and including the current
// entry, oldest first. Forward entries are excluded. To persist complete
// navigation, including its current index, marshal the Router itself as JSON.
func (r *Router) History() []string {
	r.track()
	r.current()
	h := make([]string, r.at+1)
	for i := range h {
		h[i] = r.entries[i].loc
	}
	return h
}

// Transitioning reports whether any view of the router has a page
// transition or back gesture in progress. It is read as a signal is:
// a binding reading it follows transitions and gestures as they start
// and end.
func (r *Router) Transitioning() bool {
	if r.moving == nil {
		r.moving = reactive.NewSignal(r.isTransitioning()).OwnedWrite()
	}
	return r.moving.Get()
}

func (r *Router) isTransitioning() bool {
	for _, v := range r.views {
		if v.moving != [2]*routePage{} || v.peek != nil {
			return true
		}
	}
	return false
}

func (r *Router) syncTransitioning() {
	if r.moving != nil {
		r.moving.Set(r.isTransitioning())
	}
}

// browserHistoryStore is the browser tab's history, which the first router
// of a page in a browser follows (router_js.go), nil elsewhere.
type browserHistoryStore interface {
	query(mode HistoryMode, query string) string
	claim(r *Router, e *engine)
	// moved has the tab's history follow r's, which changed.
	moved(r *Router)
}

// CanGoBack reports whether there is a page to go back to, and
// CanGoForward one to go forward to.
func (r *Router) CanGoBack() bool { r.track(); return r.at > 0 }

func (r *Router) CanGoForward() bool { r.track(); return r.at < len(r.entries)-1 }

// Path returns the path of the page shown, as "/notes/42", without its
// query.
func (r *Router) Path() string { r.track(); return pathOf(r.current().loc) }

// Location returns the path and the query of the page shown, as
// "/notes/42?tab=info", which Push and Replace take, to show the page
// again when the app starts.
func (r *Router) Location() string { r.track(); return r.current().loc }

// Query returns the value of the query parameter name of the page shown,
// "" if it has none.
func (r *Router) Query(name string) string { r.track(); return queryOf(r.current().loc, name) }

// Title returns the title of the page shown, as its Route set it: of the
// innermost page inside layouts that has one.
func (r *Router) Title() string {
	r.track()
	return r.titleOf(r.current())
}

// titleOf returns the title of entry e.
func (r *Router) titleOf(e *routeEntry) string {
	r.madeSignal().Get()
	return r.entryTitle(e, (*reactive.Signal[string]).Get)
}

// entryTitle returns the title of entry e, reading those of its pages with
// read: the last it had while its innermost page is not made.
func (r *Router) entryTitle(e *routeEntry, read func(*reactive.Signal[string]) string) string {
	for i, id := range slices.Backward(e.pages) {
		pg := r.live[id]
		if pg == nil {
			if i == len(e.pages)-1 && e.title != "" {
				return e.title
			}
			continue
		}
		if t := read(pg.title); t != "" {
			return t
		}
	}
	return ""
}

// isPath reports whether a link's target is a path within the app, as
// "/notes/42", "edit" or "?tab=info", rather than a URL with a scheme.
func isPath(target string) bool {
	u, err := url.Parse(target)
	return err == nil && u.Scheme == "" && u.Host == "" && u.Opaque == ""
}

// pathOf returns the path of a location, unescaped.
func pathOf(loc string) string {
	if u, err := url.Parse(loc); err == nil {
		return u.Path
	}
	return loc
}

// escapedPathOf returns the path of a location, escaped.
func escapedPathOf(loc string) string {
	if u, err := url.Parse(loc); err == nil {
		return u.EscapedPath()
	}
	return loc
}

// segmentsOf returns the parts of the path of a location, each unescaped,
// so that an escaped slash stays inside its part.
func segmentsOf(loc string) []string {
	u, err := url.Parse(loc)
	if err != nil {
		return nil
	}
	parts := pathParts(u.EscapedPath())
	for i, s := range parts {
		if p, err := url.PathUnescape(s); err == nil {
			parts[i] = p
		}
	}
	return parts
}

// queryOf returns the value of a query parameter of a location.
func queryOf(loc, name string) string {
	if u, err := url.Parse(loc); err == nil {
		return u.Query().Get(name)
	}
	return ""
}

// pathParts returns the parts of a path between slashes.
func pathParts(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

// Route is a page a Router's View makes: Match tells its path apart and
// Param reads the parts of the path the pattern matched.
type Route struct {
	router *Router
	page   *routePage
	view   *routeView
	entry  *routeEntry
	level  int
	// segments are the parts of the path, unescaped, from part offset of
	// the whole path for the pages of a Route.View. params are what the
	// last pattern matched took, base what the patterns of the layouts
	// around took, and rest where its {name...} started, -1 without one.
	segments     []string
	offset       int
	params, base [][2]string
	rest         int
}

// Path returns the path of the page, as "/notes/42"; in a Route.View, the
// part of the path its layout leaves, as "/fonts" of "/settings/fonts".
func (r *Route) Path() string { return "/" + strings.Join(r.segments, "/") }

// Match reports whether the page's path matches pattern, whose parts
// between slashes are either the same as the path's or wildcards: {name}
// takes any one part, and {name...}, at the end, the rest of the path,
// which may be empty. Param returns what they took. A slash at the end of
// the path or the pattern makes no difference.
//
//	case r.Match("/notes/{id}"):        // "/notes/42"
//	case r.Match("/files/{path...}"):   // "/files", "/files/docs/a.txt"
func (r *Route) Match(pattern string) bool {
	parts := pathParts(pattern)
	var params [][2]string
	for i, p := range parts {
		if len(p) < 2 || p[0] != '{' || p[len(p)-1] != '}' {
			if i >= len(r.segments) || r.segments[i] != p {
				return false
			}
			continue
		}
		name := p[1 : len(p)-1]
		if rest, ok := strings.CutSuffix(name, "..."); ok {
			if i != len(parts)-1 {
				panic("ui: {" + name + "} does not end the pattern " + pattern)
			}
			params = append(params, [2]string{rest, strings.Join(r.segments[min(i, len(r.segments)):], "/")})
			r.params, r.rest = params, min(i, len(r.segments))
			return true
		}
		if i >= len(r.segments) {
			return false
		}
		params = append(params, [2]string{name, r.segments[i]})
	}
	if len(parts) != len(r.segments) {
		return false
	}
	r.params, r.rest = params, -1
	return true
}

// Param returns what the wildcard name of the pattern Match last matched
// took, unescaped, or of a layout's around, "" if none has it.
func (r *Route) Param(name string) string {
	for _, ps := range [2][][2]string{r.params, r.base} {
		for i := len(ps) - 1; i >= 0; i-- {
			if ps[i][0] == name {
				return ps[i][1]
			}
		}
	}
	return ""
}

// Query returns the value of the query parameter name of the entry
// showing the page, "" if it has none. It is read as a signal is: the
// same page shows the entries of its path with any query, and a binding
// reading Query follows them.
func (r *Route) Query(name string) string { return queryOf(r.page.loc.Get(), name) }

// Location returns the location (path and query) of the entry showing
// the page, as "/notes/42?tag=a&tag=b". It is read as a signal is: the
// same page shows the entries of its path with any query, and a binding
// reading Location follows them without following other pages of the
// router.
func (r *Route) Location() string { return r.page.loc.Get() }

// Active reports whether the page is currently shown by the router,
// including through any enclosing layouts. It is read as a signal is:
// a binding or effect reading Active runs again as the page becomes
// active or goes into the history cache.
func (r *Route) Active() bool { return r.page.active.Get() }

// Title names the page: a string, or a function, signal or memo giving
// one. Router.Title returns it, BackButton and ForwardButton list it, and
// assistive technology reads it as the page's name. Inside a layout, the
// title of the page inside names the entry of the history.
func (r *Route) Title[V StringValue](v V) {
	bindString(v, func(s string) { r.page.title.Set(s) })
}

// KeepAlive sets whether the router may keep the page when it leaves
// the screen. Call KeepAlive(false) in View to drop it after its exit
// transition and make it anew on return.
func (r *Route) KeepAlive(keep bool) { r.page.noKeepAlive = !keep }

// Transition overrides the router's Transition when going forward to
// this page, replacing another with it or going back from it. PageNone
// shows the change at once.
func (r *Route) Transition(t PageTransition) {
	r.page.transition, r.page.hasTransition = t, true
}

// Animation overrides the router's Animation for the same changes as
// Transition, whether or not the page sets a transition of its own.
func (r *Route) Animation(a Animation) { r.page.anim = &a }

// HideTabs hides the bar of tabs while the page shows, when v is true, as
// UIKit's hidesBottomBarWhenPushed: on a phone, in a bar of tabs, the bar
// goes away while the page shows, and comes back when the router goes back
// to a page that does not hide it. It takes a bool, or a function, signal
// or memo giving one. As with UIKit, the page asks as it goes onto the
// stack: v changing while the page stays there changes nothing. It has no
// effect on desktops, which have no bar of tabs, nor on a router without
// SystemStack, whose pages the content shows itself; the router's first
// page shows in the window itself, which the bar of tabs belongs to, and
// does not hide it.
func (r *Route) HideTabs[V BoolValue](v V) {
	bindBool(v, func(on bool) { r.page.hideTabs = on })
}

// PreventPop keeps the user from going back from this page while v is true,
// as one with edits not saved: the Back key and its shortcuts, BackButton,
// a swipe back, Android's back and the back button of the system's stack
// (SystemStack) call OnPopAttempt instead. It takes a bool, or a function,
// signal or memo giving one. Router.Back and the router's other methods
// still leave the page, as an app does once the user agrees. On iOS,
// UIKit's swipe back in the system's stack is off meanwhile, calling
// nothing. A browser's own Back button leaves the page, which
// Router.BeforeNavigate can refuse, and the first page has nothing to go
// back to.
func (r *Route) PreventPop[V BoolValue](v V) {
	on := reactive.NewSignal(false).OwnedWrite()
	bindBool(v, on.Set)
	changed := r.router.popSignal()
	reactive.OnCleanup(changed.Notify)
	r.page.preventPop.add(on)
	changed.Notify()
}

// OnPopAttempt calls fn when the user tries to go back while PreventPop is
// true. For example, ask whether to discard edits and call Router.Back if
// the user agrees. In a layout the innermost page preventing the pop gets
// the attempt.
func (r *Route) OnPopAttempt(fn func()) {
	r.page.onPopAttempt.add(fn)
}

// Dynamic builds a replacement before disposing either it or the old view.
// The most recent binding whose owner is still live wins.
type popBindings[T any] []*T

func (b *popBindings[T]) add(v T) {
	*b = append(*b, &v)
	reactive.OnCleanup(func() {
		i := slices.Index(*b, &v)
		*b = slices.Delete(*b, i, i+1)
	})
}

func (b popBindings[T]) current() (v T) {
	if len(b) > 0 {
		return *b[len(b)-1]
	}
	return v
}

// Page returns the element holding the page, a column filling the router,
// for its style.
func (r *Route) Page() Element { return r.page.el }

// InSystemStack reports whether the system shows r's pages as its own
// stack of screens (SystemStack), with its navigation bar: the view then
// shows no bar of its own over them, nor a back button. Read it in the
// window showing the router, as its view is made.
func (r *Router) InSystemStack() bool {
	if !r.SystemStack {
		return false
	}
	if r.stacked {
		return true
	}
	e := here().e
	return e != nil && e.touch != nil && canStack(e)
}

// routeView shows the pages at a level: the router's, or those inside a
// layout's page.
type routeView struct {
	r      *Router
	c      *Context
	box    Element
	level  int
	parent *Route
	fn     func(*Route)
	// pages are the pages made, shown the one of id shown, the others
	// hidden, each in its frame in stage, which the box holds.
	pages map[uint64]*routePage
	shown uint64
	stage Element
	// moving are the pages of the transition going on, the one going
	// away first, and settle when it ends.
	moving [2]*routePage
	settle func()
	// watch settles a transition when its animation is turned off while it
	// runs; it stops when the transition does.
	watch *FrameLoop
	// gone is the page to drop as its transition ends.
	gone *routePage
	// peek is the page before, which a gesture going back shows under the
	// page shown, taken peekX of the way back (router_swipe.go), and
	// unpeek ends it and giveUp slides it back, nil without one.
	peek   *pagePeek
	peekX  float32
	unpeek func(reset bool)
	giveUp func()
}

// routePage is a page a view made: its element, what owns its bindings,
// the location of the entry it last showed and its title, and the element
// with the keyboard focus as it went out of sight.
type routePage struct {
	id       uint64
	view     *routeView
	frame    Element // the router's, holding el, which it moves
	el       Element
	owner    *reactive.Owner
	loc      *reactive.Signal[string]
	title    *reactive.Signal[string]
	active   *reactive.Signal[bool]
	focus    nodeID
	focusGen uint32
	// hideTabs says the page hides the bar of tabs (Route.HideTabs), and
	// noKeepAlive that it goes once out of sight (Route.KeepAlive).
	hideTabs    bool
	noKeepAlive bool
	// PageAuto is itself an override, so record whether Transition was called.
	transition    PageTransition
	hasTransition bool
	anim          *Animation
	preventPop    popBindings[*reactive.Signal[bool]]
	onPopAttempt  popBindings[func()]
}

func (pg *routePage) pageTransition() PageTransition {
	if pg.hasTransition {
		return pg.transition
	}
	return pg.view.r.Transition
}

// pageStyle returns the style of the element holding a page.
func pageStyle() style.Attr {
	return style.Of(style.Grow(1), style.AlignSelf(style.Stretch), style.MinWidth(0), style.MinHeight(0))
}

// View shows the page shown with fn, in a column taking the room it is
// given, and returns the column. fn runs once for each page, as it first
// shows, making its elements in the page's own column.
func (r *Router) View(fn func(r *Route)) Element {
	c := cur()
	linkNavigate, pageHolds = routeLink, routePageHolds
	routerSwipes = attachRouterSwipe
	box := Column().baseStyle(pageStyle())
	if h := getBrowserHistory(); h != nil {
		h.claim(r, c.e)
	}
	r.keys(c)
	newRouteView(c, r, box, nil, fn)
	if c.e.touch != nil {
		// Fingers take the pages back, and phones show them as the
		// system's stack.
		attachRouterSwipe(c.e)
		attachRouterStack(c.e, r)
	}
	return box
}

// View shows the pages of the rest of the path, which the {name...}
// wildcard of the pattern Match matched last took, with fn, in a column
// taking the room it is given, and returns the column: the page holding
// it is a layout, as a page of settings with a list of its sections
// around the section shown. The layout stays as the pages inside change,
// keeping its elements, and they keep theirs in the history and take the
// focus as the router's pages do. Their patterns match the rest of the
// path, and Param returns the wildcards of the layout's pattern too:
//
//	case r.Match("/settings/{section...}"):
//		app.settingsSidebar()
//		r.View(func(r *ui.Route) {
//			switch {
//			case r.Match("/general"):
//				app.general()
//			case r.Match("/fonts"):
//				app.fonts()
//			}
//		})
//
// View panics when the pattern Match matched last has no {name...}.
func (r *Route) View(fn func(r *Route)) Element {
	c := cur()
	if r.rest < 0 {
		panic("ui: Route.View with no {name...} in the pattern matched")
	}
	rt := r.router
	if rt.layouts == nil {
		rt.layouts = map[uint64]int{}
	}
	rt.layouts[r.page.id] = r.offset + r.rest
	if r.entry != nil && r.entry.restoring {
		rt.restoreSharing(r.entry, r.level, r.offset+r.rest)
	}
	box := Column().baseStyle(pageStyle())
	newRouteView(c, rt, box, r, fn)
	return box
}

// newRouteView shows the pages of a level in box, following the router.
func newRouteView(c *Context, r *Router, box Element, parent *Route, fn func(*Route)) {
	v := &routeView{r: r, c: c, box: box, parent: parent, fn: fn, pages: map[uint64]*routePage{}}
	if parent != nil {
		v.level = parent.level + 1
	}
	box.Children(func() { v.stage = Column().baseStyle(pageStyle()) })
	r.views = append(r.views, v)
	reactive.OnCleanup(func() {
		r.views = slices.DeleteFunc(r.views, func(o *routeView) bool { return o == v })
		if v.unpeek != nil {
			v.unpeek(false)
		}
		v.done()
		for _, pg := range v.pages {
			v.drop(pg)
		}
	})
	reactive.NewEffect(func() {
		r.track()
		parentActive := true
		if v.parent != nil {
			cur := r.current()
			if len(cur.pages) < v.level || cur.pages[v.level-1] != v.parent.page.id || !v.parent.page.active.Get() {
				parentActive = false
			}
		}
		reactive.Untrack(func() struct{} { v.showPage(parentActive); return struct{}{} })
	})
}

// showPage follows the current entry while the view's layout shows and is active.
// Naming this update would make the linker keep it through tipper.update
// in apps with touch input but no router.
func (v *routeView) showPage(parentActive bool) {
	r, e := v.r, v.c.e
	cur := r.current()
	if !parentActive {
		if v.unpeek != nil {
			v.unpeek(true)
		}
		if old := v.pages[v.shown]; old != nil {
			v.deactivate(old)
		}
		return
	}
	id := r.pageAt(cur, v.level)
	if pg := v.pages[id]; pg != nil && id == v.shown {
		pg.active.Set(true)
		pg.loc.Set(cur.loc)
		if _, isLayout := r.layouts[id]; !isLayout {
			cur.restoring = false
		}
		if v.unpeek != nil && (v.peek == nil || r.at == 0 || v.peek.entry != r.entries[r.at-1]) {
			v.unpeek(true)
		}
		if v.peek == nil && len(v.pages) > 1 {
			v.keep()
		}
		return
	}
	old := v.pages[v.shown]
	// The focus moves into the page that shows when it was in the view or
	// nowhere; outside, as in a sidebar choosing the pages, it stays.
	moving := e.focused == 0 || e.within(e.focused, v.box.id)
	if old != nil {
		if e.focused != 0 && e.within(e.focused, old.el.id) {
			old.focus, old.focusGen = e.focused, e.n(e.focused).gen
		}
	}
	// Continue the gesture only for the entry it previewed.
	swiped := float32(-1)
	if v.unpeek != nil {
		if v.peek != nil && v.peek.entry == cur {
			swiped = v.peekX
		}
		v.unpeek(swiped < 0)
	}
	v.clearTransition()
	from := ""
	if old != nil {
		from = old.loc.Peek()
	}
	if old != nil {
		v.deactivate(old)
	}
	pg := v.show(id, cur, true)
	if _, isLayout := r.layouts[id]; !isLayout {
		cur.restoring = false
	}
	if old != nil && !v.transition(old, pg, from, cur.loc, swiped) {
		old.hide()
		if swiped >= 0 {
			// Shown at once: what the gesture posed stands as before.
			e.setSlideLayer(old.frame.id, false, false)
			e.setSlideLayer(pg.frame.id, false, false)
			old.frame.baseStyle(pageStyle())
			pg.frame.baseStyle(pageStyle())
			v.stage.baseStyle(pageStyle())
		}
	}
	r.syncTransitioning()
	v.shown = id
	v.keep()
	if old == nil {
		// The first page shows as the view does: the focus is the app's.
		return
	}
	if !moving {
		// The focus stays outside, as in a sidebar choosing the pages:
		// assistive technology reads the title of the page that shows.
		if t := pg.title.Peek(); t != "" {
			e.said = append(e.said, t)
		}
		return
	}
	switch f := pg.focus; {
	case f != 0 && int(f) < len(e.nodes) && e.n(f).gen == pg.focusGen && e.n(f).flags&flagRemoved == 0 && e.within(f, pg.el.id):
		e.setFocus(f, e.focusVisible)
	case e.focused != 0 && e.within(e.focused, pg.el.id):
		// An element of the page took it as the page was made.
	default:
		e.setFocus(pg.el.id, false)
	}
}

// show reuses the page of an entry or makes it on its first visit, active
// unless a gesture only previews it.
func (v *routeView) show(id uint64, cur *routeEntry, active bool) *routePage {
	if pg := v.pages[id]; pg != nil {
		pg.loc.Set(cur.loc)
		if active {
			pg.active.Set(true)
		}
		pg.frame.Hidden(false)
		return pg
	}
	return v.make(id, cur, active)
}

// deactivate marks pg and any active child Route.View pages inside it inactive.
func (v *routeView) deactivate(pg *routePage) {
	if !pg.active.Peek() {
		return
	}
	pg.active.Set(false)
	for _, child := range v.r.views {
		if child.parent != nil && child.parent.page == pg {
			if cpg := child.pages[child.shown]; cpg != nil {
				child.deactivate(cpg)
			}
		}
	}
}

// make makes the page id, showing entry cur.
func (v *routeView) make(id uint64, cur *routeEntry, active bool) *routePage {
	r, c, e := v.r, v.c, v.c.e
	pg := &routePage{id: id, view: v, owner: reactive.NewRoot(),
		loc:    reactive.NewSignal(cur.loc).OwnedWrite(),
		title:  reactive.NewSignal("").OwnedWrite(),
		active: reactive.NewSignal(active).OwnedWrite()}
	route := &Route{router: r, page: pg, view: v, entry: cur, level: v.level, rest: -1}
	if p := v.parent; p != nil {
		route.offset = p.offset + p.rest
		route.base = append(slices.Clip(p.base), p.params...)
	}
	segments := segmentsOf(cur.loc)
	route.segments = segments[min(route.offset, len(segments)):]
	v.pages[id] = pg
	if r.live == nil {
		r.live = map[uint64]*routePage{}
	}
	r.live[id] = pg
	defer r.madeSignal().Notify()
	pg.owner.Run(func() {
		c.in(v.stage.id, 0, func() {
			pg.frame = Column().baseStyle(pageStyle())
			e.x(pg.frame.id).widget = pg
			e.n(pg.frame.id).grp |= groupBoundary
			pg.frame.Children(func() {
				// The page takes the focus, from a press on it as from
				// going to it, without a ring; Tab goes into it, past it.
				pg.el = Column().baseStyle(pageStyle()).TabStop(false).FocusRing(false)
				pg.el.Label(pg.title).OnKey(func(k KeyEvent) bool { return v.tab(pg, k) })
				pg.el.Children(func() { v.fn(route) })
			})
		})
	})
	return pg
}

// transition starts the page old going away as pg comes, from location
// from, and reports whether old stays in sight while it goes. A gesture
// going back that took old swiped of the way (0 to 1, -1 for none) has
// it slide on from there.
func (v *routeView) transition(old, pg *routePage, from, to string, swiped float32) bool {
	r, e := v.r, v.c.e
	// Going back undoes the transition of the page we leave.
	owner := pg
	if r.step < 0 {
		owner = old
	}
	kind := owner.pageTransition()
	if kind == PageNone || e.instant || r.stackMoves {
		// The system's stack moves the pages itself.
		return false
	}
	dir := 0
	if swiped >= 0 {
		dir = -1
	} else if !e.reduceMotion {
		switch kind {
		case PageAuto:
			offset := 0
			if v.parent != nil {
				offset = v.parent.offset + v.parent.rest
			}
			a, b := segmentsOf(from), segmentsOf(to)
			a, b = a[min(offset, len(a)):], b[min(offset, len(b)):]
			switch {
			case len(b) > len(a) && slices.Equal(b[:len(a)], a):
				dir = 1
			case len(a) > len(b) && slices.Equal(a[:len(b)], b):
				dir = -1
			}
		case PageSlide, PageSlideFade:
			switch {
			case r.step > 0:
				dir = 1
			case r.step < 0:
				dir = -1
			}
		}
	}
	if e.motion == nil {
		e.motion = motionCode{}
	}
	anim := owner.animation(dir)
	tr := &Transition{Animation: anim, Opacity: true, Pose: true}
	page := pageStyle()
	// A page over the other fills the stage, in front of it.
	over := e.styles.resolveAttrs(page, style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0))
	pageSt := e.styles.resolveAttrs(page)
	front := func(pg *routePage) {
		e.unlink(pg.frame.id)
		e.insert(v.stage.id, pg.frame.id, 0)
	}
	move := func(pg *routePage, from, to cstyle) {
		pg.frame.baseResolved(&to)
		e.animateWith(pg.frame.id, &from, &to, tr, anim)
	}
	fade := func(s cstyle) cstyle { s.Opacity = style.Frac(0); s.mark(sa.UOpacity); return s }
	pages := [2]*routePage{old, pg}
	switch {
	case kind == PageMatch && swiped < 0:
		// The page going away fades out under the one coming, whose
		// elements of a Match come from its own.
		front(pg)
		move(old, over, fade(over))
		move(pg, fade(pageSt), pageSt)
		// Kept, its elements come from the other's as those made do.
		e.rematch(pg.frame.id)
	case dir == 0:
		// Across, the page fades in in place of the other, which goes at
		// once: the two would blur into each other.
		old.hide()
		move(pg, fade(pageSt), pageSt)
		pages[0] = nil
	default:
		// The page going away and the one coming: the one in front in
		// the history slides over the other, which moves less. Cache
		// each page in a temporary GPU layer while it translates so
		// rounded clip masks inside are not re-rasterized every frame.
		upper, lower, at := v.slide()
		e.setSlideLayer(old.frame.id, true, true)
		e.setSlideLayer(pg.frame.id, true, false)
		// How far the page in front and the one under it go, in percent
		// of their width; out of sight, the one in front fades.
		far, under, out := float32(100), float32(-30), func(s cstyle) cstyle { return s }
		if kind == PageSlideFade && swiped <= 0 {
			// In DIPs, as Android's activities. Its back key comes as a
			// gesture that never moved: it fades too.
			side := float32(1)
			if e.rtlAt(v.stage.id) {
				side = -1
			}
			at = func(s cstyle, x float32) cstyle { s.Pose.X = x * side; s.mark(sa.UPoseX); return s }
			far, under, out = slideFadeDistance, -slideFadeDistance, fade
		}
		if dir > 0 {
			front(pg)
			move(old, lower, at(lower, under))
			move(pg, out(at(upper, far)), upper)
		} else {
			front(old)
			// From where a gesture left them.
			s := max(swiped, 0)
			move(old, at(upper, far*s), out(at(upper, far)))
			move(pg, at(lower, under*(1-s)), lower)
		}
	}
	v.moving = pages
	if pages[0] != nil {
		e.inertRoots = append(e.inertRoots, old.frame.id)
	}
	v.settle = e.settleAfter(anim.length()+anim.Delay, v.done)
	v.watch = newFrameLoop(e, func(Frame) bool {
		if v.settle == nil {
			return false
		}
		if owner.pageTransition() == PageNone || e.instant || e.reduceMotion && dir != 0 {
			v.done()
			return false
		}
		return true
	})
	v.watch.Start()
	return true
}

// settleAfter runs done once d has passed, the time of a transition the
// caller just started, and returns a function cancelling it. Started
// outside a frame, its tracks advance at most a frame in the first one
// (track.latchStart), which can come later: the time moves with them.
func (e *engine) settleAfter(d time.Duration, done func()) (cancel func()) {
	fired := false
	run := func() { fired = true; done() }
	stop := e.schedule(d, run)
	if e.inFrame {
		return stop
	}
	start, first := e.clock(), e.frameInterval()
	watch := newFrameLoop(e, func(f Frame) bool {
		if excess := f.Now.Sub(start) - first; excess > 0 && !fired {
			stop()
			stop = e.schedule(start.Add(excess+d).Sub(e.clock()), run)
		}
		return false
	})
	watch.Start()
	return func() { stop(); watch.Stop() }
}

// slide readies the stage for a page sliding over another, and returns
// the styles of the page above and the one below, and a function posing
// one of them x percent of its width toward the end the pages come from:
// the right, or the left right to left.
func (v *routeView) slide() (upper, lower cstyle, at func(cstyle, float32) cstyle) {
	e := v.c.e
	page := pageStyle()
	v.stage.baseStyle(page, style.Overflow(style.Clip))
	upper = e.styles.resolveAttrs(page, style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
		style.Background(style.Palette.Background), style.Shadow(style.BoxShadow{Blur: 16, Color: style.RGBA(0, 0, 0, 0.15)}))
	lower = e.styles.resolveAttrs(page, style.Background(style.Palette.Background))
	side := float32(1)
	if e.rtlAt(v.stage.id) {
		side = -1
	}
	return upper, lower, func(s cstyle, x float32) cstyle { s.Pose.XPercent = x * side; s.mark(sa.UPoseXPercent); return s }
}

// done ends the transition going on, if any: the page going away hides,
// and the one shown stands in the stage as it did before.
func (v *routeView) done() {
	v.clearTransition()
	v.r.syncTransitioning()
}

func (v *routeView) clearTransition() {
	if v.watch != nil {
		v.watch.Stop()
		v.watch = nil
	}
	if v.settle != nil {
		v.settle()
		v.settle = nil
	}
	e := v.c.e
	for i, pg := range v.moving {
		if pg == nil {
			continue
		}
		if i == 0 {
			e.inertRoots = slices.DeleteFunc(e.inertRoots, func(id nodeID) bool { return id == pg.frame.id })
			e.hitDirty = true
		}
		if !pg.frame.Valid() {
			continue
		}
		if e.n(pg.frame.id).flags&flagMoving != 0 {
			e.stopMotion(pg.frame.id)
		}
		e.setSlideLayer(pg.frame.id, false, false)
		pg.frame.baseStyle(pageStyle())
		if i == 0 && pg.id != v.shown {
			pg.hide()
		}
	}
	if v.moving[0] != nil && v.stage.Valid() {
		v.stage.baseStyle(pageStyle())
	}
	v.moving = [2]*routePage{}
	if pg := v.gone; pg != nil {
		v.gone = nil
		if v.pages[pg.id] == pg && pg.id != v.shown {
			v.drop(pg)
		}
	}
}

// animation returns how pages go in direction dir (0 fading).
func (pg *routePage) animation(dir int) Animation {
	if pg.anim != nil {
		return *pg.anim
	}
	if a := pg.view.r.Animation; a != nil {
		return *a
	}
	kind := pg.pageTransition()
	if kind == PageMatch {
		return Animation{Duration: matchTime, Ease: EaseOut}
	}
	if dir == 0 {
		return Animation{Duration: fadeTime, Ease: EaseOut}
	}
	if kind == PageSlideFade {
		// Material 3's emphasized easing, as Jetpack Compose draws
		// Android's fast_out_extra_slow_in.
		return Animation{Duration: slideFadeTime, Ease: CubicBezier(0.2, 0, 0, 1)}
	}
	return Animation{Duration: slideTime, Ease: EaseOut}
}

// tab moves the focus from the page itself, which takes it as it shows:
// Tab goes into it, Shift+Tab before it.
func (v *routeView) tab(pg *routePage, k KeyEvent) bool {
	e := v.c.e
	if k.Key != KeyTab || k.Mods&^Shift != 0 || e.focused != pg.el.id {
		return false
	}
	order, start, _, ok := e.focusOrderSpan(pg.el.id)
	if !ok || len(order) == 0 {
		return true
	}
	back := k.Mods&Shift != 0
	to := start // the first inside, or after it
	if back {
		to = start - 1
	}
	to = (to + len(order)) % len(order)
	e.focusTab(order[to], back)
	return true
}

// current reports whether the entry shown is the page's. The views follow
// the router in no set order: going back to a page on its way out, those
// inside it may show what they should already.
func (pg *routePage) current() bool {
	cur := pg.view.r.current()
	return len(cur.pages) > pg.view.level && cur.pages[pg.view.level] == pg.id
}

// hide hides the page and drops inner pages that opted out, now that
// the layout has finished leaving the screen.
func (pg *routePage) hide() {
	pg.frame.Hidden(true)
	if _, layout := pg.view.r.layouts[pg.id]; !layout || pg.current() {
		return
	}
	// Walk from the inside out: dropping a layout removes its views.
	for _, v := range slices.Backward(pg.view.r.views) {
		inner := v.pages[v.shown]
		if v.level > pg.view.level && inner != nil && inner.noKeepAlive && v.c.e.within(v.box.id, pg.frame.id) {
			if v.unpeek != nil {
				v.unpeek(true)
			}
			v.done()
			v.drop(inner)
		}
	}
}

// keep keeps the pages mounted of the entries nearest the one shown, up
// to the router's limit besides it, and drops the others.
func (v *routeView) keep() {
	r := v.r
	limit := r.MaxKeepAlive
	if limit == 0 {
		limit = keptPages
	}
	kept := map[uint64]bool{v.shown: true}
	for d := 0; r.at-d >= 0 || r.at+d < len(r.entries); d++ {
		for _, i := range [2]int{r.at - d, r.at + d} {
			if i < 0 || i >= len(r.entries) || len(r.entries[i].pages) <= v.level || len(kept) > limit {
				continue
			}
			if pg := v.pages[r.entries[i].pages[v.level]]; pg != nil && !pg.noKeepAlive {
				kept[pg.id] = true
			}
		}
	}
	for id, pg := range v.pages {
		if kept[id] {
			continue
		}
		if pg == v.moving[0] {
			// Still sliding away: it goes as it ends.
			v.gone = pg
			continue
		}
		v.drop(pg)
	}
}

// drop removes a page and what it made.
func (v *routeView) drop(pg *routePage) {
	for _, e := range v.r.entries {
		// Its entries keep its title, for the menus and the stack.
		if n := len(e.pages); n > 0 && e.pages[n-1] == pg.id {
			if t := v.r.peekTitle(e); t != "" {
				e.title = t
			}
		}
	}
	pg.owner.Dispose()
	pg.active.Set(false)
	if pg.frame.Valid() {
		e := v.c.e
		e.setSlideLayer(pg.frame.id, false, false)
		// Inert while it went, its id is another's once it is gone.
		e.inertRoots = slices.DeleteFunc(e.inertRoots, func(id nodeID) bool { return id == pg.frame.id })
		e.hitDirty = true
		e.remove(pg.frame.id)
	}
	delete(v.pages, pg.id)
	if v.r.live[pg.id] == pg {
		delete(v.r.live, pg.id)
		v.r.madeSignal().Notify()
	}
	delete(v.r.layouts, pg.id)
}

// keys goes back and forward with the keys that do, anywhere in the
// window but in an element that takes them.
func (r *Router) keys(c *Context) {
	goBack := func() { r.userBack(1) }
	// Back only while there is a page to go back to: on Android, a back
	// nothing takes leaves the app.
	shortcutWhen(c, 0, KeyBack, func() bool { return r.at > 0 }, goBack).router = r
	Shortcut(0, KeyForward, r.Forward)
	if platform.MacKeys {
		Shortcut(Super, KeyBracketLeft, goBack)
		Shortcut(Super, KeyBracketRight, r.Forward)
		return
	}
	// Alt and the arrow pointing back, as the Back button's: Right
	// right to left, as in browsers. Asked as the key is pressed: the
	// app's language can turn the window under the router.
	at := c.e.kept(c.parent)
	arrow := func(key Key, backRTL bool) {
		Shortcut(Alt, key, func() {
			if c.e.rtlAt(at) == backRTL {
				goBack()
			} else {
				r.Forward()
			}
		})
	}
	arrow(KeyLeft, false)
	arrow(KeyRight, true)
}

// linkNavigate goes to url in the router whose page holds the link id, and
// reports whether there is one: a Link to a path goes through it. It is
// set as a router first shows, so that apps without one do without it.
var linkNavigate func(e *engine, id nodeID, url string) bool

// routePageHolds is pageHolds: the shortcuts of a page hidden, kept to go
// back to, or going away wait, as its elements take neither the pointer
// nor the focus.
func routePageHolds(e *engine, at nodeID) bool {
	for id := at; id != 0; id = e.n(id).parent {
		x := e.ext[id]
		if x == nil {
			continue
		}
		if _, ok := x.widget.(*routePage); ok && (e.n(id).flags&flagHidden != 0 || slices.Contains(e.inertRoots, id)) {
			return true
		}
	}
	return false
}

// routeLink is linkNavigate.
func routeLink(e *engine, id nodeID, target string) bool {
	if !isPath(target) {
		return false
	}
	pg, _ := widgetOf[*routePage](e, id)
	if pg == nil {
		return false
	}
	pg.view.r.Push(target)
	return true
}

// BackButton returns a button going back in r's history, disabled at its
// start, as in the toolbar of Finder or a browser; its context menu (a
// right click) lists the pages before, to go back several. ForwardButton
// goes forward again.
func BackButton(r *Router) Element {
	return historyButton(here(), r, -1)
}

// ForwardButton returns a button going forward in r's history, as
// BackButton goes back.
func ForwardButton(r *Router) Element {
	return historyButton(here(), r, 1)
}

func historyButton(c *Context, r *Router, d int) Element {
	label, can, dir, goes := "Back", r.CanGoBack, chevronLeft, r.userBack
	if d > 0 {
		label, can, dir, goes = "Forward", r.CanGoForward, chevronRight, r.Go
	}
	b := c.add(kindBox).baseStyle(buttonStyle.get(), style.Padding(6, 8)).Focusable().Role(RoleButton).Label(label).Tooltip(label)
	b.Disabled(func() bool { return !can() })
	b.OnClick(func() { goes(1) })
	b.Children(func() { chevron(c, dir).Style(style.Width(16), style.Height(16)) })
	b.ContextMenu(func(m *Menu) {
		// The 15 pages nearest, the nearest first.
		for i, n := r.at+d, 1; i >= 0 && i < len(r.entries) && n <= 15; i, n = i+d, n+1 {
			title := r.peekTitle(r.entries[i])
			if title == "" {
				title = r.entries[i].loc
			}
			m.Item(title).OnClick(func() { goes(n) })
		}
	})
	return b
}

// peekTitle returns the title of entry e, as titleOf does, following
// nothing.
func (r *Router) peekTitle(e *routeEntry) string {
	return r.entryTitle(e, (*reactive.Signal[string]).Peek)
}
