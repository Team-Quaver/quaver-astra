package ui

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/internal/text"
)

// textEdit is the editing of a TextInput or a TextArea, of a string or of
// a TextBuffer: their text, in a rope, laid out a paragraph at a time, the
// caret and the selection, what an input method composes, the history of
// edits, and how keys, the pointer, the menus and input methods change
// them. A TextInput is one paragraph that never wraps and scrolls
// sideways; a TextArea wraps its paragraphs at its width and scrolls up
// and down.
//
// A paragraph keeps its layout until an edit changes its text, or a new
// width or font its lines: a key typed shapes the paragraph it is typed in
// alone. A text area lays out the paragraphs in view and the caret's, as a
// List does its rows: the heights of the others are estimated (rowHeights)
// until they show, and the view keeps its place by the paragraph at its
// top (top, topOff) as the heights above it are measured. Paragraphs far
// from the view give their layouts up (maxLaid), keeping their heights.
type textEdit struct {
	e   *engine
	id  nodeID
	gen uint32
	// value is the app's text, or buf its buffer: one of them.
	value *Signal[string]
	buf   *TextBuffer
	multi bool
	// baseline is the first baseline of a TextInput as a layout last read
	// it (firstBaseline), and baselineRead says one did: where its text
	// moves it, as a fallback font's taller ascent does, the input lays out
	// again, and what lines up with it follows.
	baseline     float32
	baselineRead bool
	// lines bound a text area's height in lines, from lines[0] up to
	// lines[1], unless lines[1] is 0 (TextAreaElement.Lines).
	lines [2]int
	// traits are what an on-screen keyboard shows for it (keyboard.go).
	traits platform.TextTraits

	// doc is the text. text is the value as the editor last wrote or read
	// it, and bver the buffer's version doc is of.
	doc  rope.Text
	text string
	bver uint64

	// paras are the paragraphs, a line each (one for a TextInput), laid
	// out in style ts at width (inf for none); hs their heights, measured
	// or estimated, from lineH, the height of an empty line; laid counts
	// those with a layout.
	paras []editPara
	hs    rowHeights
	ts    text.Style
	width float32
	lineH float32
	// textGen is the text system's generation they are laid out in.
	textGen uint64
	laid    int
	// align is where the style's TextAlign puts the lines, and rtl says
	// the input is laid out right to left, where Start is its right.
	align text.Align
	rtl   bool

	// caret and anchor are the ends of the selection, in runes.
	caret, anchor int
	// goalX is the x the caret keeps as Up and Down move it, while goal.
	goalX float32
	goal  bool
	// composing is the text an input method composes at the caret, with
	// its caret composeAt runes in, and composeSel what it selected of it,
	// in UTF-16 units.
	composing  string
	composeAt  int
	composeSel TextInputRange
	// composeSig tells those reading Composing that composing started
	// or ended.
	composeSig changeSig
	// imeBase is the start of the paragraph input methods last read.
	imeBase int

	// scrollX and scrollY are how far the text is scrolled; viewW and
	// viewH the size of the box it shows in, as last painted. A text
	// area's scrollY is kept as the paragraph at the top of the view and
	// how far into it the view starts. reveal scrolls the caret into view
	// as the input paints next.
	scrollX, scrollY float32
	// padT and padB are the padding over and under the view that the
	// text shows in, inside the border.
	padT, padB float32
	// noWrap keeps a text area's paragraphs on a line each, which
	// scrolls sideways (s.NoWrap); drag scrolls the text a step a
	// frame while a press drags past its edges, at dragAt in the
	// element.
	noWrap bool
	// breakAll breaks a text area's lines between any graphemes
	// (s.BreakAll).
	breakAll bool
	drag     func()
	dragAt   Point
	// vis is the selection as the arrows left it in text of both
	// directions (textedit_visual.go).
	vis          visualSel
	top          int
	topOff       float32
	viewW, viewH float32
	reveal       bool
	// scrollToX and scrollToY are where ScrollTo scrolls a text area's
	// text, while scrollPending: the next paint goes there, its width
	// and view known then.
	scrollToX, scrollToY float32
	scrollPending        bool

	// unit is what the press selects by (1 runes, 2 words, 3
	// paragraphs with their newlines), and from and to what it selected
	// first, which dragging extends.
	unit     int
	from, to int

	hist        textHistory
	placeholder string
	// lineMeasured is the height of a single line, as measureContent
	// last found it: a change of the value that changes it lays the input
	// out again.
	lineMeasured float32
	submit       func()
	readOnly     bool
	// noInputMethod keeps input methods out (TextInputElement.InputMethod).
	noInputMethod bool
	// maxLen is the most UTF-16 units the user may make the text
	// (MaxLength), none when <= 0; onPaste sees a paste first (OnPaste).
	maxLen  int
	onPaste func(text string) bool
	// keys takes the keys first, for a widget built on the input, as the
	// arrows and Enter of its suggestions.
	keys func(KeyEvent) bool
	// search tells assistive technology that the input is for searching
	// (SearchField).
	search bool
	// ownText says the text is the widget's own, not the value it edits
	// for the app, as a Combobox's filter: its edits run no OnChange.
	ownText bool
	// password shows the text as bullets and keeps it from being copied
	// or read by assistive technology (TextInputElement.Password).
	password bool
	// complete is what the input's suggestions complete, for assistive
	// technology (TextInputElement.AutoComplete).
	complete platform.AccessAutoComplete
	// onTextKey sees the keys before the input (OnTextKey); keySeq counts
	// them, for a TextKey to tell it is still valid.
	onTextKey func(TextKey) bool
	keySeq    uint64
	keying    bool
	// unclaimed says a key no shortcut took is being handled
	// (unclaimedKey).
	unclaimed bool
	// tx says an input method's composition is a step of the history
	// still open, which txStep says its first change made: one that
	// changes nothing makes none. cl is the editor as the platform's
	// client.
	tx, txStep bool
	cl         *clientEditor
	// code makes the input a OneTimeCodeInput's, its text shown a rune
	// a box (onetimecode.go).
	code *codeHooks
	// tracked tells where a text area's lines are (TrackLines), nil
	// until asked; geo counts the changes of their places.
	tracked *Signal[TextLines]
	geo     uint64
	// tr are the TextRanges, nil until given; rangeStyle styles them,
	// set with them, so that apps without ranges link none of it.
	tr         *textRanges
	rangeStyle func(ed *textEdit, start, end int, paint bool) (string, *rangePaint)
}

