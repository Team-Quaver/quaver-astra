package ui

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// Shared elements (Transition.Match): an element with a Match appearing
// where one with an equal Match showed in the frame before comes from
// that one's box and colors. The window notes, after each frame, where
// the elements with a Match showed; only apps with a Match note anything.
//
// With Fly, it flies there, as Keynote's Magic Move: it goes from that
// one's look too (its corners, opacity, text color and pose), over the
// rest of its layer, the window's content or its overlay, out of the
// clips of the elements around it, where it takes the pointer (lifted).
// The other, flying too, goes with it, fading out under it, rather than
// as its Exit says: held as it leaves, or where the elements around it
// leave, it follows the box of the one that came from it (a follower).

// matchRec is where an element with a Match showed in a frame.
type matchRec struct {
	_   [0]func() // not comparable (motionState)
	id  nodeID
	gen uint32
	// box is where it showed in the window, under the poses of the
	// elements around it, but its own, which look has.
	box   Rect
	look  cstyle
	frame int
	fly   bool
	// text is what a text with a Morph showed (contentCode.shot), for a
	// text of its Match to morph from: a *morphShot, whose type apps
	// without a ContentTransition lack.
	text any
}

// matchTable is the window's elements with a Match.
type matchTable struct {
	recs  map[any]*matchRec
	nodes []movingRef
	// flying are the elements of a Match on their way with Fly, in the
	// order they set off; held are the elements left as the elements of
	// a Match they hold might fly with others (engine.holdForMatch),
	// until the frame lays out.
	flying []movingRef
	held   []movingRef
	order  []nodeID
}

// matchState is an element of a Match: coming from another's box, or,
// flying, the other going with it (lead), or one left while what it holds
// might fly with another (hold).
type matchState struct {
	from  matchRec
	start bool
	// morphs: its text's characters move from the other's, laid out at
	// its own size on the way.
	morphs bool
	// fly says it flies; look is what it comes from, k how far it went,
	// from 0 to 1, as the box moves; w0×h0 the size it is laid out at,
	// shown scaled, with ScaleContent; src is the element that goes with
	// it, srcMS that one's state.
	fly    bool
	look   cstyle
	k      *track
	w0, h0 float32
	// w1×h1 is the size the layout gives it, where it goes.
	w1, h1 float32
	scaled bool
	src    movingRef
	srcMS  *matchState
	// done says it got there.
	done bool
	// A follower: lead is the state of the element it goes with, at
	// leadRef, which it shows at alpha fading out (hidden, not at all,
	// as the characters of its text move instead).
	lead    *matchState
	leadRef movingRef
	alpha   float32
	hide    bool
	// hold says it was left, and stays unseen while followers holds go
	// with others.
	hold  bool
	holds []*matchState
}

// progress returns how far ms, flying, went: from 0 to 1.
func (ms *matchState) progress() float32 {
	if ms.k == nil {
		if ms.done {
			return 1
		}
		return 0
	}
	return max(0, min(float32(ms.k.value[0]), 1))
}

// The crossfade of an element flying, k of the way, with the one it came
// from: the element coming is opaque by half the way, and the other fades
// out over the second half, under it.
func fadeIn(k float32) float32 {
	t := max(0, min(k/0.5, 1)) - 1
	return float32(math.Sqrt(float64(1 - t*t)))
}

func fadeOut(k float32) float32 { return 1 - max(0, min((k-0.5)/0.45, 1)) }

// adjust shows over s what ms adds to the tracks of m: a follower's fade,
// the crossfade of one flying, and its corners as they show scaled.
func (ms *matchState) adjust(s *cstyle, m *motionState) {
	opacity := func() float32 {
		if o, ok := s.Opacity.Value(); ok {
			return o
		}
		return 1
	}
	switch {
	case ms.lead != nil:
		o := ms.alpha * fadeOut(ms.lead.progress())
		if ms.hide {
			o = 0
		}
		s.Opacity = style.Frac(o)
	case ms.hold:
		s.Opacity = style.Frac(0)
	default:
		if ms.k != nil && ms.srcMS != nil && !ms.srcMS.hide {
			s.Opacity = style.Frac(opacity() * fadeIn(ms.progress()))
		}
		if ms.scaled && ms.w0 > 0 && ms.h0 > 0 && m.tracks[propSize] != nil && m.w > 0 && m.h > 0 {
			// Its corners as round as they show, scaled.
			k := 2 / (m.w/ms.w0 + m.h/ms.h0)
			s.Radius *= k
			if s.Corners.IsSet() {
				r := s.radii()
				s.Corners = style.Round(r[0]*k, r[1]*k, r[2]*k, r[3]*k)
			}
		}
	}
}

