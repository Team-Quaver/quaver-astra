package ui

import (
	sa "github.com/egoist/mygo/internal/styleattr"
	"math"

	"github.com/egoist/mygo/internal/gridlayout"
	"github.com/egoist/mygo/style"
)

// inf is an unbounded size.
const inf = float32(1e30)

// layout lays out what changed since the last frame, and the whole window
// when it resized. A node whose layout and subtree are clean, arranged at
// the size it had, keeps its children where they were.
func (e *engine) layout() {
	e.resized = e.width != e.laidW || e.height != e.laidH
	defer func() { e.resized = false }()
	if e.resized {
		e.mark(e.root, dirtyLayout)
		for _, l := range e.layers {
			e.mark(l.root, dirtyLayout)
		}
		e.laidW, e.laidH = e.width, e.height
	}
	// A virtual container placing its rows may find that its content's
	// height changed its own, and lay it out anew: a few rounds settle it.
	e.pass++
	moved := e.moved
	defer func() {
		if e.insets.Top > 0 && (e.moved != moved || e.resized) {
			e.extendUnderTop()
		}
		if e.insets.Bottom > 0 && (e.moved != moved || e.resized) {
			e.extendUnderBottom()
		}
	}()
rounds:
	for range 4 {
		root := e.n(e.root)
		switch {
		case layoutDirty(root):
			e.retract()
			w, h := e.width, e.height
			if inspectorBuilt {
				// Beside the inspector's panel, or above it.
				w -= e.dock
				h -= e.dockH
			}
			e.layWIndep, e.layHIndep = true, true
			e.arrange(e.root, w, h)
			e.layWIndep, e.layHIndep = false, false
		case len(e.tightDirty) > 0:
			e.layoutTight()
		case root.dirty&(dirtyWindow|dirtyWindow<<16) != 0:
			// Only virtual containers place rows again: scrolled, or a row
			// in them laid out anew. Nothing around them lays out.
			e.window(e.root)
		case e.placeShown != nil && e.placeShown():
			// What shows of an element placing only that changed, as a
			// container around it scrolled.
			e.window(e.root)
		default:
			break rounds
		}
		e.pass++
	}
	// The layers after the view, which they may be placed by, settled as
	// the view is: a virtual container in one places its rows again.
	// Laying one out may close others, as a virtual list retiring a row
	// whose menu is open: the layers are those open as the loop starts,
	// less those closed since (#2976).
	var buf [8]*layer
	for _, l := range append(buf[:0], e.layers...) {
		if l.ghost || !l.open {
			continue
		}
		var saved Stats
		if inspectorBuilt {
			saved = e.stats
		}
		e.layoutLayer(l)
		for range 4 {
			if !l.open {
				break
			}
			r := e.n(l.root)
			if layoutDirty(r) {
				e.layoutLayer(l)
			} else if r.dirty&(dirtyWindow|dirtyWindow<<16) != 0 {
				e.window(l.root)
			} else {
				break
			}
			e.pass++
		}
		if inspectorBuilt && l.flags&layerUncounted != 0 {
			e.stats = saved
		}
	}
}

// window has the virtual containers marked dirtyWindow in id's subtree
// place their rows again.
func (e *engine) window(id nodeID) {
	n := e.n(id)
	if n.dirty&dirtyWindow != 0 {
		n.dirty &^= dirtyWindow
		if x := e.ext[id]; x != nil && x.scroll.virt != nil && n.laid {
			x.scroll.virt.layout(false)
			if r, ok := x.scroll.virt.(rowsOwner); ok && r.empty() != r.laidEmpty() {
				// Its other children show, or hide, as it empties or
				// fills (arrangeListExtras).
				e.mark(id, dirtyLayout)
			}
		}
	}
	if n = e.n(id); n.dirty&(dirtyWindow<<16) == 0 {
		return
	}
	n.dirty &^= dirtyWindow << 16
	for c := n.first; c != 0; c = e.n(c).next {
		if e.n(c).dirty&(dirtyWindow|dirtyWindow<<16) != 0 {
			e.window(c)
		}
	}
}

// layoutDirty reports whether id or a node inside it lays out again.
func layoutDirty(n *node) bool { return n.dirty&(dirtyLayout|dirtyLayout<<16) != 0 }

// firstKid returns the first child of p in the flow: groups give their
// children in their place, and hidden nodes are skipped.
func (e *engine) firstKid(p nodeID) nodeID { return e.flowFrom(e.n(p).first, p, false) }

// nextKid returns the child of p in the flow after c.
func (e *engine) nextKid(c, p nodeID) nodeID { return e.flowFrom(e.after(c, p), p, false) }

// firstKidCommit and nextKidCommit walk id's children in the flow while
// committing a layout, clearing layout dirty bits on any groups traversed
// so single-dirty-child tracking starts clean on subsequent frames.
func (e *engine) firstKidCommit(p nodeID) nodeID   { return e.flowFrom(e.n(p).first, p, true) }
func (e *engine) nextKidCommit(c, p nodeID) nodeID { return e.flowFrom(e.after(c, p), p, true) }