// editPara is a paragraph of a textEdit's text: its layout, with ok while
// it is of the editor's style and width, and comp the composition it
// shows; its boundaries; its height once measured (0 before).
type editPara struct {
	l    *text.Layout
	b    *text.Boundaries
	comp string
	h    float32
	ok   bool
	// x0 and x1 are how far its lines reach left and right, as last laid
	// out, kept as its layout goes: what a NoWrap text area scrolls over
	// sideways.
	x0, x1 float32
}

// maxLaid is how many paragraphs keep their layouts: those further from
// the view give theirs up as more are laid out, keeping their heights.
const maxLaid = 512

// newTextEdit returns the editor of the element id, editing value or buf.
func newTextEdit(e *engine, id nodeID, value *Signal[string], buf *TextBuffer, multi bool) *textEdit {
	ed := &textEdit{e: e, id: id, gen: e.n(id).gen, value: value, buf: buf, multi: multi, width: -1}
	middlePaste = (*engine).pastePrimary
	if buf != nil {
		snap := buf.Snapshot()
		ed.load(rope.TextOf(snap.root))
		ed.bver = snap.version
	} else {
		ed.text = value.Peek()
		ed.load(rope.New(ed.text))
	}
	ed.caret = ed.n()
	ed.anchor = ed.caret
	x := e.x(id)
	x.widget = ed
	x.scrollOf().onScroll = ed.scrollBy
	e.n(id).flags |= flagTextInput | flagFocusable | flagClickable
	m := x.moreOf()
	m.onKey = ed.key
	m.onPointer, x.fingerPans = ed.pointer, false
	m.draw = ed.draw
	// Tab into a field selects its text, as the platforms' fields do: the
	// keys typed then replace it.
	m.onTabIn = func(bool) { ed.Command("selectAll", true) }
	e.takeCommands()
	e.watchActive()
	if buf != nil {
		sig := buf.signal()
		Effect(func() {
			sig.Get()
			if v := buf.Version(); v != ed.bver {
				// The app changed the buffer: the text is its, and the
				// history of edits goes with the text it was of.
				snap := buf.Snapshot()
				ed.setComposing("")
				ed.load(rope.TextOf(snap.root))
				ed.bver = snap.version
				ed.hist = textHistory{}
				n := ed.n()
				ed.caret, ed.anchor = min(ed.caret, n), min(ed.anchor, n)
				ed.from, ed.to = min(ed.from, n), min(ed.to, n)
				ed.appChanged()
			}
		})
		return ed
	}
	Effect(func() {
		s := value.Get()
		if !e.alive(id, ed.gen) {
			return
		}
		if x := e.x(id); s != "" || x.acc != &emptyAcc {
			x.accOf().value = s
		}
		if s == ed.text {
			return
		}
		// The app set the value. It joins the last edit in the history,
		// which undo takes back with it, as a text the app transforms or a
		// log it appends to; what was undone can no longer be redone.
		ed.setComposing("")
		ed.setText(s)
		ed.hist.dropRedo()
		ed.hist.last = editOther
		n := ed.n()
		ed.caret, ed.anchor = min(ed.caret, n), min(ed.anchor, n)
		// A drag going on goes on in the new text.
		ed.from, ed.to = min(ed.from, n), min(ed.to, n)
		ed.appChanged()
	})
	return ed
}

