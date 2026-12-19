package ui

import (
	"math"
	"slices"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/egoist/mygo/internal/scene"
	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
)

// TransformsValue is what Transforms takes: transforms, or a function,
// signal or memo of them.
type TransformsValue interface {
	[]style.Transform | func() []style.Transform | *Signal[[]style.Transform] | *Memo[[]style.Transform]
}

var transformsOps = [2]sa.Op{
	{Name: "Transforms", Unit: sa.UTransforms, Decode: func(d unsafe.Pointer, x style.Attr) {
		_, _, p := sa.Words(x)
		sa.Put(d, sa.OffTransforms, sa.UTransforms, (*[]style.Transform)(p))
	}},
	{Name: "Transforms", Kind: sa.KindReactive, Bind: sa.BindEval, Unit: sa.UTransforms, Eval: func(d unsafe.Pointer, x style.Attr) {
		a, _, p := sa.Words(x)
		l := sa.Read[[]style.Transform](sa.Src(a), p)
		sa.Put(d, sa.OffTransforms, sa.UTransforms, &l)
	}},
}

// Transforms moves, turns, slants and scales the element and what is
// inside it where it paints, and where the pointer finds it, by each
// Transform of the list in turn, around its Origin: each acts on what
// those before it made, as transforms composed one after another do, in
// 2D or in 3D. A Transform in the list is a pose of its own, which moves,
// then turns, slants and scales, as s.Pose does; the next one starts from
// there. So a list can say what a Pose cannot, as a turn about a point
// the element was moved to first, or a perspective seen before a turn:
//
//	// Turned 45 degrees, then moved 100 DIPs along the screen's x.
//	ui.Transforms([]s.Transform{{Rotate: 45}, {X: 100}})
//	// A card swinging on its left edge, seen from 600 DIPs.
//	s.Of(s.Origin(0, 0.5), ui.Transforms([]s.Transform{{Perspective: 600}, {RotateY: -40}}))
//
// The Pose of the element, and its X, Y, Scale and the others, act after
// the list. A Transition with Pose animates a list to another step by
// step, the shorter made longer with Transforms that do nothing, as CSS
// interpolates the functions of its transform. An empty list takes away
// the Transforms of the attributes before it.
func Transforms[V TransformsValue](v V) style.Attr {
	linkTransforms()
	switch x := any(v).(type) {
	case []style.Transform:
		l := slices.Clone(x)
		if l == nil {
			l = []style.Transform{}
		}
		return sa.Make(&transformsOps[0], 0, 0, unsafe.Pointer(&l))
	case func() []style.Transform:
		return sa.Make(&transformsOps[1], uint64(sa.SrcFunc), 0, sa.FuncPtr(x))
	case *Signal[[]style.Transform]:
		return sa.Make(&transformsOps[1], uint64(sa.SrcSignal), 0, unsafe.Pointer(x))
	case *Memo[[]style.Transform]:
		return sa.Make(&transformsOps[1], uint64(sa.SrcMemo), 0, unsafe.Pointer(x))
	}
	panic("unreachable")
}

// transformsCode is what moves elements by their Transforms, published by
// the first call of Transforms: apps without them link none of it.
type transformsCode struct {
	matrix   func(st *cstyle, r Rect) (scene.Affine, bool)
	faceAway func(list []style.Transform) bool
	mix      func(buf, a, b []style.Transform, k float32) []style.Transform
	animate  func(e *engine, id nodeID, mp **motionState, a, b *cstyle, anim Animation, now time.Time) bool
}

var transformsLinked atomic.Pointer[transformsCode]

func linkTransforms() {
	if transformsLinked.Load() == nil {
		transformsLinked.Store(&transformsCode{
			matrix:   transformsMatrix,
			faceAway: func(l []style.Transform) bool { return listMatrix(l, 1, 1).facesAway() },
			mix:      mixTransforms,
			animate:  (*engine).animateTransforms,
		})
	}
}

