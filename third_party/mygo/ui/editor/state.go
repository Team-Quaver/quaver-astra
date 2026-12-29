package editor

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// defaultScrollMargin is how many lines the editor keeps above
// and below the caret as it reveals it, as Zed's vertical_scroll_margin.
const defaultScrollMargin = 3

// State is a code editor's state, kept by the app across
// frames: the buffer it edits, its options, and what the editor keeps of
// its own, as its selections, folds and scroll position. Set the options
// before building the editor; zero values are the defaults, those of Zed.
type State struct {
	// Buffer is the text the editor edits; one is made when nil.
	Buffer *Buffer
	// Font is the editor's font: the system's monospaced font of 13 DIPs
	// when zero.
	Font Font
	// LineHeight is the height of lines as a multiple of the font's size,
	// 1.5 when 0.
	LineHeight float32
	// TabSize is how many columns a tab and a level of indentation take:
	// the language's, else 4, when 0 — with IndentDetect, the step the
	// text's own lines take, when they take it with spaces.
	TabSize int
	// Indent says whether indenting inserts tabs or spaces: as the
	// language's files usually do (Go's tabs) by default, or as the text
	// itself is indented, with IndentDetect.
	Indent IndentStyle
	// SoftWrap wraps lines at the editor's width, or at WrapColumn
	// columns when narrower.
	SoftWrap   bool
	WrapColumn int
	// WrapIndent is where the rows after the first of a wrapped line
	// start: as far in as the line by default, at the text's left edge
	// with WrapIndentNone, or a level deeper with WrapIndentDeeper.
	WrapIndent WrapIndent
	// TextAlign places the rows of lines in the editor's width, or in
	// WrapColumn columns when narrower: Start (the default), Center or
	// End, as a word processor aligns paragraphs; SpaceBetween justifies
	// them, widening the spaces between the words of each row of a
	// wrapped line but its last, and not of a row with right-to-left
	// text. The spaces a row ends with do not count.
	// A row wider than the room stays at the start. Indent guides do not
	// show while the text is not at the start.
	TextAlign style.Alignment
	// LineNumbers shows the numbers of lines in the gutter, absolute by
	// default.
	LineNumbers LineNumbers
	// GutterDigits is the minimum number of digits reserved for line
	// numbers, as Monaco's lineNumbersMinChars: 0 is the default of three,
	// and 1 or 2 make a narrower gutter. The gutter still grows when line
	// numbers need more digits.
	GutterDigits int
	// GutterPadding is the space between the gutter and the text, in DIPs.
	// Zero uses the default of 4 with a gutter and 8 without one, and a
	// negative value removes the space. It moves the text, not the line
	// numbers or other gutter marks.
	GutterPadding float32
	// ReadOnly makes the text selectable and copyable, not editable.
	ReadOnly bool
	// Whitespace says where spaces and tabs show as dots and arrows:
	// within selections by default.
	Whitespace Whitespace
	// Invisible characters, as zero-width spaces and the controls of
	// bidirectional text that Trojan Source hides code with, show as a
	// space in a box of the theme's Warning color, which reorders
	// nothing, and spaces other than U+0020 are outlined;
	// NoInvisibleCharacters shows them as the text's font does.
	NoInvisibleCharacters bool
	// WrapGuides draws guides at these columns, as 80 and 100.
	WrapGuides []int
	// NoIndentGuides hides the lines that show indentation levels.
	NoIndentGuides bool
	// NoStickyScroll stops the header lines of the scopes around the
	// view's top from staying there as it scrolls.
	NoStickyScroll bool
	// NoScrollPastEnd stops scrolling at the last line rather than
	// letting it scroll up to the top.
	NoScrollPastEnd bool
	// ScrollMargin is how many lines to keep above and below the
	// caret when scrolling it into view. Zero uses the default of three
	// lines, a positive value sets that many lines, and a negative value
	// removes the margin. The margin shrinks to fit the viewport and
	// stops at the scroll limits.
	ScrollMargin int
	// NoAutoClose stops closing brackets and quotes as they are typed.
	NoAutoClose bool
	// NoExtendCommentsAtEnd makes Enter at the end of a line comment
	// insert a newline with just the indentation. Splitting a comment
	// before remaining text still keeps that text commented.
	NoExtendCommentsAtEnd bool
	// NoFolding hides the fold markers of the gutter and turns folding
	// off.
	NoFolding bool
	// KeepFoldMarkers keeps the markers on unfolded lines visible when
	// the pointer leaves the gutter. NoFolding hides all markers.
	KeepFoldMarkers bool
	// BracketColors colors the brackets of nested pairs by their depth
	// (Theme.Brackets), as VS Code's bracket pair colorization.
	BracketColors bool
	// NoActiveLine stops highlighting the text area of lines with a caret.
	NoActiveLine bool
	// CursorShape is the shape of the carets: bars by default, blocks
	// over the character after them, as Vim's normal mode has,
	// underlines, as its pending operators do, or none to hide them.
	CursorShape CursorShape
	// SmoothCaret glides focused carets over short movements within the
	// view. Editing and selection drags move them immediately, as does
	// the desktop's reduced motion preference.
	SmoothCaret bool
	// FitContent makes the editor as high as its lines, to show in a
	// scroll view or a list, rather than scrolling them itself. The
	// containers around it scroll it: its find bar and go to line bring
	// their text into view through them, and the bars stick to the top of
	// the part of the text those containers show.
	FitContent bool
	// KeepScrollbars keeps the thumbs of the scroll bars, and the marks
	// of the carets on the vertical one, showing while the text has
	// anywhere to scroll, rather than only while the pointer is over the
	// editor or drags a thumb, as ui's KeepScrollbars does for a scroll
	// container; they look the same either way. On a touch screen, where
	// no pointer shows them, it has them there for a finger to drag.
	// NoScrollbars takes the scroll bars away, with the marks of changes,
	// matches and diagnostics on them, and their room, which goes to the
	// text; the wheel, the keys and SetScrollY still scroll it.
	KeepScrollbars bool
	NoScrollbars   bool
	// NoScrollbarCarets draws no marks of the carets on the vertical
	// scroll bar, keeping its thumb and the marks of changes, matches and
	// diagnostics.
	NoScrollbarCarets bool
	// Scrollbar styles the editor's scroll bars, as a theme's
	// ScrollbarStyle does: their track and thumb colors, the widths of
	// their bars and thumbs, their corners and shortest thumb. Its zero
	// fields follow the theme's; its TrackWidth, 0, is 10 DIPs unless the
	// theme's style sets one, as the editor's bar has always been.
	Scrollbar ScrollbarStyle
	// ScrollMarks adds app marks, such as bookmarks, to the vertical
	// scroll bar while it has room to scroll. The first 2,000 marks draw
	// in order, beneath diagnostics and the thumb.
	ScrollMarks []ScrollMark
	// Placeholder shows while the buffer is empty.
	Placeholder string
	// Label names the editor for assistive technology.
	Label string
	// Theme colors the editor; DefaultTheme of the window's theme
	// when nil.
	Theme *Theme
	// Bindings add key bindings, or replace the default ones for their
	// keys (DefaultBindings).
	Bindings []Binding
	// MultiCursorModifier is the modifier whose click adds or takes away a
	// caret and, with Shift, whose drag selects columns: ui.Alt (the
	// default, when zero) or ui.Cmd (Ctrl off macOS), which moves
	// OnDefinition's click to Alt, as VS Code's and Zed's setting does.
	MultiCursorModifier ui.Modifiers
	// DiffBase, when set, is the text the buffer's changes are shown
	// against in the gutter, as the version of a file in Git: bars mark
	// lines added and changed, and a mark where lines were deleted.
	DiffBase *Buffer
	// ChangeColumn keeps the gutter's room for the DiffBase's marks while
	// there is none, so the text does not move when one that is read after
	// the file, from Git say, arrives.
	ChangeColumn bool

	// OnCompletion asks the app for completions where the caret is, as
	// a word is typed or Ctrl+Space pressed: answer with ShowCompletions,
	// at once or later.
	OnCompletion func(CompletionRequest)
	// OnHover asks the app what to show for the text under the pointer
	// once it rests there: answer with ShowHover.
	OnHover func(HoverRequest)
	// HoverDelay is how long the pointer rests on the text before the
	// hover is asked for: a tooltip's, 600 ms, when zero or less.
	HoverDelay time.Duration
	// NoPointerHover shows no hover as the pointer rests, an app's nor a
	// diagnostic's, as VS Code's editor.hover.enabled off: ShowHover, as
	// Cmd+K Cmd+I, still asks for one at the caret.
	NoPointerHover bool
	// OnDefinition is called for Cmd+click (Ctrl+click elsewhere; Alt+click
	// when MultiCursorModifier is ui.Cmd) and F12 on a word, as to go to
	// its definition.
	OnDefinition func(offset int)
	// NoDefinitionClick leaves the definition click to the editor's other
	// clicks, with no link under it: F12 and the context menu still go to
	// the definition.
	NoDefinitionClick bool
	// NoDefinitionLink shows no link under the pointer when the definition
	// modifier is held, though clicking still goes to the definition.
	NoDefinitionLink bool
	// OnGutterClick is called for a click on a line's number, as to set a
	// breakpoint.
	OnGutterClick func(line int)
	// ContextMenu adds items to the editor's context menu, after its
	// own.
	ContextMenu func(m *ui.Menu)
	// GutterMarks marks lines in the gutter, as breakpoints or
	// bookmarks: a dot of their color, or their Icon.
	GutterMarks []GutterMark
	// GutterMarkColumn keeps the room of the gutter's icon column from
	// the start, so the text does not move when the first icon is set, as
	// a code editor's glyph margin does.
	GutterMarkColumn bool
	// GutterMarkHint, when its Color is set, shows on the line under the
	// pointer in the gutter that has no mark, offering one, as a faint
	// bookmark or breakpoint: its Icon in its Color, and its Tooltip over
	// it ("Add bookmark"). Its Line is not used.
	GutterMarkHint GutterMark
	// OnGutterMarkClick is called for a click in the icon column, before
	// OnGutterClick, which the rest of the gutter keeps.
	OnGutterMarkClick func(line int)
	// LineBackgrounds fill the rows of lines with colors, under the
	// text and the selections, as the statement a key runs: not the
	// gutter, nor the lines folds hide. They keep their line numbers as
	// the text is edited, unlike diagnostics and inlays, which move with
	// it: compute them again when the buffer's Version changes.
	LineBackgrounds []LineBackground
	// TextBackgrounds fill ranges of the text with colors, under the
	// text and over line backgrounds, as the words a merge changed:
	// across wrapped rows, tabs and wide characters as the editor lays
	// them out, not the lines folds hide. As LineBackgrounds, they stay
	// where they are as the text is edited: compute them again when the
	// buffer's Version changes.
	TextBackgrounds []TextBackground
	// SemanticTokens optionally override syntax colors for byte ranges,
	// using the editor's existing token palette, as what a language
	// server knows. Where they overlap, the one starting later shows. Set
	// another slice to change them: one changed in place is not read
	// again. They stay where they are as the text is edited: set them
	// again when the buffer's Version changes.
	SemanticTokens []SemanticToken
	minimapDrag    minimapDragState
	// OnInput sees each input event before the editor, as keys for a
	// mode of the app's such as Vim's: returning true takes it, and the
	// editor leaves it. Text typed at the carets comes as InputText;
	// what an input method composes, commits or replaces, as the accents
	// of press and hold, goes to the editor alone. The key after the
	// first of a chord of Bindings, as Cmd+K Cmd+0, is the chord's.
	OnInput func(ev InputEvent) bool
	// NoInputMethod turns the system's input methods off while the
	// editor has the keyboard (ui's InputMethod): keys type the
	// characters of the keyboard's layout, which come to OnInput as
	// InputText, and nothing is composed, as Vim's normal mode wants
	// with a Chinese input method on. Browsers cannot turn input methods
	// off: there they compose in the text still.
	NoInputMethod bool

	// RenderFindBar, RenderGoToLine, RenderCompletions and RenderHover
	// build the editor's find bar, go to line bar, completions and hovers
	// in place of its own (DefaultFindBar, DefaultGoToLine,
	// DefaultCompletions and DefaultHover, which they can call to wrap
	// them): each is given the element the editor places, as a toolbar
	// over its top right corner or a list below the caret, to style and
	// fill, and a handle to what the part shows and does.
	RenderFindBar     func(bar ui.Element, f *FindBar)
	RenderGoToLine    func(bar ui.Element, g *GoToLineBar)
	RenderCompletions func(panel ui.Element, m *CompletionMenu)
	RenderHover       func(panel ui.Element, h *HoverCard)

	ed editor
}