// load makes doc the text, laid out anew.
func (ed *textEdit) load(doc rope.Text) {
	ed.doc = doc
	clear(ed.paras)
	n := ed.count()
	// A much smaller text lets go of the large one's paragraphs.
	if cap(ed.paras) < n || cap(ed.paras) > 2*n+64 {
		ed.paras = make([]editPara, n)
	} else {
		ed.paras = ed.paras[:n]
	}
	ed.laid = 0
	ed.top, ed.topOff = 0, 0
	ed.reindex()
	ed.geo++
}

// setText makes s the text, from the app: the paragraphs that did not
// change keep their layouts.
func (ed *textEdit) setText(s string) {
	old := ed.text
	ed.text = s
	if ed.buf != nil {
		ed.load(rope.New(s))
		return
	}
	p := 0
	for p < len(old) && p < len(s) && old[p] == s[p] {
		p++
	}
	q := 0
	for q < len(old)-p && q < len(s)-p && old[len(old)-1-q] == s[len(s)-1-q] {
		q++
	}
	// Whole runes.
	for p > 0 && p < len(s) && !utf8.RuneStart(s[p]) {
		p--
	}
	for q > 0 && len(s)-q < len(s) && !utf8.RuneStart(s[len(s)-q]) {
		q--
	}
	ed.replaceBytes(p, len(old)-q, s[p:len(s)-q])
}

// count returns how many paragraphs the text has.
func (ed *textEdit) count() int {
	if !ed.multi {
		return 1
	}
	return ed.doc.LineCount()
}

// n returns how many runes the text has.
func (ed *textEdit) n() int { return rope.Sum(ed.doc.Root()).Runes }

// byteOf returns the byte rune i starts at.
func (ed *textEdit) byteOf(i int) int { return rope.ByteOfRune(ed.doc.Root(), i) }

// runeOfByte returns the rune starting at byte b.
func (ed *textEdit) runeOfByte(b int) int { return rope.Prefix(ed.doc.Root(), b).Runes }

// start returns the first rune of paragraph k.
func (ed *textEdit) start(k int) int {
	if !ed.multi || k <= 0 {
		return 0
	}
	return ed.runeOfByte(ed.doc.LineStart(k))
}

// edges returns the first rune of paragraph k and the rune after its
// last, before its newline.
func (ed *textEdit) edges(k int) (int, int) {
	if !ed.multi {
		return 0, ed.n()
	}
	a := ed.start(k)
	if k+1 < len(ed.paras) {
		return a, ed.start(k+1) - 1
	}
	return a, ed.n()
}

// paraOf returns the paragraph holding rune i.
func (ed *textEdit) paraOf(i int) int {
	if !ed.multi {
		return 0
	}
	return min(ed.doc.LineOf(ed.byteOf(i)), len(ed.paras)-1)
}

// paraText returns the text of paragraph k.
func (ed *textEdit) paraText(k int) string {
	if !ed.multi {
		return ed.doc.String()
	}
	return ed.doc.Line(k)
}

// slice returns the runes from a to b.
func (ed *textEdit) slice(a, b int) string {
	return ed.doc.Slice(ed.byteOf(a), ed.byteOf(b))
}

// runeBefore returns the rune before rune i.
func (ed *textEdit) runeBefore(i int) rune {
	r, _ := ed.doc.RuneBefore(ed.byteOf(i))
	return r
}

// whole returns the text as a string.
func (ed *textEdit) whole() string {
	if ed.buf == nil {
		return ed.text
	}
	return ed.doc.String()
}

// shown is the text as the input shows it: a password's as its bullets.
func (ed *textEdit) shown() string {
	s := ed.whole()
	if ed.password {
		return strings.Repeat("•", utf8.RuneCountInString(s))
	}
	return s
}

