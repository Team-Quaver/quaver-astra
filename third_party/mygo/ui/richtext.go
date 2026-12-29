package ui

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/reactive"
	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// Span is a run of text in a look of its own: of a Spans in a RichText,
// or of a layout an app shapes and paints itself (ShapeRichText).
type Span struct {
	Text string
	// Style is the run's look over the text's: its text properties (Font,
	// FontSize, FontWeight, Italic, TextColor, LetterSpacing, Underline,
	// Strikethrough, WavyUnderline, DottedUnderline, DecorationColor,
	// DecorationThickness, UnderlineOffset, TextStroke, TextShadow,
	// BaselineShift, FontFeatures), and Background, which highlights it.
	// Padding pads the background, which then hugs its glyphs, and Radius
	// rounds it, as CSS's inline boxes; the left and right of Margin keep
	// room between the run and the text beside it on its line (see
	// RichText).
	Style style.Attr
	// ObjectWidth and ObjectHeight, when ObjectWidth is set, make each
	// rune of the run, an object replacement character (U+FFFC), an
	// inline object of a layout shaped by ShapeRichText: a box of that
	// size in DIPs standing on the baseline, which lines break around and
	// where the app paints, as a rich text editor paints an image.
	// ObjectDescent extends the box that far below the baseline: the
	// line makes room for it. In a RichText, an element is an inline
	// object.
	ObjectWidth, ObjectHeight, ObjectDescent float32

	// Box groups adjacent spans with the same nonzero number. Padding
	// and rounded corners go only at the two ends of the group, even
	// when it wraps. Zero keeps each piece on each line separate.
	Box uint32

	// Spans are not compared (==), so that apps link no equality of them.
	_ [0]func()
}

// SpansValue is what Spans takes: runs, or a function, signal, memo or
// Async giving them.
type SpansValue interface {
	[]Span | func() []Span | *Signal[[]Span] | *Memo[[]Span] | *Async[[]Span]
}

// linkSpan is the look of a run that is a link.
var linkSpan = &lazyStyle{make: func() style.Attr {
	return style.Of(style.TextColor(style.Palette.Accent), style.Hover(style.Underline(true)))
}}

// RichText returns a paragraph made of the elements content makes, as
// HTML's inline elements make one: their words wrap together as one
// paragraph, or several at newlines.
//
//	ui.RichText(func() {
//		ui.Text("Read ")
//		ui.Link("the guide", "https://example.com/guide")
//		ui.Text(" to start, ").Style(s.FontWeight(s.Bold))
//		ui.Textf("%d drafts", drafts).Style(s.TextColor(s.Palette.Danger))
//	})
//
// A Text, Textf or Link inside it is a run of its words: its Style goes
// over the paragraph's, false and 0 too (s.Italic(false) inside italics
// is upright), and it follows its signals by itself, as
// anywhere. The paragraph's Style is the text's. A run's Padding pads its
// Background, which then hugs its glyphs, as a key cap or a mention chip:
// the left and the right take room in the line, the top and the bottom
// only paint, over the lines around; its Radius rounds the background.
// Its Margin's left and right keep room outside that, between the run
// and the words beside it, as code in a sentence: none at the start or
// end of a line, as the spacing CJK typesetting puts between scripts.
// Its BaselineShift raises it, as a superscript. Its Pose shows its
// words where it puts them, about their box, turning them in 3D
// (RotateX, RotateY, Z, Perspective) as it turns an element, and
// BackfaceHidden hides them while their back is turned; its Opacity
// fades them and its Blur (Element.Blur) blurs them, all without moving
// the words around them.
//
// A run with OnClick, as a Link, is a link: Tab and Shift+Tab stop at it,
// the focus ring goes around its words on each line they take, and Enter
// or Space activate it; assistive technology reads it as a link inside
// the text. Its Hover style shows while the pointer is on it, and its
// Tooltip and its ContextMenu are its own, by its words.
//
// Spans puts runs from data in it, as a highlighter's tokens, and a
// RichText inside it continues its paragraph with the runs inside that,
// its Style under theirs, as HTML's span does. Any other element, as a Button, a badge or an image, stands in the lines as one
// box, as CSS's inline-block, wrapping with the words: as wide as it
// measures within the text's width, standing on the baseline by its own
// first baseline, or by its bottom when it has none, its margins around
// it. Elements the text's lines cut, as MaxLines does, are hidden until
// they fit. Show, For and Dynamic inside it add and take away runs and
// elements in their place.
func RichText(content func()) Element {
	c := here()
	el := c.add(kindText)
	e, id := c.e, el.id
	if e.n(id).kind == kindRun {
		// Inside another: a run of runs.
		e.x(id).runOf().nest = true
		c.in(id, 0, content)
		return el
	}
	if e.inline == nil {
		e.inline = inlineCode{e}
	}
	tn := e.textNode(id)
	tn.composed = true
	c.in(id, 0, content)
	tn.compose()
	e.mark(id, dirtyText|dirtyLayout|dirtyPaint|dirtyAccess)
	return el
}

