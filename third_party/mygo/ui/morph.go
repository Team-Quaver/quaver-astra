package ui

import (
	"math"
	"slices"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// Morphs (ContentTransition.Morph) pair the texts' clusters, of a
// character or of characters drawn as one (as a ligature or a letter with
// its accents), whose glyphs move together, at most this many pairs of
// them compared to keep their order.
const maxMorphPairs = 1 << 16

// morphPairs is a text morphing: the glyphs it comes from, from, and
// how they pair with the clusters of what it shows now, cur: pairs is,
// for each cluster of cur, the glyph of from it comes from, -1 for none,
// and taken marks the glyphs of from that one comes from; curAt is the
// cluster of each rune of cur, -1 for none.
//
// Places are from the corner of the element's box, so that what morphs
// moves with the box: the old text's glyphs, from its layout, or those of
// a text as they showed (snapped), on its way or another's (a Match's).
// old, unless snapped, is the old text, laid out from (oldX, oldY) in
// oldTS, with oldTN's runs: its lines and highlights fade out.
type morphPairs struct {
	from       []morphGlyph
	snapped    bool
	old        *text.Layout
	oldX, oldY float32
	oldTS      textStyle
	oldTN      *textNode
	cur        *text.Layout
	curC       []morphCluster
	curAt      []int32
	pairs      []int32
	taken      []bool
	lcs        []int32
	// lab mixes the glyphs' colors in Oklab (Animation.Oklab).
	lab bool
}

// morphGlyph is a glyph a text morphs from, as it shows: the runes of its
// cluster, for the first glyph of one, its font and glyph, of fontSize,
// as large as size shows, with its pen and baseline at (x, y) from the
// box's corner, in its color, alpha opaque.
type morphGlyph struct {
	runes          []rune
	font           *text.Font
	id             uint32
	fontSize, size float32
	x, y           float32
	color          style.Color
	alpha          float32
}

// morphCluster is a cluster of a layout's glyphs: its runes, the pen and
// baseline of its first glyph, as glyphsOf places that glyph (off the
// line's for a mark that shaping moved), and its size.
type morphCluster struct {
	at, n int
	x, y  float32
	size  float32
}

// morphShot is what a text of a Match showed, for a text with its Match
// to morph from: its glyphs, from its box's corner. l and color are those
// of a text at rest, which shows the same glyphs until they change.
type morphShot struct {
	gs    []morphGlyph
	l     *text.Layout
	color style.Color
	rich  bool
}

// morphOf returns the morph of cm, made on first use.
func morphOf(cm *contentMotion) *morphPairs {
	pr, _ := cm.morph.(*morphPairs)
	if pr == nil {
		pr = &morphPairs{}
		cm.morph = pr
	}
	return pr
}

// restMorph lets go of what a morph came from.
func restMorph(cm *contentMotion) {
	pr, _ := cm.morph.(*morphPairs)
	if pr == nil {
		return
	}
	clear(pr.from)
	pr.from = pr.from[:0]
	pr.old, pr.oldTN, pr.cur = nil, nil, nil
	pr.oldTS = textStyle{}
}

// textColor returns the color of each cluster of text id, in ts: its
// runs', resolved in the theme t.
func (e *engine) textColor(id nodeID, ts *textStyle, t *Theme) func(cluster int) style.Color {
	base := t.Resolve(ts.color)
	tn := e.richOf(id)
	if tn == nil {
		return func(int) style.Color { return base }
	}
	return func(cluster int) style.Color {
		if k := tn.spanAt(cluster); k >= 0 {
			if c := tn.spanStyle(k).TextColor; c.IsSet() {
				return t.Resolve(c)
			} else if a, ok := runFade(&tn.looks[k]); ok {
				return base.Alpha(a)
			}
		}
		return base
	}
}

// richOf returns the runs of text id, nil for a text without its own.
func (e *engine) richOf(id nodeID) *textNode {
	if x := e.ext[id]; x != nil {
		if tn, ok := x.widget.(*textNode); ok && len(tn.spans) > 0 {
			return tn
		}
	}
	return nil
}

// morphShown returns how far the morph of id has come, after the frames
// before, if it morphs what it shows now.
func (e *engine) morphShown(id nodeID, cm *contentMotion) (float32, bool) {
	if !cm.morphing {
		return 0, false
	}
	pr, _ := cm.morph.(*morphPairs)
	_, v, ok := e.contentMoving(id)
	if !ok || pr == nil || pr.cur == nil || pr.cur != e.tcache[id].l {
		return 0, false
	}
	return min(max(v, 0), 1), true
}

// startMorph has text id, about to change, morph from what it shows: its
// text at rest, or its glyphs as they show on their way.
func (e *engine) startMorph(id nodeID, cm *contentMotion) {
	pr := morphOf(cm)
	t := e.themeOf(id)
	le, te, _, _ := e.style(id).edges()
	ts := e.textStyleOf(id)
	l := e.tcache[id].l
	if v, ok := e.morphShown(id, cm); ok {
		// Changed again on its way: from where its glyphs show.
		pr.from = pr.shown(le, te, v, e.textColor(id, &ts, t), nil)
		pr.snapped, pr.old, pr.oldTN = true, nil, nil
	} else {
		pr.from = glyphsOf(l, le, te, e.textColor(id, &ts, t), pr.from[:0])
		pr.snapped, pr.old, pr.oldX, pr.oldY, pr.oldTS = false, l, le, te, ts
		pr.oldTN = nil
		if tn := e.richOf(id); tn != nil {
			// Its runs as they are, for their lines and highlights.
			pr.oldTN = &textNode{e: e, id: id, spans: tn.spans, looks: slices.Clone(tn.looks), ends: slices.Clone(tn.ends), hover: -1, press: -1, fl: -1,
				shadows: tn.shadows, strokes: tn.strokes}
		}
	}
	pr.cur, pr.lab = nil, cm.t.Animation.Oklab
	cm.morphing, cm.old = true, nil
	e.startContent(id, cm)
}

func (cm *contentMotion) matchFrom(e *engine, id nodeID, shot any) bool {
	s, _ := shot.(*morphShot)
	if s == nil || len(s.gs) == 0 || !cm.t.Morph || e.reduceMotion || e.instant {
		return false
	}
	pr := morphOf(cm)
	pr.from, pr.snapped, pr.old, pr.oldTN, pr.cur = s.gs, true, nil, nil, nil
	pr.lab = cm.t.Animation.Oklab
	cm.morphing, cm.old = true, nil
	e.startContent(id, cm)
	return true
}

func (cm *contentMotion) shot(e *engine, id nodeID, prev any) any {
	s, _ := prev.(*morphShot)
	l := e.tcache[id].l
	if l == nil {
		return nil
	}
	if s == nil {
		s = &morphShot{}
	}
	t := e.themeOf(id)
	le, te, _, _ := e.style(id).edges()
	ts := e.textStyleOf(id)
	if v, ok := e.morphShown(id, cm); ok {
		s.gs, s.l = morphOf(cm).shown(le, te, v, e.textColor(id, &ts, t), s.gs[:0]), nil
		return s
	}
	color := t.Resolve(ts.color)
	rich := e.richOf(id) != nil
	if s.l == l && s.color == color && !rich && !s.rich {
		return s
	}
	s.gs = glyphsOf(l, le, te, e.textColor(id, &ts, t), s.gs[:0])
	s.l, s.color, s.rich = l, color, rich
	return s
}

// clustersOf appends the clusters of l to cs, and returns them with the
// cluster of each rune of l, in at.
func clustersOf(l *text.Layout, cs []morphCluster, at []int32) ([]morphCluster, []int32) {
	at = slices.Grow(at[:0], len(l.Runes))[:len(l.Runes)]
	for i := range at {
		at[i] = -1
	}
	for li := range l.Lines {
		line := &l.Lines[li]
		for _, g := range line.Glyphs {
			if g.Object || g.Runes == 0 || g.Cluster < 0 || g.Cluster >= len(at) || at[g.Cluster] >= 0 {
				continue
			}
			at[g.Cluster] = int32(len(cs))
			cs = append(cs, morphCluster{at: g.Cluster, n: min(g.Runes, len(l.Runes)-g.Cluster), x: g.X, y: g.Y, size: g.Size})
		}
	}
	return cs, at
}

// glyphsOf appends the glyphs of l, laid out from (x, y), in the colors
// colorAt gives their clusters, to gs.
func glyphsOf(l *text.Layout, x, y float32, colorAt func(cluster int) style.Color, gs []morphGlyph) []morphGlyph {
	if l == nil {
		return gs
	}
	seen := -1
	for li := range l.Lines {
		line := &l.Lines[li]
		for _, g := range line.Glyphs {
			if g.Object {
				continue
			}
			mg := morphGlyph{font: g.Font, id: g.ID, fontSize: g.Size, size: g.Size, x: x + g.X, y: y + g.Y, color: colorAt(g.Cluster), alpha: 1}
			// The glyphs of a cluster are next to each other, in visual
			// order: clusters descend through right-to-left text.
			if g.Runes > 0 && g.Cluster != seen && g.Cluster >= 0 && g.Cluster < len(l.Runes) {
				mg.runes, seen = l.Runes[g.Cluster:min(g.Cluster+g.Runes, len(l.Runes))], g.Cluster
			}
			gs = append(gs, mg)
		}
	}
	return gs
}

// pair pairs the glyphs from and the clusters of cur: those of the
// longest sequence of the same characters in both keep their order, and
// the others take the nearest of the same characters left, as letters
// rearranged.
func (pr *morphPairs) pair(cur *text.Layout) {
	pr.cur = cur
	pr.curC, pr.curAt = clustersOf(cur, pr.curC[:0], pr.curAt)
	n, m := len(pr.from), len(pr.curC)
	pr.pairs = slices.Grow(pr.pairs[:0], m)[:m]
	for j := range pr.pairs {
		pr.pairs[j] = -1
	}
	pr.taken = slices.Grow(pr.taken[:0], n)[:n]
	clear(pr.taken)
	same := func(i, j int) bool {
		a, b := pr.from[i].runes, pr.curC[j]
		return a != nil && slices.Equal(a, cur.Runes[b.at:b.at+b.n])
	}
	if n*m > maxMorphPairs*16 {
		return // too long to pair: it fades
	}
	if n*m <= maxMorphPairs {
		// lcs[i*w+j] is the length of the longest common sequence of the
		// glyphs from i and the clusters of cur from j.
		w := m + 1
		pr.lcs = slices.Grow(pr.lcs[:0], (n+1)*w)[:(n+1)*w]
		clear(pr.lcs)
		for i := n - 1; i >= 0; i-- {
			for j := m - 1; j >= 0; j-- {
				if same(i, j) {
					pr.lcs[i*w+j] = pr.lcs[(i+1)*w+j+1] + 1
				} else {
					pr.lcs[i*w+j] = max(pr.lcs[(i+1)*w+j], pr.lcs[i*w+j+1])
				}
			}
		}
		for i, j := 0, 0; i < n && j < m; {
			switch {
			case same(i, j):
				pr.pairs[j], pr.taken[i] = int32(i), true
				i++
				j++
			case pr.lcs[(i+1)*w+j] >= pr.lcs[i*w+j+1]:
				i++
			default:
				j++
			}
		}
	}
	for j := range m {
		if pr.pairs[j] >= 0 {
			continue
		}
		best, dist := -1, 0
		for i := range n {
			if pr.taken[i] || !same(i, j) {
				continue
			}
			// As far from it in from as it is in cur, relatively.
			d := i*m - j*n
			if d < 0 {
				d = -d
			}
			if best < 0 || d < dist {
				best, dist = i, d
			}
		}
		if best >= 0 {
			pr.pairs[j], pr.taken[best] = int32(best), true
		}
	}
}

// clusterOf returns the cluster of glyph g in at, -1 for none.
func clusterOf(at []int32, g text.Glyph) int32 {
	if g.Runes == 0 || g.Cluster < 0 || g.Cluster >= len(at) {
		return -1
	}
	return at[g.Cluster]
}

// morphShow shows a glyph of a text morphing: g, with its pen and
// baseline at (gx, gy) from the box's corner, size times as large, in c
// with the weight of shade, alpha opaque, where text at rest has it at
// (rx, ry); runes are those of its cluster, for the first glyph of one.
type morphShow func(g text.Glyph, runes []rune, rx, ry, gx, gy, size float32, c style.Color, shade text.Shade, alpha float32)

// each calls show with each glyph of the text changing k of the way, its
// new text, cur, laid out from (x, y), in the colors colorAt gives: the
// glyphs it comes from that the new text has none of, fading out; then
// the new text's, those it has from the others moving from them, going
// to their size, color and opacity, the others fading in.
func (pr *morphPairs) each(x, y, k float32, colorAt func(int) style.Color, show morphShow) {
	if fade := 1 - k; fade > 0 {
		for i, a := range pr.from {
			if !pr.taken[i] {
				g := text.Glyph{Font: a.font, ID: a.id, Size: a.fontSize}
				show(g, a.runes, a.x, a.y, a.x, a.y, a.size/a.fontSize, a.color, text.ShadeOf(a.color.R, a.color.G, a.color.B), a.alpha*fade)
			}
		}
	}
	cur := pr.cur
	for li := range cur.Lines {
		line := &cur.Lines[li]
		for _, g := range line.Glyphs {
			if g.Object {
				continue
			}
			color := colorAt(g.Cluster)
			shade := text.ShadeOf(color.R, color.G, color.B)
			gx, gy := x+g.X, y+g.Y
			ci := clusterOf(pr.curAt, g)
			var runes []rune
			if ci >= 0 && g.Cluster == pr.curC[ci].at && g.X == pr.curC[ci].x {
				b := pr.curC[ci]
				runes = cur.Runes[b.at : b.at+b.n]
			}
			if ci < 0 || pr.pairs[ci] < 0 {
				show(g, runes, gx, gy, gx, gy, 1, color, shade, k)
				continue
			}
			a, b := pr.from[pr.pairs[ci]], pr.curC[ci]
			dx, dy := a.x-(x+b.x), a.y-(y+b.y)
			size := float32(1)
			if b.size > 0 {
				size = lerp(a.size/b.size, 1, k)
			}
			// The shade sets a glyph's weight: those that move change it
			// once, halfway, rather than at each step of their color.
			sh := shade
			if k < 0.5 {
				sh = text.ShadeOf(a.color.R, a.color.G, a.color.B)
			}
			show(g, runes, gx, gy, gx+dx*(1-k), gy+dy*(1-k), size, mixGlyph(a.color, color, k, pr.lab), sh, lerp(a.alpha, 1, k))
		}
	}
}

// shown appends the glyphs of the text morphing k of the way, its new
// text laid out from (x, y), as they show, to gs: in the order they show,
// along their lines, as layouts order glyphs.
func (pr *morphPairs) shown(x, y, k float32, colorAt func(int) style.Color, gs []morphGlyph) []morphGlyph {
	pr.each(x, y, k, colorAt, func(g text.Glyph, runes []rune, _, _, gx, gy, size float32, c style.Color, _ text.Shade, alpha float32) {
		if alpha > 0.001 {
			gs = append(gs, morphGlyph{runes: runes, font: g.Font, id: g.ID, fontSize: g.Size, size: g.Size * size, x: gx, y: gy, color: c, alpha: alpha})
		}
	})
	slices.SortStableFunc(gs, func(a, b morphGlyph) int {
		if d := a.y - b.y; abs32(d) > min(a.size, b.size)/2 {
			return cmpFloat(d)
		}
		return cmpFloat(a.x - b.x)
	})
	return gs
}

// mixGlyph returns the color k of the way from a to b, premultiplied, in
// Oklab with lab.
func mixGlyph(a, b style.Color, k float32, lab bool) style.Color {
	var va, vb, v [4]float64
	premultiplied(a, va[:], lab)
	premultiplied(b, vb[:], lab)
	for i := range v {
		v[i] = va[i] + (vb[i]-va[i])*float64(k)
	}
	return colorOf(v[:], lab)
}

// cmpFloat returns -1, 0 or 1 as d is below, at or above 0.
func cmpFloat(d float32) int {
	switch {
	case d < 0:
		return -1
	case d > 0:
		return 1
	}
	return 0
}

// morph paints text id morphing v of the way, its new text laid out in l
// from (x, y): what its style and runs paint besides glyphs, highlights
// under them and lines over them, fades, the old text's out, the new's
// in; the glyphs move, each new one shown as text at rest would show it,
// moved from there, and as text at rest once there.
func (p *Painter) morph(id nodeID, cm *contentMotion, v float32, l *text.Layout, x, y float32, ts *textStyle) {
	e := p.e
	pr := morphOf(cm)
	if pr.cur != l {
		pr.pair(l)
	}
	k := min(max(v, 0), 1)
	le, te, _, _ := e.style(id).edges()
	bx, by := x-le, y-te
	tn := e.richOf(id)
	saved := p.opacity
	defer func() { p.opacity = saved }()
	decor := func(paint func(l *text.Layout, x, y float32, ts *textStyle, tn *textNode)) {
		if !pr.snapped && pr.old != nil {
			p.opacity = saved * (1 - k)
			paint(pr.old, bx+pr.oldX, by+pr.oldY, &pr.oldTS, pr.oldTN)
		}
		p.opacity = saved * k
		paint(l, x, y, ts, tn)
		p.opacity = saved
	}
	decor(p.textUnder)
	p.textSelection(id, l, x, y, ts)
	if tn != nil {
		// The runs' shadows and strokes, where they are and were.
		decor(p.textEffects)
	}
	sys := e.text
	s := p.scale
	// effect draws the shadows, then the strokes, of a text's glyphs, each
	// moving with its glyph, in effectColor, size and off apart (draw); nil,
	// the glyphs.
	var effect glyphImage
	var effectColor style.Color
	var effectSize, offX, offY float32
	show := func(g text.Glyph, _ []rune, rx, ry, gx, gy, size float32, c style.Color, shade text.Shade, alpha float32) {
		if alpha <= 0.001 || size <= 0 {
			return
		}
		pen, base := (bx+rx)*s, (by+ry)*s
		origin, baseline := sys.Origin(g.Font, s, pen, p.lcd()), sys.Baseline(base)
		// Drawn near the size it shows, a quarter of an octave apart, so
		// that it stretches by 9% at most and the atlas holds few sizes of
		// it, from a pen on a whole pixel; at its size, as text at rest
		// draws it.
		q, at, o := float32(1), pen, origin
		if size != 1 {
			q = float32(math.Exp2(math.Round(4*math.Log2(float64(size))) / 4))
		}
		if q != 1 {
			at = float32(math.Floor(float64(pen)))
			o = at
		}
		var gi text.GlyphImage
		if effect != nil {
			gi, c = effect(sys, g.Font, g.ID, s*q, at, shade, false, q == 1, effectSize*s*q), e.theme.Resolve(effectColor)
		} else {
			gi = sys.Glyph(g.Font, g.ID, s*q, at, shade, p.lcd() && q == 1, q == 1)
		}
		if !gi.OK {
			return
		}
		c = c.Alpha(p.opacity * alpha)
		sg := scene.Glyph{
			X: float32(math.Floor(float64(at))) + gi.Left, Y: baseline + gi.Top, W: float32(gi.W), H: float32(gi.H),
			U: gi.X, V: gi.Y, UW: gi.W, VH: gi.H,
			Color: sceneColor(c), Wide: p.wide(c, style.Color{}, style.Color{}), Colored: gi.Colored, Subpixel: gi.Subpixel, Thin: gi.Thin,
		}
		// Its origin goes to its pen, as far from it as text at rest has
		// it, and it scales around it.
		ox, oy := (bx+gx+offX)*s+origin-pen, (by+gy+offY)*s+baseline-base
		if q != 1 || size != 1 || abs32(ox-o) > 1e-3 || abs32(oy-baseline) > 1e-3 {
			sg.TransformIdx = p.s.AddGlyphTransform(scene.Translation(ox, oy).Mul(scene.Scaling(size/q, size/q)).Mul(scene.Translation(-o, -baseline)))
		}
		p.s.Glyphs = append(p.s.Glyphs, sg)
	}
	colors := e.textColor(id, ts, e.theme)
	draw := func() {
		start := int32(len(p.s.Glyphs))
		pr.each(le, te, k, colors, show)
		if end := int32(len(p.s.Glyphs)); end > start {
			p.s.Ops = append(p.s.Ops, scene.Op{Kind: scene.OpGlyphs, Start: start, End: end, Transform: p.xf})
		}
	}
	if tn == nil {
		// A text's shadows under its strokes, under its glyphs, as
		// only apps that make them link.
		if fn := shadowImage.Load(); fn != nil && ts.shadow.color.A > 0 {
			effect, effectColor, effectSize, offX, offY = *fn, ts.shadow.color, ts.shadow.blur/2, ts.shadow.x, ts.shadow.y
			draw()
		}
		if fn := strokeImage.Load(); fn != nil && ts.stroke.width > 0 && ts.stroke.color.A > 0 {
			effect, effectColor, effectSize, offX, offY = *fn, ts.stroke.color, ts.stroke.width, 0, 0
			draw()
		}
		effect, offX, offY = nil, 0, 0
	}
	draw()
	decor(p.textOver)
}

// textUnder paints what goes under a text's glyphs, laid out in l from
// (x, y) in ts, with the runs of tn: its background, its runs'.
func (p *Painter) textUnder(l *text.Layout, x, y float32, ts *textStyle, tn *textNode) {
	if ts.background.IsSet() {
		p.textBackground(l, x, y, ts.background)
	}
	if tn != nil {
		tn.paintBackgrounds(p, l, x, y)
	}
}

// textEffects paints the shadows and the strokes of a text's glyphs, as
// textUnder.
func (p *Painter) textEffects(l *text.Layout, x, y float32, ts *textStyle, tn *textNode) {
	if tn == nil {
		p.glyphEffects(l, x, y, &glyphLook{ts: ts}, false, false)
		return
	}
	p.glyphEffects(l, x, y, &glyphLook{ts: ts, tn: tn, colors: tn.colors(ts)}, tn.shadows, tn.strokes)
}

// textOver paints the lines over a text's glyphs, as textUnder.
func (p *Painter) textOver(l *text.Layout, x, y float32, ts *textStyle, tn *textNode) {
	if tn == nil {
		p.decorateAs(l, x, y, 0, len(l.Runes), ts.color, ts.underline, ts.strike, &ts.lines)
		return
	}
	tn.paintLines(p, l, x, y, ts, tn.colors(ts))
}
