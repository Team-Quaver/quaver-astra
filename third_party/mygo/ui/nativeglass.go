package ui

import (
	"slices"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// NativeGlassSpec is how an element asks for the system's glass
// (Element.NativeGlass): its style (0 regular, 1 clear) and tint, A 0 for
// none.
type NativeGlassSpec struct {
	Style int
	Tint  style.Color
}

// NativeGlassSupported reports whether the window's surface draws the
// system's glass, as macOS 26's NSGlassEffectView does: where it does not,
// NativeGlass does nothing, and a view draws its own material instead.
func (c *Context) NativeGlassSupported() bool {
	h, ok := c.e.host.(glassHost)
	return ok && h.nativeGlass()
}

// NativeGlassSupported reports whether the window's surface draws the
// system's glass, as Context.NativeGlassSupported does: a material asking
// for it (Element.NativeGlass) paints nothing of its own where it does.
func (p *Painter) NativeGlassSupported() bool { return p.e.ctx.NativeGlassSupported() }

// NativeGlass shows the system's glass in the element's box, rounded as
// its Radius, where the window's surface draws it (NativeGlassSupported):
// the element leaves a hole in the frame, after its background, and the
// system's glass view, under the surface, shows what is under the window
// there, as a WebView's page shows. What the element holds paints over
// the glass. The element paints the hole with Draw: an app's Draw on it
// replaces it. Calling NativeGlass again on the same element updates
// its placement and tint. Where the surface has no glass, it does nothing.
func (el Element) NativeGlass(spec NativeGlassSpec) Element {
	id := el.node()
	if id == 0 || !el.c.NativeGlassSupported() {
		return el
	}
	e := el.c.e
	g, _ := e.glass.(*glasses)
	if g == nil {
		g = &glasses{e: e}
		e.glass = g
		e.afterFrame(g.place)
	}
	// A new tint for the same element updates its existing placement.
	for _, ge := range g.elems {
		if ge.id == id && ge.gen == el.gen {
			ge.spec = spec
			g.dirty = true
			e.mark(id, dirtyPaint)
			return el
		}
	}
	ge := &glassElem{id: id, gen: el.gen, spec: spec}
	g.elems = append(g.elems, ge)
	g.dirty = true
	x := e.x(id)
	x.moreOf().draw = func(p *Painter, r Rect) { p.Hole(r, scene.Uniform(e.style(id).Radius)) }
	x.moreOf().gone = func() {
		g.elems = slices.DeleteFunc(g.elems, func(o *glassElem) bool { return o == ge })
		g.dirty = true
		e.wake()
	}
	e.mark(id, dirtyPaint)
	return el
}

// Hole leaves a hole in the frame, r rounded by radii (from the top-left
// corner clockwise), through which what is under the window's surface
// shows: the page of a WebView, or the system's glass (NativeGlass).
// What painted before it there is gone; what paints after it paints over
// it.
func (p *Painter) Hole(r Rect, radii [4]float32) {
	if r.W <= 0 || r.H <= 0 || p.opacity == 0 {
		return
	}
	s := p.scale
	p.add(scene.Op{Kind: scene.OpHole, Rect: p.snap(r), Radii: [4]float32{radii[0] * s, radii[1] * s, radii[2] * s, radii[3] * s},
		Continuous: continuousCorners, Opacity: p.opacity})
}

// glassHost is the side of a window's host that shows the system's glass
// under its surface.
type glassHost interface {
	nativeGlass() bool
	placeGlass(places []platform.GlassPlacement)
}

func (h *windowHost) nativeGlass() bool {
	s, ok := h.conn.Surface.(platform.GlassSurface)
	return ok && s.NativeGlassSupported()
}

func (h *windowHost) placeGlass(places []platform.GlassPlacement) {
	if s, ok := h.conn.Surface.(platform.GlassSurface); ok {
		s.PlaceGlass(places)
	}
}

// glasses are the elements of a window showing the system's glass.
type glasses struct {
	e      *engine
	elems  []*glassElem
	moved  uint32
	dirty  bool
	placed []platform.GlassPlacement
}

type glassElem struct {
	id   nodeID
	gen  uint32
	spec NativeGlassSpec
}

// place tells the window where the frame shows the system's glass, in the
// frames that moved boxes, unless it is where the last showed it.
func (g *glasses) place() {
	e := g.e
	if !g.dirty && g.moved == e.moved {
		return
	}
	g.dirty, g.moved = false, e.moved
	var list []platform.GlassPlacement
	for _, ge := range g.elems {
		if !e.alive(ge.id, ge.gen) || !e.shown(ge.id) || !e.n(ge.id).painted {
			continue
		}
		b := e.absRect(ge.id)
		v := e.clipOf(ge.id).Intersect(b)
		if b.Empty() || v.Empty() {
			continue
		}
		var tint *platform.Color
		if t := e.theme.Resolve(ge.spec.Tint); t.A > 0 {
			tint = &platform.Color{R: t.R, G: t.G, B: t.B, A: t.A}
		}
		r := float64(e.style(ge.id).Radius)
		list = append(list, platform.GlassPlacement{
			ID: uint64(ge.gen)<<32 | uint64(ge.id), Frame: rectF(b), Clip: rectF(v),
			Radii: [4]float64{r, r, r, r}, CornerRadius: r, Style: ge.spec.Style, Tint: tint,
		})
	}
	e.windowGlass(list)
	if slices.EqualFunc(list, g.placed, sameGlassPlacement) {
		return
	}
	g.placed = list
	if h, ok := e.host.(glassHost); ok {
		h.placeGlass(list)
	}
}

// sameGlassPlacement reports whether a and b place the same glass.
func sameGlassPlacement(a, b platform.GlassPlacement) bool {
	if a.ID != b.ID || a.Frame != b.Frame || a.Clip != b.Clip || a.Radii != b.Radii ||
		a.CornerRadius != b.CornerRadius || a.Style != b.Style || (a.Tint == nil) != (b.Tint == nil) {
		return false
	}
	return a.Tint == nil || *a.Tint == *b.Tint
}
