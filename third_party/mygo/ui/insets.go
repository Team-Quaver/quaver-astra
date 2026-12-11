package ui

import (
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// Insets are how far in from each edge of the window what the system
// draws covers it, in DIPs (Context.SafeArea).
type Insets struct{ Top, Right, Bottom, Left float32 }

func insetsOf(in platform.Insets) Insets {
	return Insets{float32(in.Top), float32(in.Right), float32(in.Bottom), float32(in.Left)}
}

// SafeArea returns how far in from each edge of the window what the
// system draws covers it: a phone's bars, its cutout, the home indicator
// and the keyboard. It is read as a signal is, and changes as they do.
// The window's root keeps the view inside them, and the scroll
// containers that end at the bottom go on under the inset there, their
// content scrolling under it and out from under it; what is drawn above
// the view, as a sheet, or along an edge, as a bar, pads for them:
//
//	safe := c.SafeArea()
//	bar.Style(s.Dynamic(func() s.Attr { return s.Padding(8, 16, 8+safe.Get().Bottom, 16) }))
func (c *Context) SafeArea() Reader[Insets] {
	e := c.e
	if e.insetsSig == nil {
		e.insetsSig = reactive.NewSignal(insetsOf(e.insets))
	}
	return e.insetsSig
}

// setInsets keeps the view out from under what covers the window's edges,
// as a phone's bars, cutout and keyboard: the root lays its children out
// inside them, its background under them. As the keyboard comes up, the
// input with the focus scrolls into view.
func (e *engine) setInsets(in platform.Insets) {
	in = e.contentInsets(in)
	if in == e.insets {
		return
	}
	if in.Bottom > e.insets.Bottom && e.focused != 0 && e.n(e.focused).flags&flagTextInput != 0 {
		e.revealFocus = true
	}
	e.insets = in
	if e.insetsSig != nil {
		e.handle(func() { e.insetsSig.Set(insetsOf(in)) })
	}
	st := *e.styles.get(e.n(e.root).base)
	st.Padding = style.Pad(float32(in.Top), float32(in.Right), float32(in.Bottom), float32(in.Left))
	e.n(e.root).base = e.styles.intern(st)
	e.setStyle(e.root, e.composeStyle(e.root))
	e.moved++
}

// extendUnderBottom has the scroll containers that end at the bottom of
// what the window's insets leave go on under the inset at the bottom, as
// UIKit's scroll views go under a floating tab bar and the home
// indicator, and Android's under the gesture bar: their content scrolls
// there, and as far again, for its end to come out from under it. What
// does not scroll stays clear of it.
func (e *engine) extendUnderBottom() {
	b := float32(e.insets.Bottom)
	edge := e.height - b
	near := func(a, b float32) bool { return a-b < 0.5 && b-a < 0.5 }
	var walk func(id nodeID, y float32)
	walk = func(id nodeID, y float32) {
		for c := e.firstKid(id); c != 0; c = e.nextKid(c, id) {
			n := e.n(c)
			cy := y + n.y
			if _, sy := e.style(c).scrolls(); !sy {
				walk(c, cy)
				continue
			}
			// What scrolls inside it moves with it.
			x := e.x(c)
			end := cy + n.h
			if x.under == b && near(end, edge+b) || !near(end, edge) {
				continue
			}
			n.h += b
			x.contentH += b
			x.under = b
			e.mark(c, dirtyPaint)
			// Hit testing looks under the inset, past its ancestors' boxes.
			for p := n.parent; p != 0; p = e.n(p).parent {
				e.n(p).flags |= flagOverflows
			}
		}
	}
	walk(e.root, 0)
}

// titleScrollSurface is the surface whose bars follow the page's scroll,
// or nil.
func (e *engine) titleScrollSurface() platform.TitleScrollSurface {
	s, ok := e.host.(platform.TitleScrollSurface)
	if h, isWindow := e.host.(*windowHost); !ok && isWindow {
		s, ok = h.conn.Surface.(platform.TitleScrollSurface)
	}
	if !ok || !s.TitleScrolls() {
		return nil
	}
	return s
}

// extendUnderTop has vertical scroll containers that start at the window's top
// inset extend upward under it, shifting their children down by that inset so
// content begins clear of the bar and slides behind it while scrolling.
func (e *engine) extendUnderTop() {
	if e.titleScrollSurface() == nil {
		return
	}
	t := float32(e.insets.Top)
	if t <= 0 {
		return
	}
	near := func(a, b float32) bool { return a-b < 0.5 && b-a < 0.5 }
	var walk func(id nodeID, y float32)
	walk = func(id nodeID, y float32) {
		for c := e.firstKid(id); c != 0; c = e.nextKid(c, id) {
			n := e.n(c)
			cy := y + n.y
			if _, sy := e.style(c).scrolls(); !sy {
				walk(c, cy)
				continue
			}
			x := e.x(c)
			if x.virt != nil {
				continue
			}
			if x.underTop == t && near(cy, 0) || !near(cy, t) {
				continue
			}
			n.y -= t
			n.h += t
			x.contentH += t
			x.underTop = t
			for k := e.firstKid(c); k != 0; k = e.nextKid(k, c) {
				e.n(k).y += t
			}
			e.mark(c, dirtyPaint)
			for p := n.parent; p != 0; p = e.n(p).parent {
				e.n(p).flags |= flagOverflows
			}
		}
	}
	walk(e.root, 0)
}
