package ui

import (
	"fmt"
	"math"
	"runtime"
	"strconv"
	"sync/atomic"
	"unsafe"

	"github.com/egoist/mygo/internal/reactive"
	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// Text returns an element showing text: a string, or a function, signal
// or memo giving one, which it then follows.
func Text[V StringValue](v V) Element {
	c := here()
	el := c.add(kindText)
	id, e := el.id, c.e
	if _, ok := any((*V)(nil)).(*string); ok {
		s := *(*string)(unsafe.Pointer(&v))
		if sayAgain != nil {
			if say := sayAgain(s); say != nil {
				bindText(e, id, strSrcFunc, sa.FuncPtr(say))
				return el
			}
		}
		if e.n(id).kind == kindText {
			// Fresh text node: c.add already marked parent and left id dirty
			// with tcache.ok == false. Inside a RichText, c.add turns it into
			// kindRun, which still needs setText to notify e.inline.runChanged.
			e.texts[id] = s
		} else {
			e.setText(id, s)
		}
		return el
	}
	bindTextAny(e, id, v)
	return el
}

func stringSrc(v any) (uint8, unsafe.Pointer, bool) {
	switch x := v.(type) {
	case func() string:
		return strSrcFunc, sa.FuncPtr(x), true
	case *Signal[string]:
		return strSrcSignal, unsafe.Pointer(x), true
	case *Memo[string]:
		return strSrcMemo, unsafe.Pointer(x), true
	}
	return 0, nil, false
}

func bindTextAny(e *engine, id nodeID, v any) {
	if k, p, ok := stringSrc(v); ok {
		bindText(e, id, k, p)
		return
	}
	if !bindAsync(v, func(s string) { e.setText(id, s) }) {
		s := anyString(v)
		if e.n(id).kind == kindText {
			e.texts[id] = s
		} else {
			e.setText(id, s)
		}
	}
}

const (
	strSrcFunc uint8 = iota
	strSrcSignal
	strSrcMemo
)

func readStringSrc(srcK uint8, src unsafe.Pointer) string {
	switch srcK {
	case strSrcFunc:
		return (*(*func() string)(unsafe.Pointer(&src)))()
	case strSrcSignal:
		return (*Signal[string])(src).Get()
	default:
		return (*Memo[string])(src).Get()
	}
}

type textBinding struct {
	eff   reactive.RunnerEffect
	e     *engine
	src   unsafe.Pointer
	last  string
	id    nodeID
	srcK  uint8
	wrote bool
}

func bindText(e *engine, id nodeID, srcK uint8, src unsafe.Pointer) {
	b := &textBinding{e: e, id: id, srcK: srcK, src: src}
	reactive.InitRunnerEffect(&b.eff, b)
}

func (b *textBinding) RunEffect() {
	s := readStringSrc(b.srcK, b.src)
	if b.wrote && s == b.last {
		return
	}
	u := reactive.EnterUntrack()
	defer reactive.ExitUntrack(u)
	b.e.setText(b.id, s)
	b.last, b.wrote = s, true
}

// Textf returns an element showing fmt.Sprintf(format, args...). Arguments
// that are signals or memos are read for their values, and the text
// follows them.
func Textf(format string, args ...any) Element {
	c := here()
	el := c.add(kindText)
	id, e := el.id, c.e
	reactive := false
	for _, a := range args {
		if _, ok := a.(anyReader); ok {
			reactive = true
			break
		}
	}
	if !reactive {
		e.setText(id, fmt.Sprintf(format, args...))
		return el
	}
	// Fast paths for the common single-value reactive formats ("%d", "%.2f")
	// avoid fmt.Sprintf boxing and formatter overhead on high-frequency updates.
	var read func() string
	if len(args) == 1 {
		switch format {
		case "%d":
			if r, ok := args[0].(interface{ Get() int }); ok {
				read = func() string { return strconv.Itoa(r.Get()) }
			}
		case "%.2f":
			if r, ok := args[0].(interface{ Get() float64 }); ok {
				read = func() string { return strconv.FormatFloat(r.Get(), 'f', 2, 64) }
			}
		}
	}
	if read == nil {
		// Signals and memos format as their values (fmt.Formatter), read as
		// the binding runs.
		read = func() string { return fmt.Sprintf(format, args...) }
	}
	bindText(e, id, strSrcFunc, sa.FuncPtr(read))
	return el
}

// setText changes the text of a text node.
func (e *engine) setText(id nodeID, s string) {
	n := e.n(id)
	if n.flags&flagRemoved != 0 || e.texts[id] == s && n.dirty&dirtyText == 0 && e.tcache[id].ok {
		return
	}
	if x := e.ext[id]; x != nil && x.more.content != nil && e.texts[id] != s {
		x.more.content.changeText(e, id, s)
	}
	e.texts[id] = s
	e.tcache[id].ok = false
	e.mark(id, dirtyText|dirtyLayout|dirtyPaint|dirtyAccess)
	if n.kind == kindRun {
		e.inline.runChanged(id)
	}
}

// spanSource is the widget of a text whose runs have fonts of their own:
// a RichText's.
type spanSource interface {
	// spanParams returns the runs, as text.EncodeSpans writes them.
	spanParams() string
}

// textStyle is the style a text node shows its text in: its own text
// properties, then those its ancestors set, then the theme's.
type textStyle struct {
	ts       text.Style
	color    style.Color
	align    style.Alignment
	maxLines int
	noWrap   bool
	// single keeps the text on one line, cut, with no least width in a
	// row (s.SingleLine); maxLines is then 1.
	single    bool
	lineH     float32
	underline bool
	strike    bool
	// lines are how its underlines and strikethroughs are drawn.
	lines lineDeco
	// background fills its lines (TextBackground); stroke and shadow are
	// its glyphs' (TextStroke, TextShadow).
	background style.Color
	stroke     textStroke
	shadow     textShadow
	// selection and caret are the colors of its selection and of a text
	// input's caret, unset for the theme's; placeholder that of an empty
	// input's placeholder, and caretW its caret's width, 0 for 1.
	selection, caret, placeholder style.Color
	caretW                        float32
	// balance, pretty and ellipsis are the element's own (s.Balance,
	// Pretty, Ellipsis).
	balance, pretty bool
	ellipsis        string
	// breakAll breaks its lines between any graphemes (s.BreakAll), as
	// the nearest element setting it says.
	breakAll bool
	// trim is the element's own s.TextBoxTrim, and edges the
	// s.TextBoxEdge of the nearest element setting it.
	trim  style.TextTrim
	edges style.TextEdges
}

// lineDeco is how a text draws its underlines and strikethroughs, past
// where and how the system's text stack puts them (s.WavyUnderline,
// DecorationColor…, or a Span's).
type lineDeco struct {
	wavy, dotted  bool
	color         style.Color
	thick, offset float32
	shift         float32
}

// fancy reports whether lines drawn so are drawn where the system's text
// stack places them, in a wave or dots, a color, thickness or place of
// their own, or raised with their run.
func (d *lineDeco) fancy() bool {
	return d.wavy || d.dotted || d.color.IsSet() || d.thick > 0 || d.offset != 0 || d.shift != 0
}

func (s *cstyle) hasAny(m [sa.MaskWords]uint64) bool {
	return s.set[0]&m[0]|s.set[1]&m[1]|s.set[2]&m[2] != 0
}

// textUnitsMask marks all text-related units in cstyle.set, and
// rareTextUnitsMask marks the rarer subset checked by inheritText.
var textUnitsMask = [sa.MaskWords]uint64{
	0: 1<<sa.UFont | 1<<sa.UFontFeatures | 1<<sa.UEllipsis | 1<<sa.UMaxLines |
		1<<sa.UFontSize | 1<<sa.ULineHeight | 1<<sa.ULetterSpacing | 1<<sa.UFixedLineHeight |
		1<<sa.UDecorationThickness | 1<<sa.UUnderlineOffset | 1<<sa.UBaselineShift |
		1<<sa.UTabSize | 1<<sa.UCaretWidth | 1<<sa.UTextColor | 1<<sa.UDecorationColor |
		1<<sa.UTextBackground | 1<<sa.UTextStroke | 1<<sa.UTextShadow |
		1<<sa.USelectionColor | 1<<sa.UCaretColor | 1<<sa.UPlaceholderColor |
		1<<sa.UFontWeight | 1<<sa.UTextBoxEdge | 1<<sa.UItalic | 1<<sa.UTextAlign |
		1<<sa.UNoWrap | 1<<sa.USingleLine | 1<<sa.UUnderline | 1<<sa.UStrikethrough |
		1<<sa.UWavyUnderline | 1<<sa.UDottedUnderline | 1<<sa.UBalance | 1<<sa.UPretty |
		1<<sa.UBreakAll | 1<<sa.UTextBoxTrim,
}

var rareTextUnitsMask = [sa.MaskWords]uint64{
	0: 1<<sa.UFontFeatures | 1<<sa.UDecorationThickness | 1<<sa.UUnderlineOffset |
		1<<sa.UTabSize | 1<<sa.UCaretWidth | 1<<sa.UDecorationColor |
		1<<sa.UTextBackground | 1<<sa.UTextStroke | 1<<sa.UTextShadow |
		1<<sa.USelectionColor | 1<<sa.UCaretColor | 1<<sa.UPlaceholderColor |
		1<<sa.UTextBoxEdge | 1<<sa.UWavyUnderline | 1<<sa.UDottedUnderline | 1<<sa.UBreakAll,
}

// textStyleOf returns the inherited text style of id.
func (e *engine) textStyleOf(id nodeID) textStyle {
	var out textStyle
	var fam string
	var size, lh, fixed, ls, tab float32
	var weight style.Weight
	// The nearest element whose style sets a property gives it, a zero
	// an attribute gave too: s.Italic(false) inside italics is upright.
	var italic, famSet, colorSet, alignSet, linesSet, wrapSet, lhSet, waveSet bool
	var italicSet, underSet, strikeSet, lsSet, tabSet, breakSet, edgeSet bool
	var lang, features string
	for p := id; p != 0; p = e.n(p).parent {
		if lang == "" {
			if x := e.ext[p]; x != nil {
				lang = x.acc.lang
			}
		}
		pn := e.n(p)
		if pn.rstyle == 0 && pn.flags&flagMoving == 0 {
			continue
		}
		// What it paints: a TextColor transition's color on the way.
		s := e.paintStyle(p)
		if !s.hasAny(textUnitsMask) && !s.TextColor.IsSet() {
			continue
		}
		if !famSet && s.Font != "" {
			fam, famSet = s.Font, true
		}
		if size == 0 {
			size = s.FontSize
		}
		if weight == 0 {
			weight = s.FontWeight
		}
		if !italicSet && s.has(sa.UItalic) {
			italic, italicSet = s.Italic, true
		}
		if !colorSet && s.TextColor.IsSet() {
			out.color, colorSet = s.TextColor, true
		}
		if !lhSet && (s.LineHeight != 0 || s.FixedLineHeight != 0) {
			lh, fixed, lhSet = s.LineHeight, s.FixedLineHeight, true
		}
		if !lsSet && s.has(sa.ULetterSpacing) {
			ls, lsSet = s.LetterSpacing, true
		}
		if !alignSet && s.TextAlign != 0 {
			out.align, alignSet = s.TextAlign, true
		}
		if p == id {
			if !linesSet && s.SingleLine {
				out.maxLines, out.single, linesSet = 1, true, true
				if !s.has(sa.UNoWrap) {
					// Cut on its line, whatever NoWrap it inherits.
					wrapSet = true
				}
			}
			if !linesSet && s.MaxLines != 0 {
				out.maxLines, linesSet = s.MaxLines, true
			}
			out.balance, out.pretty, out.ellipsis = s.Balance, s.Pretty, s.Ellipsis
			out.trim = s.TextBoxTrim
		}
		if !underSet && s.has(sa.UUnderline) {
			out.underline, underSet = s.Underline, true
		}
		if !strikeSet && s.has(sa.UStrikethrough) {
			out.strike, strikeSet = s.Strikethrough, true
		}
		if !wrapSet && s.has(sa.UNoWrap) {
			out.noWrap, wrapSet = s.NoWrap, true
		}
		if s.hasAny(rareTextUnitsMask) {
			e.inheritText(&out, s, &waveSet)
			if !underSet && (s.WavyUnderline || s.DottedUnderline) {
				// A wavy or dotted line is an underline.
				out.underline, underSet = true, true
			}
			if features == "" {
				features = s.FontFeatures
			}
			if !tabSet && s.has(sa.UTabSize) {
				tab, tabSet = s.TabSize, true
			}
			if !breakSet && s.has(sa.UBreakAll) {
				out.breakAll, breakSet = s.BreakAll, true
			}
			if !edgeSet && s.has(sa.UTextBoxEdge) {
				out.edges, edgeSet = s.TextBoxEdge, true
			}
		}
	}
	if lang == "" && e.langs {
		lang = e.openerLang(id)
	}
	if fam == "" || size == 0 {
		t := e.themeOf(id)
		if fam == "" {
			fam = t.Font
		}
		if size == 0 {
			size = t.FontSize
		}
	}
	if !colorSet {
		out.color = style.Palette.Text
	}
	if fixed > 0 {
		lh = fixed / size
	}
	if tab > 0 && !e.tabsUsed {
		e.tabsUsed = true
		e.text.UseTabSize()
	}
	out.ts = text.Style{Family: fam, Size: size, Weight: int(weight), Italic: italic, LineHeight: lh, LetterSpacing: ls, Lang: lang,
		Features: features, TabSize: tab, ExactLineHeight: fixed > 0} // whatever fonts its runs fall back to (#2016)
	out.lineH = lh
	return out
}

// inheritText takes the rarer text properties of s that out has not
// taken from an element nearer the text.
func (e *engine) inheritText(out *textStyle, s *cstyle, waveSet *bool) {
	if !*waveSet && (s.has(sa.UWavyUnderline) || s.has(sa.UDottedUnderline)) {
		out.lines.wavy, out.lines.dotted, *waveSet = s.WavyUnderline, s.DottedUnderline, true
	}
	if !out.lines.color.IsSet() {
		out.lines.color = s.DecorationColor
	}
	if out.lines.thick == 0 {
		out.lines.thick = s.DecorationThickness
	}
	if out.lines.offset == 0 {
		out.lines.offset = s.UnderlineOffset
	}
	if !out.background.IsSet() {
		out.background = s.TextBackground
	}
	if out.stroke == (textStroke{}) {
		out.stroke = s.TextStroke
	}
	if out.shadow == (textShadow{}) {
		out.shadow = s.TextShadow
	}
	if !out.selection.IsSet() {
		out.selection = s.SelectionColor
	}
	if !out.caret.IsSet() {
		out.caret = s.CaretColor
	}
	if !out.placeholder.IsSet() {
		out.placeholder = s.PlaceholderColor
	}
	if out.caretW == 0 {
		out.caretW = s.CaretWidth
	}
}

// bumpTextStyle advances textStyleGen so cached text styles are re-resolved.
func (e *engine) bumpTextStyle() {
	e.textStyleGen++
	if e.textStyleGen == 0 {
		e.textStyleGen = 1
	}
}

// setLanguage has the texts naming no language of their own shaped in
// tag (text.System.SetLanguage) from the next frame. The shaping a text
// keeps to break its lines again (shape) is the old language's glyphs,
// as Japanese's 直 for Chinese's: it goes too.
func (e *engine) setLanguage(tag string) {
	e.text.SetLanguage(tag)
	e.changed(e.localeSig)
	e.tellLanguage(tag)
	e.shapeAnew()
}

// shapeAnew has the next frame shape, lay out and draw every text anew,
// as the fonts they draw in may be others.
func (e *engine) shapeAnew() {
	e.bumpTextStyle()
	clear(e.tcache)
	e.markAll(dirtyText | dirtyLayout | dirtyPaint)
}

var singleTextRejectMask = [sa.MaskWords]uint64{
	0: 1<<sa.UWidth | 1<<sa.UHeight | 1<<sa.UMinWidth | 1<<sa.UMinHeight | 1<<sa.UMaxWidth,
	1: 1<<(sa.UMaxHeight-64) |
		1<<(sa.UMarginTop-64) | 1<<(sa.UMarginRight-64) | 1<<(sa.UMarginBottom-64) | 1<<(sa.UMarginLeft-64) | 1<<(sa.UMarginFlags-64) |
		1<<(sa.UGrow-64) | 1<<(sa.UNoShrink-64) | 1<<(sa.UBasis-64) | 1<<(sa.UShrink-64) |
		1<<(sa.UAspectRatio-64) | 1<<(sa.UAlignSelf-64) | 1<<(sa.UPosition-64) |
		1<<(sa.UTop-64) | 1<<(sa.URight-64) | 1<<(sa.UBottom-64) | 1<<(sa.ULeft-64) |
		1<<(sa.UStart-64) | 1<<(sa.UEnd-64) | 1<<(sa.UAttach-64),
	2: 1 << (sa.UCollapse - 128),
}

//go:noinline
func (tc *textCache) fits(width float32) bool {
	return tc.ok && tc.l != nil && (tc.width == width || sameUnwrapped(tc.l) || tc.l.Width <= width && tc.l.Lines != nil && !tc.l.Truncated && len(tc.l.Lines) <= 1 && atLeft(tc.l))
}

//go:noinline
func (e *engine) layoutHeight(id nodeID, tl *text.Layout) float32 {
	if len(tl.Lines) == 0 {
		_, _, lh := e.text.Metrics(e.textStyleOf(id).ts)
		return lh
	}
	return tl.Height
}

//go:noinline
func sameTextKey(a, b *text.Params) bool {
	return a.Text == b.Text && a.Style == b.Style && a.Spans == b.Spans && a.RTL == b.RTL
}

//go:noinline
func (e *engine) shapeOwned(tc *textCache, p *text.Params, width float32, tsGen uint32, color style.Color, plain bool) *text.Layout {
	owned := tc.l
	if !tc.owned || owned == nil {
		owned = &text.Layout{}
		if tc.l != nil && tc.l.Params.Text == p.Text && len(tc.l.Runes) > 0 {
			owned.Params.Text = tc.l.Params.Text
			owned.Runes = make([]rune, len(tc.l.Runes))
			copy(owned.Runes, tc.l.Runes)
		}
	}
	e.text.LayoutInto(owned, *p)
	e.stats.Shaped++
	*tc = textCache{l: owned, width: width, tsGen: tsGen, color: color, ok: true, owned: true, plain: plain}
	return owned
}

// shape returns the layout of a text node at width (inf for none). A
// layout on one line at its left, whole, is the same at any width it
// fits, wider or narrower than the one it was laid out at.
func (e *engine) shape(id nodeID, width float32) *text.Layout {
	if e.inline != nil {
		if e.n(id).first != 0 {
			// Its children, as objects in its lines.
			e.inline.fit(id, width)
		} else if x := e.ext[id]; x != nil && x.more.inline != nil {
			x.more.inline = nil
			e.tcache[id].ok = false
		}
	}
	tc := &e.tcache[id]
	if tc.fits(width) {
		return tc.l
	}
	if tc.owned && tc.l != nil && tc.tsGen == e.textStyleGen && !e.themed && e.motion == nil && e.ext[id] == nil && e.n(id).first == 0 {
		p := tc.l.Params
		p.Text = e.texts[id]
		if width < inf {
			p.Width = max(width, 0.01)
		} else {
			p.Width = 0
		}
		e.text.LayoutInto(tc.l, p)
		e.stats.Shaped++
		tc.width, tc.ok = width, true
		return tc.l
	}
	p, ts := e.textParams(id, width)
	var tsGen uint32
	var plain bool
	if !e.themed && e.motion == nil && e.ext[id] == nil && e.n(id).first == 0 {
		tsGen = e.textStyleGen
		plain = ts.plain() && !ts.underline && !ts.strike && ts.maxLines == 0
	}
	canOwn := e.n(id).first == 0
	if canOwn {
		if x := e.ext[id]; x != nil && x.more.content != nil {
			canOwn = false
		}
	}
	sameKey := tc.l != nil && sameTextKey(&tc.l.Params, &p)
	if canOwn && tc.l != nil && (tc.owned || tc.l.Params.Text != p.Text || (sameKey && tc.l.Params.Width != p.Width && p.Width > 0 && !p.NoWrap)) {
		// Changing text or repeatedly rewrapping paragraph: switch this node
		// to a private Layout reused in place to avoid churning the shared cache.
		return e.shapeOwned(tc, &p, width, tsGen, ts.color, plain)
	}
	var prev *text.Layout
	if !tc.owned && (sameKey || runtime.GOOS == "windows" && tc.l != nil && len(tc.l.Lines) >= 5 && p.Spans != "" && len(p.Text) > len(tc.l.Params.Text)) {
		// Reuse a previous layout when wrapping changes or a long
		// styled paragraph grows.
		prev = tc.l
	}
	l := e.text.LayoutFrom(prev, p)
	e.stats.Shaped++
	*tc = textCache{l: l, width: width, tsGen: tsGen, color: ts.color, ok: true, plain: plain}
	return l
}

// textHeight returns the height of text node id at width, counting wrapped
// lines from cached whole-paragraph shaping without building glyphs when
// possible (off-screen paragraphs in a resizing document).
func (e *engine) textHeight(id nodeID, width float32) float32 {
	if e.inline != nil && e.n(id).first != 0 {
		return e.layoutHeight(id, e.shape(id, width))
	}
	tc := &e.tcache[id]
	if tc.fits(width) {
		return e.layoutHeight(id, tc.l)
	}
	if tc.l != nil && width < inf {
		p, _ := e.textParams(id, width)
		if sameTextKey(&tc.l.Params, &p) {
			if h, ok := e.text.MeasureHeight(tc.l, p); ok {
				return h
			}
		}
	}
	return e.layoutHeight(id, e.shape(id, width))
}

// textWidest returns the width of the widest word of text id, which it
// lays out no narrower than in a row (minWidth), rather than break a word:
// one MaxLines cuts too, as its words wrap before it is cut.
func (e *engine) textWidest(id nodeID) float32 {
	p, _ := e.textParams(id, 0.01)
	p.MaxLines, p.Ellipsis, p.TruncateMiddle, p.TruncateStart = 0, "", false, false
	key := widestWord{text: p.Text, spans: p.Spans, style: p.Style, breakAll: p.BreakAll}
	if m, ok := e.widest[id]; ok && m.text == key.text && m.spans == key.spans && m.style == key.style && m.breakAll == key.breakAll {
		return m.w
	}
	p.NoBreakWords, p.Balance, p.Pretty = true, false, false
	tc := &e.tcache[id]
	sameKey := tc.l != nil && sameTextKey(&tc.l.Params, &p)
	if !p.BreakAll && sameKey && !p.RTL && p.Spans == "" && !p.KeepSpaces &&
		tc.l.Params.Width == 0 && !tc.l.Truncated && !tc.l.Params.KeepSpaces {
		if w, ok := widestPlainASCII(tc.l); ok {
			return w
		}
	}
	var prev *text.Layout
	if sameKey && !tc.owned {
		prev = tc.l
	}
	l := e.text.LayoutFrom(prev, p)
	key.w = l.Width
	if e.widest == nil {
		e.widest = map[nodeID]widestWord{}
	}
	e.widest[id] = key
	return key.w
}

// widestWord is the width w of the widest word of a text, laid out with
// style and spans.
type widestWord struct {
	text, spans string
	style       text.Style
	breakAll    bool
	w           float32
}

// widestPlainASCII returns the width of the widest word of l, an unwrapped
// single-line layout of plain ASCII words separated by single spaces, without
// shaping again. Returns ok=false for anything that could break inside a word
// or differ from the text engine's NoBreakWords layout.
func widestPlainASCII(l *text.Layout) (float32, bool) {
	if len(l.Lines) != 1 || len(l.Runes) == 0 {
		return 0, false
	}
	runes := l.Runes
	glyphs := l.Lines[0].Glyphs
	if len(glyphs) != len(runes) || runes[0] == ' ' {
		return 0, false
	}
	n := len(runes)
	var maxW float32
	for i := 0; i < n; {
		start := i
		for i < n && runes[i] != ' ' {
			r := runes[i]
			if r < 0x20 || r > 0x7E || glyphs[i].Cluster != i {
				return 0, false
			}
			i++
		}
		// Match internal/text's plainWord for ASCII: optional opening brackets/quotes,
		// letters/digits/apostrophes, optional closing punctuation.
		a, b := start, i
		for a < b && (runes[a] == '(' || runes[a] == '[' || runes[a] == '{' || runes[a] == '"' || runes[a] == '\'') {
			a++
		}
		for b > a {
			switch runes[b-1] {
			case '.', ',', ';', ':', '!', '?', ')', ']', '}', '"', '\'':
				b--
				continue
			}
			break
		}
		if a == b {
			return 0, false
		}
		for _, r := range runes[a:b] {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '\'') {
				return 0, false
			}
		}
		if w := glyphs[i-1].X + glyphs[i-1].Advance - glyphs[start].X; w > maxW {
			maxW = w
		}
		if i < n {
			if glyphs[i].Cluster != i {
				return 0, false
			}
			i++
			if i < n && runes[i] == ' ' {
				return 0, false
			}
		}
	}
	return maxW, true
}