// frameBefore returns the number of the last frame shown: stats.Frames
// between frames, and one less as a frame lays out and paints, which it
// counted already, as a List making rows as its items changed does.
func (e *engine) frameBefore() int {
	if e.counted {
		return e.stats.Frames - 1
	}
	return e.stats.Frames
}

// noteMatch has the window note where id, of match, shows after each
// frame.
func (e *engine) noteMatch(id nodeID) {
	t, _ := e.matches.(*matchTable)
	if t == nil {
		t = &matchTable{recs: map[any]*matchRec{}}
		e.matches = t
		e.afterFrame(func() { e.recordMatches(t) })
	}
	for _, r := range t.nodes {
		if r.id == id && r.gen == e.n(id).gen {
			return
		}
	}
	t.nodes = append(t.nodes, movingRef{id, e.n(id).gen})
}

// recordMatches notes where the elements with a Match showed.
func (e *engine) recordMatches(t *matchTable) {
	live := t.nodes[:0]
	for _, r := range t.nodes {
		n := e.n(r.id)
		if n.gen != r.gen || n.flags&flagRemoved != 0 {
			continue
		}
		live = append(live, r)
		tr := transitionOf(e.style(r.id))
		if tr == nil || tr.Match == nil || !n.laid || !e.shown(r.id) {
			continue
		}
		rec := t.recs[tr.Match]
		if rec == nil {
			rec = &matchRec{}
			t.recs[tr.Match] = rec
		}
		var shot any
		if x := e.ext[r.id]; x != nil && x.more.content != nil && x.more.content.morphs() {
			shot = x.more.content.shot(e, r.id, rec.text)
		}
		*rec = matchRec{id: r.id, gen: r.gen, box: e.matchBox(r.id), look: *e.paintStyle(r.id), frame: e.stats.Frames, fly: tr.Fly, text: shot}
	}
	t.nodes = live
	for k, rec := range t.recs {
		if rec.frame < e.stats.Frames-1 {
			delete(t.recs, k)
		}
	}
	t.flying = slices.DeleteFunc(t.flying, func(r movingRef) bool {
		ms := e.flight(r)
		return ms == nil || ms.done
	})
}

// shownRect returns the box id shows in, in window DIPs: where the layout
// put it, moved and sized by what its transitions show; a follower shows
// in the box of the element it goes with.
func (e *engine) shownRect(id nodeID) Rect {
	r := e.absRect(id)
	if e.n(id).flags&flagMoving != 0 {
		m := e.ext[id].more.motion
		if ms, _ := m.match.(*matchState); ms != nil && ms.lead != nil && e.alive(ms.leadRef.id, ms.leadRef.gen) {
			return e.shownRect(ms.leadRef.id)
		}
		r.X += m.dx
		r.Y += m.dy
		if m.tracks[propSize] != nil && m.match != nil {
			r.W, r.H = m.w, m.h
		}
	}
	return r
}

// matchBox returns shownRect of id under the poses of the elements
// around it, as the bounds they show it in: where an element of its
// Match comes from.
func (e *engine) matchBox(id nodeID) Rect {
	r := e.shownRect(id)
	if e.n(id).lifted {
		return r
	}
	for a := e.n(id).parent; a != 0; a = e.n(a).parent {
		if e.n(a).flags&(flagPosed|flagMoving) == 0 || e.n(a).kind == kindGroup {
			continue
		}
		if m, ok := e.matrixOf(a, e.absRect(a)); ok {
			b := m.Bounds(rectScene(r))
			r = Rect{b.X, b.Y, b.W, b.H}
		}
		if e.n(a).lifted {
			break
		}
	}
	return r
}