// Spans returns runs of text in looks of their own, given as data: in a
// RichText, they continue its paragraph, each Span's Style over the
// element's; alone, they are a paragraph of their own. A function,
// signal, memo or Async of runs makes them follow it.
//
//	ui.RichText(func() {
//		ui.Text("Run ")
//		ui.Spans(highlight(code)).Style(s.Font("monospace"))
//	})
func Spans[V SpansValue](spans V) Element {
	c := here()
	el := c.add(kindText)
	e, id := c.e, el.id
	var set func(s []Span)
	if e.n(id).kind == kindRun {
		r := e.x(id).runOf()
		r.spans = true
		set = func(s []Span) {
			if e.n(id).flags&flagRemoved == 0 {
				r.list = s
				e.inline.runChanged(id)
			}
		}
	} else {
		tn := e.textNode(id)
		set = tn.setSpans
	}
	var get func() []Span
	switch x := any(spans).(type) {
	case func() []Span:
		get = x
	case *Signal[[]Span]:
		get = x.Get
	case *Memo[[]Span]:
		get = x.Get
	default:
		var ok bool
		if get, ok = asyncRead(x).(func() []Span); !ok {
			set(spansOf(spans))
			return el
		}
	}
	reactive.NewWatch(get, func(s, _ []Span) { set(s) }, nil)
	return el
}

// spansOf returns the runs of a value that is a []Span.
func spansOf[V SpansValue](v V) []Span {
	x, _ := any(v).([]Span)
	return x
}

// textNode is the widget of a text with runs of their own (RichText), or
// one that can be selected (Selectable).
type textNode struct {
	e  *engine
	id nodeID

	// spans are the runs, ends where each ends, in runes, and enc their
	// fonts as text.EncodeSpans writes them.
	spans []Span
	// looks are the runs' styles resolved: their attributes, or those of
	// the run elements of a RichText.
	looks []cstyle
	ends  []int
	enc   string
	links bool
	// shadows and strokes say runs cast shadows or stroke their glyphs.
	shadows, strokes bool
	// composed says the text is a RichText, made of the elements inside
	// it: runs are the run element of each span (0 for an element's
	// object), and slots the runes the elements inside it take, in order
	// (richtext_compose.go). menus says it opens its runs' context menus.
	composed bool
	stale    bool
	runs     []nodeID
	slots    []int
	menus    bool
	// hover is the run the pointer is on, press the one it pressed, fl
	// the link with the keyboard's focus, -1 for none.
	hover, press, fl int
	// linkPress is the press on the link press is, which a drag from it
	// selects from.
	linkPress PointerEvent
	// tips says runs have tooltips (richtext_tips.go).
	tips bool
	// posed are the runs with a pose as the text paints, which then
	// paints in parts (parted): the runs without one (part 0), then
	// each posed run (richtext_pose.go).
	posed  []posedRun
	parted bool
	part   nodeID
	// blurs says a run has a Blur (richtext_blur.go), as last composed.
	blurs bool

	// selectable lets the pointer select the text; caret and anchor are
	// the ends of the selection, unit, from and to what a press selected,
	// as in a text input. finger says a finger made the selection, so it
	// shows touch selection handles (touch_text.go), handle that a finger
	// holds one of them.
	selectable   bool
	unselectable bool
	finger       bool
	handle       bool
	// edge scrolls the container around while the pointer selecting
	// drags near its edges.
	edge          edgeScroll
	caret, anchor int
	unit          int
	from, to      int
	b             *text.Boundaries
	// scoped is the container a press selects in.
	scoped *selScope
	// scope is the Selectable container whose selection the text showed
	// a part of last, sa and sb that part (textselect.go).
	scope  nodeID
	sa, sb int
	// selecting tells Selecting a press on the text alone began or ended
	// selecting, once it is read.
	selecting *reactive.Signal[int]
}

// textNode returns the widget of the text node id, made on first use.
func (e *engine) textNode(id nodeID) *textNode {
	x := e.x(id)
	if tn, ok := x.widget.(*textNode); ok {
		return tn
	}
	tn := &textNode{e: e, id: id, hover: -1, press: -1, fl: -1}
	x.widget = tn
	m := x.moreOf()
	m.onPointer, x.fingerPans = beforePointer(tn.pointer, m.onPointer), m.onPointer == nil || x.fingerPans
	m.onHover = chainBool(tn.hovered, m.onHover)
	return tn
}

