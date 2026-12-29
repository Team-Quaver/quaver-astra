package editor

import (
	"sort"
	"strconv"
	"time"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// DiffState is a diff viewer's state, kept by the app across
// frames: the texts it compares, its options, and what it keeps of its
// own, as the lines expanded and its scroll position. Zero options are
// the defaults, those of Pierre's diffs.
type DiffState struct {
	// Old and New are the texts compared; empty buffers are made when
	// nil. New is the one edited when Editable, Old when
	// EditableOriginal, and either can be the buffer of an editor's too:
	// an edit in either shows in both. An empty text has no lines, as of
	// a file added or deleted: its side shows and numbers none, unless
	// editable, where typing starts on the line it shows.
	Old, New *Buffer
	// Layout shows the texts side by side, or one over the other.
	Layout DiffLayout
	// SplitPercent is the percentage of a split view's width the old
	// side takes, from 0 to 100, half when 0: the user drags the line
	// between the sides to change it, or moves it with the arrows once it
	// has the keyboard focus, as ui.SplitPercent's divider, and the app
	// keeps it to show the sides as the user left them. Each side keeps
	// the room of its gutter and 12 columns of text, or SideMin, where the
	// view is wide enough for both, and the share is kept for when it is
	// again.
	SplitPercent float32
	// SideMin is the least width of each side of a split view, in DIPs,
	// as for the cards an app shows by a side's lines: the line between
	// the sides stops there, as the user drags it and as the arrows move
	// it, and its range, which assistive technology reads, ends there; a
	// share past it shows there, and is kept. Under a side's own least
	// room it changes nothing.
	SideMin float32
	// Editable lets the new text be edited where it shows, with all an
	// editor does; the diff follows as it is typed. It also shows the empty
	// line after each text's final newline, where typing adds a line,
	// which a diff that is not editable leaves out, as git diff does: it
	// compares lines with their line feeds, and marks a last line without
	// one "No newline at end of file".
	Editable bool
	// EditableOriginal lets the old text be edited too, where a split
	// view shows it, as a tool comparing two texts the user types in both
	// of: as Monaco's diff editor's originalEditable. A unified view
	// shows the old lines only as deleted ones, which stay read-only. Like
	// Editable, it shows the empty line after each text's final newline.
	EditableOriginal bool
	// IgnoreWhitespace ignores ASCII whitespace within lines when finding
	// changes. It affects the viewer, Hunks and Stats.
	// Use it as a review option: whitespace can change what code means.
	// A partial patch shown with SetPatch uses the patch's own changes.
	IgnoreWhitespace bool
	// Inline highlights what changed within changed lines.
	Inline DiffInline
	// Indicators mark changed lines: with bars, + and -, or nothing.
	Indicators DiffIndicators
	// ContextLines is how many unchanged lines show around changes, 3
	// when 0, none when negative; the others collapse into separators
	// that expand them, ExpansionLines (100 when 0) a click, all of them
	// with Shift. ExpandUnchanged shows them all.
	ContextLines    int
	ExpansionLines  int
	ExpandUnchanged bool
	// Connectors widens the line between the sides of a split view into a
	// column where a band joins each change on the old side to its place on
	// the new one, as an IDE's diff does: each side is then as high as its
	// own lines, without fillers, and the sides scroll together.
	Connectors bool
	// NoBackground leaves changed lines without their tint, and
	// NoLineNumbers the gutter without numbers.
	NoBackground  bool
	NoLineNumbers bool
	// Wrap wraps long lines rather than scrolling them sideways.
	Wrap bool
	// FitContent makes the viewer as high as its lines, as a file of a
	// list of them, rather than scrolling them itself. The containers
	// around it scroll it: its find bar and go to line bring their text
	// into view through them, and the bars stick to the top of the part
	// of the diff those containers show.
	FitContent bool
	// ScrollPastEnd lets the lines scroll up until the last is at the top,
	// as State's do unless NoScrollPastEnd, so that GoToHunk can bring a
	// change near the end to the middle of the view too.
	ScrollPastEnd bool
	// NoCaretFind opens the find bar without the word at the caret: only
	// a selection seeds its query. A caret in a diff is often where it was
	// left, not on something to search for.
	NoCaretFind bool
	// KeepScrollbars and NoScrollbars are those of State: the scroll
	// bars stay with the pointer away, or are taken away with their room.
	KeepScrollbars bool
	NoScrollbars   bool
	// NoInvisibleCharacters is that of State, for both sides.
	NoInvisibleCharacters bool
	// ScrollMarks adds app marks, such as review comments, to the
	// shared vertical scroll bar. Both sides use the diff's row
	// positions, including collapsed context and unified deletions. The
	// first 2,000 marks draw in order beneath the thumb.
	ScrollMarks []DiffScrollMark
	// Font, LineHeight, TabSize and Theme are those of State.
	Font       Font
	LineHeight float32
	TabSize    int
	Theme      *Theme
	// BracketColors is State's BracketColors, for both sides.
	BracketColors bool
	// Bindings add key bindings to the editors of the sides.
	Bindings []Binding
	// MultiCursorModifier is State's MultiCursorModifier, applied to both
	// sides.
	MultiCursorModifier ui.Modifiers
	// HunkActions shows Revert and Keep on the change under the pointer,
	// or the caret's, which put the old lines back in New, or make the
	// new lines Old's, as an agent's changes are reviewed.
	HunkActions bool
	// LineActions show what RenderLineActions makes at the right edge of
	// the row of a line of a side, as the buttons a merge tool puts on a
	// conflict marker: they take no room of their own and follow the line
	// as the sides scroll, edit and rewrap, the old side's on its rows of
	// a unified view too. RenderLineActions is given the element placed
	// there to fill, once as it comes into view: give an action another
	// Key for another look.
	LineActions       []DiffLineAction
	RenderLineActions func(bar ui.Element, a DiffLineAction)
	// Flagged marks lines of the sides in the warning color, as those of a
	// merge conflict. A unified view marks the old side's on its rows too.
	Flagged []DiffFlag
	// GutterMarks mark lines of the sides in their gutters, as State's
	// GutterMarks do: a dot or an icon in its color, with its Tooltip, as
	// of a finding of a linter or a scanner on a line. Lines are numbered
	// as Flagged's. A unified view shows the old side's on its rows too:
	// an unchanged line's, and a deleted line's in its block.
	GutterMarks []DiffGutterMark
	// LineSelection lets the numbers of lines be clicked and dragged to
	// select lines, which OnLineSelection reports. A drag selects from the
	// line pressed to the one under the pointer, on the side it started
	// on, and scrolls the view while it is held above or below it;
	// DraggingLines reports it. A finger drags the numbers too, and
	// scrolls the view from elsewhere. Clicking the number of the one line
	// selected clears the selection, which OnLineSelection reports with
	// the zero DiffLineRange; SelectedLines tells it from line 0 of Old.
	LineSelection   bool
	OnLineSelection func(DiffLineRange)
	// OnGutterButton shows a + on the gutter of the line under the
	// pointer, as to comment on it, and is called with the line when it
	// is clicked.
	OnGutterButton func(DiffLineRange)
	// Annotations show what RenderAnnotation builds under lines, as
	// comments of a review, as high as each asks; the other side of a
	// split view leaves the room empty. A non-nil DiffAnnotation.Key keeps
	// the annotation's element when its line changes.
	Annotations      []DiffAnnotation
	RenderAnnotation func(a DiffAnnotation)
	// OnView runs as a frame lays the diff out with its view elsewhere
	// than the last told: scrolled (ScrollY), resized (ViewportHeight),
	// or the diff grown or shrunk (LineTop of a side's count of lines),
	// as a minimap beside it follows it by painting again. It runs as the
	// frame lays out, before it paints.
	OnView func()

	// RenderSeparator, RenderHunkActions and RenderGutterButton build the
	// viewer's separators, the actions on a change and the gutter's
	// button in place of its own (DefaultSeparator, DefaultHunkActions
	// and DefaultGutterButton, which they can call to wrap them): each is
	// given the element the viewer places, to style and fill, and what
	// the part shows and does. A separator is as wide as the viewer, less
	// the room of the scroll bar's track while the viewer scrolls, and 32
	// DIPs high.
	RenderSeparator    func(sep ui.Element, s *DiffSeparator)
	RenderHunkActions  func(bar ui.Element, a *DiffHunkActions)
	RenderGutterButton func(btn ui.Element, line DiffLineRange)
	// RenderFindBar and RenderGoToLine build the bars of the sides'
	// editors, as State's.
	RenderFindBar  func(bar ui.Element, f *FindBar)
	RenderGoToLine func(bar ui.Element, g *GoToLineBar)

	model diffModel
	// changes is bumped as the changes found change, for the bindings
	// reading them (Hunks, Stats, Comparing); changedKey is what it was
	// bumped for.
	changes    *reactive.Signal[uint64]
	changedKey uint64
	eds        [2]editor // the old side's and the new side's
	sides      [2]diffSide
	oldView    view // the old text, for its lines in a unified view
	// deletedTops are, for each hunk, the tops of its deleted lines in a
	// unified view from the top of their block, and the block's bottom
	// last, as prepare placed them.
	deletedTops [][]float64
	scroll      sharedScroll
	split       diffSplit
	// bridge is the column of Connectors between the sides, bridged what
	// it painted of, and bridgeOn whether it shows, which hides the line
	// between the sides.
	bridge   ui.Element
	bridged  bridgeKey
	bridgeOn *ui.Signal[bool]
	// revealed are the unchanged lines expanded, in the old text, which
	// edits of the new text leave where they are; revealedVer is the old
	// text's version they are of.
	revealed    []lineSpan
	revealedVer uint64
	revealedOf  *Buffer
	expandV     int
	// keep is the line the next layout leaves where it was in the view.
	keep     *keptLine
	selected DiffLineRange
	hasSel   bool
	// extraSel are further ranges painted as selected, beside the one the
	// clicks and keys extend (SetExtraSelectedLines).
	extraSel []DiffLineRange
	// findMirrored says the old side's find was opened by syncFind, and
	// syncingFind that syncFind runs.
	findMirrored, syncingFind bool
	// selAnchor is the line of selected a drag or Shift-click extends
	// from: the one pressed, or the end Shift-click left in place.
	selAnchor int
	// oldActive is set while the old side of a split view has the
	// keyboard, and stays after it goes, until the new side has it.
	oldActive  bool
	prepared   diffPrepared
	wrapBounds [2]diffWrapBounds
	// Reusable scratch slices for prepare(), cloned in setSide only on change.
	prepHide   [2][]lineSpan
	prepSep    [2][]block
	prepBlks   [2][]block
	prepLate   [2][]block
	prepMerged [2][]block
	// placingSizes carries both split sides' target dimensions while
	// diffPlacer.Place places them so placing() never lays out a side
	// against the other side's stale width from the previous frame.
	placingSizes [2][2]float32
	placingBoth  bool
	// blocksV counts the blocks prepare made, and built is the geometry
	// the separators and buttons were built for, which a frame changing
	// it builds again (diffGeom).
	blocksV int
	built   diffGeom
	gapList []diffGap
	partial *diffPartial
	// endMark marks a last line without a final newline, in the
	// window's language (markEnds).
	endMark string

	// The retained view (diffmount.go): the window's context, the
	// viewer's element and its size, the sides' elements, the line
	// between them, and the elements over the lines, by what they show,
	// with the pass that placed them last.
	c             *ui.Context
	root, divider ui.Element
	grip, over    ui.Element
	bars          [2]ui.Element
	held          *ui.Signal[bool]
	move          func(dx float32)
	// told is the range and place of the divider assistive technology
	// was last told (tellRange).
	told [3]float32
	// watched are the texts the viewer follows the edits of, until
	// unwatch.
	watched [2]*Buffer
	unwatch func()
	// mounts counts the viewer's mounts: a cleanup leaves the viewer to
	// a mount made after its own.
	mounts        int
	sideEls       [2]ui.Element
	width, height float32
	elems         map[string]*elemNode
	owner         *reactive.Owner
	partsPass     int
	// pointerPart is the part the pointer is over (Revert and Keep, the gutter's
	// button), which keeps the change or the line it shows for, as the
	// pointer left the side for it.
	pointerPart overPart
	// pointerIn reports whether the pointer is anywhere over the viewer
	// (either side, the divider, a separator, an annotation or a bar), so
	// its shared scroll bars stay visible while the pointer moves across it.
	pointerIn bool
	// viewed is the view OnView was last told of: ScrollY,
	// ViewportHeight and the height of the whole diff.
	viewed [3]float64
}

// DiffLayout is how a diff viewer lays out its two texts.
type DiffLayout uint8

const (
	// DiffSplit shows the old text on the left and the new on the right,
	// their lines aligned.
	DiffSplit DiffLayout = iota
	// DiffUnified shows the new text, with the lines deleted from the
	// old above where they were.
	DiffUnified
)

// DiffInline is how a diff viewer highlights what changed within lines.
type DiffInline uint8

const (
	// DiffInlineWordAlt highlights words, joining those one character
	// apart, as "a b c" changed reads as one highlight.
	DiffInlineWordAlt DiffInline = iota
	// DiffInlineWord highlights each word changed.
	DiffInlineWord
	// DiffInlineWordLine highlights from the first word changed to the
	// last.
	DiffInlineWordLine
	// DiffInlineChar highlights characters.
	DiffInlineChar
	// DiffInlineNone highlights nothing within lines.
	DiffInlineNone
)

// DiffIndicators is how a diff viewer marks changed lines.
type DiffIndicators uint8

const (
	// DiffBars draws a bar at the gutter's edge, striped for deletions.
	DiffBars DiffIndicators = iota
	// DiffClassic shows + and - before the lines.
	DiffClassic
	// DiffNoIndicators marks lines by their background alone.
	DiffNoIndicators
)

// DiffSide is a side of a diff: the old text or the new.
type DiffSide uint8

const (
	DiffOld DiffSide = iota
	DiffNew
)

// DiffLineRange is lines Start to End, inclusive, from 0, of a side.
type DiffLineRange struct {
	Side       DiffSide
	Start, End int
}

// DiffAnnotation is room under a line of a side for what
// RenderAnnotation builds there, Height DIPs high. Key identifies it
// among the others. A non-nil Key keeps the same mounted element when Line
// changes, preserving what it holds, such as an input's caret. RenderAnnotation
// is not called again for that move: the a it received is the annotation from
// when the element was mounted, so content following the annotation's current
// data reads it by Key.
type DiffAnnotation struct {
	Side   DiffSide
	Line   int
	Height float32
	Key    any
}

// DiffLineAction is a place for what RenderLineActions makes on the line
// Line, from 0, of a side. Key tells it from the others.
type DiffLineAction struct {
	Side DiffSide
	Line int
	Key  any
}

// DiffFlag marks the lines First to Last, from 0, of a side as ones to look
// at, as the lines of a merge conflict: they take the warning color, and
// "!" for their sign where the diff has signs (DiffClassic).
type DiffFlag struct {
	Side        DiffSide
	First, Last int
}

// DiffGutterMark is a GutterMark on a line of a side of a diff.
type DiffGutterMark struct {
	Side DiffSide
	GutterMark
}

// DiffHunk is a change: the old lines OldStart to OldEnd, exclusive,
// replaced by the new lines NewStart to NewEnd.
type DiffHunk struct {
	OldStart, OldEnd, NewStart, NewEnd int
}

func (d *DiffState) context() int {
	switch {
	case d.ContextLines < 0:
		return 0
	case d.ContextLines == 0:
		return 3
	}
	return d.ContextLines
}

func (d *DiffState) expansionLines() int {
	if d.ExpansionLines <= 0 {
		return 100
	}
	return d.ExpansionLines
}

func (d *DiffState) ensure() {
	if d.Old == nil {
		d.Old = NewBuffer("")
	}
	if d.New == nil {
		d.New = NewBuffer("")
	}
	if pt := d.partial; pt != nil && (pt.old != d.Old || pt.new != d.New) {
		// Texts of the app's in place of a patch's.
		d.partial = nil
		d.prepared = diffPrepared{}
	}
	d.model.set(d.Old, d.New, !d.editable(), d.IgnoreWhitespace && d.partial == nil)
	d.model.update()
	// The lines revealed move with edits of the old text, as Keep makes,
	// and go with it.
	if d.revealedOf != d.Old {
		d.revealed, d.revealedOf, d.revealedVer = nil, d.Old, d.Old.Version()
		d.expandV++
	}
	if ver := d.Old.Version(); ver != d.revealedVer {
		if changes, _, ok := d.Old.changesSince(d.revealedVer); ok && len(d.revealed) > 0 {
			for _, cs := range changes {
				for i := range d.revealed {
					d.revealed[i] = lineSpan{mapLine(d.revealed[i].from, cs), mapLine(d.revealed[i].to, cs)}
				}
			}
		} else if !ok {
			d.revealed = nil
		}
		d.revealedVer = ver
		d.expandV++
	}
}

// Hunks returns the changes between the texts.
func (d *DiffState) Hunks() []DiffHunk {
	d.ensure()
	d.track()
	out := make([]DiffHunk, len(d.model.hunks))
	for i, h := range d.model.hunks {
		out[i] = DiffHunk{h.A0, h.A1, h.B0, h.B1}
	}
	return out
}

// Stats returns how many lines the changes add and delete. Like Hunks
// and Comparing, a binding reading it follows the changes as the viewer
// finds them, and as the editors of its buffers edit them.
func (d *DiffState) Stats() (added, deleted int) {
	d.ensure()
	d.track()
	return d.model.stats()
}

// Comparing reports whether the texts are being compared off the main
// thread, as large texts a window shows are: until they are, the viewer
// shows the changes found before, moved with the edits of either text
// since, and Hunks and Stats report those, or none when there were none
// or they could not be moved. The window draws again when the
// comparison is done.
func (d *DiffState) Comparing() bool {
	d.ensure()
	d.track()
	return d.model.comparing()
}

// Revert puts the old lines of hunk i back in New.
func (d *DiffState) Revert(i int) {
	defer d.update()
	d.ensure()
	d.model.revert(i)
}

// Accept makes the new lines of hunk i Old's, so it is no longer a
// change.
func (d *DiffState) Accept(i int) {
	defer d.update()
	d.ensure()
	d.model.accept(i)
}

// ExpandAll shows every unchanged line; CollapseAll collapses them again
// into separators.
func (d *DiffState) ExpandAll() {
	defer d.update()
	d.ensure()
	d.ExpandUnchanged = true
}

func (d *DiffState) CollapseAll() {
	defer d.update()
	d.ExpandUnchanged = false
	d.revealed, d.keep = nil, nil
	d.expandV++
}

// Expanded reports whether unchanged lines are shown that CollapseAll
// would collapse again: expanded by their separators, or by ExpandAll. A
// binding reading it follows it.
func (d *DiffState) Expanded() bool {
	d.ensure()
	d.track()
	return d.ExpandUnchanged || len(d.revealed) > 0
}

// SelectedLines returns the lines selected by their numbers, and whether
// there are.
func (d *DiffState) SelectedLines() (DiffLineRange, bool) { return d.selected, d.hasSel }

// DraggingLines reports whether a drag over the numbers of lines is
// selecting them, so that an app acting on the lines selected, as a git
// client staging them, can act once the drag is released: the frame the
// release brings reports false.
func (d *DiffState) DraggingLines() bool {
	for i := range d.eds {
		if g := &d.eds[i].gesture; g.active && g.drag != nil {
			return true
		}
	}
	return false
}

// SetSelectedLines selects lines, as clicking their numbers does; ok
// false clears the selection. It does not call OnLineSelection, which
// reports the user's changes, not the app's own.
func (d *DiffState) SetSelectedLines(r DiffLineRange, ok bool) {
	defer d.update()
	if r.End < r.Start {
		r.Start, r.End = r.End, r.Start
	}
	d.selected, d.hasSel, d.selAnchor = r, ok, r.Start
}

// SetExtraSelectedLines paints further line ranges as selected, beside the
// range SetSelectedLines holds. They only change how the lines look: clicks
// and keys still extend the one range, which a caller that keeps several
// independent selections uses as the latest. Pass nil to clear them.
func (d *DiffState) SetExtraSelectedLines(ranges []DiffLineRange) {
	d.extraSel = append(d.extraSel[:0:0], ranges...)
	d.update()
}

// flagged reports whether a line of a side is one of Flagged.
func (d *DiffState) flagged(side DiffSide, line int) bool {
	for _, f := range d.Flagged {
		if f.Side == side && line >= f.First && line <= f.Last {
			return true
		}
	}
	return false
}

// lineSelected reports whether a line of a side is painted as selected.
func (d *DiffState) lineSelected(side DiffSide, line int) bool {
	if d.hasSel && d.selected.Side == side && line >= d.selected.Start && line <= d.selected.End {
		return true
	}
	for _, r := range d.extraSel {
		if r.Side == side && line >= r.Start && line <= r.End {
			return true
		}
	}
	return false
}

// GoToHunk puts the caret of the active side (ActiveSide) at the start
// of hunk i and scrolls it to the middle of the view.
func (d *DiffState) GoToHunk(i int) {
	defer d.update()
	d.ensure()
	if i < 0 || i >= len(d.model.hunks) {
		return
	}
	h := d.model.hunks[i]
	side := d.ActiveSide()
	ed := d.editorOf(side)
	line := h.B0
	if side == DiffOld {
		line = h.A0
	}
	r := &ed.view.text
	off := r.LineStart(min(line, r.LineCount()-1))
	ed.setSels([]sel{ed.newSel(off, off)}, revealCenter)
}

// Focus gives the keyboard to the editor of the active side when the
// viewer is next built, so that its caret shows, as after GoToHunk from
// a button.
func (d *DiffState) Focus() {
	defer d.update()
	d.editorOf(d.ActiveSide()).refocus = true
}

// ScrollY returns how far the diff's rows are scrolled up, in DIPs, as the
// last frame laid them out, however they were scrolled: by the wheel, the
// keys, the scroll bar, GoToHunk or SetScrollY. It is the new side's, which
// the old side of a split view shares, 0 for a viewer as high as its lines
// (FitContent). SetScrollY scrolls them, as far as they scroll, as a
// minimap beside the diff does when it is clicked or dragged.
func (d *DiffState) ScrollY() float64 { return d.eds[1].scrollY }

func (d *DiffState) SetScrollY(y float64) {
	defer d.update()
	ed := d.editorOf(DiffNew)
	// The position asked for stands, as State.SetScrollY's does, though
	// the sides are there already or not laid out yet.
	d.eds[0].reveal, d.eds[1].reveal, d.keep = revealNone, revealNone, nil
	if d.Layout == DiffSplit && !d.FitContent {
		// Both sides, which the frame keeps together (sharedScroll).
		d.scroll.set(y)
		return
	}
	ed.setScroll(y)
}

// ScrollX returns how far the lines of a side are scrolled sideways, in
// DIPs, as the last frame laid them out, 0 when they wrap; MaxScrollX
// returns how far they scroll, 0 when they fit. A sideways scroll moves
// the side under the pointer as far as its own lines run; a unified view
// shows both sides' lines in one viewer. An app around the viewer reads
// them to leave it a touchpad's sideways swipe while the lines can still
// scroll that way: the app's OnScroll hears the swipe first.
func (d *DiffState) ScrollX(side DiffSide) float32 { return d.viewerOf(side).scrollX }

func (d *DiffState) MaxScrollX(side DiffSide) float32 { return d.viewerOf(side).laidScrollX() }

// viewerOf is the editor that shows the lines of side.
func (d *DiffState) viewerOf(side DiffSide) *editor {
	if d.Layout == DiffUnified {
		return &d.eds[DiffNew]
	}
	return &d.eds[side]
}

// ViewportHeight returns the height of the part of the diff the viewer
// shows, in DIPs, as the last frame laid it out: from ScrollY to ScrollY
// plus ViewportHeight, against LineTop, is what is in view. A viewer as
// high as its lines (FitContent) is that high.
func (d *DiffState) ViewportHeight() float64 { return float64(d.eds[1].viewH) }

// LineTop returns the top of a line of a side, from 0, in DIPs below the
// top of the diff's first row, as the last frame laid the diff out: less
// ScrollY, it is where the line shows in the viewer, as State's LineTop.
// The separators, the annotations and the room a split view leaves across
// from lines of the other side take their heights; unchanged lines
// collapsed into a separator take none, and are at its top. In a unified
// view, a line the new text deleted is among the deleted lines above its
// change, and an unchanged line of the old text where it is in the new.
// LineTop of a side's count of lines is the height of the whole diff, as
// a minimap scales it.
func (d *DiffState) LineTop(side DiffSide, line int) float64 {
	d.ensure()
	line = max(line, 0)
	h := &d.eds[1].view.heights
	switch {
	case side == DiffOld && d.Layout == DiffSplit:
		h = &d.eds[0].view.heights
	case side == DiffOld:
		if nl, ok := d.model.newLineOf(line); ok || line >= d.Old.LineCount() {
			if !ok {
				nl = h.n
			}
			return rowsTop(h, nl)
		}
		top, _ := d.deletedLineRows(line, d.shownLines(d.eds[1].view.text, false))
		return top
	}
	return rowsTop(h, line)
}

// rowsTop returns the top of the rows of line, below its blocks above;
// for a line collapsed into a separator, the separator's top; past the
// last line, the height of them all.
func rowsTop(h *heights, line int) float64 {
	if line >= h.n {
		return h.total()
	}
	if h.isHidden(line) {
		// The separator of the run is above the line after it, or, for
		// the run after the last change, below the line before it.
		i := sort.Search(len(h.hidden), func(i int) bool { return h.hidden[i].to >= line })
		span := h.hidden[i]
		sep := func(b *block) bool { return b.kind == blockSeparator && line >= b.from && line < b.to }
		if span.to+1 < h.n {
			if top, ok := blockTop(h, span.to+1, false, sep); ok {
				return top
			}
		}
		if span.from > 0 {
			if top, ok := blockTop(h, span.from-1, true, sep); ok {
				return top
			}
		}
	}
	return h.geometry(line).rows
}

// blockTop returns the top of the first block of line that is is, among
// those above it or those below, and whether there is one.
func blockTop(h *heights, line int, below bool, is func(b *block) bool) (float64, bool) {
	g := h.geometry(line)
	above, under := h.blocksOf(line)
	blks, top := above, g.top
	if below {
		blks, top = under, g.below
	}
	for i := range blks {
		if is(&blks[i]) {
			return top, true
		}
		top += float64(blks[i].height)
	}
	return 0, false
}

// deletedLineRows returns the top and bottom of a deleted line's text
// in the unified view's block for its change.
func (d *DiffState) deletedLineRows(line, newLines int) (top, bottom float64) {
	ed := &d.eds[1]
	h := &ed.view.heights
	i := d.model.oldHunkAfter(line)
	if i >= len(d.model.hunks) || line < d.model.hunks[i].A0 {
		return h.total(), h.total()
	}
	hk := d.model.hunks[i]
	at, below := deletedAt(hk.B0, newLines)
	// An edit since the last frame can leave the block at its former
	// position or with a different range. Use the last layout's tops.
	var blk block
	top, ok := blockTop(h, at, below, func(b *block) bool {
		blk = *b
		return b.kind == blockDeleted && b.hunk == i
	})
	if !ok || line < blk.from || line >= blk.to || i >= len(d.deletedTops) || line-blk.from+1 >= len(d.deletedTops[i]) {
		y := h.geometry(at).rows
		return y, y
	}
	tops := d.deletedTops[i]
	row := line - blk.from
	height := float64(ed.view.lineHeight) * float64(d.oldView.heights.wraps.rows(line))
	return top + tops[row], top + min(tops[row]+height, tops[row+1])
}

// Run runs a command in the editor of the active side (ActiveSide), as
// its key would, and reports whether it did something: Find opens its
// find bar, as an app's menu item does.
func (d *DiffState) Run(cmd Command) bool {
	defer d.update()
	ed := d.editorOf(d.ActiveSide())
	return ed.runRetried(cmd)
}

// BarOpen reports whether a find or go-to-line bar shows over the view,
// so an app can keep what it floats over the diff out of the bar's way. A
// binding reading it follows it.
func (d *DiffState) BarOpen() bool {
	d.track()
	return d.barOpen()
}

func (d *DiffState) barOpen() bool {
	for i := range d.eds {
		if d.eds[i].find.open || d.eds[i].goTo.open {
			return true
		}
	}
	return false
}

// Find opens the find bar of the active side's editor (ActiveSide) with
// query, and selects its first match after the caret.
func (d *DiffState) Find(query string) {
	defer d.update()
	// A split view has one find, on the new side's bar, which searches both.
	side := d.ActiveSide()
	if d.Layout == DiffSplit {
		side = DiffNew
	}
	ed := d.editorOf(side)
	f := &ed.find
	f.open, f.query, f.stale = true, query, true
	d.syncFind()
	if f.peer != nil {
		// From the caret of the side that has the keyboard.
		f.stepBoth(ed, 1, d.ActiveSide() == DiffOld)
		return
	}
	f.step(ed, 1)
}

// FindQuery returns the find query and options of the active side
// (ActiveSide).
func (d *DiffState) FindQuery() FindQuery { return d.eds[d.ActiveSide()].find.queryState() }

// SetFindQuery sets what FindNext and FindPrevious search for on both
// sides, without opening a find bar or moving the selection.
func (d *DiffState) SetFindQuery(q FindQuery) {
	defer d.update()
	for i := range d.eds {
		d.eds[i].find.setQuery(q)
	}
}

// ActiveSide returns the side that has the keyboard, or had it last: the
// new side before either had it, and in a unified view. Cursor,
// CursorPos, CurrentHunk, GoToHunk, Run, Find and FindQuery act in its
// editor.
func (d *DiffState) ActiveSide() DiffSide {
	if d.oldActive && d.Layout == DiffSplit {
		return DiffOld
	}
	return DiffNew
}

// Cursor returns the offset of the newest caret of the active side, in
// its text.
func (d *DiffState) Cursor() int {
	return d.editorOf(d.ActiveSide()).primary().head
}

// CursorPos returns the line and column of the newest caret of the
// active side, in its text.
func (d *DiffState) CursorPos() Pos {
	ed := d.editorOf(d.ActiveSide())
	return posOf(ed.view.text, ed.primary().head)
}

// CurrentHunk returns the hunk the caret of the active side is in, with
// inside true, as for Revert; else the last hunk before the caret, as
// "2 of 5" counts changes and Next Change steps from (GoToHunk(i+1)), or
// -1 before the first. On a side the hunk has no lines of, as the new
// side of a deletion, the caret is in it on the line where its lines
// were.
func (d *DiffState) CurrentHunk() (i int, inside bool) {
	side := d.ActiveSide()
	ed := d.editorOf(side)
	line := ed.view.text.LineOf(ed.primary().head)
	if j := d.model.hunkAt(line, side == DiffOld); j >= 0 {
		return j, true
	}
	i = -1
	for j, h := range d.model.hunks {
		start := h.B0
		if side == DiffOld {
			start = h.A0
		}
		if start > line {
			break
		}
		i = j
	}
	return i, false
}

// editorOf returns the editor of a side, made ready to act in before the
// viewer is first built.
func (d *DiffState) editorOf(side DiffSide) *editor {
	d.ensure()
	ed, buf := &d.eds[side], d.New
	if side == DiffOld {
		buf = d.Old
	}
	if ed.view.buf != buf || ed.sels == nil {
		ed.init(buf, d.sideOptions(side == DiffOld), ui.LightTheme())
	}
	ed.sync()
	return ed
}

// oldEditable reports whether the old text is edited where it shows:
// EditableOriginal, in a split view.
func (d *DiffState) oldEditable() bool { return d.EditableOriginal && d.Layout == DiffSplit }

// editable reports whether either text is edited where it shows, which
// compares lines without their line feeds and shows the empty line after
// a final newline, where typing adds a line.
func (d *DiffState) editable() bool { return d.Editable || d.oldEditable() }

// sideOptions are the options of the editor of the old side, or the new.
func (d *DiffState) sideOptions(old bool) options {
	// Both gutters as wide, so that both sides wrap alike.
	maxLine := max(d.Old.LineCount(), d.New.LineCount())
	if pt := d.partial; pt != nil && pt.old == d.Old && pt.new == d.New {
		maxLine = max(maxLine, pt.maxLine)
	}
	digits := max(3, len(strconv.Itoa(maxLine)))
	o := options{
		readOnly: old && !d.oldEditable() || !old && !d.Editable, font: d.Font, lineHeight: d.LineHeight, tabSize: d.TabSize,
		wrap: d.Wrap, lineNumbers: LineNumbersOn, whitespace: WhitespaceNone, autoClose: true, bracketColors: d.BracketColors,
		theme: d.Theme, bindings: d.Bindings, multiCursorModifier: d.MultiCursorModifier, fitContent: d.FitContent, minDigits: digits,
		scrollPastEnd:  d.ScrollPastEnd && !d.FitContent,
		keepScrollbars: d.KeepScrollbars, hideScrollbars: d.NoScrollbars,
		noInvisibles:  d.NoInvisibleCharacters,
		noCaretFind:   d.NoCaretFind,
		renderFindBar: d.RenderFindBar, renderGoToLine: d.RenderGoToLine,
	}
	o.scrollMargin = defaultScrollMargin
	if d.NoLineNumbers {
		o.lineNumbers = LineNumbersOff
	}
	o.diffSide = diffNewSide
	if old {
		o.diffSide = diffOldSide
	}
	o.gutterMarks, o.outerMarks = d.sideMarks(old)
	return o
}

// sideMarks returns the GutterMarks the editor of the old side, or the
// new, shows by its lines, and the rest, by the other side's, which size
// its icon column too: a split view's gutters stay as wide, so that both
// sides wrap alike. A unified view's new side shows the old side's marks
// on the rows of its unchanged lines, and on its deleted lines, which
// paintDeleted paints of the rest.
func (d *DiffState) sideMarks(old bool) (marks, rest []GutterMark) {
	if len(d.GutterMarks) == 0 {
		return nil, nil
	}
	side := DiffNew
	if old {
		side = DiffOld
	}
	unified := !old && d.Layout == DiffUnified
	if unified {
		d.ensure()
	}
	for _, m := range d.GutterMarks {
		gm := m.GutterMark
		if m.Side == side {
			marks = append(marks, gm)
			continue
		}
		if n, ok := d.model.newLineOf(gm.Line); ok && unified {
			gm.Line = n
			marks = append(marks, gm)
			continue
		}
		rest = append(rest, gm)
	}
	return marks, rest
}

// diffSplit is how a split view shares its width between its sides.
type diffSplit struct {
	// width is the view's as the last frame drew it, which the build
	// shares out and the divider moves within.
	width float32
	// grow are the sides' factors of growth as built, by which the frame
	// lays them out (widths).
	grow [2]float32
	// gap is the width of what lies between the sides.
	gap float32
}

// widths returns the widths the layout gives the sides in a view w wide,
// the divider taking 1 DIP, or the bridge's width: its arithmetic, that of a row whose items
// grow from nothing, so that the sides are laid out for painting at the
// widths they are drawn at to the bit.
func (s *diffSplit) widths(w float32) [2]float32 {
	free := w - s.gapW()
	var sum float32
	sum += s.grow[0]
	sum += s.grow[1]
	if sum == 0 {
		return [2]float32{}
	}
	return [2]float32{free * s.grow[0] / sum, free * s.grow[1] / sum}
}

// fit lays out a diff that fits its content as its Draw does, its
// unchanged lines folded, at the size its editors were built at. A diff
// not drawn yet, as one below the view of a scroll container, is then as
// high as it shows, not as all its lines: else it would shrink as it came
// into view, and the container's end with it, under the user scrolling.
func (d *DiffState) fit() {
	eds := d.eds[:]
	if d.Layout == DiffUnified {
		eds = d.eds[1:]
		ed := &d.eds[1]
		d.oldView.sys = ed.view.sys
		d.oldView.setStyle(ed.view.font, ed.o.lineHeight, max(1, ed.view.scale), ed.tabSize())
		d.oldView.setWrapIndent(ed.view.wrapIndentMode)
		d.oldView.setWrap(ed.view.wrap, ed.view.wrapWidth)
		d.oldView.setInvisibles(!d.NoInvisibleCharacters)
	}
	d.split.gap = d.bridgeGap()
	layout := func() {
		d.prepare()
		for i := range eds {
			ed := &eds[i]
			ed.layout(ed.fitWidth(), ed.viewH, max(1, ed.view.scale))
		}
	}
	layout()
	// The wraps of the lines shown, those folded away left, and the
	// layout again for the rows they found.
	measured := false
	for i := range eds {
		v := &eds[i].view
		before := v.heights.wraps.version
		v.measureWraps(0, time.Second)
		measured = measured || v.heights.wraps.version != before
	}
	if measured {
		layout()
	}
}

// keptLine is a line of Old and how far below the view's top it was.
type keptLine struct {
	line int
	at   float64
}

// expand reveals lines of the gap starting at old line a: at its top,
// below the change before it (dir 1), at its bottom (dir -1), or all.
func (d *DiffState) expand(a int, dir int, all bool) {
	defer d.update()
	for _, g := range d.gapList {
		if g.a != a || g.hidden == 0 {
			continue
		}
		from, to := g.hideA, g.hideA+g.hidden-1
		n := d.expansionLines()
		switch {
		case all:
		case dir > 0:
			to = min(to, from+n-1)
		default:
			from = max(from, to-n+1)
		}
		// The first line in view stays where it is. With one above the
		// gap, the lines come in below it. With none, as for the gap
		// before the first change, those revealed above the line after
		// the gap come in above the view (placing).
		after := g.hideA + g.hidden
		above := g.hideA > 0 && d.LineTop(DiffOld, g.hideA-1) >= d.ScrollY()
		if !above && (g.hideA == 0 || dir < 0 && !all) && !d.FitContent && after < d.Old.LineCount() {
			d.keep = &keptLine{after, d.LineTop(DiffOld, after) - d.ScrollY()}
		}
		d.revealed = mergeSpans(append(d.revealed, lineSpan{from, to}))
		d.expandV++
		return
	}
}

// revealedAt returns the last line of the lines revealed holding old line
// a, or -1.
func (d *DiffState) revealedAt(a int) int {
	for _, sp := range d.revealed {
		if a >= sp.from && a <= sp.to {
			return sp.to
		}
	}
	return -1
}

// revealedBefore returns the first line of the lines revealed holding old
// line a, or -1.
func (d *DiffState) revealedBefore(a int) int {
	for _, sp := range d.revealed {
		if a >= sp.from && a <= sp.to {
			return sp.from
		}
	}
	return -1
}

// selectLine selects a line by its number, or extends the selection to
// it from its nearer end.
func (d *DiffState) selectLine(side DiffSide, line int, extend bool) {
	defer d.update()
	switch {
	case extend && d.hasSel && d.selected.Side == side:
		if line < d.selected.Start {
			d.selected.Start, d.selAnchor = line, d.selected.End
		} else {
			d.selected.End, d.selAnchor = line, d.selected.Start
		}
	case d.hasSel && d.selected.Side == side && d.selected.Start == line && d.selected.End == line:
		d.hasSel = false
	default:
		d.selected, d.hasSel, d.selAnchor = DiffLineRange{Side: side, Start: line, End: line}, true, line
	}
	if d.OnLineSelection != nil {
		if d.hasSel {
			d.OnLineSelection(d.selected)
		} else {
			d.OnLineSelection(DiffLineRange{})
		}
	}
}

// dragLine extends the selection from its anchor to a line of its side
// the pointer drags over, reporting it when it changes. Lines of the
// other side, as the added lines below deleted ones in a unified view,
// leave it as it is.
func (d *DiffState) dragLine(side DiffSide, line int) {
	defer d.update()
	if !d.hasSel || side != d.selected.Side {
		return
	}
	r := DiffLineRange{Side: side, Start: min(d.selAnchor, line), End: max(d.selAnchor, line)}
	if r == d.selected {
		return
	}
	d.selected = r
	if d.OnLineSelection != nil {
		d.OnLineSelection(r)
	}
}

// deletedLineAt returns the old line of a unified view's deleted block b
// at height y from the block's top, by the tops of its lines, the
// annotations under a line its own.
func (d *DiffState) deletedLineAt(b *block, y float64) int {
	tops := d.deletedTops[b.hunk]
	i := sort.Search(len(tops), func(i int) bool { return tops[i] > y })
	return b.from + min(max(i-1, 0), b.to-b.from-1)
}

// activeHunk returns the hunk under the pointer on either side, or else
// the one holding the new side's newest caret, or -1.
func (d *DiffState) activeHunk() int {
	if o := d.pointerPart; o.key != "" && o.line < 0 && o.hunk < len(d.model.hunks) {
		return o.hunk
	}
	for i := range d.eds {
		ed := &d.eds[i]
		if !ed.pointerIn || ed.hoverLine < 0 {
			continue
		}
		side := &d.sides[i]
		if i == 1 && side.unified {
			if j := d.model.hunkAtNew(ed.hoverLine); j >= 0 {
				return j
			}
			continue
		}
		if j := side.hunkOf(ed.hoverLine); j >= 0 {
			return j
		}
		if i == 1 {
			if j := d.model.hunkAtNew(ed.hoverLine); j >= 0 {
				return j
			}
		}
	}
	ed := &d.eds[1]
	if ed.focused && len(ed.sels) > 0 {
		line := ed.view.text.LineOf(ed.primary().head)
		return d.model.hunkAtNew(line)
	}
	return -1
}

// isDark reports whether a background is dark.
func isDark(c style.Color) bool {
	l := 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)
	return l < 128
}

