package ui

import (
	"math"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/text"
)

// Text and kept layers (Cache, an opacity's group) under a pose or a
// Painter.Transform that draws them larger or smaller rasterize at the
// size they show at, rather than at the window's scale, stretched: their
// glyphs, and the layers' bitmaps, are made for the pixels they cover on
// screen, and the transform left to them only turns, skews or moves them,
// as Chromium rasterizes a layer at its ideal contents scale and
// osu!framework's BufferedContainer draws anew on scale. That scale is the
// transform's largest stretch around the text, or the layer, as its
// derivative there tells (transformScale).
//
// At rest, they rasterize at that scale itself. While it changes from
// frame to frame, as an animation scales them, they rasterize at the
// scale's bucket instead, the step of scaleSteps an octave at or above
// it, so that an animation rasterizes each glyph a few times, not once a
// frame, and leaves the atlas a few sizes of it: the glyphs, drawn as
// large or a little smaller (by 9% at most), stay as sharp. The frame in
// which the scale stops changing asks for one more, which draws them at
// the scale itself (scaleWatch). A text's baselines lie on the frame's
// whole pixels at rest, and where the scale puts them while it changes;
// they go from one to the other by settleStep a frame, the frames after
// the scale stops asking for more until they are there (settle).

// scaleSteps is how many buckets an octave of scales has: 2^(1/8) apart,
// about 9%, so that a glyph rasterized at its bucket shows at least 92% of
// that size, and an animation from 1 to 1.6 rasterizes it at 6 sizes.
const scaleSteps = 8

// Raster scales stay between minRasterScale and maxRasterScale of the
// window's, and glyphs within maxGlyphEm pixels an em, beyond which the
// transform scales what they rasterize as before.
const (
	minRasterScale = 1.0 / 8
	maxRasterScale = 8
	maxGlyphEm     = 512
)

// scaleSlack is how close to a bucket, in steps, a scale rasterizes at
// that bucket rather than the one above it: within rounding.
const scaleSlack = 0.05

// transformScale returns by how much m draws larger around (x, y), in the
// space m maps from: its derivative's largest stretch there, the factor
// of a uniform scale, the larger of two. A projective map's derivative
// changes from point to point; at a point behind the viewer it tells
// nothing, and the result is 1.
func transformScale(m scene.Affine, x, y float32) float32 {
	if !m.Set {
		return 1
	}
	a, b, c, d := float64(m.A), float64(m.B), float64(m.C), float64(m.D)
	if m.Perspective() {
		w := float64(m.W(x, y))
		if w <= 1e-6 {
			return 1
		}
		px := (a*float64(x) + c*float64(y) + float64(m.X)) / w
		py := (b*float64(x) + d*float64(y) + float64(m.Y)) / w
		g, h := float64(m.G), float64(m.H)
		a, b, c, d = (a-px*g)/w, (b-py*g)/w, (c-px*h)/w, (d-py*h)/w
	}
	// The largest singular value of [a c; b d].
	sq := a*a + b*b + c*c + d*d
	det := a*d - b*c
	k := math.Sqrt((sq + math.Sqrt(max(sq*sq-4*det*det, 0))) / 2)
	if math.IsNaN(k) || math.IsInf(k, 0) || k <= 0 {
		return 1
	}
	return float32(k)
}

// poseScale is transformScale of the painter's transform m at (x, y)
// without the stretches of content past its end it is inside
// (Painter.stretch): one scrolled past its end stretches what is
// rasterized already, rather than rasterizing it again at each step of
// the stretch, while a zoom inside keeps its own scale.
func (p *Painter) poseScale(m scene.Affine, x, y float32) float32 {
	k := transformScale(m, x, y)
	if p.stretch > 1 {
		k /= p.stretch
	}
	return k
}

// scaleBucket returns the bucket of scale k: the step of scaleSteps an
// octave at or just below it, within scaleSlack.
func scaleBucket(k float32) float32 {
	n := math.Ceil(math.Log2(float64(k))*scaleSteps - scaleSlack)
	return float32(math.Exp2(n / scaleSteps))
}