// replace puts s in place of the runes from a to b.
func (ed *textEdit) replace(a, b int, s string) {
	ed.replaceBytes(ed.byteOf(a), ed.byteOf(b), s)
}

// replaceBytes puts s in place of the bytes from a to b, laying out anew
// the paragraphs it changes.
func (ed *textEdit) replaceBytes(a, b int, s string) {
	k0, k1 := 0, 0
	if ed.multi {
		k0, k1 = ed.doc.LineOf(a), ed.doc.LineOf(b)
	}
	ed.doc = ed.doc.Replace(a, b, s)
	n := 1
	if ed.multi {
		n += strings.Count(s, "\n")
	}
	ed.splice(k0, k1+1, n)
}

// splice puts n paragraphs not laid out in place of paragraphs from to
// to. Paragraphs replaced one for one keep their heights until they are
// laid out again, so that the view stays where it is.
func (ed *textEdit) splice(from, to, n int) {
	from, to = max(0, min(from, len(ed.paras))), max(0, min(to, len(ed.paras)))
	old := ed.paras[from:to]
	for _, pa := range old {
		if pa.l != nil {
			ed.laid--
		}
	}
	same := to-from == n
	fresh := make([]editPara, n)
	if same {
		for k := range fresh {
			fresh[k].h = old[k].h
		}
	}
	ed.paras = slices.Replace(ed.paras, from, to, fresh...)
	ed.geo++
	if cap(ed.paras) > 2*len(ed.paras)+64 {
		// A text that became much smaller lets go of the large one's.
		ed.paras = slices.Clone(ed.paras)
	}
	if !same {
		ed.reindex()
	}
	switch {
	case ed.top >= to:
		ed.top += n - (to - from)
	case ed.top > from:
		ed.top, ed.topOff = from, 0
	}
	ed.top = max(0, min(ed.top, len(ed.paras)-1))
}

// reindex makes the heights those the paragraphs measured.
func (ed *textEdit) reindex() {
	ed.hs.clear()
	ed.hs.resize(len(ed.paras))
	ed.hs.def = float64(max(ed.lineH, 1))
	for k := range ed.paras {
		if h := ed.paras[k].h; h > 0 {
			ed.hs.set(k, h)
		}
	}
}

// params returns the parameters of a paragraph's layout.
func (ed *textEdit) params(s string) text.Params {
	p := text.Params{Text: s, Style: ed.ts, KeepSpaces: true, RTL: ed.rtl}
	if ed.multi && ed.width < inf {
		// NoWrap aligns the lines in the width, past which they go.
		p.Width, p.Align, p.NoWrap, p.BreakAll = max(ed.width, 1), ed.align, ed.noWrap, ed.breakAll
	} else {
		p.NoWrap = true
	}
	return p
}

// setWidth lays the paragraphs out at width from now on, in the style the
// element's text has: a new one of either lays them out anew, as does a
// new generation of the text system, whose fonts may be others.
func (ed *textEdit) setWidth(width float32) {
	if !ed.multi {
		width = inf
	}
	tst := ed.e.textStyleOf(ed.id)
	ts, rtl := tst.ts, ed.e.rtlAt(ed.id)
	align, noWrap := textAlign(tst.align, rtl), ed.multi && tst.noWrap
	breakAll := ed.multi && ed.e.breakAll(tst.breakAll)
	textGen := ed.e.text.Generation()
	if textGen == ed.textGen && ts == ed.ts && width == ed.width && align == ed.align && rtl == ed.rtl && noWrap == ed.noWrap && breakAll == ed.breakAll {
		return
	}
	ed.textGen = textGen
	ed.ts, ed.width, ed.align, ed.rtl, ed.noWrap, ed.breakAll = ts, width, align, rtl, noWrap, breakAll
	ed.geo++
	_, _, lh := ed.e.text.Metrics(ts)
	ed.lineH = lh
	for k := range ed.paras {
		pa := &ed.paras[k]
		pa.ok, pa.h, pa.x0, pa.x1 = false, 0, 0, 0
	}
	ed.reindex()
}

// relayout lays the paragraphs out at the width they were last laid out
// at, before keys and the pointer find places in them.
func (ed *textEdit) relayout() {
	w := ed.width
	if w < 0 {
		w = inf
	}
	ed.setWidth(w)
}

