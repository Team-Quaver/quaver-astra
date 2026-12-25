package editor

import (
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// minimapRowStep is the height of a row, and minimapContentRows how
	// many rows tall a minimap sized by its content is at most.
	minimapRowStep     = 3
	minimapContentRows = 150
	minimapPadX        = 5
	minimapPadY        = 4
	minimapWidth       = 86
)

// minimap is a mounted Minimap.
type minimap struct {
	c    *ui.Context
	st   *State
	el   ui.Element
	rows []*minimapRow
	// first is the editor's row the top row shows: a text of more rows
	// than the minimap has scrolls in it as the editor scrolls.
	first int
	// seen is where the editor was as the minimap placed last.
	seen minimapSeen
}

// minimapRow is a row of a minimap: a row of the editor, so a wrapped
// line has several and a folded one none, and what it paints.
type minimapRow struct {
	el ui.Element
	// line is its text's, past the last for the blank the view scrolls
	// into below it, and wrap which of the line's rows it is.
	line, wrap int
	runs       []minimapRun
	theme      *Theme
	tab        int
	lit        bool
}

// minimapSeen is what of the editor's scrolling a minimap lights.
type minimapSeen struct {
	scroll, total float64
	viewH         float32
	version       uint64
	theme         *Theme
}

// Minimap shows st's buffer small beside its editor, a syntax-colored row
// for each row of the editor, wrapped as there, with those in view lit. A
// text taller than it scrolls in it in step with the editor. Clicking a row
// brings it to the top of the view, and dragging scrolls the editor of st.
// Give it a width and a height; its content follows the editor's theme.
func Minimap(st *State) ui.Element {
	if st == nil {
		return ui.Column()
	}
	c := ui.Current()
	if st.Buffer == nil {
		st.Buffer = NewBuffer("")
	}
	ed := &st.ed
	if ed.c == nil {
		// No editor is mounted yet: the minimap measures as one would.
		ed.view.sys = c.TextSystem()
		ed.uiTheme = ui.Untrack(c.Theme)
		ed.texts = l10n.In(c.Locale())
	}
	st.ensure()
	m := &minimap{c: c, st: st}
	// Assistive technology reads the editor, not its picture, as VS Code
	// hides its minimap (aria-hidden).
	m.el = ui.Box().Role(ui.RoleNone)
	// A press leaves the keyboard where it is, as in the editor; a finger
	// drags it down and up, not what drags that way around it.
	m.el.KeepFocus().OnScroll(m.wheel).DragAxis(style.Vertical).OnPointer(m.pointer).
		OnClick(m.clickBetween)
	m.el.Placer(m)
	ed.minimaps = append(ed.minimaps, m)
	ui.OnCleanup(func() {
		ed.minimaps = slices.DeleteFunc(ed.minimaps, func(o *minimap) bool { return o == m })
		m.rows, m.el = nil, ui.Element{}
	})
	return m.el
}

func (m *minimap) lineCount() int {
	if m.st.Buffer == nil {
		return 0
	}
	return m.st.Buffer.LineCount()
}

// ContentSize is the minimap's own size: a row for each line, up to
// minimapContentRows of them.
func (m *minimap) ContentSize() (float32, float32) {
	return minimapWidth, float32(min(minimapContentRows, m.lineCount())*minimapRowStep + 2*minimapPadY)
}

