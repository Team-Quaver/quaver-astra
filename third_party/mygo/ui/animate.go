package ui

import (
	"time"

	"github.com/egoist/mygo/internal/scene"
)

// What a drawing that moves needs of the painter: the frame's time, a
// frame after this one, the desktop's wish for less motion, and
// transforms of what it paints. Spinners drawn with Draw (plugins/loading)
// move this way, painting again frame after frame without running a
// binding or laying anything out.

// AnimationFrame paints the element whose Draw function paints again in
// the next frame, as a drawing that moves with Now: call it from Draw in
// every frame while the drawing moves. An element out of view is not
// painted, so it asks for none until it comes back into view.
func (p *Painter) AnimationFrame() {
	if p.at != 0 && !p.copying {
		p.e.again = append(p.e.again, movingRef{p.at, p.e.n(p.at).gen})
		p.e.frameAhead()
	}
}

// RepaintAfter paints the element whose Draw function paints again d
// from now, for a drawing that changes then and not before, as a clock
// showing minutes, a spinner stepping 8 times a second or a caret that
// blinks: unless something else paints it sooner, that frame paints it
// alone, running no binding and laying nothing out. Call it from Draw
// each time it paints, for the next change; the earliest of the times
// asked for in one painting wins. An element out of view is not painted,
// so it asks for none until it comes back into view. For a drawing that
// moves in every frame, AnimationFrame or AnimationFrameRate.
//
//	ui.Box().Draw(func(p *ui.Painter, r ui.Rect) {
//		now := p.Now()
//		app.drawClock(p, r, now)
//		p.RepaintAfter(now.Truncate(time.Minute).Add(time.Minute).Sub(now))
//	})
//
// Tests move the time with Tester.Advance.
func (p *Painter) RepaintAfter(d time.Duration) {
	if p.at == 0 || p.copying {
		return
	}
	e := p.e
	rt, _ := e.repaints.(*repaintTimers)
	if rt == nil {
		rt = &repaintTimers{due: map[nodeID]repaintTimer{}}
		e.repaints = rt
	}
	id, gen := p.at, e.n(p.at).gen
	at := e.time().Add(max(d, 0))
	if t, ok := rt.due[id]; ok {
		if t.gen == gen && !at.Before(t.at) {
			return // a timer paints it as soon already
		}
		t.cancel()
	}
	cancel := e.schedule(at.Sub(e.clock()), func() {
		delete(rt.due, id)
		if e.alive(id, gen) {
			e.mark(id, dirtyPaint)
		}
	})
	rt.due[id] = repaintTimer{gen: gen, at: at, cancel: cancel}
}

// repaintTimers are the timers of the drawings that asked to paint again
// later (RepaintAfter), by element: an *repaintTimers on the engine, made
// by the first of them.
type repaintTimers struct{ due map[nodeID]repaintTimer }

type repaintTimer struct {
	gen    uint32
	at     time.Time
	cancel func()
}

// Now returns the time of the frame being painted.
func (p *Painter) Now() time.Time {
	if p.e.now.IsZero() {
		return p.e.clock()
	}
	return p.e.now
}

// ReduceMotion reports whether the desktop asks for less motion, where a
// drawing that moves rests.
func (p *Painter) ReduceMotion() bool { return p.e.reduceMotion }

// Matrix is a projective transform of the plane, in DIPs: (x, y) goes to
// ((A·x + C·y + X)/w, (B·x + D·y + Y)/w), where w = G·x + H·y + 1. The
// zero Matrix collapses the plane; Identity changes nothing. G and H, 0
// for affine transforms, show a plane turned in 3D in perspective.
type Matrix struct {
	A, B, C, D, X, Y, G, H float32
}

// Identity is the Matrix that changes nothing.
var Identity = Matrix{A: 1, D: 1}

// Then returns m, then n.
func (m Matrix) Then(n Matrix) Matrix {
	// n·m, as 3×3 matrices of rows (A C X), (B D Y), (G H 1), divided
	// back to a last element of 1.
	a := [9]float32{m.A, m.C, m.X, m.B, m.D, m.Y, m.G, m.H, 1}
	b := [9]float32{n.A, n.C, n.X, n.B, n.D, n.Y, n.G, n.H, 1}
	var r [9]float32
	for i := range 3 {
		for j := range 3 {
			r[3*i+j] = b[3*i]*a[j] + b[3*i+1]*a[3+j] + b[3*i+2]*a[6+j]
		}
	}
	k := r[8]
	if k == 0 {
		return Matrix{}
	}
	return Matrix{A: r[0] / k, C: r[1] / k, X: r[2] / k, B: r[3] / k, D: r[4] / k, Y: r[5] / k, G: r[6] / k, H: r[7] / k}
}

// scene returns m in device pixels, at scale pixels a DIP.
func (m Matrix) scene(scale float32) scene.Affine {
	return scene.Projective(m.A, m.B, m.C, m.D, m.X*scale, m.Y*scale, m.G/scale, m.H/scale)
}

// Transform paints what fn paints through m, as an element's Pose moves
// what it paints: fills, borders, texts, paths and images. Rectangles keep
// their edges on whole pixels before they are transformed.
func (p *Painter) Transform(m Matrix, fn func()) {
	xf, clip := p.xf, p.clip
	t := m.scene(p.scale)
	if !t.Set {
		t = scene.Affine{A: 1, D: 1, Set: true}
	}
	if _, _, ok := t.Translation(); ok {
		scene.FoldTranslations() // renderers draw it as what doesn't move
	}
	p.xf = p.xf.Mul(t)
	p.clip = posedClip(p.clip, m.scene(1))
	defer func() { p.xf, p.clip = xf, clip }()
	fn()
}