// IndentStyle is what indenting inserts.
type IndentStyle uint8

const (
	IndentAuto IndentStyle = iota
	IndentSpaces
	IndentTabs
	// IndentDetect indents as the text's own lines do, as DetectIndent
	// reads them, and as the language's files do when none of them is
	// indented, or when the language writes its files with tabs and the
	// text only leans to spaces. The text is read when the buffer is set,
	// not on every edit.
	IndentDetect
)

// WrapIndent is where the rows after the first of a wrapped line start,
// as Monaco's wrappingIndent. Rows never start further in than half the
// wrap width.
type WrapIndent uint8

const (
	// WrapIndentSame indents them as far as the line's own indentation.
	WrapIndentSame WrapIndent = iota
	// WrapIndentNone starts them at the left edge of the text.
	WrapIndentNone
	// WrapIndentDeeper indents them one level (TabSize columns) more than
	// the line.
	WrapIndentDeeper
)

// LineNumbers is how the gutter numbers lines.
type LineNumbers uint8

const (
	LineNumbersOn LineNumbers = iota
	LineNumbersRelative
	LineNumbersOff
)

// Whitespace is where spaces and tabs show.
type Whitespace uint8

const (
	WhitespaceSelection Whitespace = iota
	WhitespaceNone
	WhitespaceAll
	WhitespaceTrailing
	// WhitespaceBoundary shows whitespace but single spaces between
	// words.
	WhitespaceBoundary
)