func (e *engine) flowFrom(c, p nodeID, commit bool) nodeID {
	for c != 0 {
		n := e.n(c)
		switch {
		case n.flags&flagHidden != 0 || n.kind != kindGroup && n.flags&(flagExiting|flagCollapsing) == flagExiting:
			// Leaving nodes take no room: they stay where they were,
			// but for the room they collapse from. A group leaving, as a
			// row of a For, holds nodes leaving, which say so.
			c = e.after(c, p)
		case n.kind == kindGroup:
			if commit {
				if n.dirtyKid == dirtyKidSome {
					e.dropDirtyKids(c)
				}
				n.dirty &^= dirtyLayout | dirtyLayout<<16
				n.dirtyKid = 0
			}
			if n.first != 0 {
				c = n.first
			} else {
				c = e.after(c, p)
			}
		default:
			return c
		}
	}
	return 0
}

// after returns the node after c among the children of p, groups
// flattened: c's next sibling, or that of the group it ends.
func (e *engine) after(c, p nodeID) nodeID {
	for c != 0 && c != p {
		n := e.n(c)
		if n.next != 0 {
			return n.next
		}
		c = n.parent
	}
	return 0
}

// edges returns the room padding and border take on each side.
func (s *cstyle) edges() (l, t, r, b float32) {
	bt, br, bb, bl := s.borders()
	return s.Padding.Left + bl, s.Padding.Top + bt, s.Padding.Right + br, s.Padding.Bottom + bb
}

// padAlong returns the room padding and border take along a row's
// direction or a column's.
func (s *cstyle) padAlong(row bool) float32 {
	l, t, r, b := s.edges()
	if row {
		return l + r
	}
	return t + b
}

// borders returns the widths of the border's sides: its Borders', or
// BorderWidth on each.
func (s *cstyle) borders() (t, r, b, l float32) {
	if s.Borders.IsSet() {
		return s.Borders.Top, s.Borders.Right, s.Borders.Bottom, s.Borders.Left
	}
	bw := s.BorderWidth
	return bw, bw, bw, bw
}

// borderSides returns the widths of the border's sides, top, right,
// bottom and left, as a scene.Op's.
func (s *cstyle) borderSides() [4]float32 {
	t, r, b, l := s.borders()
	return [4]float32{t, r, b, l}
}

// bordered reports whether the style has a border of some width.
func (s *cstyle) bordered() bool {
	t, r, b, l := s.borders()
	return t > 0 || r > 0 || b > 0 || l > 0
}

// clampSize bounds v by the min and max lengths within base.
func clampSize(v float32, mn, mx style.Length, base float32) float32 {
	if m, ok := mx.Resolve(base); ok && v > m {
		v = m
	}
	if m, ok := mn.Resolve(base); ok && v < m {
		v = m
	}
	return max(v, 0)
}

// scrolls reports whether the style scrolls horizontally and vertically.
func (s *cstyle) scrolls() (x, y bool) {
	switch s.Overflow {
	case style.Scroll:
		return false, true
	case style.ScrollX:
		return true, false
	case style.ScrollBoth:
		return true, true
	}
	return false, false
}

// clips reports whether the style clips what is inside it, along either
// axis: Clip, ClipX, ClipY or a scroll.
func (s *cstyle) clips() bool { return s.Overflow != 0 && s.Overflow != style.Visible }

// clipsBoth reports whether the style clips what is inside it along both
// axes: all but ClipX and ClipY.
func (s *cstyle) clipsBoth() bool {
	return s.clips() && s.Overflow != style.ClipX && s.Overflow != style.ClipY
}

// clipTo returns r, a box of an element of the style, as far as it
// clips: reaching far beyond it along an axis it does not clip (ClipX,
// ClipY).
func (s *cstyle) clipTo(r Rect) Rect {
	const far = 1e6
	switch s.Overflow {
	case style.ClipX:
		r.Y, r.H = -far, 2*far
	case style.ClipY:
		r.X, r.W = -far, 2*far
	}
	return r
}

// contentMeasurer is a widget that sizes its element's content itself,
// as a text area does its text, in place of children.
type contentMeasurer interface {
	measureContent(maxW, maxH float32) (w, h float32)
}

// contentFitter is a widget that chooses the children of its element
// that show at the size it is given, before they are laid out in it, as
// a toolbar hides those that do not fit.
type contentFitter interface {
	fit(iw, ih float32)
}

// measurer returns the widget of id that sizes its content, if it has
// one.
func (e *engine) measurer(id nodeID) contentMeasurer {
	if x := e.ext[id]; x != nil {
		m, _ := x.widget.(contentMeasurer)
		return m
	}
	return nil
}

// isGrid reports whether the style lays its children out in a grid.
func (s *cstyle) isGrid() bool { return s.Columns.Len() > 0 || s.Rows.Len() > 0 }

// gaps returns the room between the children horizontally and
// vertically.
func (s *cstyle) gaps() (x, y float32) {
	x, y = s.Gap, s.Gap
	if s.has(sa.UGapX) {
		x = s.GapX
	}
	if s.has(sa.UGapY) {
		y = s.GapY
	}
	return x, y
}

