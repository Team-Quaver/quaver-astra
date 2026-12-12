package ui

import "unicode/utf8"

// TextLines is where a text area laid out the lines of its text, and how
// far it scrolled them, as TrackLines tells it: for an app that paints
// beside them, line numbers by the first row of each line where the text
// wraps, or marks on runs of a line. The lines are the text's, between
// newlines; a line the area wraps takes several rows.
//
// The area lays out only the lines in view, and those around them: the
// heights of the others are estimated until it shows them, as the scroll
// bar's are.
type TextLines struct {
	// Origin is where the area's first line starts in the area's box,
	// inside its border and padding, before the text scrolls.
	Origin Point
	// ScrollX and ScrollY are how far the area scrolled its text: line i
	// shows at Origin.Y + Top(i) - ScrollY in the area's box.
	ScrollX, ScrollY float32

	ed *textEdit
	// geo is the area's count of changes of its lines' places, which
	// tells a TextLines from the one before it.
	geo uint64
}

// TrackLines returns where the text area lays out the lines of its text
// and how far it scrolled them, as they were in the window's last frame:
// it changes after a frame that moved them, as the text, the width or
// the scroll change. A gutter of line numbers beside the area:
//
//	lines := area.TrackLines()
//	gutter := ui.Box().Style(s.Width(40), s.Overflow(s.Clip))
//	gutter.Draw(func(p *ui.Painter, r ui.Rect) {
//		l := lines.Get()
//		for i := l.At(l.ScrollY); i < l.Count(); i++ {
//			y := r.Y + l.Origin.Y + l.Top(i) - l.ScrollY
//			if y > r.Y+r.H {
//				break
//			}
//			p.Text(p.ShapeText(strconv.Itoa(i+1), numbers, 0), r.X+4, y, s.Palette.TextMuted)
//		}
//	})
//	ui.Effect(func() { lines.Get(); gutter.Repaint() })
func (t *TextAreaElement) TrackLines() Reader[TextLines] {
	ed := t.ed
	if ed.tracked != nil {
		return ed.tracked
	}
	if !ed.alive() {
		return NewSignal(TextLines{})
	}
	e := ed.e
	ed.tracked = NewSignal(ed.textLines())
	v, _ := e.lineTracks.(*lineTracks)
	if v == nil {
		v = &lineTracks{}
		e.lineTracks = v
		e.afterFrame(func() { e.checkLines(v) })
	}
	v.list = append(v.list, ed)
	return ed.tracked
}

// lineTracks are the window's text areas telling where their lines are
// (TrackLines).
type lineTracks struct {
	list []*textEdit
}

// textLines returns where the area's lines are now.
func (ed *textEdit) textLines() TextLines {
	l, t, _, _ := ed.e.style(ed.id).edges()
	return TextLines{Origin: Point{l, t}, ScrollX: ed.scrollX, ScrollY: ed.scrollY, ed: ed, geo: ed.geo}
}

// checkLines tells the text areas tracking their lines where they are,
// after a frame that moved them.
func (e *engine) checkLines(v *lineTracks) {
	n, live := len(v.list), 0
	for i := range n {
		ed := v.list[i]
		if e.n(ed.id).flags&flagRemoved != 0 || e.x(ed.id).widget != ed {
			continue
		}
		v.list[live] = ed
		live++
		if l := ed.textLines(); l != ed.tracked.Peek() {
			e.handle(func() { ed.tracked.Set(l) })
		}
	}
	v.list = compact(v.list, n, live)
}

// unlaidLine is how far apart the lines of no text area are.
const unlaidLine = 18

// Count returns how many lines the text has.
func (l TextLines) Count() int {
	if l.ed == nil {
		return 0
	}
	return len(l.ed.paras)
}

// Top returns the top of line i, from the top of the first line, before
// the area scrolls: Top(Count()) is the height of the text.
func (l TextLines) Top(i int) float32 {
	if l.ed == nil {
		return float32(i) * unlaidLine // a line apart
	}
	return l.ed.paraTop(max(0, min(i, len(l.ed.paras))))
}

// Height returns the height of the text: the top of the line after the
// last.
func (l TextLines) Height() float32 { return l.Top(l.Count()) }

// At returns the line at y, as Top measures it: the first for y above
// it, the last for y past the end.
func (l TextLines) At(y float32) int {
	if l.ed == nil {
		return max(0, min(int(y/unlaidLine), l.Count()-1))
	}
	return l.ed.paraAt(max(y, 0))
}

// Rows returns where the rows of line i start, in runes from the start of
// the line: [0] for a line on one row. It lays the line out if the area
// has not, which measures its height.
func (l TextLines) Rows(i int) []int { return l.AppendRows(nil, i) }

// AppendRows appends where the rows of line i start to dst, as Rows.
func (l TextLines) AppendRows(dst []int, i int) []int {
	ed := l.ed
	if ed == nil || i < 0 || i >= len(ed.paras) || ed.width < 0 {
		return append(dst, 0)
	}
	lay := ed.layoutOf(i)
	if len(lay.Lines) == 0 {
		return append(dst, 0)
	}
	// The composition of an input method, n runes at k, is the
	// layout's, not the text's.
	k, n := 0, 0
	if ed.composing != "" && i == ed.paraOf(ed.caret) {
		k, n = ed.caret-ed.start(i), utf8.RuneCountInString(ed.composing)
	}
	for _, line := range lay.Lines {
		at := line.Start
		if n > 0 && at > k {
			at = max(k, at-n)
		}
		dst = append(dst, at)
	}
	return dst
}
