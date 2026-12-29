package ui

import "github.com/egoist/mygo/style"

// flowIndexMin is the minimum number of children before a container or
// group builds a monotonic spatial index for O(log N) hit-testing and
// paint culling.
const flowIndexMin = 32

// flowSpan is the main-axis interval [start, end] of one direct child
// (or a single-child group) inside a monotonic non-wrapping flex flow.
type flowSpan struct {
	id         nodeID
	start, end float32
}

// flowIndex indexes the direct children of a non-wrapping Column or Row
// (or a For group inside one) whose main-axis spans are non-decreasing.
type flowIndex struct {
	spans []flowSpan
	row   bool
	// pad is the maximum shadow/blur/ring ink extent around any indexed
	// child, added to the clip interval during paint when the parent does
	// not clip strictly to child boxes.
	pad float32
	// crossMin, crossMax bound all indexed children along the cross axis,
	// so e.ink(id) returns the subtree's bounding box in O(1) without
	// walking all N children.
	crossMin, crossMax float32
	// visA, visB is the half-open slice of spans painted on the last
	// frame, so children scrolling out of view are marked painted=false
	// in O(visible).
	visA, visB int
	valid      bool
}

func (e *engine) invalidateNodeFlow(id nodeID) {
	if x := e.ext[id]; x != nil && x.more.flow != nil {
		x.more.flow.valid = false
	}
}

// invalidateFlow clears any spatial index on id and, when id is a group,
// on its parent group/container too.
func (e *engine) invalidateFlow(id nodeID) {
	if !e.hasFlow || id == 0 {
		return
	}
	e.invalidateNodeFlow(id)
	if p := e.n(id).parent; p != 0 {
		e.invalidateNodeFlow(p)
	}
}

// clearFlowRange marks previously painted spans in [a, b) as unpainted.
func (e *engine) clearFlowRange(fi *flowIndex, a, b int) {
	for i := a; i < b; i++ {
		cid := fi.spans[i].id
		cn := e.n(cid)
		e.skipLayers(cid)
		cn.painted = false
		e.unmarkPaint(cid)
		if cn.kind == kindGroup && cn.first != 0 {
			k := e.n(cn.first)
			e.skipLayers(cn.first)
			k.painted = false
			e.unmarkPaint(cn.first)
		}
	}
}

// updateFlowIndex builds or invalidates the spatial index on id (or on
// its large direct child groups, such as a ui.For) after flex commits.
func (e *engine) updateFlowIndex(id nodeID, row, eligible bool) {
	if !eligible {
		if !e.hasFlow {
			return
		}
		e.invalidateNodeFlow(id)
		for c := e.n(id).first; c != 0; c = e.n(c).next {
			if e.n(c).kind == kindGroup {
				e.invalidateNodeFlow(c)
			}
		}
		return
	}
	// First check if id itself has >= flowIndexMin direct children,
	// otherwise check any direct kindGroup child (e.g. a ui.For group).
	count := 0
	hasGroup := false
	for c := e.n(id).first; c != 0; c = e.n(c).next {
		if e.n(c).kind == kindGroup {
			hasGroup = true
		}
		count++
	}
	if count >= flowIndexMin {
		e.buildFlowIndex(id, row, count)
		if x := e.ext[id]; x != nil && x.more.flow != nil && x.more.flow.valid {
			if hasGroup {
				for c := e.n(id).first; c != 0; c = e.n(c).next {
					if e.n(c).kind == kindGroup {
						e.invalidateNodeFlow(c)
					}
				}
			}
			return
		}
	} else {
		e.invalidateNodeFlow(id)
	}
	if !hasGroup {
		return
	}
	for c := e.n(id).first; c != 0; c = e.n(c).next {
		if e.n(c).kind != kindGroup {
			continue
		}
		gc := 0
		for k := e.n(c).first; k != 0; k = e.n(k).next {
			gc++
		}
		if gc >= flowIndexMin {
			e.buildFlowIndex(c, row, gc)
		} else {
			e.invalidateNodeFlow(c)
		}
	}
}

