package raster

import (
	"github.com/egoist/mygo/internal/scene"
	"math"
	"runtime"
)

// Contains tests the interior of a rounded clip, using the same continuous
// corner geometry as rendering. Hit testing uses the shape's edge, without
// the pixel coverage used to smooth that edge on screen.
func Contains(r scene.Rect, radii [4]float32, continuous bool, x, y float32) bool {
	if !r.Contains(x, y) {
		return false
	}
	s := newShape(r, scene.Corners(r, radii, continuous))
	if s.continuous {
		d, _ := s.contDist(x, y)
		return d <= 0
	}
	return scene.SDRoundRect(r, s.radii, x, y) <= 0
}

// transformedCoverage integrates a shape that m transforms (inv its
// inverse) over a device pixel. Interior pixels take one distance test;
// edges use a grid in device space. What a projective map puts behind the
// viewer covers nothing.
func transformedCoverage(s *shape, m, inv scene.Affine, x, y float32) float32 {
	if !inv.Set {
		return coverage(s, x, y)
	}
	lx, ly := inv.Point(x, y)
	if m.Perspective() && m.W(lx, ly) <= 0 {
		return 0
	}
	d := scene.SDRoundRect(s.r, s.radii, lx, ly)
	if s.continuous {
		d, _ = s.contDist(lx, ly)
	}
	rx, ry := inv.VectorAt(x, y, 0.5, 0.5)
	sx, sy := inv.VectorAt(x, y, 0.5, -0.5)
	reach := max(abs(rx)+abs(ry), abs(sx)+abs(sy)) * 2
	if d < -reach {
		return 1
	}
	if d > reach {
		return 0
	}
	const samples = 4
	n := 0
	for j := range samples {
		for i := range samples {
			px, py := inv.Point(x+(float32(i)+0.5)/samples-0.5, y+(float32(j)+0.5)/samples-0.5)
			v := scene.SDRoundRect(s.r, s.radii, px, py)
			if s.continuous {
				v, _ = s.contDist(px, py)
			}
			if v <= 0 {
				n++
			}
		}
	}
	return float32(n) / (samples * samples)
}

// generalTransforms turns off what transformedCover and shadowRows work
// out once, for tests that check the pixels they draw are those of the
// general per-pixel path.
var generalTransforms bool

// transformedCover is transformedCoverage of one shape under one map, with
// what its pixels share worked out once. Under an affine map a pixel
// reaches as far into the shape's coordinates wherever it is, so the
// pixels whose centers fall in inner, further inside the shape than that
// reach and past its corners' curves, are covered whole without a distance
// test: a shape scaled or moved, as a transition leaves it, draws its
// interior at the cost of mapping a point.
type transformedCover struct {
	s      *shape
	m, inv scene.Affine
	inner  scene.Rect
	// axisReach is nonzero when edge samples of a square-corner box
	// can be split into independent horizontal and vertical tests.
	axisReach float32
}

func newTransformedCover(s *shape, m, inv scene.Affine) transformedCover {
	c := transformedCover{s: s, m: m, inv: inv}
	if generalTransforms || !inv.Set || m.Perspective() || inv.Perspective() {
		return c
	}
	rx, ry := inv.VectorAt(0, 0, 0.5, 0.5)
	sx, sy := inv.VectorAt(0, 0, 0.5, -0.5)
	reach := max(abs(rx)+abs(ry), abs(sx)+abs(sy)) * 2
	if axisRectSamples(s, inv, reach) {
		c.axisReach = reach
	}
	var corner float32
	for i, rad := range s.radii {
		if s.continuous {
			rad = s.corners[i].e // where its curve starts
		}
		corner = max(corner, rad)
	}
	// A whole unit more than the reach, so that float32's rounding of the
	// distance cannot bring a pixel of inner within it.
	in := corner + reach + 1
	inner := scene.Rect{X: s.r.X + in, Y: s.r.Y + in, W: s.r.W - 2*in, H: s.r.H - 2*in}
	if inner.W > 0 && inner.H > 0 && !math.IsInf(float64(in), 0) {
		c.inner = inner
	}
	return c
}