// layoutOf returns the layout of paragraph k, made if it has none at the
// editor's width and style, with what an input method composes at the
// caret.
func (ed *textEdit) layoutOf(k int) *text.Layout {
	pa := &ed.paras[k]
	comp := ""
	if ed.composing != "" && k == ed.paraOf(ed.caret) {
		comp = ed.composing
	}
	if pa.l != nil && pa.ok && pa.comp == comp {
		return pa.l
	}
	s := ed.paraText(k)
	if comp != "" {
		at := runeOffset(s, ed.caret-ed.start(k))
		s = s[:at] + comp + s[at:]
	}
	if ed.password {
		// A bullet a rune: the caret's places are the text's.
		s = strings.Repeat("•", utf8.RuneCountInString(s))
	}
	p := ed.params(s)
	if ed.rangeStyle != nil {
		// The weights and padding of the TextRanges.
		a, b := ed.edges(k)
		p.Spans, _ = ed.rangeSpans(a, b, false)
	}
	if pa.l != nil && pa.l.Params.Text == s && pa.l.Params.Style == p.Style && pa.l.Params.Spans == p.Spans && p.Spans == "" {
		// The same text in the same font: only its lines break again.
		pa.l = ed.e.text.LayoutFrom(pa.l, p)
	} else {
		if pa.l == nil {
			ed.laid++
		}
		if p.Spans != "" {
			// Its own, as its carets take the ranges' padding.
			pa.l = ed.e.text.Shape(p)
			pa.l.EnablePaddedCarets()
		} else {
			pa.l = ed.e.text.Layout(p)
		}
	}
	ed.e.stats.Shaped++
	ed.geo++
	pa.ok, pa.comp = true, comp
	h := pa.l.Height
	if len(pa.l.Lines) == 0 {
		h = ed.lineH
	}
	pa.h = h
	pa.x0, pa.x1 = 0, 0
	for i, ln := range pa.l.Lines {
		if i == 0 || ln.X < pa.x0 {
			pa.x0 = ln.X
		}
		pa.x1 = max(pa.x1, ln.X+ln.Width)
	}
	ed.hs.set(k, h)
	return pa.l
}

// paraTop returns how far below the top of the text paragraph k starts.
func (ed *textEdit) paraTop(k int) float32 { return float32(ed.hs.top(k, 0)) }

// height returns the height of the text, of the paragraphs measured and
// estimated.
func (ed *textEdit) height() float32 { return ed.paraTop(len(ed.paras)) }

// paraAt returns the paragraph at y in the text.
func (ed *textEdit) paraAt(y float32) int {
	return max(0, min(ed.hs.rowAt(float64(y), 0), len(ed.paras)-1))
}

// forget lets the layouts of paragraphs away from from to to go, once
// more than maxLaid are kept.
func (ed *textEdit) forget(from, to int) {
	if ed.laid <= maxLaid {
		return
	}
	keep := ed.paraOf(ed.caret)
	for k := range ed.paras {
		if k >= from-maxLaid/4 && k <= to+maxLaid/4 || k == keep {
			continue
		}
		if pa := &ed.paras[k]; pa.l != nil {
			pa.l, pa.b, pa.ok = nil, nil, false
			ed.laid--
		}
	}
}

// measureContent sizes the text: a line, or the paragraphs wrapped at
// maxW, as many as it takes to reach maxH or the element's MaxHeight,
// past which it scrolls.
func (ed *textEdit) measureContent(maxW, maxH float32) (float32, float32) {
	if ed.code != nil {
		return ed.code.measure(maxW, maxH)
	}
	tst := ed.e.textStyleOf(ed.id)
	ts := tst.ts
	// A line as tall as a Text's, which an EditableText shows in its
	// place.
	_, _, lh := ed.e.text.Metrics(ts)
	if !ed.multi {
		// Its line, and its value's and its placeholder's, which fall
		// back to fonts whose lines may be taller, as Noto Nastaliq
		// Urdu's beside a Latin font's: they show whole (#2016).
		ed.lineMeasured = ed.lineHeight(lh)
		return 0, ed.lineMeasured
	}
	if maxW < inf {
		// The width its lines wrap at, which its first baseline reads.
		ed.setWidth(caretRoom(maxW, tst.caretWidth()))
	}
	if ed.lines[1] <= 0 {
		// A line for each paragraph, three at least, however they wrap
		// at that width: the text wrapping past it scrolls.
		return 0, lh * float32(max(len(ed.paras), 3))
	}
	ed.setWidth(caretRoom(maxW, tst.caretWidth()))
	limit := maxH
	st := ed.e.style(ed.id)
	if mh, ok := st.MaxHeight.Resolve(inf); ok && mh < inf {
		_, t, _, b := st.edges()
		limit = min(limit, mh-t-b)
	}
	lo, hi := float32(ed.lines[0])*lh, float32(ed.lines[1])*lh
	if hi > 0 {
		limit = min(limit, hi)
	}
	var y float32
	for k := range ed.paras {
		if y > limit {
			break
		}
		ed.layoutOf(k)
		y += ed.paras[k].h
	}
	h := max(ed.height(), lh)
	if hi > 0 {
		h = min(max(ed.height(), lo), hi)
	}
	return 0, h
}

