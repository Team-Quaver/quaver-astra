package editor

import (
	"hash/maphash"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The sides of a diff viewer, of options.diffSide.
const (
	diffNewSide = 1 + iota
	diffOldSide
)

// options are a code editor's options for a frame, from a
// State or a DiffState.
type options struct {
	// diffSide is the side of a diff viewer the editor shows, which
	// names it.
	diffSide            int8
	readOnly            bool
	font                Font
	lineHeight          float32
	tabSize             int
	indent              IndentStyle
	wrap                bool
	wrapIndent          WrapIndent
	wrapColumn          int
	textAlign           style.Alignment
	lineNumbers         LineNumbers
	whitespace          Whitespace
	noInvisibles        bool
	wrapGuides          []int
	indentGuides        bool
	stickyScroll        bool
	scrollPastEnd       bool
	scrollMargin        int
	autoClose           bool
	noCommentAtEnd      bool
	folding             bool
	keepFoldMarkers     bool
	activeLine          bool
	bracketColors       bool // the brackets colored by their depth
	cursorShape         CursorShape
	smoothCaret         bool
	fitContent          bool
	placeholder         string
	label               string
	theme               *Theme
	bindings            []Binding
	multiCursorModifier ui.Modifiers
	gutterMarks         []GutterMark
	outerMarks          []GutterMark // marks of lines a diff shows beside the text: they size the icon column too
	backgrounds         []LineBackground
	textBgs             []TextBackground
	semantic            []SemanticToken
	diffBase            *Buffer
	changeColumn        bool
	onCompletion        func(CompletionRequest)
	onHover             func(HoverRequest)
	onDefinition        func(int)
	onGutterClick       func(int)
	markColumn          bool
	markHint            GutterMark
	onMarkClick         func(int)
	contextMenu         func(m *ui.Menu)
	onInput             func(InputEvent) bool
	noInputMethod       bool
	// The parts' render functions, nil for the editor's own.
	renderFindBar     func(ui.Element, *FindBar)
	renderGoToLine    func(ui.Element, *GoToLineBar)
	renderCompletions func(ui.Element, *CompletionMenu)
	renderHover       func(ui.Element, *HoverCard)
	// decor shows a diff in the editor.
	decor decor
	// noScrollbar draws no vertical scroll bar, as the old side of a split
	// diff, whose sides share the new one's, though it keeps its room.
	// noScrollbarCarets draws no marks of the carets along the vertical
	// bar (NoScrollbarCarets).
	noScrollbar, noScrollbarCarets bool
	// keepScrollbars shows the thumbs with the pointer away, and
	// hideScrollbars shows no bars, nor keeps their room (KeepScrollbars,
	// NoScrollbars). scrollbar is how the bars look (Scrollbar).
	keepScrollbars, hideScrollbars bool
	scrollbar                      ScrollbarStyle
	scrollMarks                    []ScrollMark
	// minDigits is how many digits the gutter has room for at least.
	minDigits int
	// gutterPad is the space after the gutter: zero uses the default,
	// a negative value none.
	gutterPad float32
	// sharedScroll scrolls the sides of a split diff together.
	sharedScroll *sharedScroll
	// signs leaves room for a diff's + and - before the text.
	signs bool
	// hoverDelay and noPointerHover are State's HoverDelay and
	// NoPointerHover.
	hoverDelay     time.Duration
	noPointerHover bool
	// noDefinitionClick and noDefinitionLink are State's
	// NoDefinitionClick and NoDefinitionLink.
	noDefinitionClick, noDefinitionLink bool
	// noCaretFind is DiffState's NoCaretFind.
	noCaretFind bool
}

// sharedScroll is the vertical scroll several editors share: the sides of
// a split diff scroll together, by the same distance. A side shorter than
// the other, as the unaligned layout's, scrolls past its end through a
// transparent tail.
type sharedScroll struct {
	y   float64
	eds []*editor
}

func (s *sharedScroll) setX(x float32) {
	for _, ed := range s.eds {
		if to := max(0, min(x, ed.maxScrollX())); to != ed.scrollX {
			ed.scrollX = to
			ed.update()
		}
	}
}

// scrollMax is how far the editors scroll: as far as the one that
// scrolls the furthest does.
func (s *sharedScroll) scrollMax() float64 {
	m := 0.0
	for _, ed := range s.eds {
		m = max(m, ed.naturalScrollMax())
	}
	return m
}

func (s *sharedScroll) set(y float64) {
	m := s.scrollMax()
	s.y = max(0, min(y, m))
	for _, ed := range s.eds {
		if ed.scrollY != s.y {
			ed.scrollY = s.y
			ed.update()
		}
	}
}

// scroll scrolls to y as the user asks, dropping every side's pending
// reveal when it moves, as setScroll does. The frame calls set alone,
// between the reveals it does.
func (s *sharedScroll) scroll(y float64) {
	before := s.y
	s.set(y)
	if s.y != before {
		for _, side := range s.eds {
			side.reveal = revealNone
		}
	}
}

// decor shows a diff in an editor: the colors of lines and their
// gutters, the words changed, the numbers of lines, and blocks.
type decor interface {
	lineStyle(line int) lineLook
	words(line int) []diffRange
	number(line int) int
	paintBlock(p *ui.Painter, ed *editor, b *block, r ui.Rect, top float64)
	blockInput(ed *editor, b *block, ev InputEvent, r ui.Rect) bool
}

type lineLook struct {
	bg, gutter, number style.Color
	bar                style.Color
	stripes            bool   // the bar is striped, as deletions' are
	sign               string // "+" or "-" in classic indicators
	// edgeTop and edgeBottom are lines across the line, where the other
	// side has lines the side lacks, as of an IDE's diff (unaligned).
	edgeTop, edgeBottom style.Color
}

// diffRange is a range of a line's bytes a diff highlights.
type diffRange struct{ start, end int }

// fold hides the lines after start up to end.
type fold struct{ start, end int }

// editor is a code editor: a view of a buffer with selections, the input
// that edits it, and its overlays.
type editor struct {
	view  view
	o     options
	theme *Theme
	// barStyle is how the editor's scroll bars look, its Scrollbar with
	// the theme's zero fields filled in.
	barStyle ScrollbarStyle
	// texts are MyGo's strings in the window's language, as of the last
	// frame.
	texts l10n.Messages
	// step is what the command running calls the step of undo its edits
	// make, as l10n's undoStep selects it (naming); "" for typing.
	step string

	sels   []sel
	nextID int
	// caretGlide is the paint state for SmoothCaret, made on first use.
	caretGlide *caretGlide
	// gesture is the press dragging a selection.
	gesture gesture
	// addAbove is the stack of selections Add Selection Above and Below
	// made, as Zed's, to take them back going the other way.
	addStack []int
	addDir   int
	// selUndo and selRedo are the selections Undo Selection takes back.
	selUndo, selRedo [][]sel
	folds            []fold
	// foldSnapshot and foldHidden cache merged fold spans by value, so
	// every mutation path, including an edit in place, is observed.
	foldSnapshot []fold
	foldHidden   []lineSpan
	// hiddenScratch is separate: hiddenLines appends replacement and
	// diff spans and merges them in place, without changing foldHidden.
	hiddenScratch []lineSpan
	marked        []ui.TextInputRange // the composition, in bytes per selection
	markedActive  bool
	autoclosed    []autoclose

	scrollY    float64
	scrollX    float32
	unclampedX float32
	// paintedW is how wide the content was as the last frame painted it
	// (contentWidth).
	paintedW   float32
	anchorLine int
	anchorOff  float64
	// anchorRows keeps visible text fixed when a partly visible app block
	// above it changes height. Otherwise the anchor is the line's top.
	anchorRows  bool
	reveal      reveal
	keepScrollX bool
	// revealAt is the offset of the text to bring into view, -1 for none:
	// a find bar's match or a go to line, in a viewer as high as its
	// lines, which has no scroll of its own. revealed is the offset asked
	// for last, so that the same one is not asked again: the user may
	// scroll away from it.
	revealAt, revealed int
	r                  ui.Rect // the element's box of the last frame, in the window
	// laidW is the width the editor was laid out at last, which an editor
	// as high as its content lays out at again as it builds: the element's,
	// or the half of a split diff's its row's Draw gives it while the
	// element itself, out of view, does not paint.
	laidW   float32
	gutterW float32
	textX   float32
	viewH   float32
	// builtViewH is the viewH the view was last built with, which a
	// frame laying the editor out at another height builds it again for
	// (ViewportHeight).
	builtViewH float32
	// hbarY is the top of the horizontal scroll bar, at the bottom of the
	// part of the editor the window showed last frame.
	hbarY float32
	shown [2]int // the first and last lines the last frame showed
	// accessLinesFn is accessLines, made once rather than every frame.
	accessLinesFn func(add func(ui.AccessChild))
	// shownY is the part of the content the window showed as it was last
	// placed, and pad the height of the view it showed in, for an editor
	// as high as its content.
	shownY [2]float64
	pad    float64
	// paintingLine is the line whose row paints, and repaintLines those
	// whose rows paint again in the next frame, as a diff's deleted lines
	// that its highlighter has yet to finish.
	paintingLine int
	repaintLines []int
	// changes is bumped as the text or the selections change, for the
	// bindings reading them (track), made as one does; changedKey is what
	// it was bumped for.
	changes    *reactive.Signal[uint64]
	changedKey uint64
	// scrollChanges is bumped when the scroll offsets or visible line range
	// change, for bindings reading ScrollY, ScrollX, MaxScrollX or
	// VisibleLines (trackScroll), made as one does; scrollKey is what it
	// was bumped for. Kept separate from changes so scrolling does not run
	// bindings that only follow text or selections.
	scrollChanges *reactive.Signal[uint64]
	scrollKey     scrollSnapshot
	focused       bool // the editor and its window have the keyboard
	blinkStart    time.Time
	// The retained view (mount.go): the window's context, the State, the
	// editor's element, its overlay of carets and scroll bars, the rows of
	// the lines in view and the layout that placed them last, what the
	// overlay and the element painted last, and the frame they read.
	c    *ui.Context
	st   *State
	opts func() options
	// beforePlace and afterPlace are a diff's, around its side's Place.
	beforePlace func(w, h float32)
	afterPlace  func()
	// beforeParts is a diff's, as its side's parts follow its state.
	beforeParts func()
	// minimaps are the minimaps mounted of the editor.
	minimaps []*minimap
	// sticky are the scope headers pinned to the top of the view, the
	// outermost first (stickyLines).
	sticky []int
	// barsIn holds the bars in place of the editor's element: a diff's
	// box over its side, above what it shows over its lines.
	barsIn    ui.Element
	barsLater bool
	// focusHook hears the editor take the focus and lose it: a diff's.
	focusHook      func(on bool)
	uiTheme        *ui.Theme
	windowTheme    *ui.Theme // the window's as followOptions saw it last
	root, content  ui.Element
	lines, elemBox ui.Element
	overlay        ui.Element
	rows           map[int]*rowNode
	// coming and free are a frame's lines coming into view and rows
	// leaving it, kept for the next.
	coming         []int
	free           []*rowNode
	pass           int
	frame          frame
	overlayPainted uint64
	bgPainted      uint64
	hash           *hasher
	// lookGen counts the changes of how everything looks, as the theme's.
	lookGen int
	// themeOpt is the State's Theme the editor's colors were resolved
	// of, and optsKey the options' key (optionsKey).
	themeOpt *Theme
	optsKey  uint64
	// rowX is the left of the row painting.
	rowX    float32
	unwatch func()
	// mounts counts the editor's mounts: a cleanup leaves the editor to
	// a mount made after its own (detach).
	mounts int
	// caretsOn says the carets show, as they blink; blinkGen counts the
	// blinks started, blinkCancel stops the one running; noCursor is
	// whether the options last said CursorNone.
	caretsOn    bool
	noCursor    bool
	blinkGen    int
	blinkCancel func()
	laterSet    bool
	nextSet     bool
	// autoAt is when a drag held past the edges last scrolled.
	autoAt    time.Time
	chord     *Binding
	pointer   ui.Point
	pointerIn bool
	hoverLine int
	// markTip is the tooltip of the gutter mark under the pointer, and
	// markTipAt the box its anchor covers (placeMarkTip).
	markTip   string
	markTipAt ui.Rect
	// blinkAgain starts the caret's blink at the next frame, shown first,
	// after the carets moved: the app may move them between frames, long
	// after the last frame's time.
	blinkAgain bool
	// region is the part of the editor under the pointer, which its
	// cursor and the scroll bars' highlight show.
	region region
	// link is the word under the pointer that Cmd+click would go to the
	// definition of, which shows as a link while Cmd is held; none when
	// its ends are equal.
	link       [2]int
	scrollbar  scrollbarDrag
	frameNow   time.Time
	needsBuild bool
	// stale tells that an edit found the buffer edited since the editor
	// followed it, for its command to run again (retry).
	stale bool

	refocus        bool
	wholeWord      bool
	larged         []sel
	toggledWrap    bool
	toggledNumbers bool
	suggestion     string

	find     finder
	goTo     goToLine
	complete completions
	snippet  *snippetSession
	hover    hover
	popup    popup
	diags    []Diagnostic
	gitDiff  *gitDiff
	brackets bracketCache
	// indent is the indentation DetectIndent read of the text, kept until
	// the text is set again (indentSets of indentBuf) or its language
	// changes (indentLang), which is the word on a tie.
	indent      Indentation
	indentSets  uint64
	indentBuf   *Buffer
	indentLang  *Language
	indentKnown bool

	// elems are the elements of the app's replacements and blocks in
	// view, by what they show (elements.go).
	elems map[elemKey]*elemNode
	// owner is what the view was made in, which those elements' owners
	// are made under.
	owner *reactive.Owner
	// parts are the signals and elements of the parts (parts.go), and
	// what of the completions they show, and the theme they show it in.
	parts            parts
	partsTheme       Theme
	partsCompVersion uint64
	partsCompPrefix  string
	partsCompN       int
}

// lastClip is what an editor last copied, which pasting its text in any
// editor takes the pieces and lines of, as Zed keeps them with the
// clipboard's text. It keeps the text's length and hash, not the text,
// as Zed's clipboard on macOS does, so a large copy isn't held twice
// for as long as nothing else is copied. Editors build on the main
// thread.
var lastClip clipboard

var clipSeed = maphash.MakeSeed()

type clipboard struct {
	size   int    // the text's length
	sum    uint64 // its hash, with clipSeed
	pieces []int  // the pieces' lengths
	lines  []bool // pieces copied as whole lines
}

// holds reports whether text is what was copied.
func (c *clipboard) holds(text string) bool {
	return c.pieces != nil && len(text) == c.size && maphash.String(clipSeed, text) == c.sum
}

// split cuts the text c holds into its pieces, which a newline joins
// after each piece that isn't whole lines.
func (c *clipboard) split(text string) []string {
	pieces := make([]string, len(c.pieces))
	for i, n := range c.pieces {
		if i > 0 && !c.lines[i-1] {
			text = text[1:]
		}
		pieces[i], text = text[:n], text[n:]
	}
	return pieces
}

type autoclose struct {
	sel   int // the selection's id
	at    int // the offset of the closing text
	close string
}

// reveal asks the next frame to scroll the newest caret into view.
type reveal uint8

const (
	revealNone   reveal = iota
	revealFit           // as little as shows it, with a margin
	revealCenter        // centered
	revealTop
)

type gesture struct {
	active   bool
	mode     int // 0 characters, 1 words, 2 lines, 3 columns
	origin   sel
	add      bool // added to the selections, which keep the others
	others   []sel
	colStart ui.Point
	// drag, set by startDrag, takes the drag's points in place of the
	// text's selection.
	drag func(cx float32, cy float64)
}

// barStyle returns how the editor's scroll bars look, in its style s
// and the theme t. The editor's bar has always been 10 DIPs wide; its
// style, or the theme's, may say otherwise, and the theme fills in the
// rest.
func barStyle(s ScrollbarStyle, t *ui.Theme) ScrollbarStyle {
	if s.TrackWidth == 0 && (t == nil || t.ScrollbarStyle.TrackWidth == 0) {
		s.TrackWidth = scrollbarWidth
	}
	return s.Resolve(t)
}

// init sets up the editor for a frame.
func (ed *editor) init(buf *Buffer, o options, t *ui.Theme) {
	ed.o = o
	ed.barStyle = barStyle(o.scrollbar, t)
	ed.uiTheme = t
	if o.hideScrollbars {
		// Bars taken away while a thumb is dragged let it go, rather than
		// scroll on under the pointer (NoScrollbars).
		ed.scrollbar = scrollbarDrag{}
	}
	ed.theme = o.theme.resolve(t)
	ed.view.setTheme(ed.theme)
	ed.view.readOnly = o.readOnly
	ed.view.bracketColors = o.bracketColors
	ed.view.semantic.set(o.semantic)
	ed.view.setInvisibles(!o.noInvisibles)
	if ed.view.buf != nil && ed.view.buf != buf {
		ed.resetForBuffer()
	}
	ed.view.setBuffer(buf)
	if ed.sels == nil {
		ed.sels = []sel{{goal: -1, id: 0}}
		ed.nextID = 1
		ed.blinkStart = ed.frameNow
		ed.hover.asked, ed.hover.restOff = -1, -1
		ed.hoverLine = -1
		// No text has come into view yet: -1, not the text's start.
		ed.revealAt, ed.revealed = -1, -1
	}
	// Snap line heights to the window's pixels before the first paint.
	scale := ed.scaleOr1()
	if ed.c != nil {
		scale = ed.c.Scale().Peek() * ui.Untrack(ed.c.Zoom)
	}
	ed.view.setStyle(o.font, o.lineHeight, scale, ed.tabSize())
}

func (ed *editor) buf() *Buffer { return ed.view.buf }

// tabSize returns the columns of a tab.
func (ed *editor) tabSize() int {
	if ed.o.tabSize > 0 {
		return ed.o.tabSize
	}
	if ed.o.indent == IndentDetect {
		if ind := ed.detectIndent(); ind.Style == IndentSpaces {
			return ind.Width
		}
	}
	if l := ed.language(); l != nil && l.TabSize > 0 {
		return l.TabSize
	}
	return 4
}

func (ed *editor) hardTabs() bool {
	switch ed.o.indent {
	case IndentTabs:
		return true
	case IndentSpaces:
		return false
	case IndentDetect:
		if ind := ed.detectIndent(); ind.Style != IndentAuto {
			return ind.Style == IndentTabs
		}
	}
	l := ed.language()
	return l != nil && l.HardTabs
}

// detectIndent returns the indentation the buffer's text has, read from its
// first indentSample bytes when the text is set, and kept until it is set
// again: an edit does not change how a text is written, and reading it once
// per keystroke would let a pasted block flip the buffer's tab width, as VS
// Code reads a model's text when it is set.
func (ed *editor) detectIndent() Indentation {
	b := ed.buf()
	if b == nil {
		return Indentation{}
	}
	sets, l := b.setCount(), b.Language()
	if ed.indentKnown && ed.indentBuf == b && ed.indentSets == sets && ed.indentLang == l {
		return ed.indent
	}
	s := b.Snapshot()
	ed.indent = detectIndent(s.Slice(0, min(s.Len(), indentSample)), l != nil && l.HardTabs)
	ed.indentBuf, ed.indentSets, ed.indentLang, ed.indentKnown = b, sets, l, true
	return ed.indent
}

func (ed *editor) language() *Language {
	if b := ed.buf(); b != nil {
		return b.Language()
	}
	return nil
}

// wordChars are the language's extra characters of words.
func (ed *editor) wordChars() string {
	if l := ed.language(); l != nil {
		return l.WordChars
	}
	return ""
}

// sync follows the buffer's edits: selections, folds, diagnostics and
// the overlays move with the text.
func (ed *editor) sync() {
	f := &ed.find
	searched := !f.stale && f.version == ed.view.version
	oldText, oldVersion, oldHLGen := ed.view.text, ed.view.version, ed.view.hlGen
	var singleChange change
	var singleOK bool
	batches := 0
	inLog := ed.view.sync(func(cs []change) {
		batches++
		if batches == 1 && len(cs) == 1 {
			singleChange, singleOK = cs[0], true
		} else {
			singleOK = false
		}
		if ed.snippet != nil && !ed.snippet.moved(cs) {
			ed.snippet = nil
		}
		for i := range ed.sels {
			ed.sels[i] = mapSel(ed.sels[i], cs)
		}
		for _, h := range [][][]sel{ed.selUndo, ed.selRedo} {
			for _, sels := range h {
				for i := range sels {
					sels[i] = mapSel(sels[i], cs)
				}
			}
		}
		// What Select Smaller takes back, and what a drag goes on from.
		for i := range ed.larged {
			ed.larged[i] = mapSel(ed.larged[i], cs)
		}
		ed.gesture.origin = mapSel(ed.gesture.origin, cs)
		for i := range ed.gesture.others {
			ed.gesture.others[i] = mapSel(ed.gesture.others[i], cs)
		}
		for i := range ed.find.scope {
			ed.find.scope[i] = mapScope(ed.find.scope[i], cs)
		}
		for i := range ed.folds {
			f := &ed.folds[i]
			f.start, f.end = mapLine(f.start, cs), mapLine(f.end, cs)
		}
		ed.folds = slices.DeleteFunc(ed.folds, func(f fold) bool { return f.end <= f.start })
		for i := range ed.autoclosed {
			ed.autoclosed[i].at = mapOffset(ed.autoclosed[i].at, cs, biasRight)
		}
		for i := range ed.diags {
			d := &ed.diags[i]
			d.Start, d.End = mapOffset(d.Start, cs, biasRight), mapOffset(d.End, cs, biasLeft)
			d.End = max(d.End, d.Start)
		}
		for i := range ed.marked {
			m := &ed.marked[i]
			m.Start, m.End = mapOffset(m.Start, cs, biasLeft), mapOffset(m.End, cs, biasRight)
		}
		// The view stays on the line it shows.
		ed.anchorLine = mapLine(ed.anchorLine, cs)
		ed.complete.moved(cs)
		ed.hover.close()
		if searched {
			f.moved(cs)
		} else {
			f.stale = true
		}
	})
	if searched && !f.stale {
		f.version = ed.view.version
	}
	if inLog && singleOK {
		ed.advanceBracketCache(oldText, oldVersion, oldHLGen, singleChange)
	}
	ed.sels = mergeSels(ed.sels)
}

// mapSel moves a selection through changes: a caret with the text
// inserted at it, and a selection keeping what it holds, the text
// inserted at its edges left out, as Zed's anchors.
func mapSel(s sel, cs []change) sel {
	if s.empty() {
		s.anchor = mapOffset(s.anchor, cs, biasRight)
		s.head = s.anchor
		return s
	}
	start, end := mapOffset(s.start(), cs, biasRight), mapOffset(s.end(), cs, biasLeft)
	end = max(start, end)
	if s.head < s.anchor {
		s.head, s.anchor = start, end
	} else {
		s.anchor, s.head = start, end
	}
	return s
}

// mapScope moves a FindInSelection scope through changes: like mapSel it
// excludes pure insertions at its edges and collapses when an edit extends
// past it, while keeping a non-empty replacement starting at s.start() and
// staying within [s.start(), s.end()] inside the scope.
func mapScope(s sel, cs []change) sel {
	if s.empty() {
		return mapSel(s, cs)
	}
	a, b := s.start(), s.end()
	start := mapOffset(a, cs, biasRight)
	i, _ := slices.BinarySearchFunc(cs, a, func(c change, o int) int {
		if c.oldStart <= o {
			return -1
		}
		return 1
	})
	if i > 0 {
		if c := cs[i-1]; !c.loaded && c.oldStart == a && c.oldEnd > a && c.oldEnd <= b {
			start = c.newStart
		}
	}
	end := max(start, mapOffset(b, cs, biasLeft))
	if s.head < s.anchor {
		s.head, s.anchor = start, end
	} else {
		s.anchor, s.head = start, end
	}
	return s
}

// resetForBuffer forgets what the editor knew of the buffer it showed,
// as it shows another: its carets, folds, marks and what the app gave
// it of the old text.
func (ed *editor) resetForBuffer() {
	ed.snippet = nil
	ed.caretGlide = nil
	ed.sels = []sel{{goal: -1, id: ed.nextID}}
	ed.nextID++
	ed.selUndo, ed.selRedo = nil, nil
	ed.folds, ed.autoclosed, ed.marked, ed.diags = nil, nil, nil, nil
	ed.markedActive = false
	ed.view.inlays, ed.suggestion = nil, ""
	ed.view.repls, ed.view.replCross = nil, nil
	ed.view.lineStyles, ed.view.stylesDirty = nil, true
	ed.view.replsChanged()
	ed.view.blocks, ed.view.blocksStale = nil, true
	ed.complete.close()
	ed.hover.close()
	ed.find.scope, ed.find.stale, ed.find.lowerVer, ed.find.lower = nil, true, 0, ""
	// The text of the old buffer is gone: none of it has come into view.
	ed.revealed, ed.revealAt = -1, -1
	ed.goTo.open = false
	ed.gesture.active = false
	ed.brackets = bracketCache{}
	ed.indentKnown = false
	ed.scrollY, ed.scrollX, ed.unclampedX, ed.anchorLine, ed.anchorOff = 0, 0, 0, 0, 0
	ed.anchorRows, ed.keepScrollX = false, false
	ed.paintedW = 0
}

// setSels sets the selections, noting the old ones for Undo Selection.
func (ed *editor) setSels(sels []sel, reveal reveal) {
	if ed.markedActive {
		ed.UnmarkText()
	}
	if ed.snippet != nil && !ed.snippet.contains(sels) {
		ed.snippet = nil
	}
	if !slices.Equal(sels, ed.sels) {
		ed.dropSuggestion()
		ed.selUndo = append(ed.selUndo, slices.Clone(ed.sels))
		if len(ed.selUndo) > 1024 {
			ed.selUndo = ed.selUndo[1:]
		}
		ed.selRedo = nil
	}
	ed.sels = mergeSels(sels)
	if reveal != revealNone {
		ed.reveal = max(ed.reveal, reveal)
		ed.keepScrollX = false
	}
	ed.blinkAgain = true
	ed.autoclosed = ed.autoclosed[:0]
	// What select next, add cursor and select larger go on from.
	ed.wholeWord = false
	ed.addStack = ed.addStack[:0]
	ed.larged = ed.larged[:0]
}

// primary returns the newest selection.
func (ed *editor) primary() sel { return ed.sels[newest(ed.sels)] }

func (ed *editor) newSel(anchor, head int) sel {
	ed.nextID++
	return sel{anchor: anchor, head: head, goal: -1, id: ed.nextID}
}

// hiddenSpans returns the lines folds hide, merged. The result is a
// read-only cache, valid until the folds change.
func (ed *editor) hiddenSpans() []lineSpan {
	if slices.Equal(ed.folds, ed.foldSnapshot) {
		return ed.foldHidden
	}
	ed.foldSnapshot = append(ed.foldSnapshot[:0], ed.folds...)
	spans := ed.foldHidden[:0]
	for _, f := range ed.folds {
		if f.end > f.start {
			spans = append(spans, lineSpan{f.start + 1, f.end})
		}
	}
	slices.SortFunc(spans, func(a, b lineSpan) int { return a.from - b.from })
	out := spans[:0]
	for _, s := range spans {
		if n := len(out); n > 0 && s.from <= out[n-1].to+1 {
			out[n-1].to = max(out[n-1].to, s.to)
			continue
		}
		out = append(out, s)
	}
	ed.foldHidden = out
	return out
}

// hiddenLines returns every line that shows no rows: those folds hide,
// those a diff collapses and those replacements hide, merged.
func (ed *editor) hiddenLines() []lineSpan {
	folds := ed.hiddenSpans()
	repls := ed.view.replacedLines()
	if ds, ok := ed.o.decor.(*diffSide); ok {
		if len(folds) == 0 && len(repls) == 0 {
			if dh := ds.hidden(); spansMerged(dh) {
				return dh
			}
		}
	} else if len(repls) == 0 {
		return folds
	}
	hidden := append(ed.hiddenScratch[:0], folds...)
	if ds, ok := ed.o.decor.(*diffSide); ok {
		hidden = mergeSpans(append(hidden, ds.hidden()...))
	}
	if len(repls) > 0 {
		hidden = mergeSpans(append(hidden, repls...))
	}
	ed.hiddenScratch = hidden
	return hidden
}

// rowTop returns the top of line's rows in the content.
func (ed *editor) rowTop(line int) float64 { return ed.view.heights.geometry(line).rows }

// caretRect returns the rectangle of the caret at off, in the content,
// and whether its line shows.
func (ed *editor) caretRect(off int) (ui.Rect, bool) {
	v := &ed.view
	line := v.text.LineOf(off)
	if v.heights.isHidden(line) {
		if r, ok := ed.standIn(line); ok && off == r.Start {
			return ed.standInCaretRect(r), true
		}
		return ui.Rect{}, false
	}
	l := v.line(line)
	d := l.toDisp(off-l.start, true)
	ri := l.rowOf(d, false)
	r := &l.rows[ri]
	x := v.xOf(l, r, d)
	y := ed.rowTop(line) + float64(ri)*float64(l.rowHeight)
	return ui.Rect{X: x, Y: float32(y), W: 2, H: v.rowHeight(line)}, true
}

// keepOffscreenCaret keeps the layout work caretRect would do. For an
// already shaped, single-piece line, retain its caches without walking
// the caret's geometry. Other lines take the original measurement path.
func (ed *editor) keepOffscreenCaret(off int) {
	v := &ed.view
	line := v.text.LineOf(off)
	if len(v.lineStyles) == 0 && !v.heights.isHidden(line) {
		if l := v.lines.m[line]; l != nil && l.exact && len(l.rows) == 1 && len(l.rows[0].pieces) == 1 {
			p := &l.rows[0].pieces[0]
			if p.l != nil {
				l.used = v.lines.frame
				v.shaped.keep(p.l)
				return
			}
		}
	}
	ed.caretRect(off)
}

// offsetAt returns the offset nearest to x, y in the content.
func (ed *editor) offsetAt(x float32, y float64) int {
	v := &ed.view
	if v.text.LineCount() == 0 {
		return 0
	}
	line := v.heights.lineAt(y)
	g := v.heights.geometry(line)
	if g.hidden {
		if r, ok := ed.standIn(line); ok {
			return r.Start
		}
		return v.text.LineEnd(line)
	}
	l := v.line(line)
	ri := 0
	switch {
	case y < g.rows:
		ri = 0
		if line > 0 && y < g.top {
			ri = 0
		}
	case y >= g.below:
		ri = len(l.rows) - 1
	default:
		ri = min(int((y-g.rows)/float64(l.rowHeight)), len(l.rows)-1)
	}
	d := v.dispAt(l, &l.rows[ri], x)
	return l.start + l.fromDisp(d)
}

// overTrailingInlay reports whether a content point is on rendered trailing
// decoration, rather than in the blank space after it. Such decoration keeps
// the source caret before it, so caretRect alone cannot hit-test it.
func (ed *editor) overTrailingInlay(x float32, y float64) bool {
	v := &ed.view
	if v.text.LineCount() == 0 {
		return false
	}
	line := v.heights.lineAt(y)
	if v.heights.isHidden(line) {
		return false
	}
	l := v.line(line)
	inlays := v.inlaysIn(l.start, l.start+len(l.text))
	for i, segment := range l.segs {
		if segment.kind != segInlay || segment.inlay >= len(inlays) || inlays[segment.inlay].kind != inlayTrailing {
			continue
		}
		end := segment.disp + segLen(l, i)
		for rowIndex := range l.rows {
			row := &l.rows[rowIndex]
			from, to := max(segment.disp, row.from), min(end, row.to)
			if from >= to {
				continue
			}
			top := ed.rowTop(line) + float64(rowIndex)*float64(l.rowHeight)
			if y < top || y >= top+float64(l.rowHeight) {
				continue
			}
			left, right := v.xOf(l, row, from), v.xOf(l, row, to)
			if x >= left && x < right {
				return true
			}
		}
	}
	return false
}

// verticalMove returns where a caret at off with goal x goes moving rows
// down (positive) or up, and the goal it keeps.
func (ed *editor) verticalMove(off int, goal float32, rows int) (int, float32) {
	v := &ed.view
	line := v.text.LineOf(off)
	// From a block standing in for lines, as from the last of them going
	// down, and the first going up.
	if r, ok := ed.standIn(line); ok {
		line = v.text.LineOf(r.Start)
		if rows > 0 {
			line = v.text.LineOf(r.End) - 1
		}
		off = v.text.LineStart(line)
	}
	l := v.line(line)
	d := l.toDisp(off-l.start, true)
	ri := l.rowOf(d, false)
	if goal < 0 {
		goal = v.xOf(l, &l.rows[ri], d)
	}
	n := v.text.LineCount()
	for rows != 0 {
		if rows > 0 {
			if ri+1 < len(l.rows) {
				ri++
			} else {
				next := line + 1
				for next < n && v.heights.isHidden(next) {
					if r, ok := ed.standIn(next); ok {
						// A block standing in for lines is a row to move by.
						if rows--; rows == 0 {
							return r.Start, goal
						}
						next = v.text.LineOf(r.End)
						continue
					}
					next++
				}
				if next >= n {
					return v.text.Len(), goal
				}
				line, l, ri = next, v.line(next), 0
			}
			rows--
		} else {
			if ri > 0 {
				ri--
			} else {
				prev := line - 1
				first := v.text.LineStart(line)
				for prev >= 0 && v.heights.isHidden(prev) {
					if r, ok := ed.standIn(prev); ok {
						first = r.Start
						if rows++; rows == 0 {
							return r.Start, goal
						}
						prev = v.text.LineOf(r.Start) - 1
						continue
					}
					prev--
				}
				if prev < 0 {
					// Clamp to the first shown row or stand-in, not a
					// hidden prefix, including one ending within a line.
					return ed.overReplacements(0, first), goal
				}
				line, l = prev, v.line(prev)
				ri = len(l.rows) - 1
			}
			rows++
		}
	}
	dd := v.dispAt(l, &l.rows[ri], goal)
	return l.start + l.fromDisp(dd), goal
}

// scrollMax returns how far the content scrolls down: as far as the
// editors sharing its scroll do.
func (ed *editor) scrollMax() float64 {
	if s := ed.o.sharedScroll; s != nil {
		return s.scrollMax()
	}
	return ed.naturalScrollMax()
}

// naturalScrollMax returns how far the editor's own content scrolls down.
func (ed *editor) naturalScrollMax() float64 {
	total := ed.view.heights.total()
	if ed.o.scrollPastEnd {
		return max(0, total-float64(ed.view.lineHeight))
	}
	return max(0, total-float64(ed.viewH))
}

// setScroll scrolls to y, keeping the place by its line. A scroll that
// moves drops a pending reveal: the newer scroll stands. One that does
// not, as the wheel's at either end, leaves it.
func (ed *editor) setScroll(y float64) {
	y = max(0, min(y, ed.scrollMax()))
	if y != ed.scrollY {
		ed.reveal, ed.keepScrollX = revealNone, false
	}
	ed.scrollY = y
	h := &ed.view.heights
	ed.anchorLine, ed.anchorRows = h.lineAt(y), false
	// Inside an app block, anchor the text after it when that text is
	// visible. An offset within the block cannot keep that text fixed
	// when measurement changes the block's height.
	if b, _, ok := ed.blockAt(y); ok && b.kind == blockApp {
		line := ed.anchorLine
		if b.below || h.isHidden(line) {
			line++
		}
		for line < h.n && h.isHidden(line) {
			line++
		}
		if line < h.n {
			top := ed.rowTop(line)
			if top >= y && top < y+float64(ed.viewH) {
				ed.anchorLine, ed.anchorRows, ed.anchorOff = line, true, y-top
				return
			}
		}
	}
	ed.anchorOff = y - h.top(ed.anchorLine)
}

// restoreScroll puts the scroll back where its line is, as the heights
// above it change.
func (ed *editor) restoreScroll() {
	h := &ed.view.heights
	line := min(ed.anchorLine, max(h.n-1, 0))
	top := h.top(line)
	if ed.anchorRows {
		top = ed.rowTop(line)
	}
	ed.scrollY = max(0, min(top+ed.anchorOff, ed.scrollMax()))
}

// settleWraps measures the lines around the view whose wraps were forgotten
// since they were placed, as an app's inlays on the caret's line change, and
// keeps the view where its line is. Until measured such a line counts as one
// row: a scroll or a point worked out from that lands rows away.
func (ed *editor) settleWraps() {
	w := &ed.view.heights.wraps
	if !w.on || ed.view.wrapWidth <= 0 || w.known >= ed.view.text.LineCount() {
		return
	}
	ed.view.measureWraps(ed.anchorLine, 0)
	if ed.o.sharedScroll == nil && !ed.o.fitContent {
		ed.restoreScroll()
	}
}

// clampScrollX brings an explicit scrollX into range before build places
// elements over the text, measuring the visible lines only when scrollX
// exceeds the width already known. When clamping reduces scrollX, it saves
// the requested offset in unclampedX so paint can re-clamp against the new
// box width if the editor shrinks in the same frame.
// viewRange is the part of the content in view: the view's, or what the
// window showed of an editor as high as its content as it was placed.
func (ed *editor) viewRange() (y0, y1 float64) {
	if ed.o.fitContent {
		return ed.shownY[0], ed.shownY[1]
	}
	return ed.scrollY, ed.scrollY + float64(ed.viewH)
}

func (ed *editor) clampScrollX() {
	ed.unclampedX = 0
	if ed.r.W <= 0 || ed.scrollX <= ed.maxScrollX() {
		return
	}
	first, last := ed.visibleLines(ed.viewRange())
	for line := first; line <= last; line++ {
		if !ed.view.heights.isHidden(line) {
			ed.view.line(line)
		}
	}
	ed.paintedW = ed.view.measured.widest()
	if clamped := min(ed.scrollX, ed.maxScrollX()); clamped < ed.scrollX {
		ed.unclampedX = ed.scrollX
		ed.scrollX = clamped
	}
}

// doReveal scrolls the newest caret into view.
func (ed *editor) doReveal() {
	if ed.reveal == revealNone || ed.viewH <= 0 {
		return
	}
	mode := ed.reveal
	keepX := ed.keepScrollX
	ed.reveal, ed.keepScrollX = revealNone, false
	s := ed.primary()
	v := &ed.view
	line := v.text.LineOf(s.head)
	// Unfold the line the caret is on.
	if v.heights.isHidden(line) {
		ed.unfoldLine(line)
		v.heights.setHidden(ed.hiddenLines())
	}
	cr, ok := ed.caretRect(s.head)
	if !ok {
		return
	}
	lh := float64(v.lineHeight)
	top, bottom := float64(cr.Y), float64(cr.Y+cr.H)
	h := float64(ed.viewH)
	height := min(float64(cr.H), h)
	margin := min(float64(ed.o.scrollMargin)*lh, max(0, (h-height)/2))
	// Above, the headers pinned over the text take of the margin.
	above := margin
	if ed.o.stickyScroll && ed.o.decor == nil && !ed.o.fitContent {
		pinned := float64(min(stickyRows, len(ed.scopeHeaders(line)))) * lh
		above = max(above, min(pinned, max(0, (h-height)/2)))
	}
	switch mode {
	case revealCenter:
		if top < ed.scrollY || bottom > ed.scrollY+h {
			ed.setScroll(top - (h-height)/2)
		}
	case revealTop:
		ed.setScroll(top - above)
	default:
		if top-above < ed.scrollY {
			ed.setScroll(top - above)
		} else if bottom+margin > ed.scrollY+h {
			ed.setScroll(bottom + margin - h)
		}
	}
	// Sideways, the whole of the selection: the caret at the left edge
	// would hide the start of the text selected, as a find bar's match.
	// The ends of a selection spanning lines are on their own lines: only
	// the one on the caret's counts.
	w := ed.r.W - ed.textX - 8
	// A stand-in caret stays fixed horizontally with its block.
	if !keepX && !v.wrap && w > 0 && !v.heights.isHidden(line) {
		start, end := cr.X, cr.X
		if p := ed.primary(); !p.empty() {
			if r, ok := ed.caretRect(p.start()); ok && r.Y == cr.Y {
				start = r.X
			}
		}
		em := v.charWidth * 2
		placed := (v.align == style.Center || v.align == style.End) && end <= v.alignWidth
		if start-em < ed.scrollX {
			ed.scrollX = max(0, start-em)
		} else if end+em > ed.scrollX+w && !placed {
			ed.scrollX = end + em - w
		}
	}
}

func (ed *editor) unfoldLine(line int) {
	ed.folds = slices.DeleteFunc(ed.folds, func(f fold) bool { return line > f.start && line <= f.end })
}

// askReveal asks the containers around the editor to bring the text at off
// into view, unless that is the text they brought into view last: one the
// app asks for again every frame would keep the user from scrolling it
// away.
func (ed *editor) askReveal(off int) {
	if off == ed.revealed {
		return
	}
	ed.askRevealNow(off)
}

// askRevealNow asks for the text at off to come into view, as the user
// asked for it, even one that came into view before.
func (ed *editor) askRevealNow(off int) {
	ed.revealed, ed.revealAt = off, off
}

// forgetReveal makes the text at the next ask come into view, though it
// did before: a bar opened anew shows its match, not where the user
// scrolled away from it.
func (ed *editor) forgetReveal() { ed.revealed = -1 }

// gutterWidth returns the width of the gutter: the numbers, the fold
// markers and the bars of changes.
// numbersOn reports whether the gutter numbers the lines, as the options
// say, or the opposite once Toggle Line Numbers ran.
func (ed *editor) numbersOn() bool {
	return (ed.o.lineNumbers != LineNumbersOff) != ed.toggledNumbers
}

func (ed *editor) gutterWidth() float32 {
	v := &ed.view
	w := float32(0)
	if ed.numbersOn() {
		digits := max(ed.o.minDigits, len(strconv.Itoa(v.text.LineCount())))
		w += float32(digits)*v.charWidth + v.charWidth*1.5
	}
	if ed.o.folding && ed.o.decor == nil {
		w += v.lineHeight * 0.8
	}
	if ed.o.diffBase != nil || ed.o.changeColumn {
		w += 6
	}
	if len(ed.o.gutterMarks)+len(ed.o.outerMarks) > 0 && !ed.numbersOn() {
		w += v.lineHeight * 0.7
	}
	w += ed.markWidth()
	if w > 0 {
		w += 4
	}
	if ed.o.decor != nil {
		// Room for the change bars at the gutter's left edge.
		w += 6
	}
	return float32(math.Ceil(float64(w)))
}

// visibleLines returns the lines that show in the frame's view, through
// a clip in the content's coordinates.
func (ed *editor) visibleLines(y0, y1 float64) (int, int) {
	h := &ed.view.heights
	first := h.lineAt(y0)
	last := h.lineAt(y1)
	return first, min(last, h.n-1)
}

// slice returns the bytes from a to b.
func (ed *editor) slice(a, b int) string { return ed.view.text.Slice(a, b) }

// selectedText returns the text of the selections, joined by newlines.
func (ed *editor) selectedText() string {
	var parts []string
	for _, s := range ed.sels {
		if !s.empty() {
			parts = append(parts, ed.slice(s.start(), s.end()))
		}
	}
	return strings.Join(parts, "\n")
}