// CursorShape is the shape of an editor's carets, as Zed's CursorShape
// and the terminal's CursorStyle.
type CursorShape uint8

const (
	// CursorBar is a bar before the character at the caret.
	CursorBar CursorShape = iota
	// CursorBlock covers the character after the caret, a space's width
	// at the end of a line, translucent so that the character shows. An
	// editor without the keyboard focus outlines it, as Vim's and Zed's
	// do.
	CursorBlock
	// CursorUnderline underlines the character after the caret.
	CursorUnderline
	// CursorNone hides the carets without arming the blink timer, as
	// when the app draws its own carets over the editor.
	CursorNone
)

// GutterMark marks a line in the gutter.
type GutterMark struct {
	Line  int
	Color style.Color
	// Icon is the shape drawn in Color; the zero value is a dot. The gutter
	// widens to make room for an icon.
	Icon GutterIcon
	// Tooltip shows by the mark while the pointer rests on it, as an
	// element's tooltip does (ui.Element.Tooltip), and describes it to
	// assistive technology.
	Tooltip string
}

// LineBackground fills lines First to Last, from 0, with Color. The lines
// are those of the text when it is set: an edit adding or removing lines
// above them doesn't move them.
type LineBackground struct {
	First, Last int
	Color       style.Color
}

// TextBackground fills bytes Start to End of the text with Color. Ranges
// past the end of the text, as an edit leaves them until they are
// computed again, are cut to it; empty ones fill nothing. A range across
// lines fills the text of each, not past its end.
type TextBackground struct {
	Start, End int
	Color      style.Color
}