// unscaled reports whether k is 1 within the slack of a bucket, at which
// what a transform draws rasterizes as without it.
func unscaled(k float32) bool {
	return math.Abs(math.Log2(float64(k))) < scaleSlack/scaleSteps
}

// scaleWatches are what an element keeps (nodeExt.scales) of the scales
// its text and its layer rasterized at, once a transform scaled either.
type scaleWatches struct {
	text, layer scaleWatch
}

// scaleWatch tells whether the scale of what an element paints changed
// since the paint before that painted it: k in paint, last in the one
// before, and, for a layer, where its transform put its origin in each
// (at, lastAt), in DIPs.
type scaleWatch struct {
	paint      uint64
	k, last    float32
	at, lastAt [2]float32
	// For a text's scale (glyphSpace.settle): offs holds, for each text
	// the element paints, in order (glyphSpace.slot), how far its first
	// baseline is from where its scale puts it, in the frame's pixels, or
	// NaN for one that didn't settle in its last paint, which starts again
	// from where it shows; calls counts them in a paint. rest tells that
	// the scale rested in the last paint, calm that it did in the two
	// before with every baseline settled, and unsettled that one wasn't in
	// this paint.
	offs                  []float32
	calls                 int
	rest, calm, unsettled bool
}

// settleStep is the most, in the frame's pixels, a scaled text's
// baselines go in a frame toward the frame's whole pixels once its scale
// rests, or toward where the scale puts them while it changes: as little
// as a slow scale moves them.
const settleStep = 0.2

// note notes k, and at, as the paint's, the first time the paint asks.
func (w *scaleWatch) note(paint uint64, k float32, at [2]float32) (first bool) {
	if w.paint == paint {
		return false
	}
	if w.paint != 0 {
		w.last, w.lastAt = w.k, w.at
	}
	w.paint, w.k, w.at = paint, k, at
	return true
}

// watches returns the scale watches of id, made the first time: an
// element that painted before starts as unscaled, as no transform scaled
// it until now; one painting for the first time rasterizes at its scale
// at once.
func (e *engine) watches(id nodeID) *scaleWatches {
	x := e.x(id)
	w := x.more.scales
	if w == nil {
		w = &scaleWatches{}
		w.text.rest, w.text.calm = true, true
		if e.n(id).painted {
			w.text.last, w.layer.last = 1, 1
		}
		x.moreOf().scales = w
	}
	return w
}

// rasterScale returns at how much the window's scale what id paints k
// times larger rasterizes, within most, and whether that is k itself.
// It is k while k stays as it was the last time id painted it, and the
// first time id paints; its bucket while it changes, id then marked with
// bits to paint again in the next frame, in which it stays. Without w,
// as for a copy of an element a drag shows, it is the bucket, which does
// not change.
func (p *Painter) rasterScale(id nodeID, bits uint32, w *scaleWatch, k, most float32, at [2]float32) (q float32, exact bool) {
	k = max(k, minRasterScale)
	most = min(max(most, 1), maxRasterScale)
	exact = false
	if w != nil {
		first := w.note(p.e.paints, k, at)
		exact = w.last == 0 || w.last == k
		if !exact && first && !unscaled(k) && scaleBucket(k) != k {
			// Drawn at its bucket while it changes: at k itself once it
			// stays.
			p.e.mark(id, bits)
		}
	}
	if !exact {
		k = scaleBucket(k)
	}
	if unscaled(k) {
		return 1, exact
	}
	return min(k, most), exact && k <= most
}

// glyphSpace is where the glyphs of a text rasterize and lie: at scale
// pixels a DIP, q times the painter's, and then drawn q times smaller
// under its transform; or, where that only scales by q and moves, in the
// frame's own pixels (screen), at whole pixels as any text at rest, their
// places moved by dx, dy pixels, drawn without a transform at all.
type glyphSpace struct {
	scale, q float32
	dx, dy   float32
	screen   bool
	// ya and yc map the glyphs' pixels to the frame's along y, as
	// ya*y + yc, under a transform that scales them, unless ya is 0.
	// Their baselines snap to their own pixels, which fall elsewhere in
	// the frame as the scale changes: shift, in the frame's pixels, moves
	// them where settle puts the first (#2752). w is the scale's watch,
	// and moving tells that the scale changed; slot is the text's place
	// in w.offs.
	ya, yc, shift float32
	w             *scaleWatch
	slot          int
	moving        bool
}