// textParams returns the parameters of the layout of text id at width,
// and its text style.
func (e *engine) textParams(id nodeID, width float32) (text.Params, textStyle) {
	ts := e.textStyleOf(id)
	p := text.Params{Text: e.texts[id], Style: ts.ts, NoWrap: ts.noWrap, MaxLines: ts.maxLines,
		Balance: ts.balance, Pretty: ts.pretty, Ellipsis: ts.ellipsis, BreakAll: ts.breakAll}
	if p.Pretty && !e.prettyUsed {
		e.prettyUsed = true
		e.text.UsePretty()
	}
	p.BreakAll = e.breakAll(p.BreakAll)
	if textBoxTrim(&p, ts.trim, ts.edges) && !e.trimUsed {
		e.trimUsed = useTextBoxTrim(e.text)
	}
	if x := e.ext[id]; x != nil {
		if s, ok := x.widget.(spanSource); ok {
			p.Spans = s.spanParams()
		}
		if x.more.inline != nil {
			p.Text, p.Spans = x.more.inline.text, x.more.inline.spans
		}
		p.TruncateMiddle, p.TruncateStart = x.more.textCut&cutMiddle != 0, x.more.textCut&cutStart != 0
		p.KeepSpaces = x.more.textCut&keepSpaces != 0
	}
	if width < inf {
		// No room is a width, the narrowest: a layout's 0 is none.
		p.Width = max(width, 0.01)
	}
	// Right to left, Start is the right of the element whatever its text
	// reads, as in CSS, AppKit and GTK; left to right, a paragraph starts
	// where its text does.
	p.RTL = e.rtlAt(id)
	p.Align = textAlign(ts.align, p.RTL)
	return p, ts
}

