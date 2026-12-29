package ui

import (
	"github.com/egoist/mygo/internal/platform"
)

// What widgets of their own use, as the code editor of package
// ui/editor: an element that places its children itself, as a virtual
// list does its rows, the wheel, and the modifier keys held.

// Placer places the children of an element itself, as a code editor its
// lines: Place puts each where it goes, made as they come into view and
// removed as they leave it, while the elements around it lay out as they
// do. It is a virtual container (virtual.go): Element.Relayout has it
// place its children again, without laying anything else out unless its
// ContentSize changed the size of an element sized by its content.
type Placer interface {
	// ContentSize returns the size of what the element holds, which an
	// element sized by its content (Auto) takes, without placing it. It
	// is read again after each Place: call Relayout as it changes.
	ContentSize() (w, h float32)
	// Place places the element's children in its content box, w×h, with
	// Element.Place, after its size changed or Relayout asked for it. It
	// may make children and remove them as it goes. What a signal it sets
	// changes lays out in the same frame, inside the element too, which
	// then places its children again.
	Place(w, h float32)
}

// placer is a Placer as the engine's virtual layout.
type placer struct {
	e  *engine
	id nodeID
	p  Placer
	// w and h are the size of the content as last measured.
	w, h float32
	// follows says that Place read what shows of the element (Shown),
	// which it last showed: the engine places again as that changes.
	follows bool
	shown   Rect
}

func (pl *placer) contentSize() (float32, float32) {
	w, h := pl.p.ContentSize()
	pl.w, pl.h = w, h
	return w, h
}

func (pl *placer) layout(full bool) {
	e := pl.e
	n := e.n(pl.id)
	st := e.style(pl.id)
	l, t, r, b := st.edges()
	// Cleared first: what Place asks for again (Relayout) is placed in
	// another round of the frame's layout.
	n.dirty &^= dirtyWindow
	w, h := max(n.w-l-r, 0), max(n.h-t-b, 0)
	if pl.follows {
		pl.shown = e.shownPart(pl.id)
	}
	// It is placing while Place runs, and no longer as the bindings that
	// what Place set woke run after it: what they change inside the
	// element, having been placed, has it place again, in another round
	// of the frame's layout (mark).
	e.handle(func() {
		saved := e.windowing
		e.windowing = pl.id
		defer func() { e.windowing = saved }()
		pl.p.Place(w, h)
	})
	// An element as wide or as high as its content, measured since it
	// last laid out, lays out again when placing it (or what Relayout
	// followed) changed the content's size: Relayout measures it again.
	// It marks itself as the one placing, so that a virtual container
	// around it that is placing its rows (a List) places them again
	// (dirtyWindow) for the new size.
	if n = e.n(pl.id); n.hpass != 0 || n.ipass != 0 {
		ps := e.style(pl.id)
		_, wFixed := ps.Width.Resolve(inf)
		_, hFixed := ps.Height.Resolve(inf)
		if wide, high := n.ipass != 0 && !wFixed, n.hpass != 0 && !hFixed; wide || high {
			if cw, ch := pl.p.ContentSize(); wide && cw != pl.w || high && ch != pl.h {
				saved := e.windowing
				e.windowing = pl.id
				e.mark(pl.id, dirtyLayout)
				e.windowing = saved
			}
		}
	}
}

// shownPart returns the part of id's box the window shows, inside the
// clips around it, relative to the box.
func (e *engine) shownPart(id nodeID) Rect {
	r := e.absRect(id)
	v := e.clipOf(id).Intersect(r)
	if v.Empty() {
		return Rect{}
	}
	return Rect{v.X - r.X, v.Y - r.Y, v.W, v.H}
}

// followShown has the engine place again the Placers whose Place read
// what shows of their elements, and the lists whose rows are made while
// they show (ListElement.MadeWhileShown), as that changes enough for
// stale to report it: as a container around them scrolls. v is id's
// virtual layout.
func (e *engine) followShown(id nodeID, v virtualLayout, stale func(shown Rect) bool) {
	if e.follow == nil {
		type follower struct {
			v     virtualLayout
			stale func(Rect) bool
		}
		followers := map[nodeID]follower{}
		e.follow = func(id nodeID, v virtualLayout, stale func(Rect) bool) { followers[id] = follower{v, stale} }
		e.placeShown = func() bool {
			again := false
			for id, f := range followers {
				if e.n(id).flags&flagRemoved != 0 || e.ext[id] == nil || e.ext[id].scroll.virt != f.v {
					delete(followers, id)
					continue
				}
				if e.n(id).laid && f.stale(e.shownPart(id)) {
					e.mark(id, dirtyWindow|dirtyPaint|dirtyAccess)
					again = true
				}
			}
			return again
		}
	}
	e.follow(id, v, stale)
}

