package ui

import (
	"github.com/egoist/mygo/internal/gridlayout"
	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
)

// The flex layout is CSS flexbox with box-sizing: border-box, as MyGo
// laid boxes out before 1.0: sizes are border boxes (padding and border
// included, margins not), and inf marks a size not known yet, such as the
// height of a column that grows with its content. An element's least
// width in a row is its content's min-content width (its widest word, or
// its Width when set), and its least height in a column is the height of
// its content, unless it scrolls, clips that way or grows.

// clampW and clampH bound a width or a height by the style's minimum and
// maximum against a containing block cb wide or high (inf when it is not
// known, where percentages do not apply), no smaller than the padding and
// border, as in CSS.
func clampW(s *cstyle, w, cb float32) float32 {
	l, _, r, _ := s.edges()
	return max(clampSize(w, s.MinWidth, s.MaxWidth, cb), l+r)
}

func clampH(s *cstyle, h, cb float32) float32 {
	_, t, _, b := s.edges()
	return max(clampSize(h, s.MinHeight, s.MaxHeight, cb), t+b)
}

// resolveWidthBound resolves a width length, including MinContent, MaxContent and Fit.
func (e *engine) resolveWidthBound(id nodeID, l style.Length, cb float32) (float32, bool) {
	if l == 0 {
		return 0, false
	}
	if v, ok := l.Resolve(cb); ok {
		return v, true
	}
	if !l.IsIntrinsic() {
		return 0, false
	}
	mx, mn := e.contentWidths(id)
	switch l {
	case style.MinContent:
		return mn, true
	case style.MaxContent:
		return mx, true
	case style.Fit:
		if cb >= inf {
			return mx, true
		}
		return min(mx, max(mn, cb)), true
	}
	return 0, false
}

// boundBase returns what the minimum or maximum l resolves against: cb,
// or vis, the size of the scrollport, where l is a percentage on an axis
// that scrolls. There a size in percent has no length, since what scrolls
// has no size, but a bound in percent is of what shows, as CSS's
// percentages of a scroll container's content box: an element of
// MinWidth(Fill) in a column that scrolls sideways is at least as wide as
// the column shows, and wider as its content needs, and one of
// MaxHeight(Fill) in a column that scrolls down is at most as high as
// the column shows.
func boundBase(l style.Length, cb, vis float32, scrolls bool) float32 {
	if scrolls {
		if _, ok := l.Percent(); ok {
			return vis
		}
	}
	return cb
}

// scrollClamp bounds v by the minimum mn and the maximum mx where they are
// percentages on an axis that scrolls: of vis, the size of the
// scrollport. The minimum wins over the maximum, as clampSize's.
func scrollClamp(v float32, mn, mx style.Length, vis float32) float32 {
	if _, ok := mx.Percent(); ok {
		if m, ok := mx.Resolve(vis); ok {
			v = min(v, m)
		}
	}
	if _, ok := mn.Percent(); ok {
		if m, ok := mn.Resolve(vis); ok {
			v = max(v, m)
		}
	}
	return v
}

// hasScrollBound reports whether an in-flow child of id has a minimum or
// a maximum in percent across its width (w) or its height, which
// scrollClamp resolves.
func (e *engine) hasScrollBound(id nodeID, w bool) bool {
	flag := lmHasMinMaxH
	if w {
		flag = lmHasMinMaxW
	}
	for c := e.firstKid(id); c != 0; c = e.nextKid(c, id) {
		cn := &e.nodes[c]
		if e.styles.meta[cn.rstyle&styleSlotMask].flags&(flag|lmOutOfFlow) != flag {
			continue
		}
		cs := &e.styles.list[cn.rstyle&styleSlotMask]
		mn, mx := cs.MinHeight, cs.MaxHeight
		if w {
			mn, mx = cs.MinWidth, cs.MaxWidth
		}
		if hasPercent(mn) || hasPercent(mx) {
			return true
		}
	}
	return false
}

func hasPercent(l style.Length) bool {
	_, ok := l.Percent()
	return ok
}

// clampWFor bounds w by s.MinWidth and s.MaxWidth, resolving intrinsic keywords.
func (e *engine) clampWFor(id nodeID, s *cstyle, w, cb float32) float32 {
	if !s.MinWidth.IsIntrinsic() && !s.MaxWidth.IsIntrinsic() {
		return clampW(s, w, cb)
	}
	if m, ok := e.resolveWidthBound(id, s.MaxWidth, cb); ok && w > m {
		w = m
	}
	if m, ok := e.resolveWidthBound(id, s.MinWidth, cb); ok && w < m {
		w = m
	}
	l, _, r, _ := s.edges()
	return max(w, l+r)
}

// resolveHeightBound resolves a height length, including MinContent, MaxContent and Fit.
func (e *engine) resolveHeightBound(id nodeID, s *cstyle, l style.Length, w, cb float32) (float32, bool) {
	if l == 0 {
		return 0, false
	}
	if v, ok := l.Resolve(cb); ok {
		return v, true
	}
	if !l.IsIntrinsic() {
		return 0, false
	}
	l0, t, r0, b := s.edges()
	return e.contentHeight(id, s, max(w-l0-r0, 0)) + t + b, true
}

// clampHFor bounds h by s.MinHeight and s.MaxHeight, resolving intrinsic keywords.
func (e *engine) clampHFor(id nodeID, s *cstyle, h, w, cb float32) float32 {
	if !s.MinHeight.IsIntrinsic() && !s.MaxHeight.IsIntrinsic() {
		return clampH(s, h, cb)
	}
	if m, ok := e.resolveHeightBound(id, s, s.MaxHeight, w, cb); ok && h > m {
		h = m
	}
	if m, ok := e.resolveHeightBound(id, s, s.MinHeight, w, cb); ok && h < m {
		h = m
	}
	_, t, _, b := s.edges()
	return max(h, t+b)
}

// basis returns the size the element starts from along its parent's
// direction before growing or shrinking: its Basis, or none (a percentage
// of 0) when it grows, as CSS's flex: 1.
func (s *cstyle) basis(row bool) style.Length {
	if s.Basis != 0 {
		return s.Basis
	}
	if s.growIn(row) > 0 {
		return style.Percent(0)
	}
	return 0
}

// shrinkFactor returns how much the element gives up of its size where
// its siblings do not fit, against theirs: its Shrink, 1 unless set, or 0
// with NoShrink.
func (s *cstyle) shrinkFactor() float32 {
	switch {
	case s.NoShrink:
		return 0
	case s.has(sa.UShrink):
		return max(s.Shrink, 0)
	}
	return 1
}

// measure returns the size id takes within maxW×maxH, which percentages
// are of too (inf for unbounded): as wide as its content, no narrower
// than its min-content width and no wider than maxW unless that is, and
// as high as its content is at that width.
func (e *engine) measure(id nodeID, maxW, maxH float32) (float32, float32) {
	w := e.fitWidth(id, maxW, maxW)
	return w, e.heightAt(id, w, maxH)
}

// measureWidth returns the width measure returns, without the height.
func (e *engine) measureWidth(id nodeID, maxW float32) float32 { return e.fitWidth(id, maxW, maxW) }

// textReady forgets the shaping of text id when its text changed.
func (e *engine) textReady(id nodeID) {
	if n := e.n(id); n.dirty&dirtyText != 0 {
		e.tcache[id].ok = false
		n.dirty &^= dirtyText
	}
}

// intrinsic returns id's max-content (most) or min-content width, its
// border box: its Width when set, else its content's, within its bounds.
func (e *engine) intrinsic(id nodeID, most bool) float32 {
	s := e.style(id)
	if v, ok := s.Width.Resolve(inf); ok {
		return e.clampWFor(id, s, v, inf)
	}
	mx, mn := e.contentWidths(id)
	switch s.Width {
	case style.MinContent:
		return e.clampWFor(id, s, mn, inf)
	case style.MaxContent:
		return e.clampWFor(id, s, mx, inf)
	}
	if most {
		return e.clampWFor(id, s, mx, inf)
	}
	return e.clampWFor(id, s, mn, inf)
}

// intrinsicPair returns both max-content and min-content widths of id in one
// lookup and contentWidths call.
func (e *engine) intrinsicPair(id nodeID) (most, least float32) {
	s := e.style(id)
	if v, ok := s.Width.Resolve(inf); ok {
		w := e.clampWFor(id, s, v, inf)
		return w, w
	}
	mx, mn := e.contentWidths(id)
	switch s.Width {
	case style.MinContent:
		w := e.clampWFor(id, s, mn, inf)
		return w, w
	case style.MaxContent:
		w := e.clampWFor(id, s, mx, inf)
		return w, w
	}
	return e.clampWFor(id, s, mx, inf), e.clampWFor(id, s, mn, inf)
}

// contentWidths returns the max-content and min-content widths of id's
// content with its padding and border, before its Width and its bounds:
// its flex base size in a row. They are measured once while id and what
// is inside it stay as they are.
func (e *engine) contentWidths(id nodeID) (most, least float32) {
	n := e.n(id)
	if n.ipass != 0 {
		return n.imax, n.imin
	}
	e.stats.Measured++
	most, least = e.measureWidths(id)
	n = e.n(id)
	n.imax, n.imin, n.ipass = most, least, e.pass
	return most, least
}

