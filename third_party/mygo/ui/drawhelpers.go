package ui

import (
	"math"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/svg"
	"github.com/egoist/mygo/style"
)

// Translation returns the Matrix moving content by x and y DIPs.
func Translation(x, y float32) Matrix { return Matrix{A: 1, D: 1, X: x, Y: y} }

// Scaling returns the Matrix scaling content by x across and y down, from
// the origin: zero collapses an axis and a negative value reflects it.
func Scaling(x, y float32) Matrix { return Matrix{A: x, D: y} }

// Rotation returns the Matrix turning content clockwise by degrees around
// the origin, in the window's coordinates (y down).
func Rotation(degrees float32) Matrix {
	s, c := math.Sincos(float64(degrees) * math.Pi / 180)
	return Matrix{A: float32(c), B: float32(s), C: -float32(s), D: float32(c)}
}

// Skewing returns the Matrix slanting content by x degrees along the
// horizontal axis and y along the vertical, as CSS's skew(x, y).
func Skewing(x, y float32) Matrix {
	tx, ty := math.Tan(float64(x)*math.Pi/180), math.Tan(float64(y)*math.Pi/180)
	return Matrix{A: 1, B: float32(ty), C: float32(tx), D: 1}
}

// Around returns m applied around the point (x, y), which stays where it
// is, as a dial turns around its center:
//
//	p.Transform(ui.Rotation(angle).Around(cx, cy), func() { p.Line(cx, cy, cx, cy-40, 2, s.Palette.Accent) })
func (m Matrix) Around(x, y float32) Matrix {
	return Translation(-x, -y).Then(m).Then(Translation(x, y))
}

// StrokeDashed paints the outline of a rounded rectangle in dashes, width
// DIPs wide inside its edges, as a dashed border or a drop target.
func (p *Painter) StrokeDashed(r Rect, c style.Color, radius, width float32) {
	c = p.e.theme.Resolve(c)
	if width <= 0 || c.A == 0 {
		return
	}
	b := p.borderWidth(width)
	p.add(scene.Op{Kind: scene.OpFill, Rect: p.snap(r), Radii: p.radii(radius), Continuous: continuousCorners,
		Border: [4]float32{b, b, b, b}, BorderColor: sceneColor(c), Dashed: true, Wide: p.wide(style.Color{}, style.Color{}, c)})
}

// ParsePath makes a path of SVG path data, as the d attribute of an SVG
// path element holds it, in its units as DIPs: an icon's outline to fill
// with a gradient, stroke, draw in with Trim or dash with Dash, as any
// path a Painter draws.
//
//	check := ui.MustParsePath("M4 12l5 5L20 6")
//	p.Transform(ui.Scaling(2, 2).Then(ui.Translation(r.X, r.Y)), func() {
//		p.StrokePath(check.Trim(0, drawn), 2, s.Palette.Accent)
//	})
//
// Its arcs and quadratic curves become cubic curves. Path data in error
// makes the path up to the error, as SVG draws it, which ParsePath returns
// with the error.
func ParsePath(d string) (*Path, error) {
	ops, pts, err := svg.ParsePath(d)
	p := &Path{}
	pt := func(i int) (float32, float32) { return float32(pts[i][0]), float32(pts[i][1]) }
	k := 0
	for _, op := range ops {
		switch op {
		case svg.PathMove:
			p.MoveTo(pt(k))
			k++
		case svg.PathLine:
			p.LineTo(pt(k))
			k++
		case svg.PathCubic:
			c1x, c1y := pt(k)
			c2x, c2y := pt(k + 1)
			x, y := pt(k + 2)
			p.CubeTo(c1x, c1y, c2x, c2y, x, y)
			k += 3
		case svg.PathClose:
			p.Close()
		}
	}
	return p, err
}

// MustParsePath is ParsePath for path data that is part of the program:
// it panics when the data is in error.
func MustParsePath(d string) *Path {
	p, err := ParsePath(d)
	if err != nil {
		panic("ui: " + err.Error())
	}
	return p
}
