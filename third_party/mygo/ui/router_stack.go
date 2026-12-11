package ui

import (
	"slices"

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
// router slides them as anywhere, under the system's toolbar. Only
// fingers (touch.go) reach this, which desktops do not link.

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
func (f *fingers) stackSurface() platform.StackSurface {
	if h, ok := f.e.host.(stackSurfaceHost); ok {
		if s := h.stackSurface(); s != nil && s.CanStack() {
			return s
		}
	}
	return nil
}

// canStack reports whether a Router's View made now would show its pages
// as the window's stack: no other does, and the window can show one.
func (f *fingers) canStack() bool { return f.e.stack == nil && f.stackSurface() != nil }

// router follows a Router's View being made in the window: one with
// SystemStack shows its pages as the window's stack, if it can.
func (f *fingers) router(v any) {
	r := v.(*Router)
	if !r.SystemStack || !f.canStack() {
		return
	}
	e := f.e
	st := &routerStack{e: e, router: r, surface: f.stackSurface()}
	e.stack = st
	r.stacked, r.stackMoves = true, st.surface.StackMoves()
	e.on(platform.SurfaceStackPopped, func(ev platform.SurfaceEvent) bool {
		if !st.gone {
			e.handle(func() { st.popped(ev.To) })
		}
		return true
	})
	e.afterFrame(st.shown)
	reactive.NewEffect(func() {
		screens := st.screens()
		reactive.Untrack(func() struct{} { st.sync(screens); return struct{}{} })
	})
	reactive.OnCleanup(func() {
		st.gone = true
		r.stacked, r.stackMoves = false, false
		if e.stack == st {
			e.stack = nil
		}
		delete(e.events, platform.SurfaceStackPopped)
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
	r.current()
	screens := make([]platform.StackScreen, 0, r.at+1)
	for i, en := range r.entries[:r.at+1] {
		if t := r.titleOf(en); t != "" {
			en.title = t
		}
		if en.key == 0 {
			r.keyed++
			en.key = r.keyed
			en.hideTabs = r.hidesTabs(en)
		}
		// The first screen is the window's own page, which the bar of
		// tabs belongs to: it does not hide it.
		screens = append(screens, platform.StackScreen{Key: en.key, Title: en.title, HideTabs: i > 0 && en.hideTabs})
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
	if f, ok := st.e.touch.(*fingers); ok {
		f.titleScrollTold = false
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
	if f, ok := st.e.touch.(*fingers); ok {
		f.titleScrollTold = false
	}
	if r := st.router; r.at >= n-1 {
		r.Go(n - 1 - r.at)
	}
	st.e.mark(st.e.root, dirtyPaint)
	st.e.wake()
}