// flexGaps returns the room between the children along the direction and
// between lines.
func (s *cstyle) flexGaps(row bool) (along, lines float32) {
	x, y := s.gaps()
	if row {
		return x, y
	}
	return y, x
}

// arrange gives id the size w×h, and lays its children out in it.
func (e *engine) arrange(id nodeID, w, h float32) {
	n := &e.nodes[id]
	if (n.laid && (n.w != w || n.h != h || n.flags&flagMoving != 0) || n.flags&flagEntering != 0) && e.motion != nil {
		// A Size transition gives it the size it shows on the way.
		w, h = e.motion.sized(e, id, w, h)
		n = &e.nodes[id]
	}
	if !layoutDirty(n) && n.laid && !n.deferred && n.w == w && n.h == h {
		return
	}
	if n.dirty&dirtyLayout == 0 && n.dirty&(dirtyLayout<<16) != 0 && n.laid && !n.deferred && n.w == w && n.h == h {
		if e.tryArrangeSingleDirty(id, w, h) {
			return
		}
	}
	resized := n.w != w || n.h != h
	n.w, n.h, n.laid, n.deferred = w, h, true, false
	if resized {
		e.moved++
		// What it paints, and what is inside it that it clips, changes.
		n.dirty |= dirtyPaint
		e.markPaintFast(id)
		if n.flags&flagPosed != 0 && n.first != 0 {
			// Its pose turns and scales around its middle, and moves by
			// shares of its size: what is inside it paints anew posed so.
			e.repose(id)
		}
		n = &e.nodes[id]
	}
	if n.dirtyKid == dirtyKidSome {
		e.dropDirtyKids(id)
	}
	n.dirty &^= dirtyLayout | dirtyLayout<<16
	n.dirtyKid = 0
	if n.kind == kindText {
		if n.dirty&dirtyText != 0 {
			e.tcache[id].ok = false
			n.dirty &^= dirtyText
		}
		if e.inline != nil && n.first != 0 {
			// The elements inside it, where their objects went.
			m := e.meta(id)
			prevWI, prevHI := e.layWIndep, e.layHIndep
			e.layWIndep, e.layHIndep = false, false
			e.inline.place(id, m.padL, m.padT, max(w-m.padL-m.padR, 0))
			e.layWIndep, e.layHIndep = prevWI, prevHI
			e.noteOverflow(id)
		} else {
			n.flags &^= flagOverflows
		}
		return
	}
	if n.first == 0 && n.flags&flagVirtual == 0 {
		// Nothing inside it to lay out, as most boxes: nor anything for
		// a widget to choose, a scroll to reach or a grid to draw.
		e.stats.Arranged++
		m := e.meta(id)
		if x := e.ext[id]; x == nil || x.widget == nil {
			if m.flags&(lmGrid|lmScrollX|lmScrollY) == 0 {
				n.flags &^= flagOverflows
				return
			}
		}
	} else {
		if x := e.ext[id]; x != nil && (x.scroll.scrollsX || x.scroll.scrollsY) {
			e.unscroll(id, x)
		}
		if c := n.first; e.nodes[c].next == 0 && e.nodes[c].kind == kindText && e.tryArrangeSingleText(id, w, h) {
			e.noteOverflow(id)
			return
		}
		e.stats.Arranged++
	}
	outer := e.arranging
	e.arranging = id
	if n.flags&flagVirtual != 0 {
		n.dirty &^= dirtyWindow
		v := e.ext[id].scroll.virt
		prevWI, prevHI := e.layWIndep, e.layHIndep
		e.layWIndep, e.layHIndep = false, false
		v.layout(true)
		if r, ok := v.(rowsOwner); ok {
			e.arrangeListExtras(id, w, h, r)
		}
		e.layWIndep, e.layHIndep = prevWI, prevHI
		e.arranging = outer
		e.noteOverflow(id)
		return
	}
	m := &e.styles.meta[n.rstyle&styleSlotMask]
	l, t, r, b := m.padL, m.padT, m.padR, m.padB
	iw, ih := max(w-l-r, 0), max(h-t-b, 0)
	x := e.ext[id]
	rtl := e.rtl
	if e.dirs != 0 {
		rtl = e.rtlAt(id)
	}
	// Ultra-fast direct path for plain non-scrolling, non-clipping, non-widget,
	// non-motion LTR flex containers (the vast majority of interior UI nodes).
	if (x == nil || x.widget == nil) && e.motion == nil && !e.layClipped && !rtl &&
		m.flags&(lmGrid|lmStacked|lmScrollX|lmScrollY|lmClips|lmReverse|lmBaseline|lmHasAlignContent) == 0 {
		oofStart := len(e.oofBuf)
		align := m.align
		if align == 0 {
			align = style.Stretch
		}
		justify := m.justify
		var ov, ok bool
		if m.flags&lmWrap != 0 {
			if m.flags&lmRow != 0 && (justify == 0 || justify == style.Start) && (align == style.Start || align == style.Stretch) && iw < inf && !e.styles.list[n.rstyle&styleSlotMask].WrapReverse {
				_, _, ov, ok = e.fastWrapRow(id, m, iw, ih, l, t, w, h, oofStart)
			}
		} else if m.flags&lmRow != 0 {
			if iw < inf && ih < inf {
				if justify == 0 || justify == style.Start {
					_, _, ov, ok = e.fastSimpleRow(id, m, align, iw, ih, l, t, w, h)
				}
				if !ok {
					_, _, ov, ok = e.fastRow(id, m, align, justify, iw, ih, l, t, w, h, oofStart)
				}
			}
		} else if iw < inf && ih < inf {
			_, _, ov, ok = e.fastCol(id, m, align, justify, iw, ih, l, t, w, h, oofStart)
		}
		if ok {
			if len(e.oofBuf) > oofStart {
				if e.arrangeOutOfFlowList(id, e.style(id), w, h, false, oofStart) {
					ov = true
				}
			}
			e.oofBuf = e.oofBuf[:oofStart]
			e.arranging = outer
			n = &e.nodes[id]
			if ov {
				n.flags |= flagOverflows
			} else {
				n.flags &^= flagOverflows
			}
			return
		}
		e.oofBuf = e.oofBuf[:oofStart]
	}
	s := e.style(id)
	if x != nil && x.widget != nil {
		if f, ok := x.widget.(contentFitter); ok {
			// It chooses the children that show at this size, as a
			// toolbar those that fit.
			f.fit(iw, ih)
			s = e.style(id)
			m = e.meta(id)
		}
	}
	sx, sy := m.flags&lmScrollX != 0, m.flags&lmScrollY != 0
	prevClip, prevClipped := e.layClip, e.layClipped
	if n.flags&(flagPosed|flagMoving) != 0 {
		e.layClipped = false
	} else if sx || sy {
		vc := s.clipTo(Rect{0, 0, w, h})
		if e.layClipped {
			vc = e.layClip.Intersect(vc)
		}
		if x != nil {
			vc.X += x.scroll.scrollX
			vc.Y += x.scroll.scrollY
		}
		e.layClip, e.layClipped = vc, true
	} else if m.flags&lmClips != 0 && e.layClipped {
		e.layClip = e.layClip.Intersect(s.clipTo(Rect{0, 0, w, h}))
	}
	var extentW, extentH float32
	span := iw
	needNoteOverflow := false
	inlineOver := false
	hasOutOfFlow := true
	oofStart := -1
	if m.flags&lmGrid != 0 && gridlayout.Layout != nil {
		gw, gh := iw, ih
		if sx {
			gw = inf
		}
		if sy {
			gh = inf
		}
		prevWI, prevHI := e.layWIndep, e.layHIndep
		e.layWIndep, e.layHIndep = false, false
		extentW, extentH = e.layoutGrid(id, gw, gh, true)
		e.layWIndep, e.layHIndep = prevWI, prevHI
		if e.hasFlow {
			e.updateFlowIndex(id, false, false)
		}
		hasOutOfFlow = e.grid.lastHasOOF
		inlineOver = e.grid.lastOver
		needNoteOverflow = hasOutOfFlow
	} else if m.flags&lmStacked != 0 {
		prevWI, prevHI := e.layWIndep, e.layHIndep
		e.layWIndep, e.layHIndep = false, false
		extentW, extentH, span, hasOutOfFlow = e.layoutStack(id, s, iw, ih, true, sx, sy, l, t)
		e.layWIndep, e.layHIndep = prevWI, prevHI
		if e.hasFlow {
			e.updateFlowIndex(id, false, false)
		}
		needNoteOverflow = true
	} else if ew, eh, sp, os, ov, ok := e.flexFast(id, m, iw, ih, rtl, sx, sy, l, t); ok {
		extentW, extentH, span = ew, eh, sp
		oofStart = os
		inlineOver = ov
		hasOutOfFlow = len(e.oofBuf) > oofStart
	} else {
		prevWI, prevHI := e.layWIndep, e.layHIndep
		e.layWIndep, e.layHIndep = false, false
		extentW, extentH, span, hasOutOfFlow = e.flex(id, s, iw, ih, true, sx, sy, l, t)
		e.layWIndep, e.layHIndep = prevWI, prevHI
		needNoteOverflow = true
	}
	if x != nil && x.widget != nil {
		if a, ok := x.widget.(childAligner); ok {
			a.alignChildren()
			hasOutOfFlow = true
			oofStart = -1
			needNoteOverflow = true
		}
	}
	if hasOutOfFlow {
		if oofStart >= 0 {
			if e.arrangeOutOfFlowList(id, s, w, h, rtl, oofStart) {
				inlineOver = true
			}
			e.oofBuf = e.oofBuf[:oofStart]
		} else {
			e.arrangeOutOfFlow(id, s, w, h, rtl, nil)
		}
	} else if oofStart >= 0 {
		e.oofBuf = e.oofBuf[:oofStart]
	}
	if sx || sy {
		sc := e.x(id).scrollOf()
		sc.scrollsX, sc.scrollsY = sx, sy
		sc.contentW, sc.contentH = extentW+l+r, extentH+t+b
		switch {
		case rtl && sx:
			// Right to left, scrolling sideways starts at the right, and
			// keeps as far from there as what it holds grows or it narrows.
			sc.contentW = max(sc.contentW, span+l+r)
			end := max(sc.contentW-w, 0)
			if sc.scrollRTL {
				sc.scrollX += end - sc.endX
			} else {
				sc.scrollX = end
			}
			sc.scrollRTL, sc.endX = true, end
		case sc.scrollRTL:
			sc.scrollX, sc.scrollRTL = 0, false
		}
		e.clampScroll(id)
	}
	e.layClip, e.layClipped = prevClip, prevClipped
	e.arranging = outer
	if needNoteOverflow {
		e.noteOverflow(id)
	} else {
		n = &e.nodes[id]
		if inlineOver {
			n.flags |= flagOverflows
		} else {
			n.flags &^= flagOverflows
		}
	}
}

