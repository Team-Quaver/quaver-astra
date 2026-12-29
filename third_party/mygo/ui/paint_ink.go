package ui

import (
	"github.com/egoist/mygo/internal/scene"
)

// An element's ink is the area within which it and what is inside it
// paint, from its box: its box grown by how far its shadows, its text's
// shadows, its blur, its effect and a focus ring reach, what its Draw
// functions painted, and the ink of its children, unless it clips them.
// Painting leaves out an element whose ink shows nowhere in the clip,
// with what is inside it, as before 1.0 and as browsers skip what lies
// outside the cull rect by its visual overflow: the rows of a long column
// in a scroll view, which clips the column but not each row, paint only
// where they show.
//
// An element moved by a pose or a transition, or sticky, has no ink to
// tell (unbounded), nor do those around it: they paint. Nor does one
// whose Draw functions paint again, or whose text has no layout yet,
// until it painted: what they paint is unknown until then.

// noInkCull has painting leave out nothing by its ink, for tests that
// compare.
var noInkCull = false

// inkCache is an element's ink, relative to its corner, as it was when
// paint (engine.paints) found it, which holds while the element and what
// is inside it are not marked to paint again: what moves, grows, changes
// style or comes and goes inside it marks it (engine.mark).
type inkCache struct {
	r     Rect
	paint uint32
	ok    bool
}

// inkOf returns the ink of id, relative to its corner (for a group, its
// flow parent's), and false where it has none to tell.
func (e *engine) inkOf(id nodeID) (Rect, bool) {
	n := e.n(id)
	c := &e.inks[id]
	if c.ok && (c.paint == uint32(e.paints) || n.dirty&(dirtyPaint|dirtyRedraw|dirtyPaint<<16) == 0) {
		return c.r, c.r != unbounded
	}
	r, keep := e.ink(id)
	c = &e.inks[id]
	c.r, c.paint, c.ok = r, uint32(e.paints), keep
	return r, r != unbounded
}

// unmarkPaint clears id's marks to paint again, and lets go of its ink
// unless this paint found it: it is from before what marked id.
func (e *engine) unmarkPaint(id nodeID) {
	const marks = dirtyPaint | dirtyRedraw | dirtyPaint<<16
	n := e.n(id)
	if n.dirty&marks == 0 {
		return
	}
	n.dirty &^= marks
	if c := &e.inks[id]; c.paint != uint32(e.paints) {
		c.ok = false
	}
}

// ink works out the ink of id (inkOf), and whether it holds until id is
// marked to paint again: not while what it paints is unknown.
func (e *engine) ink(id nodeID) (Rect, bool) {
	n := e.n(id)
	if n.flags&(flagPosed|flagMoving) != 0 || n.lifted || e.isSticky(id) {
		return unbounded, true
	}
	var r Rect
	clips := false
	if n.kind != kindGroup {
		st := e.paintStyle(id)
		if st.Invisible {
			return Rect{}, true
		}
		// As engine.reach with its layer, which would link what paints
		// layers into every app.
		reach, blur := e.reach(id, false), max(st.Blur, 0)
		if xe := e.ext[id]; xe != nil && xe.more.fx != nil && layerReach != nil {
			fm, fb := layerReach(xe.more.fx)
			reach, blur = max(reach, fm), max(blur, fb)
		}
		if runsBlur != nil && n.kind == kindText {
			// Its blurred runs' (richtext_blur.go).
			blur = max(blur, runsBlur(e, id))
		}
		m := reach + 3*blur + 4 // and the theme's focus ring
		if e.focused == id {
			m = max(m, e.ringOutset(id)+1)
		}
		if n.kind == kindText {
			tc := &e.tcache[id]
			if !tc.ok || tc.l == nil {
				return unbounded, false
			}
			l := tc.l
			if l.Width > n.w || l.Height > n.h {
				return unbounded, true // its words run past its box
			}
			// Glyphs reach past their lines' boxes, as a tall one does over
			// a tight line height.
			m += l.Params.Style.FontSize()
		}
		r = Rect{-m, -m, n.w + 2*m, n.h + 2*m}
		if xe := e.ext[id]; xe != nil && (xe.more.draw != nil || xe.more.drawOver != nil || xe.more.rules != nil && xe.more.rules.debug) {
			if !xe.more.drawnInk || n.dirty&(dirtyPaint|dirtyRedraw) != 0 || xe.more.rules != nil && xe.more.rules.debug {
				return unbounded, false
			}
			if xe.more.drawInk == unbounded {
				return unbounded, true
			}
			r = union(r, xe.more.drawInk)
		}
		clips = st.clipsBoth()
	}
	if clips {
		// What is inside it shows only in its box.
		return r, true
	}
	if n.deferred {
		return r, false
	}
	if xe := e.ext[id]; xe != nil && xe.more.flow != nil && xe.more.flow.valid {
		return union(r, xe.more.flow.inkRect()), true
	}
	keep := true
	for c := n.first; c != 0; c = e.n(c).next {
		cn := e.n(c)
		if cn.flags&flagHidden != 0 {
			continue
		}
		cr, ok := e.inkOf(c)
		if !ok {
			return unbounded, keep && e.inks[c].ok
		}
		keep = keep && e.inks[c].ok
		cr.X += cn.x
		cr.Y += cn.y
		r = union(r, cr)
	}
	return r, keep
}