// mat4 is a transform in 3D, by rows, of (x, y, z, 1).
type mat4 [16]float64

func identity4() mat4 { return mat4{0: 1, 5: 1, 10: 1, 15: 1} }

// mul returns a·b: b acts first.
func (a mat4) mul(b mat4) mat4 {
	var p mat4
	for i := range 4 {
		for j := range 4 {
			p[4*i+j] = a[4*i]*b[j] + a[4*i+1]*b[4+j] + a[4*i+2]*b[8+j] + a[4*i+3]*b[12+j]
		}
	}
	return p
}

func translation4(x, y, z float64) mat4 {
	m := identity4()
	m[3], m[7], m[11] = x, y, z
	return m
}

// stepMatrix returns t, a Transform of a list (Transforms), as a map
// of the plane of an element w×h around its origin at 0: as poseMatrix
// poses, it moves, sees in perspective, moves toward the viewer, turns
// around y and x, then around z, slants and scales, the last acting
// first.
func stepMatrix(t *style.Transform, w, h float32) mat4 {
	m := translation4(float64(t.X+t.XPercent/100*w), float64(t.Y+t.YPercent/100*h), 0)
	if t.Perspective > 0 {
		p := identity4()
		p[14] = -1 / float64(t.Perspective)
		m = m.mul(p)
	}
	if t.Z != 0 {
		m = m.mul(translation4(0, 0, float64(t.Z)))
	}
	if t.RotateY != 0 {
		s, c := sincosDeg(t.RotateY)
		r := identity4()
		r[0], r[2], r[8], r[10] = c, s, -s, c
		m = m.mul(r)
	}
	if t.RotateX != 0 {
		s, c := sincosDeg(t.RotateX)
		r := identity4()
		r[5], r[6], r[9], r[10] = c, -s, s, c
		m = m.mul(r)
	}
	if t.Rotate != 0 {
		s, c := sincosDeg(t.Rotate)
		r := identity4()
		r[0], r[1], r[4], r[5] = c, -s, s, c
		m = m.mul(r)
	}
	if t.SkewX != 0 || t.SkewY != 0 {
		k := identity4()
		k[1], k[4] = math.Tan(float64(t.SkewX)*math.Pi/180), math.Tan(float64(t.SkewY)*math.Pi/180)
		m = m.mul(k)
	}
	sx, sy := float64(t.Scale), float64(t.Scale)
	if sx == 0 {
		sx, sy = 1, 1
	}
	if t.ScaleX != 0 {
		sx *= float64(t.ScaleX)
	}
	if t.ScaleY != 0 {
		sy *= float64(t.ScaleY)
	}
	if sx != 1 || sy != 1 {
		s := identity4()
		s[0], s[5] = sx, sy
		m = m.mul(s)
	}
	return m
}

// listMatrix returns the transforms of a list composed in their order,
// the first acting first, around the element's origin at 0.
func listMatrix(list []style.Transform, w, h float32) mat4 {
	m := identity4()
	for i := range list {
		m = stepMatrix(&list[i], w, h).mul(m)
	}
	return m
}

