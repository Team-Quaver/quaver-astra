package ui

import (
	"image"
	"math"
	"slices"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// What package ui/shader paints with: shaders' effects (scene.Effect)
// that the renderers draw, with the uniforms and images they read. Apps
// that draw no shader link none of it.

// ShaderInput is what the effect of a shader of package ui/shader reads:
// the words of its uniforms' lanes, the words a wide gamut reads in their
// place (nil when the same), from EffectWords, and up to four bitmaps
// (nil for none).
type ShaderInput struct {
	Uniforms, WideUniforms []uint32
	Images                 [4]*Bitmap
	// Blur, for a shader reading its backdrop, is the standard deviation
	// of the backdrop's blur, in pixels.
	Blur float32
}

// EffectBackdrop is where the backdrop of an effect lies (Painter.
// EffectBackdrop), as the renderers capture it: ToFrame maps a point in
// DIPs from a corner to the frame's pixels (x' = ToFrame[0]·(x, y, 1), y'
// = ToFrame[1]·(x, y, 1)); the texels start at Origin, in the frame's
// pixels, each Down pixels across, W×H of them.
type EffectBackdrop struct {
	ToFrame [2][3]float32
	Origin  [2]float32
	Down    float32
	W, H    int
}

// EffectColor returns c as a parameter of an effect: straight RGBA from 0
// to 1, its sRGB value, and wide, its color in extended sRGB, which a
// renderer drawing a wide gamut reads in its place: the same, but for a
// color outside the sRGB gamut (style.Oklch, style.P3).
func (p *Painter) EffectColor(c style.Color) (srgb, wide [4]float32) {
	c = p.e.theme.Resolve(c)
	srgb = [4]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255, float32(c.A) / 255}
	wide = srgb
	if a, ok := wideRGBA(c); ok {
		wide = a
		p.addWide(scene.WideColors{Color: a, Set: scene.WideColor})
	}
	return srgb, wide
}

// EffectBackdrop returns where the backdrop of an effect over r, in DIPs,
// blurred by blur pixels, lies, its points from inset, in pixels from the
// corner of r on the pixel grid: what the renderers read for it.
func (p *Painter) EffectBackdrop(r Rect, blur float32, inset Point) EffectBackdrop {
	rect := p.snap(r)
	m := p.xf
	bk := p.s.BackdropOf(m.Bounds(rect), blur, p.s.Width, p.s.Height)
	w, h := bk.Size()
	cx, cy := rect.X+inset.X, rect.Y+inset.Y
	a, b, c, d, x, y := float32(1), float32(0), float32(0), float32(1), float32(0), float32(0)
	if m.Set {
		a, b, c, d, x, y = m.A, m.B, m.C, m.D, m.X, m.Y
	}
	s := p.scale
	return EffectBackdrop{
		ToFrame: [2][3]float32{{a * s, c * s, a*cx + c*cy + x}, {b * s, d * s, b*cx + d*cy + y}},
		Origin:  [2]float32{float32(bk.Area.Min.X), float32(bk.Area.Min.Y)},
		Down:    float32(bk.Down),
		W:       w, H: h,
	}
}

// op returns the effect op of fx reading in.
func (in *ShaderInput) op(fx *scene.Effect) scene.EffectOp {
	op := scene.EffectOp{Effect: fx, Uniforms: in.Uniforms, WideUniforms: in.WideUniforms, Blur: in.Blur}
	for i, b := range in.Images {
		if b != nil {
			op.Images[i] = b.img
		}
	}
	return op
}

// EffectWords returns n words, zero, for the uniforms of an effect this
// frame paints (ShaderInput), which last until the frame is drawn.
func (p *Painter) EffectWords(n int) []uint32 {
	at := len(p.s.Words)
	p.s.Words = slices.Grow(p.s.Words, n)[:at+n]
	w := p.s.Words[at : at+n : at+n]
	clear(w)
	return w
}

// keepWords copies words of the last scene into this one's.
func (p *Painter) keepWords(w []uint32) []uint32 {
	if w == nil {
		return nil
	}
	n := p.EffectWords(len(w))
	copy(n, w)
	return n
}

// copyEffects and paintEffect are (*Painter).copyEffects and
// paintEffect once a view paints an effect, nil before: apps that paint
// none link none of it.
var (
	copyEffects func(p *Painter, from int, dGl int32)
	paintEffect func(p *Painter, id nodeID, st any, x, y float32) bool
)

