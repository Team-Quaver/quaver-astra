package ui

import (
	"math"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// poseMatrix returns the pose p of an element whose box is r, moved by
// (dx, dy) more, as a map of window DIPs, and whether it moves anything.
func poseMatrix(p *style.Transform, r Rect, dx, dy float32) (scene.Affine, bool) {
	tx := p.X + p.XPercent/100*r.W + dx
	ty := p.Y + p.YPercent/100*r.H + dy
	s := p.Scale
	if s == 0 {
		s = 1
	}
	sx, sy := s, s
	if p.ScaleX != 0 {
		sx *= p.ScaleX
	}
	if p.ScaleY != 0 {
		sy *= p.ScaleY
	}
	plain := sx == 1 && sy == 1 && p.Rotate == 0 && p.SkewX == 0 && p.SkewY == 0 && !p.Is3D()
	if plain {
		if tx == 0 && ty == 0 {
			return scene.Affine{}, false
		}
		return scene.Translation(tx, ty), true
	}
	ox, oy := r.X+r.W/2, r.Y+r.H/2
	if x, ok := p.OriginX.Value(); ok {
		ox = r.X + x*r.W
	}
	if y, ok := p.OriginY.Value(); ok {
		oy = r.Y + y*r.H
	}
	m := scene.Rotation(p.Rotate)
	if p.SkewX != 0 || p.SkewY != 0 {
		kx, ky := math.Tan(float64(p.SkewX)*math.Pi/180), math.Tan(float64(p.SkewY)*math.Pi/180)
		m = m.Mul(scene.Matrix(1, float32(ky), float32(kx), 1, 0, 0))
	}
	if sx != 1 || sy != 1 {
		m = m.Mul(scene.Scaling(sx, sy))
	}
	if p.Is3D() {
		m = pose3D(p, m)
	}
	m = scene.Translation(ox+tx, oy+ty).Mul(m).Mul(scene.Translation(-ox, -oy))
	return m, true
}

// pose3D returns m, a map of the plane around the element's origin, turned
// and moved in 3D by p and seen in its perspective, as CSS's
// perspective(), translateZ(), rotateY() and rotateX() in that order from
// the viewer, flattened into the plane as a projective map: a plane all
// behind the viewer shows nothing (a singular map). Of the 4×4 transform,
// as the plane has z = 0 and its z is not shown, only the rows and columns
// of x, y and w count.
func pose3D(p *style.Transform, m scene.Affine) scene.Affine {
	sy, cy := sincosDeg(p.RotateY)
	sx, cx := sincosDeg(p.RotateX)
	var k float64
	if p.Perspective > 0 {
		k = -1 / float64(p.Perspective)
		if cy == 0 || cx == 0 {
			// Edge-on, a line, which the map's translations would
			// round into one of no width that has an inverse.
			return scene.Affine{Set: true}
		}
	}
	// q, by rows of x, y and w, has 0 where the plane's z and w are 0.
	q0, q1, q4, q6, q7, q8 := cy, sy*sx, cx, -k*sy, k*cy*sx, k*float64(p.Z)+1
	a, b, c, d, x, y := 1.0, 0.0, 0.0, 1.0, 0.0, 0.0
	if m.Set {
		a, b, c, d, x, y = float64(m.A), float64(m.B), float64(m.C), float64(m.D), float64(m.X), float64(m.Y)
	}
	f := [9]float64{
		q0*a + q1*b, q0*c + q1*d, q0*x + q1*y,
		q4 * b, q4 * d, q4 * y,
		q6*a + q7*b, q6*c + q7*d, q6*x + q7*y + q8,
	}
	w := f[8]
	if w == 0 || math.IsNaN(w) || w < 0 && f[6] == 0 && f[7] == 0 {
		return scene.Affine{Set: true}
	}
	behind := w < 0
	w = math.Abs(w)
	v := [8]float64{f[0], f[3], f[1], f[4], f[2], f[5], f[6], f[7]}
	for i := range v {
		v[i] /= w
		if math.IsInf(v[i], 0) || math.IsNaN(v[i]) {
			return scene.Affine{Set: true}
		}
	}
	r := scene.Projective(float32(v[0]), float32(v[1]), float32(v[2]), float32(v[3]), float32(v[4]), float32(v[5]), float32(v[6]), float32(v[7]))
	if behind {
		if !r.Perspective() {
			return scene.Affine{Set: true}
		}
		r.Behind = true
	}
	return r
}

// sincosDeg returns the sine and the cosine of deg degrees, exact at
// whole quarter turns, as scene.Rotation turns: a plane turned edge-on is
// a line, which nothing is under, not one a rounding error wide.
func sincosDeg(deg float32) (sin, cos float64) {
	switch math.Remainder(float64(deg), 360) {
	case 0:
		return 0, 1
	case 90:
		return 1, 0
	case -90:
		return -1, 0
	case 180, -180:
		return 0, -1
	}
	return math.Sincos(float64(deg) * math.Pi / 180)
}