// arrangeOutOfFlow places id's children out of the flow from the edges
// inside its border, as CSS places them in the padding box; w and h are
// id's size. rows, if not nil, lays out id's rows itself, which this
// leaves to it.
func (e *engine) arrangeOutOfFlow(id nodeID, s *cstyle, w, h float32, rtl bool, rows rowsOwner) {
	bt, br, bb, bl := s.borders()
	pw, ph := max(w-bl-br, 0), max(h-bt-bb, 0)
	for c := e.firstKid(id); c != 0; c = e.nextKid(c, id) {
		if rows != nil && rows.isRow(c) {
			continue
		}
		cs := e.style(c)
		if !cs.outOfFlow() {
			continue
		}
		e.arrangeOneOutOfFlow(c, cs, bl, bt, pw, ph, w, h, rtl)
	}
}

// arrangeOneOutOfFlow places and arranges a single out-of-flow child c inside
// its parent's padding box (bl, bt, pw, ph) of outer size w×h, returning
// whether c overflows w×h.
func (e *engine) arrangeOneOutOfFlow(c nodeID, cs *cstyle, bl, bt, pw, ph, w, h float32, rtl bool) bool {
	left, hasL := cs.Left.Resolve(pw)
	right, hasR := cs.Right.Resolve(pw)
	top, hasT := cs.Top.Resolve(ph)
	bottom, hasB := cs.Bottom.Resolve(ph)
	var mt, mr, mb, ml float32
	if m := &cs.Margin; m.IsSet() {
		mt, mr, mb, ml = noAuto(m.Top), noAuto(m.Right), noAuto(m.Bottom), noAuto(m.Left)
	}
	prevWI, prevHI := e.layWIndep, e.layHIndep
	if at, self, ok := cs.Attach.Anchors(); ok {
		// Its point self on the point at of the padding box, moved by
		// its insets.
		cw, ch := e.measure(c, pw, ph)
		ax, ay := at.Physical(rtl).Fractions()
		fx, fy := self.Physical(rtl).Fractions()
		px := bl + ax*pw - fx*cw + left - right + ml - mr
		py := bt + ay*ph - fy*ch + top - bottom + mt - mb
		e.place(c, px, py)
		e.layWIndep, e.layHIndep = false, false
		e.arrange(c, cw, ch)
		e.layWIndep, e.layHIndep = prevWI, prevHI
		kn := &e.nodes[c]
		kn.tight = false
		return px < 0 || py < 0 || px+cw > w || py+ch > h || kn.flags&(flagOverflows|flagPosed|flagMoving) != 0
	}
	// As wide as it says, as the room between its insets on both
	// sides, or as its content, and as high.
	var cw, ch float32
	wIndep, hIndep := false, false
	noIntW := !cs.MinWidth.IsIntrinsic() && !cs.MaxWidth.IsIntrinsic()
	noIntH := !cs.MinHeight.IsIntrinsic() && !cs.MaxHeight.IsIntrinsic()
	if v, ok := cs.Width.Resolve(pw); ok {
		cw = e.clampWFor(c, cs, v, pw)
		_, wFixed := cs.Width.Resolve(inf)
		wIndep = noIntW && (wFixed || prevWI)
	} else if hasL && hasR {
		cw = e.clampWFor(c, cs, pw-left-right-ml-mr, pw)
		wIndep = noIntW && prevWI
	} else {
		cw = e.fitWidth(c, pw-ml-mr, pw)
	}
	if v, ok := cs.Height.Resolve(ph); ok {
		ch = e.clampHFor(c, cs, v, cw, ph)
		_, hFixed := cs.Height.Resolve(inf)
		hIndep = noIntH && (hFixed || prevHI)
	} else if hasT && hasB {
		ch = e.clampHFor(c, cs, ph-top-bottom-mt-mb, cw, ph)
		hIndep = noIntH && prevHI
	} else {
		ch = e.heightAt(c, cw, ph)
	}
	if m := &cs.Margin; m.IsSet() {
		// Automatic margins take the room left between the insets
		// on both sides, as CSS's: both center it.
		if hasL && hasR {
			ml += autoShare(m.Left, m.Right, pw-left-right-cw-ml-mr)
		}
		if hasT && hasB {
			mt += autoShare(m.Top, m.Bottom, ph-top-bottom-ch-mt-mb)
		}
	}
	x, y := left+ml, top+mt
	if !hasL && (hasR || rtl) {
		x = pw - right - cw - mr
	}
	if !hasT && hasB {
		y = ph - bottom - ch - mb
	}
	px, py := bl+x, bt+y
	e.place(c, px, py)
	e.layWIndep, e.layHIndep = wIndep, hIndep
	if e.layClipped {
		e.layClip.X -= px
		e.layClip.Y -= py
		e.arrange(c, cw, ch)
		e.layClip.X += px
		e.layClip.Y += py
	} else {
		e.arrange(c, cw, ch)
	}
	e.layWIndep, e.layHIndep = prevWI, prevHI
	kn := &e.nodes[c]
	e.setTight(c, kn, &e.styles.meta[kn.rstyle&styleSlotMask], wIndep, hIndep)
	return px < 0 || py < 0 || px+cw > w || py+ch > h || kn.flags&(flagOverflows|flagPosed|flagMoving) != 0
}