// union returns the smallest rectangle holding a and b, either of them
// where the other is empty.
func union(a, b Rect) Rect {
	switch {
	case b.Empty():
		return a
	case a.Empty():
		return b
	}
	x0, y0 := min(a.X, b.X), min(a.Y, b.Y)
	return Rect{x0, y0, max(a.X+a.W, b.X+b.W) - x0, max(a.Y+a.H, b.Y+b.H) - y0}
}

// drawnInk notes what id's Draw or DrawOver function painted into the
// painter's scene from op from on (nodeExt.drawInk), as id's box is box,
// anew if first, else with what the other painted; spilled is
// engine.spilled before it painted.
func (p *Painter) drawnInk(id nodeID, box Rect, from int, spilled uint64, first bool) {
	m := p.e.x(id).moreOf()
	if first {
		m.drawInk, m.drawnInk = Rect{}, true
	}
	if m.drawInk == unbounded {
		return
	}
	if p.xf.Set || p.e.spilled() != spilled {
		// Under a pose, where, in its own space, is not told; nor where
		// paths spilled into a layer painted (pathSpill).
		m.drawInk = unbounded
		return
	}
	b, ok := opsInk(p.s, from)
	if !ok {
		m.drawInk = unbounded
		return
	}
	if b.Empty() {
		return
	}
	s := p.scale
	m.drawInk = union(m.drawInk, Rect{b.X/s - box.X, b.Y/s - box.Y, b.W / s, b.H / s})
}

// opsInk returns the bounds of what the ops of s from from on paint, in
// its pixels, and false where it does not tell.
func opsInk(s *scene.Scene, from int) (scene.Rect, bool) {
	var x0, y0, x1, y1 float32
	none := true
	add := func(r scene.Rect, m scene.Affine, grow float32) {
		if m.Set {
			r = m.Bounds(r)
		}
		grow += 2 // the edges' antialiasing, and a pixel of rounding
		if none {
			x0, y0, x1, y1, none = r.X-grow, r.Y-grow, r.X+r.W+grow, r.Y+r.H+grow, false
			return
		}
		x0, y0, x1, y1 = min(x0, r.X-grow), min(y0, r.Y-grow), max(x1, r.X+r.W+grow), max(y1, r.Y+r.H+grow)
	}
	for i := from; i < len(s.Ops); i++ {
		op := &s.Ops[i]
		switch op.Kind {
		case scene.OpPushClip, scene.OpPopClip:
			// Paints nothing.
		case scene.OpFill, scene.OpImage, scene.OpEffect, scene.OpHole:
			if op.Rect.Empty() {
				if op.Kind == scene.OpImage {
					return scene.Rect{}, false // placed later, as a layer of paths
				}
				continue
			}
			add(op.Rect, op.Transform, 3*max(op.Blur, 0))
		case scene.OpShadow:
			if op.Inset {
				add(op.Cast, op.Transform, 0)
			} else {
				e := 1.5*op.Blur + 1
				add(scene.Rect{X: op.Rect.X - e, Y: op.Rect.Y - e, W: op.Rect.W + 2*e, H: op.Rect.H + 2*e}, op.Transform, 0)
			}
		case scene.OpGlyphs:
			if op.Rect.W > 0 && op.Rect.H > 0 {
				add(op.Rect, op.Transform, 0)
			}
			for gi := op.Start; gi < op.End; gi++ {
				g := &s.Glyphs[gi]
				m := op.Transform
				if g.TransformIdx != 0 {
					if gm := s.GlyphTransform(g); gm.Set {
						m = m.Mul(gm)
					}
				}
				add(scene.Rect{X: g.X, Y: g.Y, W: max(g.W, float32(g.UW)), H: max(g.H, float32(g.VH))}, m, 0)
			}
		default:
			return scene.Rect{}, false
		}
	}
	if none {
		return scene.Rect{}, true
	}
	return scene.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, true
}

// inkOutOfView reports whether nothing of what id, at (x, y), and what is
// inside it paint shows in the painter's clip, by its ink.
func (p *Painter) inkOutOfView(id nodeID, x, y float32) bool {
	if p.clip == unbounded || p.copying || noInkCull {
		return false
	}
	r, ok := p.e.inkOf(id)
	if !ok {
		return false
	}
	r.X += x
	r.Y += y
	return r.Empty() || p.clip.Intersect(r).Empty()
}