// setSpans makes s the runs of the text.
func (tn *textNode) setSpans(s []Span) {
	e := tn.e
	if e.n(tn.id).flags&flagRemoved != 0 {
		return
	}
	if x := e.ext[tn.id]; x != nil && x.more.content != nil && x.more.content.morphs() {
		// Morphing from what it shows, in its runs' colors.
		var b strings.Builder
		for _, sp := range s {
			b.WriteString(sp.Text)
		}
		if str := b.String(); str != e.texts[tn.id] {
			x.more.content.changeText(e, tn.id, str)
		}
	}
	if tn.apply(s, nil, nil) {
		e.mark(tn.id, dirtyText|dirtyLayout|dirtyPaint|dirtyAccess)
	} else {
		// The same text in the same fonts, as spans fading in: it paints
		// in its new colors, keeping its shape, its selection and the
		// run the pointer is on.
		e.mark(tn.id, dirtyPaint)
	}
}

// apply makes s the runs of the text, runs the element of each, looks
// their styles (nil for those of the spans' attributes), and reports
// whether its text or its fonts changed, which drops its shape, its
// selection and the run the pointer is on; the link with the focus keeps
// it while it is still there. It marks nothing.
func (tn *textNode) apply(s []Span, runs []nodeID, looks []cstyle) bool {
	e := tn.e
	if looks == nil {
		looks = tn.looks[:0]
		for i := range s {
			looks = append(looks, cstyle{})
			e.styles.decodeConst(&looks[i], s[i].Style)
		}
	}
	was := tn.runs
	tn.spans, tn.runs, tn.looks = s, runs, looks
	if tn.fl = tn.sameSpan(was, tn.fl); !tn.isLink(tn.fl) {
		tn.fl = -1
	}
	shadows, strokes := tn.runLooks()
	var b strings.Builder
	var rs []text.Span
	fonts := false
	for i := range s {
		sp := &s[i]
		b.WriteString(sp.Text)
		end := tn.ends[i]
		st := &looks[i]
		run := boxRun(s, i, sp.run(st, end))
		if k := len(rs) - 1; k >= 0 && (!run.Slice || run.OpenStart) && sameFont(rs[k], run) {
			// One run of a font, however many colors: spans that differ in
			// color alone, as text fading in, shape as one.
			rs[k].End = end
		} else {
			rs = append(rs, run)
		}
		fonts = fonts || st.Font != "" || st.FontSize != 0 || st.FontWeight != 0 || st.Italic || run.Upright || run.SpacingSet || run.Features != "" ||
			sp.ObjectWidth != 0 || st.BaselineShift != 0 || run.PaddingX > 0 || run.PaddingStart > 0 || run.MarginLeft > 0 || run.MarginRight > 0
	}
	enc := ""
	if fonts {
		enc = text.EncodeSpans(rs)
	}
	tn.shadows, tn.strokes = shadows, strokes
	links := false
	for k := range runs {
		if tn.isLink(k) {
			links = true
			break
		}
	}
	tn.links = links
	if links {
		if e.n(tn.id).flags&(flagClickable|flagHovers) != flagClickable|flagHovers {
			e.hitDirty = true
		}
		e.n(tn.id).flags |= flagClickable | flagHovers
		tn.takeLinks()
	}
	str := b.String()
	if str == e.texts[tn.id] && enc == tn.enc && e.tcache[tn.id].ok {
		return false
	}
	tn.enc = enc
	tn.hover, tn.press = -1, -1
	tn.b = nil
	if str != e.texts[tn.id] {
		// The same words in other fonts keep their selection.
		tn.caret, tn.anchor = 0, 0
	}
	e.texts[tn.id] = str
	e.tcache[tn.id].ok = false
	return true
}

// sameSpan returns where span k of the runs was went among the text's
// runs now: the same span of the same run element, -1 for none.
func (tn *textNode) sameSpan(was []nodeID, k int) int {
	if k < 0 || k >= len(was) || was[k] == 0 {
		return -1
	}
	nth := 0 // of a Spans' spans, which follow each other
	for i := k - 1; i >= 0 && was[i] == was[k]; i-- {
		nth++
	}
	for i, r := range tn.runs {
		if r != was[k] {
			continue
		}
		if nth == 0 {
			return i
		}
		nth--
	}
	return -1
}