// measureWidths measures the widths contentWidths returns.
func (e *engine) measureWidths(id nodeID) (most, least float32) {
	n := &e.nodes[id]
	m := &e.styles.meta[n.rstyle&styleSlotMask]
	pad := m.padL + m.padR
	switch {
	case n.kind == kindText:
		e.textReady(id)
		most = e.shape(id, inf).Width
		least = e.textLeast(id, most)
		return most + pad, least + pad
	case n.flags&flagVirtual != 0:
		// It scrolls: its rows take no room of their own.
		w, _ := e.ext[id].scroll.virt.contentSize()
		return w + pad, pad
	}
	if n.first == 0 && m.flags&lmGrid == 0 && e.ext[id] == nil {
		return pad, pad
	}
	if e.ext[id] != nil {
		if meas := e.measurer(id); meas != nil {
			most, _ = meas.measureContent(inf, inf)
			if _, icon := meas.(*iconState); icon {
				// An icon keeps its size where room is short, as text does.
				least = most
			}
			return most + pad, least + pad
		}
	}
	sx, sy := m.flags&lmScrollX != 0, m.flags&lmScrollY != 0
	if m.flags&lmGrid != 0 && gridlayout.Layout != nil {
		most, _ = e.layoutGrid(id, inf, inf, false)
		if !sx && !sy {
			least, _ = e.layoutGrid(id, 0, inf, false)
		}
		return most + pad, least + pad
	}
	row := m.flags&lmRow != 0
	wrap := m.flags&lmWrap != 0
	gap := m.gapY
	if row {
		gap = m.gapX
	}
	count := 0
	hasMotion := e.motion != nil
	nodes := e.nodes
	metas := e.styles.meta
	ext := e.ext
	for c := n.first; c != 0; c = nodes[c].next {
		cn := &nodes[c]
		if cn.kind == kindGroup {
			return e.measureWidthsGrouped(id, pad, row, wrap, gap, sx, sy)
		}
		if skipInFlow(cn.flags) {
			continue
		}
		cm := &metas[cn.rstyle&styleSlotMask]
		if cm.flags&lmOutOfFlow != 0 {
			continue
		}
		var cmW, clW float32
		if cm.flags&(lmFixedW|lmHasMinMaxW|lmHasMargin|lmHasBasis|lmHasCollapse) == lmFixedW && !hasMotion {
			// Ultra-fast leaf/fixed-width child! (Grow's implicit basis is
			// Percent(0), which never resolves at inf.)
			cmW, clW = cm.w, cm.w
			if row {
				if count > 0 {
					most += gap
					if !wrap {
						least += gap
					}
				}
				most += cmW
				if wrap {
					least = max(least, clW)
				} else {
					least += clW
				}
			} else {
				most, least = max(most, cmW), max(least, clW)
			}
			count++
			continue
		}
		if cm.flags&(lmFixedW|lmIntrinsicW|lmHasMinMaxW|lmHasMargin|lmHasBasis|lmHasCollapse) == 0 && !hasMotion {
			// Fast path for non-fixed children without min/max/margin/basis/collapse.
			if cn.kind == kindBox && cn.first == 0 && cn.flags&flagVirtual == 0 && cm.flags&lmGrid == 0 && ext[c] == nil {
				cmW = cm.padL + cm.padR
				clW = cmW
			} else if cn.ipass != 0 {
				cmW, clW = cn.imax, cn.imin
			} else {
				cmW, clW = e.contentWidths(c)
			}
			if row {
				if count > 0 {
					most += gap
					if !wrap {
						least += gap
					}
				}
				most += cmW
				if wrap {
					least = max(least, clW)
				} else {
					least += clW
				}
			} else {
				most, least = max(most, cmW), max(least, clW)
			}
			count++
			continue
		}
		cs := &e.styles.list[cn.rstyle&styleSlotMask]
		cmW, clW = e.intrinsicPair(c)
		f := float32(1)
		if row {
			// An item that cannot grow takes no more than its flex base
			// size, and one that cannot shrink no less (CSS flexbox
			// §9.9.1), neither below its minimum.
			if cm.flags&(lmHasBasis|lmHasGrow) != 0 {
				if b, ok := cs.basis(true).Resolve(inf); ok {
					b = e.clampWFor(c, cs, b, inf)
					if cs.growIn(true) == 0 {
						am := e.autoMinWidth(c)
						cmW, clW = max(min(cmW, b), am), max(min(clW, b), am)
					}
					if cs.shrinkFactor() == 0 {
						cmW, clW = max(cmW, b), max(clW, b)
					}
				}
			}
			if hasMotion || cm.flags&lmHasCollapse != 0 {
				if f = e.collapsed(c); f == 1 {
					if shown, ok := e.sizing(c, cs, true); ok {
						// Resizing: it takes the room it shows.
						cmW, clW = shown, shown
					}
				}
			}
		}
		if cm.flags&lmHasMargin != 0 {
			mx := noAuto(cs.Margin.Left) + noAuto(cs.Margin.Right)
			cmW, clW = (cmW+mx)*f, (clW+mx)*f
		} else if f != 1 {
			cmW, clW = cmW*f, clW*f
		}
		if row {
			if count > 0 {
				most += gap * f
				if !wrap {
					least += gap * f
				}
			}
			most += cmW
			if wrap {
				least = max(least, clW)
			} else {
				least += clW
			}
		} else {
			most, least = max(most, cmW), max(least, clW)
		}
		count++
	}
	if sx || sy {
		least = 0
	}
	return most + pad, least + pad
}

// measureWidthsGrouped handles measureWidths when id contains kindGroup children.
func (e *engine) measureWidthsGrouped(id nodeID, pad float32, row, wrap bool, gap float32, sx, sy bool) (most, least float32) {
	count := 0
	hasMotion := e.motion != nil
	for c := e.firstKid(id); c != 0; c = e.nextKid(c, id) {
		cn := &e.nodes[c]
		cm := &e.styles.meta[cn.rstyle&styleSlotMask]
		if cm.flags&lmOutOfFlow != 0 {
			continue
		}
		cs := &e.styles.list[cn.rstyle&styleSlotMask]
		cmW, clW := e.intrinsicPair(c)
		f := float32(1)
		if row {
			if cm.flags&(lmHasBasis|lmHasGrow) != 0 {
				if b, ok := cs.basis(true).Resolve(inf); ok {
					b = e.clampWFor(c, cs, b, inf)
					if cs.growIn(true) == 0 {
						am := e.autoMinWidth(c)
						cmW, clW = max(min(cmW, b), am), max(min(clW, b), am)
					}
					if cs.shrinkFactor() == 0 {
						cmW, clW = max(cmW, b), max(clW, b)
					}
				}
			}
			if hasMotion || cm.flags&lmHasCollapse != 0 {
				if f = e.collapsed(c); f == 1 {
					if shown, ok := e.sizing(c, cs, true); ok {
						cmW, clW = shown, shown
					}
				}
			}
		}
		if cm.flags&lmHasMargin != 0 {
			mx := noAuto(cs.Margin.Left) + noAuto(cs.Margin.Right)
			cmW, clW = (cmW+mx)*f, (clW+mx)*f
		} else if f != 1 {
			cmW, clW = cmW*f, clW*f
		}
		if row {
			if count > 0 {
				most += gap * f
				if !wrap {
					least += gap * f
				}
			}
			most += cmW
			if wrap {
				least = max(least, clW)
			} else {
				least += clW
			}
		} else {
			most, least = max(most, cmW), max(least, clW)
		}
		count++
	}
	if sx || sy {
		least = 0
	}
	return most + pad, least + pad
}

// textLeast returns the min-content width of text id, most being its
// max-content one: its widest word, cut to MaxLines or not; all of it
// where it does not wrap; none where SingleLine cuts it.
func (e *engine) textLeast(id nodeID, most float32) float32 {
	ts := e.textStyleOf(id)
	switch {
	case ts.noWrap:
		return most
	case ts.single:
		return 0
	}
	return e.textWidest(id)
}

// clipsContent reports whether the element of style s scrolls, or clips what is
// inside it, along a row's direction (row) or a column's: its content
// then sets no least size of it.
func (e *engine) clipsContent(id nodeID, s *cstyle, row bool) bool {
	sx, sy := s.scrolls()
	// ClipX cuts what is inside sideways: a row's item of it shrinks
	// below its content's width, as before 1.0.
	return sx || sy || s.Overflow == style.Clip || row && s.Overflow == style.ClipX || e.n(id).flags&flagVirtual != 0
}

// autoMinWidth returns the least width of an item of a row whose width is
// not known: its MinWidth, or its content's min-content width unless it
// scrolls or clips, no wider than its Width.
func (e *engine) autoMinWidth(c nodeID) float32 {
	s := e.style(c)
	l, _, r, _ := s.edges()
	if v, ok := s.MinWidth.Resolve(inf); ok {
		return max(v, l+r)
	}
	if e.clipsContent(c, s, true) {
		return l + r
	}
	w := e.intrinsic(c, false)
	if v, ok := s.Width.Resolve(inf); ok {
		w = min(w, v)
	}
	return max(w, l+r)
}

// fitWidth returns the width of id sized by its content within avail
// DIPs, against a containing block cb wide.
func (e *engine) fitWidth(id nodeID, avail, cb float32) float32 {
	return e.fitWidthIn(id, avail, cb, inf)
}

// fitWidthIn returns the width of id within avail DIPs against a
// containing block cbW×cbH.
func (e *engine) fitWidthIn(id nodeID, avail, cbW, cbH float32) float32 {
	s := e.style(id)
	if v, ok := s.Width.Resolve(cbW); ok {
		return e.clampWFor(id, s, v, cbW)
	}
	if s.Width.IsIntrinsic() {
		mx, mn := e.contentWidths(id)
		switch s.Width {
		case style.MinContent:
			return e.clampWFor(id, s, mn, cbW)
		case style.MaxContent:
			return e.clampWFor(id, s, mx, cbW)
		case style.Fit:
			if avail >= inf {
				return e.clampWFor(id, s, mx, cbW)
			}
			return e.clampWFor(id, s, min(mx, max(mn, avail)), cbW)
		}
	}
	if ar := s.AspectRatio; ar > 0 {
		if h, ok := s.Height.Resolve(inf); ok {
			return e.clampWFor(id, s, h*ar, cbW)
		}
	}
	if m := e.measurer(id); m != nil {
		// It sizes its content within the room it has.
		l, _, r, _ := s.edges()
		iw := avail
		if iw < inf {
			iw = max(iw-l-r, 0)
		}
		if mx, ok := s.MaxWidth.Resolve(cbW); ok {
			iw = min(iw, max(mx-l-r, 0))
		}
		w, _ := m.measureContent(iw, inf)
		return e.clampWFor(id, s, w+l+r, cbW)
	}
	mx, mn := e.intrinsicPair(id)
	if avail >= inf {
		return e.clampWFor(id, s, mx, cbW)
	}
	return e.clampWFor(id, s, min(mx, max(mn, avail)), cbW)
}

