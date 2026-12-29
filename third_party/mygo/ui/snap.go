package ui

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
)

// Scroll snapping: a scroll container that comes to rest at the places
// the elements in it mark (Element.ScrollSnap, s.SnapAlign).

// snapSettle is how long a touchpad, a finger or a thumb of a scroll bar
// leaves a container that snaps before its scrolling has settled: the
// momentum of a touchpad's fling comes on at once, and the platforms do
// not all tell when the fingers lift.
const snapSettle = 150 * time.Millisecond

// snapAnimation is how a container that snaps glides to rest: a spring,
// so that a notch of a wheel on the way turns it smoothly toward the next
// place.
var snapAnimation = Animation{Spring: SpringOptions{Duration: 400 * time.Millisecond}}

// ScrollSnap makes the element, a scroll container (ScrollView, a List,
// an element whose Overflow scrolls), come to rest at the places the
// elements in it mark with s.SnapAlign, as CSS's scroll-snap-type,
// on the axes it scrolls:
//
//   - a touchpad, its momentum after a fling, a finger on a touchscreen
//     and a thumb of a scroll bar glide on to the nearest place once
//     they have settled or are let go;
//   - a notch of a wheel and a press on a scroll bar's track go to the
//     next place that way, past where it was.
//
// A place lines an element up with the container's content box, inside
// its padding, so that the first of a strip of cards rests where it
// starts. An element larger than the view rests anywhere it fills it.
// Resting at an element, the container stays at it as the layout moves
// it, as when the window resizes. Where the app scrolls the container
// (ScrollTo, a ScrollState), it stays. An element scrolled into view
// (ScrollIntoView, the focus) lines up at its place, or at the place of
// the element around it that marks one. The scrolling keys go on to the
// next place that way, as a wheel's notch. While the desktop asks for
// less motion, it rests at once. 0 stops snapping.
//
//	ui.Row().ScrollSnap(s.SnapMandatory).Style(s.Overflow(s.ScrollX), s.Gap(12)).Children(func() {
//		for _, card := range cards {
//			cardView(card).Style(s.SnapAlign(s.Start))
//		}
//	})
func (el Element) ScrollSnap(mode style.Snap) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	if mode > style.SnapPaged {
		panic("ui: ScrollSnap takes 0, SnapMandatory, SnapProximity or SnapPaged")
	}
	e := el.c.e
	xe := e.x(id)
	if mode == 0 {
		if xe.scroll.snap != nil {
			xe.scroll.snap.halt(e)
			xe.scrollOf().snap = nil
		}
		return el
	}
	if xe.scroll.snap == nil {
		xe.scrollOf().snap = &snapState{fresh: true}
		sn, _ := e.snap.(*snapper)
		if sn == nil {
			sn = &snapper{e: e}
			e.snap = sn
		}
		sn.ids = append(sn.ids, movingRef{id, e.n(id).gen})
	}
	xe.scroll.snap.mandatory = mode != style.SnapProximity
	xe.scroll.snap.paged = mode == style.SnapPaged
	e.mark(id, dirtyLayout|dirtyPaint)
	return el
}

// snapEngine is what the engine asks of scroll snapping: an interface,
// set by ScrollSnap, so that apps that do not snap link none of it.
type snapEngine interface {
	// laid keeps the containers that snap at the places they rest at, as
	// the frame laid them out.
	laid()
	// notch scrolls container id by (dx, dy) as a notch of a wheel does,
	// to the next place that way, and reports whether it took them: it
	// snaps on an axis they scroll.
	notch(id nodeID, dx, dy float32) bool
	// scrolled tells that the user scrolled container id freely: it
	// glides to the nearest place once that settled.
	scrolled(id nodeID)
	// lifted tells that a finger lifted from container id at (vx, vy)
	// DIPs a second, the way its offsets go, and reports whether it took
	// it: one that snaps paged glides to its next place itself, with no
	// fling.
	lifted(id nodeID, vx, vy float32) bool
	// halt stops container id where it is: the app scrolled it.
	halt(id nodeID)
	// reveal scrolls container id, which scrolling to (x, y) shows
	// element el, so that the element around el marking a place of it
	// lines up there, as a says, and returns where it scrolls to; ok
	// reports whether it did: id snaps, and such an element is in it.
	reveal(id, el nodeID, x, y float32, a []Animation) (tx, ty float32, ok bool)
}