// Place gives the editor's rows that fit a row each, and has those whose
// look changed paint again.
func (m *minimap) Place(w, h float32) {
	st, ed := m.st, &m.st.ed
	if ed.view.buf != st.Buffer {
		return
	}
	ed.sync()
	ed.view.semantic.set(st.SemanticTokens)
	buffer := st.Buffer
	lineCount := buffer.LineCount()
	fit := max(0, int((h-2*minimapPadY)/minimapRowStep))
	all := minimapAllRows(ed)
	rows := min(fit, all)
	for len(m.rows) > rows {
		m.rows[len(m.rows)-1].el.Remove()
		m.rows = m.rows[:len(m.rows)-1]
	}
	for len(m.rows) < rows {
		m.addRow()
	}
	if rows == 0 {
		return
	}
	m.first = minimapFirst(ed, rows, all)
	heights := &ed.view.heights
	total, lh := heights.total(), float64(max(ed.view.lineHeight, 1))
	through := heights.lineAt(float64(m.first+rows) * lh)
	if !ed.view.advanceSyntax(min(through+1, lineCount), 250*time.Microsecond) {
		el := m.el
		m.c.Post(func() { el.Relayout() })
	}
	text := minimapText{m: m, highlighter: ed.view.followHighlighter(), line: -1}
	litFirst, litLast := minimapBand(ed, m.first, rows)
	inner := max(0, w-2*minimapPadX)
	tab := ed.tabSize()
	for i, r := range m.rows {
		// The middle of the editor's row the minimap's stands for.
		y := (float64(m.first+i) + 0.5) * lh
		line, wrap, shown := lineCount+int((y-total)/lh), 0, false
		if y < total {
			line = heights.lineAt(y)
			// Not the blocks an app puts between the lines.
			g := heights.geometry(line)
			if shown = y >= g.rows && y < g.below; shown {
				wrap = int((y - g.rows) / float64(heights.rowHeight(line)))
			}
		}
		var runs []minimapRun
		if shown {
			runs = text.runs(line, wrap)
		}
		lit := i >= litFirst && i <= litLast
		r.line, r.wrap = line, wrap
		if r.lit != lit || r.theme != ed.theme || r.tab != tab || !slices.Equal(r.runs, runs) {
			r.lit, r.theme, r.tab, r.runs = lit, ed.theme, tab, runs
			r.el.Repaint()
		}
		r.el.Place(minimapPadX, float32(minimapPadY+i*minimapRowStep), inner, minimapRowStep)
	}
	m.seen = m.sees()
}

// minimapText reads the lines of a minimap's rows, each once: the rows of
// a wrapped line share it, however long it is.
type minimapText struct {
	m           *minimap
	highlighter Highlighter
	line        int
	text        string
	tokens      []Token // of the whole line, when it is short enough
}

// minimapTokenized is the longest line tokenized whole. The rows of a
// longer one, as of minified JSON, are each tokenized by itself.
const minimapTokenized = 20_000

// runs returns what row wrap of line shows. A wrapped line is cut into
// its rows evenly, near enough to where the editor breaks it at this
// size, without laying it out.
func (t *minimapText) runs(line, wrap int) []minimapRun {
	ed := &t.m.st.ed
	if t.line != line {
		t.line, t.text, t.tokens = line, t.m.st.Buffer.Line(line), t.tokens[:0]
		if t.highlighter != nil && len(t.text) <= minimapTokenized {
			t.tokens, _ = t.highlighter.Tokens(line, t.text, t.tokens)
		}
	}
	n := max(1, ed.view.heights.wraps.rows(line))
	cut := func(i int) int {
		at := int(int64(len(t.text)) * int64(min(i, n)) / int64(n))
		for at < len(t.text) && !utf8.RuneStart(t.text[at]) {
			at++
		}
		return at
	}
	from := cut(wrap)
	s := minimapShown(t.text[from:cut(wrap+1)])
	var tokens []Token
	switch {
	case t.highlighter == nil:
	case len(t.text) > minimapTokenized:
		tokens, _ = t.highlighter.Tokens(line, s, nil)
	default:
		for _, token := range t.tokens {
			if token.End <= from {
				continue
			}
			tokens = append(tokens, Token{End: min(token.End-from, len(s)), Kind: token.Kind})
			if token.End-from >= len(s) {
				break
			}
		}
	}
	start := t.m.st.Buffer.Offset(Pos{Line: line}) + from
	return minimapRuns(s, tokens, ed.view.semantic.between(start, start+len(s)), start)
}

func (m *minimap) sees() minimapSeen {
	ed := &m.st.ed
	return minimapSeen{ed.scrollY, ed.view.heights.total(), ed.viewH, ed.view.version, ed.theme}
}

// followMinimaps places the minimaps again when what they light moved as
// the editor placed itself.
func (ed *editor) followMinimaps() {
	for _, m := range ed.minimaps {
		if m.seen != m.sees() {
			m.el.Relayout()
		}
	}
}