// heightAt returns the height of id when it is w wide, against a
// containing block cb high.
func (e *engine) heightAt(id nodeID, w, cb float32) float32 {
	s := e.style(id)
	return e.clampHFor(id, s, e.naturalHeight(id, s, w, cb), w, cb)
}

// altHeight is a node's second cached width/height measurement (naturalHeight).
type altHeight struct {
	w, h float32
	pass uint32
}

// naturalHeight returns the height of id when it is w wide, before its
// minimum and maximum: its flex base size in a column. What it measures
// it keeps at two widths while id and what is inside it stay as they are,
// or at every width when the height does not depend on width (node.hConst).
func (e *engine) naturalHeight(id nodeID, s *cstyle, w, cb float32) float32 {
	h, _ := e.naturalHeightConst(id, s, e.meta(id), w, cb)
	return h
}

// contentHeight returns the height id's content takes in a content box cw
// wide.
func (e *engine) contentHeight(id nodeID, s *cstyle, cw float32) float32 {
	n := e.n(id)
	switch {
	case n.kind == kindText:
		e.textReady(id)
		return e.textHeight(id, max(cw, 1))
	case n.flags&flagVirtual != 0:
		// As high as its rows, known or estimated: it does not measure
		// them.
		_, h := e.ext[id].scroll.virt.contentSize()
		return h
	}
	if m := e.measurer(id); m != nil {
		_, h := m.measureContent(cw, inf)
		return h
	}
	if s.isGrid() && gridlayout.Layout != nil {
		_, h := e.layoutGrid(id, cw, inf, false)
		return h
	}
	sx, _ := s.scrolls()
	if s.Direction == style.Stacked {
		_, h, _, _ := e.layoutStack(id, s, cw, inf, false, sx, false, 0, 0)
		return h
	}
	// A container that scrolls in X lays its children out at any width,
	// so it is as high as they are there: measured at cw, children that
	// shrink would wrap their text and make it higher than what it holds
	// (#2933).
	_, h, _, _ := e.flex(id, s, cw, inf, false, sx, false, 0, 0)
	return h
}

// content returns the size of the children of id laid out in its content
// box of iw×ih, as the window sizes to its content (fit.go).
func (e *engine) content(id nodeID, s *cstyle, iw, ih float32, _ bool) (float32, float32) {
	if iw >= inf {
		l, _, r, _ := s.edges()
		mx, _ := e.contentWidths(id)
		return mx - l - r, 0
	}
	return iw, e.contentHeight(id, s, iw)
}

// kid is a child being laid out in a flex container: what the first walk
// over the children resolved of it, which the passes after it read.
type kid struct {
	id               nodeID
	base, hyp        float32
	minMain, maxMain float32
	main, cross      float32
	grow, shrink     float32 // what the line's flexible lengths grow and shrink it by
	ms, me, xs, xe   float32 // its margins along and across, at their starts and ends, automatic ones 0
	baseline         float32 // below its margin's top, aligned by its baseline
	f, full          float32 // the part of its room it takes collapsing, and its size then
	flags            uint16
	order            int16
	auto             uint8
	align            style.Alignment
}

// The flags of a kid.
const (
	kidCrossKnown uint16 = 1 << iota
	kidStretch
	kidFrozen
	kidByBase
	kidLaidOut
	kidUp
	kidDown
	// kidFixed is a kid whose room along the line its transition sets:
	// collapsing, or resizing.
	kidFixed
)

func (k *kid) has(f uint16) bool { return k.flags&f != 0 }

// The automatic margins of a kid.
const (
	autoMS uint8 = 1 << iota
	autoME
	autoCS
	autoCE
)

// flexLine is a line of the children of a flex container: those from a
// to b in the engine's stack, main long along it with their gaps, cross
// across it, at pos from the start of the first line; base is how far
// below its start the baselines of the children aligned by them are.
type flexLine struct {
	a, b        int
	main, cross float32
	pos, base   float32
}

// clearDirtyChain clears layout dirty bits on id and intermediate groups to c.
//
//go:noinline
func (e *engine) clearDirtyChain(id, c nodeID) {
	n := e.n(id)
	if n.dirtyKid == dirtyKidSome {
		e.dropDirtyKids(id)
	}
	n.dirty &^= dirtyLayout << 16
	n.dirtyKid = 0
	for p := e.n(c).parent; p != 0 && p != id; p = e.n(p).parent {
		pn := e.n(p)
		if pn.dirtyKid == dirtyKidSome {
			e.dropDirtyKids(p)
		}
		pn.dirty &^= dirtyLayout | dirtyLayout<<16
		pn.dirtyKid = 0
	}
}

// restoreDirtyChain restores layout dirty bits from c up to id.
//
//go:noinline
func (e *engine) restoreDirtyChain(id, c nodeID) {
	prev := c
	for p := e.n(c).parent; p != 0; p = e.n(p).parent {
		pn := e.n(p)
		pn.dirty |= dirtyLayout << 16
		if pn.dirtyKid == 0 {
			pn.dirtyKid = prev
		} else if pn.dirtyKid != prev {
			if pn.dirtyKid == dirtyKidSome {
				e.dropDirtyKids(p)
			}
			pn.dirtyKid = dirtyKidMany
		}
		if p == id {
			break
		}
		prev = p
	}
}

// tryArrangeSingleDirty checks if id only has a single dirty descendant
// whose box in id cannot change (a relayout boundary or an auto-height
// column child whose measured height is unchanged), avoiding a full flex
// pass over all of id's siblings.
func (e *engine) tryArrangeSingleDirty(id nodeID, w, h float32) bool {
	if e.insets.Bottom > 0 {
		return false
	}
	return e.tryFastArrange(id, w, h, false, 0)
}

//go:noinline
func resolves(l style.Length, base float32) bool {
	_, ok := l.Resolve(base)
	return ok
}