// runLooks sets where the runs end, and reports whether runs cast
// shadows or stroke their glyphs.
func (tn *textNode) runLooks() (shadows, strokes bool) {
	tn.ends = tn.ends[:0]
	end := 0
	for i := range tn.spans {
		end += utf8.RuneCountInString(tn.spans[i].Text)
		tn.ends = append(tn.ends, end)
		st := &tn.looks[i]
		shadows = shadows || st.TextShadow.color.A > 0
		strokes = strokes || st.TextStroke.width > 0 && st.TextStroke.color.A > 0
	}
	return shadows, strokes
}

func (tn *textNode) spanParams() string { return tn.enc }

// run returns the run of the text's layout the span, of the style st,
// ends at end, in runes: its font, its objects, its shift, its padding
// and its margins. A run that sets Italic, false too, is italic or upright
// whatever the text's italics: s.Italic(false) inside italics is upright.
func (sp *Span) run(st *cstyle, end int) text.Span {
	r := text.Span{End: end, Family: st.Font, Size: st.FontSize, Weight: int(st.FontWeight),
		Italic: st.Italic, Upright: !st.Italic && st.has(sa.UItalic), LetterSpacing: st.LetterSpacing, SpacingSet: st.has(sa.ULetterSpacing),
		Features: st.FontFeatures, ObjectWidth: sp.ObjectWidth, ObjectHeight: sp.ObjectHeight, ObjectDescent: sp.ObjectDescent,
		BaselineShift: st.BaselineShift}
	r.PaddingX, r.PaddingStart = st.inlinePadding()
	if m := &st.Margin; m.IsSet() {
		r.MarginLeft, r.MarginRight, r.MarginLogical = inlineMargin(m.Left), inlineMargin(m.Right), m.IsLogical()
	}
	return r
}

// inlineMargin returns how much room a side of a run's Margin keeps: an
// auto margin, as CSS's of an inline box, and a negative one none.
func inlineMargin(v float32) float32 {
	if style.IsAutoMargin(v) || v < 0 {
		return 0
	}
	return v
}

// inlinePadding returns how the left and right of the style's Padding pad
// a run of text: as much at both ends of each line's piece of it, and
// more at its start, where the larger of the two is.
func (st *cstyle) inlinePadding() (x, start float32) {
	if !st.Padding.IsSet() {
		return 0, 0
	}
	l, r := max(st.Padding.Left, 0), max(st.Padding.Right, 0)
	return min(l, r), max(l, r) - min(l, r)
}

// boxRun carries padding across changes of font or color in one inline box.
func boxRun(spans []Span, i int, r text.Span) text.Span {
	if box := spans[i].Box; box != 0 {
		r.Slice = true
		r.OpenStart = i > 0 && spans[i-1].Box == box
		r.OpenEnd = i+1 < len(spans) && spans[i+1].Box == box
	}
	return r
}

// sameFont reports whether two runs are in the same font.
func sameFont(a, b text.Span) bool {
	a.End = b.End
	return a == b
}

// spanAt returns the run holding rune i, -1 for none.
func (tn *textNode) spanAt(i int) int {
	k := sort.SearchInts(tn.ends, i+1)
	if k >= len(tn.spans) {
		return -1
	}
	return k
}

// spanStyle returns the look of run k: a link's, and its Hover's while
// the pointer is on it.
func (tn *textNode) spanStyle(k int) cstyle {
	st := tn.looks[k]
	if tn.isLink(k) {
		m := resolved(linkSpan.get())
		tn.e.styles.merge(&m, &st)
		st = m
	}
	if k == tn.hover && st.Hover != nil {
		st.mergeOwn(st.Hover)
	}
	if a, ok := runFade(&st); ok {
		st.TextColor = fadeColor(st.TextColor, a)
		st.Background = fadeColor(st.Background, a)
		st.TextBackground = fadeColor(st.TextBackground, a)
		st.DecorationColor = fadeColor(st.DecorationColor, a)
		st.TextShadow.color = fadeColor(st.TextShadow.color, a)
		st.TextStroke.color = fadeColor(st.TextStroke.color, a)
	}
	return st
}

// runFade returns how opaque a run's Opacity, or Invisible, leaves its
// words, which keep their place, as CSS's opacity and visibility: hidden
// do to an inline element; false for a run that sets neither.
func runFade(st *cstyle) (float32, bool) {
	if st.Invisible {
		return 0, true
	}
	return st.Opacity.Value()
}

// fadeColor returns c, if set, at a of its alpha.
func fadeColor(c style.Color, a float32) style.Color {
	if !c.IsSet() {
		return c
	}
	return c.Alpha(a)
}