// matched reports whether id, being made with a Match, comes from where
// the element of its Match showed in the frame before: its tracks start
// as it is first laid out (matchStart).
func (e *engine) matched(id nodeID, b *cstyle, tr *Transition) bool {
	e.noteMatch(id)
	t, _ := e.matches.(*matchTable)
	rec := t.recs[tr.Match]
	if rec == nil || rec.frame != e.frameBefore() || rec.id == id && rec.gen == e.n(id).gen || e.reduceMotion {
		return false
	}
	m := e.motionOf(id)
	ms := &matchState{from: *rec, start: true, fly: tr.Fly}
	m.match = ms
	// Its text, if it morphs from the other's, is its own now.
	rec.text = nil
	e.n(id).flags |= flagEntering
	// What it comes from, as its box: flying, the other's look; else its
	// colors.
	look := *b
	if tr.Fly {
		look = rec.look
		// What only paints of the other, or lays out, it does not take.
		look.Transition, look.Enter, look.Exit = b.Transition, b.Enter, b.Exit
	} else {
		look.Background, look.BorderColor = rec.look.Background, rec.look.BorderColor
	}
	ms.look = look
	if tr.Fly {
		t.flying = append(t.flying, movingRef{id, e.n(id).gen})
		if rec.fly {
			// The other, left already, goes with it.
			if f := rec.id; e.alive(f, rec.gen) && !e.shown(f) && e.leaves(f) {
				e.goWith(f, id, ms)
			}
		}
	}
	if e.n(id).flags&flagMoving == 0 {
		e.startMoving(id, m)
	}
	return true
}

// rematch has the elements of a Match inside root, shown again (a page a
// Router kept), come from where the elements of their Match showed, as
// those just made do.
func (e *engine) rematch(root nodeID) {
	if e.matches == nil || e.reduceMotion || e.instant {
		return
	}
	var walk func(id nodeID)
	walk = func(id nodeID) {
		n := e.n(id)
		if n.flags&flagHidden != 0 {
			return
		}
		if tr := transitionOf(e.style(id)); tr != nil && tr.Match != nil && n.laid && n.flags&flagEntering == 0 {
			if e.matched(id, e.style(id), tr) {
				e.relayout(id)
			}
		}
		for c := n.first; c != 0; c = e.n(c).next {
			walk(c)
		}
	}
	walk(root)
}

// leaves reports whether id, shown in the frame before, leaves: itself,
// or with the elements around it, or held as it was left.
func (e *engine) leaves(id nodeID) bool {
	for a := id; a != 0; a = e.n(a).parent {
		if e.n(a).flags&(flagExiting|flagRemoved) != 0 {
			return e.n(a).flags&flagRemoved == 0
		}
	}
	return false
}

// flight returns the state of r, an element of a Match flying, nil once
// it is not.
func (e *engine) flight(r movingRef) *matchState {
	if !e.alive(r.id, r.gen) || e.n(r.id).flags&flagMoving == 0 {
		return nil
	}
	ms, _ := e.ext[r.id].more.motion.match.(*matchState)
	if ms == nil || !ms.fly || ms.lead != nil {
		return nil
	}
	return ms
}

// goWith has f, left, go with lead, of state ms, flying from where f
// showed: in its box, fading out under it, rather than as its Exit says.
func (e *engine) goWith(f, lead nodeID, ms *matchState) {
	fn := e.n(f)
	fm := e.motionOf(f)
	held, _ := fm.match.(*matchState)
	// As opaque as it showed: held, as its style says.
	shows := e.paintStyle(f)
	if held != nil && held.hold {
		shows = e.style(f)
	}
	alpha := float32(1)
	if o, ok := shows.Opacity.Value(); ok {
		alpha = o
	}
	// Not to its Exit: as it looked.
	fm.tracks = [propCount]*track{}
	fm.held = false
	fn.rstyle = e.styles.resolve(fn.style, fn.states(), e.styles.logical && e.rtlAt(f))
	if fn.flags&flagExiting == 0 {
		fn.flags |= flagExiting
		e.gone(f)
		if fn.parent != 0 {
			e.mark(fn.parent, dirtyLayout|dirtyPaint|dirtyAccess)
		}
	}
	fs := &matchState{lead: ms, leadRef: movingRef{lead, e.n(lead).gen}, alpha: alpha}
	if held != nil && held.hold {
		fs.holds = held.holds
	}
	fm.match = fs
	ms.src, ms.srcMS = movingRef{f, fn.gen}, fs
	fn.lifted = true
	e.hitDirty = true
	// The elements left around it, held, stay while it goes.
	for a := fn.parent; a != 0; a = e.n(a).parent {
		if x := e.ext[a]; x != nil && x.more.motion != nil {
			if hs, _ := x.more.motion.match.(*matchState); hs != nil && hs.hold {
				hs.holds = append(hs.holds, fs)
			}
		}
	}
	e.startMoving(f, fm)
}