// tryFastArrange arranges id's single dirty descendant in place when its
// box in id cannot change. When needSameHeight is true, it succeeds only
// if id's own naturalHeight at w is also guaranteed unchanged (meaning
// id is a vertical non-wrapping container whose single dirty child did
// not change height), in which case it arranges the descendant right away.
func (e *engine) tryFastArrange(id nodeID, w, h float32, needSameHeight bool, depth int) bool {
	if depth > 12 {
		return false
	}
	n := e.n(id)
	if !n.laid || n.deferred || n.w != w || n.h != h || n.dirty&dirtyLayout != 0 || n.dirty&(dirtyLayout<<16) == 0 {
		return false
	}
	if n.kind != kindBox || n.flags&flagVirtual != 0 || n.dirtyKid == 0 || n.dirtyKid == dirtyKidMany {
		return false
	}
	if x := e.ext[id]; x != nil && (x.widget != nil || x.scroll.snap != nil) {
		return false
	}
	s := e.style(id)
	if s.isGrid() || s.Direction == style.Stacked || s.Align == style.Baseline || s.Wrap || s.WrapReverse {
		return false
	}
	row := s.Direction == style.Horizontal
	if needSameHeight && row {
		return false
	}
	if n.dirtyKid == dirtyKidSome {
		return e.tryArrangeMultiDirty(id, w, h, needSameHeight, depth)
	}
	c := n.dirtyKid
	for c != 0 && e.n(c).kind == kindGroup {
		gn := e.n(c)
		if gn.dirty&dirtyLayout != 0 || gn.flags&(flagHidden|flagExiting) != 0 || gn.dirtyKid == 0 || gn.dirtyKid == dirtyKidMany {
			return false
		}
		if gn.dirtyKid == dirtyKidSome {
			if gn.parent == id {
				return e.tryArrangeGroupMultiDirty(id, c, w, h, needSameHeight, depth)
			}
			return false
		}
		c = gn.dirtyKid
	}
	if c == 0 {
		return false
	}
	cn := e.n(c)
	// c's own layout bit says what is in it changed, as a text's words or
	// a box's children: what places c among its siblings did not, as a
	// change of its style has its parent lay out all its children (reslot).
	// In a row, such a child takes the width its content needs unless
	// its width is fixed, which it seldom is: the row lays out whole.
	if !cn.laid || !layoutDirty(cn) || row && cn.dirty&dirtyLayout != 0 || cn.flags&(flagHidden|flagExiting|flagMoving|flagEntering|flagCollapsing) != 0 {
		return false
	}
	cs := e.style(c)
	if cs.AlignSelf == style.Baseline || cs.Collapse {
		return false
	}
	arrangedChild := false
	chainCleared := false
	if cs.outOfFlow() {
		if cs.Attach != 0 {
			return false
		}
		bt, br, bb, bl := s.borders()
		pw, ph := max(w-bl-br, 0), max(h-bt-bb, 0)
		if !(resolves(cs.Width, pw) || resolves(cs.Left, pw) && resolves(cs.Right, pw)) ||
			!(resolves(cs.Height, ph) || resolves(cs.Top, ph) && resolves(cs.Bottom, ph)) {
			return false
		}
	} else {
		l, t, r, b := s.edges()
		iw, ih := max(w-l-r, 0), max(h-t-b, 0)
		sx, sy := s.scrolls()
		cw, ch := iw, ih
		if sx {
			cw = inf
		}
		if sy {
			ch = inf
		}
		al := cs.AlignSelf
		if al == 0 {
			al = s.Align
			if al == 0 {
				al = style.Stretch
			}
		}
		autoCross := false
		if m := &cs.Margin; m.IsSet() {
			if row {
				autoCross = style.IsAutoMargin(m.Top) || style.IsAutoMargin(m.Bottom)
			} else {
				autoCross = style.IsAutoMargin(m.Left) || style.IsAutoMargin(m.Right)
			}
		}
		stretch := al == style.Stretch && !autoCross && !e.isIcon(c)
		mainAvail, crossAvail := ch, cw
		mainLen, minMainLen, maxMainLen := cs.Height, cs.MinHeight, cs.MaxHeight
		crossLen, minCrossLen, maxCrossLen := cs.Width, cs.MinWidth, cs.MaxWidth
		if row {
			mainAvail, crossAvail = cw, ch
			mainLen, minMainLen, maxMainLen = cs.Width, cs.MinWidth, cs.MaxWidth
			crossLen, minCrossLen, maxCrossLen = cs.Height, cs.MinHeight, cs.MaxHeight
		}
		hasBasis := resolves(cs.basis(row), mainAvail)
		mainFixed := resolves(mainLen, mainAvail)
		mainPx := resolves(mainLen, inf)
		crossFixed := resolves(crossLen, crossAvail)
		crossBoundary := (crossFixed || (stretch && !crossLen.IsIntrinsic() && crossAvail < inf && (!row || cs.AspectRatio == 0))) &&
			!minCrossLen.IsIntrinsic() && !maxCrossLen.IsIntrinsic()
		if !crossBoundary {
			return false
		}
		mainBoundary := (hasBasis || mainFixed) && !maxMainLen.IsIntrinsic() &&
			(resolves(minMainLen, mainAvail) || mainPx || (!row && cs.growIn(false) != 0) || e.clipsContent(c, cs, row))
		if needSameHeight {
			// At ch = inf (naturalHeight), percentage heights/bases do not resolve,
			// so only a pixel Height makes c's naturalHeight independent of its subtree.
			mainBoundary = mainPx
		}
		if !mainBoundary {
			if row || sx || hasBasis || cs.AspectRatio != 0 {
				return false
			}
			// Clear id and its intermediate groups before arranging c so
			// any relayout/mark triggered inside c is preserved for the
			// next frame, just as arrange does before flex.
			e.clearDirtyChain(id, c)
			chainCleared = true
			outer := e.arranging
			e.arranging = id
			if e.tryFastArrange(c, cn.w, cn.h, true, depth+1) {
				e.arranging = outer
				arrangedChild = true
			} else {
				cn = e.n(c)
				var sameH bool
				if !mainFixed && cn.hpass != 0 && cn.hpass != e.pass && cn.hw == cn.w {
					oldH := cn.hh
					sameH = e.naturalHeight(c, cs, cn.w, ch) == oldH
				} else if cm := e.meta(c); ch >= inf && cm.flags&(lmFixedH|lmPctH|lmHasMinMaxH|lmHasBasis|lmHasAspect|lmHasGrow|lmYieldGrow) == 0 {
					// Down a column that scrolls, nothing grows or shrinks:
					// c is as high as its content, as it was when laid out
					// (streamColumn), whose height marking it forgot.
					sameH = max(e.naturalHeight(c, cs, cn.w, ch), cm.padT+cm.padB) == cn.h
				}
				e.arranging = outer
				if !sameH {
					e.restoreDirtyChain(id, c)
					return false
				}
			}
		}
	}
	if !chainCleared {
		e.clearDirtyChain(id, c)
	}
	n = e.n(id)
	if n.ipass != e.pass {
		n.ipass = 0
	}
	if e.altHeight != nil {
		if ah, ok := e.altHeight[id]; ok && ah.pass != e.pass {
			delete(e.altHeight, id)
		}
	}
	if !needSameHeight || n.hw != w {
		if n.hpass != e.pass {
			n.hpass = 0
		}
	}
	if cn = e.n(c); !arrangedChild && !cn.deferred {
		// A box out of the view of the scroll view around it stays
		// deferred, and one out of the view of id, which scrolls, is
		// deferred as id's layout would (arrangeClipped): what is in it
		// lays out as it shows (realize).
		outer := e.arranging
		wasClip, wasClipped := e.layClip, e.layClipped
		prevWI, prevHI := e.layWIndep, e.layHIndep
		e.arranging = id
		e.layWIndep, e.layHIndep = cn.tight, cn.tight
		if sx, sy := s.scrolls(); (sx || sy) && n.flags&(flagPosed|flagMoving) == 0 {
			// Its own view, as laid out (arrange), not cut by those
			// around it: what shows of c arranges, and maybe more.
			vc := s.clipTo(Rect{0, 0, w, h})
			if x := e.ext[id]; x != nil {
				vc.X += x.scroll.scrollX
				vc.Y += x.scroll.scrollY
			}
			e.layClip, e.layClipped = vc, true
			e.arrangeClipped(c, cn.x, cn.y, cn.w, cn.h)
		} else {
			e.layClipped = false
			e.arrange(c, cn.w, cn.h)
		}
		e.layWIndep, e.layHIndep = prevWI, prevHI
		e.layClip, e.layClipped = wasClip, wasClipped
		e.arranging = outer
	}
	if e.n(c).flags&flagOverflows != 0 {
		e.n(id).flags |= flagOverflows
		e.invalidateFlow(id)
	}
	return true
}

// trimKidsBuf releases an oversized flex scratch buffer once a window has
// settled for a couple of frames without laying out a large flex container.
func (e *engine) trimKidsBuf() {
	if cap(e.kidsBuf) <= 64 {
		e.kidsIdle = 0
		return
	}
	e.kidsIdle++
	if e.kidsIdle >= 2 {
		e.kidsBuf = nil
		e.kidsIdle = 0
	}
}