// at returns transformedCoverage(c.s, c.m, c.inv, x, y), given lx and ly,
// what c.inv maps (x, y) to.
func (c *transformedCover) at(x, y, lx, ly float32) float32 {
	if c.covers(lx, ly) {
		return 1
	}
	if c.axisReach != 0 {
		return c.axisRectCoverage(x, y, lx, ly)
	}
	return transformedCoverage(c.s, c.m, c.inv, x, y)
}

// covers reports whether the shape covers whole the pixel whose center
// c.inv maps to (lx, ly), as far as c's interior tells.
func (c *transformedCover) covers(lx, ly float32) bool {
	return lx > c.inner.X && lx < c.inner.X+c.inner.W && ly > c.inner.Y && ly < c.inner.Y+c.inner.H
}

// linearImage draws the pixels of an image operation that sampleOp would
// read with sample alone, from the image as it is, where its four samples
// need no clamping: an image neither tinted, gray, pixelated nor of
// planes, under a map without rotation or shear.
type linearImage struct {
	ok                     bool
	pix                    []byte
	w                      int
	minX, minY, maxX, maxY int
	opacity                float32
}

func newLinearImage(op *scene.Op, inv scene.Affine) linearImage {
	img := op.Image
	if inv.B != 0 || inv.C != 0 || op.Pixelated || op.Grayscale || op.Color != (scene.Color{}) || len(img.Pix) < 4*img.W*img.H {
		return linearImage{}
	}
	if s := img.Surface; s != nil && s.Format == scene.SurfaceNV12 && s.Planes[1].Pix != nil {
		return linearImage{}
	}
	src := unflipped(op.Src)
	l := linearImage{ok: true, pix: img.Pix, w: img.W, minX: min(max(int(src.X), 0), img.W-1), minY: min(max(int(src.Y), 0), img.H-1), opacity: opacityOf(op.Opacity)}
	l.maxX, l.maxY = min(max(int(math.Ceil(float64(src.X+src.W)))-1, 0), img.W-1), min(max(int(math.Ceil(float64(src.Y+src.H)))-1, 0), img.H-1)
	if l.minX > l.maxX || l.minY > l.maxY {
		return linearImage{} // a degenerate range: the general path draws nothing
	}
	return l
}

// blend composites into p the image at (lx, ly) of the operation's
// coordinates, a pixel the shape and the clips cover whole, as the general
// path would, and reports whether it could: not where a sample would be
// clamped to the source.
func (l *linearImage) blend(p []byte, op *scene.Op, lx, ly, sx, sy float32) bool {
	u, v := op.Src.X+(lx-op.Rect.X)*sx, op.Src.Y+(ly-op.Rect.Y)*sy
	u, v = u-0.5, v-0.5
	x0, y0 := int(math.Floor(float64(u))), int(math.Floor(float64(v)))
	if x0 < l.minX || x0 >= l.maxX || y0 < l.minY || y0 >= l.maxY {
		return false
	}
	tx, ty := u-float32(x0), v-float32(y0)
	i := (y0*l.w + x0) * 4
	p00, p10 := l.pix[i:i+8:i+8], l.pix[i+4:i+8:i+8]
	j := i + 4*l.w
	p01, p11 := l.pix[j:j+8:j+8], l.pix[j+4:j+8:j+8]
	var c [4]float32
	for i := range 4 {
		top := float32(p00[i])*(1-tx) + float32(p10[i])*tx
		bot := float32(p01[i])*(1-tx) + float32(p11[i])*tx
		c[i] = (top*(1-ty) + bot*ty) / 255
	}
	cov, clip := float32(1), float32(1)
	blend(p, c, cov*clip*l.opacity)
	return true
}