// enableEffects links what paints effects.
func enableEffects() { copyEffects = (*Painter).copyEffects }

// copyEffects points the effect ops copied from the last scene, from
// p.s.Ops[from:], at copies of their effects in this one, their glyphs
// moved by dGl.
func (p *Painter) copyEffects(from int, dGl int32) {
	for i := from; i < len(p.s.Ops); i++ {
		op := &p.s.Ops[i]
		if op.Kind != scene.OpEffect || int(op.Start) >= len(p.prev.Effects) {
			continue
		}
		fx := p.prev.Effects[op.Start]
		fx.Uniforms, fx.WideUniforms, fx.Instances = p.keepWords(fx.Uniforms), p.keepWords(fx.WideUniforms), p.keepWords(fx.Instances)
		if fx.Glyphs != ([2]int32{}) {
			fx.Glyphs[0] += dGl
			fx.Glyphs[1] += dGl
		}
		op.Start = int32(len(p.s.Effects))
		p.s.Effects = append(p.s.Effects, fx)
	}
}

// ShaderEffect paints the rectangle r rounded by radius, in DIPs, with fx,
// the effect of a shader of package ui/shader, reading in. Only this
// module's packages make such effects.
func (p *Painter) ShaderEffect(fx *scene.Effect, r Rect, radius float32, in ShaderInput) {
	if fx == nil || r.W <= 0 || r.H <= 0 {
		return
	}
	enableEffects()
	p.add(scene.Op{Kind: scene.OpEffect, Rect: p.snap(r), Radii: p.radii(radius), Continuous: continuousCorners,
		Start: int32(len(p.s.Effects))})
	p.s.Effects = append(p.s.Effects, in.op(fx))
}

// ShaderInstances paints quads, rectangles in DIPs each rounded by
// radius, with fx, reading in, in one op, which the GPU's renderers draw
// with one instanced draw: quad i reads stride floats of data from
// data[i*stride:], at most scene.MaxInstanceData of them. Only this
// module's packages make such effects.
func (p *Painter) ShaderInstances(fx *scene.Effect, quads []Rect, data []float32, stride int, radius float32, in ShaderInput) {
	if fx == nil || len(quads) == 0 || stride < 0 || stride > scene.MaxInstanceData || len(data) < len(quads)*stride {
		return
	}
	enableEffects()
	// The renderers' code for them, which apps drawing none leave out.
	gpu.EnableInstances()
	raster.EnableInstances()
	at := len(p.s.Words)
	n := scene.InstanceHead + stride
	words := p.EffectWords(len(quads) * n)
	var bounds scene.Rect
	for i, r := range quads {
		w := words[i*n : (i+1)*n]
		var q scene.Rect
		if r.W > 0 && r.H > 0 {
			q = p.snap(r)
		}
		for k, v := range [scene.InstanceHead]float32{q.X, q.Y, q.W, q.H, r.W, r.H} {
			w[k] = math.Float32bits(v)
		}
		for k, v := range data[i*stride : (i+1)*stride] {
			w[scene.InstanceHead+k] = math.Float32bits(v)
		}
		if q.Empty() {
			continue
		}
		if bounds.Empty() {
			bounds = q
		} else {
			x0, y0 := min(bounds.X, q.X), min(bounds.Y, q.Y)
			x1, y1 := max(bounds.X+bounds.W, q.X+q.W), max(bounds.Y+bounds.H, q.Y+q.H)
			bounds = scene.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
		}
	}
	if bounds.Empty() {
		p.s.Words = p.s.Words[:at]
		return
	}
	p.add(scene.Op{Kind: scene.OpEffect, Rect: bounds, Radii: p.radii(radius), Continuous: continuousCorners,
		Start: int32(len(p.s.Effects))})
	op := in.op(fx)
	op.Instances, op.InstanceWords = words, int32(n)
	p.s.Effects = append(p.s.Effects, op)
}