// diffGeom is what places the elements a diff view builds over its lines,
// as its separators, which the view builds from the last frame's layout:
// the blocks, the wraps of the lines, the height and the scroll.
type diffGeom struct {
	blocks         int
	wrapsA, wrapsB uint64
	total, scroll  float64
}

func (d *DiffState) geom() diffGeom {
	a := &d.eds[0].view
	if d.Layout == DiffUnified {
		a = &d.oldView
	}
	b := &d.eds[1]
	return diffGeom{d.blocksV, a.heights.wraps.version, b.view.heights.wraps.version, b.view.heights.total(), b.scrollY}
}

// rebuildIfMoved asks for the view to be built again when laying it out
// for painting moved what its elements were built for, as expanding
// lines from a separator's button does: else the separator stays until
// something else builds the view, as the pointer moving.
func (d *DiffState) rebuildIfMoved() {
	if d.geom() != d.built {
		d.eds[1].update()
	}
}

// track has a binding reading the changes follow them.
func (d *DiffState) track() {
	if d.changes == nil {
		d.changes = reactive.NewSignal(uint64(0)).OwnedWrite()
	}
	d.changes.Get()
	// The texts' edits, as other editors make them too.
	if d.Old != nil {
		d.Old.track()
	}
	if d.New != nil {
		d.New.track()
	}
}