// settle sets the shift of the glyphs whose first baseline is at y in
// their pixels, before it snaps to them. Text at rest has its baselines
// on the frame's whole pixels, and text whose scale changes has them
// where the scale puts them, between pixels, so that it moves evenly: as
// the scale starts or stops changing, the baseline goes from one to the
// other by settleStep a frame, rather than in one frame, by as much as a
// pixel (#2752).
func (gs *glyphSpace) settle(sys *text.System, y float32) {
	if gs.ya == 0 {
		return
	}
	u := gs.ya*y + gs.yc // where the scale puts it in the frame
	snapped := sys.Baseline(u) - u
	f := u + snapped
	if w := gs.w; w != nil {
		target := snapped
		if gs.moving {
			target = 0
		}
		off := w.offs[gs.slot]
		if off != off {
			off = snapped // from where it showed at rest
		}
		off += max(min(target-off, settleStep), -settleStep)
		w.offs[gs.slot] = off
		if off != target {
			w.unsettled = true
		}
		f = u + off
	}
	gs.shift = f - (gs.ya*sys.Baseline(y) + gs.yc)
}

// glyphSpace returns where the glyphs of l, laid out from (x, y), lie and
// rasterize under the painter's transform. Without a transform scaling
// them, they lie in the painter's pixels, at its scale, as they always
// did.
func (p *Painter) glyphSpace(l *text.Layout, x, y float32) glyphSpace {
	if !p.xf.Set || l == nil {
		return glyphSpace{scale: p.scale, q: 1}
	}
	return p.glyphSpaceAt(x+l.Width/2, y+l.Height/2, l.Params.Style.FontSize())
}

// glyphSpaceAt is glyphSpace for glyphs of size DIPs an em around (x, y).
func (p *Painter) glyphSpaceAt(x, y, size float32) glyphSpace {
	gs := glyphSpace{scale: p.scale, q: 1}
	m := p.xf
	if !m.Set {
		return gs
	}
	k := p.poseScale(m, x*p.scale, y*p.scale)
	id := p.id
	if unscaled(k) && (id == 0 || p.e.ext[id] == nil || p.e.ext[id].more.scales == nil) {
		return gs // turned or moved, as ever: nothing to watch
	}
	var w *scaleWatch
	if id != 0 && !p.copying {
		w = &p.e.watches(id).text
	}
	most := float32(maxRasterScale)
	if px := size * p.scale; px > 0 {
		most = maxGlyphEm / px
	}
	first := w != nil && w.paint != p.e.paints
	q, exact := p.rasterScale(id, dirtyPaint, w, k, most, [2]float32{})
	if q != 1 {
		gs.scale, gs.q = p.scale*q, q
	}
	calm := true
	if w != nil {
		if first {
			w.calm = w.rest && !w.unsettled
			w.rest, w.unsettled, w.calls = exact, false, 0
		}
		calm = w.calm
		if exact && !calm {
			// Its baselines settle onto the frame's pixels (settle).
			p.e.mark(id, dirtyPaint)
		}
	}
	aligned := m.B == 0 && m.C == 0 && !m.Perspective() && m.D != 0
	if exact && calm && q != 1 && m.A == q && m.D == q && aligned {
		// Only scaled by q and moved: the glyphs lie where they show.
		gs.screen = true
		gs.dx, gs.dy = m.X, m.Y
	} else if aligned && (m.D != q || !calm) {
		// Drawn q times smaller under m (op), their baselines settling.
		gs.ya, gs.yc, gs.w, gs.moving = m.D/q, m.Y, w, !exact
	}
	if w != nil {
		// Each text the element paints has its own place in offs, in the
		// order it paints them, whichever way each lies (#3444).
		gs.slot = w.calls
		w.calls++
		if gs.slot == len(w.offs) {
			w.offs = append(w.offs, float32(math.NaN())) // new: as it shows
		}
		if gs.ya == 0 {
			w.offs[gs.slot] = float32(math.NaN()) // settled where it shows
		}
	}
	return gs
}