// ShaderFill paints the text and paths that fn paints with fx, the effect
// of a shader of package ui/shader, in place of their colors: each pixel
// the shader's color times the shape's coverage. box, in DIPs, is the box
// the shader fills, whose top left corner its positions start from.
// Glyphs of color, as emoji, keep their colors, and what fn paints
// besides paints as it would. Only this module's packages make such
// effects.
func (p *Painter) ShaderFill(fx *scene.Effect, box Rect, in ShaderInput, fn func()) {
	if fx == nil || fn == nil {
		return
	}
	enableEffects()
	start := len(p.s.Ops)
	// Glyphs the shader fills are masks of their coverage, which subpixel
	// glyphs, rasterized for the background under them, are not.
	opaque := p.opaque
	p.opaque = false
	fn()
	p.opaque = opaque
	origin := p.snap(box)
	at := p.xf
	tail := append([]scene.Op(nil), p.s.Ops[start:]...)
	p.s.Ops = p.s.Ops[:start]
	// Rewritten: what was copied in it is no longer as it was.
	p.s.Unkeep(int32(start))
	for _, op := range tail {
		if op.Kind != scene.OpGlyphs || op.End <= op.Start {
			p.s.Ops = append(p.s.Ops, op)
			continue
		}
		masks := int32(len(p.s.Glyphs))
		var bounds scene.Rect
		for _, g := range p.s.Glyphs[op.Start:op.End] {
			if g.Colored {
				continue
			}
			g.Subpixel = false
			p.s.Glyphs = append(p.s.Glyphs, g)
			gb := scene.Rect{X: float32(math.Floor(float64(g.X))), Y: float32(math.Floor(float64(g.Y))), W: g.W + 1, H: g.H + 1}
			if masks == int32(len(p.s.Glyphs))-1 {
				bounds = gb
			} else {
				x0, y0 := min(bounds.X, gb.X), min(bounds.Y, gb.Y)
				x1, y1 := max(bounds.X+bounds.W, gb.X+gb.W), max(bounds.Y+bounds.H, gb.Y+gb.H)
				bounds = scene.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
			}
		}
		end := int32(len(p.s.Glyphs))
		if end == masks {
			p.s.Ops = append(p.s.Ops, op) // color only
			continue
		}
		ox, oy := origin.X, origin.Y
		if op.Transform != at {
			if inv, ok := op.Transform.Inverse(); ok {
				ox, oy = inv.Point(at.Point(ox, oy))
			}
		}
		p.s.Ops = append(p.s.Ops, scene.Op{Kind: scene.OpEffect, Rect: bounds, Transform: op.Transform,
			Start: int32(len(p.s.Effects)), Opacity: op.Opacity})
		fop := in.op(fx)
		fop.Glyphs, fop.Origin = [2]int32{masks, end}, [2]float32{ox, oy}
		p.s.Effects = append(p.s.Effects, fop)
		if end-masks < op.End-op.Start {
			c := op
			c.Start = int32(len(p.s.Glyphs))
			for _, g := range p.s.Glyphs[op.Start:op.End] {
				if g.Colored {
					p.s.Glyphs = append(p.s.Glyphs, g)
				}
			}
			c.End = int32(len(p.s.Glyphs))
			p.s.Ops = append(p.s.Ops, c)
		}
	}
}

// ShapeText lays out s in style st, wrapped at width (0 for none), for
// Painter.Text, as Context.ShapeText does.
func (p *Painter) ShapeText(s string, st style.Attr, width float32) *TextLayout {
	return p.e.ctx.ShapeText(s, st, width)
}

// ShapeRichText lays spans out as Context.ShapeRichText does, in the
// painter's text system: the window's, or that of RenderDraw.
func (p *Painter) ShapeRichText(spans []Span, st style.Attr, width float32) *TextLayout {
	return p.e.ctx.ShapeRichText(spans, st, width)
}

// ShapeRichTextWith lays spans out as Context.ShapeRichTextWith does, in
// the painter's text system: the window's, or that of RenderDraw.
func (p *Painter) ShapeRichTextWith(spans []Span, st style.Attr, shape TextShape) *TextLayout {
	return p.e.ctx.ShapeRichTextWith(spans, st, shape)
}

// ElementEffect draws an element in place of the element as it is, from
// its content, rendered with its children into a layer of its own
// (Element.Effect): a shader of package ui/shader (shader.Effect).
type ElementEffect interface {
	// EffectMargin is how far beyond the element's box, in DIPs, the
	// effect reads its content and draws.
	EffectMargin() Point
	// PaintEffect paints the element from content, its pixels, whose
	// corner is at inset in them from the box's.
	PaintEffect(p *Painter, box Rect, content *Bitmap, inset Point)
}

