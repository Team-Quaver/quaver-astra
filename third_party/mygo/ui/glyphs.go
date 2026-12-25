package ui

import (
	"math"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// Font is a font for text a Draw function places itself, glyph by glyph
// (Shape), as a terminal's grid or a code editor's lines: a family list
// as s.Font takes it, a size in DIPs (14 when 0), a weight from 100
// to 900 (400 when 0), italics, and OpenType features, comma separated
// ("liga=0, calt=0").
type Font struct {
	Family   string
	Size     float32
	Weight   int
	Italic   bool
	Features string
	// Lang is the language of the text, a BCP 47 tag; "" is the app's.
	Lang string
	// Thicken draws the glyphs with a thicker stroke, as Ghostty's
	// font-thicken: on macOS, with Core Text's font smoothing at its
	// strongest. It changes nothing elsewhere.
	Thicken bool
	// Antialiased draws the glyphs without font smoothing, thinner, on
	// macOS. It changes nothing elsewhere.
	Antialiased bool
}

func (f Font) style() text.Style {
	return text.Style{Family: f.Family, Size: f.Size, Weight: f.Weight, Italic: f.Italic, Features: f.Features, Lang: f.Lang}
}

// FontMetrics are the vertical metrics of a font, in DIPs: how far its
// glyphs reach above and below the baseline, and the gap it leaves
// between lines. CapHeight and XHeight are how high a flat capital (H)
// and a lowercase x reach above the baseline, as CSS's cap and ex units:
// what centres a label on its capitals, rather than on its font's ascent
// and descent, in whichever font the system gives it. Where the font
// doesn't give them, they are estimated.
type FontMetrics struct {
	Ascent, Descent, LineGap float32
	CapHeight, XHeight       float32
}

// Metrics returns the font's metrics.
func (f Font) Metrics() FontMetrics {
	st := f.style()
	a, d, h := text.Shared().Metrics(st)
	ch, xh := text.Shared().Heights(st)
	return FontMetrics{Ascent: a, Descent: d, LineGap: max(h-a-d, 0), CapHeight: ch, XHeight: xh}
}

// Glyph is a glyph that Shape placed, which Painter.Glyphs paints.
type Glyph struct {
	// Cluster is the rune of the text the glyph's cluster starts at, and
	// Runes how many runes the cluster holds.
	Cluster, Runes int
	// X is the left of the glyph's advance from the start of the text,
	// and Advance its width. Move X to paint the glyph elsewhere, as in
	// the cell of a grid.
	X, Advance float32
	// RTL marks a glyph of a right-to-left run.
	RTL bool

	thick, flat bool
	id          uint32
	font        *text.Font
	// y is how far below the baseline shaping put the glyph, as a mark
	// above or below its base: negative above.
	y float32
}

// Shape shapes s in font f, on one line, for Painter.Glyphs: the
// system's text engine finds the font, falls back to others for what it
// lacks, and applies ligatures and kerning. It caches nothing: keep the
// glyphs of text painted again. The glyphs are in visual order, X
// ascending.
func Shape(s string, f Font) []Glyph {
	l := text.Shared().Shape(text.Params{Text: s, Style: f.style(), NoWrap: true, KeepSpaces: true})
	var out []Glyph
	for _, line := range l.Lines {
		for _, g := range line.Glyphs {
			out = append(out, Glyph{Cluster: g.Cluster, Runes: g.Runes, X: line.X + g.X, Advance: g.Advance, RTL: g.RTL,
				font: g.Font, id: g.ID, thick: f.Thicken, flat: f.Antialiased, y: g.Y - line.Baseline})
		}
	}
	return out
}

// GlyphShadow paints the shadow of glyphs that Shape made, drawn in c
// from x on the baseline at y as Glyphs places them, and nothing of the
// glyphs: their shapes offset by sx and sy DIPs and blurred by blur, in
// shadow, as TextShadow casts those of text in c. Painted before Glyphs,
// it goes under them; called once for each shadow, the last first, it
// paints a list of shadows as CSS's text-shadow does. A transparent c
// casts the shadow of glyphs left undrawn, as transparent text does.
//
//	glyphs := ui.Shape(label, font)
//	p.GlyphShadow(glyphs, x, y, s.Palette.Text, 0, 1, 2, s.RGBA(0, 0, 0, 0.4))
//	p.Glyphs(glyphs, x, y, s.Palette.Text)
func (p *Painter) GlyphShadow(glyphs []Glyph, x, y float32, c style.Color, sx, sy, blur float32, shadow style.Color) {
	blur = max(blur, 0)
	// The blur reaches three sigmas, of half the blur each.
	p.glyphMasks(glyphs, x, y, c, sx, sy, blur*1.5, (*text.System).ShadowGlyph, blur/2, shadow)
}

// GlyphStroke strokes the outlines of glyphs that Shape made, drawn in c
// from x on the baseline at y as Glyphs places them, and nothing of the
// glyphs: a stroke width DIPs wide in stroke, centered on the outlines
// and round at their corners, as TextStroke strokes those of text in c.
// Painted before Glyphs, half of it shows around them, as an element's
// text's stroke does (CSS's paint-order: stroke fill); painted after, it
// covers their edges too, as CSS's -webkit-text-stroke. A width of zero
// or less, or NaN, strokes nothing.
//
//	glyphs := ui.Shape(label, font)
//	p.GlyphStroke(glyphs, x, y, s.Palette.Text, 2, s.Palette.Background)
//	p.Glyphs(glyphs, x, y, s.Palette.Text)
func (p *Painter) GlyphStroke(glyphs []Glyph, x, y float32, c style.Color, width float32, stroke style.Color) {
	if !(width > 0) { // NaN too
		return
	}
	// The stroke reaches half its width past the outlines: a whole width
	// leaves room for the pixels at its edge.
	p.glyphMasks(glyphs, x, y, c, 0, 0, width, (*text.System).StrokeGlyph, width, stroke)
}

// glyphMasks paints a mask of each of glyphs that Shape made, drawn in c
// from x on the baseline at y as Glyphs places them, and nothing of the
// glyphs: the image img makes of it, as of text in c, with size DIPs
// (glyphImage), moved by dx and dy DIPs, in mc. Glyphs whose masks reach
// no further than reach DIPs past them into what shows are left out.
func (p *Painter) glyphMasks(glyphs []Glyph, x, y float32, c style.Color, dx, dy, reach float32, img glyphImage, size float32, mc style.Color) {
	c, mc = p.e.theme.Resolve(c), p.e.theme.Resolve(mc)
	if mc.A == 0 || len(glyphs) == 0 {
		return
	}
	sys := p.e.text
	// Rasterized at the size a transform shows them at, as Glyphs does.
	gs := glyphSpace{scale: p.scale, q: 1}
	if p.xf.Set {
		last := glyphs[len(glyphs)-1]
		if f := glyphs[0].font; f != nil {
			gs = p.glyphSpaceAt(x+(glyphs[0].X+last.X+last.Advance)/2, y, f.Size)
		}
	}
	s := gs.scale
	// Its baseline settles with that of the glyphs (glyphSpace.settle).
	gs.settle(sys, y*s+gs.dy)
	// The glyphs masked are those of the text's color, as for elements.
	shade := text.ShadeOf(c.R, c.G, c.B)
	gc := sceneColor(mc.Alpha(p.opacity))
	left, right := (p.clip.X-reach)*s, (p.clip.X+p.clip.W+reach)*s
	start := int32(len(p.s.Glyphs))
	for _, g := range glyphs {
		if g.font == nil {
			continue
		}
		pen := (x+g.X+dx)*s + gs.dx
		if !p.xf.Set && (pen > right || pen+(g.Advance+g.font.Size)*s < left) {
			continue
		}
		sh := shade
		if g.thick {
			sh = text.Thick
		} else if g.flat {
			sh = text.Flat
		}
		gi := img(sys, g.font, g.id, s, pen, sh, p.lcd(), gs.hint(), size*s)
		if !gi.OK {
			continue
		}
		p.s.Glyphs = append(p.s.Glyphs, maskGlyph(gi, pen, sys.Baseline((y+g.y+dy)*s+gs.dy), gc))
	}
	if end := int32(len(p.s.Glyphs)); end > start {
		gs.op(p, start, end)
	}
}

// maskGlyph is the scene glyph of gi, the mask of a glyph's shadow or
// stroke, for the glyph's pen at pen and its baseline at baseline, in
// device pixels, painted in c.
func maskGlyph(gi text.GlyphImage, pen, baseline float32, c scene.Color) scene.Glyph {
	return scene.Glyph{
		X: float32(math.Floor(float64(pen))) + gi.Left, Y: baseline + gi.Top, W: float32(gi.W), H: float32(gi.H),
		U: gi.X, V: gi.Y, UW: gi.W, VH: gi.H, Color: c,
	}
}

// Glyphs paints glyphs that Shape made from x, on the baseline at y, in
// c. Glyphs outside what shows of the window are left out.
func (p *Painter) Glyphs(glyphs []Glyph, x, y float32, c style.Color) {
	c = p.e.theme.Resolve(c)
	if c.A == 0 || len(glyphs) == 0 {
		return
	}
	sys := p.e.text
	// Rasterized at the size a transform shows them at, if it scales
	// them (glyphSpace).
	gs := glyphSpace{scale: p.scale, q: 1}
	if p.xf.Set {
		last := glyphs[len(glyphs)-1]
		if f := glyphs[0].font; f != nil {
			gs = p.glyphSpaceAt(x+(glyphs[0].X+last.X+last.Advance)/2, y, f.Size)
		}
	}
	s := gs.scale
	shade := text.ShadeOf(c.R, c.G, c.B)
	gc := sceneColor(c.Alpha(p.opacity))
	gs.settle(sys, y*s+gs.dy)
	baseline := sys.Baseline(y*s + gs.dy)
	start := int32(len(p.s.Glyphs))
	left, right := p.clip.X*s, (p.clip.X+p.clip.W)*s
	for _, g := range glyphs {
		if g.font == nil {
			continue
		}
		pen := (x+g.X)*s + gs.dx
		if !p.xf.Set && (pen > right || pen+(g.Advance+g.font.Size)*s < left) {
			continue
		}
		sh := shade
		if g.thick {
			sh = text.Thick
		} else if g.flat {
			sh = text.Flat
		}
		gi := sys.Glyph(g.font, g.id, s, pen, sh, p.lcd(), gs.hint())
		if !gi.OK {
			continue
		}
		gb := baseline
		if g.y != 0 {
			gb = sys.Baseline((y+g.y)*s + gs.dy)
		}
		p.s.Glyphs = append(p.s.Glyphs, scene.Glyph{
			X: float32(math.Floor(float64(pen))) + gi.Left, Y: gb + gi.Top, W: float32(gi.W), H: float32(gi.H),
			U: gi.X, V: gi.Y, UW: gi.W, VH: gi.H,
			Color: gc, Colored: gi.Colored, Subpixel: gi.Subpixel, Thin: gi.Thin,
		})
	}
	if end := int32(len(p.s.Glyphs)); end > start {
		gs.op(p, start, end)
	}
}
