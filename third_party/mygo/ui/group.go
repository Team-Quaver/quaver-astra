package ui

import "github.com/egoist/mygo/internal/scene"

// Opacity fades an element and what is inside it as one group, as CSS's
// opacity does (CSS Color 4, Compositing and Blending's group opacity):
// they render together into a layer, which is then drawn at the opacity,
// so that children overlapping one another, or the element's own
// background, show as one, not each through the others. A layer costs a
// pass of the GPU, so an element paints flat, each thing faded on its
// own, where that looks the same: where nothing it paints overlaps. It
// paints into its layer first, as what a faded element holds mostly
// overlaps (a background under its content), and when nothing in the
// layer does, flat in the same frame, and from then on; painted flat, it
// checks what it painted, and paints into the layer at once when some of
// it overlaps. What shows thus depends on what it paints alone, never on
// the frames before (a layer and flat ops round apart by a level), and a
// subtree paints twice in a frame only as it comes to overlap or stops.

// groupMark is how much of the scene there was as an element faded as a
// group began to paint, to take back what it painted.
type groupMark struct {
	ops, glyphs, glyphTransforms, images, stops, effects, words, wide int
	canvases, topCanvases                                             int
}

// groupMark returns where the scene is.
func (p *Painter) groupMark() groupMark {
	s, top := p.s, p.topScene()
	return groupMark{
		ops:             len(s.Ops),
		glyphs:          len(s.Glyphs),
		glyphTransforms: len(s.GlyphTransforms),
		images:          len(s.Images),
		stops:           len(s.Stops),
		effects:         len(s.Effects),
		words:           len(s.Words),
		wide:            len(s.Wide),
		canvases:        len(s.Canvases),
		topCanvases:     len(top.Canvases),
	}
}

// topScene returns the frame's top scene, where Canvas.Draw appends canvases.
func (p *Painter) topScene() *scene.Scene {
	if p.e.painter.s != nil {
		return p.e.painter.s
	}
	return p.s
}

// paintGroup paints id at (x, y), faded with what is inside it, as a
// group, and reports whether it painted it: through its layer
// (nodeExt.fading), unless that is too large, holds a web view or an
// effect reading its backdrop, which no layer shows, or holds nothing
// overlapping, which shows flat; or, unless false, flat, when what it
// painted the last time did not overlap, which it then checks
// (checkGroup).
func (p *Painter) paintGroup(id nodeID, x, y float32) bool {
	xe := p.e.x(id)
	st := xe.more.fading
	if st == nil {
		st = &effectState{group: true}
		xe.moreOf().fading = st
	}
	st = p.copyLayer(st)
	if st.apart {
		// Flat, what is inside it anew, the layer let go of.
		p.flatten(id, st)
		return false
	}
	m := p.groupMark()
	if !p.paintLayer(id, st, x, y) {
		if p.copying {
			p.flatten(id, st)
		} else {
			p.dropGroup(id, xe)
		}
		return false
	}
	sc := st.img.Scene
	over, flat := overlapping(sc, sc.Ops, scene.Rect{W: float32(st.bmp.w), H: float32(st.bmp.h)})
	if flat || !over {
		// What shows through the layer shows only flat; and apart, it
		// paints flat now, as it shows faded each on its own.
		p.takeBack(m, p.groupMark())
		st.apart = true
		p.flatten(id, st)
		return false
	}
	return true
}

// flatten has id, which painted into st, its layer, paint flat: what is
// inside it paints anew, rather than copy what it painted into the layer,
// whose texture it lets go of.
func (p *Painter) flatten(id nodeID, st *effectState) {
	if st.drawn {
		st.drawn = false
		p.e.forgetPaint(id)
	}
	if st.img != nil {
		// As when the element leaves, let the renderer reclaim the
		// texture once frames stop showing it, without waiting for GC.
		st.img.Transient = true
	}
	st.img, st.bmp = nil, nil
}

// letGoOfLayers has the layers of x's node, which leaves, transient: its
// group's (a page fading out as it leaves) and its Cache's or effect's.
// The renderers then free their textures once frames stop showing them,
// rather than once Go collects them, which its small heap may put off
// for minutes while each holds a texture as large as the element.
func letGoOfLayers(x *nodeExt) {
	if x.more.fading != nil && x.more.fading.img != nil {
		x.more.fading.img.Transient = true
	}
	if x.more.fx != nil && layerLetGo != nil {
		layerLetGo(x.more.fx)
	}
}

// dropGroup lets go of id's layer as a group, as it paints opaque or in
// a layer of another kind.
func (p *Painter) dropGroup(id nodeID, xe *nodeExt) {
	p.flatten(id, xe.more.fading)
	xe.moreOf().fading = nil
}

// checkGroup checks what id, faded with what is inside it and painted
// flat at (x, y) since m, painted: when some of it overlaps, it paints id
// into its layer in place of it, and so from the next frame on, reporting
// whether it switched to the layer.
func (p *Painter) checkGroup(id nodeID, x, y float32, m groupMark) bool {
	s := p.s
	c, sc := p.clip, p.scale
	if over, flat := overlapping(s, s.Ops[m.ops:], scene.Rect{X: c.X * sc, Y: c.Y * sc, W: c.W * sc, H: c.H * sc}); !over || flat {
		return false
	}
	st := p.copyLayer(p.e.x(id).more.fading)
	end := p.groupMark()
	if !p.paintLayer(id, st, x, y) {
		return false // too large for a layer: as it is
	}
	st.apart = false
	// The layer's op, drawn in place of what it painted flat.
	op := s.Ops[end.ops]
	img := s.ImageOf(&op)
	p.takeBack(m, end)
	if img != nil {
		op.ImageIdx = s.AddImage(img)
	}
	s.Ops = append(s.Ops, op)
	return true
}