// notifyChanges runs the bindings following the changes when they
// changed: none until one reads them.
func (d *DiffState) notifyChanges() {
	if d.changes == nil {
		return
	}
	var h uint64
	if d.Old != nil {
		h = d.Old.Version()
	}
	if d.New != nil {
		h = h*31 + d.New.Version()
	}
	h = h*31 + d.model.version
	for _, on := range [...]bool{d.IgnoreWhitespace && d.partial == nil, d.model.comparing(), d.barOpen(), d.ExpandUnchanged, len(d.revealed) > 0} {
		h *= 2
		if on {
			h++
		}
	}
	if h != d.changedKey {
		d.changedKey = h
		d.changes.Set(d.changes.Peek() + 1)
	}
}

// syncFind makes the two sides of a split view one search: the new side has
// the bar and the old side's finder follows its query and options, so both
// sides' matches light up, are counted and are stepped through together.
// Opening the find on the old side opens the new side's bar, and closing
// either closes both. The sides call it as they change.
func (d *DiffState) syncFind() {
	o, m := &d.eds[0].find, &d.eds[1].find
	if d.Layout != DiffSplit {
		o.master, o.peerEd, m.peer, m.peerEd, d.findMirrored = nil, nil, nil, nil, false
		return
	}
	if d.syncingFind || d.eds[0].c == nil || d.eds[1].c == nil {
		return
	}
	d.syncingFind = true
	defer func() { d.syncingFind = false }()
	m.peer, m.peerEd, o.master, o.peerEd = o, &d.eds[0], m, &d.eds[1]
	newChanged := false
	if o.focusQuery && o.open {
		// Cmd+F on the old side: the one bar opens on the new side.
		m.open, m.focusQuery, m.stale = true, true, true
		m.replacing = m.replacing || o.replacing
		if o.query != "" {
			m.query = o.query
		}
		o.focusQuery = false
		newChanged = true
	} else if d.findMirrored && !o.open && m.open {
		// Escape on the old side closes the one search.
		m.open = false
		newChanged = true
	}
	oldChanged := false
	if !m.open {
		oldChanged = o.open
		o.open, d.findMirrored = false, false
	} else {
		oldChanged = !o.open || o.query != m.query || o.caseSens != m.caseSens ||
			o.wholeWord != m.wholeWord || o.regex != m.regex || o.inSelection
		o.open, d.findMirrored = true, true
		o.query, o.caseSens, o.wholeWord, o.regex = m.query, m.caseSens, m.wholeWord, m.regex
		o.inSelection = false
		// The old side follows without moving its caret as the query is typed.
		o.typed, o.scrollTo = o.query, false
		if oldChanged {
			o.stale = true
			o.search(&d.eds[0])
		}
	}
	if oldChanged {
		d.eds[0].update()
	}
	if newChanged {
		d.eds[1].update()
	}
}