// flex lays the children of id out in its content box cw×ch (inf when not
// known, or where it scrolls) and returns the size they take, the width
// they mirror across right to left, and whether id has any out-of-flow
// children. With commit it gives them their boxes, from (l, t) in id, and
// lays them out in turn; sx and sy say that id scrolls sideways or down in
// a content box of the size id has.
func (e *engine) flex(id nodeID, s *cstyle, cw, ch float32, commit, sx, sy bool, l, t float32) (usedW, usedH, spanX float32, hasOutOfFlow bool) {
	row := s.Direction == style.Horizontal
	visW, visH := cw, ch
	if commit {
		n := e.n(id)
		pl, pt, pr, pb := s.edges()
		visW, visH = max(n.w-pl-pr, 0), max(n.h-pt-pb, 0)
	}
	if sx {
		cw = inf
	}
	if sy {
		ch = inf
	}
	mainSize, crossSize := ch, cw
	if row {
		mainSize, crossSize = cw, ch
	}
	gap, crossGap := s.flexGaps(row)
	align := s.Align
	if align == 0 {
		align = style.Stretch
	}
	rtl := commit && e.rtlAt(id)
	sWrap := s.Wrap || s.WrapReverse
	wrap := sWrap && mainSize < inf
	baselines := align == style.Baseline
	start, lstart := len(e.kidsBuf), len(e.linesBuf)
	defer func() { e.kidsBuf, e.linesBuf = e.kidsBuf[:start], e.linesBuf[:lstart] }()

	// The items, and the lines they break into as they come.
	cur := flexLine{a: start}
	hasOrder := false
	var c nodeID
	if commit {
		c = e.firstKidCommit(id)
	} else {
		c = e.firstKid(id)
	}
	for c != 0 {
		nextC := nodeID(0)
		if commit {
			nextC = e.nextKidCommit(c, id)
		} else {
			nextC = e.nextKid(c, id)
		}
		cs := e.style(c)
		if cs.outOfFlow() {
			hasOutOfFlow = true
			c = nextC
			continue
		}
		k := kid{id: c, f: 1, order: cs.Order}
		if cs.Order != 0 {
			hasOrder = true
		}
		m := &cs.Margin
		if m.IsSet() {
			ms, me, xs, xe := m.Left, m.Right, m.Top, m.Bottom
			if !row {
				ms, me, xs, xe = m.Top, m.Bottom, m.Left, m.Right
			}
			side := func(v float32, bit uint8) float32 {
				if style.IsAutoMargin(v) {
					k.auto |= bit
					return 0
				}
				return v
			}
			k.ms, k.me, k.xs, k.xe = side(ms, autoMS), side(me, autoME), side(xs, autoCS), side(xe, autoCE)
		}
		autoCross := k.auto&(autoCS|autoCE) != 0
		k.align = cs.AlignSelf
		if k.align == 0 {
			k.align = align
		}
		stretch := k.align == style.Stretch && !autoCross && !e.isIcon(c)
		grow := cs.growIn(row)
		k.grow = max(grow, 0)
		marginCr := k.xs + k.xe
		var own float32
		var owns bool
		if row {
			own, owns = cs.Width.Resolve(cw)
			// Across the row it is as high as it says, or as the row
			// where it stretches to its one line; the others are as high
			// as their width, known once the line's flexible lengths are,
			// makes them.
			v, ok := cs.Height.Resolve(ch)
			if stretch && !ok && !cs.Height.IsIntrinsic() && cs.AspectRatio == 0 {
				k.flags |= kidStretch
			}
			if ok {
				k.cross = clampH(cs, v, ch)
				k.flags |= kidCrossKnown
			} else if k.has(kidStretch) && ch < inf && !sWrap {
				k.cross = clampH(cs, ch-marginCr, ch)
				k.flags |= kidCrossKnown
			}
		} else {
			own, owns = cs.Height.Resolve(ch)
			// Across the column it is as wide as it says, as the column
			// where it stretches to it, or as its content. In a column
			// that wraps it fits its content, and stretches only to its
			// line.
			v, ok := cs.Width.Resolve(cw)
			if stretch && !ok && !cs.Width.IsIntrinsic() {
				k.flags |= kidStretch
			}
			switch {
			case ok:
				k.cross = e.clampWFor(c, cs, v, cw)
			case k.has(kidStretch) && cw < inf && !sWrap:
				k.cross = e.clampWFor(c, cs, cw-marginCr, cw)
			default:
				k.cross = e.fitWidthIn(c, cw-marginCr, cw, ch)
			}
			if sx {
				k.cross = scrollClamp(k.cross, cs.MinWidth, cs.MaxWidth, visW)
			}
			k.flags |= kidCrossKnown
		}
		// The flex base size.
		var hasBasis bool
		bLen := cs.basis(row)
		if v, ok := bLen.Resolve(mainSize); ok {
			k.base = v
			hasBasis = true
		} else if bLen.IsIntrinsic() {
			if row {
				k.base, _ = e.resolveWidthBound(c, bLen, cw)
			} else {
				k.base = e.naturalHeight(c, cs, k.cross, ch)
			}
			hasBasis = true
		} else if owns {
			k.base = own
		} else if row {
			if cs.Width.IsIntrinsic() {
				k.base, _ = e.resolveWidthBound(c, cs.Width, cw)
			} else {
				k.base, _ = e.contentWidths(c)
			}
		} else {
			k.base = e.naturalHeight(c, cs, k.cross, ch)
		}
		// The automatic minimum is the content's, unless it scrolls or
		// clips that way. Measuring the content cannot see the main size
		// this container has, so a maximum that is a percentage of it does
		// not bind there: clamp the minimum by the maximum here. A minimum
		// the element asked for itself still wins over the maximum.
		k.minMain, k.maxMain = 0, inf
		if row {
			if v, ok := e.resolveWidthBound(c, cs.MaxWidth, boundBase(cs.MaxWidth, cw, visW, sx)); ok {
				k.maxMain = v
			}
			if v, ok := e.resolveWidthBound(c, cs.MinWidth, boundBase(cs.MinWidth, cw, visW, sx)); ok {
				k.minMain = v
			} else if !e.clipsContent(c, cs, true) {
				k.minMain = min(e.intrinsic(c, false), k.maxMain)
				if owns {
					k.minMain = min(k.minMain, own)
				}
			}
		} else {
			if v, ok := e.resolveHeightBound(c, cs, cs.MaxHeight, k.cross, boundBase(cs.MaxHeight, ch, visH, sy)); ok {
				k.maxMain = v
			}
			if v, ok := e.resolveHeightBound(c, cs, cs.MinHeight, k.cross, boundBase(cs.MinHeight, ch, visH, sy)); ok {
				k.minMain = v
			} else if !e.clipsContent(c, cs, false) && grow == 0 {
				var mh float32
				if !hasBasis && (!owns || ch >= inf) {
					mh = clampH(cs, k.base, inf)
				} else {
					mh = e.heightAt(c, k.cross, inf)
				}
				k.minMain = min(mh, k.maxMain)
				if owns {
					k.minMain = min(k.minMain, own)
				}
			}
		}
		pad := cs.padAlong(row)
		// No size along it goes below the padding and border, as in CSS.
		k.base = max(k.base, pad)
		k.minMain, k.maxMain = max(k.minMain, pad), max(k.maxMain, pad)
		k.hyp = max(k.minMain, min(k.base, k.maxMain))
		// What it shrinks by is what it has of its own, less its padding
		// and border (CSS flexbox §9.7).
		k.shrink = cs.shrinkFactor() * max(k.base-pad, 0)
		if f := e.collapsed(c); f < 1 {
			// Collapsing: laid out at its size, taking part of its room.
			k.f, k.full = f, k.hyp
			k.base, k.hyp = k.hyp*f, k.hyp*f
			k.ms, k.me = k.ms*f, k.me*f
			k.flags |= kidFixed
		} else if shown, ok := e.sizing(c, cs, row); ok {
			// Resizing: laid out at its size, taking the room it shows.
			k.full, k.base, k.hyp = k.hyp, shown, shown
			k.flags |= kidFixed
		}
		baselines = baselines || cs.AlignSelf == style.Baseline
		n := len(e.kidsBuf)
		outer := k.hyp + k.ms + k.me
		if wrap && n > cur.a && cur.main+gap*k.f+outer > mainSize {
			cur.b = n
			e.linesBuf = append(e.linesBuf, cur)
			cur = flexLine{a: n}
		}
		if n > cur.a {
			cur.main += gap * k.f
		}
		cur.main += outer
		if len(e.kidsBuf) == cap(e.kidsBuf) {
			grown := make([]kid, len(e.kidsBuf), max(cap(e.kidsBuf)*2, 16))
			copy(grown, e.kidsBuf)
			e.kidsBuf = grown
		}
		e.kidsBuf = append(e.kidsBuf, k)
		c = nextC
	}
	inFlow := len(e.kidsBuf) - start
	if len(e.kidsBuf) > 64 {
		e.kidsIdle = 0
	}
	if len(e.kidsBuf) > start {
		cur.b = len(e.kidsBuf)
		e.linesBuf = append(e.linesBuf, cur)
	}
	if hasOrder && inFlow > 1 {
		// Stable insertion sort by CSS order, then rebuild line breaks.
		kids := e.kidsBuf[start:]
		for i := 1; i < len(kids); i++ {
			kv := kids[i]
			j := i
			for ; j > 0 && kids[j-1].order > kv.order; j-- {
				kids[j] = kids[j-1]
			}
			kids[j] = kv
		}
		e.linesBuf = e.linesBuf[:lstart]
		cur = flexLine{a: start}
		for i := range kids {
			idx := start + i
			k := &kids[i]
			outer := k.hyp + k.ms + k.me
			if wrap && idx > cur.a && cur.main+gap*k.f+outer > mainSize {
				cur.b = idx
				e.linesBuf = append(e.linesBuf, cur)
				cur = flexLine{a: idx}
			}
			if idx > cur.a {
				cur.main += gap * k.f
			}
			cur.main += outer
		}
		cur.b = len(e.kidsBuf)
		e.linesBuf = append(e.linesBuf, cur)
	}
	nlines := len(e.linesBuf) - lstart

	// The flexible lengths of each line.
	for li := lstart; li < lstart+nlines; li++ {
		ln := &e.linesBuf[li]
		kids := e.kidsBuf[ln.a:ln.b]
		if mainSize >= inf {
			// The line takes the size each item has of its own: there is
			// no size to resolve the flexible lengths against.
			for i := range kids {
				kids[i].main = kids[i].hyp
			}
			continue
		}
		var gaps float32
		for i := 1; i < len(kids); i++ {
			gaps += gap * kids[i].f
		}
		growing := ln.main-gaps < mainSize-gaps
		// Fast skip: if growing and no kid grows, or shrinking and no kid
		// shrinks, every kid stays at hyp (saves float64 loops on wrap lines).
		canFlex := false
		if growing {
			for i := range kids {
				if kids[i].grow > 0 && !kids[i].has(kidFixed) && kids[i].base <= kids[i].hyp {
					canFlex = true
					break
				}
			}
		} else {
			for i := range kids {
				if kids[i].shrink > 0 && !kids[i].has(kidFixed) && kids[i].base >= kids[i].hyp {
					canFlex = true
					break
				}
			}
		}
		if !canFlex {
			for i := range kids {
				kids[i].main = kids[i].hyp
			}
			continue
		}
		ln.main = resolveFlexible(kids, mainSize-gaps, growing, gaps)
	}

	// Across: natural sizes first, then stretched ones fill the line.
	for li := lstart; li < lstart+nlines; li++ {
		a, b := e.linesBuf[li].a, e.linesBuf[li].b
		var lineCross float32
		for i := a; i < b; i++ {
			k := &e.kidsBuf[i]
			if !k.has(kidCrossKnown) {
				size := k.main
				if k.has(kidFixed) {
					size = k.full
				}
				cross := e.heightAt(k.id, size, ch)
				k = &e.kidsBuf[i] // measuring may have moved the stack
				k.cross = cross
			}
			if row && sy {
				ks := e.style(k.id)
				k.cross = scrollClamp(k.cross, ks.MinHeight, ks.MaxHeight, visH)
			}
			lineCross = max(lineCross, k.cross+k.xs+k.xe)
		}
		// The items aligned by their baselines line them up: the line is
		// as high as the highest baseline above and the deepest descent
		// below. Across a column, their left edges are their baselines,
		// as in Chrome, even laid out right to left.
		ascent, descent := float32(-1), float32(-1)
		found := false
		for i := a; i < b && baselines; i++ {
			k := &e.kidsBuf[i]
			if k.align != style.Baseline || k.auto&(autoCS|autoCE) != 0 || s.WrapReverse {
				continue
			}
			switch {
			case row:
				c, main, cross := k.id, k.main, k.cross
				if cn := e.n(c); !commit && cn.laid && (cn.w != main || cn.h != cross) {
					// At another size than its row gives it: the row lays
					// out again to give it back.
					e.relaid(id)
				}
				e.arrange(c, main, cross)
				bl, ok := e.baselineOf(c)
				if !ok {
					bl = cross
				}
				k = &e.kidsBuf[i]
				k.flags |= kidLaidOut
				k.baseline = k.xs + bl
			case rtl:
				k.baseline = k.xe + k.cross
			default:
				k.baseline = k.xs
			}
			k.flags |= kidByBase
			if !found {
				ascent, descent, found = k.baseline, k.cross+k.xs+k.xe-k.baseline, true
			} else {
				ascent, descent = max(ascent, k.baseline), max(descent, k.cross+k.xs+k.xe-k.baseline)
			}
		}
		ln := &e.linesBuf[li]
		ln.cross = lineCross
		if found {
			ln.base = ascent
			ln.cross = max(ln.cross, ascent+descent)
		}
	}
	lines := e.linesBuf[lstart : lstart+nlines]
	if len(lines) == 1 && crossSize < inf && !sWrap {
		lines[0].cross = crossSize
	}
	// The lines across the container, as AlignContent places them.
	var linesCross float32
	for li, ln := range lines {
		if li > 0 {
			linesCross += crossGap
		}
		linesCross += ln.cross
	}
	var crossStart, crossBetween float32
	if ac := s.AlignContent; ac != 0 && crossSize < inf && len(lines) > 0 && (sWrap || len(lines) > 1) {
		free := crossSize - linesCross
		if ac == style.Stretch {
			if free > 0 {
				for li := range lines {
					lines[li].cross += free / float32(len(lines))
				}
				linesCross = crossSize
			}
		} else {
			crossStart, crossBetween = spread(ac, max(free, 0), len(lines))
			if free < 0 && (ac == style.Center || ac == style.End) {
				crossStart, _ = spread(ac, free, len(lines))
			}
		}
	}
	for _, ln := range lines {
		for i := ln.a; i < ln.b; i++ {
			k := &e.kidsBuf[i]
			if !k.has(kidStretch) {
				continue
			}
			cs := e.style(k.id)
			if row {
				k.cross = clampH(cs, ln.cross-k.xs-k.xe, ch)
			} else {
				k.cross = clampW(cs, ln.cross-k.xs-k.xe, cw)
			}
		}
	}

	// The size the lines take.
	var usedMain float32
	for _, ln := range lines {
		usedMain = max(usedMain, ln.main)
	}
	if row {
		usedW, usedH = usedMain, linesCross
	} else {
		usedW, usedH = linesCross, usedMain
	}
	if !commit {
		return usedW, usedH, 0, hasOutOfFlow
	}

	// Place the items, along the main axis from its start (the right of a
	// reversed row, the bottom of a reversed column), and the lines across
	// it from theirs (the bottom of a row wrapping in reverse). Right to
	// left, a row starts at the right, as does a column across it. Where
	// it scrolls, they mirror across what scrolls.
	flipMain := s.Reverse != (row && rtl)
	flipCross := s.WrapReverse != (!row && rtl)
	contentMain, contentCross := mainSize, crossSize
	visMain, visCross := visH, visW
	if row {
		visMain, visCross = visW, visH
	}
	if contentMain >= inf {
		contentMain = usedMain
		if row && sx || !row && sy {
			contentMain = max(usedMain, visMain)
		}
	}
	if contentCross >= inf {
		contentCross = linesCross
		if row && sy || !row && sx {
			contentCross = max(linesCross, visCross)
		}
	}
	spanX = contentCross
	if row {
		spanX = contentMain
	}
	autoStart, autoEnd := autoMS, autoME
	if flipMain {
		autoStart, autoEnd = autoEnd, autoStart
	}
	autoStartC, autoEndC := autoCS, autoCE
	if flipCross {
		autoStartC, autoEndC = autoEndC, autoStartC
	}
	iw, ih := visW, visH
	nw, nh := e.nodes[id].w, e.nodes[id].h
	parentPaintDirty := false
	crossPos := crossStart
	for li := range lines {
		ln := e.linesBuf[lstart+li]
		free := max(contentMain-ln.main, 0)
		// Automatic margins take the free space first.
		autos := 0
		for i := ln.a; i < ln.b; i++ {
			a := e.kidsBuf[i].auto
			autos += int(a&autoMS) + int(a&autoME>>1)
		}
		pos, between := spread(s.Justify, free, ln.b-ln.a)
		auto := float32(0)
		if autos > 0 {
			pos, between, auto = 0, 0, free/float32(autos)
		}
		for i := ln.a; i < ln.b; i++ {
			k := e.kidsBuf[i]
			if i > ln.a {
				pos += (gap + between) * k.f
			}
			startM, endM := k.ms, k.me
			if flipMain {
				startM, endM = endM, startM
			}
			if k.auto&autoStart != 0 {
				startM = auto
			}
			if k.auto&autoEnd != 0 {
				endM = auto
			}
			// Collapsing, it keeps the size it had; resizing, it has the
			// size it goes to, which the transition reads.
			size := k.main
			switch {
			case k.f < 1:
				size = max(k.full, k.main)
			case k.has(kidFixed):
				size = k.full
			}
			mainOff := pos + startM
			if flipMain {
				mainOff = contentMain - mainOff - size
			}
			var crossOff float32
			room := ln.cross - k.cross - k.xs - k.xe
			switch autoS, autoE := k.auto&autoStartC != 0, k.auto&autoEndC != 0; {
			case autoS && autoE:
				crossOff = max(room, 0) / 2
			case autoS:
				crossOff = max(room, 0)
			case autoE:
			case k.has(kidByBase):
				crossOff = ln.base - k.baseline
			case k.align == style.Center:
				crossOff = room / 2
			case k.align == style.End:
				crossOff = room
			}
			xStart := k.xs
			if flipCross {
				xStart = k.xe
			}
			crossOff += crossPos + xStart
			if flipCross {
				crossOff = contentCross - crossOff - k.cross
			}
			var x, y, w, h float32
			if row {
				x, y, w, h = l+mainOff, t+crossOff, size, k.cross
			} else {
				x, y, w, h = l+crossOff, t+mainOff, k.cross, size
			}
			var dx, dy float32
			if e.meta(k.id).flags&lmRelative != 0 {
				dx, dy = e.style(k.id).relative(rtl, iw, ih)
			}
			px, py := x+dx, y+dy
			if !k.has(kidLaidOut) && k.f == 1 {
				if handled, chg, _ := e.placeArrangeLeaf(k.id, px, py, w, h, nw, nh, false); handled {
					if chg {
						parentPaintDirty = true
					}
					pos += startM + k.main + endM
					continue
				}
			}
			e.place(k.id, px, py)
			if !k.has(kidLaidOut) || e.n(k.id).w != w || e.n(k.id).h != h {
				if e.layClipped {
					const deferMargin = 128
					off := px+w <= e.layClip.X-deferMargin || px >= e.layClip.X+e.layClip.W+deferMargin ||
						py+h <= e.layClip.Y-deferMargin || py >= e.layClip.Y+e.layClip.H+deferMargin
					if off && e.canDefer(k.id) {
						kn := e.n(k.id)
						if !kn.laid || kn.w != w || kn.h != h || layoutDirty(kn) {
							resized := kn.laid && (kn.w != w || kn.h != h)
							kn.w, kn.h, kn.laid, kn.deferred = w, h, true, true
							kn.tight = false
							if resized {
								e.moved++
								kn.painted = false
								e.mark(k.id, dirtyPaint)
							}
						}
					} else {
						e.layClip.X -= px
						e.layClip.Y -= py
						e.arrange(k.id, w, h)
						e.layClip.X += px
						e.layClip.Y += py
					}
				} else {
					e.arrange(k.id, w, h)
				}
			}
			e.nodes[k.id].tight = false
			if k.f < 1 {
				e.collapseBox(k.id, row, k.main)
			}
			pos += startM + k.main + endM
		}
		crossPos += ln.cross + crossGap + crossBetween
	}
	if parentPaintDirty {
		e.markPaintFast(id)
	}
	eligible := inFlow >= flowIndexMin && !sWrap && !s.Reverse && !rtl && !hasOrder && (!e.zUsed || !e.zOrdered(id))
	if eligible || e.hasFlow {
		e.updateFlowIndex(id, row, eligible)
	}
	return usedW, usedH, spanX, hasOutOfFlow
}

