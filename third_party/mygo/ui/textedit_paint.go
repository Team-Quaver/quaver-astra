package ui

import (
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// setScroll scrolls a text area's text to y, kept as the paragraph at the
// top of the view and how far into it the view starts.
func (ed *textEdit) setScroll(y float32) {
	ed.top = ed.paraAt(y)
	ed.topOff = y - ed.paraTop(ed.top)
	ed.scrollY = y
}

// layVisible lays out the paragraphs of a text area in a view h high,
// from the one at its top, and sets scrollY from where that one is now.
func (ed *textEdit) layVisible(h float32) {
	ed.top = max(0, min(ed.top, len(ed.paras)-1))
	// Those above it that show in the padding over the view, then those
	// in it and in the padding under it.
	for k, y := ed.top-1, ed.topOff; k >= 0 && y < ed.padT; k-- {
		ed.layoutOf(k)
		y += ed.paras[k].h
	}
	y := -ed.topOff
	for k := ed.top; k < len(ed.paras) && y <= h+ed.padB; k++ {
		ed.layoutOf(k)
		y += ed.paras[k].h
	}
	ed.scrollY = ed.paraTop(ed.top) + ed.topOff
}

// scrollBy scrolls a text area's text, a NoWrap one's sideways too, as
// Shift turns a mouse's wheel.
func (ed *textEdit) scrollBy(dx, dy float32) bool {
	if ed.noWrap && ed.e.mods&Shift != 0 && dx == 0 {
		dx, dy = dy, 0
	}
	return ed.scrollXY(dx, dy)
}

// ownBarScroll scrolls a text area's text by (dx, dy), as its scroll
// bars do (ownBars).
func (ed *textEdit) ownBarScroll(dx, dy float32) { ed.scrollXY(dx, dy) }

// scrollXY scrolls a text area's text by (dx, dy), a NoWrap one's
// sideways too, and reports whether it moved.
func (ed *textEdit) scrollXY(dx, dy float32) bool {
	if !ed.multi {
		return false
	}
	// The wheel, the bars or a drag take over from a ScrollTo on its way.
	ed.e.stopScroll(ed.id)
	moved := false
	if ed.noWrap {
		lo, hi := ed.extentX(ed.viewW)
		if x := max(lo, min(ed.scrollX+dx, hi-ed.viewW)); x != ed.scrollX {
			ed.scrollX, moved = x, true
		}
	}
	if y := max(0, min(ed.scrollY+dy, ed.height()-ed.viewH)); y != ed.scrollY {
		ed.setScroll(y)
		moved = true
	}
	if moved {
		ed.e.mark(ed.id, dirtyPaint)
	}
	return moved
}

// extentX returns how far a NoWrap text area's lines reach left and
// right, as far as they are laid out, the caret's room after them
// included, in a view w wide: the view scrolls from lo to hi-w.
func (ed *textEdit) extentX(w float32) (lo, hi float32) {
	hi = w
	ts := ed.e.textStyleOf(ed.id)
	cw := ts.caretWidth()
	for k := range ed.paras {
		pa := &ed.paras[k]
		lo, hi = min(lo, pa.x0), max(hi, pa.x1+cw)
	}
	return lo, hi
}

// scrollSingleX scrolls a single-line text input sideways by dx, and
// reports whether it moved.
func (ed *textEdit) scrollSingleX(dx float32) bool {
	if dx == 0 || ed.viewW <= 0 || ed.code != nil {
		return false
	}
	ed.relayout()
	ts := ed.e.textStyleOf(ed.id)
	tw := ed.layoutOf(0).Width + ts.caretWidth()
	if tw <= ed.viewW {
		return false
	}
	x := max(0, min(ed.scrollX+dx, tw-ed.viewW))
	if x == ed.scrollX {
		return false
	}
	ed.scrollX = x
	ed.e.mark(ed.id, dirtyPaint)
	return true
}

// stopDrag stops a pending drag-scroll timer, if any.
func (ed *textEdit) stopDrag() {
	if ed.drag != nil {
		ed.drag()
		ed.drag = nil
	}
}

// dragStep scrolls an input a step toward where a press drags past its
// edges, and the selection with it, a step a frame until it stops there
// or comes back in.
func (ed *textEdit) dragStep() {
	e := ed.e
	if e.pressed != ed.id {
		ed.stopDrag()
		return
	}
	l, t, _, _ := e.style(ed.id).edges()
	x, y := ed.dragAt.X-l, ed.dragAt.Y-t
	past := func(at, size float32) float32 {
		switch {
		case at < 0:
			return -max(min(-at, 2*dragScrollEdge)/2, 1)
		case at > size:
			return max(min(at-size, 2*dragScrollEdge)/2, 1)
		}
		return 0
	}
	var dx, dy float32
	if !ed.multi {
		dx = past(x, ed.viewW)
	} else {
		if ed.noWrap {
			dx = past(x, ed.viewW)
		}
		dy = past(y, ed.viewH)
	}
	if dx == 0 && dy == 0 {
		ed.stopDrag()
		return
	}
	if ed.drag != nil {
		return
	}
	var moved bool
	if !ed.multi {
		moved = ed.scrollSingleX(dx)
	} else {
		moved = ed.scrollXY(dx, dy)
	}
	if !moved {
		return
	}
	ed.drag = e.schedule(16*time.Millisecond, func() {
		ed.drag = nil
		if ed.alive() {
			ed.dragStep()
		}
	})
	// The selection follows to the text that came in.
	ed.pointer(PointerEvent{Kind: PointerMove, X: ed.dragAt.X, Y: ed.dragAt.Y})
}

// place scrolls the text so that the caret shows, and lays out the
// paragraphs in view, in a view w×h, with a caret cw wide.
func (ed *textEdit) place(w, h, cw float32) {
	cx, cy, ch := ed.caretXY(ed.caret)
	reveal := ed.reveal
	if !ed.multi {
		// The caret stays in view, and the text fills the input as it can.
		// Text narrower than the input goes where TextAlign puts it, as it
		// did before 1.0: Start is the right of an input laid out right to
		// left. The caret keeps its room inside, at the right too, where
		// the input's clip would cut it away on the edge. It is a negative
		// scroll, which everything that reads it follows.
		tw := ed.layoutOf(0).Width + cw
		if room := w - tw; room >= 0 {
			switch ed.align {
			case text.Center:
				ed.scrollX = -room / 2
			case text.End, text.Right:
				ed.scrollX = -room
			default:
				ed.scrollX = 0
			}
		} else if ed.e.focused != ed.id {
			// Without the focus, it shows its start, as before 1.0 and
			// as AppKit's fields do: its right, laid out right to left.
			ed.scrollX = 0
			if ed.rtl {
				ed.scrollX = tw - w
			}
		} else {
			ed.scrollX = max(0, min(ed.scrollX, tw-w))
			if reveal || ed.e.pressed != ed.id {
				if cx-ed.scrollX > w-cw {
					ed.scrollX = cx - w + cw
				} else if cx < ed.scrollX {
					ed.scrollX = cx
				}
			}
		}
		// Its line is centered in a taller input, as it was before 1.0:
		// a negative scroll, which everything that reads it follows.
		ed.scrollY = min(0, (ed.layoutOf(0).Height-h)/2)
		ed.reveal = false
		return
	}
	// Where ScrollTo goes, unless the caret moved since: it shows then.
	scroll := ed.scrollPending && !reveal
	ed.scrollPending = false
	if scroll {
		ed.setScroll(max(0, min(ed.scrollToY, ed.height()-h)))
	}
	ed.layVisible(h)
	if ed.reveal {
		_, cy, ch = ed.caretXY(ed.caret)
		switch {
		case cy < ed.scrollY:
			ed.setScroll(cy)
			ed.layVisible(h)
		case cy+ch > ed.scrollY+h:
			// The paragraphs above the caret's that will show are laid
			// out first, so that their heights, not those estimated, put
			// it at the bottom of the view.
			for k, sum := ed.paraOf(ed.caret), float32(0); k >= 0 && sum < h; k-- {
				ed.layoutOf(k)
				sum += ed.paras[k].h
			}
			_, cy, ch = ed.caretXY(ed.caret)
			ed.setScroll(cy + ch - h)
			ed.layVisible(h)
		}
		ed.reveal = false
	}
	// Within the text, as its heights are known now: what comes into
	// view at its end is measured, which may move the end again.
	for range 3 {
		y := ed.scrollY
		if scroll {
			y = ed.scrollToY
		}
		y = max(0, min(y, ed.height()-h))
		if y == ed.scrollY {
			break
		}
		ed.setScroll(y)
		ed.layVisible(h)
	}
	if !ed.noWrap {
		ed.scrollX = 0
		return
	}
	// Sideways, a NoWrap area's: the caret comes into view as it moves,
	// ScrollTo goes where it says, and the view stays within the lines.
	if scroll {
		ed.scrollX = ed.scrollToX
	} else if reveal {
		cx, _, _ = ed.caretXY(ed.caret)
		if cx < ed.scrollX {
			ed.scrollX = cx
		} else if cx+cw > ed.scrollX+w {
			ed.scrollX = cx + cw - w
		}
	}
	lo, hi := ed.extentX(w)
	ed.scrollX = max(lo, min(ed.scrollX, hi-w))
}

// draw paints the text, the selection, the composition and the caret.
func (ed *textEdit) draw(p *Painter, r Rect) {
	e := ed.e
	st := e.style(ed.id)
	l, t, rr, b := st.edges()
	x0, y0 := r.X+l, r.Y+t
	w, h := max(r.W-l-rr, 0), max(r.H-t-b, 0)
	ed.viewW, ed.viewH = w, h
	bw := st.BorderWidth
	ed.padT, ed.padB = max(t-bw, 0), max(b-bw, 0)
	ts := e.textStyleOf(ed.id)
	caretW := ts.caretWidth()
	ed.setWidth(caretRoom(w, caretW))
	ed.place(w, h, caretW)
	caret := e.caretShown(ed.id) && !ed.readOnly
	selected := e.showsSelection(ed.id)
	cx, cy, ch := ed.caretXY(ed.caret)
	color, sel := ts.color, ts.selectionColor()
	caretColor := style.Palette.Text
	if ts.caret.IsSet() {
		caretColor = ts.caret
	}
	placeholder := style.Palette.TextMuted
	if ts.placeholder.IsSet() {
		placeholder = ts.placeholder
	}
	last := ed.top
	inner := Rect{r.X + bw, r.Y + bw, max(r.W-2*bw, 0), max(r.H-2*bw, 0)}
	// cut clips a single line laid out as pl, painted at px, to the
	// content box at the sides it runs past, as browsers and AppKit's
	// fields do: the padding may hold icons, as SearchField's does. A
	// side it ends within keeps the padding, for what a glyph's ink
	// reaches past its box. It reports whether it pushed a clip.
	cut := func(pl *text.Layout, px float32) bool {
		if ed.multi || len(pl.Lines) == 0 {
			return false
		}
		const slack = 1e-3 // what rounding adds to a line that fits
		ln := &pl.Lines[0]
		left, right := inner.X, inner.X+inner.W
		past := false
		if px+ln.X < x0-slack {
			left, past = x0, true
		}
		if px+ln.X+ln.Width > x0+w+slack {
			right, past = x0+w, true
		}
		if past {
			p.pushClip(Rect{left, inner.Y, max(right-left, 0), inner.H}, 0)
		}
		return past
	}
	p.Clip(inner, max(st.Radius-bw, 0), func() {
		ox, oy := x0-ed.scrollX, y0-ed.scrollY
		if ed.n() == 0 && ed.composing == "" && ed.placeholder != "" {
			pp, px, py := ed.params(ed.placeholder), ox, oy
			if !ed.multi {
				// Aligned in the content box, as wide as its layout, and
				// centered in it as the value is: its line may be taller.
				pp.Width, pp.Align, px = max(caretRoom(w, caretW), 1), ed.align, x0
			}
			pl := e.text.Layout(pp)
			if !ed.multi {
				py = y0 + max((h-pl.Height)/2, 0)
			}
			clipped := cut(pl, px)
			p.Text(pl, px, py, placeholder)
			if clipped {
				p.popClip()
			}
		}
		a, b := ed.sel()
		rs := ed.ranges()
		cp := -1
		if ed.composing != "" {
			cp = ed.paraOf(ed.caret)
		}
		first := 0
		if ed.multi {
			// From the paragraph showing in the padding over the view.
			first = min(ed.top, ed.paraAt(ed.scrollY-ed.padT))
		}
		for k := first; k < len(ed.paras); k++ {
			py := ed.paraTop(k)
			if py > ed.scrollY+h+ed.padB {
				break
			}
			last = k
			pl := ed.layoutOf(k)
			pa, pb := ed.edges(k)
			y := oy + py
			clipped := cut(pl, ox)
			_, rp := ed.rangeSpans(pa, pb, true)
			if rp != nil {
				// The ranges' boxes, under the selection.
				rp.boxes(p, pl, ox, y)
			}
			if selected && a != b && b >= pa && a <= pb {
				// Each run selected, apart in the text's order as the
				// arrows may select them in text of both directions.
				for _, r := range rs {
					if r.End < pa || r.Start > pb {
						continue
					}
					la, lb := max(r.Start-pa, 0), min(r.End-pa, pb-pa)
					for _, s := range pl.SelectionOn(la, lb, r.End > pb) {
						p.Fill(Rect{ox + s.X, y + s.Y, s.W, s.H}, sel, 0)
					}
				}
			}
			if rp != nil {
				// The ranges' colors over the text's.
				p.TextColored(pl, ox, y, color, rp.color)
			} else {
				p.Text(pl, ox, y, color)
			}
			if k == cp {
				at := ed.caret - pa
				for _, s := range pl.Selection(at, at+utf8.RuneCountInString(ed.composing)) {
					p.Fill(Rect{ox + s.X, y + s.Y + s.H - 1.5, s.W, 1}, color, 0)
				}
			}
			if clipped {
				p.popClip()
			}
		}
		if caret && caretW > 0 && (a == b || ed.composing != "") {
			// Not cut with the text: rounded, it may end a pixel past the
			// content box. On whole device pixels, as the system's fields draw it: a
			// width rounded, of one pixel at least, at a pixel's edge.
			sc := p.scale
			x := round((ox+cx)*sc) / sc
			p.Fill(Rect{x, oy + cy, max(round(caretW*sc), 1) / sc, max(ch, 1)}, caretColor, 0)
		}
	})
	if ed.multi {
		ed.forget(ed.top, last)
		g := ed.ownBarGeometry(r)
		if g.vertical {
			p.Fill(g.v, p.Theme().Scrollbar, areaBarWidth/2)
		}
		if g.horizontal {
			p.Fill(g.h, p.Theme().Scrollbar, areaBarWidth/2)
		}
	}
}

// areaBarWidth is how wide a text area's scroll bars' thumbs are, and
// areaBarInset how far in from its box's edge they are.
const areaBarWidth, areaBarInset = 6, 2

// ownBarGeometry returns where a text area whose box is at box shows its
// scroll bars (ownBars): the one at its right as high as its view, and a
// NoWrap one's along its bottom as wide, each of a thumb's width and the
// room around it, which a press takes, and whose thumb moves along all of
// it; none that Scrollbars or ScrollbarAxes hides.
func (ed *textEdit) ownBarGeometry(box Rect) scrollGeometry {
	g := scrollGeometry{style: ScrollbarStyle{Flush: true}}
	if !ed.multi {
		return g
	}
	var hide uint8
	if xe := ed.e.ext[ed.id]; xe != nil && xe.scroll.bars != nil {
		hide = xe.scroll.bars.hide
	}
	if hide&barHideAll != 0 {
		return g
	}
	l, t, rr, b := ed.e.style(ed.id).edges()
	w, h := max(box.W-l-rr, 0), max(box.H-t-b, 0)
	const sw, inset = areaBarWidth, areaBarInset
	if total := ed.height(); hide&barHideY == 0 && total > h+0.5 && h > 0 {
		g.vertical = true
		g.viewH, g.contentH, g.offY = h, total, ed.scrollY
		x := box.X + box.W - sw - inset
		g.vTrack = Rect{x - inset, box.Y + t, sw + 2*inset, h}
		at, length := scrollThumb(box.Y+t, h, h, total, ed.scrollY, 24, 0, 0)
		g.v = Rect{x, at, sw, length}
	}
	if ed.noWrap && hide&barHideX == 0 {
		if lo, hi := ed.extentX(w); hi-lo > w+0.5 && w > 0 {
			// Sideways, along the bottom.
			g.horizontal = true
			g.viewW, g.contentW, g.offX = w, hi-lo, ed.scrollX-lo
			y := box.Y + box.H - sw - inset
			g.hTrack = Rect{box.X + l, y - inset, w, sw + 2*inset}
			at, length := scrollThumb(box.X+l, w, w, hi-lo, ed.scrollX-lo, 24, 0, 0)
			g.h = Rect{at, y, length, sw}
		}
	}
	return g
}
