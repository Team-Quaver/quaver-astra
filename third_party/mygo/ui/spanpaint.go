package ui

import (
	"math"
	"slices"
	"sync/atomic"

	"github.com/egoist/mygo/internal/scene"
	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// textShadow is a shadow that text casts, as CSS's text-shadow, which
// TextShadow makes. The zero textShadow casts none. Texts cast the
// shadows that are made, so that apps that make none do not link their
// painting.
type textShadow struct {
	x, y, blur float32
	color      style.Color
}

// textStroke is a stroke of the outlines of glyphs, as CSS's
// -webkit-text-stroke, which TextStroke makes. The zero textStroke
// strokes none.
type textStroke struct {
	width float32
	color style.Color
}

// glyphPainter paints a text's glyphs otherwise than as they fill:
// their shadows, or their strokes.
type glyphPainter func(p *Painter, l *text.Layout, x, y float32, g *glyphLook)

var shadowPainter, strokePainter atomic.Pointer[glyphPainter]

// glyphImage draws the shadow of a glyph, size the sigma of its blur, or
// its stroke, size its width, for a morph to move each with its glyph.
type glyphImage func(s *text.System, f *text.Font, id uint32, scale, x float32, shade text.Shade, opaque, hint bool, size float32) text.GlyphImage

var shadowImage, strokeImage atomic.Pointer[glyphImage]

// glyphLook gives the fill, the shadow and the stroke of the glyphs of a
// text: the text's (ts), or those of its runs (tn, colors) that set them.
type glyphLook struct {
	ts     *textStyle
	tn     *textNode
	colors []style.Color
}

// at returns the fill, shadow and stroke of the glyphs of a cluster.
func (g *glyphLook) at(cluster int) (style.Color, textShadow, textStroke) {
	fill, sh, st := g.ts.color, g.ts.shadow, g.ts.stroke
	if g.tn != nil {
		k := g.tn.spanAt(cluster)
		if g.tn.skips(k) {
			return style.Color{}, textShadow{}, textStroke{} // painted in another part
		}
		if k >= 0 {
			ss := &g.tn.looks[k]
			fill = g.colors[k]
			if ss.TextShadow != (textShadow{}) {
				sh = ss.TextShadow
			}
			if ss.TextStroke != (textStroke{}) {
				st = ss.TextStroke
			}
			if a, ok := runFade(ss); ok {
				sh.color, st.color = fadeColor(sh.color, a), fadeColor(st.color, a)
			}
		}
	}
	return fill, sh, st
}

// ownColor reports whether the run of a cluster sets its own TextColor.
func (g *glyphLook) ownColor(cluster int) bool {
	if g.tn == nil {
		return false
	}
	k := g.tn.spanAt(cluster)
	return k >= 0 && g.tn.looks[k].TextColor.IsSet()
}

// linkTextShadows and linkTextStrokes publish the painting of shadows and
// strokes, as NewTextShadow and NewTextStroke are called.
func linkTextShadows() {
	if shadowPainter.Load() == nil {
		fn := glyphPainter((*Painter).textShadows)
		shadowPainter.Store(&fn)
		img := glyphImage((*text.System).ShadowGlyph)
		shadowImage.Store(&img)
	}
}

func linkTextStrokes() {
	if strokePainter.Load() == nil {
		fn := glyphPainter((*Painter).textStrokes)
		strokePainter.Store(&fn)
		img := glyphImage((*text.System).StrokeGlyph)
		strokeImage.Store(&img)
	}
}

// textShadows paints the shadows the glyphs of a text cast, under them
// and their strokes.
func (p *Painter) textShadows(l *text.Layout, x, y float32, look *glyphLook) {
	sys := p.e.text
	// At the scale its glyphs rasterize at (glyphSpace).
	gs := p.glyphSpace(l, x, y)
	s := gs.scale
	if len(l.Lines) > 0 {
		gs.settle(p.e.text, (y+l.Lines[0].Baseline)*s+gs.dy)
	}
	start := int32(len(p.s.Glyphs))
	for li := range l.Lines {
		line := &l.Lines[li]
		for _, g := range line.Glyphs {
			if g.Object {
				continue
			}
			fill, sh, _ := look.at(g.Cluster)
			fill = p.e.theme.Resolve(fill)
			// Transparent text casts its shadow, as CSS's does, but a run
			// made transparent leaves its glyphs' shadows out with them.
			if sh.color.A == 0 || fill.A == 0 && look.ownColor(g.Cluster) {
				continue
			}
			// The blur reaches three sigmas, of half the blur each.
			reach := sh.blur * 1.5
			gx, gy := x+g.X+sh.x, y+line.Y+sh.y
			if gy-reach > p.clip.Y+p.clip.H || gy+line.Height+reach < p.clip.Y {
				continue
			}
			pen := gx*s + gs.dx
			gi := sys.ShadowGlyph(g.Font, g.ID, s, pen, text.ShadeOf(fill.R, fill.G, fill.B), p.lcd(), gs.hint(), sh.blur/2*s)
			if !gi.OK {
				continue
			}
			c := p.e.theme.Resolve(sh.color).Alpha(p.opacity)
			p.s.Glyphs = append(p.s.Glyphs, maskGlyph(gi, pen, sys.Baseline((y+g.Y+sh.y)*s+gs.dy), sceneColor(c)))
		}
	}
	if end := int32(len(p.s.Glyphs)); end > start {
		gs.op(p, start, end)
	}
}

// textStrokes paints the strokes of the glyphs of a text, under the
// glyphs.
func (p *Painter) textStrokes(l *text.Layout, x, y float32, look *glyphLook) {
	sys := p.e.text
	// At the scale its glyphs rasterize at (glyphSpace).
	gs := p.glyphSpace(l, x, y)
	s := gs.scale
	if len(l.Lines) > 0 {
		gs.settle(p.e.text, (y+l.Lines[0].Baseline)*s+gs.dy)
	}
	start := int32(len(p.s.Glyphs))
	for li := range l.Lines {
		line := &l.Lines[li]
		if y+line.Y > p.clip.Y+p.clip.H || y+line.Y+line.Height < p.clip.Y {
			continue
		}
		baseline := sys.Baseline((y+line.Baseline)*s + gs.dy)
		for _, g := range line.Glyphs {
			if g.Object {
				continue
			}
			fill, _, st := look.at(g.Cluster)
			if st.width <= 0 || st.color.A == 0 {
				continue
			}
			fill = p.e.theme.Resolve(fill)
			pen := (x+g.X)*s + gs.dx
			gi := sys.StrokeGlyph(g.Font, g.ID, s, pen, text.ShadeOf(fill.R, fill.G, fill.B), p.lcd(), gs.hint(), st.width*s)
			if !gi.OK {
				continue
			}
			gb := baseline
			if g.Y != line.Baseline {
				gb = sys.Baseline((y+g.Y)*s + gs.dy)
			}
			c := p.e.theme.Resolve(st.color).Alpha(p.opacity)
			p.s.Glyphs = append(p.s.Glyphs, maskGlyph(gi, pen, gb, sceneColor(c)))
		}
	}
	if end := int32(len(p.s.Glyphs)); end > start {
		gs.op(p, start, end)
	}
}

// glyphEffects paints the shadows and the strokes of a text's glyphs, of
// a text or runs that have them, as only apps that make them link.
func (p *Painter) glyphEffects(l *text.Layout, x, y float32, look *glyphLook, shadows, strokes bool) {
	if shadows || look.ts.shadow.color.A > 0 {
		if fn := shadowPainter.Load(); fn != nil {
			(*fn)(p, l, x, y, look)
		}
	}
	if strokes || look.ts.stroke.width > 0 && look.ts.stroke.color.A > 0 {
		if fn := strokePainter.Load(); fn != nil {
			(*fn)(p, l, x, y, look)
		}
	}
}

// styledText paints a text without runs of its own in its style: its
// background, the shadows and strokes of its glyphs, the glyphs, and its
// lines.
func (p *Painter) styledText(l *text.Layout, x, y float32, ts *textStyle) {
	if ts.background.IsSet() {
		p.textBackground(l, x, y, ts.background)
	}
	p.glyphEffects(l, x, y, &glyphLook{ts: ts}, false, false)
	p.Text(l, x, y, ts.color)
	p.decorateAs(l, x, y, 0, len(l.Runes), ts.color, ts.underline, ts.strike, &ts.lines)
}

// plain reports whether a text paints its glyphs and plain lines alone.
func (ts *textStyle) plain() bool {
	return !ts.background.IsSet() && ts.shadow == (textShadow{}) && ts.stroke == (textStroke{}) && !ts.lines.fancy()
}

// textBackground fills the lines of l behind them in c.
func (p *Painter) textBackground(l *text.Layout, x, y float32, c style.Color) {
	for li := range l.Lines {
		line := &l.Lines[li]
		if line.Width > 0 {
			p.Fill(Rect{x + line.X, y + line.Y, line.Width, line.Height}, c, 0)
		}
	}
}

// selectionColor returns the highlight of the text's selection.
func (ts *textStyle) selectionColor() style.Color {
	if ts.selection.IsSet() {
		return ts.selection
	}
	return style.Palette.Selection
}

// glyphRuns calls fn with each run of the glyphs of a line in one run of
// the text: the run's index (-1 past the runs), its glyphs [i, j), and
// its left and right, from the left of the text.
func (tn *textNode) glyphRuns(line *text.Line, fn func(k, i, j int, x0, x1 float32)) {
	gs := line.Glyphs
	for i := 0; i < len(gs); {
		k := tn.spanAt(gs[i].Cluster)
		x0, x1 := float32(math.MaxFloat32), float32(-math.MaxFloat32)
		j := i
		for ; j < len(gs) && tn.spanAt(gs[j].Cluster) == k; j++ {
			x0, x1 = min(x0, gs[j].X), max(x1, gs[j].X+gs[j].Advance)
		}
		fn(k, i, j, x0, x1)
		i = j
	}
}

// hugs reports whether run k's background hugs its glyphs, padded and
// rounded, rather than filling its lines.
func (tn *textNode) hugs(k int, st *cstyle) bool {
	return st.Radius > 0 || st.padded()
}

// padded reports whether the style pads a run of text (Padding).
func (st *cstyle) padded() bool {
	p := &st.Padding
	return p.IsSet() && (p.Top > 0 || p.Right > 0 || p.Bottom > 0 || p.Left > 0)
}

// paintBackgrounds fills behind the runs that have a background: their
// lines, or, padded or rounded, a box around their glyphs, on each line
// they take. A run's TextBackground fills its lines under it, as a
// Text's fills its own.
func (tn *textNode) paintBackgrounds(p *Painter, l *text.Layout, x, y float32) {
	start := 0
	hugging := false
	for k := range tn.spans {
		if tn.skips(k) {
			start = tn.ends[k]
			continue
		}
		st := tn.spanStyle(k)
		if st.TextBackground.IsSet() {
			for _, r := range l.Selection(start, tn.ends[k]) {
				p.Fill(Rect{x + r.X, y + r.Y, r.W, r.H}, st.TextBackground, 0)
			}
		}
		if st.Background.IsSet() {
			if tn.hugs(k, &st) {
				hugging = true
			} else {
				for _, r := range l.Selection(start, tn.ends[k]) {
					p.Fill(Rect{x + r.X, y + r.Y, r.W, r.H}, st.Background, 0)
				}
			}
		}
		start = tn.ends[k]
	}
	if !hugging {
		return
	}
	for li := range l.Lines {
		line := &l.Lines[li]
		tn.glyphRuns(line, func(k, i, j int, x0, x1 float32) {
			if k < 0 || tn.skips(k) {
				return
			}
			st := tn.spanStyle(k)
			if !st.Background.IsSet() || !tn.hugs(k, &st) {
				return
			}
			size := line.Glyphs[i].Size
			// Without padding, a little wider than the glyphs.
			px, start := min(size*0.22, st.Radius), float32(0)
			var pt, pb float32
			if st.padded() {
				px, start = st.inlinePadding() // the room the layout left
				pt, pb = max(st.Padding.Top, 0), max(st.Padding.Bottom, 0)
			}
			pl, pr := px, px
			if line.Glyphs[i].RTL {
				pr += start
			} else {
				pl += start
			}
			base := line.Baseline - st.BaselineShift
			left, right := st.Radius, st.Radius
			if box := boxRun(tn.spans, k, text.Span{}); box.Slice {
				start, end := 0, tn.ends[k]
				if k > 0 {
					start = tn.ends[k-1]
				}
				openLeft, openRight := box.OpenStart || start < line.Start, box.OpenEnd || end > line.End
				if line.RTL {
					openLeft, openRight = openRight, openLeft
				}
				if openLeft {
					pl, left = 0, 0
				}
				if openRight {
					pr, right = 0, 0
				}
			}
			rect := Rect{x + x0 - pl, y + base - size*0.98 - pt, x1 - x0 + pl + pr, size*1.32 + pt + pb}
			if left == right {
				p.Fill(rect, st.Background, left)
			} else {
				p.FillRadii(rect, [4]float32{left, right, right, left}, st.Background)
			}
		})
	}
}

// lines returns how a run of style st draws its lines in a text drawing
// them so.
func (st *cstyle) lines(d lineDeco) lineDeco {
	if st.WavyUnderline || st.DottedUnderline {
		d.wavy, d.dotted = st.WavyUnderline, st.DottedUnderline
	} else {
		// A run's false over the text's true: WavyUnderline(false) in a
		// wavy text draws a straight line.
		if st.has(sa.UWavyUnderline) {
			d.wavy = false
		}
		if st.has(sa.UDottedUnderline) {
			d.dotted = false
		}
	}
	if st.DecorationColor.IsSet() {
		d.color = st.DecorationColor
	}
	if st.DecorationThickness > 0 {
		d.thick = st.DecorationThickness
	}
	if st.UnderlineOffset != 0 {
		d.offset = st.UnderlineOffset
	}
	d.shift = st.BaselineShift
	return d
}

// spanDeco is how one run's lines are drawn: its decoration as the text's
// lines resolved it, in its color, with the underline and strikethrough
// the run and the text ask for, from rune start. fancy runs are drawn
// where the system's text stack places them, the others by decorate; on
// is off for the runs a text skips.
type spanDeco struct {
	d             lineDeco
	c             style.Color
	under, strike bool
	start         int
	fancy, on     bool
}

// decoPiece is the glyphs i to j of line li that run r takes.
type decoPiece struct{ r, li, i, j int }

// decoLines draws the underline and strikethrough of runs of tn as their
// decos say, in their colors unless a run has a decoration color. One
// sweep of each line's glyphs finds the pieces of every fancy run, which
// are then drawn run after run, as the runs come, so that where lines of
// runs side by side overlap the later run's shows, in either direction.
func (p *Painter) decoLines(l *text.Layout, x, y float32, tn *textNode, decos []spanDeco) {
	var pieces []decoPiece
	for li := range l.Lines {
		line := &l.Lines[li]
		if y+line.Y > p.clip.Y+p.clip.H || y+line.Y+line.Height < p.clip.Y || len(line.Glyphs) == 0 {
			continue
		}
		tn.glyphRuns(line, func(r, i, j int, _, _ float32) {
			if r >= 0 && r < len(decos) && decos[r].on && decos[r].fancy {
				pieces = append(pieces, decoPiece{r, li, i, j})
			}
		})
	}
	slices.SortStableFunc(pieces, func(a, b decoPiece) int { return a.r - b.r })
	for k := range decos {
		dc := &decos[k]
		if !dc.on {
			continue
		}
		if !dc.fancy {
			p.decorate(l, x, y, dc.start, tn.ends[k], dc.c, dc.under, dc.strike)
			continue
		}
		n := 0
		for n < len(pieces) && pieces[n].r == k {
			n++
		}
		p.decoPieces(l, x, y, dc, pieces[:n])
		pieces = pieces[n:]
	}
}

// decoPieces draws the lines of one fancy run over its pieces.
func (p *Painter) decoPieces(l *text.Layout, x, y float32, dc *spanDeco, pieces []decoPiece) {
	d, c := dc.d, dc.c
	under, strike := dc.under || d.wavy || d.dotted, dc.strike
	if len(pieces) == 0 || !under && !strike {
		return
	}
	if d.color.IsSet() {
		c = d.color
	}
	c = p.e.theme.Resolve(c)
	if c.A == 0 {
		return
	}
	ls := text.LineStyle{Thick: d.thick, Offset: d.offset, HasOffset: d.offset != 0}
	for _, pc := range pieces {
		for _, kind := range [2]text.Decoration{text.Underline, text.Strikethrough} {
			if kind == text.Underline && !under || kind == text.Strikethrough && !strike {
				continue
			}
			for _, st := range p.e.text.Decorate(l, pc.li, pc.i, pc.j, x, y, p.scale, kind, ls) {
				if st.X1 <= st.X0 || st.Bottom <= st.Top {
					continue
				}
				switch {
				case kind == text.Underline && d.wavy:
					p.wave(st.X0, st.X1, (st.Top+st.Bottom)/2, max(st.Bottom-st.Top, 1), c)
				case kind == text.Underline && d.dotted:
					p.dots(st.X0, st.X1, st.Bottom, st.Bottom-st.Top, c)
				default:
					p.add(scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: st.X0, Y: st.Top, W: st.X1 - st.X0, H: st.Bottom - st.Top}, Color: sceneColor(c),
						Wide: p.wide(c, style.Color{}, style.Color{})})
				}
			}
		}
	}
}

