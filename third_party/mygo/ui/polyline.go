package ui

import (
	"math"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// StrokePolyline draws a line through points in DIPs, width DIPs wide,
// with round joins and caps, as StrokePath draws a path of straight lines:
// a NaN or infinite point breaks the line there, and a point alone draws
// nothing. It suits lines that change every frame, as live charts: on a
// GPU, an opaque line draws each segment as a rounded rectangle instead of
// rasterizing a mask of the whole line, so that its edges can look a
// little bolder where segments overlap. Translucent lines draw as
// StrokePath's, which keeps overlaps from showing darker, unless they are
// one segment, which has nothing to overlap.
func (p *Painter) StrokePolyline(points [][2]float32, width float32, c style.Color) {
	finite := func(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }
	c = p.e.theme.Resolve(c)
	if width <= 0 || !finite(width) || c.A == 0 {
		return
	}
	f := &p.e.pathState().flat
	f.reset()
	from := 0
	flush := func() {
		if len(f.pts)-from > 1 {
			f.starts = append(f.starts, from)
			f.closed = append(f.closed, false)
		} else {
			f.pts = f.pts[:from]
		}
		from = len(f.pts)
	}
	for _, pt := range points {
		pt = [2]float32{pt[0] * p.scale, pt[1] * p.scale}
		if !finite(pt[0]) || !finite(pt[1]) {
			flush()
			continue
		}
		f.pts = append(f.pts, pt)
	}
	flush()
	w := width * p.scale
	if !finite(w) {
		return
	}
	if !gpuLines(p.e) || (c.A != 255 || p.opacity != 1) && len(f.pts) != 2 {
		p.drawPath(f, w, c)
		return
	}
	hw := w / 2
	op := scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: -hw, Y: -hw, H: w}, Radii: scene.Uniform(hw), Color: sceneColor(c),
		Wide: p.wide(c, style.Color{}, style.Color{}), Opacity: p.opacity}
	// Every segment takes the painter's pose (Painter.add), as the ops
	// share the style above.
	for i := range f.polys() {
		pts := f.poly(i)
		for j := 1; j < len(pts); j++ {
			a, b := pts[j-1], pts[j]
			dx, dy := b[0]-a[0], b[1]-a[1]
			length := float32(math.Hypot(float64(dx), float64(dy)))
			if !finite(length) {
				continue
			}
			m := scene.Translation(a[0], a[1])
			if length > 0 {
				dx, dy = dx/length, dy/length
				m = scene.Matrix(dx, dy, -dy, dx, a[0], a[1])
			}
			op.Rect.W = length + w
			op.Transform = m
			if p.xf.Set {
				op.Transform = p.xf.Mul(m)
			}
			p.s.Ops = append(p.s.Ops, op)
		}
	}
}

// gpuLines reports whether the window draws its frames on a GPU, which
// draws the segments of StrokePolyline (not a renderer drawing in
// software, which draws masks faster): tests replace it.
var gpuLines = func(e *engine) bool {
	h, ok := e.host.(*windowHost)
	return ok && h.gpu != nil && !software(h.gpu)
}

// Visible returns what shows of the window inside the scroll containers
// and clips around the element being painted, in the DIPs it paints in
// (the window's, but under a pose, which leaves nothing out of it
// outside the clips the pose moves along): an element taller than the
// window, as a long chart, paints only what falls in it.
// What reads it paints anew rather than replaying what it painted where
// it moved.
func (p *Painter) Visible() Rect {
	p.culls++
	return p.clip
}

// Scale returns how many device pixels a DIP is, for drawing that lines
// up with the pixels of the display.
func (p *Painter) Scale() float32 { return p.scale }