// transformed inverse maps pixels into the operation's coordinates.
// Identity operations retain the existing span renderer.
func (r *renderer) transformed(op *scene.Op, px scene.EffectPixels, b *scene.BackdropImage) {
	inv, ok := op.Transform.Inverse()
	inset := op.Kind == scene.OpShadow && op.Inset
	if !ok || !inset && op.Rect.Empty() || inset && op.Cast.Empty() {
		return
	}
	// An image whose owner dropped its pixels (Bitmap.ReleasePixels) has
	// them made again here, once for the whole operation, as the op reads
	// them directly; without them it draws nothing.
	var image *scene.Image
	if op.Kind == scene.OpImage {
		if op.Image == nil || op.Image.W == 0 || op.Image.H == 0 || unflipped(op.Src).Empty() || op.Image.Pixels() == nil {
			return
		}
		image = op.Image
	}
	radii := scene.Corners(op.Rect, op.Radii, op.Continuous)
	outer := newShape(op.Rect, radii)
	inner := outer
	bw := op.Border
	if op.BorderColor.A == 0 {
		bw = [4]float32{}
	}
	hasBorder := scene.HasBorder(bw)
	if hasBorder {
		inner = newShape(scene.InnerRadii(op.Rect, radii, bw))
	}
	outerCover := newTransformedCover(&outer, op.Transform, inv)
	innerCover := newTransformedCover(&inner, op.Transform, inv)
	var caster shape
	var casterCover transformedCover
	if op.Kind == scene.OpShadow && !op.Cast.Empty() {
		caster = newShape(op.Cast, scene.Corners(op.Cast, op.CastRadii, op.Continuous))
		casterCover = newTransformedCover(&caster, op.Transform, inv)
	}
	var rows shadowRows
	if op.Kind == scene.OpShadow {
		rows = newShadowRows(op, &outer)
	}
	// How far a pixel of the frame reaches in the image's, as the GPU's
	// fwidth: the same for every pixel under an affine map.
	affine := !op.Transform.Perspective()
	var sx, sy, du, dv float32
	if image != nil {
		sx, sy = op.Src.W/op.Rect.W, op.Src.H/op.Rect.H
		if affine {
			ax, ay := inv.VectorAt(0, 0, 1, 0)
			bx, by := inv.VectorAt(0, 0, 0, 1)
			du, dv = (abs32(ax)+abs32(bx))*abs32(sx), (abs32(ay)+abs32(by))*abs32(sy)
		}
	}
	pt, bp := borderPainter(op, opacityOf(op.Opacity), r.s.Stops)
	border := op.BorderColor.Premul(opacityOf(op.Opacity))
	box := op.Rect
	if inset {
		box = op.Cast
	} else if op.Kind == scene.OpShadow {
		e := 1.5*op.Blur + 1
		box = scene.Rect{X: box.X - e, Y: box.Y - e, W: box.W + 2*e, H: box.H + 2*e}
	}
	box = op.Transform.Bounds(box)
	x0, y0, x1, y1 := r.pixelBounds(box)
	// An image only moved and scaled along its axes, as a group's layer
	// a transition carries by a fraction of a pixel: where the clips and
	// the image's shape cover a pixel whole and its four samples lie
	// inside the source, it is sampled inline, with the same arithmetic as
	// sample, rather than through the general per-pixel path.
	var lin linearImage
	if image != nil && affine && !generalTransforms {
		lin = newLinearImage(op, inv)
	}
	for y := y0; y < y1; y++ {
		lo, hi := x0, x0
		if lin.ok {
			lo, hi = r.clipSolid(y)
			lo, hi = max(lo, x0), min(hi, x1)
		}
		for x := x0; x < x1; x++ {
			if x >= lo && x < hi {
				wx, wy := float32(x)+0.5, float32(y)+0.5
				lx, ly := inv.Point(wx, wy)
				if outerCover.covers(lx, ly) && lin.blend(r.dst.Pix[y*r.dst.Stride+4*x:][:4], op, lx, ly, sx, sy) {
					continue
				}
			}
			clip := r.clipCoverage(x, y)
			if clip <= 0 {
				continue
			}
			wx, wy := float32(x)+0.5, float32(y)+0.5
			lx, ly := inv.Point(wx, wy)
			if op.Transform.Perspective() && op.Transform.W(lx, ly) <= 0 {
				continue // behind the viewer
			}
			p := r.dst.Pix[y*r.dst.Stride+4*x:][:4]
			if inset {
				// Inside the box, what the hole, blurred, leaves.
				cov := casterCover.at(wx, wy, lx, ly)
				if cov <= 0 {
					continue
				}
				if !op.Rect.Empty() {
					var hole float32
					if op.Blur < 1 {
						hole = outerCover.at(wx, wy, lx, ly)
					} else {
						hole = rows.at(lx, ly)
					}
					cov *= 1 - hole
				}
				blend(p, op.Color.Premul(opacityOf(op.Opacity)), cov*clip)
				continue
			}
			if op.Kind == scene.OpShadow {
				// Outside the box casting it: what that box hides whole
				// takes none of it.
				hidden := float32(0)
				if !op.Cast.Empty() {
					if hidden = casterCover.at(wx, wy, lx, ly); hidden >= 1 {
						continue
					}
				}
				var cov float32
				if op.Blur < 1 {
					cov = outerCover.at(wx, wy, lx, ly)
				} else {
					cov = rows.at(lx, ly)
				}
				if !op.Cast.Empty() {
					cov *= 1 - hidden
				}
				blend(p, op.Color.Premul(opacityOf(op.Opacity)), cov*clip)
				continue
			}
			cov := outerCover.at(wx, wy, lx, ly)
			if cov <= 0 {
				continue
			}
			switch op.Kind {
			case scene.OpFill:
				var fc [4]float32
				if pt.visible() {
					fc = pt.at(lx, ly)
				}
				if !hasBorder {
					blend(p, fc, cov*clip)
					continue
				}
				ic := float32(0)
				if !inner.r.Empty() {
					ic = innerCover.at(wx, wy, lx, ly)
				}
				bc := max(cov-ic, 0)
				if op.Dashed {
					bc *= dash(op.Rect, bw, lx, ly)
				}
				blendFilled(p, fc, cov, borderAt(bp, border, op.BorderColor, lx, ly), bc, clip)
			case scene.OpImage:
				if image == nil {
					continue
				}
				du, dv := du, dv
				if !affine {
					ax, ay := inv.VectorAt(wx, wy, 1, 0)
					bx, by := inv.VectorAt(wx, wy, 0, 1)
					du, dv = (abs32(ax)+abs32(bx))*abs32(sx), (abs32(ay)+abs32(by))*abs32(sy)
				}
				c := sampleOp(op, op.Src.X+(lx-op.Rect.X)*sx, op.Src.Y+(ly-op.Rect.Y)*sy, du, dv)
				blend(p, c, cov*clip*opacityOf(op.Opacity))
			case scene.OpEffect:
				if px != nil {
					blend(p, px.Color(lx, ly, b), cov*clip*opacityOf(op.Opacity))
				}
			case scene.OpHole:
				erase(p, cov*clip*opacityOf(op.Opacity))
			}
		}
	}
}

