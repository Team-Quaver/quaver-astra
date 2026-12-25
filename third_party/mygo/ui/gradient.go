package ui

import (
	"math"
	"unsafe"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// GradientStop is a color of a gradient and its place along it, from 0 to
// 1, as CSS's color stops are. A gradient takes 32 stops at most.
type GradientStop struct {
	Color style.Color
	At    float32
}

// Gradient is what fills an element in place of its Background
// (GradientFill), paints its border (BorderGradient) or masks it
// (Mask): a LinearGradient, RadialGradient or ConicGradient, or Stripes
// for an element's fill, as the Painter's FillGradient takes them. A
// style compares it as the one value given, not by its fields, as the
// styles of states are: make gradients once, as package variables.
//
//	var sunset = ui.LinearGradient{From: s.Hex("#f97316"), To: s.Hex("#db2777"), Angle: 135, Oklab: true}
//	ui.Box().Style(s.Height(80), s.Radius(12), ui.GradientFill(sunset))
type Gradient interface {
	// paintOp sets the paint of op, across its rectangle, and returns its
	// colors outside the sRGB gamut (Painter.wide), the zero Color for
	// none.
	paintOp(p *Painter, op *scene.Op) (c, c2 style.Color)
	// shows reports whether any of its colors shows, in t.
	shows(t *Theme) bool
	// paintBox paints the background and border of an element whose
	// style has a gradient (Painter.gradientBox): a method, so that apps
	// that make no gradient do not link it.
	paintBox(p *Painter, xe *nodeExt, box Rect, radii [4]float32, st *cstyle)
}

// sameValue reports whether a and b are the same value given: of the
// same type, boxed at the same address. It compares gradients, which hold
// slices that == would panic on.
func sameValue(a, b Gradient) bool {
	type iface struct{ tab, data unsafe.Pointer }
	x, y := (*iface)(unsafe.Pointer(&a)), (*iface)(unsafe.Pointer(&b))
	return *x == *y
}

func (g LinearGradient) paintBox(p *Painter, xe *nodeExt, box Rect, radii [4]float32, st *cstyle) {
	gradientBox(p, xe, box, radii, st)
}

func (g RadialGradient) paintBox(p *Painter, xe *nodeExt, box Rect, radii [4]float32, st *cstyle) {
	gradientBox(p, xe, box, radii, st)
}

func (g ConicGradient) paintBox(p *Painter, xe *nodeExt, box Rect, radii [4]float32, st *cstyle) {
	gradientBox(p, xe, box, radii, st)
}

func (g Stripes) paintBox(p *Painter, xe *nodeExt, box Rect, radii [4]float32, st *cstyle) {
	gradientBox(p, xe, box, radii, st)
}

// ConicGradient blends colors around a point, as CSS's conic-gradient()
// does: its stops at their places around a turn, clockwise from its
// angle.
type ConicGradient struct {
	Stops []GradientStop
	// Center is the point the colors turn around, in fractions of the
	// bounds' width and height from their top left corner; the zero Point
	// is their middle.
	Center Point
	// Angle is where the turn starts, in degrees clockwise from upwards,
	// as CSS's "from".
	Angle float32
	// Oklab mixes the colors in the Oklab color space.
	Oklab bool
}

// LinearGradient blends colors along a line across a box or a path's
// bounds, as CSS's linear-gradient does: two, From and To, or as many as
// its Stops.
//
//	p.FillPathGradient(&path, ui.LinearGradient{From: blue, To: yellow, Angle: 90, Oklab: true})
type LinearGradient struct {
	From, To style.Color
	// Angle is the direction of the line, in degrees clockwise from
	// upwards: 180 goes from top to bottom, 90 from left to right.
	Angle float32
	// Start and End place From and To along the line, from 0 to 1: the
	// colors are solid before Start and after End. Both 0 mean 0 and 1.
	Start, End float32
	// Oklab mixes the colors in the Oklab color space, whose midpoints
	// keep the colors' lightness and saturation, instead of in sRGB, as
	// CSS's "in oklab" does.
	Oklab bool
	// Stops, unless empty, are the gradient's colors in place of From and
	// To (and Start and End), at their places along the line from 0 to 1,
	// in order.
	Stops []GradientStop
}

// RadialGradient blends colors outward from a point, as CSS's
// radial-gradient() does, as a glow:
//
//	var glow = ui.RadialGradient{Stops: []ui.GradientStop{
//		{Color: s.RGBA(99, 102, 241, 0.6), At: 0},
//		{Color: s.Transparent, At: 1},
//	}}
type RadialGradient struct {
	Stops []GradientStop
	// Center is the point the colors spread from, in fractions of the
	// box's width and height from its top left corner; the zero Point is
	// its middle, as ConicGradient's is.
	Center Point
	// Radius is how far the gradient reaches from its center, in DIPs; 0
	// reaches the corner of the box farthest from the center, as CSS's
	// farthest-corner does. The gradient shows its first color before the
	// center and its last past the radius.
	Radius float32
	// Oklab mixes the colors in the Oklab color space, as LinearGradient's
	// does.
	Oklab bool
}

// Stripes are stripes of Color over an element's Background
// (GradientFill), Width DIPs wide with Gap DIPs between them, running
// at Angle degrees clockwise from upwards: 0 draws vertical stripes, 90
// horizontal ones, and 45 slanting ones like slashes, as to mark what is
// unavailable.
type Stripes struct {
	Color             style.Color
	Width, Gap, Angle float32
}

func (g LinearGradient) paintOp(p *Painter, op *scene.Op) (style.Color, style.Color) {
	p.linear(op, g)
	if len(g.Stops) > 0 {
		return style.Color{}, style.Color{}
	}
	t := p.e.theme
	return t.Resolve(g.From), t.Resolve(g.To)
}

func (g LinearGradient) shows(t *Theme) bool {
	if len(g.Stops) > 0 {
		return stopsShow(t, g.Stops)
	}
	return t.Resolve(g.From).A > 0 || t.Resolve(g.To).A > 0
}

func (g RadialGradient) paintOp(p *Painter, op *scene.Op) (style.Color, style.Color) {
	p.radial(op, g)
	return style.Color{}, style.Color{}
}

func (g RadialGradient) shows(t *Theme) bool { return stopsShow(t, g.Stops) }

func (g ConicGradient) paintOp(p *Painter, op *scene.Op) (style.Color, style.Color) {
	p.conic(op, g)
	return style.Color{}, style.Color{}
}

func (g ConicGradient) shows(t *Theme) bool { return stopsShow(t, g.Stops) }

// paintOp paints the stripes over op's Color, which the caller sets to
// the background.
func (g Stripes) paintOp(p *Painter, op *scene.Op) (style.Color, style.Color) {
	c := p.e.theme.Resolve(g.Color)
	a := float64(g.Angle) * math.Pi / 180
	w := max(g.Width*p.scale, 0.5)
	op.Paint, op.Color2, op.Color = scene.PaintStripes, op.Color, sceneColor(c)
	op.Gradient = [4]float32{float32(math.Cos(a)), float32(math.Sin(a)), w, w + max(g.Gap*p.scale, 0)}
	return c, style.Color{}
}

func (g Stripes) shows(t *Theme) bool { return t.Resolve(g.Color).A > 0 }

// stopsShow reports whether any of the stops shows.
func stopsShow(t *Theme, stops []GradientStop) bool {
	for _, s := range stops {
		if t.Resolve(s.Color).A > 0 {
			return true
		}
	}
	return false
}

// FillGradient paints r with g, its corners rounded by radius: from From
// to To, or through its Stops, mixed in sRGB or Oklab.
func (p *Painter) FillGradient(r Rect, g LinearGradient, radius float32) {
	p.fillGradient(r, &g, p.radii(radius))
}

// FillRadialGradient paints r with g, its colors spreading out from a
// point of it, its corners rounded by radius.
func (p *Painter) FillRadialGradient(r Rect, g RadialGradient, radius float32) {
	p.fillGradient(r, &g, p.radii(radius))
}

// FillRadialGradientRadii paints r with g, each corner rounded by its
// radius, from the top-left clockwise, as FillRadii paints it.
func (p *Painter) FillRadialGradientRadii(r Rect, g RadialGradient, radii [4]float32) {
	p.fillGradient(r, &g, p.pixelRadii(radii))
}

// FillConicGradient paints r with g, its colors turning around a point of
// it, its corners rounded by radius.
func (p *Painter) FillConicGradient(r Rect, g ConicGradient, radius float32) {
	p.fillGradient(r, &g, p.radii(radius))
}

// fillGradient paints r with g, its corners rounded by radii in pixels.
func (p *Painter) fillGradient(r Rect, g Gradient, radii [4]float32) {
	op := scene.Op{Kind: scene.OpFill, Rect: p.snap(r), Radii: radii, Continuous: continuousCorners}
	c, c2 := g.paintOp(p, &op)
	op.Wide = p.wide(c, c2, style.Color{})
	p.add(op)
}

// FillPathGradient fills a path, by its FillRule, with a linear gradient
// across its bounds.
func (p *Painter) FillPathGradient(path *Path, g LinearGradient) {
	p.fillPathWith(path, 0, &g)
}

// StrokePathGradient draws the outline of a path, as StrokePath does, in a
// linear gradient across its bounds.
func (p *Painter) StrokePathGradient(path *Path, width float32, g LinearGradient) {
	p.fillPathWith(path, width, &g)
}

// FillPathConicGradient fills a path, by its FillRule, with a conic
// gradient around its bounds.
func (p *Painter) FillPathConicGradient(path *Path, g ConicGradient) {
	p.fillPathWith(path, 0, &g)
}

// StrokePathConicGradient draws the outline of a path, as StrokePath
// does, in a conic gradient around its bounds: a ring whose color goes
// round it, as a progress ring's.
func (p *Painter) StrokePathConicGradient(path *Path, width float32, g ConicGradient) {
	p.fillPathWith(path, width, &g)
}

// FillPathRadialGradient fills a path, by its FillRule, with a radial
// gradient across its bounds.
func (p *Painter) FillPathRadialGradient(path *Path, g RadialGradient) {
	p.fillPathWith(path, 0, &g)
}

// fillPathWith fills a path, or with width > 0 strokes it, with g.
func (p *Painter) fillPathWith(path *Path, width float32, g Gradient) {
	f := &p.e.pathState().flat
	path.flatten(f, p.scale)
	p.pathPaint = g
	c := style.RGB(255, 255, 255)
	if width > 0 {
		c = c.Alpha(f.capFade(width * p.scale))
	}
	p.drawPath(f, width*p.scale, c)
	p.pathPaint = nil
}

// linear sets the paint of op to g, along a line across its rectangle.
func (p *Painter) linear(op *scene.Op, g LinearGradient) {
	// CSS angles: 0deg points up, 90deg right.
	a := float64(g.Angle) * math.Pi / 180
	dx, dy := float32(math.Sin(a)), float32(-math.Cos(a))
	half := (abs32(op.Rect.W*dx) + abs32(op.Rect.H*dy)) / 2
	cx, cy := op.Rect.X+op.Rect.W/2, op.Rect.Y+op.Rect.H/2
	x0, y0, x1, y1 := cx-dx*half, cy-dy*half, cx+dx*half, cy+dy*half
	if len(g.Stops) > 0 {
		op.Paint = scene.PaintLinearStops
		if g.Oklab {
			op.Paint = scene.PaintLinearStopsOklab
		}
		if half < 0.25 {
			x1, y1 = x0+dx*0.5, y0+dy*0.5
		}
		op.Gradient, op.Stops = [4]float32{x0, y0, x1, y1}, p.stops(g.Stops)
		return
	}
	start, end := g.Start, g.End
	if start == 0 && end == 0 {
		end = 1
	}
	op.Paint = scene.PaintLinear
	if g.Oklab {
		op.Paint = scene.PaintOklab
	}
	op.Color, op.Color2 = sceneColor(p.e.theme.Resolve(g.From)), sceneColor(p.e.theme.Resolve(g.To))
	sx, sy := x0+(x1-x0)*start, y0+(y1-y0)*start
	ex, ey := x0+(x1-x0)*end, y0+(y1-y0)*end
	if end-start < 0.5/max(2*half, 1) {
		// Stops at one place: a hard edge, half a pixel wide.
		ex, ey = sx+dx*0.5, sy+dy*0.5
	}
	op.Gradient = [4]float32{sx, sy, ex, ey}
}

// conic sets the paint of op to g, around a point of its rectangle.
func (p *Painter) conic(op *scene.Op, g ConicGradient) {
	c := g.Center
	if c == (Point{}) {
		c = Point{0.5, 0.5}
	}
	op.Paint = scene.PaintConic
	if g.Oklab {
		op.Paint = scene.PaintConicOklab
	}
	op.Gradient = [4]float32{op.Rect.X + op.Rect.W*c.X, op.Rect.Y + op.Rect.H*c.Y, g.Angle * math.Pi / 180, 0}
	op.Stops = p.stops(g.Stops)
}

// radial sets the paint of op to g, from a point of its rectangle.
func (p *Painter) radial(op *scene.Op, g RadialGradient) {
	c := g.Center
	if c == (Point{}) {
		c = Point{0.5, 0.5}
	}
	r := op.Rect
	cx, cy := r.X+r.W*c.X, r.Y+r.H*c.Y
	radius := g.Radius * p.scale
	if radius <= 0 {
		// The farthest corner, as CSS's farthest-corner.
		dx, dy := max(abs32(cx-r.X), abs32(r.X+r.W-cx)), max(abs32(cy-r.Y), abs32(r.Y+r.H-cy))
		radius = float32(math.Sqrt(float64(dx*dx + dy*dy)))
	}
	op.Paint = scene.PaintRadial
	if g.Oklab {
		op.Paint = scene.PaintRadialOklab
	}
	// At least half a pixel, as in an empty box: its stops a hard edge.
	op.Gradient = [4]float32{cx, cy, max(radius, 0.5), 0}
	op.Stops = p.stops(g.Stops)
}

// stops adds a gradient's stops to the scene, at most scene.MaxStops of
// them, in order, and returns where they are (scene.Op.Stops).
func (p *Painter) stops(stops []GradientStop) [2]int32 {
	a := int32(len(p.s.Stops))
	last := float32(math.Inf(-1))
	for i, st := range stops {
		if i == scene.MaxStops {
			break
		}
		at := max(st.At, last) // in order, as CSS puts them
		last = at
		p.s.Stops = append(p.s.Stops, scene.Stop{Color: sceneColor(p.e.theme.Resolve(st.Color)), At: at})
	}
	return [2]int32{a, int32(len(p.s.Stops))}
}