// buildFlowIndex indexes the direct children of id along row (X) or !row (Y)
// if every visible child is an in-flow, non-overflowing, non-posed monotonic
// span (either a concrete node or a single-child group).
func (e *engine) buildFlowIndex(id nodeID, row bool, capHint int) {
	n := e.n(id)
	var fi *flowIndex
	if x := e.ext[id]; x != nil && x.more.flow != nil {
		fi = x.more.flow
		fi.spans = fi.spans[:0]
		fi.valid = false
	}
	var spans []flowSpan
	if fi != nil {
		spans = fi.spans
	}
	var prevS, prevE float32
	var maxPad float32
	var crossMin, crossMax float32
	hasPrev := false
	for c := n.first; c != 0; c = e.n(c).next {
		cn := e.n(c)
		if cn.flags&(flagHidden|flagRemoved) != 0 {
			continue
		}
		if cn.flags&(flagExiting|flagPosed|flagMoving|flagEntering|flagCollapsing|flagOverflows) != 0 || cn.lifted {
			return
		}
		target := c
		tn := cn
		if cn.kind == kindGroup {
			if cn.first == 0 {
				continue
			}
			if cn.first != cn.last {
				return
			}
			target = cn.first
			tn = e.n(target)
			if tn.kind == kindGroup {
				return
			}
			if tn.flags&(flagHidden|flagRemoved) != 0 {
				continue
			}
			if tn.flags&(flagExiting|flagPosed|flagMoving|flagEntering|flagCollapsing|flagOverflows) != 0 || tn.lifted {
				return
			}
		}
		tm := &e.styles.meta[tn.rstyle&styleSlotMask]
		if tm.flags&lmOutOfFlow != 0 || tm.extra&lmeStickyOrZ != 0 {
			return
		}
		if tx := e.ext[target]; tx != nil && (tx.more.draw != nil || tx.more.drawOver != nil || tx.more.fx != nil || tx.more.rules != nil && tx.more.rules.debug) {
			return
		}
		var s, end, cs0, cs1 float32
		if row {
			s, end = tn.x, tn.x+tn.w
			cs0, cs1 = tn.y, tn.y+tn.h
		} else {
			s, end = tn.y, tn.y+tn.h
			cs0, cs1 = tn.x, tn.x+tn.w
		}
		if hasPrev {
			if s < prevS || end < prevE {
				return
			}
			if cs0 < crossMin {
				crossMin = cs0
			}
			if cs1 > crossMax {
				crossMax = cs1
			}
		} else {
			crossMin, crossMax = cs0, cs1
		}
		prevS, prevE, hasPrev = s, end, true
		if tm.extra&lmeHasInk != 0 {
			st := e.style(target)
			m := e.reach(target, false) + 3*max(st.Blur, 0) + 16
			if m > maxPad {
				maxPad = m
			}
		}
		if spans == nil && capHint > 0 {
			spans = make([]flowSpan, 0, capHint)
		}
		spans = append(spans, flowSpan{id: c, start: s, end: end})
	}
	if len(spans) < flowIndexMin {
		return
	}
	if fi == nil {
		fi = &flowIndex{}
		e.x(id).moreOf().flow = fi
	}
	fi.spans = spans
	fi.row = row
	fi.pad = max(maxPad, 32)
	fi.crossMin, fi.crossMax = crossMin, crossMax
	if n.painted {
		fi.visA, fi.visB = 0, len(spans)
	} else {
		fi.visA, fi.visB = 0, 0
	}
	fi.valid = true
	e.hasFlow = true
}

// inkRect returns the conservative ink bounding box of all spans in fi,
// relative to the parent's origin, in O(1).
func (fi *flowIndex) inkRect() Rect {
	m0 := fi.spans[0].start - fi.pad
	m1 := fi.spans[len(fi.spans)-1].end + fi.pad
	c0 := fi.crossMin - fi.pad
	c1 := fi.crossMax + fi.pad
	if fi.row {
		return Rect{X: m0, Y: c0, W: m1 - m0, H: c1 - c0}
	}
	return Rect{X: c0, Y: m0, W: c1 - c0, H: m1 - m0}
}

// flowRange returns the half-open slice [a, b) of fi.spans intersecting [lo, hi).
//
//go:noinline
func flowRange(spans []flowSpan, lo, hi float32) (a, b int) {
	// First index with spans[i].end > lo.
	l, r := 0, len(spans)
	for l < r {
		m := int(uint(l+r) >> 1)
		if spans[m].end <= lo {
			l = m + 1
		} else {
			r = m
		}
	}
	a = l
	// First index >= a with spans[i].start >= hi.
	r = len(spans)
	for l < r {
		m := int(uint(l+r) >> 1)
		if spans[m].start < hi {
			l = m + 1
		} else {
			r = m
		}
	}
	return a, l
}

// reuseForSlot keeps the old slot for a replacement text at the same
// position. Its content is still dirty: tryFastArrange checks the height
// at the old width and falls back to flex if the text now wraps.
func (e *engine) reuseForSlot(id nodeID, fi *flowIndex, order []nodeID, at int) {
	e.reuseForSlotAt(id, fi, order[at], at)
}