// rowsOwner is a virtual layout that makes its children, as a list its
// rows, and tells them from children given it besides.
type rowsOwner interface {
	isRow(c nodeID) bool
	// empty reports whether it has no rows to show, and laidEmpty
	// whether it had none as its other children were last laid out.
	empty() bool
	laidEmpty() bool
	setLaidEmpty(bool)
}

// arrangeListExtras lays out the children list id was given besides its
// rows (Children), w by h being its size. Those out of the flow lie over
// the rows, as in any box. Those in the flow show only while the list
// has no rows, as its content, as a message that it is empty: with rows,
// they are hidden as a toolbar hides what does not fit (nodeExt.over).
func (e *engine) arrangeListExtras(id nodeID, w, h float32, rows rowsOwner) {
	empty := rows.empty()
	rows.setLaidEmpty(empty)
	s := e.style(id)
	shows := false
	for c := e.n(id).first; c != 0; c = e.n(c).next {
		shows = e.showListExtra(id, c, empty, rows) || shows
	}
	rtl := e.rtlAt(id)
	if empty && shows {
		l, t, r, b := s.edges()
		sx, sy := s.scrolls()
		e.flex(id, s, max(w-l-r, 0), max(h-t-b, 0), true, sx, sy, l, t)
	}
	e.arrangeOutOfFlow(id, s, w, h, rtl, rows)
}