// layout returns the text's layout, as it painted last.
func (tn *textNode) layout() (*text.Layout, float32, float32) {
	e := tn.e
	n := e.n(tn.id)
	l, t, r, _ := e.style(tn.id).edges()
	return e.shape(tn.id, max(n.w-l-r, 0)), l, t
}

// linkAt returns the run at (x, y) in the element that the pointer
// interacts with (active), -1 for none.
func (tn *textNode) linkAt(x, y float32) int {
	if len(tn.runs) == 0 {
		return -1
	}
	lay, l, t := tn.layout()
	if k := tn.posedLinkAt(lay, l, t, x, y); k >= 0 {
		return k
	}
	posed := tn.composed && tn.e.n(tn.id).flags&flagOverflows != 0
	x, y = x-l, y-t
	start := 0
	for k := range tn.spans {
		end := tn.ends[k]
		if posed && k < len(tn.runs) && tn.runPosed(tn.runs[k]) {
			if _, ok := tn.runPose(tn.runs[k], lay, l, t); ok {
				start = end
				continue // its words show where its pose puts them
			}
		}
		if tn.active(k) {
			for _, r := range lay.Selection(start, end) {
				if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
					return k
				}
			}
		}
		start = end
	}
	return -1
}

// pointerOver follows the pointer over the text: on a link, it is the
// link's, which shows it so.
func (tn *textNode) pointerOver(x, y float32) style.CursorShape {
	k := tn.linkAt(x, y)
	if k != tn.hover {
		tn.hover = k
		tn.e.mark(tn.id, dirtyPaint)
		if tn.tips && tn.e.tips != nil {
			tn.e.tips.update()
		}
		if tn.e.cards != nil {
			tn.e.cards.moved()
		}
	}
	if k >= 0 && tn.isLink(k) {
		return style.CursorPointer
	}
	if tn.selects() {
		return style.CursorText
	}
	return 0
}

func (tn *textNode) hovered(in bool) {
	if !in && tn.hover >= 0 {
		tn.hover = -1
		tn.e.mark(tn.id, dirtyPaint)
	}
}

// pointer follows a press: on a link, a release on it opens it; elsewhere
// it selects, as in a text input. A drag from a link in a text that
// selects selects once it went a few DIPs, as in NSTextView, and the
// link no longer opens.
func (tn *textNode) pointer(ev PointerEvent) {
	e := tn.e
	switch ev.Kind {
	case PointerPress:
		tn.press = tn.linkAt(ev.X, ev.Y)
		if tn.press >= 0 && !tn.isLink(tn.press) {
			tn.press = -1 // a run with a tooltip alone selects as text
		}
		if tn.press >= 0 && e.focused == tn.id {
			tn.focusLink(tn.press)
		}
		tn.scoped = nil
		if tn.press >= 0 {
			tn.linkPress = ev
			return
		}
		tn.startSelection(ev)
	case PointerMove:
		if p := tn.linkPress; tn.press >= 0 && p.Button == 0 && tn.selects() {
			if dx, dy := ev.Window.X-p.Window.X, ev.Window.Y-p.Window.Y; dx*dx+dy*dy >= dragSlop*dragSlop {
				tn.press = -1
				tn.startSelection(p)
			}
		}
		if tn.scoped != nil {
			tn.scoped.pointer(ev)
			return
		}
		if tn.press >= 0 || !tn.selectable || tn.unit == 0 {
			return
		}
		tn.dragTo(ev.X, ev.Y)
		tn.edge.drag(e, func() nodeID { return tn.id }, tn.id, ev.Window, func() bool { return tn.unit != 0 && tn.press < 0 }, func(p Point) {
			r := e.absRect(tn.id)
			tn.dragTo(p.X-r.X, p.Y-r.Y)
		})
	case PointerRelease, PointerCancel:
		if sc := tn.scoped; sc != nil {
			tn.scoped = nil
			sc.pointer(ev)
			return
		}
		k, unit := tn.press, tn.unit
		tn.press, tn.unit = -1, 0
		tn.edge.waiting = false
		if unit != 0 && k < 0 {
			tn.selectingChanged()
		}
		if ev.Kind == PointerRelease && k >= 0 && tn.isLink(k) && tn.linkAt(ev.X, ev.Y) == k {
			tn.open(k)
		}
	}
}

// selects reports whether a press on the text selects, in it or in the
// Selectable container around it.
func (tn *textNode) selects() bool {
	return tn.selectable || !tn.unselectable && tn.e.selScopeAround(tn.id) != nil
}