// lineHeight returns the height of a single-line input's line, at least
// lh, its font's.
func (ed *textEdit) lineHeight(lh float32) float32 {
	ed.setWidth(inf)
	h := max(lh, ed.layoutOf(0).Height)
	if ed.placeholder != "" {
		h = max(h, ed.e.text.Layout(ed.params(ed.placeholder)).Height)
	}
	return h
}

// firstBaseline returns how far below the top of the input its first
// line's baseline is, as it draws it: inside its padding, a single line
// centered in a taller input. A row aligned by its baselines lines it up
// with a label beside it, as CSS does an input's.
func (ed *textEdit) firstBaseline() (float32, bool) {
	// At the width it has, which a size it was given leaves unmeasured
	// until it paints.
	st := ed.e.style(ed.id)
	l0, t, r0, b := st.edges()
	if n := ed.e.n(ed.id); n.laid {
		ts := ed.e.textStyleOf(ed.id)
		ed.setWidth(caretRoom(max(n.w-l0-r0, 0), ts.caretWidth()))
	}
	l := ed.layoutOf(0)
	if len(l.Lines) == 0 {
		ed.baseline, ed.baselineRead = 0, true
		return 0, false
	}
	y := t
	if !ed.multi {
		y += max((ed.e.n(ed.id).h-t-b-l.Height)/2, 0)
	}
	ed.baseline, ed.baselineRead = y+l.Lines[0].Baseline, true
	return ed.baseline, true
}

// caretRoom returns the width paragraphs wrap at in a box w wide: the
// last cw stays for the caret.
func caretRoom(w, cw float32) float32 {
	if w > cw {
		return w - cw
	}
	return w
}

// caretWidth is the width of a text input's caret in the style: 1 by
// default, and none, hidden, when negative (s.CaretWidth).
func (ts *textStyle) caretWidth() float32 {
	switch {
	case ts.caretW > 0:
		return ts.caretW
	case ts.caretW < 0:
		return 0
	}
	return 1
}

// runeOffset returns the byte offset of rune i of s.
func runeOffset(s string, i int) int {
	for at := range s {
		if i == 0 {
			return at
		}
		i--
	}
	return len(s)
}

// display returns where rune i of paragraph k is in its layout, which
// holds the composition.
func (ed *textEdit) display(k, i int) int {
	local := i - ed.start(k)
	if ed.composing != "" && k == ed.paraOf(ed.caret) && i > ed.caret {
		local += utf8.RuneCountInString(ed.composing)
	}
	return local
}

// caretXY returns where the caret before rune i is in the text: its x,
// the top of its line and the line's height.
func (ed *textEdit) caretXY(i int) (x, y, h float32) {
	if ed.code != nil {
		// At the left of the box the rune shows in.
		if ed.composing != "" && i == ed.caret {
			i += ed.composeAt
		}
		r := ed.code.box(i)
		return r.X, r.Y, r.H
	}
	k := ed.paraOf(i)
	l := ed.layoutOf(k)
	local := ed.display(k, i)
	if ed.composing != "" && i == ed.caret {
		local += ed.composeAt
	}
	if v := ed.visual(); v != nil && i == ed.caret {
		// At the edge the arrows left it, where the text changes
		// direction.
		x, y, h = l.CaretAt(text.CaretPosition{Index: local, Affinity: v.caretAff})
	} else {
		x, y, h = l.Caret(local)
	}
	if h == 0 {
		h = ed.paras[k].h
	}
	return x, ed.paraTop(k) + y, h
}

// caretParagraphRTL reports whether the paragraph of the caret reads
// right to left.
func (ed *textEdit) caretParagraphRTL() bool {
	l := ed.layoutOf(ed.paraOf(ed.caret))
	return l != nil && len(l.Lines) > 0 && l.Lines[0].RTL
}

