package ui

import "github.com/egoist/mygo/style"

// The order siblings paint and take the pointer in (s.ZIndex), and
// sticky elements (Position Sticky), which paint above their siblings in
// the flow and move where the scroll containers around them hold them.
//
// Both are rare: the engine notes that a style with either was resolved
// (zUsed, stickies), and until then paints and hit tests children in
// their order without looking at their styles.

// stickyRef is a sticky element, of a generation of its node.
type stickyRef struct {
	id  nodeID
	gen uint32
}

// noteOrder notes that the resolved style b of id orders it among its
// siblings or makes it sticky.
func (e *engine) noteOrder(id nodeID, b *cstyle) {
	if b.ZIndex == 0 && b.Position != style.Sticky {
		return
	}
	e.zUsed = true
	if b.Position != style.Sticky {
		return
	}
	gen := e.n(id).gen
	for _, r := range e.stickies {
		if r.id == id && r.gen == gen {
			return
		}
	}
	e.stickies = append(e.stickies, stickyRef{id, gen})
}

// isSticky reports whether id is sticky and in its parent's flow.
func (e *engine) isSticky(id nodeID) bool {
	if len(e.stickies) == 0 || e.n(id).kind == kindGroup {
		return false
	}
	st := e.style(id)
	return st.Position == style.Sticky && st.Attach == 0
}

// unstick marks the sticky elements to paint again where they are held,
// as what is around them moved, so that nothing replays them where they
// were.
func (e *engine) unstick() {
	if e.stuckMoved == e.moved {
		return
	}
	e.stuckMoved = e.moved
	live := e.stickies[:0]
	for _, r := range e.stickies {
		if int(r.id) < len(e.nodes) && e.n(r.id).gen == r.gen && e.n(r.id).flags&flagRemoved == 0 {
			live = append(live, r)
			e.mark(r.id, dirtyPaint|dirtyAccess)
		}
	}
	e.stickies = live
}

// zKey orders c among its siblings: by its ZIndex, then sticky ones
// above the flow.
func (e *engine) zKey(c nodeID) int {
	st := e.style(c)
	k := int(st.ZIndex) * 2
	if st.Position == style.Sticky && st.Attach == 0 {
		k++
	}
	return k
}

// zOrdered reports whether a child of id, groups flattened, has a place
// of its own in the order siblings paint in.
func (e *engine) zOrdered(id nodeID) bool {
	if !e.zUsed {
		return false
	}
	for c := e.n(id).first; c != 0; c = e.n(c).next {
		if e.n(c).kind == kindGroup {
			if e.zOrdered(c) {
				return true
			}
		} else if e.zKey(c) != 0 {
			return true
		}
	}
	return false
}

// zKids appends the children of id, groups flattened, to the engine's
// stack in the order they paint, and returns where they start: the
// caller reads them from e.zBuf, which what it calls may grow, and gives
// the stack back.
func (e *engine) zKids(id nodeID) int {
	base := len(e.zBuf)
	var walk func(p nodeID)
	walk = func(p nodeID) {
		for c := e.n(p).first; c != 0; c = e.n(c).next {
			if e.n(c).kind == kindGroup {
				walk(c)
				continue
			}
			e.zBuf = append(e.zBuf, c)
		}
	}
	walk(id)
	// Stable, by insertion: few of them move.
	kids := e.zBuf[base:]
	for i := 1; i < len(kids); i++ {
		c := kids[i]
		k := e.zKey(c)
		j := i
		for ; j > 0 && e.zKey(kids[j-1]) > k; j-- {
			kids[j] = kids[j-1]
		}
		kids[j] = c
	}
	return base
}

// settleGroups clears the paint marks of the groups in id, whose children
// a parent painting in z order paints without them.
func (e *engine) settleGroups(id nodeID) {
	for c := e.n(id).first; c != 0; c = e.n(c).next {
		if n := e.n(c); n.kind == kindGroup {
			n.painted = false
			e.unmarkPaint(c)
			e.settleGroups(c)
		}
	}
}