// uses is told by attributes as they are decoded (sa.Uses).
type uses struct{}

func init() { sa.Uses = uses{} }

// useBreakAll is System.UseBreakAll once an s.BreakAll was made on: an
// app that makes none links no breaking of lines between any graphemes.
var useBreakAll atomic.Pointer[func(*text.System)]

// breakAll returns on, turning breaking lines between any graphemes on in
// the window's text system the first time.
func (e *engine) breakAll(on bool) bool {
	if on && !e.breakAllUsed {
		if use := useBreakAll.Load(); use != nil {
			e.breakAllUsed = true
			(*use)(e.text)
		}
	}
	return on
}

func (uses) BreakAll() {
	if useBreakAll.Load() == nil {
		use := (*text.System).UseBreakAll
		useBreakAll.Store(&use)
	}
}

// useTextBoxTrimIn is System.UseTextBoxTrim once an s.TextBoxTrim was
// made trimming: an app that makes none links no trimming.
var useTextBoxTrimIn atomic.Pointer[func(*text.System)]

func (uses) TextBoxTrim() {
	if useTextBoxTrimIn.Load() == nil {
		use := (*text.System).UseTextBoxTrim
		useTextBoxTrimIn.Store(&use)
	}
}

// useTextBoxTrim turns trimming on in sys, reporting whether it could:
// not before an s.TextBoxTrim was made.
func useTextBoxTrim(sys *text.System) bool {
	if use := useTextBoxTrimIn.Load(); use != nil {
		(*use)(sys)
		return true
	}
	return false
}

