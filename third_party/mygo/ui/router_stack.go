package ui

import (
	"slices"
	"sync/atomic"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
)

// A Router's pages as the system's own stack of screens, on phones
// (Router.SystemStack): the history up to the page shown is the stack,
// each entry a screen of it, under the system's navigation bar with the
// page's title and a back button. On iOS the system moves the screens
// itself, and follows a finger going back from the left edge: the window
// holds one surface, which the host moves from screen to screen, leaving
// a snapshot of the page it showed in the screen going out of sight, as
// Hotwire Native does with its one web view. The router then shows each
// page at once. On Android, whose apps move their pages themselves, the
// router slides them as anywhere, under the system's toolbar. Router.View
// attaches it when engine.touch != nil, so touch apps without a Router do
// not link it, and desktops link no fingers.

// A delayed back tap must not reach a new router in the same window.
var nextScreenKey atomic.Uint64

// routerStack is a window's stack (engine.stack).
type routerStack struct {
	e       *engine
	router  *Router
	surface platform.StackSurface
	// sent is what the surface was last told the stack is; due tells the
	// surface, after the next frame presents, that it shows the page the
	// stack shows last.
	sent []platform.StackScreen
	due  bool
	gone bool
	// views is how many of the router's views hold the stack: one made
	// again (DynamicOn) is there before the one it replaces goes.
	views int
}

// stackSurfaceHost is the side of a host whose surface can show a
// Router's pages as the system's stack.
type stackSurfaceHost interface{ stackSurface() platform.StackSurface }

func (h *windowHost) stackSurface() platform.StackSurface {
	s, _ := h.conn.Surface.(platform.StackSurface)
	return s
}

// stackSurface returns the window's surface where it can show a stack,
// nil elsewhere.
func stackSurface(e *engine) platform.StackSurface {
	if h, ok := e.host.(stackSurfaceHost); ok {
		if s := h.stackSurface(); s != nil && s.CanStack() {
			return s
		}
	}
	return nil
}

// canStack reports whether a Router's View made now would show its pages
// as the window's stack: no other does, and the window can show one.
func canStack(e *engine) bool { return e.stack == nil && stackSurface(e) != nil }

// attachRouterStack follows a Router's View being made in the window: one
// with SystemStack shows its pages as the window's stack, if it can.
func attachRouterStack(e *engine, r *Router) {
	if !r.SystemStack {
		return
	}
	st, _ := e.stack.(*routerStack)
	if st == nil || st.router != r {
		if !canStack(e) {
			return
		}
		st = &routerStack{e: e, router: r, surface: stackSurface(e)}
		e.stack = st
		r.stacked, r.stackMoves = true, st.surface.StackMoves()
		e.on(platform.SurfaceStackPopped, func(ev platform.SurfaceEvent) bool {
			if !st.gone {
				e.handle(func() { st.popped(ev.To) })
			}
			return true
		})
		e.on(platform.SurfaceStackPopAttempt, func(ev platform.SurfaceEvent) bool {
			// A second tap can reach us after the first took the page away.
			if !st.gone && r.at > 0 && r.current().key == ev.ID {
				e.handle(r.popAttempt)
			}
			return true
		})
		e.afterFrame(st.shown)
	}
	st.views++
	reactive.NewEffect(func() {
		screens := st.screens()
		reactive.Untrack(func() struct{} { st.sync(screens); return struct{}{} })
	})
	reactive.OnCleanup(func() {
		if st.views--; st.views > 0 {
			return
		}
		st.gone = true
		r.stacked, r.stackMoves = false, false
		if e.stack == st {
			e.stack = nil
		}
		delete(e.events, platform.SurfaceStackPopped)
		delete(e.events, platform.SurfaceStackPopAttempt)
		// Renew the keys for the next mount, keeping each push's HideTabs.
		for _, en := range r.entries {
			if en.key != 0 {
				en.key = nextScreenKey.Add(1)
			}
		}
		if !e.closed && len(st.sent) > 0 {
			// No screens take the stack away.
			st.sent = nil
			st.surface.SetStack(nil)
		}
	})
}

// screens returns the stack the router shows: its entries up to the one
// shown. An entry going onto it for the first time takes its key, and
// asks whether it hides the bar of tabs, as UIKit's view controllers do
// as they are pushed.
func (st *routerStack) screens() []platform.StackScreen {
	r := st.router
	r.track()
	r.popSignal().Get()
	r.current()
	screens := make([]platform.StackScreen, 0, r.at+1)
	for i, en := range r.entries[:r.at+1] {
		if t := r.titleOf(en); t != "" {
			en.title = t
		}
		if en.key == 0 {
			en.key = nextScreenKey.Add(1)
			en.hideTabs = r.hidesTabs(en)
		}
		// Keep the last protection of an unmounted entry until a page is live again.
		if i > 0 && r.stackMoves {
			if pg, live := r.preventingPop(en, (*reactive.Signal[bool]).Get); live {
				en.preventPop = pg != nil
			}
		}
		// The first screen is the window's own page, which the bar of
		// tabs belongs to: it does not hide it.
		screens = append(screens, platform.StackScreen{
			Key: en.key, Title: en.title, HideTabs: i > 0 && en.hideTabs,
			PreventPop: i > 0 && r.stackMoves && en.preventPop,
		})
	}
	return screens
}

// hidesTabs reports whether a page of entry e hides the bar of tabs
// (Route.HideTabs).
func (r *Router) hidesTabs(e *routeEntry) bool {
	for _, id := range e.pages {
		if pg := r.live[id]; pg != nil && pg.hideTabs {
			return true
		}
	}
	return false
}

// sync tells the surface the stack, if it changed: it pushes, pops or
// replaces screens, keeping what it shows for the screen going out of
// sight, which the next frame replaces.
func (st *routerStack) sync(screens []platform.StackScreen) {
	if st.gone || slices.Equal(screens, st.sent) {
		return
	}
	st.sent = screens
	st.surface.SetStack(screens)
	if st.e.touch != nil {
		st.e.touch.resetTitleScroll()
	}
	st.due = true
	st.e.mark(st.e.root, dirtyPaint)
	st.e.wake()
}

// shown tells the surface, once a frame presented, that it shows the page
// the stack shows last.
func (st *routerStack) shown() {
	if !st.due || st.gone {
		return
	}
	st.due = false
	st.surface.StackShown()
}

// popped follows the user taking screens off the stack, n staying: the
// router goes back to the page of the last. The surface hears of the
// stack again: a system that pops its screens itself (iOS) finds it as it
// has it, one that shows the bar alone (Android) shows the page's title.
func (st *routerStack) popped(n int) {
	if n < 1 || n >= len(st.sent) {
		return
	}
	st.due = true
	if st.e.touch != nil {
		st.e.touch.resetTitleScroll()
	}
	if r := st.router; r.stackMoves {
		// Its screens are gone, whatever the page wants: the surface hears
		// of those the router keeps.
		st.sent = nil
		rev := r.signal().Peek()
		r.Go(min(0, n-1-r.at))
		if r.signal().Peek() == rev {
			// BeforeNavigate stays on the page: its screens come back.
			reactive.Untrack(func() struct{} { st.sync(st.screens()); return struct{}{} })
		}
	} else if r.at >= n {
		r.userBack(r.at - n + 1)
	}
	st.e.mark(st.e.root, dirtyPaint)
	st.e.wake()
}