func (pl *placer) placesAlone() bool { return true }

func (pl *placer) reveal(y, h float32)              {}
func (pl *placer) bar() (float64, float64, float64) { return 0, 0, 0 }

// Placer has p place the element's children (see Placer).
func (el Element) Placer(p Placer) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		e.n(id).flags |= flagVirtual
		e.x(id).scrollOf().virt = &placer{e: e, id: id, p: p}
		e.n(id).grp |= groupManaged
		e.mark(id, dirtyLayout|dirtyPaint)
	}
	return el
}

// Shown returns the part of the element's box the window shows, inside
// the scroll containers and clips around it, relative to the box: what a
// Placer of an element taller than what shows of it, as an editor as
// high as its lines in a scroll view, places. A Placer whose Place reads
// it places again whenever that part changes.
func (el Element) Shown() Rect {
	id := el.node()
	if id == 0 {
		return Rect{}
	}
	e := el.c.e
	var pl *placer
	if x := e.ext[id]; x != nil {
		pl, _ = x.scroll.virt.(*placer)
	}
	if pl != nil {
		if !pl.follows {
			pl.follows = true
			e.followShown(id, pl, func(r Rect) bool { return r != pl.shown })
		}
		pl.shown = e.shownPart(id)
		return pl.shown
	}
	return e.shownPart(id)
}

// Reveal scrolls the scroll containers around the element to show r, a
// part of its box: as an editor as high as its lines brings a match into
// view, having no scroll of its own.
func (el Element) Reveal(r Rect) {
	if id := el.node(); id != 0 {
		e := el.c.e
		box := e.absRect(id)
		e.revealRect(id, Rect{box.X + r.X, box.Y + r.Y, r.W, r.H}, 0)
	}
}

// virtual returns the virtual layout of x's node, nil for none.
func (x *nodeExt) virtual() virtualLayout {
	if x == nil {
		return nil
	}
	return x.scroll.virt
}

// Place puts the element at (x, y) in its parent's content box, w×h, and
// lays out what is inside it: from a Placer's Place. It places the
// element's children, or elements deeper inside boxes it placed, as the
// code editor places its lines in a box over all of it. Never a scroll
// container's child, unless the container is the element placing: a
// scroll view knows how far it scrolls by laying out what it holds
// itself, and does not scroll over what was placed from outside; give
// its child a Placer of its own. An element that only moves by whole
// device pixels replays what it painted, translated.
func (el Element) Place(x, y, w, h float32) {
	if id := el.node(); id != 0 {
		e := el.c.e
		if inspectorBuilt && e.windowing != 0 {
			if p := e.flowParent(id); p != e.windowing && p != 0 {
				if sx, sy := e.style(p).scrolls(); sx || sy {
					inspectStrayPlace()
				}
			}
		}
		pst := e.style(e.n(id).parent)
		l, t, _, _ := pst.edges()
		e.place(id, l+x, t+y)
		e.arrange(id, w, h)
	}
}

// MeasureWithin returns the size the element takes within maxW×maxH, as
// its parent's layout would measure it: for a Placer sizing what it
// places. Pass a large size, as 1e30, for unbounded.
func (el Element) MeasureWithin(maxW, maxH float32) (w, h float32) {
	if id := el.node(); id != 0 {
		return el.c.e.measure(id, min(maxW, inf), min(maxH, inf))
	}
	return 0, 0
}

// Remove takes the element and what is inside it out of the window, as a
// Placer does with the children leaving its view. Its Elements no longer
// do anything; what its children closures made with bindings is
// disposed with it when it was made in a Show, For or Dynamic. A Show,
// For, Dynamic or List inside it stops, with what it made, as what it
// follows next changes.
func (el Element) Remove() {
	if id := el.node(); id != 0 {
		el.c.e.remove(id)
	}
}

// access has fn tell assistive technology more of the element as it
// reads the window, after what its role, label, state and the app's
// methods tell: the widgets of package ui and the hooks of the public
// API (AccessText), on the node the backends get. fn runs as the tree is
// read; mark the element with Repaint as what it tells changes. The last
// call says what is told.
func (el Element) access(fn func(n *platform.AccessNode)) Element {
	if id := el.node(); id != 0 {
		el.c.e.x(id).accOf().access = fn
	}
	return el
}