// textBoxTrim sets the trim of p as trim and edges say (s.TextBoxTrim,
// s.TextBoxEdge), reporting whether it trims.
func textBoxTrim(p *text.Params, trim style.TextTrim, edges style.TextEdges) bool {
	p.TrimStart = trim == style.TrimStart || trim == style.TrimBoth
	p.TrimEnd = trim == style.TrimEnd || trim == style.TrimBoth
	if !p.TrimStart && !p.TrimEnd {
		return false
	}
	p.Over, p.Under = textEdge(edges.Over), textEdge(edges.Under)
	return true
}

// textEdge returns the text package's edge of e, EdgeText for none.
func textEdge(e style.TextEdge) text.Edge {
	switch e {
	case style.EdgeCap:
		return text.EdgeCap
	case style.EdgeEx:
		return text.EdgeEx
	case style.EdgeAlphabetic:
		return text.EdgeAlphabetic
	case style.EdgeIdeographic:
		return text.EdgeIdeographic
	}
	return text.EdgeText
}

// textAlign returns where a text aligned a lays out its lines, in an
// element laid out right to left or not.
func textAlign(a style.Alignment, rtl bool) text.Align {
	switch {
	case a == style.Center:
		return text.Center
	case a == style.End && rtl:
		return text.Left
	case a == style.End:
		return text.End
	case rtl:
		return text.Right
	}
	return text.Start
}