const badForBox = lmOutOfFlow | lmRelative | lmHasMargin | lmHasGrow | lmYieldGrow | lmHasBasis |
	lmPctW | lmPctH | lmIntrinsicW | lmIntrinsicH | lmHasMinMaxW | lmHasMinMaxH |
	lmHasAspect | lmHasCollapse | lmHasAlignSelf | lmHasOrder | lmGrid | lmScrollX | lmScrollY

// forBoxEligible reports whether a box row node c has a simple fixed-height
// style eligible for incremental For slot reuse/append in a vertical ScrollView.
func (e *engine) forBoxEligible(c nodeID, cn *node, cm *layMeta) bool {
	if cn.kind != kindBox || cn.lifted || cn.flags&^(flagClickable|flagHovers|flagFocusable) != 0 {
		return false
	}
	if cm.flags&badForBox != 0 || cm.flags&lmFixedH == 0 || cm.extra&(lmeStickyOrZ|lmeHasInk) != 0 {
		return false
	}
	if x := e.ext[c]; x != nil && (x.widget != nil || x.scroll.snap != nil || x.more.draw != nil || x.more.drawOver != nil || x.more.fx != nil || x.more.rules != nil && x.more.rules.debug) {
		return false
	}
	return true
}

// reuseForSlotAt keeps the old slot for a single replaced row group newGroup at at.
func (e *engine) reuseForSlotAt(id nodeID, fi *flowIndex, newGroup nodeID, at int) {
	group := e.n(id)
	if group.parent == 0 || group.dirtyKid != newGroup {
		return
	}
	parent := e.n(group.parent)
	if parent.first != id || parent.last != id || parent.dirtyKid != id || parent.dirty&dirtyLayout != 0 {
		return
	}
	if sx, sy := e.style(group.parent).scrolls(); sx || !sy {
		return
	}
	old, row := e.n(fi.spans[at].id), e.n(newGroup)
	if old.first == 0 || old.first != old.last || row.first == 0 || row.first != row.last || row.flags != 0 {
		return
	}
	a, b := e.n(old.first), e.n(row.first)
	if !a.laid || a.deferred {
		return
	}
	if a.kind == kindText && b.kind == kindText {
		if a.first != 0 || b.first != 0 || a.rstyle != b.rstyle || a.flags != flagRemoved || b.flags != 0 || e.ext[old.first] != nil || e.ext[row.first] != nil {
			return
		}
	} else if a.kind == kindBox && b.kind == kindBox {
		if e.motion != nil || e.insets.Bottom != 0 || e.rtl || e.dirs != 0 {
			return
		}
		if a.flags&^(flagRemoved|flagClickable|flagHovers|flagFocusable) != 0 || a.flags&flagRemoved == 0 {
			return
		}
		pm := e.meta(group.parent)
		const badParent = lmRow | lmGrid | lmStacked | lmWrap | lmReverse | lmScrollX | lmBaseline | lmHasAlignContent
		if pm.flags&badParent != 0 || (pm.align != 0 && pm.align != style.Stretch) {
			return
		}
		am, bm := e.meta(old.first), e.meta(row.first)
		if !e.forBoxEligible(row.first, b, bm) || bm.h != a.h {
			return
		}
		if bm.flags&lmFixedW != 0 {
			if am.flags&lmFixedW == 0 || bm.w != a.w || am.w != a.w {
				return
			}
		} else {
			iw := max(parent.w-pm.padL-pm.padR, 0)
			if am.flags&lmFixedW != 0 || a.x != pm.padL || a.w != max(iw, bm.padL+bm.padR) {
				return
			}
		}
	} else {
		return
	}
	b.x, b.y, b.w, b.h, b.laid = a.x, a.y, a.w, a.h, true
	group.dirty &^= dirtyLayout
	row.dirty = row.dirty&^dirtyLayout | dirtyLayout<<16
	row.dirtyKid = row.first
	fi.spans[at].id = newGroup
	fi.valid = true
}