// indexAt returns the rune closest to (x, y) in the text.
func (ed *textEdit) indexAt(x, y float32) int {
	if ed.code != nil {
		return min(ed.code.index(x), ed.n())
	}
	k := ed.paraAt(y)
	l := ed.layoutOf(k)
	a, b := ed.edges(k)
	ly := y - ed.paraTop(k)
	local := l.IndexAt(x, ly)
	if ed.composing == "" {
		// Past the end of a line wrapped at a space, before the space,
		// on the line, as End goes (lineEdges), not at the start of the
		// next.
		for li := range l.Lines {
			line := &l.Lines[li]
			if ly < line.Y || ly >= line.Y+line.Height {
				continue
			}
			if local == line.End && line.End > line.Start && line.End < len(l.Runes) {
				if r := l.Runes[line.End-1]; r == ' ' || r == '\t' {
					local--
				}
			}
			break
		}
	}
	if ed.composing != "" && k == ed.paraOf(ed.caret) {
		at := ed.caret - a
		if n := utf8.RuneCountInString(ed.composing); local > at+n {
			local -= n
		} else if local > at {
			local = at
		}
	}
	return a + max(0, min(local, b-a))
}

// bounds returns the grapheme and word boundaries of paragraph k.
func (ed *textEdit) bounds(k int) *text.Boundaries {
	pa := &ed.paras[k]
	if pa.b == nil {
		pa.b = &text.Boundaries{}
		pa.b.Reset([]rune(ed.paraText(k)))
	}
	return pa.b
}

func (ed *textEdit) prevGrapheme(i int) int {
	k := ed.paraOf(i)
	a, _ := ed.edges(k)
	if i <= a {
		if i == a && k > 0 && i >= 2 && ed.slice(i-2, i-1) == "\r" {
			return i - 2 // a CR and its newline are one grapheme
		}
		return max(i-1, 0)
	}
	return a + ed.bounds(k).PrevGrapheme(i-a)
}

func (ed *textEdit) nextGrapheme(i int) int {
	k := ed.paraOf(i)
	a, b := ed.edges(k)
	if i >= b {
		return min(i+1, ed.n())
	}
	j := a + ed.bounds(k).NextGrapheme(i-a)
	if j == b && j < ed.n() && ed.slice(j-1, j) == "\r" {
		return j + 1 // a CR and its newline are one grapheme
	}
	return j
}

// wordIn reports whether the runes from a to b hold a letter or digit of
// a word.
func (ed *textEdit) wordIn(a, b int) bool {
	for _, r := range ed.slice(a, b) {
		if text.IsWordRune(r) {
			return true
		}
	}
	return false
}

func (ed *textEdit) prevWord(i int) int {
	if ed.password {
		// A password is one word, as AppKit's secure fields treat it: its
		// words would tell what it holds.
		s, _ := ed.lineEdges(i)
		return s
	}
	// Past the spaces and empty lines before the word, as a text laid
	// out whole moves.
	for {
		k := ed.paraOf(i)
		a, _ := ed.edges(k)
		if j := a + ed.bounds(k).PrevWord(i-a); j > a || k == 0 || ed.wordIn(a, i) {
			return j
		}
		_, i = ed.edges(k - 1)
	}
}

func (ed *textEdit) nextWord(i int) int {
	if ed.password {
		_, e := ed.lineEdges(i)
		return e
	}
	for {
		k := ed.paraOf(i)
		a, b := ed.edges(k)
		if j := a + ed.bounds(k).NextWord(i-a); j < b || k == len(ed.paras)-1 || ed.wordIn(i, b) {
			return j
		}
		i, _ = ed.edges(k + 1)
	}
}

// lineEdges returns the start and end of the line the caret before rune
// i is on, as it wraps.
func (ed *textEdit) lineEdges(i int) (int, int) {
	k := ed.paraOf(i)
	a, b := ed.edges(k)
	if ed.composing != "" {
		return a, b
	}
	l := ed.layoutOf(k)
	if len(l.Lines) == 0 {
		return a, b
	}
	line := &l.Lines[l.LineAt(i-a)]
	end := line.End
	if end < b-a && end > line.Start && end <= len(l.Runes) {
		// Before the space a wrapped line ends with, not after it, which
		// would put the caret on the next line.
		if r := l.Runes[end-1]; r == ' ' || r == '\t' {
			end--
		}
	}
	return a + line.Start, a + end
}