func opacityOf(v float32) float32 {
	if v == 0 {
		return 1
	}
	return v
}

// shadowRows is how much of a point of its own coordinates a shadow
// covers, as the renderer's shadow works it out in the frame's: the box blurred along y at four samples, of
// the box blurred exactly along x, narrowed by its corners. What a row of
// those coordinates shares, the samples' weights and widths, it works out
// once for the row last asked, which a map without rotation keeps from
// pixel to pixel, and two samples as wide share their blur along x.
type shadowRows struct {
	op               *scene.Op
	box              *shape
	sigma, hx, hy, k float32
	corner           float32
	cc               contCorner
	row              uint32 // the bits of the row worked out, when have
	have, general    bool
	weight, half     [4]float32
}

func newShadowRows(op *scene.Op, box *shape) shadowRows {
	sigma := op.Blur / 2
	corner := max(box.radii[0], box.radii[1], box.radii[2], box.radii[3])
	return shadowRows{
		op: op, box: box, sigma: sigma,
		hx: op.Rect.W / 2, hy: op.Rect.H / 2,
		k:       float32(math.Sqrt(0.5)) / sigma,
		corner:  corner,
		cc:      newContCorner(corner, corner, corner, op.Rect.W, op.Rect.H),
		general: generalTransforms,
	}
}