// showListExtra shows c, a child of list id or inside a group of it, in
// the flow, while the list has no rows, and hides it while it has, and
// reports whether c shows in the flow.
func (e *engine) showListExtra(id, c nodeID, empty bool, rows rowsOwner) bool {
	n := e.n(c)
	if n.kind == kindGroup {
		shows := false
		for k := n.first; k != 0; k = e.n(k).next {
			shows = e.showListExtra(id, k, empty, rows) || shows
		}
		return shows
	}
	if rows.isRow(c) || n.flags&flagRemoved != 0 || e.style(c).outOfFlow() {
		return false
	}
	hidden := n.flags&flagHidden != 0
	switch {
	case empty && hidden && e.overHidden(c):
		n.flags &^= flagHidden
		e.ext[c].over = false
		e.mark(c, dirtyLayout|dirtyPaint|dirtyAccess)
		return true
	case empty:
		return !hidden
	case !hidden:
		n.flags |= flagHidden
		n.tight = false
		e.x(c).over = true
		if e.focused != 0 && e.within(e.focused, c) {
			e.setFocus(0, false)
		}
		e.mark(id, dirtyPaint|dirtyAccess)
	}
	return false
}

// spread returns where the first of n things goes in room free, and the
// room between them, as a places them.
func spread(a style.Alignment, free float32, n int) (start, between float32) {
	f := float32(n)
	switch a {
	case style.Center:
		return free / 2, 0
	case style.End:
		return free, 0
	case style.SpaceBetween:
		if n > 1 {
			return 0, free / (f - 1)
		}
	case style.SpaceAround:
		return free / f / 2, free / f
	case style.SpaceEvenly:
		return free / (f + 1), free / (f + 1)
	}
	return 0, 0
}

// autoShare returns how much of free, the room left beside an element
// placed between insets on both its sides, its start margin a takes, the
// other side's being b: all of it when only a is automatic, half when
// both are, none when a is not or no room is left.
func autoShare(a, b, free float32) float32 {
	if free <= 0 || !style.IsAutoMargin(a) {
		return 0
	}
	if style.IsAutoMargin(b) {
		return free / 2
	}
	return free
}

// noAuto returns a side of a margin, 0 for an automatic one.
func noAuto(v float32) float32 {
	if style.IsAutoMargin(v) {
		return 0
	}
	return v
}

// relative returns how far the insets of s move its element, in its
// parent's flow, from where the layout puts it, its siblings staying
// where they are, as CSS's relative positioning: Left over Right (Right
// over Left right to left), Top over Bottom, their percentages of the
// parent's content box iw×ih.
func (s *cstyle) relative(rtl bool, iw, ih float32) (dx, dy float32) {
	if s.Left == 0 && s.Right == 0 && s.Top == 0 && s.Bottom == 0 || s.Position > style.Relative {
		return 0, 0
	}
	left, hasL := s.Left.Resolve(iw)
	right, hasR := s.Right.Resolve(iw)
	switch {
	case hasR && (rtl || !hasL):
		dx = -right
	case hasL:
		dx = left
	}
	if top, ok := s.Top.Resolve(ih); ok {
		dy = top
	} else if bottom, ok := s.Bottom.Resolve(ih); ok {
		dy = -bottom
	}
	return dx, dy
}