// startSelection begins the selection the press ev makes, beside the
// links or dragging from one.
func (tn *textNode) startSelection(ev PointerEvent) {
	e := tn.e
	if !tn.selectable && !tn.unselectable {
		// A press in a text that selects nothing selects in the
		// Selectable container around it.
		if sc := e.selScopeAround(tn.id); sc != nil {
			tn.scoped = sc
			sc.pointer(ev)
			return
		}
	}
	if !tn.selectable || ev.Button != 0 {
		return
	}
	e.setFocus(tn.id, false)
	tn.finger = ev.Pointer == PointerTouch
	i := tn.indexAt(ev.X, ev.Y)
	tn.unit = max(1, min(ev.Clicks, 3))
	if ev.Mods&Shift != 0 && tn.unit == 1 {
		tn.caret = i
		tn.from, tn.to = tn.anchor, tn.anchor
	} else {
		tn.from, tn.to = tn.unitAt(i, tn.unit)
		tn.anchor, tn.caret = tn.from, tn.to
	}
	tn.selectingChanged()
	e.mark(tn.id, dirtyPaint)
}

// isSelecting reports whether the pointer pressed on the text alone is
// selecting, and tracks it.
func (tn *textNode) isSelecting() bool {
	if tn.selecting == nil {
		tn.selecting = reactive.NewSignal(0)
	}
	tn.selecting.Get()
	return tn.handle || tn.unit != 0 && tn.press < 0 && tn.scoped == nil
}

// selectingChanged tells Selecting the pointer began or ended selecting.
func (tn *textNode) selectingChanged() {
	if tn.selecting != nil {
		tn.selecting.Set(tn.selecting.Peek() + 1)
	}
}

// dragTo moves the end of the selection the pointer drags to (x, y), in
// the element's box.
func (tn *textNode) dragTo(x, y float32) {
	e := tn.e
	a, b := tn.unitAt(tn.indexAt(x, y), tn.unit)
	if a < tn.from {
		tn.anchor, tn.caret = tn.to, a
	} else {
		tn.anchor, tn.caret = tn.from, max(b, tn.to)
	}
	e.mark(tn.id, dirtyPaint)
}

// indexAt returns the rune closest to (x, y) in the element.
func (tn *textNode) indexAt(x, y float32) int {
	lay, l, t := tn.layout()
	return tn.e.ownRune(tn.id, lay.IndexAt(x-l, y-t))
}

// unitAt returns what a press at rune i selects: the place, the word
// around it or the paragraph.
func (tn *textNode) unitAt(i, unit int) (int, int) {
	s := []rune(tn.e.texts[tn.id])
	switch unit {
	case 2:
		if len(s) == 0 {
			return 0, 0
		}
		if tn.b == nil {
			tn.b = &text.Boundaries{}
			tn.b.Reset(s)
		}
		return tn.b.WordAt(min(i, len(s)-1))
	case 3:
		a, b := i, i
		for a > 0 && s[a-1] != '\n' {
			a--
		}
		for b < len(s) && s[b] != '\n' {
			b++
		}
		if b < len(s) {
			b++ // its newline
		}
		return a, b
	}
	return i, i
}

func (tn *textNode) sel() (int, int) { return min(tn.caret, tn.anchor), max(tn.caret, tn.anchor) }

// key copies and selects the text while it has the focus.
func (tn *textNode) key(k KeyEvent) bool {
	if tn.links && tn.linkKey(k) {
		return true
	}
	if !tn.selectable {
		return false
	}
	runes := []rune(tn.e.texts[tn.id])
	n := len(runes)
	tn.caret, tn.anchor = min(tn.caret, n), min(tn.anchor, n)
	switch {
	case k.Key == KeyC && k.Mods == Cmd:
		return tn.Command("copy", true)
	case k.Key == KeyA && k.Mods == Cmd:
		return tn.Command("selectAll", true)
	case (k.Key == KeyLeft || k.Key == KeyRight) && k.Mods == Shift:
		if k.Key == KeyLeft {
			tn.caret = max(tn.caret-1, 0)
		} else {
			tn.caret = min(tn.caret+1, n)
		}
	default:
		return false
	}
	tn.e.mark(tn.id, dirtyPaint)
	return true
}