func (st *State) options() options {
	scrollMargin := defaultScrollMargin
	if st.ScrollMargin > 0 {
		scrollMargin = st.ScrollMargin
	} else if st.ScrollMargin < 0 {
		scrollMargin = 0
	}
	return options{
		readOnly: st.ReadOnly, font: st.Font, lineHeight: st.LineHeight, tabSize: st.TabSize, indent: st.Indent,
		wrap: st.SoftWrap, wrapColumn: st.WrapColumn, wrapIndent: st.WrapIndent, textAlign: st.TextAlign, lineNumbers: st.LineNumbers, whitespace: st.Whitespace,
		noInvisibles: st.NoInvisibleCharacters, wrapGuides: st.WrapGuides, indentGuides: !st.NoIndentGuides, stickyScroll: !st.NoStickyScroll,
		scrollPastEnd: !st.NoScrollPastEnd && !st.FitContent, scrollMargin: scrollMargin,
		keepScrollbars: st.KeepScrollbars, hideScrollbars: st.NoScrollbars, noScrollbarCarets: st.NoScrollbarCarets, scrollbar: st.Scrollbar, scrollMarks: st.ScrollMarks,
		autoClose: !st.NoAutoClose, noCommentAtEnd: st.NoExtendCommentsAtEnd,
		folding: !st.NoFolding, keepFoldMarkers: st.KeepFoldMarkers,
		bracketColors: st.BracketColors, activeLine: !st.NoActiveLine, cursorShape: st.CursorShape, fitContent: st.FitContent,
		smoothCaret: st.SmoothCaret,
		placeholder: st.Placeholder, label: st.Label, theme: st.Theme, bindings: st.Bindings, multiCursorModifier: st.MultiCursorModifier, gutterMarks: st.GutterMarks,
		backgrounds: st.LineBackgrounds, textBgs: st.TextBackgrounds, semantic: st.SemanticTokens, diffBase: st.DiffBase, changeColumn: st.ChangeColumn, onCompletion: st.OnCompletion, onHover: st.OnHover, onDefinition: st.OnDefinition,
		hoverDelay: st.HoverDelay, noPointerHover: st.NoPointerHover,
		noDefinitionClick: st.NoDefinitionClick, noDefinitionLink: st.NoDefinitionLink,
		onGutterClick: st.OnGutterClick, markColumn: st.GutterMarkColumn, markHint: st.GutterMarkHint, onMarkClick: st.OnGutterMarkClick, contextMenu: st.ContextMenu, onInput: st.OnInput, noInputMethod: st.NoInputMethod, minDigits: gutterDigits(st.GutterDigits), gutterPad: st.GutterPadding,
		renderFindBar: st.RenderFindBar, renderGoToLine: st.RenderGoToLine,
		renderCompletions: st.RenderCompletions, renderHover: st.RenderHover,
	}
}

// Selections returns the editor's selections, in order.
func (st *State) Selections() []Selection {
	st.read()
	st.ed.track()
	out := make([]Selection, len(st.ed.sels))
	for i, s := range st.ed.sels {
		out[i] = Selection{Anchor: s.anchor, Head: s.head}
	}
	return out
}

// Selection returns the newest selection, the one input methods and
// scrolling follow. Like Selections, CursorPos and SelectedText, a
// binding reading it follows the selections.
func (st *State) Selection() Selection {
	st.read()
	st.ed.track()
	p := st.ed.primary()
	return Selection{Anchor: p.anchor, Head: p.head}
}

// SetSelections sets the selections, the last the newest, and scrolls
// it into view.
func (st *State) SetSelections(sels ...Selection) {
	st.ensure()
	if len(sels) == 0 {
		return
	}
	n := st.ed.view.text.Len()
	out := make([]sel, len(sels))
	for i, s := range sels {
		out[i] = st.ed.newSel(max(0, min(s.Anchor, n)), max(0, min(s.Head, n)))
	}
	st.ed.setSels(out, revealFit)
	st.ed.update()
}

// Select selects the text from start to end, a caret alone at end when
// they are equal.
func (st *State) Select(start, end int) { st.SetSelections(Selection{Anchor: start, Head: end}) }

// Cursor returns the offset of the newest caret.
func (st *State) Cursor() int { return st.Selection().Head }