// outOfFlow reports whether the style takes its element out of its
// parent's flow: Absolute, or attached.
func (s *cstyle) outOfFlow() bool { return s.Position == style.Absolute || s.Attach != 0 }

// relaid marks id, a row or a grid whose children measuring it laid out at
// sizes other than those it gives them, to lay out again, and the nodes
// around it up to the one arranging them, or the virtual container placing
// them, which arranges them after measuring them: it, though its size
// stays, gives its children theirs back. The nodes around the one
// arranging, laid out already, are left alone.
func (e *engine) relaid(id nodeID) {
	n := e.n(id)
	n.dirty |= dirtyLayout
	for p := n.parent; p != 0 && p != e.arranging; p = e.n(p).parent {
		pn := e.n(p)
		if pn.flags&flagVirtual != 0 {
			break
		}
		if pn.kind != kindGroup {
			if pn.dirtyKid == dirtyKidSome {
				e.dropDirtyKids(p)
			}
			pn.dirty |= dirtyLayout << 16
			pn.dirtyKid = dirtyKidMany
		}
	}
}

// baselineOf returns how far below the top of id, as laid out, its first
// baseline is, as CSS's: the one it declares (Element.Baseline), that of
// its first line of text, or of its first child in the flow (in a row, of
// the first aligned by its baseline), which a child without one takes
// from its bottom; false for an element with none of those.
func (e *engine) baselineOf(id nodeID) (float32, bool) {
	if x := e.ext[id]; x != nil && x.more.hasBaseline {
		return x.more.ownBaseline, true
	}
	n := e.n(id)
	s := e.style(id)
	if n.kind == kindText {
		l, t, r, _ := s.edges()
		tl := e.shape(id, max(n.w-l-r, 0))
		if tl == nil || len(tl.Lines) == 0 {
			return 0, false
		}
		return t + tl.Lines[0].Baseline, true
	}
	if x := e.ext[id]; x != nil {
		if b, ok := x.widget.(baseliner); ok {
			return b.firstBaseline()
		}
	}
	if e.measurer(id) != nil {
		return 0, false
	}
	var first nodeID
	row := s.Direction == style.Horizontal && !s.isGrid()
	for c := e.firstKid(id); c != 0; c = e.nextKid(c, id) {
		cs := e.style(c)
		if cs.outOfFlow() {
			continue
		}
		if first == 0 {
			first = c
		}
		if !row {
			break
		}
		if a := cs.AlignSelf; a == style.Baseline || a == 0 && s.Align == style.Baseline || e.ext[c] != nil && e.ext[c].baseline {
			first = c
			break
		}
	}
	if first == 0 {
		return 0, false
	}
	fn := e.n(first)
	b, ok := e.baselineOf(first)
	if !ok {
		b = fn.h
	}
	return fn.y + b, true
}

// baseliner is what draws its own text, as a text input does, and has
// the baseline of its first line, below its top.
type baseliner interface {
	firstBaseline() (float32, bool)
}

// childAligner moves its element's children once they are laid out,
// as a Form's row lines a label up with its control's first line.
type childAligner interface {
	alignChildren()
}

// sizing returns the size along its parent's direction that c shows as
// its Size transition moves it, which is the room it takes there, so that
// what is beside a panel sliding open moves with it. One that grows takes
// the room the layout gives it.
func (e *engine) sizing(c nodeID, cs *cstyle, row bool) (float32, bool) {
	if e.n(c).flags&flagMoving == 0 || cs.growIn(row) != 0 {
		return 0, false
	}
	m := e.ext[c].more.motion
	if m.tracks[propSize] == nil || m.match != nil {
		return 0, false
	}
	if tr := transitionOf(cs); tr == nil || tr.ScaleContent {
		return 0, false
	}
	if row {
		return m.w, true
	}
	return m.h, true
}

// collapsed returns the part of its room along its parent's direction
// that c takes, from 0 to 1, as it collapses (s.Collapse).
func (e *engine) collapsed(c nodeID) float32 {
	if e.n(c).flags&flagMoving != 0 {
		return e.ext[c].more.motion.collapse
	}
	if e.style(c).Collapse {
		return 0
	}
	return 1
}

// collapseBox notes the part of id that shows as it collapses: main
// along its parent's direction.
func (e *engine) collapseBox(id nodeID, row bool, main float32) {
	n := e.n(id)
	if n.flags&flagMoving == 0 {
		return
	}
	m := e.ext[id].more.motion
	m.cw, m.ch = n.w, main
	if row {
		m.cw, m.ch = main, n.h
	}
}

