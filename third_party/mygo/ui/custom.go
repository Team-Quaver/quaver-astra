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
// place its children again, without laying anything else out.
type Placer interface {
	// ContentSize returns the size of what the element holds, which an
	// element sized by its content (Auto) takes, without placing it.
	ContentSize() (w, h float32)
	// Place places the element's children in its content box, w×h, with
	// Element.Place, after its size changed or Relayout asked for it. It
	// may make children and remove them as it goes.
	Place(w, h float32)
}

// placer is a Placer as the engine's virtual layout.
type placer struct {
	e  *engine
	id nodeID
	p  Placer
	// h is the height of the content as last measured.
	h float32
	// follows says that Place read what shows of the element (Shown),
	// which it last showed: the engine places again as that changes.
	follows bool
	shown   Rect
}

func (pl *placer) contentSize() (float32, float32) {
	w, h := pl.p.ContentSize()
	pl.h = h
	return w, h
}

func (pl *placer) layout(full bool) {
	e := pl.e
	n := e.n(pl.id)
	st := e.style(pl.id)
	l, t, r, b := st.edges()
	saved := e.windowing
	e.windowing = pl.id
	defer func() { e.windowing = saved }()
	// Cleared first: what Place asks for again (Relayout) is placed in
	// another round of the frame's layout.
	n.dirty &^= dirtyWindow
	w, h := max(n.w-l-r, 0), max(n.h-t-b, 0)
	if pl.follows {
		pl.shown = e.shownPart(pl.id)
	}
	e.handle(func() { pl.p.Place(w, h) })
	// An element as high as its content lays out again when placing it
	// changed its height.
	if n = e.n(pl.id); n.hpass != 0 {
		if _, fixed := e.style(pl.id).Height.Resolve(inf); !fixed {
			if _, ch := pl.p.ContentSize(); ch != pl.h {
				e.mark(pl.id, dirtyLayout)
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
				if e.n(id).flags&flagRemoved != 0 || e.ext[id] == nil || e.ext[id].virt != f.v {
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
		e.x(id).virt = &placer{e: e, id: id, p: p}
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
		pl, _ = x.virt.(*placer)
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
	return x.virt
}

// Place puts the element at (x, y) in its parent's content box, w×h, and
// lays out what is inside it: from a Placer's Place. An element that only
// moves by whole device pixels replays what it painted, translated.
func (el Element) Place(x, y, w, h float32) {
	if id := el.node(); id != 0 {
		e := el.c.e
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

// Access has fn tell assistive technology more of the element as it
// reads the window, after what its role, label and state tell: a code
// editor's text, its selection and where its lines show (Value,
// SelStart, LineBoxes). fn runs as the tree is read; mark the element
// with Relayout or Repaint as what it tells changes.
func (el Element) Access(fn func(n *platform.AccessNode)) Element {
	if id := el.node(); id != 0 {
		el.c.e.x(id).access = fn
	}
	return el
}

// AccessChildren has fn add nodes inside the element for assistive
// technology beyond its children, as a diff's side the lines in view,
// each read as what it is: add appends a node under parent, its Parent
// set. IDs must not be the engine's: mix the parent's ID with the
// node's own, the same from frame to frame.
func (el Element) AccessChildren(fn func(parent *platform.AccessNode, add func(platform.AccessNode))) Element {
	if id := el.node(); id != 0 {
		el.c.e.x(id).accessIn = func(t *platform.AccessTree, parent int) {
			if parent < 0 {
				return
			}
			p := t.Nodes[parent]
			el.c.e.handle(func() {
				fn(&p, func(n platform.AccessNode) {
					n.Parent = parent
					t.Nodes = append(t.Nodes, n)
				})
			})
		}
	}
	return el
}