// resolveFlexible grows or shrinks the kids of a line to fill space,
// honoring their minimum and maximum sizes (CSS flexbox §9.7), and returns
// the size the line takes along its main axis, gaps included.
func resolveFlexible(kids []kid, space float32, growing bool, gaps float32) float32 {
	main := gaps
	// The space left is counted in float64: a list a billion DIPs high
	// shrunk to a window loses its last rows in float32's steps of 64.
	free, sum := float64(space), float64(0)
	for i := range kids {
		k := &kids[i]
		k.flags &^= kidFrozen
		k.main = k.hyp
		main += k.main + k.ms + k.me
		factor := k.grow
		if !growing {
			factor = k.shrink
		}
		if factor == 0 || k.has(kidFixed) || (growing && k.base > k.hyp) || (!growing && k.base < k.hyp) {
			k.flags |= kidFrozen
			free -= float64(k.main) + float64(k.ms) + float64(k.me)
			continue
		}
		free -= float64(k.base) + float64(k.ms) + float64(k.me)
		sum += float64(factor)
	}
	for range kids {
		if sum == 0 {
			break
		}
		main = gaps
		var violation float32
		for i := range kids {
			k := &kids[i]
			if k.has(kidFrozen) {
				main += k.main + k.ms + k.me
				continue
			}
			if growing {
				k.main = float32(float64(k.base) + free*float64(k.grow)/sum)
			} else {
				k.main = float32(float64(k.base) + free*float64(k.shrink)/sum)
			}
			clamped := max(k.minMain, min(k.main, k.maxMain))
			k.flags &^= kidUp | kidDown
			if clamped > k.main {
				k.flags |= kidUp
				violation += clamped - k.main
			} else if clamped < k.main {
				k.flags |= kidDown
				violation += clamped - k.main
			}
			k.main = clamped
			main += k.main + k.ms + k.me
		}
		if violation == 0 {
			break
		}
		// Freeze the kids clamped the way the total moved.
		for i := range kids {
			k := &kids[i]
			if !k.has(kidFrozen) && (violation > 0 && k.has(kidUp) || violation < 0 && k.has(kidDown)) {
				k.flags |= kidFrozen
			}
		}
		free, sum = float64(space), 0
		for i := range kids {
			k := &kids[i]
			if k.has(kidFrozen) {
				free -= float64(k.main) + float64(k.ms) + float64(k.me)
			} else {
				free -= float64(k.base) + float64(k.ms) + float64(k.me)
				if growing {
					sum += float64(k.grow)
				} else {
					sum += float64(k.shrink)
				}
			}
		}
	}
	return main
}