// Command copies the selection, or selects the whole text, as the Edit
// menu asks, while the text can be selected.
func (tn *textNode) Command(name string, run bool) bool {
	if !tn.selectable {
		return false
	}
	runes := []rune(tn.e.texts[tn.id])
	tn.caret, tn.anchor = min(tn.caret, len(runes)), min(tn.anchor, len(runes))
	a, b := tn.sel()
	switch name {
	case "copy":
		if a == b {
			return false
		}
		if run {
			if cb := tn.e.host.clipboard(); cb != nil {
				s := string(runes[a:b])
				if e := tn.e; e.inline != nil && e.n(tn.id).first != 0 {
					s = e.inline.plain(tn.id, a, b)
				}
				cb.WriteText(s)
			}
		}
	case "selectAll":
		if len(runes) == 0 {
			return false
		}
		if run {
			tn.anchor, tn.caret = 0, len(runes)
			tn.e.mark(tn.id, dirtyPaint)
		}
	default:
		return false
	}
	return true
}

// menuAt takes the focus as the context menu opens at p, in the window,
// and puts the caret there unless p is in the selection.
func (tn *textNode) menuAt(p Point, keys bool) {
	e := tn.e
	e.setFocus(tn.id, false)
	if keys {
		return
	}
	p = e.unpose(tn.id, p) // where the text shows p, posed, in its box
	r := e.absRect(tn.id)
	i := tn.indexAt(p.X-r.X, p.Y-r.Y)
	if a, b := tn.sel(); i < a || i > b || a == b {
		tn.caret, tn.anchor = i, i
		e.mark(tn.id, dirtyPaint)
	}
}

// focus drops the selection as the text loses the focus, but for a
// layer above it, as the menu of its Copy.
func (tn *textNode) focus(in bool) {
	if e := tn.e; !in && e.focused != 0 && e.layerIndex(e.focused) > e.layerIndex(tn.id) {
		return
	}
	if !in && (tn.caret != tn.anchor || tn.finger || tn.handle) {
		was := tn.handle
		tn.caret, tn.anchor, tn.finger, tn.handle = 0, 0, false, false
		if was {
			tn.selectingChanged()
		}
		tn.e.mark(tn.id, dirtyPaint)
	}
}

// selShown returns the part of the text selected, and whether the
// selection shows: the text's own while it has the focus, or that of
// the Selectable container it is in while the container has it.
func (tn *textNode) selShown() (int, int, bool) {
	e := tn.e
	if tn.selectable {
		a, b := tn.sel()
		return a, b, e.showsSelection(tn.id)
	}
	if tn.scope == 0 || !e.showsScope(tn.scope) {
		return 0, 0, false
	}
	n := utf8.RuneCountInString(e.texts[tn.id])
	return min(tn.sa, n), min(tn.sb, n), true
}

// paintText paints the selection, the runs' backgrounds, the glyphs in
// the runs' colors, and their lines: in parts, where runs have a pose.
func (tn *textNode) paintText(p *Painter, l *text.Layout, x, y float32, ts *textStyle) {
	if tn.posed = tn.posedRuns(tn.posed[:0], l, x, y); len(tn.posed) > 0 {
		tn.paintParts(p, l, x, y, ts)
		return
	}
	tn.paintAll(p, l, x, y, ts)
}

// paintAll paints the text, or the part of it painting (skips).
func (tn *textNode) paintAll(p *Painter, l *text.Layout, x, y float32, ts *textStyle) {
	// The text's background, the runs', the selection over them, and the
	// glyphs and their lines over it.
	if ts.background.IsSet() && tn.part == 0 {
		p.textBackground(l, x, y, ts.background)
	}
	if len(tn.spans) > 0 {
		tn.paintBackgrounds(p, l, x, y)
	}
	if tn.e.marks != nil {
		tn.e.marks.paint(p, tn.id, l, x, y, tn.selParts)
	}
	tn.paintSelection(p, l, x, y, ts)
	if len(tn.spans) == 0 {
		t := *ts
		t.background = style.Color{}
		p.styledText(l, x, y, &t)
		return
	}
	// The runs' colors, worked out once per paint.
	colors := tn.colors(ts)
	// Shadows under strokes, strokes under the glyphs, of the text and the
	// runs that have them, as only apps that make them link.
	p.glyphEffects(l, x, y, &glyphLook{ts: ts, tn: tn, colors: colors}, tn.shadows, tn.strokes)
	p.glyphs(l, x, y, ts.color, func(cluster int) (style.Color, bool) {
		k := tn.spanAt(cluster)
		if tn.skips(k) {
			return style.Transparent, true // painted in another part
		}
		if k >= 0 {
			return colors[k], true
		}
		return style.Color{}, false
	})
	tn.paintLines(p, l, x, y, ts, colors)
	tn.paintRing(p, x, y)
}