// snapper is the window's scroll snapping: the containers that snap.
type snapper struct {
	e   *engine
	ids []movingRef
	// gliding says a glide of its own is scrolling, which does not halt
	// it as the app's do.
	gliding bool
	// arranged is the engine's count of arranged nodes as the places were
	// last found: they move only as the layout arranges nodes.
	arranged int
}

// snapState is where a container that snaps rests: the places on each
// axis, from its last layout, and how it goes to one.
type snapState struct {
	mandatory, fresh, paged bool
	// x and y are the places, as offsets of the container (scrollOffset).
	x, y []snapArea
	view [2]float32
	// glide is its glide to the places of to, rest the places it rests
	// at, horizontally and vertically.
	glide    *track
	to, rest [2]snapRef
	// settle cancels the wait for the user's scrolling to settle.
	settle func()
}

// snapRef is an element whose place a container rests at.
type snapRef struct {
	id  nodeID
	gen uint32
}

// snapArea is the place of element id on an axis: the offsets from lo to
// hi, which are the same but for an element larger than the view.
type snapArea struct {
	lo, hi float32
	ref    snapRef
}

// snapEps is how near offsets are to be the same place.
const snapEps = 0.5

func (s *snapper) of(id nodeID) *snapState {
	if x := s.e.ext[id]; x != nil {
		return x.scroll.snap
	}
	return nil
}

func (s *snapper) laid() {
	e := s.e
	moved := e.stats.Arranged != s.arranged
	s.arranged = e.stats.Arranged
	kept := s.ids[:0]
	for _, r := range s.ids {
		sn := s.of(r.id)
		if !e.alive(r.id, r.gen) || sn == nil {
			continue
		}
		kept = append(kept, r)
		if sn.glide != nil {
			sn.glided(e, r.id)
		}
		if !moved && !sn.fresh || sn.glide != nil || sn.settle != nil || s.held(r.id) {
			continue
		}
		sn.places(e, r.id)
		x, y := e.scrollPlace(r.id)
		tx, rx := sn.keep(e, sn.x, x, sn.rest[0], sn.fresh)
		ty, ry := sn.keep(e, sn.y, y, sn.rest[1], sn.fresh)
		sn.rest, sn.fresh = [2]snapRef{rx, ry}, false
		if tx != x || ty != y {
			s.gliding = true
			e.scrollTo(r.id, tx, ty, nil)
			s.gliding = false
			if virtualList(e.x(r.id)) != nil {
				// Its rows are placed anew where it scrolled to.
				e.layout()
			}
		}
	}
	clear(s.ids[len(kept):])
	s.ids = kept
}

// held reports whether the user holds container id: by the thumb of its
// scroll bar, or a finger.
func (s *snapper) held(id nodeID) bool {
	e := s.e
	if e.barDrag.id == id {
		return true
	}
	return e.touch != nil && e.touch.holds(id)
}

func (s *snapper) notch(id nodeID, dx, dy float32) bool {
	sn := s.of(id)
	if sn == nil {
		return false
	}
	e := s.e
	sx, sy := e.style(id).scrolls()
	if !sx {
		dx = 0
	}
	if !sy {
		dy = 0
	}
	sn.places(e, id)
	if !(dx != 0 && len(sn.x) > 0 || dy != 0 && len(sn.y) > 0) {
		return false
	}
	e.cancelQueuedScroll(id)
	sn.stopSettling()
	fx, fy := e.scrollPlace(id)
	mx, my := e.scrollMax(id)
	refs := sn.rest
	if sn.glide != nil && sn.gliding(e, id) {
		fx, fy = float32(sn.glide.target[0]), float32(sn.glide.target[1])
		refs = sn.to
	}
	tx, ty := fx, fy
	if at := max(0, min(fx+dx, mx)); dx != 0 && at != fx {
		tx, refs[0] = sn.land(sn.x, fx, at, sn.view[0], true, refs[0])
	}
	if at := max(0, min(fy+dy, my)); dy != 0 && at != fy {
		ty, refs[1] = sn.land(sn.y, fy, at, sn.view[1], true, refs[1])
	}
	if abs32(tx-fx) < snapEps && abs32(ty-fy) < snapEps {
		return true
	}
	s.glideTo(id, sn, tx, ty, refs)
	return true
}

