package ui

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
	if x := e.ext[id]; x != nil && x.flow != nil {
		x.flow.valid = false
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
		cn.painted = false
		cn.dirty &^= dirtyPaint | dirtyRedraw | dirtyPaint<<16
		if cn.kind == kindGroup && cn.first != 0 {
			k := e.n(cn.first)
			k.painted = false
			k.dirty &^= dirtyPaint | dirtyRedraw | dirtyPaint<<16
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
		if x := e.ext[id]; x != nil && x.flow != nil && x.flow.valid {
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
	if x := e.ext[id]; x != nil && x.flow != nil {
		fi = x.flow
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
		if tx := e.ext[target]; tx != nil && (tx.draw != nil || tx.drawOver != nil || tx.fx != nil || tx.rules != nil && tx.rules.debug) {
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
		e.x(id).flow = fi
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
	group := e.n(id)
	if group.parent == 0 || group.dirtyKid != order[at] {
		return
	}
	parent := e.n(group.parent)
	if parent.first != id || parent.last != id || parent.dirtyKid != id || parent.dirty&dirtyLayout != 0 {
		return
	}
	if sx, sy := e.style(group.parent).scrolls(); sx || !sy {
		return
	}
	old, row := e.n(fi.spans[at].id), e.n(order[at])
	if old.first == 0 || old.first != old.last || row.first == 0 || row.first != row.last || row.flags != 0 {
		return
	}
	a, b := e.n(old.first), e.n(row.first)
	if a.kind != kindText || b.kind != kindText || a.first != 0 || b.first != 0 || !a.laid || a.deferred || a.rstyle != b.rstyle || a.flags != flagRemoved || b.flags != 0 || e.ext[old.first] != nil || e.ext[row.first] != nil {
		return
	}
	b.x, b.y, b.w, b.h, b.laid = a.x, a.y, a.w, a.h, true
	group.dirty &^= dirtyLayout
	row.dirty = row.dirty&^dirtyLayout | dirtyLayout<<16
	row.dirtyKid = row.first
	fi.spans[at].id = order[at]
	fi.valid = true
}