// sameUnwrapped reports whether l, which wraps no line, lays out the
// same at any width: cut nowhere, and its lines at the left of a box
// wider than them all, so that they do not follow its width, as lines
// centered, at its end or right to left do.
func sameUnwrapped(l *text.Layout) bool {
	p := &l.Params
	return p.NoWrap && p.MaxLines == 0 && p.Width > l.Width && atLeft(l)
}

// atLeft reports whether the lines of l are aligned to its left: a
// layout that fits a narrower or a wider width lays out the same there,
// but for lines aligned elsewhere, centered, at the end or right to
// left, which follow the width. (Where they are says nothing of it in a
// layout of no width, where the widest line is at the left whatever its
// alignment.)
func atLeft(l *text.Layout) bool {
	for i := range l.Lines {
		switch l.Params.Align {
		case text.Left:
		case text.Start:
			if l.Lines[i].RTL {
				return false
			}
		case text.End:
			// A line right to left ends at the left.
			if !l.Lines[i].RTL {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// lineHeight returns the height of a line of the theme's text, rounded up
// to a whole DIP.
func lineHeight(e *engine) float32 {
	_, _, lh := e.text.Metrics(text.Style{Family: e.theme.Font, Size: e.theme.FontSize})
	return float32(math.Ceil(float64(lh)))
}