// clearForLayoutDirty clears layout dirty bits propagated from group id through
// its clean tight scroll parent and any clean single-dirty-child ancestors.
func (e *engine) clearForLayoutDirty(id, parentID nodeID) {
	g := e.n(id)
	if g.dirtyKid == dirtyKidSome {
		e.dropDirtyKids(id)
	}
	g.dirty &^= dirtyLayout | dirtyLayout<<16
	g.dirtyKid = 0
	p := e.n(parentID)
	if p.dirty&dirtyLayout == 0 && (p.dirtyKid == id || p.dirtyKid == 0) {
		p.dirty &^= dirtyLayout << 16
		p.dirtyKid = 0
		child := parentID
		for q := p.parent; q != 0; q = e.nodes[q].parent {
			qn := &e.nodes[q]
			if qn.dirty&dirtyLayout != 0 || (qn.dirtyKid != child && qn.dirtyKid != 0) {
				break
			}
			qn.dirty &^= dirtyLayout << 16
			qn.dirtyKid = 0
			child = q
		}
	}
}

// scrollForParent verifies that group id's parent is a clean, tight, vertical
// scroll column whose only child is id and whose flowIndex spans match its
// recorded content height.
func (e *engine) scrollForParent(id nodeID, fi *flowIndex) (nodeID, *scrollExt, *layMeta, bool) {
	if fi == nil || fi.row || len(fi.spans) == 0 || e.motion != nil || e.themed ||
		e.insets.Top != 0 || e.insets.Bottom != 0 || e.rtl || e.dirs != 0 {
		return 0, nil, nil, false
	}
	group := e.n(id)
	if group.flags != 0 {
		return 0, nil, nil, false
	}
	pid := group.parent
	if pid == 0 {
		return 0, nil, nil, false
	}
	parent := e.n(pid)
	if parent.first != id || parent.last != id || !parent.laid || parent.deferred ||
		parent.flags&(flagVirtual|flagHidden) != 0 ||
		parent.dirty&dirtyLayout != 0 || (parent.dirtyKid != id && parent.dirtyKid != 0) {
		return 0, nil, nil, false
	}
	px := e.ext[pid]
	if px == nil || px.widget != nil || px.scroll == &emptyScroll {
		return 0, nil, nil, false
	}
	ps := px.scroll
	if ps.scrollsX || !ps.scrollsY || ps.followEnd || ps.scrollRTL || ps.snap != nil {
		return 0, nil, nil, false
	}
	pm := e.meta(pid)
	const badParent = lmRow | lmGrid | lmStacked | lmWrap | lmReverse | lmScrollX | lmBaseline | lmHasAlignContent | lmHasMinMaxW | lmHasMinMaxH | lmIntrinsicW | lmIntrinsicH
	if pm.flags&badParent != 0 || (pm.justify != 0 && pm.justify != style.Start) || (pm.align != 0 && pm.align != style.Stretch) {
		return 0, nil, nil, false
	}
	// Parent's outer box must not depend on its content when rows are appended/popped.
	if !parent.tight {
		fixedParent := parent.parent == e.root || (parent.parent != 0 && e.n(parent.parent).tight)
		fixedH := pm.flags&lmFixedH != 0 || (fixedParent && pm.flags&lmPctH != 0)
		fixedW := pm.flags&lmFixedW != 0 || (fixedParent && pm.flags&lmPctW != 0) ||
			(parent.parent == e.root && pm.flags&(lmHasAlignSelf|lmHasAutoMargin) == 0)
		if !fixedH || !fixedW {
			return 0, nil, nil, false
		}
	}
	if ps.contentW > parent.w || pm.padL+pm.padR > parent.w ||
		fi.spans[0].start != pm.padT || ps.contentH != fi.spans[len(fi.spans)-1].end+pm.padB {
		return 0, nil, nil, false
	}
	return pid, ps, pm, true
}