// holdForMatch holds id, leaving without an Exit, if an element of a
// Match it holds, which flies, showed in the frame before: an element of
// its Match made in this frame may fly from it, and it with that one.
// Elements of a Match made already take it at once; the rest leave as
// the frame lays out if none did (dropHeld).
func (e *engine) holdForMatch(id nodeID) bool {
	t, _ := e.matches.(*matchTable)
	n := e.n(id)
	if t == nil || e.closed || e.instant || e.reduceMotion || !n.laid || n.flags&flagHidden != 0 || n.kind == kindGroup {
		return false
	}
	might := false
	for _, rec := range t.recs {
		if rec.fly && rec.frame == e.frameBefore() && e.alive(rec.id, rec.gen) && e.within(rec.id, id) {
			might = true
			break
		}
	}
	if !might {
		return false
	}
	n.flags |= flagExiting
	e.hitDirty = true
	e.gone(id)
	if n.parent != 0 {
		e.mark(n.parent, dirtyLayout|dirtyPaint|dirtyAccess)
	}
	m := e.motionOf(id)
	m.tracks = [propCount]*track{}
	m.match = &matchState{hold: true}
	e.startMoving(id, m)
	if len(t.held) == 0 {
		e.beforeLayout = append(e.beforeLayout, func() { e.dropHeld(t) })
	}
	t.held = append(t.held, movingRef{id, n.gen})
	e.claimLeaving(t, id)
	return true
}

// claimLeaving has the elements of a Match made in this frame, flying,
// take the elements they came from inside id, which leaves.
func (e *engine) claimLeaving(t *matchTable, id nodeID) {
	for _, r := range t.flying {
		ms := e.flight(r)
		if ms == nil || !ms.start || ms.srcMS != nil {
			continue
		}
		f := ms.from.id
		if !e.alive(f, ms.from.gen) || !ms.from.fly || !e.within(f, id) {
			continue
		}
		if rec := t.recs[transitionOf(e.style(r.id)).Match]; rec != nil && rec.id == f {
			e.goWith(f, r.id, ms)
		}
	}
}

// dropHeld lets the elements held go that no element of a Match took.
func (e *engine) dropHeld(t *matchTable) {
	for _, r := range t.held {
		if !e.alive(r.id, r.gen) {
			continue
		}
		ms, _ := e.ext[r.id].more.motion.match.(*matchState)
		if ms != nil && ms.hold && len(ms.holds) == 0 {
			e.remove(r.id)
		}
	}
	t.held = t.held[:0]
}

// landing reports whether the element of state ms flies, its look there.
func (ms *matchState) landing() bool {
	return ms.fly && ms.lead == nil && ms.k != nil && !ms.k.moving && !ms.k.pending
}

// leadK returns how far the element a follower goes with flew, nil for
// another.
func leadK(ms *matchState) *track {
	if ms.lead == nil {
		return nil
	}
	return ms.lead.k
}

// arrived reports whether the element the follower of state ms goes with
// got there, or flies no more.
func (e *engine) arrived(ms *matchState) bool {
	return ms.lead.done || e.flight(ms.leadRef) != ms.lead
}

// stepMatch reports whether the Match of id, of state ms, rests, its
// tracks moved to now.
func (e *engine) stepMatch(id nodeID, ms *matchState, now time.Time) bool {
	switch {
	case ms.lead != nil:
		return e.arrived(ms)
	case ms.hold:
		for _, f := range ms.holds {
			if !e.arrived(f) {
				return false
			}
		}
		return true
	}
	return ms.k == nil || !ms.k.moving && !ms.k.pending
}

// endMatch ends the way of id, of state ms, there.
func (e *engine) endMatch(id nodeID, m *motionState, ms *matchState) {
	m.match = nil
	ms.done = true
	if n := e.n(id); e.leaves(id) && (n.w != ms.w1 || n.h != ms.h1) {
		// There in what leaves around it, which lays out no more: at
		// the size it rests at, as it shows.
		e.arrange(id, ms.w1, ms.h1)
	}
	if e.n(id).lifted {
		e.n(id).lifted = false
		e.hitDirty = true
		e.n(id).painted = false
		e.markTree(id, dirtyPaint)
	}
}