// effectState is an element's layer: the content it renders, with its
// children, into a bitmap, and what it draws of it: an effect
// (Element.Effect), or the bitmap, blurred (Element.Blur) or as it is
// (Element.Cache).
type effectState struct {
	fx  ElementEffect
	img *scene.Image
	bmp *Bitmap
	// cache keeps the layer as long as what it holds paints the same;
	// slide keeps it while a router slide translates the page, and freeze
	// skips child repaints of an outgoing inert page while it slides away;
	// blur blurs it by so many DIPs.
	cache  bool
	slide  bool
	freeze bool
	blur   float32
	// group says it fades as a group (s.Opacity, group.go), drawn
	// at the element's opacity.
	group bool
	// apart says nothing the group painted into it overlapped: it
	// paints flat (group.go).
	apart bool
	// What the content was last rendered for: where the element's corner
	// was within the layer's first pixel, its scale, its look (its style
	// but for what the layer takes: its pose and opacity), its focus ring
	// and the theme.
	x0, y0 float32
	scale  float32
	look   cstyle
	ring   bool
	theme  *Theme
	drawn  bool
	stale  bool // content changed in a frame that did not draw the layer
	// atlases are the generations of the glyph atlases its glyphs are
	// in: atlases that made room since moved them, or left them out.
	atlases [2]uint64
	// fleeting says it drew masks that last for its frame alone
	// (System.TransientUses): it renders again in the next, as renderers
	// may draw it from its scene later, having freed its texture.
	fleeting bool
}

// maxEffectLayer bounds the side of an effect's layer, in pixels.
const maxEffectLayer = 8192

// effectLayerStep is the multiple of pixels a layer's canvas is made in,
// as Chromium makes the textures of its render passes: one a little
// larger than the content holds it as the element's edges cross pixels on
// the way of an animation, or as its text grows, rather than a texture
// made for each size. The content draws into the canvas's top left part
// (scene.Scene.Drawn), which the layer shows. A canvas two steps larger
// than the content is made smaller again.
const effectLayerStep = 64

// layerSide is the side of a layer's canvas holding n pixels: n rounded
// up to a step.
func layerSide(n int) int {
	return min((n+effectLayerStep-1)/effectLayerStep*effectLayerStep, maxEffectLayer)
}

// Effect draws the element through fx, from its content, as SwiftUI's
// effects do (shader.Effect): the element with its children renders into
// a layer, which fx paints, nil for none. The content renders again only
// as it changes, the element's style, its children or its size: a change
// of the effect's own, as its uniforms', with Repaint paints the effect
// alone. The element's Draw is part of its content; a drawing that
// changes belongs in a child, whose Repaint renders the content again.
func (el Element) Effect(fx ElementEffect) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		if fx == nil {
			if st, ok := e.x(id).more.fx.(*effectState); ok {
				st.fx = nil
				e.dropLayer(id, st)
			}
		} else {
			e.layer(id).fx = fx
		}
		// What is inside it renders as it did: the effect alone paints
		// anew, or what is inside paints in the window (dropLayer).
		e.mark(id, dirtyRedraw)
	}
	return el
}

// Cache keeps what the element paints, with its children, in a bitmap of
// the GPU that frames draw as one image, as Flutter's RepaintBoundary and
// SwiftUI's drawingGroup do: for a still subtree that costs much to draw,
// as a card of gradients, masks and large shadows, under or around
// something that changes. A frame painting the element again, as a pose
// or an opacity of its own animates, draws the bitmap, not what it holds;
// the bitmap is drawn again only as what is inside it changes: its style,
// its children, its size or its place within a pixel, a Repaint of what
// it holds, the theme. Its own Draw is part of what it holds, which a
// Repaint of the element does not paint again: a drawing that changes
// belongs in a child.
//
// The bitmap holds the element's box and what its shadows and focus ring
// paint around it, and what its children paint beyond it unless it clips
// them (Overflow), in pixels of the scale it shows at: posed larger or
// smaller, it renders at that size, as text does, while its pose rests,
// and in steps of about 9% while an animation scales it. As in an
// effect's layer, web views inside it do not show, and a subtree larger
// than 8192 pixels across paints as it is. Hit testing, focus and
// accessibility do not change: only what shows.
//
// Its text keeps its subpixels (ClearType on Windows) only where an
// opaque background painted in the bitmap lies under it, the element's
// own (s.Background) or a child's, as Chromium's layers keep LCD text
// only over what they paint opaque themselves: a pixel of the bitmap holds
// one coverage, not the three of subpixels, and what lies under the
// element in the window is not in it. Elsewhere its text is smoothed in
// grayscale. An element cached over an opaque background keeps its
// text's subpixels with that background as its own:
//
//	ui.Box().Style(s.Background(s.RGB(255, 255, 255))).Children(chartBase).Cache()
func (el Element) Cache() Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		e.layer(id).cache = true
		e.mark(id, dirtyPaint)
	}
	return el
}