// CursorPos returns the line and column of the newest caret.
func (st *State) CursorPos() Pos {
	st.read()
	st.ed.track()
	return posOf(st.ed.view.text, st.ed.primary().head)
}

// SelectedText returns the text of the selections, joined by newlines.
func (st *State) SelectedText() string {
	st.read()
	st.ed.track()
	return st.ed.selectedText()
}

// Composing reports whether an input method is composing text in the
// editor, its marked text not yet committed or cancelled: a live preview
// can keep its markers as they are until it ends. Like Selection, a
// binding reading it follows the composition.
func (st *State) Composing() bool {
	st.ed.track()
	return st.ed.markedActive && len(st.ed.marked) > 0
}

// MarkedRange returns the bytes an input method composes at the newest
// selection, as Selection's offsets count them, and false when none
// does. A binding reading it follows the composition.
func (st *State) MarkedRange() (start, end int, ok bool) {
	st.ed.track()
	if !st.ed.markedActive || len(st.ed.marked) == 0 {
		return 0, 0, false
	}
	m := st.ed.marked[min(newest(st.ed.sels), len(st.ed.marked)-1)]
	return m.Start, m.End, true
}

// Insert replaces each selection with text, as typing or pasting it.
func (st *State) Insert(text string) {
	st.ensure()
	st.ed.retry(func() bool { st.ed.paste(text, false); return true })
	st.ed.update()
}

// Run runs a command as its key would, and reports whether it did
// something.
func (st *State) Run(cmd Command) bool {
	st.ensure()
	ok := st.ed.runRetried(cmd)
	if ok {
		st.ed.update()
	}
	return ok
}

// GoTo puts the caret at a line and column, from 0, and scrolls it to
// the middle of the editor: an editor as high as its lines has no scroll
// of its own, so the containers around it take the line into view.
func (st *State) GoTo(p Pos) {
	st.ensure()
	off := offsetOf(st.ed.view.text, p)
	st.ed.setSels([]sel{st.ed.newSel(off, off)}, revealCenter)
	st.ed.askRevealNow(off)
	st.ed.update()
}

// ScrollTo scrolls a line to the top of the editor. The position asked
// for stands, as SetScrollY's does, though the editor is there already:
// it drops a pending reveal of the selections.
func (st *State) ScrollTo(line int) {
	st.ensure()
	st.ed.reveal, st.ed.keepScrollX = revealNone, false
	st.ed.setScroll(st.ed.view.heights.top(line))
	st.ed.notifyScroll()
}

// ScrollY returns how far the editor's lines are scrolled up, in DIPs, 0
// for an editor as high as its lines (FitContent); SetScrollY scrolls
// them, as far as they scroll, as editors side by side scroll together.
// A binding reading ScrollY follows vertical scrolling.
func (st *State) ScrollY() float64 {
	st.ed.trackScroll()
	return st.ed.scrollY
}

func (st *State) SetScrollY(y float64) {
	st.ensure()
	st.ed.reveal, st.ed.keepScrollX = revealNone, false
	st.ed.setScroll(y)
	st.ed.notifyScroll()
}

// ScrollX returns how far the editor's lines are scrolled sideways, in
// DIPs, 0 when SoftWrap is on; MaxScrollX returns how far they scroll, as
// the last frame laid them out, 0 when they fit or wrap, as an OnScroll
// around the editor reads whether a sideways swipe is the editor's.
// SetScrollX scrolls them, clamped to how far they scroll once the
// visible lines are laid out. It overrides a pending horizontal reveal of
// the selections without cancelling vertical scrolling. Bindings reading
// ScrollX or MaxScrollX follow horizontal scrolling and viewport changes.
func (st *State) ScrollX() float32 {
	st.ed.trackScroll()
	return st.ed.scrollX
}

func (st *State) MaxScrollX() float32 {
	st.ed.trackScroll()
	return st.ed.laidScrollX()
}

func (st *State) SetScrollX(x float32) {
	if math.IsNaN(float64(x)) {
		return
	}
	st.ensure()
	defer st.ed.notifyScroll()
	st.ed.unclampedX = 0
	if st.SoftWrap != st.ed.toggledWrap {
		st.ed.scrollX = 0
		return
	}
	if x < 0 {
		x = 0
	}
	st.ed.scrollX = x
	if st.ed.reveal != revealNone {
		st.ed.keepScrollX = true
	}
}

// ViewportHeight returns the height of the part of the text the editor
// shows, in DIPs, as the last frame laid it out: from ScrollY to ScrollY
// plus ViewportHeight, against LineTop, is what is in view, as a minimap
// beside the editor shows it. An editor as high as its lines
// (FitContent) is that high.
func (st *State) ViewportHeight() float64 { return float64(st.ed.viewH) }

// LineTop returns the top of a line, from 0, in DIPs below the top of the
// first, as the last frame laid the lines out: less ScrollY, it is where
// the line shows in the editor. The lines a fold hides take no room, and
// LineTop of the count of lines is the height of them all. With SoftWrap,
// the lines of a long text far from the view may take the rows they are
// estimated to for a few frames, until they are measured.
func (st *State) LineTop(line int) float64 {
	st.read()
	return st.ed.view.heights.top(line)
}