// matchStart starts the Position and Size tracks of id, of a Match, laid
// out for the first time at w×h, from the box of the element it came
// from: the size it shows now; and its look's, with them.
func (e *engine) matchStart(id nodeID, m *motionState, tr *Transition, w, h float32) (float32, float32) {
	ms := m.match.(*matchState)
	ms.start = false
	ms.w1, ms.h1 = w, h
	r := e.absRect(id)
	now := e.clock()
	pos := &track{}
	pos.jump([]float64{float64(ms.from.box.X - r.X), float64(ms.from.box.Y - r.Y)}, now)
	pos.to([]float64{0, 0}, tr.Animation, now)
	m.tracks[propPosition] = pos
	size := &track{}
	size.jump([]float64{float64(ms.from.box.W), float64(ms.from.box.H)}, now)
	size.to([]float64{float64(w), float64(h)}, tr.Animation, now)
	m.tracks[propSize] = size
	// Its look from the other's, from now, as its box, turning the short
	// way round: the other's turns, by whole turns, within half a turn of
	// its own.
	look := ms.look
	to := &e.style(id).Pose
	look.Pose.Rotate = nearTurn(look.Pose.Rotate, to.Rotate)
	look.Pose.RotateX = nearTurn(look.Pose.RotateX, to.RotateX)
	look.Pose.RotateY = nearTurn(look.Pose.RotateY, to.RotateY)
	e.animate(id, &look, e.style(id), tr)
	if ms.fly {
		k := &track{}
		k.jump([]float64{0}, now)
		k.to([]float64{1}, tr.Animation, now)
		ms.k = k
		ms.scaled, ms.w0, ms.h0 = tr.ScaleContent, w, h
		e.n(id).lifted = true
		e.hitDirty = true
	}
	morphs := false
	if ms.from.text != nil {
		// A text with a Morph: its characters move from the other's,
		// which fade no more as it fades in, and which the other shows
		// no more.
		if x := e.ext[id]; x != nil && x.more.content != nil && x.more.content.matchFrom(e, id, ms.from.text) {
			morphs = true
			// Its characters move with its box, as its Match says.
			ct := &track{}
			ct.jump([]float64{0}, now)
			ct.to([]float64{1}, tr.Animation, now)
			m.tracks[propContent] = ct
			if tr.Fly {
				m.tracks[propOpacity] = nil
			}
			if fs := ms.srcMS; fs != nil {
				fs.hide = true
				if e.alive(ms.src.id, ms.src.gen) {
					e.n(ms.src.id).lifted = false
					e.hitDirty = true
					e.n(ms.src.id).painted = false
					e.ext[ms.src.id].more.motion.show(e.style(ms.src.id))
					e.markTree(ms.src.id, dirtyPaint)
				}
			}
		}
		ms.from.text = nil
	}
	ms.morphs = morphs
	e.startMoving(id, m)
	m.show(e.style(id))
	if tr.ScaleContent || morphs {
		// Laid out at its size: a morphing text's characters move to
		// where they show at rest, not wrapped in the box on its way.
		return w, h
	}
	return m.w, m.h
}

// followMatrix is movingMatrix for id, a follower, whose box in the
// window is r: shown scaled into the box of the element it goes with.
func (e *engine) followMatrix(id nodeID, ms *matchState, r Rect) (scene.Affine, bool) {
	to := e.shownRect(ms.leadRef.id)
	if r.W <= 0 || r.H <= 0 {
		return scene.Translation(to.X-r.X, to.Y-r.Y), true
	}
	a := scene.Translation(to.X, to.Y).Mul(scene.Scaling(to.W/r.W, to.H/r.H)).Mul(scene.Translation(-r.X, -r.Y))
	if st := e.paintStyle(id); st.posed() {
		if p, ok := e.poseOf(id, st, r, 0, 0); ok {
			a = a.Mul(p)
		}
	}
	return a, true
}

// lifter is what the window's matches do while elements fly: paint them
// over their layer, and find them under the pointer first.
type lifter interface {
	paintLifted(p *Painter, root nodeID)
	hitLifted(e *engine, root nodeID, p Point) nodeID
}