// Blur blurs the element, with its children, by sigma DIPs, the standard
// deviation of a Gaussian, as CSS's filter: blur() does: what it paints
// spreads that far around, transparent beyond. It renders into a bitmap
// first, as Cache does, about 3 sigma larger each way, which a change of
// the blur alone blurs again without painting what it holds: a blur that
// animates, as a signal a Transition or an Effect moves, costs the blur
// alone. 0 blurs nothing, and paints the element as it is; an element
// with an Effect draws through it instead. Hit testing, focus and
// accessibility do not change: only what shows.
//
//	ui.Box().Style(card).Blur(func() float64 { return 8 * hidden.Get() })
//
// A run of a RichText (a Text, Textf or Link inside it) blurs its words
// alone, where they are in the lines or where its Pose shows them, the
// words beside them crisp and the lines laid out as they were: a title
// whose letters come into focus one by one. Its words render into their
// layer again each time the paragraph paints.
//
//	ui.RichText(func() {
//		for i, r := range "Title" {
//			ui.Text(string(r)).Blur(func() float64 { return 8 * (1 - shown(i)) })
//		}
//	})
func (el Element) Blur[V FloatValue](sigma V) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		run := e.n(id).kind == kindRun
		if run {
			blurRuns()
		}
		bindFloat(sigma, func(v float64) {
			if el.node() == 0 {
				return
			}
			st := e.layer(id)
			if b := max(float32(v), 0); b != st.blur {
				st.blur = b
				// The blur alone, of what the layer holds; a run's
				// paragraph paints its words again (richtext_blur.go).
				e.mark(id, dirtyRedraw)
			}
		})
		if run && e.inline != nil {
			// Its paragraph paints it apart from the others.
			e.inline.runChanged(id)
		}
	}
	return el
}

// layer returns the layer of id, made the first time, and links what
// paints layers.
func (e *engine) layer(id nodeID) *effectState {
	x := e.x(id)
	if st, ok := x.more.fx.(*effectState); ok {
		return st
	}
	enableEffects()
	paintEffect = func(p *Painter, id nodeID, st any, x, y float32) bool {
		return p.paintLayer(id, p.copyLayer(st.(*effectState)), x, y)
	}
	layerDrawn = effectDrawn
	layerReach = effectReach
	layerLetGo = effectLetGo
	st := &effectState{}
	x.moreOf().fx = st
	return st
}

// setSlideLayer keeps id in a temporary GPU layer while a router slide
// translates it, dropping the layer when on is false. When freeze is true
// (an outgoing inert page), child repaints do not re-render the snapshot
// while the slide runs.
func (e *engine) setSlideLayer(id nodeID, on, freeze bool) {
	if id == 0 {
		return
	}
	if on {
		st := e.layer(id)
		if !st.slide || st.freeze != freeze {
			st.slide = true
			st.freeze = freeze
			st.apart = false
			e.mark(id, dirtyPaint)
		}
		return
	}
	if x := e.ext[id]; x != nil {
		if st, ok := x.more.fx.(*effectState); ok && st.slide {
			st.slide, st.freeze, st.apart = false, false, false
			e.dropLayer(id, st)
			if x.more.fx == nil && st.img != nil {
				// Its texture freed once frames stop drawing it, rather
				// than once Go collects it, as each slide makes its own.
				st.img.Transient = true
			}
			e.mark(id, dirtyPaint)
		}
	}
}

