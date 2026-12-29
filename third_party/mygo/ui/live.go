package ui

import (
	"math"
	"unsafe"

	"github.com/egoist/mygo/internal/reactive"
	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
)

// Paint-time values: an element's pose and opacity given apart from its
// style's (LivePose, LiveOpacity). Changing one makes no style: it goes
// straight into what the element paints (its motion state's style, as a
// transition's tracks do), marks it to paint again and moves its pose
// for hit testing and assistive technology, laying nothing out. An
// animated value given so tells the elements itself as it moves, running
// no binding; a function, signal or memo runs one small binding that
// sets the value, and no style.
//
// The engine reaches this code through engine.relive, set by the first
// element given such a value, and the attributes' ops, which only these
// constructors name: apps without link none of it.

// OpacityValue is what LiveOpacity takes: a fraction, a function, signal
// or memo giving one, or an animated value, which the element then
// follows as it moves.
type OpacityValue interface {
	~float32 | ~float64 | func() float32 | *Signal[float32] | *Memo[float32] | *Animated
}

// PoseValue is what LivePose takes: a pose, a function, signal or memo
// giving one, or an AnimatedPose of animated values, which the element
// then follows as they move.
type PoseValue interface {
	style.Transform | func() style.Transform | *Signal[style.Transform] | *Memo[style.Transform] | AnimatedPose
}

// AnimatedPose is a pose whose parts are animated values, for LivePose:
// the element follows them as they move, running no binding. A nil part
// moves nothing.
//
//	x := ui.NewAnimated(0, ui.Snappy)
//	ui.Box().Style(card, ui.LivePose(ui.AnimatedPose{X: x}))
type AnimatedPose struct {
	X, Y, Scale, Rotate *Animated
}

// srcAnimated says a live attribute's value is an animated value (or
// AnimatedPose), past the reactive sources; 0 says a constant.
const srcAnimated sa.Src = 1 << 8

var (
	liveOpacityOp = sa.Op{Name: "LiveOpacity", Kind: sa.KindLive, Bind: func(h sa.Host, id, gen uint32, x style.Attr) {
		mountOpacity(hostElement(h, id, gen), x)
	}}
	livePoseOp = sa.Op{Name: "LivePose", Kind: sa.KindLive, Bind: func(h sa.Host, id, gen uint32, x style.Attr) {
		mountPose(hostElement(h, id, gen), x)
	}}
)

// The parts of a live value an animated value sets.
const (
	liveOpacity = iota
	liveX
	liveY
	liveScale
	liveRotate
)

// liveState is the paint-time Pose and Opacity of a node.
type liveValues struct {
	// pose and opacity are the values given; posed and faded say that
	// the node has them.
	pose         style.Transform
	opacity      float32
	posed, faded bool
	// basePose and baseOpacity are what the node's style, or its
	// transition's tracks, show, which the values go over.
	basePose    style.Transform
	baseOpacity style.Fraction
}

// show puts the values over s, what the node shows without them,
// keeping what s shows for the frames that change only the values.
func (l *liveValues) show(s *cstyle) {
	l.basePose, l.baseOpacity = s.Pose, s.Opacity
	l.apply(s)
}

// apply puts the values over the base in s.
func (l *liveValues) apply(s *cstyle) {
	if l.posed {
		s.Pose = overPose(l.basePose, l.pose)
		sa.Mark(s.p(), sa.UPoseX)
	}
	if l.faded {
		o := float32(1)
		if b, ok := l.baseOpacity.Value(); ok {
			o = b
		}
		s.Opacity = style.Frac(o * l.opacity)
	}
}

// overPose returns the pose p over the pose base, part by part:
// translations and angles add, scales multiply, and p's origin and
// perspective, when it has them, replace base's.
func overPose(base, p style.Transform) style.Transform {
	if p == (style.Transform{}) {
		return base
	}
	scale := func(a, b float32) float32 {
		if a == 0 {
			return b
		}
		if b == 0 {
			return a
		}
		return a * b
	}
	r := base
	r.X += p.X
	r.Y += p.Y
	r.XPercent += p.XPercent
	r.YPercent += p.YPercent
	r.Scale = scale(base.Scale, p.Scale)
	r.ScaleX = scale(base.ScaleX, p.ScaleX)
	r.ScaleY = scale(base.ScaleY, p.ScaleY)
	r.Rotate += p.Rotate
	r.SkewX += p.SkewX
	r.SkewY += p.SkewY
	r.RotateX += p.RotateX
	r.RotateY += p.RotateY
	r.Z += p.Z
	if _, ok := p.OriginX.Value(); ok {
		r.OriginX = p.OriginX
	}
	if _, ok := p.OriginY.Value(); ok {
		r.OriginY = p.OriginY
	}
	if p.Perspective != 0 {
		r.Perspective = p.Perspective
	}
	return r
}