// appendForSlots incrementally lays out newly appended single-text or
// fixed-height box rows at the tail of an indexed For group inside a vertical
// ScrollView, keeping fi valid without re-laying out unchanged preceding rows.
func (e *engine) appendForSlots(id nodeID, fi *flowIndex, added []nodeID) {
	if len(added) == 0 {
		return
	}
	pid, ps, pm, ok := e.scrollForParent(id, fi)
	if !ok {
		return
	}
	const badChild = lmOutOfFlow | lmRelative | lmScrollX | lmScrollY | lmHasMargin | lmHasGrow | lmYieldGrow | lmHasBasis |
		lmFixedW | lmFixedH | lmPctW | lmPctH | lmIntrinsicW | lmIntrinsicH |
		lmHasMinMaxW | lmHasMinMaxH | lmHasAspect | lmHasCollapse | lmHasAlignSelf | lmHasOrder
	parent := e.n(pid)
	iw := max(parent.w-pm.padL-pm.padR, 0)
	hasBox := false
	prevLast := fi.spans[len(fi.spans)-1].id
	for _, g := range added {
		gn := e.n(g)
		if gn.parent != id || gn.prev != prevLast || gn.first == 0 || gn.first != gn.last || gn.flags != 0 {
			return
		}
		prevLast = g
		c := gn.first
		cn := e.n(c)
		cm := e.meta(c)
		if cm.padL+cm.padR > iw {
			return
		}
		if cn.kind == kindText {
			if cn.first != 0 || cn.flags != 0 || cn.lifted || e.ext[c] != nil || cm.flags&badChild != 0 || cm.extra&(lmeStickyOrZ|lmeHasInk) != 0 {
				return
			}
		} else if cn.kind == kindBox {
			if cm.flags&lmFixedW != 0 || !e.forBoxEligible(c, cn, cm) {
				return
			}
			hasBox = true
		} else {
			return
		}
	}
	if e.n(id).last != prevLast {
		return
	}
	y := fi.spans[len(fi.spans)-1].end
	var vc Rect
	if hasBox {
		vc = e.style(pid).clipTo(Rect{0, 0, parent.w, parent.h})
		vc.X += ps.scrollX
		vc.Y += ps.scrollY
	}
	flowBroken := false
	for _, g := range added {
		y += pm.gapY
		c := e.n(g).first
		cm := e.meta(c)
		w := max(iw, cm.padL+cm.padR)
		cn := e.n(c)
		var ch float32
		if cn.kind == kindText {
			innerW := max(iw-cm.padL-cm.padR, 1)
			ch = e.textHeight(c, innerW) + cm.padT + cm.padB
			cn = e.n(c)
			cn.x, cn.y, cn.w, cn.h = pm.padL, y, w, ch
			cn.laid, cn.deferred = true, false
			cn.dirty &^= dirtyLayout | dirtyLayout<<16 | dirtyText
			e.stats.Arranged++
		} else {
			ch = cm.h
			cn.x, cn.y = pm.padL, y
			outer := e.arranging
			wasClip, wasClipped := e.layClip, e.layClipped
			prevWI, prevHI := e.layWIndep, e.layHIndep
			e.arranging = pid
			e.layClip, e.layClipped = vc, true
			e.layWIndep, e.layHIndep = true, true
			e.arrangeClipped(c, pm.padL, y, w, ch)
			e.layWIndep, e.layHIndep = prevWI, prevHI
			e.layClip, e.layClipped = wasClip, wasClipped
			e.arranging = outer
			cn = e.n(c)
			e.setTight(c, cn, e.meta(c), true, true)
			if cn.flags&(flagOverflows|flagPosed|flagMoving) != 0 {
				flowBroken = true
			}
		}
		gn := e.n(g)
		if gn.dirtyKid == dirtyKidSome {
			e.dropDirtyKids(g)
		}
		gn.dirty &^= dirtyLayout | dirtyLayout<<16
		gn.dirtyKid = 0
		fi.spans = append(fi.spans, flowSpan{id: g, start: y, end: y + ch})
		if pm.padL < fi.crossMin {
			fi.crossMin = pm.padL
		}
		if pm.padL+w > fi.crossMax {
			fi.crossMax = pm.padL + w
		}
		y += ch
	}
	ps.contentH = y + pm.padB
	parent = e.n(pid)
	if flowBroken || ps.contentH > parent.h || fi.crossMax > parent.w {
		parent.flags |= flagOverflows
	}
	e.moved++
	e.clampScroll(pid)
	e.clearForLayoutDirty(id, pid)
	fi.valid = !flowBroken
}

// popForSlots incrementally truncates tail spans removed from an indexed For
// group inside a vertical ScrollView, keeping fi valid without full re-layout.
func (e *engine) popForSlots(id nodeID, fi *flowIndex, keep int) {
	if keep < flowIndexMin || fi == nil || keep >= len(fi.spans) {
		return
	}
	pid, ps, pm, ok := e.scrollForParent(id, fi)
	if !ok {
		return
	}
	if e.n(id).last != fi.spans[keep-1].id {
		return
	}
	fi.spans = fi.spans[:keep]
	if fi.visB > keep {
		fi.visB = keep
	}
	if fi.visA > keep {
		fi.visA = keep
	}
	ps.contentH = fi.spans[keep-1].end + pm.padB
	parent := e.n(pid)
	if ps.contentH <= parent.h && !ps.scrollsX && ps.contentW <= parent.w {
		parent.flags &^= flagOverflows
	}
	e.moved++
	e.clampScroll(pid)
	e.clearForLayoutDirty(id, pid)
	fi.valid = true
}