// dropLayer forgets id's layer once nothing asks for it.
func (e *engine) dropLayer(id nodeID, st *effectState) {
	if st.fx == nil && !st.cache && !st.slide && st.blur == 0 {
		e.x(id).moreOf().fx = nil
		if st.drawn {
			// What is inside painted into the layer, whose scene its
			// ranges are of: it paints anew in the window's.
			st.drawn = false
			e.forgetPaint(id)
		}
	}
}

// copyLayer returns the layer to paint st's element through: st, or,
// painting a copy of it elsewhere (Painter.copying), one of the copy's,
// as it is: the element's layer, which the scene of the frame draws in
// place, keeps what it rendered there, at its pixel offset and size.
func (p *Painter) copyLayer(st *effectState) *effectState {
	if !p.copying || p.copies == nil {
		return st
	}
	c := p.copies[st]
	if c == nil {
		c = &effectState{}
		p.copies[st] = c
	}
	c.stale = c.stale || st.stale
	c.fx, c.cache, c.slide, c.freeze, c.blur, c.group = st.fx, st.cache, st.slide, st.freeze, st.blur, st.group
	return c
}

// paintLayer paints id at (x, y) through its layer, and reports whether
// it did: an element too large for a layer, or with nothing to draw it
// through, paints as it is. The painter is posed, clipped and faded as
// the element is.
func (p *Painter) paintLayer(id nodeID, st *effectState, x, y float32) (inLayer bool) {
	e := p.e
	defer func() {
		if !inLayer && st.drawn {
			// What is inside painted into the layer, whose scene its
			// ranges are of: it paints anew in the window's.
			st.drawn = false
			e.forgetPaint(id)
		}
	}()
	if st.fx == nil && !st.cache && !st.slide && st.blur <= 0 && !st.group {
		return false
	}
	slideOnly := st.slide && st.fx == nil && !st.cache && st.blur <= 0 && !st.group
	if slideOnly && st.apart {
		return false
	}
	n := e.n(id)
	var m Point
	if st.fx != nil {
		m = st.fx.EffectMargin()
		m.X, m.Y = max(m.X, 0), max(m.Y, 0)
	} else {
		r := e.inkMargin(id)
		m = Point{r, r}
		if st.blur > 0 {
			m.X += 3 * st.blur
			m.Y += 3 * st.blur
		}
	}
	// A kept layer (a Cache's, a group's) renders at the scale its pose
	// shows it at (layerScale), s pixels a DIP; an effect's and a blur's
	// at the window's.
	q, still := float32(1), false
	if st.fx == nil && st.blur <= 0 && p.xf.Set {
		side := max(n.w+2*m.X, n.h+2*m.Y) * p.scale
		q, still = p.layerScale(id, Rect{x, y, n.w, n.h}, side)
	}
	s := p.scale * q
	x0 := float32(math.Floor(float64((x - m.X) * s)))
	y0 := float32(math.Floor(float64((y - m.Y) * s)))
	x1 := float32(math.Ceil(float64((x + n.w + m.X) * s)))
	y1 := float32(math.Ceil(float64((y + n.h + m.Y) * s)))
	w, h := int(x1-x0), int(y1-y0)
	if w <= 0 || h <= 0 || w > maxEffectLayer || h > maxEffectLayer {
		return false
	}
	// What the content paints changes with its style, which a state or a
	// transition may change (but for the pose and the opacity, which the
	// layer takes), its focus ring, what is inside it, and where and how
	// large it is in pixels, and the glyph atlases, which a frame that
	// filled them paints again after they made room; a Repaint of the
	// element alone paints the effect, or the layer as it is, again.
	// Moved by whole pixels, the content is the same.
	fx, fy := x*s-x0, y*s-y0
	look := *e.paintStyle(id)
	look.Pose, look.Transforms, look.Opacity, look.Blur = style.Transform{}, nil, style.Fraction{}, 0
	ring := e.focused == id && e.focusVisible
	atlases := [2]uint64{e.text.MaskAtlas.Generation(), e.text.ColorAtlas.Generation()}
	redraw := !st.drawn || st.fleeting || st.atlases != atlases || st.bmp.w != w || st.bmp.h != h || st.x0 != fx || st.y0 != fy || st.scale != s ||
		!st.look.equal(&look) || st.ring != ring || st.theme != e.theme
	if !redraw && !st.freeze {
		redraw = st.stale || n.dirty&(dirtyPaint|dirtyPaint<<16) != 0
	}
	if redraw {
		switch img := st.img; {
		case img == nil:
			st.img = scene.NewCanvas(layerSide(w), layerSide(h))
		case img.W < w || img.H < h || img.W-w >= 2*effectLayerStep || img.H-h >= 2*effectLayerStep:
			// Made anew in place: renderers replace its texture, rather
			// than keep one for each size it took.
			img.Resize(layerSide(w), layerSide(h))
		}
		if b := st.bmp; b == nil || b.w != w || b.h != h {
			// Its top left w×h pixels, sharing its texture.
			st.bmp = &Bitmap{img: st.img, w: w, h: h}
		}
		// A kept layer (a Cache's, a group's) keeps its texture while
		// frames that leave it as it is draw elsewhere; one an effect or
		// a blur draws anew is freed
		// once frames stop drawing it.
		st.img.Transient = !st.cache && !st.slide && !st.group || p.copying
		ls := st.img.Scene
		ls.Reset(st.img.W, st.img.H, scene.Color{})
		part := st.img.W != w || st.img.H != h
		if part {
			// Backdrops end at the content's edge, as in a layer of its
			// size.
			ls.Drawn = image.Pt(w, h)
		}
		ls.Scale = s
		ls.MaskAtlas, ls.ColorAtlas, ls.Text = p.s.MaskAtlas, p.s.ColorAtlas, p.s.Text
		// The content moved to the layer's corner, untransformed, so that
		// it paints the pixels it paints in the window, and nothing
		// beyond its part of the layer.
		uses := e.text.TransientUses()
		sp := &Painter{e: e, s: ls, prev: ls, scale: s, opacity: 1, clip: unbounded, layerOf: id, copying: p.copying, copies: p.copies}
		content := func() { sp.self(id, x-x0/s, y-y0/s, [3]int32{}, [3]int32{}, false) }
		if part {
			sp.clip = Rect{W: float32(w) / s, H: float32(h) / s}
			sp.Clip(sp.clip, 0, content)
		} else {
			content()
		}
		if slideOnly && hasLayerBlocker(ls) {
			st.apart = true
			p.flatten(id, st)
			// What is inside painted into the layer just now, whose scene
			// its ranges are of, though the layer never drew before: it
			// paints anew in the window's.
			e.forgetPaint(id)
			return false
		}
		st.stale, st.fleeting = false, e.text.TransientUses() != uses
		st.img.Changed()
		p.s.Canvases = append(p.s.Canvases, st.img)
		st.x0, st.y0, st.scale, st.look, st.ring, st.theme, st.drawn = fx, fy, s, look, ring, e.theme, true
		// The atlases as the content left them: its first glyphs, as a
		// window's first emoji or its subpixel ones (ClearType), size an
		// empty atlas anew (System.alloc), which moves no glyph painted.
		st.atlases = [2]uint64{e.text.MaskAtlas.Generation(), e.text.ColorAtlas.Generation()}
		e.stats.Layers++
	}
	if st.fx != nil {
		st.fx.PaintEffect(p, Rect{x, y, n.w, n.h}, st.bmp, Point{x*s - x0, y*s - y0})
		return true
	}
	op := scene.Op{Kind: scene.OpImage, Rect: scene.Rect{X: x0, Y: y0, W: float32(w), H: float32(h)}, ImageIdx: p.s.AddImage(st.img),
		Src: scene.Rect{W: float32(w), H: float32(h)}, Blur: st.blur * s}
	if q != 1 {
		p.scaledLayerOp(op, q, still)
		return true
	}
	p.add(op)
	return true
}