// canDefer reports whether id can defer arranging its children while it
// lies outside an enclosing scroll container's clip.
func (e *engine) canDefer(id nodeID) bool {
	n := &e.nodes[id]
	if n.kind != kindBox || n.first == 0 || n.flags&(flagVirtual|flagMoving|flagEntering|flagExiting|flagPosed|flagCollapsing) != 0 {
		return false
	}
	if x := e.ext[id]; x != nil && (x.widget != nil || x.scroll.snap != nil) {
		return false
	}
	cm := &e.styles.meta[n.rstyle&styleSlotMask]
	if cm.flags&(lmGrid|lmScrollX|lmScrollY) != 0 {
		return false
	}
	if cm.extra&lmeStickyOrZ != 0 && e.isSticky(id) {
		return false
	}
	return true
}

// realize arranges a deferred node's children now at its finalized box.
func (e *engine) realize(id nodeID) {
	n := e.n(id)
	if !n.deferred {
		return
	}
	hpass, ipass, hConst := n.hpass, n.ipass, n.hConst
	ah, hasAlt := e.altHeight[id]
	n.deferred = false
	n.dirty |= dirtyLayout
	wasClip := e.layClipped
	wasPainting := e.painting
	e.layClipped = false
	e.painting = false
	e.arrange(id, n.w, n.h)
	e.painting = wasPainting
	e.layClipped = wasClip
	n = e.n(id)
	if n.flags&flagOverflows != 0 {
		e.overflowUp(id)
	}
	if n.hpass == 0 {
		n.hpass = hpass
		n.hConst = hConst
	}
	if hasAlt {
		if _, exists := e.altHeight[id]; !exists {
			e.altHeight[id] = ah
		}
	}
	if n.ipass == 0 {
		n.ipass = ipass
	}
}

// realizeAncestors realizes any deferred ancestors of id (and id itself)
// top-down before geometry is queried.
func (e *engine) realizeAncestors(id nodeID) {
	var chain [16]nodeID
	k := 0
	for a := id; a != 0; a = e.n(a).parent {
		if e.n(a).deferred {
			if k < len(chain) {
				chain[k] = a
				k++
			}
		}
	}
	for i := k - 1; i >= 0; i-- {
		e.realize(chain[i])
	}
}

// isIcon reports whether id is an icon, which keeps its size across its
// parent's direction rather than stretch.
func (e *engine) isIcon(id nodeID) bool {
	if x := e.ext[id]; x != nil {
		_, ok := x.widget.(*iconState)
		return ok
	}
	return false
}

// isTightBoundary reports whether id is a laid-out fixed-size box whose own
// outer size cannot change when a descendant's layout changes.
func (e *engine) isTightBoundary(id nodeID) bool {
	if e.insets.Bottom > 0 {
		return false
	}
	n := e.n(id)
	if !n.laid || n.deferred || n.kind != kindBox || n.dirty&dirtyLayout != 0 ||
		n.flags&(flagVirtual|flagHidden|flagExiting|flagMoving|flagEntering|flagCollapsing) != 0 {
		return false
	}
	if x := e.ext[id]; x != nil && (x.widget != nil || x.scroll.snap != nil) {
		return false
	}
	s := e.style(id)
	if s.isGrid() || s.Direction == style.Stacked || s.Align == style.Baseline || s.AlignSelf == style.Baseline || s.Collapse || s.AspectRatio != 0 {
		return false
	}
	if sx, sy := s.scrolls(); sx || sy {
		return false
	}
	if !resolves(s.Width, inf) || !resolves(s.Height, inf) ||
		s.MinWidth.IsIntrinsic() || s.MaxWidth.IsIntrinsic() || s.MinHeight.IsIntrinsic() || s.MaxHeight.IsIntrinsic() {
		return false
	}
	for p := n.parent; p != 0; p = e.n(p).parent {
		pn := e.n(p)
		if pn.kind == kindGroup {
			continue
		}
		if e.style(p).Align == style.Baseline {
			return false
		}
		break
	}
	return true
}

// layoutTight arranges queued tight relayout boundaries in place without
// running flex on their ancestors.
func (e *engine) layoutTight() {
	n := len(e.tightDirty)
	for i := range n {
		id := e.tightDirty[i]
		bn := e.n(id)
		if bn.flags&(flagRemoved|flagHidden|flagExiting) != 0 || !bn.laid || bn.deferred || bn.dirty&(dirtyLayout|dirtyLayout<<16) == 0 {
			continue
		}
		if e.underHidden(id) {
			// Inside a hidden element, as a page a router keeps: it keeps
			// its marks and lays out as that shows again, which finds it by
			// the marks of what holds it.
			e.markToHidden(id)
			continue
		}
		e.layWIndep, e.layHIndep = true, true
		e.arrange(id, bn.w, bn.h)
		e.layWIndep, e.layHIndep = false, false
		if e.n(id).flags&flagOverflows != 0 {
			e.overflowUp(id)
			e.invalidateFlow(id)
		}
	}
	e.tightDirty = append(e.tightDirty[:0], e.tightDirty[n:]...)
}

// underHidden reports whether an ancestor of id is hidden, but by its
// toolbar, which measures what it hides.
func (e *engine) underHidden(id nodeID) bool {
	for p := e.n(id).parent; p != 0; p = e.n(p).parent {
		if e.n(p).flags&flagHidden != 0 && !e.overHidden(p) {
			return true
		}
	}
	return false
}

// markToHidden marks what holds id, up to the hidden element, as holding a
// node to lay out: mark stopped at id, a boundary (tightDirty).
func (e *engine) markToHidden(id nodeID) {
	for child, p := id, e.n(id).parent; p != 0; child, p = p, e.n(p).parent {
		n := e.n(p)
		if n.dirty&(dirtyLayout<<16) == 0 {
			if n.dirtyKid == dirtyKidSome {
				e.dropDirtyKids(p)
			}
			n.dirtyKid = child
		} else if n.dirtyKid != child {
			if n.dirtyKid == dirtyKidSome {
				e.dropDirtyKids(p)
			}
			n.dirtyKid = dirtyKidMany
		}
		n.dirty |= dirtyLayout << 16
		if n.flags&flagHidden != 0 && !e.overHidden(p) {
			return
		}
	}
}

// tryArrangeSingleText arranges a plain box holding a single non-wrapping text
// child directly, bypassing flex, contentWidths and naturalHeight.
func (e *engine) tryArrangeSingleText(id nodeID, w, h float32) bool {
	n := e.n(id)
	c := n.first
	if c == 0 || n.flags&flagVirtual != 0 {
		return false
	}
	cn := e.n(c)
	if cn.next != 0 || cn.kind != kindText || cn.first != 0 || e.motion != nil ||
		cn.flags&(flagHidden|flagExiting|flagMoving|flagEntering|flagCollapsing|flagPosed) != 0 {
		return false
	}
	if x := e.ext[id]; x != nil && (x.widget != nil || x.scroll.snap != nil) {
		return false
	}
	s := e.style(id)
	if s.isGrid() || s.Direction == style.Stacked || s.Align == style.Baseline || s.Wrap || s.WrapReverse || s.Reverse {
		return false
	}
	if sx, sy := s.scrolls(); sx || sy {
		return false
	}
	if e.rtlAt(id) {
		return false
	}
	cs := e.style(c)
	if !cs.NoWrap || cs.hasAny(singleTextRejectMask) {
		return false
	}
	l, t, r, b := s.edges()
	iw, ih := max(w-l-r, 0), max(h-t-b, 0)
	cl, ct, cr, cb := cs.edges()
	e.textReady(c)
	tl := e.shape(c, inf)
	th := e.layoutHeight(c, tl) + ct + cb
	tw := tl.Width + cl + cr
	if tw > iw || th > ih {
		return false
	}
	var x, y, cw, ch float32
	var ok1, ok2 bool
	if s.Direction == style.Horizontal {
		cw = tw
		x, _, ok1 = alignSingle(s.Justify, l, iw, tw, false)
		y, ch, ok2 = alignSingle(s.Align, t, ih, th, true)
	} else {
		ch = th
		y, _, ok1 = alignSingle(s.Justify, t, ih, th, false)
		x, cw, ok2 = alignSingle(s.Align, l, iw, tw, true)
	}
	if !ok1 || !ok2 {
		return false
	}
	cn = e.n(c)
	posChanged := !cn.laid || cn.x != x || cn.y != y
	resized := !cn.laid || cn.w != cw || cn.h != ch
	cn.x, cn.y, cn.w, cn.h, cn.laid = x, y, cw, ch, true
	cn.dirty &^= dirtyLayout | dirtyLayout<<16 | dirtyText
	cn.dirtyKid = 0
	cn.hpass, cn.ipass = 0, 0
	if e.altHeight != nil {
		delete(e.altHeight, c)
	}
	if posChanged || resized {
		e.moved++
		if posChanged {
			e.mark(id, dirtyPaint)
		}
		e.mark(c, dirtyPaint)
	}
	return true
}

//go:noinline
func alignSingle(a style.Alignment, pad, avail, size float32, cross bool) (pos, out float32, ok bool) {
	if cross && (a == 0 || a == style.Stretch) {
		return pad, avail, true
	}
	switch a {
	case 0, style.Start:
		return pad, size, true
	case style.Center:
		return pad + (avail-size)/2, size, true
	case style.End:
		return pad + avail - size, size, true
	}
	return 0, 0, false
}

