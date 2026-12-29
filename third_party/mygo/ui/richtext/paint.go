package richtext

import (
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// checkmark draws the check of a task done.
var checkmark = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><path d="M3.5 8.5l3 3 6-7" fill="none" stroke="#000" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>`))

// draw paints paragraph id in r, its row's box: what its style shows
// behind it, the selection, its text and attachments, its list's marker,
// the composition and the caret.
func (ed *editor) draw(id uint64, p *ui.Painter, r ui.Rect) {
	i, ok := ed.index(id)
	if !ok {
		return
	}
	pv := ed.view(i, r.W)
	ed.stats.painted++
	pv.shown = ed.paintKeyOf(i, pv)
	lk := &ed.look
	st := pv.key.style
	x, y := r.X+pv.left, r.Y+pv.above
	ed.paintBlock(p, pv, r)
	if t, ok := pv.t.(*rowText); ok {
		ed.paintRow(p, pv, t, x, y)
	}
	// The selection.
	if k := pv.shown; k.selA < k.selB || k.nl {
		sel := lk.Selection
		if k.dim {
			sel = style.Palette.Text.Alpha(0.12)
		}
		for _, s := range pv.t.selection(k.selA, k.selB) {
			p.Fill(ui.Rect{X: x + s.X, Y: y + s.Y, W: s.W, H: s.H}, sel, 0)
		}
		if k.nl {
			// The newline selected, as a space after the line.
			cx, cy, ch := pv.t.caretAt(text.CaretPosition{Index: ed.displayLen(i, pv), Affinity: text.Upstream})
			p.Fill(ui.Rect{X: x + cx, Y: y + cy, W: lk.size * 0.35, H: ch}, sel, 0)
		}
	}
	// The runs' backgrounds, code's pills and highlights.
	start := 0
	for k := range pv.runs {
		rl := &pv.runs[k]
		if rl.bg.IsSet() && rl.attachment == nil {
			for _, s := range pv.t.selection(start, rl.end) {
				pad := float32(0)
				if rl.code {
					pad = 2
				}
				p.Fill(ui.Rect{X: x + s.X - pad, Y: y + s.Y, W: s.W + 2*pad, H: s.H}, rl.bg, rl.radius)
			}
		}
		start = rl.end
	}
	// The text, each run in its color, and its lines.
	base := lk.Text
	if st.Quote {
		base = lk.QuoteText
	}
	pv.t.each(func(l *text.Layout, lx, ly float32, r0 int) {
		p.TextColored(l, x+lx, y+ly, base, func(c int) (style.Color, bool) {
			if rl := pv.runAt(r0 + c); rl != nil && rl.color.IsSet() {
				return rl.color, true
			}
			return style.Color{}, false
		})
		start := 0
		for k := range pv.runs {
			rl := &pv.runs[k]
			a, b := max(start-r0, 0), min(rl.end-r0, len(l.Runes))
			if (rl.under || rl.strike) && a < b {
				c := base
				if rl.color.IsSet() {
					c = rl.color
				}
				p.Decorate(l, x+lx, y+ly, a, b, c, rl.under, rl.strike)
			}
			start = rl.end
		}
		ed.paintObjects(p, pv, l, x+lx, y+ly, r0)
	})
	ed.paintMarker(p, pv, x, y)
	if i == 0 && ed.text.Len() == 0 && ed.compose == "" && ed.opts.Placeholder != "" {
		pl := ed.ts.Layout(text.Params{Text: ed.opts.Placeholder, Style: lk.paraStyle(st), Width: max(r.W-pv.left-pv.right, 1)})
		p.Text(pl, x, y, lk.Muted)
	}
	// What an input method composes, underlined.
	if ed.compose != "" && ed.caretPara() == i {
		cl := ed.caret - ed.text.paraStart(i)
		for _, s := range pv.t.selection(cl, cl+len([]rune(ed.compose))) {
			p.Fill(ui.Rect{X: x + s.X, Y: y + s.Y + s.H - 2, W: s.W, H: 1}, lk.Text, 0)
		}
	}
	if pv.shown.caret >= 0 {
		cx, cy, ch := ed.caretIn(i, pv)
		w := max(1/p.Scale(), 1)
		p.Fill(ui.Rect{X: x + cx, Y: y + cy, W: w, H: ch}, lk.Caret, 0)
	}
}

// paintKeyOf returns what paragraph i paints of the selection, the caret
// and the focus.
func (ed *editor) paintKeyOf(i int, pv *paraView) paintKey {
	k := paintKey{caret: -1}
	a, z := ed.selection()
	ps := ed.text.paraStart(i)
	pe := ps + seqAt(ed.text.seq(), i).n
	if a != z && a <= pe && z >= ps {
		k.selA, k.selB = ed.display(i, max(a, ps)-ps), ed.display(i, min(z, pe)-ps)
		k.nl = z > pe && i < ed.text.ParagraphCount()-1
		// Without the focus, as a toolbar's button takes it, the
		// selection shows in gray.
		k.dim = !ed.focused
	}
	if ed.focused && !ed.opts.ReadOnly && a == z && ed.caretPara() == i && ed.blinkOn && (ed.active == nil || ed.active.Peek()) {
		k.caret = ed.caret - ps
		if ed.compose != "" {
			k.composeCaret = ed.composeCaret
		}
		k.affinity = ed.affinity
	}
	return k
}

// paintBlock paints what a paragraph shows behind its text: the
// background of a block of code, the bars of a quotation.
func (ed *editor) paintBlock(p *ui.Painter, pv *paraView, r ui.Rect) {
	lk := &ed.look
	st := pv.key.style
	ctx := &pv.key.ctx
	indent := float32(st.Indent) * lk.indent
	if st.CodeBlock {
		// One block for the paragraphs of code next to each other, rounded
		// at its ends, below the app's margin (Space).
		radius := lk.size * lk.CodeBlockRadius
		m := ctx.margin
		box := ui.Rect{X: r.X + indent, Y: r.Y + m, W: r.W - indent, H: r.H - m}
		fill := box
		if !ctx.codeFirst {
			fill.Y, fill.H = fill.Y-2*radius, fill.H+2*radius
		}
		if !ctx.codeLast {
			fill.H += 2 * radius
		}
		p.Clip(box, 0, func() { p.Fill(fill, lk.CodeBlockBackground, radius) })
	}
	if depth := st.quoteDepth(); depth > 0 {
		top, h := r.Y, r.H
		if ctx.quoteAbove == 0 {
			top, h = top+ctx.barTop, h-ctx.barTop
		}
		w := lk.QuoteBarWidth
		for level := range depth {
			bar := ui.Rect{X: r.X + indent + float32(level)*lk.quoteIndent(), Y: top, W: w, H: h}
			// Rounded only at the ends of its quotation.
			radii := [4]float32{w / 2, w / 2, w / 2, w / 2}
			if ctx.quoteAbove > level {
				radii[0], radii[1] = 0, 0
			}
			if ctx.quoteBelow > level {
				radii[2], radii[3] = 0, 0
			}
			p.FillRadii(bar, radii, lk.QuoteBar)
		}
	}
}

// paintMarker paints the marker of an item of a list: its bullet, its
// number, or its check box.
func (ed *editor) paintMarker(p *ui.Painter, pv *paraView, x, y float32) {
	st := pv.key.style
	if st.List == NoList || ed.opts.HideMarker != nil && ed.opts.HideMarker(st) {
		return
	}
	lk := &ed.look
	_, ly, lh := pv.t.caretAt(text.CaretPosition{})
	size := lk.paraStyle(st).Size
	if st.List == Tasks {
		box := size * 0.95
		bx := x - lk.indent + (lk.indent-box)/2 - lk.indent*0.1
		if in := lk.taskInset(); in > 0 {
			box = lk.size * 0.95
			bx = x - in + (lk.size-box)/2
		}
		by := y + ly + (lh-box)/2
		r := ui.Rect{X: bx, Y: by, W: box, H: box}
		if st.Checked {
			p.Fill(r, lk.Checkbox, box*0.25)
			p.Icon(checkmark, r, lk.Checkmark)
		} else {
			p.Border(r, lk.Muted, 1.25, box*0.25)
		}
		return
	}
	ml := pv.markerLay
	if ml == nil {
		return
	}
	mx := x - ml.Width - lk.indent*0.25
	if st.List == Bullets {
		mx = x - lk.indent*0.5 - ml.Width/2
	}
	p.Text(ml, mx, y+ly, lk.Marker)
}

// paintObjects draws the attachments of a layout at (x, y), whose first
// rune is the paragraph's r0: an image, the app's drawing, or a box with
// the attachment's name.
func (ed *editor) paintObjects(p *ui.Painter, pv *paraView, l *text.Layout, x, y float32, r0 int) {
	if pv.block {
		return
	}
	for li := range l.Lines {
		line := &l.Lines[li]
		for _, g := range line.Glyphs {
			if !g.Object {
				continue
			}
			rl := pv.runAt(r0 + g.Cluster)
			if rl == nil || rl.attachment == nil {
				continue
			}
			at := rl.attachment
			r := ui.Rect{X: x + g.X, Y: y + line.Baseline - rl.oh, W: rl.ow, H: rl.oh}
			switch {
			case at.Draw != nil:
				at.Draw(p, r)
			case at.Image != nil:
				p.Image(at.Image, r, ui.Contain)
			default:
				// Not loaded: a box with its name.
				p.Fill(r, ed.look.CodeBlockBackground, 4)
				p.Border(r, style.Palette.Border, 1, 4)
				if at.Name != "" {
					nl := ed.ts.Layout(text.Params{Text: at.Name, Style: text.Style{Family: ed.look.family, Size: ed.look.size * 0.85}, Width: max(r.W-8, 1)})
					p.Clip(r, 4, func() { p.Text(nl, r.X+4, r.Y+(r.H-nl.Height)/2, ed.look.Muted) })
				}
			}
		}
	}
}
