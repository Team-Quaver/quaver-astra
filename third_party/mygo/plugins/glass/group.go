package glass

import (
	"fmt"
	"math"
	"slices"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// Group is the glass of a row of elements on one pane, whose corners
// merge while they are close, as macOS's NSGlassEffectContainerView
// draws them. NewGroup makes the row; its Pane puts an element of it on
// the glass:
//
//	g := glass.NewGroup(glass.Group{Radius: 22})
//	g.Style(s.Gap(6)).Children(func() {
//		g.Pane(ui.Box().Style(cut).Children(func() { ui.Text("Cut") }))
//		g.Pane(ui.Box().Style(cut).Children(func() { ui.Text("Copy") }))
//	})
//
// The elements are an ordinary row's; the glass is painted behind them,
// one surface over all of them, so that it merges where they nearly touch
// instead of showing two panes. The elements keep their own backgrounds,
// borders and hit areas.
type Group struct {
	// Style is the group's material, as Glass's.
	Style Style
	// Tint colors the glass, as Glass's.
	Tint style.Color
	// Clarity makes large groups clearer, as Glass's.
	Clarity float32
	// Radius is the corners of each element's pane, in DIPs.
	Radius float32
	// Merge is how smoothly panes blend into one surface, in DIPs: 0 is
	// 24, which bridges panes up to about 12 DIPs apart; a negative Merge
	// keeps them apart.
	Merge float32
}

// GroupElement is the row of a Group (NewGroup), whose Pane puts its
// elements on the glass.
type GroupElement struct {
	ui.Element
	m *groupMaterial
}

// NewGroup returns a row, laid out left to right, whose material paints
// g's glass behind the elements its Pane puts on it. A row of up to 8
// panes: the glass leaves out those after them.
func NewGroup(g Group) *GroupElement {
	m := &groupMaterial{g: g}
	el := ui.Row().Material(m)
	m.row = el
	return &GroupElement{Element: el, m: m}
}

// Pane puts el, an element inside the group's row, on the group's glass,
// and returns it. It paints the row again as el lays out anew, and leaves
// the glass as el goes.
func (g *GroupElement) Pane(el ui.Element) ui.Element {
	g.m.panes = append(g.m.panes, el)
	g.Element.Repaint()
	return el
}

// groupMaterial paints a group's glass behind its panes.
type groupMaterial struct {
	g     Group
	row   ui.Element
	panes []ui.Element
	rects []ui.Rect
}

// PaintMaterial paints the group's glass over the union of its panes.
func (m *groupMaterial) PaintMaterial(p *ui.Painter, box ui.Rect, _ [4]float32) {
	g := m.g
	m.panes = slices.DeleteFunc(m.panes, func(el ui.Element) bool { return !el.Valid() })
	if box.W <= 0 || box.H <= 0 || len(m.panes) == 0 {
		return
	}
	// Where the row is now, which its box is, and its panes within it.
	at := m.row.Bounds()
	rects := m.rects[:0]
	minSide := float32(math.MaxFloat32)
	for _, el := range m.panes {
		b := el.Bounds()
		if b.W <= 0 || b.H <= 0 {
			continue
		}
		b = ui.Rect{X: b.X - at.X, Y: b.Y - at.Y, W: b.W, H: b.H}
		rects = append(rects, b)
		minSide = min(minSide, b.W, b.H)
	}
	m.rects = rects
	if len(rects) == 0 {
		return
	}
	if p.Preferences().ReduceTransparency {
		for _, r := range rects {
			paintOpaque(p, ui.Rect{X: box.X + r.X, Y: box.Y + r.Y, W: r.W, H: r.H},
				[4]float32{g.Radius, g.Radius, g.Radius, g.Radius}, Glass{Style: g.Style, Tint: g.Tint})
		}
		return
	}
	mat := paneMaterial(minSide, p.Scale(), g.Clarity, g.Style == Clear, p.Theme().Dark)
	if p.Preferences().HighContrast {
		mat.rim = min(mat.rim+0.15, 1)
		mat.rimWidth = max(mat.rimWidth, 1.5)
	}
	var tint [4]float32
	if t := p.Theme().Resolve(g.Tint); t.A > 0 {
		tint = [4]float32{float32(t.R) / 255, float32(t.G) / 255, float32(t.B) / 255, float32(t.A) / 255 * 0.88}
	}
	merge := g.Merge
	if merge == 0 {
		merge = 24
	}
	groupShader().Draw(p, box, shader.Options{
		Uniforms: map[string]any{
			"Count":      len(rects),
			"Rects":      groupRects(rects),
			"Radii":      groupRadii(len(rects), g.Radius),
			"Bezel":      mat.bezel / p.Scale(),
			"Refraction": mat.refraction / p.Scale(),
			"Rim":        mat.rim,
			"RimWidth":   mat.rimWidth / p.Scale(),
			"Low":        mat.low,
			"High":       mat.high,
			"Curve":      mat.curve,
			"Saturation": mat.saturation,
			"Merge":      max(merge, 0),
			"Tint":       tint[:],
			"Light":      []float32{float32(math.Cos(float64(mat.light))), float32(math.Sin(float64(mat.light)))},
		},
		BackdropBlur: mat.blur / p.Scale(),
	})
}

// String describes the group, as the inspector shows it.
func (m *groupMaterial) String() string {
	return fmt.Sprintf("glass group(%d)", len(m.panes))
}

// groupRects lays out up to maxGroupPanes rects for the shader, in DIPs.
func groupRects(rects []ui.Rect) []float32 {
	out := make([]float32, maxGroupPanes*4)
	for i, r := range rects {
		if i >= maxGroupPanes {
			break
		}
		out[i*4], out[i*4+1], out[i*4+2], out[i*4+3] = r.X, r.Y, r.W, r.H
	}
	return out
}

func groupRadii(n int, radius float32) []float32 {
	out := make([]float32, maxGroupPanes)
	for i := range n {
		if i >= maxGroupPanes {
			break
		}
		out[i] = radius
	}
	return out
}

const maxGroupPanes = 8

// groupShader draws the union of the panes: one bezel around the whole
// surface, as the panes merge. It compiles the first time a group draws,
// not as the package initializes: compiling starts making its Metal
// library, so a process that links the plugin and never draws a group
// (one without windows) would make a Metal device for nothing.
var (
	groupShaderOnce sync.Once
	groupShaderVal  *shader.Shader
)

func groupShader() *shader.Shader {
	groupShaderOnce.Do(func() { groupShaderVal = shader.MustCompile(groupSource) })
	return groupShaderVal
}

const groupSource = `package main

var Count int
var Rects [32]float
var Radii [8]float
var Merge float
var Bezel float
var Refraction float
var Rim float
var RimWidth float
var Low float
var High float
var Curve float
var Saturation float
var Tint vec4
var Light vec2

func sdPane(p vec2, i int) float {
	r := vec4(Rects[i*4], Rects[i*4+1], Rects[i*4+2], Rects[i*4+3])
	h := r.zw / 2
	rad := min(Radii[i], min(h.x, h.y))
	q := abs(p - r.xy - h) - (h - vec2(rad, rad))
	m := max(q, vec2(0, 0))
	return length(m) + min(max(q.x, q.y), 0.0) - rad
}

func smin(a float, b float, k float) float {
	if k <= 0.0 {
		return min(a, b)
	}
	h := clamp(0.5+0.5*(b-a)/k, 0.0, 1.0)
	return mix(b, a, h) - k*h*(1.0-h)
}

func unionSDF(p vec2) float {
	d := 1.0e9
	for i := 0; i < 8; i++ {
		if i < Count {
			d = smin(d, sdPane(p, i), Merge)
		}
	}
	return d
}

func normalAt(p vec2) vec2 {
	e := 1.0 / pixelScale()
	n := vec2(unionSDF(p+vec2(e, 0))-unionSDF(p-vec2(e, 0)), unionSDF(p+vec2(0, e))-unionSDF(p-vec2(0, e)))
	l := length(n)
	if l < 0.00001 {
		return vec2(0, 1)
	}
	return n / l
}

func lens(t float, bezel float) float {
	if bezel <= 0.0 || t >= bezel {
		return 0.0
	}
	u := 1.0 - max(t, 0.0) / bezel
	v := 1.0 - u*u*u*u
	a := sqrt(v * sqrt(v))
	b := u*u*u
	n := sqrt(a*a + b*b)
	s := b / n
	c := a / n
	st := s / 1.5
	ct := sqrt(1.0 - st*st)
	return (s*ct - c*st) / (c*ct + s*st) / 1.118034
}

func tone(c vec3) vec3 {
	l := 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
	t := Low + (High-Low)*(1.0-pow(max(1.0-l, 0.0), Curve))
	k := (High - Low) * Saturation
	return clamp(vec3(t, t, t) + (c - vec3(l, l, l))*k, vec3(0, 0, 0), vec3(1, 1, 1))
}

func Fragment(dst vec4, pos vec2) vec4 {
	d := unionSDF(pos)
	a := clamp(0.5-d*pixelScale(), 0.0, 1.0)
	if a <= 0.0 {
		return vec4(0, 0, 0, 0)
	}
	t := max(-d, 0.0)
	n := vec2(0, 1)
	if t < Bezel || t < 3.0*RimWidth {
		n = normalAt(pos)
	}
	q := pos
	if t < Bezel {
		q = q - n*(Refraction*lens(t, Bezel))
	}
	c := tone(backdropSample(q).rgb)
	c = c + (Tint.rgb-c)*Tint.a
	if Rim > 0.0 && t < 3.0*RimWidth {
		r := t / RimWidth
		lit := Rim * exp(-r*r)
		l := abs(dot(n, Light))
		c = c + (vec3(l, l, l) - c) * lit
	}
	return vec4(c.x*a, c.y*a, c.z*a, a)
}
`
