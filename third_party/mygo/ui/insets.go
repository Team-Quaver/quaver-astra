package ui

import (
	"slices"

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
			if x.scroll.under == b && near(end, edge+b) || !near(end, edge) {
				continue
			}
			n.h += b
			sc := x.scrollOf()
			if sc.virt == nil {
				sc.contentH += b
			}
			sc.under = b
			e.extended = append(e.extended, movingRef{c, n.gen})
			e.mark(c, dirtyPaint)
			// Hit testing looks under the inset, past its ancestors' boxes.
			for p := n.parent; p != 0; p = e.n(p).parent {
				e.n(p).flags |= flagOverflows
			}
		}
	}
	walk(e.root, 0)
}

// retract gives the scroll containers that go on under the insets the
// boxes and content layout gave them, before it lays out again: one that
// comes out as high as it was with an inset would keep the content that
// went with it.
func (e *engine) retract() {
	for _, r := range e.extended {
		n, x := e.n(r.id), e.ext[r.id]
		if n.gen != r.gen || x == nil || x.scroll.under == 0 && x.scroll.underTop == 0 {
			continue
		}
		if t := x.scroll.underTop; t != 0 {
			n.y += t
			for k := e.firstKid(r.id); k != 0; k = e.nextKid(k, r.id) {
				e.n(k).y -= t
			}
		}
		n.h -= x.scroll.under + x.scroll.underTop
		sc := x.scroll
		if sc.virt == nil {
			sc.contentH -= sc.under + sc.underTop
		}
		sc.under, sc.underTop = 0, 0
		e.moved++
		e.mark(r.id, dirtyPaint)
	}
	e.extended = e.extended[:0]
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
			if x.scroll.virt != nil {
				continue
			}
			if x.scroll.underTop == t && near(cy, 0) || !near(cy, t) {
				continue
			}
			n.y -= t
			n.h += t
			sc := x.scrollOf()
			sc.contentH += t
			sc.underTop = t
			e.extended = append(e.extended, movingRef{c, n.gen})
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

// Reserved is what the system keeps of the window for itself
// (Context.Reserved), in DIPs from the window's top left corner, whatever
// its safe area.
type Reserved struct {
	// Divisions are where the screen divides in two, as the iPhone Duo's
	// fold while it is half-open: what the app draws should not cross
	// them, a dialog keeping to one side, a bar standing on one.
	Divisions []Rect
	// Occlusions are what the screen hides, as a camera in it. The safe
	// area leaves the whole edge of one out: what draws past it, along
	// that edge, keeps clear of the occlusion alone.
	Occlusions []Rect
	// VerticalBar is the edge the system stands its bars on in a column,
	// SideLeft or SideRight, or zero with them at the top and bottom: a
	// bar of tabs the app draws stands there too.
	VerticalBar Side
}

// Reserved returns what the system keeps of the window, which its safe
// area doesn't tell: on iOS 27.1 and later, the iPhone Duo's fold while it is
// half-open and its inner screen's camera (UIKit's reserved regions), and
// the edge its bars stand on in a column (verticalBarEdge). Other systems
// and devices report none. It is read as a signal is, and changes as they
// do:
//
//	r := c.Reserved()
//	tabs.Style(s.Dynamic(func() s.Attr {
//		if r.Get().VerticalBar == ui.SideRight {
//			return s.Of(s.Right(0), s.Top(0), s.Bottom(0), s.Direction(s.Vertical))
//		}
//		return s.Of(s.Left(0), s.Right(0), s.Bottom(0))
//	}))
func (c *Context) Reserved() Reader[Reserved] {
	e := c.e
	if e.reservedSig == nil {
		e.reservedSig = reactive.NewSignalFunc(e.reservedOf(e.reserved), reservedEqual)
	}
	return e.reservedSig
}

func reservedEqual(a, b Reserved) bool {
	return a.VerticalBar == b.VerticalBar && slices.Equal(a.Divisions, b.Divisions) && slices.Equal(a.Occlusions, b.Occlusions)
}

// reservedOf maps what the system keeps to the content's DIPs.
func (e *engine) reservedOf(in platform.Reserved) Reserved {
	z := float64(e.zoomFactor())
	rects := func(v []platform.RectF) []Rect {
		var r []Rect
		for _, f := range v {
			r = append(r, Rect{float32(f.X / z), float32(f.Y / z), float32(f.W / z), float32(f.H / z)})
		}
		return r
	}
	r := Reserved{Divisions: rects(in.Divisions), Occlusions: rects(in.Occlusions)}
	switch in.VerticalBar {
	case "left":
		r.VerticalBar = SideLeft
	case "right":
		r.VerticalBar = SideRight
	}
	return r
}

// setReserved takes what the system keeps of the window, in its DIPs.
func (e *engine) setReserved(in platform.Reserved) {
	e.reserved = in
	if e.reservedSig != nil {
		r := e.reservedOf(in)
		e.handle(func() { e.reservedSig.Set(r) })
	}
}