func (m *minimap) addRow() {
	r := &minimapRow{line: -1}
	m.el.Children(func() {
		r.el = ui.Box().Role(ui.RoleNone)
	})
	r.el.KeepFocus().DragAxis(style.Vertical).
		OnPointer(m.pointer).
		OnClick(func() {
			if !m.st.minimapDrag.moved {
				m.goTo(m.first + slices.Index(m.rows, r))
			}
		}).
		Draw(func(p *ui.Painter, rect ui.Rect) { m.paintRow(p, rect, r) })
	m.rows = append(m.rows, r)
}

func (m *minimap) paintRow(p *ui.Painter, rect ui.Rect, r *minimapRow) {
	if r.theme == nil {
		return
	}
	if r.lit {
		p.Fill(rect, r.theme.Selection.Alpha(0.35), 0)
	}
	sys := orShared(m.st.ed.view.sys)
	face := text.Style{Family: "monospace", Size: 2}
	x := rect.X
	// A tab is its columns of spaces, not the text system's tab stop.
	tab := strings.Repeat(" ", r.tab)
	p.Clip(rect, 0, func() {
		for _, run := range r.runs {
			if x >= rect.X+rect.W {
				break
			}
			// What is past the minimap's width is not worth shaping.
			s := strings.ReplaceAll(run.text[:min(len(run.text), 200)], "\t", tab)
			l := sys.Layout(text.Params{Text: s, Style: face, NoWrap: true, KeepSpaces: true})
			p.Text(l, x, rect.Y, r.theme.TokenColor(run.kind))
			x += l.Width
		}
	})
}

// clickBetween takes a click the rows do not, to the line its place
// stands for: those below the last row take the view to the end of the
// text, as VS Code's minimap.
func (m *minimap) clickBetween() {
	st := m.st
	rows := len(m.rows)
	if st.minimapDrag.moved || rows == 0 {
		return
	}
	row := int((st.minimapDrag.downY - m.el.Bounds().Y - minimapPadY) / minimapRowStep)
	if row >= 0 {
		m.goTo(m.first + row)
	}
}

// goTo takes the view to the editor's row, or for one past the text's end
// there.
func (m *minimap) goTo(row int) {
	ed := &m.st.ed
	y := float64(row) * float64(ed.view.lineHeight)
	if y >= ed.view.heights.total() {
		m.goToEnd()
		return
	}
	m.st.SetScrollY(y)
	m.el.Relayout()
}

// goToEnd takes the view to the end of the text, its last line at the
// bottom of what it shows.
func (m *minimap) goToEnd() {
	ed := &m.st.ed
	m.st.SetScrollY(max(0, ed.view.heights.total()-float64(ed.viewH)))
	m.el.Relayout()
}

func (m *minimap) pointer(ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button == 0 {
			m.st.minimapPress(ev.Window.Y)
		}
	case ui.PointerMove:
		if m.st.minimapMove(ev.Window.Y, len(m.rows)) {
			m.el.Relayout()
		}
	case ui.PointerRelease, ui.PointerCancel:
		if m.st.minimapRelease() {
			m.el.Relayout()
		}
	}
}

func (m *minimap) wheel(ev ui.ScrollEvent) bool {
	_, dy := ev.Distance()
	m.st.SetScrollY(m.st.ScrollY() + float64(dy))
	m.el.Relayout()
	return true
}

// minimapDragState is a press held on a minimap.
type minimapDragState struct {
	active, moved bool
	downY         float32
	downScroll    float64
}

func (st *State) minimapPress(y float32) {
	st.minimapDrag = minimapDragState{active: true, downY: y, downScroll: st.ed.scrollY}
}