// paintSelection paints the selection the text shows, laid out in l
// from (x, y), in a text of ts.
func (tn *textNode) paintSelection(p *Painter, l *text.Layout, x, y float32, ts *textStyle) {
	a, b, show := tn.selShown()
	if !show || a == b {
		return
	}
	sel := ts.selectionColor()
	tn.selParts(a, b, func(a, b int) {
		for _, r := range l.Selection(a, b) {
			p.Fill(Rect{x + r.X, y + r.Y, r.W, r.H}, sel, 0)
		}
	})
}

// colors returns the colors of the runs, in a text of ts.
func (tn *textNode) colors(ts *textStyle) []style.Color {
	colors := make([]style.Color, len(tn.spans))
	for k := range tn.spans {
		colors[k] = ts.color
		if c := tn.spanStyle(k).TextColor; c.IsSet() {
			colors[k] = c
		} else if a, ok := runFade(&tn.looks[k]); ok {
			// The text's color, faded with the run.
			colors[k] = ts.color.Alpha(a)
		}
	}
	return colors
}

// paintLines paints the lines of the runs, in their colors, over their
// glyphs laid out in l from (x, y), in a text of ts.
func (tn *textNode) paintLines(p *Painter, l *text.Layout, x, y float32, ts *textStyle, colors []style.Color) {
	start := 0
	// Runs before the first fancy one draw at once; from it on, every run
	// waits for the one sweep of the glyphs that places the fancy ones.
	var decos []spanDeco
	for k := range tn.spans {
		if tn.skips(k) {
			start = tn.ends[k]
			continue
		}
		st := tn.spanStyle(k)
		// A span's own, false too, over the text's.
		under, strike := ts.underline, ts.strike
		if st.has(sa.UUnderline) {
			under = st.Underline
		}
		if st.has(sa.UStrikethrough) {
			strike = st.Strikethrough
		}
		d := st.lines(ts.lines)
		if decos == nil && d.fancy() {
			decos = make([]spanDeco, len(tn.spans))
		}
		if decos != nil {
			decos[k] = spanDeco{d: d, c: colors[k], under: under, strike: strike, start: start, fancy: d.fancy(), on: true}
		} else {
			p.decorate(l, x, y, start, tn.ends[k], colors[k], under, strike)
		}
		start = tn.ends[k]
	}
	if decos != nil {
		p.decoLines(l, x, y, tn, decos)
	}
}

// Selectable lets the text be selected with the pointer, by dragging, a
// double press (a word) or a triple press (a paragraph), or with Shift
// and the arrows, and copied with Cmd+C or the Edit menu's Copy; Cmd+A
// selects it all. Its context menu has Copy and Select All.
//
// On a container, as a column or a list, its Text and RichText
// elements share one selection, from one to the next in the order they
// were built, and Copy joins their parts with newlines (CopyData copies them otherwise). Texts in
// controls, as buttons and text inputs, keep the control's
// interaction; Unselectable keeps a text or a container out, and a
// Selectable container in it has a selection of its own. A press on a
// text gives that text the focus, which assistive technology reads; the
// selection shows while the container or one of its texts has the
// focus, and the container takes it back as that text goes. A context
// menu given to the
// container before Selectable stays its menu, which m.EditItems gives
// Copy and Select All, and keys the selection does not take go to the
// function OnKey gave it before, as a document's Copy as Markdown:
//
//	doc.OnKey(copyMarkdownKey).ContextMenu(func(m *ui.Menu) {
//		m.EditItems()
//		m.Item("Copy as Markdown").OnClick(copyMarkdown)
//	}).Selectable()
//
// On a Text, Textf or RichText alone, the selection stays within the one
// element, and goes as another element takes the focus.
func (el Element) Selectable() Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	if e.n(id).kind == kindBox {
		e.selectableBox(el, id)
		return el
	}
	if e.n(id).kind != kindText {
		return el
	}
	tn := e.textNode(id)
	if tn.selectable {
		return el
	}
	tn.selectable = true
	x := e.x(id)
	m := x.moreOf()
	m.onKey = beforeKey(tn.key, m.onKey)
	m.onFocus = chainBool(tn.focus, m.onFocus)
	e.watchActive()
	e.takeCommands()
	n := e.n(id)
	n.flags |= flagClickable
	// The text cursor, under the app's style.
	cur := style.Cursor(style.CursorText)
	n.base = e.styles.under(cur, n.base)
	e.setStyle(id, e.styles.under(cur, n.style))
	el.ContextMenu(func(m *Menu) { m.EditItems() })
	open := x.more.onMenu
	x.moreOf().onMenu = func(p Point, keys bool) {
		tn.menuAt(p, keys)
		open(p, keys)
	}
	return el
}