// lifted returns the elements flying over root, in the order they paint:
// those around others first, each over the element it came from.
func (t *matchTable) lifted(e *engine, root nodeID) []nodeID {
	t.order = t.order[:0]
	if len(t.flying) == 0 {
		return nil
	}
	depth := func(id nodeID) int {
		d := 0
		for a := e.n(id).parent; a != 0; a = e.n(a).parent {
			d++
		}
		return d
	}
	rootOf := func(id nodeID) nodeID {
		for e.n(id).parent != 0 {
			id = e.n(id).parent
		}
		return id
	}
	flying := slices.Clone(t.flying)
	flying = slices.DeleteFunc(flying, func(r movingRef) bool { ms := e.flight(r); return ms == nil || ms.done || ms.start })
	slices.SortStableFunc(flying, func(a, b movingRef) int { return depth(a.id) - depth(b.id) })
	for _, r := range flying {
		ms := e.flight(r)
		if s := ms.src; ms.srcMS != nil && !ms.srcMS.hide && e.alive(s.id, s.gen) && e.n(s.id).lifted && rootOf(s.id) == root {
			t.order = append(t.order, s.id)
		}
		if e.n(r.id).lifted && rootOf(r.id) == root {
			t.order = append(t.order, r.id)
		}
	}
	return t.order
}

// liftedFrom returns where the box of id's flow parent is in the window,
// which a lifted id paints and is found from.
func (e *engine) liftedFrom(id nodeID) (float32, float32) {
	r, n := e.absRect(id), e.n(id)
	ox, oy := r.X-n.x, r.Y-n.y
	if x := e.ext[id]; x != nil && x.more.motion != nil {
		if ms, _ := x.more.motion.match.(*matchState); ms != nil && ms.lead != nil && e.alive(ms.leadRef.id, ms.leadRef.gen) {
			// Going with another, it sits on the pixels as that one does at
			// rest, so that their text crossfades glyph on glyph: its
			// matrix (followMatrix) takes it the rest of the way.
			rest := e.absRect(ms.leadRef.id)
			ox -= pixelsLeft(r.X, rest.X, e.scale)
			oy -= pixelsLeft(r.Y, rest.Y, e.scale)
		}
	}
	return ox, oy
}

// pixelsLeft returns what is left of the way from rest to pos, s pixels
// a DIP, once moved by whole device pixels.
func pixelsLeft(pos, rest, s float32) float32 {
	if s <= 0 {
		return 0
	}
	d := (pos - rest) * s
	return (d - float32(math.Round(float64(d)))) / s
}

// paintLifted paints the elements flying over root, as the copy of an
// element dragged paints: in the window's clip, faded only as the
// elements leaving around them fade, and in the theme of the Themed
// around them.
func (t *matchTable) paintLifted(p *Painter, root nodeID) {
	e := p.e
	for _, id := range t.lifted(e, root) {
		hidden := false
		fade := float32(1)
		for a := e.n(id).parent; a != 0; a = e.n(a).parent {
			an := e.n(a)
			if an.flags&flagHidden != 0 || e.style(a).Invisible {
				hidden = true
				break
			}
			if an.flags&flagExiting == 0 || an.lifted {
				continue
			}
			if x := e.ext[a]; x != nil && x.more.motion != nil && x.more.motion.match != nil {
				continue // held, or going with another
			}
			if o, ok := e.paintStyle(a).Opacity.Value(); ok {
				fade *= o
			}
		}
		if hidden || fade <= 0 {
			continue
		}
		ox, oy := e.liftedFrom(id)
		savedOp, savedClip, savedXF, savedLift := p.opacity, p.clip, p.xf, p.lift
		p.opacity, p.clip, p.xf, p.lift = fade, Rect{0, 0, e.width, e.height}, scene.Affine{}, id
		e.withTheme(id, func() { p.node(id, ox, oy, [3]int32{}, [3]int32{}, false) })
		p.opacity, p.clip, p.xf, p.lift = savedOp, savedClip, savedXF, savedLift
	}
}

// hitLifted returns the element flying over root at p that takes the
// pointer, 0 for none.
func (t *matchTable) hitLifted(e *engine, root nodeID, p Point) nodeID {
	order := t.lifted(e, root)
	for i := len(order) - 1; i >= 0; i-- {
		id := order[i]
		ox, oy := e.liftedFrom(id)
		e.hitLift = id
		h := e.hitIn(id, p, ox, oy)
		e.hitLift = 0
		if h != 0 {
			return h
		}
	}
	return 0
}

// nearTurn returns deg, by whole turns, within half a turn of to: the
// same turn, which a turn from it to to takes the short way round.
func nearTurn(deg, to float32) float32 {
	d := math.Mod(float64(deg-to), 360)
	if d > 180 {
		d -= 360
	} else if d < -180 {
		d += 360
	}
	return to + float32(d)
}