// unitAt returns what a press at rune i selects by unit: the place, the
// word around it, or its paragraph.
func (ed *textEdit) unitAt(i, unit int) (int, int) {
	if unit == 2 && ed.password {
		unit = 3 // a password is one word
	}
	switch unit {
	case 2:
		k := ed.paraOf(i)
		a, b := ed.edges(k)
		if a == b {
			return i, i
		}
		wa, wb := ed.bounds(k).WordAt(min(i-a, b-a-1))
		return a + wa, a + wb
	case 3:
		a, b := ed.edges(ed.paraOf(i))
		if b < ed.n() {
			b++ // its newline
		}
		return a, b
	}
	return i, i
}

func (ed *textEdit) sel() (int, int) {
	if v := ed.visual(); v != nil && len(v.ranges) > 0 {
		// From the first rune the arrows selected to the last.
		return v.ranges[0].Start, v.ranges[len(v.ranges)-1].End
	}
	return min(ed.caret, ed.anchor), max(ed.caret, ed.anchor)
}

// changed repaints the input, lays it out again when it is a text area
// or when the first baseline a layout lined up with moved, and tells the
// input method, once the frame is made.
func (ed *textEdit) changed() {
	ed.change()
	ed.revealAround()
}

// change is changed without showing the caret around the input.
func (ed *textEdit) change() {
	ed.reveal = true
	bits := dirtyPaint | dirtyAccess
	if ed.multi {
		bits |= dirtyLayout
	} else if was := ed.baseline; ed.baselineRead {
		if b, _ := ed.firstBaseline(); b != was {
			bits |= dirtyLayout
		}
	}
	if !ed.multi && ed.lineMeasured > 0 && bits&dirtyLayout == 0 {
		_, _, lh := ed.e.text.Metrics(ed.e.textStyleOf(ed.id).ts)
		if ed.lineHeight(lh) != ed.lineMeasured {
			bits |= dirtyLayout
		}
	}
	ed.e.mark(ed.id, bits)
	ed.blink()
}

// revealAround has a text area as high as its text (Lines) show its caret
// through the scroll containers around it once the frame is laid out, as
// it shows it within itself: it scrolls only while its text passes its
// max lines.
func (ed *textEdit) revealAround() {
	if ed.multi && ed.lines[1] > 0 && ed.e.focused == ed.id {
		ed.e.revealFocus = true
	}
}

// appChanged repaints the input after the app set its text, and lays it
// out again: the view stays where it is, as a log the app appends to
// stays where the wheel put it, rather than going to the caret.
func (ed *textEdit) appChanged() {
	ed.change()
	ed.reveal = false
}

// moved repaints the input after the caret moved.
func (ed *textEdit) moved() {
	// The caret takes over from a ScrollTo on its way.
	ed.e.stopScroll(ed.id)
	ed.reveal = true
	ed.revealAround()
	ed.hist.last = editOther
	ed.e.mark(ed.id, dirtyPaint|dirtyAccess)
	ed.blink()
}

// blink shows the caret for a whole blink from now, in an input that
// shows one: a read-only input has none.
func (ed *textEdit) blink() {
	if !ed.readOnly {
		ed.e.restartBlink(ed.id)
	}
}

// clean returns s as the input takes it: one line in a TextInput, and
// newlines as \n in a TextArea.
func (ed *textEdit) clean(s string) string {
	if strings.ContainsRune(s, '\r') {
		s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	}
	if !ed.multi && strings.ContainsRune(s, '\n') {
		s = strings.ReplaceAll(s, "\n", " ")
	}
	return s
}

// alive reports whether the field is still there: its node not removed,
// its id not another's.
func (ed *textEdit) alive() bool {
	if int(ed.id) >= len(ed.e.nodes) {
		return false
	}
	n := ed.e.n(ed.id)
	return n.gen == ed.gen && n.flags&flagRemoved == 0
}

// ownScroll returns where a text area's text is scrolled to, or where a
// ScrollTo the next paint makes takes it: Element.ScrollTo's offset.
func (ed *textEdit) ownScroll() (x, y float32) {
	if ed.scrollPending {
		return ed.scrollToX, ed.scrollToY
	}
	return ed.scrollX, ed.scrollY
}

// ownScrollTo scrolls a text area's text to (x, y), at the next paint,
// as Element.ScrollTo does, without moving the caret or the selection:
// a NoWrap area's sideways too. A single-line input does not scroll.
func (ed *textEdit) ownScrollTo(x, y float32) {
	if !ed.multi || !ed.alive() {
		return
	}
	if x != x || y != y {
		panic("ui: ScrollTo to NaN")
	}
	ed.scrollToX, ed.scrollToY, ed.scrollPending = x, y, true
	ed.reveal = false
	ed.e.mark(ed.id, dirtyPaint|dirtyAccess)
}