// LiveOpacity fades the element and what is inside it by v, times its
// style's Opacity, at paint: changing it restyles nothing and lays
// nothing out. An animated value fades it as it moves without running a
// binding, and a function, signal or memo runs one that only sets the
// opacity:
//
//	pulse := ui.Keyframes(frames, ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true})
//	ui.Box().Style(card, ui.LiveOpacity(pulse))
//
// Under Reduce Motion an animated value goes to its targets at once,
// unless its Animation or KeyframeOptions say NonMotion, as a fade's
// should. Give it once per element, out of states (Hover, When) and
// bundles of When.
func LiveOpacity[V OpacityValue](v V) style.Attr {
	// A number is told apart by a nil *V, which boxes nothing: a constant
	// opacity allocates nothing.
	switch any((*V)(nil)).(type) {
	case *float32:
		return sa.Make(&liveOpacityOp, 0, uint64(math.Float32bits(*(*float32)(unsafe.Pointer(&v)))), nil)
	case *float64:
		return sa.Make(&liveOpacityOp, 0, uint64(math.Float32bits(float32(*(*float64)(unsafe.Pointer(&v))))), nil)
	}
	switch x := any(v).(type) {
	case *Animated:
		return sa.Make(&liveOpacityOp, uint64(srcAnimated), 0, unsafe.Pointer(x))
	case func() float32:
		return sa.Make(&liveOpacityOp, uint64(sa.SrcFunc), 0, sa.FuncPtr(x))
	case *Signal[float32]:
		return sa.Make(&liveOpacityOp, uint64(sa.SrcSignal), 0, unsafe.Pointer(x))
	case *Memo[float32]:
		return sa.Make(&liveOpacityOp, uint64(sa.SrcMemo), 0, unsafe.Pointer(x))
	}
	return sa.Make(&liveOpacityOp, 0, uint64(math.Float32bits(float32(anyFloat(v)))), nil)
}

// mountOpacity gives the element el the opacity of x, a LiveOpacity.
func mountOpacity(el Element, x style.Attr) {
	id := el.node()
	e := el.c.e
	l := e.liveOf(id)
	l.faded, l.opacity = true, 1
	a, b, p := sa.Words(x)
	switch src := sa.Src(a); src {
	case srcAnimated:
		(*Animated)(p).paintTo(e, id, liveOpacity)
	case 0:
		e.setLive(id, liveOpacity, math.Float32frombits(uint32(b)))
	default:
		reactive.Bind(func() float32 { return sa.Read[float32](src, p) }, func(o float32) {
			if el.node() != 0 {
				e.setLive(id, liveOpacity, o)
			}
		})
	}
}

// LivePose moves, scales and turns the element and what is inside it by
// v, over its style's Pose, at paint: changing it restyles nothing and
// lays nothing out, and hit testing and assistive technology find the
// element where it shows. Its translations and angles add to the
// style's, its scales multiply the style's, and its origin and
// perspective, when set, replace the style's, so that a transition of
// the style's pose, as an Enter, still plays. An AnimatedPose moves it
// with animated values without running a binding, and a function, signal
// or memo runs one that only sets the pose:
//
//	x := ui.NewAnimated(0, ui.Snappy)
//	ui.Box().Style(card, ui.LivePose(ui.AnimatedPose{X: x}))
//	ui.Box().Style(card, ui.LivePose(func() s.Transform { return s.Transform{X: x.Get(), Rotate: angle.Get()} }))
//
// Under Reduce Motion animated values go to their targets at once. Give
// it once per element, out of states (Hover, When) and bundles of When.
func LivePose[V PoseValue](v V) style.Attr {
	// The structs are told apart by a nil *V, which boxes nothing: each
	// is copied to the heap once, not boxed as well.
	switch any((*V)(nil)).(type) {
	case *AnimatedPose:
		x := *(*AnimatedPose)(unsafe.Pointer(&v))
		return sa.Make(&livePoseOp, uint64(srcAnimated), 0, unsafe.Pointer(&x))
	case *style.Transform:
		x := *(*style.Transform)(unsafe.Pointer(&v))
		return sa.Make(&livePoseOp, 0, 0, unsafe.Pointer(&x))
	}
	switch x := any(v).(type) {
	case func() style.Transform:
		return sa.Make(&livePoseOp, uint64(sa.SrcFunc), 0, sa.FuncPtr(x))
	case *Signal[style.Transform]:
		return sa.Make(&livePoseOp, uint64(sa.SrcSignal), 0, unsafe.Pointer(x))
	case *Memo[style.Transform]:
		return sa.Make(&livePoseOp, uint64(sa.SrcMemo), 0, unsafe.Pointer(x))
	}
	panic("unreachable")
}

