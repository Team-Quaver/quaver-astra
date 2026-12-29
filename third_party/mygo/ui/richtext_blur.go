package ui

import (
	"image"
	"math"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/text"
)

// A run of a RichText with a Blur (Element.Blur) paints its words apart
// (richtext_pose.go), into a layer of their own that the text draws
// blurred, as an element's Blur draws its layer: under the run's pose,
// if it has one, in place of its words. The layer is the run's
// (effectState, which nothing else paints through: a run is a hidden
// node), and renders again each time the text paints. The pointer and
// assistive technology find the run's words as they would unblurred.
//
// The code is reached through blurRuns, which Element.Blur on a run
// calls, so that apps blurring none link none of it.

// paintRunBlur paints the words of tn's run painting (textNode.part),
// laid out as l from (x, y), blurred by blur DIPs, and reports whether
// it did: words too large for a layer paint as they are. Nil until a run
// is blurred (blurRuns).
var paintRunBlur func(tn *textNode, p *Painter, l *text.Layout, x, y float32, ts *textStyle, blur float32) bool

// runsBlur returns how much the runs of text id blur at most, in DIPs,
// for its ink (engine.ink, engine.reach). Nil until a run is blurred.
var runsBlur func(e *engine, id nodeID) float32

// blurRuns links what blurs runs of a RichText.
func blurRuns() {
	paintRunBlur = (*textNode).paintBlurred
	runsBlur = (*engine).runsBlur
}

// runBlur returns how much run id of tn blurs, in DIPs: its Blur's.
func (tn *textNode) runBlur(id nodeID) float32 {
	if x := tn.e.ext[id]; x != nil {
		if st, ok := x.more.fx.(*effectState); ok {
			return st.blur
		}
	}
	return 0
}

// runsBlur is runsBlur.
func (e *engine) runsBlur(id nodeID) float32 {
	x := e.ext[id]
	if x == nil {
		return 0
	}
	tn, ok := x.widget.(*textNode)
	if !ok || !tn.composed || !tn.blurs {
		return 0
	}
	var b float32
	for _, r := range tn.runs {
		if r != 0 {
			b = max(b, tn.runBlur(r))
		}
	}
	return b
}

// runInk returns the box within which run id's words, laid out as l
// from (x, y) in a text of ts, paint: around their lines, grown by what
// reaches past them (their glyphs, their background's padding, their
// shadows and strokes, the focus ring), and false for none.
func (tn *textNode) runInk(id nodeID, l *text.Layout, x, y float32, ts *textStyle) (Rect, bool) {
	start, end := tn.runRange(id)
	if start == end {
		return Rect{}, false
	}
	b := linkBox(l, Rect{x, y, 0, 0}, 0, 0, start, end, false)
	if b.Empty() {
		return Rect{}, false
	}
	// Glyphs reach past their lines' boxes, as a tall one does over a
	// tight line height, by up to about a line.
	var lh float32
	for _, q := range l.Selection(start, end) {
		lh = max(lh, q.H)
	}
	m := lh + 4 // and the focus ring
	shadow := func(sh textShadow) float32 {
		if !sh.color.IsSet() {
			return 0
		}
		return abs32(sh.x) + abs32(sh.y) + 3*max(sh.blur, 0)
	}
	m = max(m, lh+shadow(ts.shadow)+ts.stroke.width)
	for k, r := range tn.runs {
		if r != id {
			continue
		}
		st := &tn.looks[k]
		grow := lh + shadow(st.TextShadow) + st.TextStroke.width
		if st.Padding.IsSet() {
			grow += max(st.Padding.Top, st.Padding.Bottom, 0)
		}
		m = max(m, grow)
	}
	return Rect{b.X - m, b.Y - m, b.W + 2*m, b.H + 2*m}, true
}

// paintBlurred is paintRunBlur.
func (tn *textNode) paintBlurred(p *Painter, l *text.Layout, x, y float32, ts *textStyle, blur float32) bool {
	e := tn.e
	rx := e.ext[tn.part]
	if rx == nil {
		return false
	}
	own, ok := rx.more.fx.(*effectState)
	if !ok {
		return false
	}
	ink, ok := tn.runInk(tn.part, l, x, y, ts)
	if !ok {
		return true // no words to paint
	}
	st := p.copyLayer(own)
	// The layer's pixels, those the words paint in the window and as far
	// as their blur reaches, three of it, at the window's scale.
	s := p.scale
	m := 3 * blur
	lx := float32(math.Floor(float64((ink.X - m) * s)))
	ly := float32(math.Floor(float64((ink.Y - m) * s)))
	w := int(float32(math.Ceil(float64((ink.X+ink.W+m)*s))) - lx)
	h := int(float32(math.Ceil(float64((ink.Y+ink.H+m)*s))) - ly)
	if w <= 0 || h <= 0 || w > maxEffectLayer || h > maxEffectLayer {
		return false
	}
	switch img := st.img; {
	case img == nil:
		st.img = scene.NewCanvas(layerSide(w), layerSide(h))
	case img.W < w || img.H < h || img.W-w >= 2*effectLayerStep || img.H-h >= 2*effectLayerStep:
		img.Resize(layerSide(w), layerSide(h))
	}
	// Drawn anew each time the text paints, it is freed once frames stop
	// drawing it.
	st.img.Transient = true
	ls := st.img.Scene
	ls.Reset(st.img.W, st.img.H, scene.Color{})
	part := st.img.W != w || st.img.H != h
	if part {
		ls.Drawn = image.Pt(w, h)
	}
	ls.Scale = s
	ls.MaskAtlas, ls.ColorAtlas, ls.Text = p.s.MaskAtlas, p.s.ColorAtlas, p.s.Text
	// The words moved to the layer's corner, unposed, so that they paint
	// the pixels they paint in the window.
	sp := &Painter{e: e, s: ls, prev: ls, scale: s, opacity: 1, clip: unbounded, copying: p.copying, copies: p.copies}
	content := func() { tn.paintAll(sp, l, x-lx/s, y-ly/s, ts) }
	if part {
		sp.clip = Rect{W: float32(w) / s, H: float32(h) / s}
		sp.Clip(sp.clip, 0, content)
	} else {
		content()
	}
	st.img.Changed()
	p.s.Canvases = append(p.s.Canvases, st.img)
	e.stats.Layers++
	p.add(scene.Op{Kind: scene.OpImage, Rect: scene.Rect{X: lx, Y: ly, W: float32(w), H: float32(h)}, ImageIdx: p.s.AddImage(st.img),
		Src: scene.Rect{W: float32(w), H: float32(h)}, Blur: blur * s})
	return true
}