// stickyShift returns how far the sticky element id moves from where the
// flow put it, to stay inside the scroll containers around it as their
// insets say, within its parent's content box.
func (e *engine) stickyShift(id nodeID) (dx, dy float32) {
	st := e.style(id)
	if st.Top == 0 && st.Right == 0 && st.Bottom == 0 && st.Left == 0 {
		return 0, 0
	}
	p := e.n(id).parent
	for p != 0 && e.n(p).kind == kindGroup {
		p = e.n(p).parent
	}
	if p == 0 {
		return 0, 0
	}
	n := e.n(id)
	pr := e.absRect(p)
	ps := e.style(p)
	l, t, r, b := ps.edges()
	// Where the flow put it, and the containing block: the parent's
	// content box, or what it scrolls.
	x, y := pr.X+n.x, pr.Y+n.y
	cx, cy := pr.X+l, pr.Y+t
	cw, ch := max(pr.W-l-r, 0), max(pr.H-t-b, 0)
	if xe := e.ext[p]; xe != nil {
		x -= xe.scroll.scrollX + xe.scroll.overX
		y -= xe.scroll.scrollY + xe.scroll.overY
		if sx, sy := ps.scrolls(); sx || sy || xe.scroll.virt != nil {
			cx -= xe.scroll.scrollX
			cy -= xe.scroll.scrollY
			cw = max(cw, xe.scroll.contentW-l-r)
			ch = max(ch, xe.scroll.contentH-t-b)
		}
	}
	// The views it sticks in: the padding boxes of the containers around
	// it scrolling each way, or the window's.
	var vx, vy nodeID
	a := p
	for ; vx == 0 || vy == 0; a = e.n(a).parent {
		sx, sy := e.style(a).scrolls()
		if vx == 0 && sx {
			vx = a
		}
		if vy == 0 && sy {
			vy = a
		}
		if e.n(a).parent == 0 {
			break
		}
	}
	if vx == 0 {
		vx = a
	}
	if vy == 0 {
		vy = a
	}
	bx, by := e.absRect(vx), e.absRect(vy)
	_, xr, _, xl := e.style(vx).borders()
	yt, _, yb, _ := e.style(vy).borders()
	v0x, v1x := bx.X+xl, bx.X+bx.W-xr
	v0y, v1y := by.Y+yt, by.Y+by.H-yb
	top, tok := st.Top.Resolve(max(v1y-v0y, 0))
	right, rok := st.Right.Resolve(max(v1x-v0x, 0))
	bottom, bok := st.Bottom.Resolve(max(v1y-v0y, 0))
	left, lok := st.Left.Resolve(max(v1x-v0x, 0))
	var mt, mr, mb, ml float32
	if m := &st.Margin; m.IsSet() {
		mt, mr, mb, ml = noAuto(m.Top), noAuto(m.Right), noAuto(m.Bottom), noAuto(m.Left)
	}
	dy = stick(y, y+n.h, mt, mb, cy, cy+ch, v0y+top, v1y-bottom, tok, bok, false)
	dx = stick(x, x+n.w, ml, mr, cx, cx+cw, v0x+left, v1x-right, lok, rok, e.rtlAt(id))
	return dx, dy
}

// stick returns how far a box from lo to hi along an axis, with margins mlo
// and mhi, moves to keep it after from (when fromOK) and before to (when
// toOK), within its containing block from clo to chi: where both cannot
// hold, from wins, or to with toWins. As CSS says, its margins count only
// as far as they fit in the containing block.
func stick(lo, hi, mlo, mhi, clo, chi, from, to float32, fromOK, toOK, toWins bool) float32 {
	lo -= min(mlo, max(lo-clo, 0))
	hi += min(mhi, max(chi-hi, 0))
	var d float32
	toStart := func() {
		if fromOK && lo+d < from {
			d = min(from-lo, max(d, chi-hi))
		}
	}
	toEnd := func() {
		if toOK && hi+d > to {
			d = max(to-hi, min(d, clo-lo))
		}
	}
	if toWins {
		toStart()
		toEnd()
	} else {
		toEnd()
		toStart()
	}
	return d
}