// mountPose gives the element el the pose of x, a LivePose.
func mountPose(el Element, x style.Attr) {
	id := el.node()
	e := el.c.e
	l := e.liveOf(id)
	if !l.posed {
		l.posed = true
		e.n(id).flags |= flagPosed
		e.hitDirty = true
		// Posed, it may reach out of its ancestors' boxes: hit testing
		// looks for it there.
		e.overflowUp(id)
	}
	a, _, p := sa.Words(x)
	switch src := sa.Src(a); src {
	case srcAnimated:
		ap := (*AnimatedPose)(p)
		for part, a := range [...]*Animated{liveX: ap.X, liveY: ap.Y, liveScale: ap.Scale, liveRotate: ap.Rotate} {
			if a != nil {
				a.paintTo(e, id, part)
			}
		}
	case 0:
		e.setLivePose(id, *(*style.Transform)(p))
	default:
		reactive.Bind(func() style.Transform { return sa.Read[style.Transform](src, p) }, func(t style.Transform) {
			if el.node() != 0 {
				e.setLivePose(id, t)
			}
		})
	}
}

// liveOf returns the paint-time values of id, made on first use.
func (e *engine) liveOf(id nodeID) *liveValues {
	m := e.motionOf(id)
	if m.live == nil {
		m.live = &liveValues{opacity: 1}
		if e.relive == nil {
			e.relive = relive
		}
		n := e.n(id)
		n.live = true
		if n.flags&flagMoving == 0 {
			relive(e, id, e.style(id))
		}
	}
	return m.live
}

// relive shows the paint-time values of id over st, its resolved style,
// as that changes while its transition's tracks do not move it.
func relive(e *engine, id nodeID, st *cstyle) {
	m := e.ext[id].more.motion
	m.style = *st
	m.live.show(&m.style)
}

// setLive sets a part of id's paint-time values to v.
func (e *engine) setLive(id nodeID, part int, v float32) {
	l := e.ext[id].more.motion.live
	p := &l.pose
	var at *float32
	switch part {
	case liveOpacity:
		at = &l.opacity
	case liveX:
		at = &p.X
	case liveY:
		at = &p.Y
	case liveScale:
		at = &p.Scale
	case liveRotate:
		at = &p.Rotate
	}
	if *at == v {
		return
	}
	*at = v
	e.liveChanged(id)
}

// setLivePose sets id's paint-time pose to p.
func (e *engine) setLivePose(id nodeID, p style.Transform) {
	l := e.ext[id].more.motion.live
	if l.pose == p {
		return
	}
	l.pose = p
	e.liveChanged(id)
}

// liveChanged shows what id's paint-time values changed to: it paints
// anew, with what is inside it, as a change of its style's pose or
// opacity has it do, and lays out nothing.
func (e *engine) liveChanged(id nodeID) {
	m := e.ext[id].more.motion
	if e.n(id).flags&flagMoving == 0 {
		m.live.apply(&m.style)
	}
	// Moving, its tracks show it in the frame (engine.tick), with the
	// values over them.
	e.moved++
	e.repose(id)
}

// liveRef is a part of a node's paint-time values that an animated value
// sets.
type liveRef struct {
	id   nodeID
	gen  uint32
	part uint8
}

// paintTo has x set part of the paint-time values of id as it moves,
// from now on.
func (x *Animated) paintTo(e *engine, id nodeID, part int) {
	if x.e != e {
		panic("ui: an animated value painting an element of another window")
	}
	if x.painted == nil {
		x.painted = x.tellElements
	}
	if len(x.refs) == cap(x.refs) {
		// Room made from the elements gone, before the list grows.
		x.refs = x.alive()
	}
	x.refs = append(x.refs, liveRef{id, e.n(id).gen, uint8(part)})
	e.setLive(id, part, x.val.Peek())
}

// tellElements sets the parts of the elements x paints to v.
func (x *Animated) tellElements(v float32) {
	e := x.e
	gone := false
	for _, r := range x.refs {
		n := e.n(r.id)
		if n.gen != r.gen || n.flags&flagRemoved != 0 {
			gone = true
			continue
		}
		e.setLive(r.id, int(r.part), v)
	}
	if gone {
		x.refs = x.alive()
	}
}

// alive returns the refs of x whose elements are still in the window,
// in x.refs' storage.
func (x *Animated) alive() []liveRef {
	e := x.e
	kept := x.refs[:0]
	for _, r := range x.refs {
		if int(r.id) < len(e.nodes) {
			if n := e.n(r.id); n.gen == r.gen && n.flags&flagRemoved == 0 {
				kept = append(kept, r)
			}
		}
	}
	clear(x.refs[len(kept):])
	return kept
}