// stack lays out id's children overlaid on top of each other along the Z axis
// (style.Stacked / ui.ZStack). The container's intrinsic size is the maximum
// of its in-flow children in each dimension; Justify/JustifySelf align
// horizontally and Align/AlignSelf vertically.
func (e *engine) layoutStack(id nodeID, s *cstyle, cw, ch float32, commit, sx, sy bool, l, t float32) (usedW, usedH, spanX float32, hasOutOfFlow bool) {
	visW, visH := cw, ch
	if commit {
		n := e.n(id)
		pl, pt, pr, pb := s.edges()
		visW, visH = max(n.w-pl-pr, 0), max(n.h-pt-pb, 0)
	}
	if sx {
		cw = inf
	}
	if sy {
		ch = inf
	}
	defX := s.Justify
	if defX == 0 {
		defX = style.Stretch
	}
	defY := s.Align
	if defY == 0 {
		defY = style.Stretch
	}
	rtl := commit && e.rtlAt(id)
	start := len(e.kidsBuf)
	var c nodeID
	if commit {
		c = e.firstKidCommit(id)
	} else {
		c = e.firstKid(id)
	}
	for c != 0 {
		var nextC nodeID
		if commit {
			nextC = e.nextKidCommit(c, id)
		} else {
			nextC = e.nextKid(c, id)
		}
		cs := e.style(c)
		if cs.outOfFlow() {
			hasOutOfFlow = true
			c = nextC
			continue
		}
		var ml, mr, mt, mb float32
		var auto uint8
		if m := &cs.Margin; m.IsSet() {
			if style.IsAutoMargin(m.Left) {
				auto |= autoMS
			} else {
				ml = m.Left
			}
			if style.IsAutoMargin(m.Right) {
				auto |= autoME
			} else {
				mr = m.Right
			}
			if style.IsAutoMargin(m.Top) {
				auto |= autoCS
			} else {
				mt = m.Top
			}
			if style.IsAutoMargin(m.Bottom) {
				auto |= autoCE
			} else {
				mb = m.Bottom
			}
		}
		jx := cs.JustifySelf
		if jx == 0 {
			jx = defX
		}
		ay := cs.AlignSelf
		if ay == 0 {
			ay = defY
		}
		autoX := auto&(autoMS|autoME) != 0
		autoY := auto&(autoCS|autoCE) != 0
		isIcon := e.isIcon(c)
		var w, h float32
		hasW := false
		if v, ok := cs.Width.Resolve(cw); ok {
			w, hasW = e.clampWFor(c, cs, v, cw), true
		} else if !cs.Width.IsIntrinsic() && jx == style.Stretch && cw < inf && !autoX && !isIcon {
			w, hasW = e.clampWFor(c, cs, cw-ml-mr, cw), true
		}
		hasH := false
		if v, ok := cs.Height.Resolve(ch); ok {
			h, hasH = e.clampHFor(c, cs, v, w, ch), true
		} else if !cs.Height.IsIntrinsic() && ay == style.Stretch && ch < inf && !autoY && !isIcon && cs.AspectRatio == 0 {
			h, hasH = e.clampHFor(c, cs, ch-mt-mb, w, ch), true
		}
		if !hasW {
			if hasH && cs.AspectRatio > 0 && !cs.Width.IsIntrinsic() {
				w = e.clampWFor(c, cs, h*cs.AspectRatio, cw)
			} else {
				w = e.fitWidthIn(c, cw-ml-mr, cw, ch)
			}
		}
		if sx {
			w = scrollClamp(w, cs.MinWidth, cs.MaxWidth, visW)
		}
		if !hasH {
			h = e.heightAt(c, w, ch)
		}
		if sy {
			h = scrollClamp(h, cs.MinHeight, cs.MaxHeight, visH)
		}
		usedW = max(usedW, w+ml+mr)
		usedH = max(usedH, h+mt+mb)
		if commit {
			if len(e.kidsBuf) == cap(e.kidsBuf) {
				grown := make([]kid, len(e.kidsBuf), max(cap(e.kidsBuf)*2, 16))
				copy(grown, e.kidsBuf)
				e.kidsBuf = grown
			}
			e.kidsBuf = append(e.kidsBuf, kid{
				id: c, main: w, cross: h,
				ms: ml, me: mr, xs: mt, xe: mb,
				auto: auto, align: ay, flags: uint16(jx),
			})
		}
		c = nextC
	}
	if !commit {
		return usedW, usedH, 0, hasOutOfFlow
	}
	boxW, boxH := cw, ch
	if boxW >= inf {
		boxW = usedW
		if sx {
			boxW = max(usedW, visW)
		}
	}
	if boxH >= inf {
		boxH = usedH
		if sy {
			boxH = max(usedH, visH)
		}
	}
	spanX = boxW
	for i := start; i < len(e.kidsBuf); i++ {
		k := e.kidsBuf[i]
		jx := style.Alignment(k.flags)
		ay := k.align
		roomX := boxW - k.main - k.ms - k.me
		var ox float32
		switch autoL, autoR := k.auto&autoMS != 0, k.auto&autoME != 0; {
		case autoL && autoR:
			ox = max(roomX, 0) / 2
		case autoL:
			ox = max(roomX, 0)
		case autoR:
		default:
			ox = stackOffset(jx, roomX, rtl)
		}
		roomY := boxH - k.cross - k.xs - k.xe
		var oy float32
		switch autoT, autoB := k.auto&autoCS != 0, k.auto&autoCE != 0; {
		case autoT && autoB:
			oy = max(roomY, 0) / 2
		case autoT:
			oy = max(roomY, 0)
		case autoB:
		default:
			oy = stackOffset(ay, roomY, false)
		}
		cs := e.style(k.id)
		dx, dy := cs.relative(rtl, visW, visH)
		px, py := l+ox+k.ms+dx, t+oy+k.xs+dy
		e.place(k.id, px, py)
		if e.layClipped {
			e.layClip.X -= px
			e.layClip.Y -= py
			e.arrange(k.id, k.main, k.cross)
			e.layClip.X += px
			e.layClip.Y += py
		} else {
			e.arrange(k.id, k.main, k.cross)
		}
		e.nodes[k.id].tight = false
	}
	e.kidsBuf = e.kidsBuf[:start]
	return usedW, usedH, spanX, hasOutOfFlow
}

func stackOffset(a style.Alignment, free float32, rtl bool) float32 {
	switch a {
	case style.Center:
		return free / 2
	case style.End:
		if rtl {
			return 0
		}
		return free
	case style.Start, style.Stretch, 0:
		if rtl {
			return free
		}
		return 0
	}
	return 0
}

// tryArrangeMultiDirty arranges a small batch (<= maxDirtyKids) of
// independent dirty children of id in O(K) using e.dirtyLists, avoiding
// scanning all N siblings. Works for any non-wrapping flex container and
// any child kind whose box in id cannot change (Text, fixed/unchanged-height
// Box, or single-dirty Group). Any change of outer size or new invalidation
// falls back to normal flex.
func (e *engine) tryArrangeMultiDirty(id nodeID, w, h float32, same bool, depth int) bool {
	var kids [maxDirtyKids]nodeID
	count := 0
	for i := range e.dirtyLists {
		if e.dirtyLists[i].parent == id {
			dl := e.dirtyLists[i]
			count = int(dl.n)
			kids = dl.kids
			last := len(e.dirtyLists) - 1
			e.dirtyLists[i] = e.dirtyLists[last]
			e.dirtyLists = e.dirtyLists[:last]
			break
		}
	}
	if count < 2 {
		return false
	}
	for _, c := range kids[:count] {
		cn := e.n(c)
		if cn.parent != id || !layoutDirty(cn) {
			continue
		}
		n := e.n(id)
		n.dirty |= dirtyLayout << 16
		n.dirtyKid = c
		if !e.tryFastArrange(id, w, h, same, depth) || layoutDirty(e.n(id)) {
			n = e.n(id)
			if n.dirtyKid == dirtyKidSome {
				e.dropDirtyKids(id)
			}
			n.dirty |= dirtyLayout << 16
			n.dirtyKid = dirtyKidMany
			return false
		}
	}
	n := e.n(id)
	n.dirty &^= dirtyLayout << 16
	n.dirtyKid = 0
	return true
}

// tryArrangeGroupMultiDirty arranges a small batch of dirty children inside
// a direct kindGroup child g of id (such as a For/ForStore group) in O(K).
func (e *engine) tryArrangeGroupMultiDirty(id, g nodeID, w, h float32, same bool, depth int) bool {
	var kids [maxDirtyKids]nodeID
	count := 0
	for i := range e.dirtyLists {
		if e.dirtyLists[i].parent == g {
			dl := e.dirtyLists[i]
			count = int(dl.n)
			kids = dl.kids
			last := len(e.dirtyLists) - 1
			e.dirtyLists[i] = e.dirtyLists[last]
			e.dirtyLists = e.dirtyLists[:last]
			break
		}
	}
	if count < 2 {
		return false
	}
	for _, c := range kids[:count] {
		cn := e.n(c)
		if cn.parent != g || !layoutDirty(cn) {
			continue
		}
		gn := e.n(g)
		gn.dirty |= dirtyLayout << 16
		gn.dirtyKid = c
		n := e.n(id)
		n.dirty |= dirtyLayout << 16
		n.dirtyKid = g
		if !e.tryFastArrange(id, w, h, same, depth) || layoutDirty(e.n(id)) {
			gn = e.n(g)
			if gn.dirtyKid == dirtyKidSome {
				e.dropDirtyKids(g)
			}
			gn.dirty |= dirtyLayout << 16
			gn.dirtyKid = dirtyKidMany
			n = e.n(id)
			if n.dirtyKid == dirtyKidSome {
				e.dropDirtyKids(id)
			}
			n.dirty |= dirtyLayout << 16
			n.dirtyKid = dirtyKidMany
			return false
		}
	}
	gn := e.n(g)
	gn.dirty &^= dirtyLayout << 16
	gn.dirtyKid = 0
	n := e.n(id)
	n.dirty &^= dirtyLayout << 16
	n.dirtyKid = 0
	return true
}