func (s *snapper) scrolled(id nodeID) {
	sn := s.of(id)
	if sn == nil {
		return
	}
	sn.glide, sn.rest = nil, [2]snapRef{}
	sn.stopSettling()
	sn.settle = s.e.schedule(snapSettle, func() { s.settled(id) })
}

// settled glides container id to the nearest place, its scrolling
// settled.
func (s *snapper) settled(id nodeID) {
	sn := s.of(id)
	if sn == nil {
		return
	}
	sn.settle = nil
	e := s.e
	if s.held(id) {
		sn.settle = e.schedule(snapSettle, func() { s.settled(id) })
		return
	}
	sn.places(e, id)
	x, y := e.scrollPlace(id)
	tx, rx := sn.land(sn.x, x, x, sn.view[0], false, snapRef{})
	ty, ry := sn.land(sn.y, y, y, sn.view[1], false, snapRef{})
	if abs32(tx-x) < snapEps && abs32(ty-y) < snapEps {
		sn.rest = [2]snapRef{rx, ry}
		return
	}
	s.glideTo(id, sn, tx, ty, [2]snapRef{rx, ry})
}

// lifted has a container that snaps paged go to the place the finger
// threw it toward, as Android's PagerSnapHelper and Flutter's PageView
// do: a finger lifted faster than a fling's least speed goes on to the
// next place its way, and a slower one settles at the nearest.
func (s *snapper) lifted(id nodeID, vx, vy float32) bool {
	sn := s.of(id)
	if sn == nil || !sn.paged {
		return false
	}
	e := s.e
	sn.places(e, id)
	e.cancelQueuedScroll(id)
	sn.stopSettling()
	flick := float32(androidMinFling)
	if e.touchCfg.MinFling > 0 {
		flick = float32(e.touchCfg.MinFling)
	}
	x, y := e.scrollPlace(id)
	tx, rx := pagedPlace(sn.x, x, vx, flick)
	ty, ry := pagedPlace(sn.y, y, vy, flick)
	if abs32(tx-x) < snapEps && abs32(ty-y) < snapEps {
		sn.rest = [2]snapRef{rx, ry}
		return true
	}
	s.glideTo(id, sn, tx, ty, [2]snapRef{rx, ry})
	return true
}

// pagedPlace returns where on an axis with places areas a finger lifted
// at offset at, going v DIPs a second, rests: the first place past at on
// its way when it goes faster than flick, else the nearest.
func pagedPlace(areas []snapArea, at, v, flick float32) (float32, snapRef) {
	if len(areas) == 0 {
		return at, snapRef{}
	}
	if abs32(v) > flick {
		dir := float32(math.Copysign(1, float64(v)))
		if p, ref, ok := nearestSnap(areas, at, at+2*snapEps*dir, true); ok {
			return p, ref
		}
	}
	p, ref, _ := nearestSnap(areas, at, at, false)
	return p, ref
}

func (s *snapper) halt(id nodeID) {
	if s.gliding {
		return
	}
	if sn := s.of(id); sn != nil {
		sn.halt(s.e)
	}
}

func (s *snapper) reveal(id, el nodeID, x, y float32, a []Animation) (float32, float32, bool) {
	sn := s.of(id)
	if sn == nil {
		return x, y, false
	}
	e := s.e
	// The innermost element around el that marks a place of the
	// container: those inside another scroll container are its own.
	mark := nodeID(0)
	for n := el; n != id && n != 0; n = e.n(n).parent {
		if cx, cy := e.style(n).scrolls(); n != el && (cx || cy) {
			mark = 0
		}
		if ax, ay := snapAligns(e.style(n)); mark == 0 && (ax != 0 || ay != 0) {
			mark = n
		}
	}
	if mark == 0 {
		return x, y, false
	}
	sn.places(e, id)
	ref := snapRef{mark, e.n(mark).gen}
	var refs [2]snapRef
	for _, ar := range sn.x {
		if ar.ref == ref {
			x, refs[0] = max(ar.lo, min(x, ar.hi)), ref
		}
	}
	for _, ar := range sn.y {
		if ar.ref == ref {
			y, refs[1] = max(ar.lo, min(y, ar.hi)), ref
		}
	}
	if refs[0].id == 0 && refs[1].id == 0 {
		return x, y, false
	}
	sn.stopSettling()
	if len(a) == 0 {
		s.gliding = true
		e.scrollTo(id, x, y, nil)
		s.gliding = false
		sn.glide, sn.rest = nil, refs
		return x, y, true
	}
	s.glideWith(id, sn, x, y, refs, a[0])
	return x, y, true
}