// wave strokes a wave from x0 to x1 around y, in device pixels, thick
// pixels wide and one and a half times as high, as spell checkers
// underline words: a column of the stroke for each device pixel, its ends
// antialiased, so that it strokes no path.
func (p *Painter) wave(x0, x1, y, thick float32, c style.Color) {
	amp := thick * 1.5 / 2
	length := thick * 6
	y += amp
	k := 2 * math.Pi / float64(length)
	sc, wide := sceneColor(c), p.wide(c, style.Color{}, style.Color{})
	for cx := float32(math.Floor(float64(x0))); cx < x1; cx++ {
		a, b := max(cx, x0), min(cx+1, x1)
		if b <= a {
			continue
		}
		m := float64((a+b)/2 - x0)
		mid := y - amp*float32(math.Sin(m*k))
		slope := float64(amp) * k * math.Cos(m*k)
		half := thick / 2 * float32(math.Sqrt(1+slope*slope))
		p.add(scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: a, Y: mid - half, W: b - a, H: 2 * half}, Color: sc, Wide: wide})
	}
}

// dots fills square dots as thick as the underline, which ends at bottom,
// in device pixels, every three DIPs or two dots' widths apart when they
// are thicker, each on whole pixels, as text placed between pixels would
// blur them.
func (p *Painter) dots(x0, x1, bottom, thick float32, c style.Color) {
	size := max(float32(math.Round(float64(thick))), 1)
	wide := p.wide(c, style.Color{}, style.Color{})
	y := float32(math.Round(float64(bottom - size)))
	for x := x0; x < x1; x += max(3*p.scale, 2*size) {
		p.add(scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: float32(math.Round(float64(x))), Y: y, W: size, H: size}, Color: sceneColor(c), Wide: wide})
	}
}