// TextX returns where the text starts in the editor's content box, right
// of the gutter, in DIPs, as the last frame laid it out. Unlike a Rect, it stays
// as the text scrolls sideways: what belongs to a line rather than to a
// place in it, as a mark beside its number, is drawn left of TextX at the
// Y of the line's Rect.
func (st *State) TextX() float32 { return st.ed.textX }

// GutterWidth returns the gutter's width in DIPs as the last frame laid
// it out. The gutter starts at the left edge of the editor's content box,
// inside its border and padding. It stays fixed during horizontal
// scrolling. The width is zero without a gutter.
func (st *State) GutterWidth() float32 { return st.ed.gutterW }

// ColumnX returns the x coordinate of a zero-based guide column, in DIPs
// from the left edge of the editor's content box, inside its border and
// padding. It gives the scrolled position before pixel rounding. Use
// Rect for the position of a byte offset.
func (st *State) ColumnX(col int) float32 {
	return st.ed.columnX(st.TextX()-st.ScrollX(), col)
}

// Rect returns where the caret at byte offset off shows, in DIPs from the
// top left of the editor's content box, as the last frame laid it out, and
// whether its line shows: a line a fold hides doesn't. It is as high as
// the row containing off. A hosted frame around text draws its edges
// from the Rect of its first and last offsets, in an element's DrawOver.
// For a line far from the view with SoftWrap, Y may be an estimate for a
// few frames, as LineTop's is.
func (st *State) Rect(off int) (ui.Rect, bool) {
	st.read()
	off = max(0, min(off, st.ed.view.text.Len()))
	r, ok := st.ed.caretRect(off)
	if !ok {
		return ui.Rect{}, false
	}
	r.X += st.ed.textX - st.ed.scrollX
	r.Y -= float32(st.ed.scrollY)
	return r, true
}

// OffsetAt returns the byte offset at p and whether p is over the text.
// Like Rect, it uses DIPs from the top left of the editor's content box.
// OnInput pointer events use the outer box. Subtract the editor's left
// border and padding from X and its top border and padding from Y.
func (st *State) OffsetAt(p ui.Point) (int, bool) {
	st.read()
	ed := &st.ed
	if !(ui.Rect{W: ed.r.W, H: ed.r.H}).Contains(p) || ed.regionAt(p.X, p.Y) != regionText {
		return 0, false
	}
	v := &ed.view
	n := v.text.LineCount()
	if n == 0 {
		return 0, false
	}
	cx, cy := ed.toContent(p.X, p.Y)
	scrollY := float32(ed.scrollY)
	standInHit := func(line int) (int, bool) {
		rep, ok := ed.standIn(line)
		if !ok {
			return 0, false
		}
		cr := ed.standInCaretRect(rep)
		r := ui.Rect{X: cr.X + ed.textX - ed.scrollX, Y: cr.Y - scrollY, W: cr.W, H: cr.H}
		if r.Contains(p) {
			return rep.Start, true
		}
		return 0, false
	}
	line := v.heights.lineAt(cy)
	g := v.heights.geometry(line)
	// Align line selection with Rect's float32 y-float32(scrollY) boundaries.
	if g.hidden || p.Y >= float32(g.below)-scrollY-1 {
		for next := line + 1; next < n; next++ {
			ng := v.heights.geometry(next)
			if ng.hidden {
				if off, ok := standInHit(next); ok {
					return off, true
				}
				continue
			}
			if p.Y >= float32(ng.rows)-scrollY {
				line, g = next, ng
			}
			break
		}
	}
	if !g.hidden && p.Y < float32(g.rows)-scrollY {
		for prev := line - 1; prev >= 0; prev-- {
			pg := v.heights.geometry(prev)
			if pg.hidden {
				if off, ok := standInHit(prev); ok {
					return off, true
				}
				continue
			}
			if p.Y < float32(pg.below)-scrollY {
				line, g = prev, pg
			}
			break
		}
	}
	if g.hidden {
		return standInHit(line)
	}
	l := v.line(line)
	lh := l.rowHeight
	rowTop := func(i int) float32 { return float32(g.rows+float64(i)*float64(lh)) - scrollY }
	ri := max(0, min(int((cy-g.rows)/float64(lh)), len(l.rows)-1))
	if ri+1 < len(l.rows) && p.Y >= rowTop(ri+1) {
		ri++
	} else if ri > 0 && p.Y < rowTop(ri) {
		ri--
	}
	rowY := rowTop(ri)
	if p.Y < rowY || p.Y >= rowY+lh {
		return 0, false
	}
	row := &l.rows[ri]
	if cx > row.indent+row.width+v.charWidth/2 || (v.align != style.Start && cx < row.indent-v.charWidth/2) {
		return 0, false
	}
	d := v.dispAt(l, row, cx)
	off := l.start + l.fromDisp(d)
	if ri == len(l.rows)-1 && off == v.text.LineEnd(line) {
		if cr, ok := ed.caretRect(off); ok && cx > cr.X+v.charWidth/2 {
			return 0, false
		}
	}
	return off, true
}