// hasLayerBlocker reports whether s holds what no layer shows
// (blocksLayer): a slide's layer then paints flat.
func hasLayerBlocker(s *scene.Scene) bool {
	for i := range s.Ops {
		if blocksLayer(s, &s.Ops[i]) {
			return true
		}
	}
	return false
}

// layerDrawn reports whether fx, a node's nodeExt.fx, is a layer its
// content last painted into: set with paintEffect, by the first layer,
// nil before, so that apps without layers do not link their type.
var layerDrawn func(fx any) bool

// layerReach returns how far beyond its box fx, a node's nodeExt.fx,
// reaches, and how much its layer blurs (engine.reach): set with
// paintEffect, nil before.
var layerReach func(fx any) (margin, blur float32)

// layerLetGo has the layer of fx, a node's nodeExt.fx, transient, as the
// node leaves (letGoOfLayers): set with paintEffect, nil before.
var layerLetGo func(fx any)

// effectLetGo is layerLetGo.
func effectLetGo(fx any) {
	if st, ok := fx.(*effectState); ok && st.img != nil {
		st.img.Transient = true
	}
}

// effectReach is layerReach.
func effectReach(fx any) (margin, blur float32) {
	st, ok := fx.(*effectState)
	if !ok {
		return 0, 0
	}
	if st.fx != nil {
		m := st.fx.EffectMargin()
		margin = max(m.X, m.Y)
	}
	return margin, st.blur
}