// visiblePart returns the part of id's box that shows, box where the layout
// put it, and whether it is not all of it: none of it with its back
// turned to the viewer (s.BackfaceHidden), or as it collapses
// (s.Collapse) the part that takes room, none of it at rest. Paint and
// hit testing share it.
func (e *engine) visiblePart(id nodeID, box Rect) (Rect, bool) {
	st := e.paintStyle(id)
	if backTurned(st) {
		return Rect{box.X, box.Y, 0, 0}, true
	}
	if e.n(id).flags&flagMoving != 0 {
		m := e.ext[id].more.motion
		if m.collapse >= 1 {
			return box, false
		}
		return Rect{box.X, box.Y, min(m.cw, box.W), min(m.ch, box.H)}, true
	}
	if st.Collapse {
		return Rect{box.X, box.Y, 0, 0}, true
	}
	return box, false
}

// backTurned reports whether st hides its back (s.BackfaceHidden) and
// its pose turns it to the viewer: its normal, turned by RotateX and
// RotateY, points away; or its Transforms turn it away, which the Pose
// may turn back.
func backTurned(st *cstyle) bool {
	p := &st.Pose
	if !st.BackfaceHidden || p.RotateX == 0 && p.RotateY == 0 && st.Transforms == nil {
		return false
	}
	_, cx := math.Sincos(float64(p.RotateX) * math.Pi / 180)
	_, cy := math.Sincos(float64(p.RotateY) * math.Pi / 180)
	return (cx*cy < -1e-9) != transformsFaceAway(st)
}

// place moves id to (x, y) in its flow parent, marking it to paint where
// it moved. Split so the unchanged fast path inlines.
func (e *engine) place(id nodeID, x, y float32) {
	n := &e.nodes[id]
	if n.x == x && n.y == y {
		return
	}
	e.placeSlow(id, x, y)
}

func (e *engine) placeSlow(id nodeID, x, y float32) {
	n := &e.nodes[id]
	ox, oy := n.x, n.y
	n.x, n.y = x, y
	e.moved++
	// Its parent paints again, and it where it moved to: anew, or what it
	// painted translated, when it moved by whole device pixels
	// (Painter.copyMoved).
	if n.parent != 0 {
		e.markPaintFast(n.parent)
	} else {
		e.markPaintFast(id)
	}
	// The groups between it and its flow parent stay at the origin.
	if n.laid && e.motion != nil && !e.resized {
		// A Position transition glides it from where it showed.
		e.motion.glide(e, id, ox-x, oy-y)
	}
}

// unscroll puts what id holds back at its start along the axes it scrolled
// as last laid out and does not anymore, as nothing could scroll it back.
func (e *engine) unscroll(id nodeID, x *nodeExt) {
	sc := x.scroll
	if sc == &emptyScroll {
		return
	}
	f := e.meta(id).flags
	sx, sy := f&lmScrollX != 0, f&lmScrollY != 0
	at := Point{sc.scrollX, sc.scrollY}
	if !sx && (sc.scrollsX || !sy) {
		sc.scrollX = 0
	}
	if !sy && (sc.scrollsY || !sx) {
		sc.scrollY = 0
	}
	if at != (Point{sc.scrollX, sc.scrollY}) {
		e.moved++
		e.mark(id, dirtyPaint)
	}
	sc.scrollsX, sc.scrollsY = sx, sy
	if !sx && !sy {
		sc.contentW, sc.contentH, sc.scrollRTL = 0, 0, false
	}
}

// clampScroll keeps the scroll offset of id within its content.
func (e *engine) clampScroll(id nodeID) {
	x := e.ext[id]
	if x == nil || x.scroll == &emptyScroll {
		return
	}
	sc := x.scroll
	n := e.n(id)
	sx := max(min(sc.scrollX, sc.contentW-n.w), 0)
	sy := max(min(sc.scrollY, sc.contentH-n.h), 0)
	if sc.followEnd {
		// It showed its end as last laid out: it shows it still, in this
		// frame, however much what it holds grew or it shrank.
		end := max(sc.contentH-n.h, 0)
		if sc.scrollY >= sc.endY-0.5 {
			sy = end
		}
		sc.endY = end
	}
	if sx != sc.scrollX || sy != sc.scrollY {
		sc.scrollX, sc.scrollY = sx, sy
		e.moved++
		// What it holds paints anew where it moved to (Painter.node sees
		// that they moved): nothing inside it needs marking.
		e.mark(id, dirtyPaint)
	}
}

// noteOverflow notes whether something inside id reaches out of its box
// (flagOverflows), for hit testing to skip what does not.
func (e *engine) noteOverflow(id nodeID) {
	n := e.n(id)
	over := false
	for c := e.firstKid(id); c != 0 && !over; c = e.nextKid(c, id) {
		cn := e.n(c)
		over = cn.x < 0 || cn.y < 0 || cn.x+cn.w > n.w || cn.y+cn.h > n.h ||
			cn.flags&(flagOverflows|flagPosed|flagMoving) != 0
	}
	if !over && n.kind == kindText && e.inline != nil && n.first != 0 {
		// Its runs, out of the flow, show their words where their poses
		// put them.
		over = e.inline.posed(id)
	}
	n = e.n(id)
	if over {
		n.flags |= flagOverflows
	} else {
		n.flags &^= flagOverflows
	}
}