// flat returns what m makes of its plane, z = 0, seen from the front, as
// a map of the plane: one that shows nothing where all of it is behind
// the viewer, or edge-on.
func (m mat4) flat() scene.Affine {
	// k is the origin's divisor, its sign kept (scene.Affine.Behind).
	// Negative, the origin is behind the viewer, though what the plane
	// shows around it may be in front.
	k := m[15]
	if k == 0 || math.IsNaN(k) || k < 0 && m[12] == 0 && m[13] == 0 {
		return scene.Affine{Set: true}
	}
	behind := k < 0
	k = math.Abs(k)
	v := [8]float64{m[0] / k, m[4] / k, m[1] / k, m[5] / k, m[3] / k, m[7] / k, m[12] / k, m[13] / k}
	for _, n := range v {
		if math.IsInf(n, 0) || math.IsNaN(n) {
			return scene.Affine{Set: true}
		}
	}
	// a c x / b d y / g h 1, which has no inverse edge-on: a line.
	if det := v[0]*(v[3]-v[5]*v[7]) - v[2]*(v[1]-v[5]*v[6]) + v[4]*(v[1]*v[7]-v[3]*v[6]); det == 0 {
		return scene.Affine{Set: true}
	}
	a := scene.Projective(float32(v[0]), float32(v[1]), float32(v[2]), float32(v[3]), float32(v[4]), float32(v[5]), float32(v[6]), float32(v[7]))
	if behind {
		if !a.Perspective() {
			return scene.Affine{Set: true}
		}
		a.Behind = true
	}
	return a
}

// facesAway reports whether m turns the front of its plane, which faces
// the viewer, away: whether its normal, by the inverse transpose of m,
// points away.
func (m mat4) facesAway() bool {
	det3 := func(r0, r1, r2, c0, c1, c2 int) float64 {
		a := func(r, c int) float64 { return m[4*r+c] }
		return a(r0, c0)*(a(r1, c1)*a(r2, c2)-a(r1, c2)*a(r2, c1)) -
			a(r0, c1)*(a(r1, c0)*a(r2, c2)-a(r1, c2)*a(r2, c0)) +
			a(r0, c2)*(a(r1, c0)*a(r2, c1)-a(r1, c1)*a(r2, c0))
	}
	// The determinant, along the last column; the inverse's entry at row
	// and column 2 is the cofactor there over it.
	det := -m[3]*det3(1, 2, 3, 0, 1, 2) + m[7]*det3(0, 2, 3, 0, 1, 2) - m[11]*det3(0, 1, 3, 0, 1, 2) + m[15]*det3(0, 1, 2, 0, 1, 2)
	if det == 0 {
		return false
	}
	return det3(0, 1, 3, 0, 1, 3)*det < 0
}

// poseUnitsMask1 covers all Pose and Transforms units (UPoseX..UTransforms,
// all in set[1]).
const poseUnitsMask1 = uint64(1)<<(sa.UPoseX-64) | uint64(1)<<(sa.UPoseY-64) | uint64(1)<<(sa.UPoseXPercent-64) |
	uint64(1)<<(sa.UPoseYPercent-64) | uint64(1)<<(sa.UPoseScale-64) | uint64(1)<<(sa.UPoseRotate-64) |
	uint64(1)<<(sa.UPoseOriginX-64) | uint64(1)<<(sa.UPoseOriginY-64) | uint64(1)<<(sa.UPoseScaleX-64) |
	uint64(1)<<(sa.UPoseScaleY-64) | uint64(1)<<(sa.UPoseSkewX-64) | uint64(1)<<(sa.UPoseSkewY-64) |
	uint64(1)<<(sa.UPoseRotateX-64) | uint64(1)<<(sa.UPoseRotateY-64) | uint64(1)<<(sa.UPoseZ-64) |
	uint64(1)<<(sa.UPosePerspective-64) | uint64(1)<<(sa.UTransforms-64)

// posed reports whether the style moves the element where it paints: a
// Pose, or Transforms.
func (s *cstyle) posed() bool {
	if s.set[1]&poseUnitsMask1 == 0 {
		return false
	}
	return s.Transforms != nil || s.Pose != (style.Transform{})
}

// transformsMatrix returns the Transforms of st, of an element whose box
// in the window is r, as a map of window DIPs around its origin, and
// whether it moves anything.
func transformsMatrix(st *cstyle, r Rect) (scene.Affine, bool) {
	if st.Transforms == nil || len(*st.Transforms) == 0 {
		return scene.Affine{}, false
	}
	ox, oy := r.X+r.W/2, r.Y+r.H/2
	if x, ok := st.Pose.OriginX.Value(); ok {
		ox = r.X + x*r.W
	}
	if y, ok := st.Pose.OriginY.Value(); ok {
		oy = r.Y + y*r.H
	}
	m := listMatrix(*st.Transforms, r.W, r.H).flat()
	if !m.Set {
		return scene.Affine{}, false
	}
	return scene.Translation(ox, oy).Mul(m).Mul(scene.Translation(-ox, -oy)), true
}