// hint reports whether glyphs rasterized in gs fit the pixel grid, as
// the system's text stack hints text laid out: at the painter's scale,
// not at a transform's, where a glyph's height would then grow by whole
// pixels as the scale does, rather than with it (#2708).
func (gs glyphSpace) hint() bool { return gs.q == 1 }

// op adds the op of glyphs start to end, rasterized in gs, to p's scene:
// under p's transform, the glyphs q times smaller first, or without a
// transform for glyphs lying where they show.
func (gs glyphSpace) op(p *Painter, start, end int32) {
	op := scene.Op{Kind: scene.OpGlyphs, Start: start, End: end, Transform: p.xf}
	switch {
	case gs.screen:
		op.Transform = scene.Affine{}
	case gs.q != 1:
		op.Transform = p.xf.Mul(scene.Scaling(1/gs.q, 1/gs.q))
	}
	if gs.shift != 0 {
		op.Transform = scene.Translation(0, gs.shift).Mul(op.Transform)
	}
	p.s.Ops = append(p.s.Ops, op)
}

// maxLayerScaled is the largest side, in pixels, a layer drawn larger
// than at the window's scale (layerScale) takes: the window's at most, as
// one shows on screen, unless the layer is as large at the window's scale.
const maxLayerScaled = 4096

// layerScale returns at how much the window's scale id's kept layer
// (Cache, or its opacity's group), side pixels across at the window's
// scale and whose box is box, renders: the scale its pose shows it at,
// as its text (glyphSpace), and whether that is the scale itself and the
// layer, as the last time it painted, stays where it was, its bitmap
// then drawn on whole pixels (scaledLayerOp).
func (p *Painter) layerScale(id nodeID, box Rect, side float32) (q float32, still bool) {
	m := p.xf
	if !m.Set {
		return 1, false
	}
	s := p.scale
	k := p.poseScale(m, (box.X+box.W/2)*s, (box.Y+box.H/2)*s)
	if unscaled(k) && (p.e.ext[id] == nil || p.e.ext[id].more.scales == nil) {
		return 1, false
	}
	var w *scaleWatch
	if !p.copying {
		w = &p.e.watches(id).layer
	}
	most := float32(maxRasterScale)
	if side > 0 {
		most = maxLayerScaled / side
	}
	// Where its origin goes, in DIPs: the same at another scale of the
	// window.
	at := [2]float32{m.X / s, m.Y / s}
	first := w != nil && w.paint != p.e.paints
	q, exact := p.rasterScale(id, dirtyRedraw, w, k, most, at)
	if q == 1 {
		return 1, false
	}
	// Still where it was, or new: on whole pixels. Moved, it moves on
	// between them, and the frame after it stops puts it on them.
	still = exact && w != nil && (w.last == 0 || w.lastAt == at)
	if exact && !still && first {
		p.e.mark(id, dirtyRedraw)
	}
	return q, still
}

// scaledLayerOp adds op, an image of a layer rendered q times the
// painter's scale (layerScale), drawn q times smaller under the painter's
// transform: or, still, where that only scales it by q and moves it, on
// whole pixels.
func (p *Painter) scaledLayerOp(op scene.Op, q float32, still bool) {
	m := p.xf
	near := func(a, b float32) bool { return abs32(a-b) < 1e-4*q }
	if still && !m.Perspective() && near(m.A, q) && near(m.D, q) && near(m.B, 0) && near(m.C, 0) {
		// Its pixels the frame's: on them, as a text's glyphs are.
		x, y := m.Point(op.Rect.X/q, op.Rect.Y/q)
		op.Rect.X, op.Rect.Y = round(x), round(y)
		p.xf = scene.Affine{}
		p.add(op)
		p.xf = m
		return
	}
	op.Transform = scene.Scaling(1/q, 1/q)
	p.add(op)
}