// effectDrawn is layerDrawn.
func effectDrawn(fx any) bool {
	st, ok := fx.(*effectState)
	return ok && st.drawn
}

// forgetPaint has what is inside id paint anew, rather than copy what it
// painted last.
func (e *engine) forgetPaint(id nodeID) {
	e.paintDirty = paintDirtyMany
	for c := e.n(id).first; c != 0; c = e.n(c).next {
		e.n(c).painted = false
		e.forgetPaint(c)
	}
}

// inkMargin returns how far beyond id's box what it and those inside it
// paint reaches, in DIPs: its shadows and a focus ring, and its children
// beyond it unless it clips them.
func (e *engine) inkMargin(id nodeID) float32 {
	const ring = 4 // a focus ring's reach
	n := e.n(id)
	// Its own blur or effect its layer adds.
	m := e.reach(id, false) + ring
	st := e.paintStyle(id)
	if st.clipsBoth() {
		return m
	}
	var walk func(c nodeID, ox, oy float32)
	walk = func(c nodeID, ox, oy float32) {
		for ; c != 0; c = e.n(c).next {
			cn := e.n(c)
			if cn.flags&flagHidden != 0 {
				continue
			}
			x, y := ox+cn.x, oy+cn.y
			if cn.kind == kindGroup {
				x, y = ox, oy
			} else {
				r := e.reach(c, true) + ring
				m = max(m, -(x - r), -(y - r), x+cn.w+r-n.w, y+cn.h+r-n.h)
				if cst := e.paintStyle(c); cst.clipsBoth() {
					continue
				}
			}
			walk(cn.first, x, y)
		}
	}
	walk(n.first, 0, 0)
	return m
}

// reach returns how far beyond its box id paints: its shadows, its text's
// shadows and, with layer, its blur and an effect's margin. A blurred
// child of an element faded as a group was cut at the group's layer's
// edge, its blur ending in a hard square around it.
func (e *engine) reach(id nodeID, layer bool) float32 {
	st := e.paintStyle(id)
	r := shadowReach(st)
	if ts := st.TextShadow; ts.color.IsSet() {
		r = max(r, abs32(ts.x)+abs32(ts.y)+3*max(ts.blur, 0))
	}
	if !layer {
		return r
	}
	blur := max(st.Blur, 0)
	if x := e.ext[id]; x != nil {
		if fx, ok := x.more.fx.(*effectState); ok {
			if fx.fx != nil {
				m := fx.fx.EffectMargin()
				r = max(r, m.X, m.Y)
			}
			blur = max(blur, fx.blur)
		}
	}
	if runsBlur != nil && e.n(id).kind == kindText {
		// Its blurred runs' (richtext_blur.go).
		blur = max(blur, runsBlur(e, id))
	}
	// A blur of sigma reaches three of it out, as its layer does.
	return r + 3*blur
}

// shadowReach returns how far beyond its box an element of style st casts
// shadows.
func shadowReach(st *cstyle) float32 {
	reach := func(sh style.BoxShadow) float32 {
		if !sh.Color.IsSet() || sh.Inset {
			return 0
		}
		return abs32(sh.X) + abs32(sh.Y) + max(sh.Blur, 0) + max(sh.Spread, 0)
	}
	m := reach(st.Shadow)
	if st.Shadows != nil {
		for _, sh := range *st.Shadows {
			m = max(m, reach(sh))
		}
	}
	return m
}