// transformsFaceAway reports whether the Transforms of st turn the
// element's back to the viewer.
func transformsFaceAway(st *cstyle) bool {
	if st.Transforms == nil || len(*st.Transforms) == 0 {
		return false
	}
	tc := transformsLinked.Load()
	return tc != nil && tc.faceAway(*st.Transforms)
}

// transformMix is a list of Transforms on its way to another.
type transformMix struct {
	from, to, shown []style.Transform
}

// mixTransforms appends the Transforms k of the way from a to b to buf,
// each with the one at its place in the other, the shorter list made
// longer with Transforms that do nothing.
func mixTransforms(buf, a, b []style.Transform, k float32) []style.Transform {
	one := func(v float32) float32 {
		if v == 0 {
			return 1
		}
		return v
	}
	for i := range max(len(a), len(b)) {
		var x, y style.Transform
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		t := style.Transform{
			X: lerp(x.X, y.X, k), Y: lerp(x.Y, y.Y, k), XPercent: lerp(x.XPercent, y.XPercent, k), YPercent: lerp(x.YPercent, y.YPercent, k),
			Scale: lerp(one(x.Scale), one(y.Scale), k), Rotate: lerp(x.Rotate, y.Rotate, k),
			ScaleX: lerp(one(x.ScaleX), one(y.ScaleX), k), ScaleY: lerp(one(x.ScaleY), one(y.ScaleY), k),
			SkewX: lerp(x.SkewX, y.SkewX, k), SkewY: lerp(x.SkewY, y.SkewY, k),
			RotateX: lerp(x.RotateX, y.RotateX, k), RotateY: lerp(x.RotateY, y.RotateY, k), Z: lerp(x.Z, y.Z, k),
			// The distance it is seen from does not move: the target's,
			// or the one it had.
			Perspective: y.Perspective,
		}
		if t.Perspective == 0 {
			t.Perspective = x.Perspective
		}
		buf = append(buf, t)
	}
	return buf
}

// animateTransforms starts the Transforms of id going from a's, or from
// what they show on their way, to b's, step by step (mixTransforms). It
// reports whether they move.
func (e *engine) animateTransforms(id nodeID, mp **motionState, a, b *cstyle, anim Animation, now time.Time) bool {
	m := *mp
	var t *track
	if m != nil {
		t = m.tracks[propTransforms]
	}
	var to []style.Transform
	if b.Transforms != nil {
		to = *b.Transforms
	}
	var from []style.Transform
	switch {
	case t != nil && m.transforms != nil:
		if slices.Equal(to, m.transforms.to) {
			return false
		}
		from = mixTransforms(nil, m.transforms.from, m.transforms.to, float32(t.value[0]))
	case a != nil && a.Transforms != nil:
		from = *a.Transforms
	case a != nil:
	default:
		return false
	}
	if slices.Equal(from, to) || e.reduceMotion {
		if m != nil {
			m.tracks[propTransforms] = nil
		}
		return false
	}
	if m == nil {
		m = e.motionOf(id)
		*mp = m
	}
	if m.transforms == nil {
		m.transforms = &transformMix{}
	}
	m.transforms.from, m.transforms.to = from, slices.Clone(to)
	fresh := t == nil
	t = &track{}
	t.jump([]float64{0}, now)
	m.tracks[propTransforms] = t
	t.to([]float64{1}, anim, now)
	if fresh && !e.inFrame {
		t.latchStart(e.frameInterval())
	}
	return true
}