// glideTo sends container id to rest at (x, y), the places of refs.
func (s *snapper) glideTo(id nodeID, sn *snapState, x, y float32, refs [2]snapRef) {
	s.glideWith(id, sn, x, y, refs, snapAnimation)
}

// glideWith sends container id to rest at (x, y), the places of refs,
// gliding as a says.
func (s *snapper) glideWith(id nodeID, sn *snapState, x, y float32, refs [2]snapRef, a Animation) {
	e := s.e
	s.gliding = true
	e.scrollTo(id, x, y, []Animation{a})
	s.gliding = false
	sn.glide, sn.to, sn.rest = nil, refs, [2]snapRef{}
	if m := e.ext[id].more.motion; m != nil && m.tracks[propScroll] != nil {
		sn.glide = m.tracks[propScroll]
		return
	}
	// At once, as the desktop asks for less motion.
	sn.rest = refs
}

func (sn *snapState) halt(e *engine) {
	sn.glide, sn.rest = nil, [2]snapRef{}
	sn.stopSettling()
}

func (sn *snapState) stopSettling() {
	if sn.settle != nil {
		sn.settle()
		sn.settle = nil
	}
}

// gliding reports whether its glide is on its way.
func (sn *snapState) gliding(e *engine, id nodeID) bool {
	m := e.ext[id].more.motion
	return e.n(id).flags&flagMoving != 0 && m != nil && m.tracks[propScroll] == sn.glide
}

// glided ends a glide that ended: at the places it went to, or, stopped
// on its way by the user, at none.
func (sn *snapState) glided(e *engine, id nodeID) {
	if sn.gliding(e, id) {
		return
	}
	if !sn.glide.moving && !sn.glide.pending {
		sn.rest = sn.to
	}
	sn.glide = nil
}

// scrollPlace returns how far id scrolls its content: a virtual list's
// rows as far down as its view shows them.
func (e *engine) scrollPlace(id nodeID) (x, y float32) {
	return e.scrollOffset(e.x(id))
}

// scrollMax returns as far as id scrolls on each axis.
func (e *engine) scrollMax(id nodeID) (x, y float32) {
	_, _, mx, my, _ := e.scrollLimits(id)
	return mx, my
}

// places finds the places of container id, as it is laid out.
func (sn *snapState) places(e *engine, id nodeID) {
	st := e.style(id)
	sx, sy := st.scrolls()
	l, t, r, b := st.edges()
	n := e.n(id)
	sn.x, sn.y = sn.x[:0], sn.y[:0]
	sn.view = [2]float32{max(n.w-l-r, 0), max(n.h-t-b, 0)}
	box := e.absRect(id)
	ox, oy := e.scrollPlace(id)
	mx, my := e.scrollMax(id)
	// The content box's origin, as offsets of the container.
	x0, y0 := box.X-ox+l, box.Y-oy+t
	rtl := e.rtlAt(id)
	var walk func(p nodeID)
	walk = func(p nodeID) {
		for c := e.n(p).first; c != 0; c = e.n(c).next {
			cn := e.n(c)
			if cn.flags&(flagHidden|flagRemoved|flagExiting) != 0 {
				continue
			}
			if cn.kind == kindGroup {
				walk(c)
				continue
			}
			cs := e.style(c)
			if cs.outOfFlow() {
				// What is absolute in the container does not scroll.
				continue
			}
			if ax, ay := snapAligns(cs); ax != 0 || ay != 0 {
				cb := e.absRect(c)
				ref := snapRef{c, cn.gen}
				if ax != 0 && sx {
					lo, hi := cb.X-x0, cb.X+cb.W-x0-sn.view[0]
					if rtl {
						// Start is its right.
						switch ax {
						case style.Start:
							ax = style.End
						case style.End:
							ax = style.Start
						}
					}
					sn.x = append(sn.x, snapAt(lo, hi, ax, mx, ref))
				}
				if ay != 0 && sy {
					sn.y = append(sn.y, snapAt(cb.Y-y0, cb.Y+cb.H-y0-sn.view[1], ay, my, ref))
				}
			}
			if cx, cy := cs.scrolls(); cx || cy || cn.kind == kindText {
				// What scrolls in it rests in it.
				continue
			}
			walk(c)
		}
	}
	walk(id)
}