// minimapMove scrolls as a press on a minimap of rows rows moves to y,
// and reports whether it did. The view follows the drag so that what the
// minimap lights goes where the finger goes, rather than a minimal reveal,
// which does not move for a line the view already shows.
func (st *State) minimapMove(y float32, rows int) bool {
	drag := &st.minimapDrag
	if !drag.active || rows <= 0 {
		return false
	}
	delta := y - drag.downY
	if !drag.moved && math.Abs(float64(delta)) < 2 {
		return false
	}
	drag.moved = true
	ed := &st.ed
	// A text the minimap holds whole is at its scale. A longer one
	// scrolls under the lit block, which crosses what is left of the
	// rows as the editor goes from its top to its end.
	lh := float64(max(ed.view.lineHeight, 1))
	scale := lh / minimapRowStep
	if all := minimapAllRows(ed); all > rows {
		lit := float64(ed.viewH) / lh * minimapRowStep
		scale = ed.scrollMax() / max(float64(rows*minimapRowStep)-lit, minimapRowStep)
	}
	st.SetScrollY(drag.downScroll + float64(delta)*scale)
	return true
}

func (st *State) minimapRelease() bool {
	active := st.minimapDrag.active
	st.minimapDrag.active = false
	return active
}

// minimapAllRows is how many rows the whole of a minimap is: the editor's,
// and those of the blank the view can scroll to below them.
func minimapAllRows(ed *editor) int {
	height := ed.view.heights.total()
	if end := ed.scrollMax(); end > 0 {
		height = max(height, end+float64(ed.viewH))
	}
	return int(math.Ceil(height/float64(max(ed.view.lineHeight, 1)) - 0.001))
}

// minimapFirst returns the editor's row the top row of a minimap of rows
// rows shows, out of all: as far down a text longer than it as the editor
// is scrolled.
func minimapFirst(ed *editor, rows, all int) int {
	end := ed.scrollMax()
	if all <= rows || end <= 0 {
		return 0
	}
	at := min(max(ed.scrollY/end, 0), 1)
	return int(math.Round(at * float64(all-rows)))
}

// minimapBand returns the rows of a minimap of rows rows from row first
// that the editor's view touches.
func minimapBand(ed *editor, first, rows int) (firstRow, lastRow int) {
	lh := float64(max(ed.view.lineHeight, 1))
	top := int(ed.scrollY/lh + 0.001)
	bottom := int(math.Ceil((ed.scrollY+float64(ed.viewH))/lh-0.001)) - 1
	firstRow = min(rows-1, max(0, top-first))
	lastRow = min(rows-1, max(0, bottom-first))
	return firstRow, lastRow
}

// minimapRun is one part of a Minimap line with the editor's token kind.
// Text keeps spaces and tabs so indentation and the separation between
// tokens remain.
type minimapRun struct {
	text string
	kind TokenKind
}

// minimapShown is the part of a line a minimap has room for. A row is a few
// dozen DIPs of tiny text, and going through all of a long line, as of
// minified JSON, every time would show none of it.
func minimapShown(line string) string {
	const limit = 240
	if len(line) <= limit {
		return line
	}
	end := limit
	for end > 0 && !utf8.RuneStart(line[end]) {
		end--
	}
	return line[:end]
}

func minimapRuns(line string, tokens []Token, semantic []SemanticToken, lineStart int) []minimapRun {
	boundaries := []int{0, len(line)}
	for _, token := range tokens {
		if token.End > 0 && token.End < len(line) {
			boundaries = append(boundaries, token.End)
		}
	}
	var over []int
	for i, token := range semantic {
		start := max(0, token.Start-lineStart)
		end := min(len(line), token.End-lineStart)
		if start >= end {
			continue
		}
		boundaries = append(boundaries, start, end)
		over = append(over, i)
	}
	slices.Sort(boundaries)
	boundaries = slices.Compact(boundaries)
	runs := make([]minimapRun, 0, len(boundaries))
	for i := 0; i+1 < len(boundaries); i++ {
		start, end := boundaries[i], boundaries[i+1]
		kind := TokenText
		for _, token := range tokens {
			if start < token.End {
				kind = token.Kind
				break
			}
		}
		for _, j := range over {
			if t := semantic[j]; start >= t.Start-lineStart && end <= t.End-lineStart {
				kind = t.Kind
			}
		}
		if len(runs) > 0 && runs[len(runs)-1].kind == kind {
			runs[len(runs)-1].text += line[start:end]
			continue
		}
		runs = append(runs, minimapRun{text: line[start:end], kind: kind})
	}
	return runs
}