// Find opens the find bar with query, and selects its first match after
// the caret.
func (st *State) Find(query string) {
	st.ensure()
	f := &st.ed.find
	f.open, f.query, f.stale = true, query, true
	f.step(&st.ed, 1)
	st.ed.update()
}

// FindQuery returns the editor's current find query and options.
func (st *State) FindQuery() FindQuery { return st.ed.find.queryState() }

// SetFindQuery sets what FindNext and FindPrevious search for, without
// opening the find bar or moving the selection.
func (st *State) SetFindQuery(q FindQuery) {
	st.ed.find.setQuery(q)
	st.ed.update()
}

// FindMatches returns how many matches the find bar has, and which is
// chosen, from 0.
func (st *State) FindMatches() (count, current int) {
	st.read()
	f := &st.ed.find
	if !f.open {
		return 0, 0
	}
	f.search(&st.ed)
	return len(f.matches), f.current
}

// Fold folds the lines indented under line, up to its closing bracket,
// or the run of imports it starts, as the gutter's marker does; Unfold
// unfolds them. NoFolding stops the folding commands, not these.
func (st *State) Fold(line int) {
	st.ensure()
	if !st.ed.isFolded(line) {
		st.ed.toggleFoldLine(line)
		st.ed.update()
	}
}

func (st *State) Unfold(line int) {
	st.ensure()
	if st.ed.isFolded(line) {
		st.ed.toggleFoldLine(line)
	}
}

// FoldImports folds the first run of imports of the text, or the first
// import alone by its brackets, as editors can on opening a file
// (Language's Imports).
func (st *State) FoldImports() {
	st.ensure()
	ed := &st.ed
	l := ed.language()
	if l == nil || l.Imports == nil {
		return
	}
	r := &ed.view.text
	for line := range r.LineCount() {
		if !ed.isImport(l, line) {
			continue
		}
		if !ed.isFolded(line) {
			ed.toggleFoldLine(line)
			ed.update()
		}
		return
	}
}

// Folded returns the lines folds start at.
func (st *State) Folded() []int {
	var out []int
	for _, f := range st.ed.folds {
		out = append(out, f.start)
	}
	slices.Sort(out)
	return out
}

// SetDiagnostics shows diagnostics of the text at version, the buffer's
// Version when they were made: those of an older version move with the
// edits since, as a language server's that arrive late.
func (st *State) SetDiagnostics(version uint64, ds []Diagnostic) {
	st.ensure()
	ed := &st.ed
	ed.sync()
	ds = slices.Clone(ds)
	if version != ed.view.version {
		// Moved through the edits since, up to the text the editor shows.
		entries, _, ok := st.Buffer.entriesSince(version)
		if !ok {
			return
		}
		for _, e := range entries {
			if e.version > ed.view.version {
				break
			}
			for i := range ds {
				d := &ds[i]
				d.Start, d.End = mapOffset(d.Start, e.changes, biasRight), mapOffset(d.End, e.changes, biasLeft)
				d.End = max(d.End, d.Start)
			}
		}
	}
	slices.SortStableFunc(ds, func(a, b Diagnostic) int { return a.Start - b.Start })
	ed.diags = ds
}

// Diagnostics returns the diagnostics shown, where the edits since moved
// them.
func (st *State) Diagnostics() []Diagnostic { return slices.Clone(st.ed.diags) }

// ShowCompletions shows completions of the word before the caret, which
// starts at offset start (the request's Offset less its Prefix), or -1
// for the word there now. Typing filters them; an empty list closes them.
func (st *State) ShowCompletions(start int, items []Completion) {
	st.ensure()
	st.ed.sync()
	st.ed.showCompletions(start, items)
}

// ShowHover shows what the text from start to end is: text in the
// editor's font, and what build adds, as a hover of a language server.
func (st *State) ShowHover(start, end int, text string, build func()) {
	st.ensure()
	h := &st.ed.hover
	h.shown, h.start, h.end, h.text, h.build = true, start, end, text, build
	if h.diags == nil {
		h.diags = st.ed.diagnosticsAt(start)
	}
}

// SetInlays shows inlay hints in the lines, as types and parameter
// names: they move with the edits until set again.
func (st *State) SetInlays(inlays []Inlay) {
	st.ensure()
	st.ed.setInlays(inlays)
}

// SetReplacements shows ranges of the text as something else, as text,
// as an element, or as nothing, as a Markdown editor hides the marks of
// emphasis and draws a check box in place of "[ ]": they move with the
// edits until set again, as inlays do. Set them again as the text or the
// selections change, as such an editor shows the marks of the lines with
// a caret. Empty ranges, and ranges overlapping one before them, are left
// out.
//
// A range may cover lines: the lines it covers from their start through
// their newline show no rows, as folded ones, but the one it starts on
// when it shows something there; the line it ends in shows what follows
// it.
func (st *State) SetReplacements(rs []Replacement) {
	st.ensure()
	st.ed.setReplacements(rs)
	// Their elements are made again with the Content set now.
	st.ed.dropElems(false)
}

