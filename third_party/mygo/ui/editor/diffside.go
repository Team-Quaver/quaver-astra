package editor

import (
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// diffSide shows a side of a diff in an editor.
type diffSide struct {
	d       *DiffState
	old     bool
	unified bool
	hide    []lineSpan
	blks    []block
	// hideV counts how often the side's hidden lines changed (setSide):
	// what the diff's find keys its matches on, for the shown lines only.
	hideV        int
	palette      diffColors
	background   style.Color
	transparent  bool
	paletteReady bool
}

func (s *diffSide) hidden() []lineSpan { return s.hide }

func (s *diffSide) blocks() []block { return s.blks }

// hunkOf returns the hunk holding line of the side, or -1.
func (s *diffSide) hunkOf(line int) int {
	hs := s.d.model.hunks
	if s.old {
		i := sort.Search(len(hs), func(i int) bool { return hs[i].A1 > line })
		if i < len(hs) && hs[i].A0 <= line {
			return i
		}
		return -1
	}
	i := sort.Search(len(hs), func(i int) bool { return hs[i].B1 > line })
	if i < len(hs) && hs[i].B0 <= line {
		return i
	}
	return -1
}

// empty reports whether the side's text has no lines, as of a file added
// or deleted: the hunks count none of it, as git does, though its editor
// keeps one, which is not numbered, selected or commented on.
func (s *diffSide) empty() bool {
	if s.old {
		return s.d.noLines(s.d.eds[0].view.text, true)
	}
	return s.d.noLines(s.d.eds[1].view.text, false)
}

func (s *diffSide) colors(ed *editor) diffColors {
	t := ed.theme
	p := &s.palette
	if !s.paletteReady || s.background != t.Background || s.transparent != t.Transparent || p.added != t.Added || p.deleted != t.Deleted || p.modified != t.Modified {
		s.background, s.transparent = t.Background, t.Transparent
		*p = t.diff(isDark(t.Background))
		s.paletteReady = true
	}
	return *p
}

func (s *diffSide) lineStyle(line int) lineLook {
	d := s.d
	var st lineLook
	ed := &d.eds[1]
	if s.old {
		ed = &d.eds[0]
	}
	if s.hunkOf(line) >= 0 {
		dc := s.colors(ed)
		if s.old {
			st.bg, st.gutter, st.number = dc.deletedLine, dc.deletedGutter, dc.deleted
			st.bar, st.stripes, st.sign = dc.deleted, true, "-"
		} else {
			st.bg, st.gutter, st.number = dc.addedLine, dc.addedGutter, dc.added
			st.bar, st.sign = dc.added, "+"
		}
		// With connectors, a change of lines on both sides is blue on both,
		// as the band between them.
		if d.unaligned() {
			if hk := d.model.hunks[s.hunkOf(line)]; hk.A1 > hk.A0 && hk.B1 > hk.B0 {
				st.bg, st.gutter = bridgeTints(ed.theme, dc.modified)
				st.number = dc.modified
			}
		}
		if d.NoBackground {
			st.bg, st.gutter = style.Color{}, style.Color{}
		}
		// The band between the sides marks a change; the bar would double it.
		if d.Indicators != DiffBars || d.unaligned() {
			st.bar = style.Color{}
		}
	}
	if d.unaligned() {
		s.edges(&st, line, ed)
	}
	side := DiffNew
	if s.old {
		side = DiffOld
	}
	flagged := d.flagged(side, line)
	if s.unified && !flagged && len(d.Flagged) > 0 {
		// An unchanged line is the old side's too.
		if old, ok := d.model.oldLineOf(line); ok {
			flagged = d.flagged(DiffOld, old)
		}
	}
	if flagged {
		st = s.flaggedLook(ed, st)
	}
	return s.selectedLook(ed, side, line, st)
}

// flaggedLook returns st as a line of Flagged has it.
func (s *diffSide) flaggedLook(ed *editor, st lineLook) lineLook {
	w := ed.theme.Warning
	st.bg, st.gutter, st.number, st.sign = w.Alpha(0.16), w.Alpha(0.3), w, "!"
	if s.d.Indicators == DiffBars && !s.d.unaligned() {
		st.bar, st.stripes = w, false
	}
	return st
}

// hashDeleted hashes the texts and tokens the deleted lines of b show, and
// which of them are flagged or selected by their numbers: the row they are
// painted with paints again as that changes.
func (s *diffSide) hashDeleted(h *hasher, b *block) {
	d := s.d
	h.int(int(d.model.version))
	h.int(d.oldView.hlGen)
	add := func(kind int, side DiffSide, first, last int) {
		if first, last = max(first, b.from), min(last, b.to-1); side == DiffOld && first <= last {
			h.int(kind)
			h.int(first - b.from)
			h.int(last - b.from)
		}
	}
	if d.hasSel {
		add(1, d.selected.Side, d.selected.Start, d.selected.End)
	}
	for _, r := range d.extraSel {
		add(1, r.Side, r.Start, r.End)
	}
	for _, f := range d.Flagged {
		add(2, f.Side, f.First, f.Last)
	}
	for _, m := range d.GutterMarks {
		if m.Side == DiffOld && m.Line >= b.from && m.Line < b.to {
			h.int(3)
			h.int(m.Line - b.from)
			h.color(m.Color)
			h.int(int(m.Icon))
		}
	}
}

// selectedLook returns st tinted as a line selected by its number
// (LineSelection) when the line of side is, or else st: a line of a
// side's text, or a deleted line of a unified view.
func (s *diffSide) selectedLook(ed *editor, side DiffSide, line int, st lineLook) lineLook {
	d := s.d
	if !d.lineSelected(side, line) {
		return st
	}
	m := ed.theme.Modified
	base := ed.theme.baseBackground()
	bg := st.bg
	if bg.A == 0 {
		bg = base
	} else if bg.A < 255 {
		bg = bg.Over(base)
	}
	st.bg = ed.theme.tint(mixLab(bg, m, 0.18))
	g := st.gutter
	if g.A == 0 {
		g = base
	} else if g.A < 255 {
		g = g.Over(base)
	}
	st.gutter = ed.theme.tint(mixLab(g, m, 0.3))
	st.number = m
	return st
}

func (s *diffSide) words(line int) []diffRange {
	d := s.d
	if d.Inline == DiffInlineNone {
		return nil
	}
	i := s.hunkOf(line)
	if i < 0 {
		return nil
	}
	w := d.model.wordsOf(i, d.Inline)
	if s.old {
		return w.oldWords[line]
	}
	return w.newWords[line]
}

func (s *diffSide) number(line int) int {
	if s.empty() {
		return -1
	}
	if pt := s.d.partial; pt != nil {
		return pt.fileLine(s.old || false, line) + 1
	}
	return line + 1
}

// paintBlock paints a block in r, whose top is at top in the content: a
// filler of rows a side lacks, hatched, or the deleted lines of a unified
// view. Separators leave their room to the elements over it
// (buildSeparators).
func (s *diffSide) paintBlock(p *ui.Painter, ed *editor, b *block, r ui.Rect, top float64) {
	ct := ed.theme
	switch b.kind {
	case blockSpacer:
		if b.from == 0 {
			return
		}
		// A filler: hatched at -45°, every 8 DIPs from its bottom-left
		// corner, as Pierre's. The corner is in float64: r's float32 is
		// a DIP off, or more, millions of DIPs down a file, which would
		// shake the stripes as the view scrolls.
		text := ui.Rect{X: r.X + ed.gutterW, Y: r.Y, W: r.W - ed.gutterW, H: r.H}
		corner := [2]float64{float64(text.X), float64(ed.r.Y) + top + float64(b.height) - ed.scrollY}
		c := ct.Text.Alpha(0.07)
		p.Clip(text, 0, func() {
			fillerStripes(p.Visible(), corner, func(from, to [2]float32) {
				p.StrokePolyline([][2]float32{from, to}, 1, c)
			})
		})
	case blockAnnotation:
		// With connectors, what is under a changed line takes its tint, so
		// that the change reads as one block with the band beside it.
		if s.d.unaligned() && s.hunkOf(b.line) >= 0 {
			if st := s.lineStyle(b.line); st.bg.A != 0 {
				p.Fill(ui.Rect{X: r.X + ed.gutterW, Y: r.Y, W: r.W - ed.gutterW, H: r.H}, st.bg, 0)
				if st.gutter.A != 0 {
					ed.fillGutter(p, ui.Rect{X: r.X, Y: r.Y, W: ed.gutterW, H: r.H}, st.gutter)
				}
			}
		}
	case blockDeleted:
		s.paintDeleted(p, ed, b, r, top)
	}
}

// fillerStripes calls fn with the stripes of a filler whose bottom-left
// corner is at corner, from a at v's bottom to b at its top, v being what
// shows of it: lines at -45°, up to the right, every 8 DIPs along its
// bottom from the corner. They are those that cross v alone, and their
// pieces from v's bottom to its top, all of a size so that they share a
// mask without a GPU: a filler across a whole file added is millions of
// DIPs high. Stroke each alone: on a GPU, a translucent line of one
// segment takes no mask. That one would be as wide and as high as v is
// high, rasterized again as its height changes, and drawn that large for
// each stripe.
func fillerStripes(v ui.Rect, corner [2]float64, fn func(a, b [2]float32)) {
	if v.W <= 0 || v.H <= 0 {
		return
	}
	// A stripe is where x+y is the corner's, give or take 8s: s, crossing
	// v when s-y1 < x1 and s-y0 > x0.
	x0, y0 := float64(v.X), float64(v.Y)
	x1, y1 := x0+float64(v.W), y0+float64(v.H)
	phase := corner[0] + corner[1]
	lo, hi := x0+y0, x1+y1
	for s := phase + 8*(math.Floor((lo-phase)/8)+1); s < hi; s += 8 {
		fn([2]float32{float32(s - y1), float32(y1)}, [2]float32{float32(s - y0), float32(y0)})
	}
}

// paintDeleted paints the lines a unified view shows deleted: the old
// text's, tinted, with their numbers and marks in the gutter.
func (s *diffSide) paintDeleted(p *ui.Painter, ed *editor, b *block, r ui.Rect, top float64) {
	d := s.d
	ov := &d.oldView
	ov.setTheme(ed.theme)
	ov.bracketColors = d.BracketColors
	dc := s.colors(ed)
	lh := ed.view.lineHeight
	ox := r.X + ed.textX - ed.scrollX
	text := ui.Rect{X: r.X + ed.gutterW, Y: r.Y, W: r.W - ed.gutterW, H: r.H}
	var cc runColors
	var rects []ui.Rect
	words := d.model.wordsOf(b.hunk, d.Inline)
	// The lines in the clip, from the first whose rows or annotations
	// reach into it, by the tops prepare kept: a run as long as a file
	// deleted is not laid out from its first line.
	type placed struct {
		line int
		y, h float32
		l    *lineLayout
	}
	var lines []placed
	tops := d.deletedTops[b.hunk]
	vis := p.Visible()
	y0, y1 := float64(vis.Y-r.Y), float64(vis.Y+vis.H-r.Y)
	first := b.from + max(0, sort.Search(len(tops), func(i int) bool { return tops[i] > y0 })-1)
	last := first
	for last < b.to && tops[last-b.from] <= y1 {
		last++
	}
	ready := ov.advanceSyntax(last, 4*time.Millisecond)
	ov.approx = false
	for line := first; line < last; line++ {
		l := ov.line(line)
		y := r.Y + float32(tops[line-b.from])
		h := float32(len(l.rows)) * lh
		if y+h >= vis.Y {
			lines = append(lines, placed{line, y, h, l})
		}
	}
	for _, pl := range lines {
		look := lineLook{number: dc.deleted, bar: dc.deleted, stripes: true}
		if !d.NoBackground {
			look.bg, look.gutter = dc.deletedLine, dc.deletedGutter
		}
		if d.flagged(DiffOld, pl.line) {
			look = s.flaggedLook(ed, look)
		}
		look = s.selectedLook(ed, DiffOld, pl.line, look)
		if look.bg.A != 0 {
			p.Fill(ui.Rect{X: text.X, Y: pl.y, W: text.W, H: pl.h}, look.bg, 0)
		}
		if look.gutter.A != 0 {
			ed.fillGutter(p, ui.Rect{X: r.X, Y: pl.y, W: ed.gutterW, H: pl.h}, look.gutter)
		}
		if !d.NoLineNumbers {
			n := pl.line + 1
			if pt := d.partial; pt != nil {
				n = pt.fileLine(true, pl.line) + 1
			}
			num := strconv.Itoa(n)
			lay := ed.view.shaped.get(num, ed.view.style)
			nr := rowLayout{pieces: []rowPiece{{to: len(num), l: lay, ascii: true, width: lay.Width}}, to: len(num)}
			var nc runColors
			col := look.number
			ed.view.paintRow(p, &lineLayout{disp: num}, &nr, r.X+ed.gutterW-4-ed.view.charWidth*0.5-lay.Width, pl.y, -1e9, 2e9, &nc, func(int, style.Color) style.Color { return col })
		}
		// The old side's marks are the rest of the new side's (sideMarks).
		ed.paintLineMarks(p, ed.o.outerMarks, pl.line, r.X+ed.markLeft(), pl.y)
		if d.Indicators == DiffBars {
			ed.paintBar(p, ui.Rect{X: r.X, Y: pl.y, W: 4, H: pl.h}, float64(pl.y-r.Y)+top, look)
		}
	}
	p.Clip(text, 0, func() {
		for _, pl := range lines {
			l := pl.l
			ov.colorsOf(l, &cc)
			if d.Indicators == DiffClassic {
				sign, col := "-", dc.deleted
				if d.flagged(DiffOld, pl.line) {
					sign, col = "!", ed.theme.Warning
				}
				s.paintSign(p, ed, sign, r.X+ed.textX-ed.view.charWidth*1.5, pl.y, col)
			}
			for ri := range l.rows {
				row := &l.rows[ri]
				ry := pl.y + float32(ri)*lh
				// Only the rows in view: a long line wraps into
				// thousands, each shaped and painted otherwise.
				if ry > p.Visible().Y+p.Visible().H || ry+lh < p.Visible().Y {
					continue
				}
				if d.Inline != DiffInlineNone {
					for _, w := range words.oldWords[pl.line] {
						da, db := l.dispSpan(w.start, w.end)
						rects = mergeRects(ov.rangeRects(l, row, da, db, rects[:0]))
						for _, rc := range rects {
							p.Fill(ui.Rect{X: ox + rc.X, Y: ry, W: rc.W, H: lh}, dc.deletedWord, 3)
						}
					}
				}
				ov.paintRow(p, l, row, ox, ry, -1e9, 2e9, &cc, nil)
				ov.paintInvisibles(p, l, row, ox, ry, -1e9, 2e9, ed.theme.Warning)
			}
		}
	})
	// Frames go on while the highlighter works, or the lines show its
	// guesses, as the editor's own lines do.
	if !ready || ov.approx {
		// The highlighter has more to do: the row paints again in the
		// next frame, with what it finds.
		ed.repaintLines = append(ed.repaintLines, ed.paintingLine)
		ed.nextFrame()
	}
}

// paintSign paints a classic + or - before a line.
func (s *diffSide) paintSign(p *ui.Painter, ed *editor, sign string, x, y float32, c style.Color) {
	v := &ed.view
	lay := v.shaped.get(sign, v.style)
	row := rowLayout{pieces: []rowPiece{{to: 1, l: lay, ascii: true, width: lay.Width}}, to: 1}
	var cc runColors
	v.paintRow(p, &lineLayout{disp: sign}, &row, x, y, -1e9, 2e9, &cc, func(int, style.Color) style.Color { return c })
}

// blockInput takes presses on the numbers of lines, which select them,
// and on the deleted lines of a unified view. Separators and buttons are
// elements of their own (buildSeparators, buildBlocks).
func (s *diffSide) blockInput(ed *editor, b *block, ev InputEvent, r ui.Rect) bool {
	d := s.d
	side := DiffNew
	if s.old {
		side = DiffOld
	}
	if b != nil {
		switch b.kind {
		case blockDeleted:
			// Lines of the old text: their numbers select them.
			if ev.X < ed.gutterW && d.LineSelection && ev.Kind == InputPointerDown {
				s.pressLine(ed, DiffOld, d.deletedLineAt(b, float64(ev.Y-r.Y)), ev.Mods)
				return true
			}
			return true
		}
		return false
	}
	// A press on the gutter of a line, in r.
	if ev.Kind != InputPointerDown {
		return false
	}
	_, cy := ed.toContent(ev.X, ev.Y)
	line := ed.view.heights.lineAt(cy)
	if d.LineSelection && !s.empty() {
		s.pressLine(ed, side, line, ev.Mods)
		return true
	}
	return false
}

// selectsLineAt reports whether a press on the gutter of ed at height y
// selects a line (pressLine): on the rows of a line of the side, or of the
// deleted lines of a unified view, rather than on what lies between them.
func (s *diffSide) selectsLineAt(ed *editor, y float32) bool {
	if !s.d.LineSelection {
		return false
	}
	_, cy := ed.toContent(0, y)
	h := &ed.view.heights
	if g := h.geometry(h.lineAt(cy)); cy >= g.rows && cy < g.below {
		return !s.empty()
	}
	b, _, ok := ed.blockAt(cy)
	return ok && b.kind == blockDeleted
}

// pressLine selects the line whose number is pressed, or extends the
// selection to it with Shift, and has the drag that follows select the
// lines it goes over (dragLine).
func (s *diffSide) pressLine(ed *editor, side DiffSide, line int, mods ui.Modifiers) {
	d := s.d
	d.selectLine(side, line, mods&ui.Shift != 0)
	if d.hasSel {
		ed.startDrag(func(_ float32, cy float64) { s.dragLine(ed, cy) })
	}
}

// dragLine extends the lines selected to the line at height y of the
// content: a deleted line of a unified view, or a line of the side's
// text. Blocks that hold no line, as annotations, leave them be.
func (s *diffSide) dragLine(ed *editor, y float64) {
	d := s.d
	if b, r, ok := ed.blockAt(y); ok {
		if b.kind == blockDeleted {
			d.dragLine(DiffOld, d.deletedLineAt(b, y-ed.scrollY-float64(r.Y)))
		}
		return
	}
	if s.empty() {
		return
	}
	side := DiffNew
	if s.old {
		side = DiffOld
	}
	d.dragLine(side, ed.view.heights.lineAt(y))
}

// deletedLineAt returns the deleted line of a unified view at height cy
// of the content, and where its top shows in the editor, when cy is on
// that line's rows rather than an annotation under it.
func (s *diffSide) deletedLineAt(ed *editor, cy float64) (int, float32, bool) {
	b, r, ok := ed.blockAt(cy)
	if !ok || b.kind != blockDeleted {
		return 0, 0, false
	}
	d := s.d
	y := cy - (float64(r.Y) + ed.scrollY)
	line := d.deletedLineAt(b, y)
	top := d.deletedTops[b.hunk][line-b.from]
	if y < top || y >= top+float64(len(d.oldView.line(line).rows))*float64(ed.view.lineHeight) {
		return 0, 0, false
	}
	return line, r.Y + float32(top), true
}