// takeBack takes what was painted from m up to end out of the scene,
// keeping canvases appended after end (as checkGroup's layer).
func (p *Painter) takeBack(m, end groupMark) {
	s := p.s
	// What is taken back keeps no image or canvas alive.
	clear(s.Images[m.images:])
	clear(s.Effects[m.effects:])
	s.Ops, s.Glyphs, s.GlyphTransforms, s.Images, s.Stops = s.Ops[:m.ops], s.Glyphs[:m.glyphs], s.GlyphTransforms[:m.glyphTransforms], s.Images[:m.images], s.Stops[:m.stops]
	s.Effects, s.Words, s.Wide = s.Effects[:m.effects], s.Words[:m.words], s.Wide[:m.wide]
	s.Unkeep(int32(m.ops))
	s.Canvases = dropCanvases(s.Canvases, m.canvases, end.canvases)
	if top := p.topScene(); top != s {
		top.Canvases = dropCanvases(top.Canvases, m.topCanvases, end.topCanvases)
	}
}

// dropCanvases removes cs[from:to], keeping entries after to, and clears the
// vacated tail so discarded canvases are not kept alive.
func dropCanvases(cs []*scene.Image, from, to int) []*scene.Image {
	if from >= to {
		return cs
	}
	n := copy(cs[from:], cs[to:])
	clear(cs[from+n:])
	return cs[:from+n]
}

// groupOps is how many operations painting something overlapping checks
// pairwise: more of them count as overlapping.
const groupOps = 32

// overlapping reports whether two of ops, of s, paint over one another
// within clip and the clips they push, as far as their bounds tell, or
// more than groupOps paint there; and flat, whether one is a hole (a web
// view's) or an effect reading its backdrop, which would not show through
// a layer.
func overlapping(s *scene.Scene, ops []scene.Op, clip scene.Rect) (over, flat bool) {
	var boxes [groupOps]scene.Rect
	n := 0
	eachPainted(s, ops, clip, func(b scene.Rect, hole bool) bool {
		if hole {
			over, flat = false, true
			return false
		}
		if over || b.Empty() {
			return true
		}
		if n == len(boxes) {
			over = true
			return true
		}
		for _, o := range boxes[:n] {
			if b.X < o.X+o.W && o.X < b.X+b.W && b.Y < o.Y+o.H && o.Y < b.Y+b.H {
				over = true
				break
			}
		}
		boxes[n] = b
		n++
		return true
	})
	return over, flat
}

// blocksLayer reports whether op, of s, is a hole (a web view's) or an
// effect reading its backdrop, which would not show through a layer.
func blocksLayer(s *scene.Scene, op *scene.Op) bool {
	switch op.Kind {
	case scene.OpHole:
		return true
	case scene.OpEffect:
		return int(op.Start) < len(s.Effects) && s.Effects[op.Start].Effect != nil && s.Effects[op.Start].Effect.Backdrop
	}
	return false
}

// eachPainted calls fn with the box each op of ops, of s, paints in, as
// far as its bounds tell, within clip and the clips the ops push, until fn
// returns false; and with hole for a hole (a web view's) or an effect
// reading its backdrop, which would not show through a layer.
func eachPainted(s *scene.Scene, ops []scene.Op, clip scene.Rect, fn func(b scene.Rect, hole bool) bool) {
	var clips [8]scene.Rect
	depth := 0
	for i := range ops {
		op := &ops[i]
		var b scene.Rect
		hole := false
		switch op.Kind {
		case scene.OpPushClip:
			// Deeper than it keeps, a clip cuts nothing more.
			if depth < len(clips) {
				clips[depth] = clip
				clip = clip.Intersect(op.Transform.Bounds(op.Rect))
			}
			depth++
			continue
		case scene.OpPopClip:
			if depth--; depth >= 0 && depth < len(clips) {
				clip = clips[depth]
			}
			depth = max(depth, 0)
			continue
		case scene.OpHole, scene.OpEffect:
			hole = blocksLayer(s, op)
			b = op.Transform.Bounds(op.Rect)
		case scene.OpShadow:
			b = op.Cast
			if !op.Inset {
				e := 1.5*op.Blur + 1
				b = scene.Rect{X: op.Rect.X - e, Y: op.Rect.Y - e, W: op.Rect.W + 2*e, H: op.Rect.H + 2*e}
			}
			b = op.Transform.Bounds(b)
		case scene.OpGlyphs:
			b = glyphBounds(s, op)
		default:
			b = op.Transform.Bounds(op.Rect)
		}
		if !fn(b.Intersect(clip), hole) {
			return
		}
	}
}

// glyphBounds returns the box the glyphs of op cover, as the renderers
// draw them, in the scene's pixels.
func glyphBounds(s *scene.Scene, op *scene.Op) scene.Rect {
	var b scene.Rect
	if op.Start < 0 || op.End > int32(len(s.Glyphs)) {
		return b
	}
	for _, g := range s.Glyphs[op.Start:op.End] {
		// The GPU's renderers draw the bitmap's own size.
		r := scene.Rect{X: g.X, Y: g.Y, W: max(g.W, float32(g.UW)), H: max(g.H, float32(g.VH))}
		if gm := s.GlyphTransform(&g); gm.Set {
			r = gm.Bounds(r)
		}
		r = op.Transform.Bounds(r)
		if b.Empty() {
			b = r
			continue
		}
		x0, y0 := min(b.X, r.X), min(b.Y, r.Y)
		b = scene.Rect{X: x0, Y: y0, W: max(b.X+b.W, r.X+r.W) - x0, H: max(b.Y+b.H, r.Y+r.H) - y0}
	}
	return b
}