// Replacements returns the replacements shown, where the edits since
// moved them.
func (st *State) Replacements() []Replacement { return slices.Clone(st.ed.view.repls) }

// SetBlocks shows elements between the lines of the text, as an image
// under the line naming it: each as high as its element is laid out, and
// only those in view built. They move with the edits until set again, a
// block going with its line's text. Deleting that line attaches the block
// to the surviving line at that position, with Above unchanged.
// Set them again as the text changes: those at the place of one shown
// keep its height, so this is cheap in every frame, and their elements
// are made anew with their Content. Those with the Key of one shown keep
// its element and height wherever they go (Block.Key).
// Blocks of lines that don't exist are left out.
//
// A block on a line a replacement hides shows in place of the lines the
// replacement covers, as a table drawn in place of its source; a fold
// hides the blocks of its lines.
func (st *State) SetBlocks(blocks []Block) {
	st.ensure()
	st.ed.setBlocks(blocks)
	st.ed.dropBlockElems()
}

// Blocks returns the blocks shown, where the edits since moved them.
func (st *State) Blocks() []Block {
	st.read()
	out := make([]Block, len(st.ed.view.blocks))
	for i := range out {
		out[i] = st.ed.view.blocks[i].Block
	}
	return out
}

// SetLineStyles draws lines in other fonts, as a Markdown editor's
// headings in larger type: each line's rows are as high as its style
// makes them, and only the lines in view are laid out still. They move
// with the edits until set again, a style going with its line's text.
// Set them again as the text changes: setting the same styles costs
// nothing, and a change lays out again only the lines whose style
// changed. Styles of lines that don't exist are left out, and the last
// given for a line wins. A diff's sides take none.
//
// The gutter numbers styled lines in the editor's font, on the baseline
// of their first row, and a replacement's element without a Width is as
// wide as the line's rows are high.
func (st *State) SetLineStyles(styles []LineStyle) {
	st.ensure()
	st.ed.setLineStyles(styles)
}

// LineStyles returns the styles shown, where the edits since moved them.
func (st *State) LineStyles() []LineStyle {
	st.read()
	out := make([]LineStyle, len(st.ed.view.lineStyles))
	for i, s := range st.ed.view.lineStyles {
		out[i] = s.LineStyle
	}
	return out
}

// SetSuggestion shows text at offset, muted, as an edit prediction:
// Tab inserts it, and an edit or a move of the caret drops it. An empty
// text takes it away.
func (st *State) SetSuggestion(offset int, text string) {
	st.ensure()
	st.ed.setSuggestion(offset, text)
}

// Focused reports whether the editor had the keyboard focus in the last
// frame.
func (st *State) Focused() bool { return st.ed.focused }

// VisibleLines returns the first and the last line, from 0, that the
// last frame showed, those hidden by folds among them. A binding reading
// VisibleLines follows scrolling and viewport changes.
func (st *State) VisibleLines() (first, last int) {
	st.ed.trackScroll()
	return st.ed.shown[0], st.ed.shown[1]
}

// ensure readies the state for methods called before the editor is
// built.
func (st *State) ensure() {
	if st.Buffer == nil {
		st.Buffer = NewBuffer("")
	}
	ed := &st.ed
	t := ed.uiTheme
	if t == nil {
		t = ui.LightTheme()
	}
	if ed.view.buf != st.Buffer || ed.sels == nil {
		if ed.unwatch != nil && ed.view.buf != st.Buffer {
			// Another buffer: the editor follows its edits now.
			ed.unwatch()
			ed.unwatch = st.Buffer.watch(ed.watchBuffer(ed.c))
		}
		ed.init(st.Buffer, st.options(), t)
	} else if ed.opts != nil {
		ed.o = ed.opts()
	} else {
		ed.o = st.options()
	}
	ed.sync()
	// What the caller changes shows in the next frame.
	ed.update()
}

// read readies the state for methods that only read it: nothing they do
// shows, so the editor is laid out again only for an edit of the buffer it
// hadn't followed yet, which followBuffer then takes for followed.
func (st *State) read() {
	ed := &st.ed
	if ed.c == nil || ed.view.buf != st.Buffer || ed.sels == nil {
		st.ensure()
		return
	}
	version := ed.view.version
	ed.sync()
	if ed.view.version != version {
		ed.update()
	}
}

// gutterDigits is the gutter's digits for State.GutterDigits: three when it
// is not set.
func gutterDigits(n int) int {
	if n < 1 {
		return 3
	}
	return n
}

// Version returns the version of the buffer's text: a binding reading it
// follows the edits, as a status bar of the line count or a file's mark
// of unsaved changes (Buffer.Modified).
func (st *State) Version() uint64 {
	st.read()
	st.ed.track()
	return st.Buffer.Version()
}

// Refresh shows the State's options as they are now: an editor reads its
// fields as it is made, and as the State's methods that change it are
// called, so a change of a field alone shows once Refresh is called, as
// the editor is retained, not built again every frame.
func (st *State) Refresh() { st.ensure() }