// at returns the shadow's coverage of the point (x, y) of its coordinates.
func (s *shadowRows) at(x, y float32) float32 {
	if s.sigma < 0.5 {
		return coverage(s.box, x, y)
	}
	if bits := math.Float32bits(y); !s.have || bits != s.row || s.general {
		s.setRow(y)
		s.row, s.have = bits, true
	}
	x = x - s.op.Rect.X - s.hx
	var v, e float32
	for i := range 4 {
		if i == 0 || s.half[i] != s.half[i-1] {
			e = erf((x+s.half[i])*s.k) - erf((x-s.half[i])*s.k)
		}
		v += s.weight[i] * e
	}
	return v
}

// setRow works out the samples of row y.
func (s *shadowRows) setRow(y float32) {
	sigma, hx, hy, corner := s.sigma, s.hx, s.hy, s.corner
	y = y - s.op.Rect.Y - hy
	ext := 3 * sigma
	start, end := min(max(-ext, y-hy), y+hy), min(max(ext, y-hy), y+hy)
	step := (end - start) / 4
	for i := range 4 {
		yy := start + (float32(i)+0.5)*step
		half := hx
		if s.box.continuous {
			at, _ := s.cc.inset(hy - abs(y-yy))
			half -= at
		} else if delta := min(hy-corner-abs(y-yy), 0); delta < 0 {
			half = hx - corner + float32(math.Sqrt(float64(max(0, corner*corner-delta*delta))))
		}
		s.half[i] = half
		s.weight[i] = gaussian(yy, sigma) * step * 0.5
	}
}

func (r *renderer) transformedGlyphs(op *scene.Op) {
	var pt *painter
	if op.Paint == scene.PaintLinear || op.Paint == scene.PaintOklab || op.Paint.HasStops() {
		p := newPainter(op, opacityOf(op.Opacity), r.s.Stops)
		pt = &p
	}
	for _, g := range r.s.Glyphs[op.Start:op.End] {
		m := op.Transform.Mul(g.Transform)
		inv, ok := m.Inverse()
		if !ok {
			continue
		}
		atlas := r.s.MaskAtlas
		if g.Colored || g.Subpixel {
			atlas = r.s.ColorAtlas
		}
		if atlas == nil {
			continue
		}
		box := scene.Rect{X: float32(math.Round(float64(g.X))), Y: float32(math.Round(float64(g.Y))), W: float32(g.UW), H: float32(g.VH)}
		// An animation reuses a mask at a nearby scale. Average the
		// part of that mask covered by each display pixel, so strokes
		// don't grow in steps as their edges cross the sampling grid.
		dx, dy := abs(inv.A), abs(inv.D)
		area := runtime.GOOS == "windows" && !g.Colored && m.B == 0 && m.C == 0 && !m.Perspective() &&
			(dx != 1 || dy != 1) && dx >= 0.995 && dx <= 1.1 && dy >= 0.995 && dy <= 1.1
		shape := newShape(box, [4]float32{})
		x0, y0, x1, y1 := r.pixelBounds(m.Bounds(box))
		ink, cols := r.inkCells(atlas, &g, m, inv, box, x0, y0, x1, y1)
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if ink != nil && !ink[(y-y0)/inkCell*cols+(x-x0)/inkCell] {
					// No ink reaches the rest of the cell's row.
					x = x0 + ((x-x0)/inkCell+1)*inkCell - 1
					continue
				}
				wx, wy := float32(x)+0.5, float32(y)+0.5
				// Where the mask is empty, as most of one of a long thin
				// path is (a layer of spilled paths draws them here), the
				// pixel draws nothing: skip working out its coverage.
				lx, ly := inv.Point(wx, wy)
				if !area && skipEmptyInk && atlasEmpty(atlas, lx-box.X, ly-box.Y, int(g.U), int(g.V), int(g.UW), int(g.VH)) {
					continue
				}
				cov := r.clipCoverage(x, y)
				if !area {
					cov *= transformedCoverage(&shape, m, inv, wx, wy)
				}
				if cov <= 0 {
					continue
				}

				var a [4]float32
				u, v := lx-box.X, ly-box.Y
				if area {
					a = atlasArea(atlas, u, v, dx, dy, int(g.U), int(g.V), int(g.UW), int(g.VH))
				} else {
					a = atlasSample(atlas, u, v, int(g.U), int(g.V), int(g.UW), int(g.VH))
				}

				tint := g.Color.Premul(1)
				if pt != nil {
					tint = pt.at(lx, ly)
				}
				p := r.dst.Pix[y*r.dst.Stride+4*x:][:4]
				if g.Colored {
					for i := range a {
						a[i] *= float32(g.Color.A) / 255
					}
					blend(p, a, cov)
					continue
				}
				text := r.s.Text.Of(&g)
				contrast, boost := text.Contrast, float32(0)
				if g.Thin && !g.Shape {
					boost = scene.ThinBoost
				}
				if g.Subpixel {
					a[0] = (a[0] + a[1] + a[2]) / 3
					contrast = text.SubpixelContrast
				}
				coverage := scene.TextCoverage(a[0], unpremul(tint), contrast, boost, text.GammaRatios)
				blend(p, tint, cov*coverage)
			}
		}
	}
}