// snapAligns returns how an element lines up with the container around
// it on each axis, 0 where it marks no place.
func snapAligns(s *cstyle) (x, y style.Alignment) {
	x, y = s.SnapAlign, s.SnapAlign
	if s.SnapAlignX != 0 {
		x = s.SnapAlignX
	}
	if s.SnapAlignY != 0 {
		y = s.SnapAlignY
	}
	ok := func(a style.Alignment) style.Alignment {
		if a == style.Start || a == style.Center || a == style.End {
			return a
		}
		return 0
	}
	return ok(x), ok(y)
}

// snapAt returns the place of an element whose left or top lines up with
// the view's at offset lo and its right or bottom at hi, aligned as a,
// within the offsets to mx.
func snapAt(lo, hi float32, a style.Alignment, mx float32, ref snapRef) snapArea {
	if hi < lo {
		// Smaller than the view: one place.
		p := (lo + hi) / 2
		switch a {
		case style.Start:
			p = lo
		case style.End:
			p = hi
		}
		lo, hi = p, p
	}
	return snapArea{lo: max(0, min(lo, mx)), hi: max(0, min(hi, mx)), ref: ref}
}

// keep returns where on an axis with places areas a container at offset
// at rests, at element ref: within its place, or, where ref is gone or
// none, at the place it is at. Where it is at none, a container that must
// rest at one goes to the nearest when it rested at an element gone, or
// when nearest asks.
func (sn *snapState) keep(e *engine, areas []snapArea, at float32, ref snapRef, nearest bool) (float32, snapRef) {
	if ref.id != 0 {
		for _, a := range areas {
			if a.ref == ref {
				return max(a.lo, min(at, a.hi)), ref
			}
		}
	}
	p, near, ok := nearestSnap(areas, at, at, false)
	switch {
	case ok && abs32(p-at) < snapEps:
		// At a place already, as where the app scrolled to one.
		return at, near
	case ok && sn.mandatory && (ref.id != 0 || nearest):
		return p, near
	}
	return at, snapRef{}
}

// nearestSnap returns the place nearest offset at among areas, and the
// element whose it is; toward, past from on the way to at only.
func nearestSnap(areas []snapArea, from, at float32, toward bool) (p float32, ref snapRef, ok bool) {
	dir := float32(0)
	if toward {
		dir = float32(math.Copysign(1, float64(at-from)))
	}
	best := float32(math.Inf(1))
	for _, a := range areas {
		q := max(a.lo, min(at, a.hi))
		if dir != 0 && (q-from)*dir <= snapEps {
			continue
		}
		if d := abs32(q - at); d < best {
			best, p, ref, ok = d, q, a.ref, true
		}
	}
	return p, ref, ok
}

// land returns where on an axis with places areas a container scrolled
// from from to at rests, and the element whose place it is: was where
// nothing is past from toward at, of a container that must rest at a
// place.
func (sn *snapState) land(areas []snapArea, from, at, view float32, toward bool, was snapRef) (float32, snapRef) {
	if len(areas) == 0 {
		return at, snapRef{}
	}
	p, ref, ok := nearestSnap(areas, from, at, toward)
	switch {
	case !ok && sn.mandatory:
		return from, was
	case !ok, !sn.mandatory && abs32(p-at) > view/3:
		return at, snapRef{}
	}
	return p, ref
}