// skipEmptyInk has transformed masks skip their pixels that sample none
// of their ink; tests turn it off to compare.
var skipEmptyInk = true

// inkCell is the side of the cells, in pixels of dst and of a mask, that
// inkCells looks for ink in.
const inkCell = 16

// inkCells returns, for the mask of glyph g drawn at box through m (inv
// its inverse) into the pixels x0 to x1 and y0 to y1, which cells of
// those pixels, inkCell a side, cols to a row, its ink may reach, or nil
// for all. The rest draw nothing: each pixel of them samples only zeros
// of the mask. A large mask of a long thin path, as a layer of spilled
// paths draws under a pan and zoom, is mostly empty.
func (r *renderer) inkCells(a *scene.Atlas, g *scene.Glyph, m, inv scene.Affine, box scene.Rect, x0, y0, x1, y1 int) ([]bool, int) {
	w, h := int(g.UW), int(g.VH)
	if !skipEmptyInk || w*h < 4*inkCell*inkCell || m.Perspective() || x1 <= x0 || y1 <= y0 || x1-x0 <= inkCell && y1-y0 <= inkCell {
		return nil, 0
	}
	cols, rows := (x1-x0+inkCell-1)/inkCell, (y1-y0+inkCell-1)/inkCell
	if cap(r.ink) < cols*rows {
		r.ink = make([]bool, cols*rows)
	}
	ink := r.ink[:cols*rows]
	clear(ink)
	// The cells of the mask that the pixels sample, within those of
	// it that a pixel's corner or a bilinear neighbor reaches.
	src := inv.Bounds(scene.Rect{X: float32(x0) - 2, Y: float32(y0) - 2, W: float32(x1-x0) + 4, H: float32(y1-y0) + 4})
	clamp := func(v float32, n int) int { return int(min(max(v, 0), float32(n-1))) }
	c0, c1 := clamp(src.X-box.X-2, w)/inkCell, clamp(src.X+src.W-box.X+2, w)/inkCell
	r0, r1 := clamp(src.Y-box.Y-2, h)/inkCell, clamp(src.Y+src.H-box.Y+2, h)/inkCell
	bpp := a.BPP
	for cr := r0; cr <= r1; cr++ {
		for cc := c0; cc <= c1; cc++ {
			mx, my := cc*inkCell, cr*inkCell
			mw, mh := min(inkCell, w-mx), min(inkCell, h-my)
			empty := true
			for y := my; y < my+mh && empty; y++ {
				row := ((int(g.V)+y)*a.W + int(g.U) + mx) * bpp
				for _, v := range a.Pix[row : row+mw*bpp] {
					if v != 0 {
						empty = false
						break
					}
				}
			}
			if empty {
				continue
			}
			// The pixels that sample it: those whose centers fall within
			// a pixel of it in the mask, as atlasSample blends two of
			// them a side, or, past the mask's edge, which it clamps to,
			// within the pixels the mask's edge antialiases.
			cell := scene.Rect{X: box.X + float32(mx) - 1, Y: box.Y + float32(my) - 1, W: float32(mw) + 2, H: float32(mh) + 2}
			if mx == 0 {
				cell.X, cell.W = cell.X-1e6, cell.W+1e6
			}
			if my == 0 {
				cell.Y, cell.H = cell.Y-1e6, cell.H+1e6
			}
			if mx+mw == w {
				cell.W += 1e6
			}
			if my+mh == h {
				cell.H += 1e6
			}
			d := m.Bounds(cell)
			px0 := max(int(math.Floor(float64(d.X)))-2, x0)
			py0 := max(int(math.Floor(float64(d.Y)))-2, y0)
			px1 := min(int(math.Ceil(float64(d.X+d.W)))+2, x1)
			py1 := min(int(math.Ceil(float64(d.Y+d.H)))+2, y1)
			for ky := (py0 - y0) / inkCell; py0 < py1 && ky <= (py1-1-y0)/inkCell; ky++ {
				for kx := (px0 - x0) / inkCell; px0 < px1 && kx <= (px1-1-x0)/inkCell; kx++ {
					ink[ky*cols+kx] = true
				}
			}
		}
	}
	return ink, cols
}

// atlasEmpty reports whether the pixels atlasSample blends at (u, v) are
// all zero, so that it returns zero.
func atlasEmpty(a *scene.Atlas, u, v float32, ax, ay, w, h int) bool {
	u, v = u-0.5, v-0.5
	if u != u || v != v {
		return false // NaN: as atlasSample has it
	}
	x, y := int(math.Floor(float64(u)))+ax, int(math.Floor(float64(v)))+ay
	x0, x1 := min(max(x, ax), ax+w-1), min(max(x+1, ax), ax+w-1)
	bpp := a.BPP
	for j := range 2 {
		row := (min(max(y+j, ay), ay+h-1) * a.W) * bpp
		for k := range bpp {
			if a.Pix[row+x0*bpp+k] != 0 || a.Pix[row+x1*bpp+k] != 0 {
				return false
			}
		}
	}
	return true
}

// atlasSample returns the atlas's pixels at (u, v) of the w×h glyph at
// (ax, ay), between its pixels' centers. u and v are from the glyph's
// corner, so that what it returns does not depend on where the glyph is
// in the atlas.
func atlasSample(a *scene.Atlas, u, v float32, ax, ay, w, h int) [4]float32 {
	u, v = u-0.5, v-0.5
	x, y := int(math.Floor(float64(u))), int(math.Floor(float64(v)))
	tx, ty := u-float32(x), v-float32(y)
	x, y = x+ax, y+ay
	var c [4]float32
	for j := range 2 {
		for i := range 2 {
			sx, sy := min(max(x+i, ax), ax+w-1), min(max(y+j, ay), ay+h-1)
			weight := (1 - tx) * (1 - ty)
			if i == 1 {
				weight = tx * (1 - ty)
			}
			if j == 1 {
				weight = (1 - tx) * ty
				if i == 1 {
					weight = tx * ty
				}
			}
			for k := range a.BPP {
				c[k] += float32(a.Pix[(sy*a.W+sx)*a.BPP+k]) / 255 * weight
			}
		}
	}
	return c
}

func atlasArea(a *scene.Atlas, u, v, du, dv float32, ax, ay, w, h int) (c [4]float32) {
	x0, y0, x1, y1 := u-du/2, v-dv/2, u+du/2, v+dv/2
	for y := max(0, int(math.Floor(float64(y0)))); y < min(h, int(math.Ceil(float64(y1)))); y++ {
		wy := min(float32(y+1), y1) - max(float32(y), y0)
		for x := max(0, int(math.Floor(float64(x0)))); x < min(w, int(math.Ceil(float64(x1)))); x++ {
			wx := min(float32(x+1), x1) - max(float32(x), x0)
			weight := (wx * wy) / (du * dv * 255)
			for k := range a.BPP {
				c[k] += float32(a.Pix[((ay+y)*a.W+ax+x)*a.BPP+k]) * weight
			}
		}
	}
	return c
}
