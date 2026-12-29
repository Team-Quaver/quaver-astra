package editor

import (
	"slices"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// scrollbarDrag is a press on a scroll bar.
type scrollbarDrag struct {
	active     bool
	horizontal bool
	grab       float32 // where in the thumb the press caught it
}

const scrollbarWidth = 10

// input takes the editor's input as it comes.
func (ed *editor) input(ev InputEvent) bool {
	// The key after the first of a chord is the chord's, as VS Code's
	// keybindings resolve chords before an extension's type command.
	// A key of no name, as the modifier the second key is held with, is not it.
	chord := ed.chord != nil && ev.Kind == InputKeyDown && ev.Key != ui.KeyUnknown
	if !chord && ed.offer(ev) {
		return true
	}
	return ed.retry(func() bool { return ed.dispatch(ev) })
}

// offer gives the app's OnInput an event before the editor, once, and
// reports whether it took it. It is not retried with the editor's own
// handling: what the app does with an event it leaves, as edit the
// buffer, would happen twice. State's methods the app calls catch up
// with the buffer themselves.
func (ed *editor) offer(ev InputEvent) bool {
	return ed.o.onInput != nil && ed.o.onInput(ev)
}

// retry runs fn, which edits the text as the editor shows it, again on
// the text as it is when another goroutine edited the buffer meanwhile,
// rather than leaving the edit out (apply), as many times as it takes:
// each run that comes too late found another goroutine's edit in, so the
// buffer moves on, and a letter typed is never lost. The buffer's OnEdit
// functions hear of fn's edits once it is done.
func (ed *editor) retry(fn func() bool) bool {
	defer ed.tell()
	for {
		ed.sync()
		ed.stale = false
		ok := fn()
		if !ed.stale {
			return ok
		}
	}
}

// tell tells the buffer's OnEdit functions of the edits of a command once
// it is done: told in the middle of one, an edit of theirs would make the
// rest of the command stale and run it again from the start (retry).
func (ed *editor) tell() {
	if b := ed.buf(); b != nil {
		b.tell()
	}
}

func (ed *editor) dispatch(ev InputEvent) bool {
	ed.frameNow = ev.Time
	switch ev.Kind {
	case InputKeyDown:
		return ev.Key != ui.KeyUnknown && ed.key(ev)
	case InputCommand:
		if cmd := editCommands[ev.Text]; cmd != NoCommand {
			ed.run(cmd)
			return true
		}
		return false
	case InputText:
		if !ed.o.readOnly {
			ed.insert(ev.Text)
			return true
		}
	case InputPointerDown:
		return ed.pointerDown(ev)
	case InputPointerMove:
		return ed.pointerMove(ev)
	case InputPointerUp:
		if ed.gesture.active || ed.scrollbar.active {
			ed.gesture.active = false
			ed.scrollbar.active = false
			ed.endGroup()
			return true
		}
		return false
	case InputScroll:
		return ed.wheel(ev)
	}
	return false
}

// editCommands are the Edit menu's commands the editor takes, by the
// names the menu bar gives them (platform.SurfaceCommand).
var editCommands = map[string]Command{"copy": Copy, "cut": Cut, "paste": Paste, "pasteAndMatchStyle": Paste,
	"selectAll": SelectAll, "undo": Undo, "redo": Redo, "delete": Backspace}

// Command takes the Edit menu's commands while the editor has the focus
// (ui.Element.TextInputClient): it reports whether the command acts now,
// for the menu to enable its item, and does it when run is set, as an
// InputCommand the app's OnInput hears first.
func (ed *editor) Command(name string, run bool) bool {
	cmd := editCommands[name]
	if cmd == NoCommand {
		return false
	}
	if run {
		// What it did shows in the next frame, as a key's does: the
		// buffer's edit is the editor's own, which watchBuffer leaves to it.
		took := ed.input(InputEvent{Kind: InputCommand, Text: name, Time: ed.c.Now()})
		ed.afterInput()
		return took
	}
	switch cmd {
	case Cut, Paste:
		return !ed.o.readOnly
	case Backspace:
		return !ed.o.readOnly && slices.ContainsFunc(ed.sels, func(s sel) bool { return !s.empty() })
	case Undo, Redo:
		b := ed.buf()
		return b != nil && !ed.o.readOnly && (cmd == Undo && b.CanUndo() || cmd == Redo && b.CanRedo())
	}
	return true // a caret alone copies its line
}

// key runs the command bound to a key.
func (ed *editor) key(ev InputEvent) bool {
	km := keymap{app: ed.o.bindings, def: defaultCodeBindings()}
	mods := ev.Mods
	chord := ed.chord
	ed.chord = nil
	b, prefix := km.lookup(chord, mods, ev.Key)
	if chord != nil {
		// The second key of a chord, bound or not, is the chord's.
		if b != nil && b.Command != NoCommand {
			ed.run(b.Command)
		}
		return true
	}
	if prefix && b == nil {
		ed.chord = &Binding{Mods: mods, Key: ev.Key}
		return true
	}
	if b == nil || b.Command == NoCommand {
		return false
	}
	if ed.o.readOnly && commandEdits(b.Command) {
		return false
	}
	did := ed.run(b.Command)
	switch b.Command {
	case Cancel, Tab, Backtab, GoToDefinition:
		// Leave Escape, Tab and F12 to the window when they did nothing.
		return did
	}
	return true
}

// takesInnerKey reports whether the editor takes a key that a control
// inside it let go, as a button of the find bar or an input of a block:
// those that search, copy what was found and take back what was replaced.
// The others are not the text's.
func (ed *editor) takesInnerKey(k ui.KeyEvent) bool {
	b, _ := keymap{app: ed.o.bindings, def: defaultCodeBindings()}.lookup(nil, k.Mods, k.Key)
	if b == nil {
		return false
	}
	switch b.Command {
	case Find, FindReplace, FindNext, FindPrevious, GoToLine, Copy, Undo, Redo:
		return true
	}
	return false
}

// commandEdits reports whether a command edits the text.
func commandEdits(c Command) bool {
	switch c {
	case Undo, Redo, Cut, Paste, Backspace, Delete, DeleteWordLeft, DeleteWordRight,
		DeleteSubwordLeft, DeleteSubwordRight, DeleteToLineStart, DeleteToLineEnd, CutToLineEnd, DeleteLine,
		Newline, NewlineAbove, NewlineBelow, MoveLinesUp, MoveLinesDown, DuplicateLinesUp,
		DuplicateLinesDown, DuplicateSelection, JoinLines, Transpose, Indent, Outdent, Tab,
		Backtab, ToggleComment, ToggleBlockComment, SortLines, SortLinesCaseInsensitive, ReverseLines,
		UniqueLines, Uppercase, Lowercase, TitleCase, SnakeCase, KebabCase, CamelCase,
		PascalCase, TrimTrailingWhitespace, RevertHunk:
		return true
	}
	return false
}

// toContent maps a point of the element to the content.
func (ed *editor) toContent(x, y float32) (float32, float64) {
	return x - ed.textX + ed.scrollX, float64(y) + ed.scrollY
}

// region is what part of the editor a point of it is over.
type region uint8

const (
	regionText region = iota
	regionGutter
	regionVScroll
	regionHScroll
)

func (ed *editor) regionAt(x, y float32) region {
	vertical, horizontal := ed.scrollbars()
	if vertical && x >= ed.r.W-ed.barWidth() {
		return regionVScroll
	}
	if horizontal && y >= ed.hbarY && y < ed.hbarY+ed.barWidth() {
		return regionHScroll
	}
	if x < ed.gutterW {
		return regionGutter
	}
	return regionText
}

// fingerDrags reports whether a finger landing at x, y drags what is there,
// as a mouse does, rather than scroll the editor (ui.Element.DragWhere): the
// thumb of a scroll bar that stays, or the numbers of a diff's lines, which
// select them. Over the bars that only a pointer shows it scrolls the text.
func (ed *editor) fingerDrags(x, y float32) bool {
	if ed.c == nil {
		return false // unmounted
	}
	ed.followOptions()
	switch ed.regionAt(x, y) {
	case regionVScroll:
		return ed.barsStay(ed.c.Preferences()) && ed.bar(false).onThumb(y)
	case regionHScroll:
		return ed.barsStay(ed.c.Preferences()) && ed.bar(true).onThumb(x)
	case regionGutter:
		ds, ok := ed.o.decor.(*diffSide)
		return ok && ds.selectsLineAt(ed, y)
	}
	return false
}

func (ed *editor) pointerDown(ev InputEvent) bool {
	ed.pointer, ed.pointerIn = ui.Point{X: ev.X, Y: ev.Y}, true
	ed.region = ed.regionAt(ev.X, ev.Y)
	ed.hover.close()
	if ev.Button != 0 {
		// The secondary button keeps a selection under it for the menu.
		if ev.Button == 1 {
			cx, cy := ed.toContent(ev.X, ev.Y)
			off := ed.offsetAt(cx, cy)
			for _, s := range ed.sels {
				if off >= s.start() && off <= s.end() {
					return false
				}
			}
			ed.setSels([]sel{ed.newSel(off, off)}, revealNone)
		}
		return false
	}
	// A press on the scope headers pinned over the text goes to their line.
	if ed.region != regionVScroll && ed.region != regionHScroll && ed.pressSticky(ev.Y) {
		return true
	}
	switch ed.region {
	case regionVScroll:
		return ed.scrollbarPress(ev, false)
	case regionHScroll:
		return ed.scrollbarPress(ev, true)
	case regionGutter:
		return ed.gutterPress(ev)
	}
	cx, cy := ed.toContent(ev.X, ev.Y)
	// A block's own input, as a diff's buttons.
	if b, r, ok := ed.blockAt(cy); ok && ed.o.decor != nil {
		if ed.o.decor.blockInput(ed, b, ev, r) {
			return true
		}
	}
	// The fold placeholder unfolds.
	if line, ok := ed.foldPlaceholderAt(cx, cy); ok {
		ed.toggleFoldLine(line)
		return true
	}
	off := ed.offsetAt(cx, cy)
	mods := ev.Mods
	if ed.markedActive {
		ed.UnmarkText()
	}
	ed.endGroup()
	ed.wholeWord = false
	ed.gesture = gesture{active: true, origin: ed.newSel(off, off)}
	mc := ed.multiCursorMod()
	switch {
	case mods&mc != 0 && mods&ui.Shift != 0 && ev.Clicks == 1:
		ed.gesture.mode = 3
		ed.gesture.colStart = ui.Point{X: cx, Y: float32(cy)}
		ed.columnSelect(cx, cy)
		return true
	case ed.clickGoesToDefinition(mods) && ev.Clicks == 1:
		ed.gesture.active = false
		ed.setSels([]sel{ed.newSel(off, off)}, revealNone)
		ed.o.onDefinition(off)
		return true
	case mods&mc != 0:
		ed.gesture.add = true
		ed.gesture.others = slices.Clone(ed.sels)
		// Clicking a caret with the multi-cursor modifier takes it away.
		if ev.Clicks == 1 && len(ed.sels) > 1 {
			for i, s := range ed.sels {
				if s.empty() && s.head == off {
					ed.sels = slices.Delete(slices.Clone(ed.sels), i, i+1)
					ed.gesture.active = false
					return true
				}
			}
		}
	case mods&ui.Shift != 0 && ev.Clicks == 1:
		p := ed.primary()
		ed.gesture.origin = sel{anchor: p.anchor, head: p.anchor, goal: -1, id: p.id}
		s := p
		s.head, s.goal = off, -1
		ed.setSels([]sel{s}, revealNone)
		return true
	}
	switch {
	case ev.Clicks == 2:
		ed.gesture.mode = 1
		a, z := wordAt(ed.view.text, off, ed.wordChars())
		ed.gesture.origin.anchor, ed.gesture.origin.head = a, z
	case ev.Clicks >= 3:
		ed.gesture.mode = 2
		r := &ed.view.text
		line := r.LineOf(off)
		ed.gesture.origin.anchor = r.LineStart(line)
		ed.gesture.origin.head = min(r.Len(), r.LineStart(line+1))
		if line+1 >= r.LineCount() {
			ed.gesture.origin.head = r.Len()
		}
	}
	ed.extendGesture(off)
	return true
}

// textAt returns the offset of the text at a point of the element, or -1
// past the end of a line, below the last, or off the text.
func (ed *editor) textAt(x, y float32) int {
	if ed.regionAt(x, y) != regionText || y < ed.stickyHeight() {
		return -1
	}
	cx, cy := ed.toContent(x, y)
	// An app's block is over no text.
	if b, _, ok := ed.blockAt(cy); ok && b.kind == blockApp {
		return -1
	}
	off := ed.offsetAt(cx, cy)
	if cr, ok := ed.caretRect(off); !ok || float64(cy) > float64(cr.Y+cr.H) ||
		off == ed.view.text.LineEnd(ed.view.text.LineOf(off)) && cx > cr.X+ed.view.charWidth/2 {
		return -1
	}
	return off
}

func (ed *editor) multiCursorMod() ui.Modifiers {
	if ed.o.multiCursorModifier == ui.Cmd {
		return ui.Cmd
	}
	return ui.Alt
}

func (ed *editor) definitionMod() ui.Modifiers {
	if ed.o.multiCursorModifier == ui.Cmd {
		return ui.Alt
	}
	return ui.Cmd
}

// clickGoesToDefinition reports whether a click with mods goes to the
// definition of the word under it, which the press and the link both ask.
func (ed *editor) clickGoesToDefinition(mods ui.Modifiers) bool {
	return mods == ed.definitionMod() && ed.o.onDefinition != nil && !ed.o.noDefinitionClick
}

// linkAt returns the word under the pointer that a click with mods would
// go to the definition of, as the editor's link holds it.
func (ed *editor) linkAt(mods ui.Modifiers) [2]int {
	if !ed.clickGoesToDefinition(mods) || ed.o.noDefinitionLink || !ed.pointerIn || ed.gesture.active || ed.scrollbar.active {
		return [2]int{}
	}
	off := ed.textAt(ed.pointer.X, ed.pointer.Y)
	if off < 0 {
		return [2]int{}
	}
	extra := ed.wordChars()
	a, z := wordAt(ed.view.text, off, extra)
	if z <= a || classOf(firstRune(ed.view.text.Slice(a, z)), extra) != classWord {
		return [2]int{}
	}
	return [2]int{a, z}
}

// extendGesture extends the selection being dragged to off.
func (ed *editor) extendGesture(off int) {
	g := &ed.gesture
	o := g.origin
	s := sel{goal: -1, id: o.id}
	r := &ed.view.text
	switch g.mode {
	case 0:
		s.anchor, s.head = o.anchor, off
	case 1:
		a, z := wordAt(*r, off, ed.wordChars())
		if off < o.start() {
			s.anchor, s.head = o.end(), a
		} else {
			s.anchor, s.head = o.start(), max(z, o.end())
		}
	case 2:
		line := r.LineOf(off)
		if off < o.start() {
			s.anchor, s.head = o.end(), r.LineStart(line)
		} else {
			end := min(r.Len(), r.LineStart(line+1))
			if line+1 >= r.LineCount() {
				end = r.Len()
			}
			s.anchor, s.head = o.start(), max(end, o.end())
		}
	}
	sels := []sel{s}
	if g.add {
		sels = append(slices.Clone(g.others), s)
	}
	ed.sels = mergeSels(sels)
	ed.blinkStart = ed.frameNow
}

// columnSelect selects the columns from where the press began to x, y on
// each line between, as Zed's columnar selection: lines too short for
// the columns get no selection, but for the line of the press.
func (ed *editor) columnSelect(x float32, y float64) {
	v := &ed.view
	g := &ed.gesture
	x0, y0 := g.colStart.X, float64(g.colStart.Y)
	l0, l1 := v.heights.lineAt(y0), v.heights.lineAt(y)
	step := 1
	if l1 < l0 {
		step = -1
	}
	var sels []sel
	for line := l0; ; line += step {
		if !v.heights.isHidden(line) {
			l := v.line(line)
			r := &l.rows[0]
			a := l.start + l.fromDisp(v.dispAt(l, r, x0))
			b := l.start + l.fromDisp(v.dispAt(l, r, x))
			// Lines ending before the columns start are left out.
			if v.xOf(l, r, len(l.disp)) >= min(x0, x)-v.charWidth/2 || line == l0 {
				ed.nextID++
				sels = append(sels, sel{anchor: a, head: b, goal: x, id: ed.nextID})
			}
		}
		if line == l1 {
			break
		}
	}
	if len(sels) > 0 {
		ed.sels = mergeSels(sels)
	}
}

func (ed *editor) pointerMove(ev InputEvent) bool {
	ed.pointer, ed.pointerIn = ui.Point{X: ev.X, Y: ev.Y}, ev.X >= 0 && ev.Y >= 0 && ev.X < ed.r.W && ev.Y < ed.viewH
	if ed.scrollbar.active {
		ed.dragScrollbar(ev)
		return true
	}
	if ed.gesture.active && ev.Button == 0 {
		ed.settleWraps()
		ed.dragTo(ed.toContent(ev.X, ev.Y))
		return true
	}
	// Hovering: the region, which the cursor shows, a line's gutter, and
	// resting on text for the hover.
	changed := false
	if r := ed.regionAt(ev.X, ev.Y); r != ed.region {
		ed.region = r
		changed = true
	}
	line := -1
	if ed.regionAt(ev.X, ev.Y) == regionGutter || ed.o.decor != nil {
		_, cy := ed.toContent(ev.X, ev.Y)
		line = ed.view.heights.lineAt(cy)
	}
	if line != ed.hoverLine {
		ed.hoverLine = line
		changed = true
	}
	if l := ed.linkAt(ev.Mods); l != ed.link {
		ed.link = l
		changed = true
	}
	if ed.hoverGutterMark() {
		changed = true
	}
	h := &ed.hover
	off := ed.textAt(ev.X, ev.Y)
	// Trailing inlays are the exception: their caret deliberately stays
	// before them, but their rendered text is still a hover target. Not a
	// link's, which would underline the line's last word.
	if off < 0 && ed.regionAt(ev.X, ev.Y) == regionText {
		if cx, cy := ed.toContent(ev.X, ev.Y); ed.overTrailingInlay(cx, float64(cy)) {
			off = ed.offsetAt(cx, cy)
		}
	}
	if off < 0 {
		// Off the text, nothing rests.
		h.pending, h.restOff = false, -1
	}
	// Off the text hovered, the hover goes after a grace, so that the
	// pointer can go into it, as the build sees (hideAt).
	if h.shown {
		if off >= 0 && off >= h.start && off <= h.end {
			h.hideAt = time.Time{}
		} else if h.hideAt.IsZero() {
			h.hideAt = ed.frameNow.Add(hoverHideDelay)
			changed = true
		}
	}
	if off >= 0 && !ed.o.noPointerHover && (ed.o.onHover != nil || len(ed.diags) > 0) && off != h.restOff {
		h.restOff, h.restAt, h.pending = off, ed.frameNow, true
		changed = true
	}
	return changed
}

func (ed *editor) wheel(ev InputEvent) bool {
	ed.hover.close()
	// Shift turns the wheel sideways, as it does scroll containers, which
	// do so only for the input their handlers leave.
	if ev.Mods&ui.Shift != 0 && ev.DX == 0 {
		ev.DX, ev.DY = ev.DY, 0
	}
	moved := false
	if ev.DY != 0 && !ed.o.fitContent {
		ed.settleWraps()
		before := ed.scrollY
		ed.setScrollShared(ed.scrollY + float64(ev.DY))
		moved = ed.scrollY != before
	}
	if ev.DX != 0 && !ed.view.wrap {
		before := ed.scrollX
		ed.scrollX = max(0, min(ed.scrollX+ev.DX, ed.maxScrollX()))
		if s := ed.o.sharedScroll; s != nil {
			s.setX(ed.scrollX)
		}
		moved = moved || ed.scrollX != before
	}
	if moved && ed.gesture.active {
		ed.dragTo(ed.toContent(ed.pointer.X, ed.pointer.Y))
	}
	return moved
}

// trackWidth is the room the scroll bar's track takes at the right edge:
// none when the editor fits its content, as it then never scrolls, or
// hides its scroll bars (NoScrollbars). The old side of a split diff,
// which draws no scroll bar of its own (noScrollbar), keeps the room all
// the same, so that both sides wrap their lines at the same width.
func (ed *editor) trackWidth() float32 {
	if ed.o.fitContent || ed.o.hideScrollbars {
		return 0
	}
	return ed.barWidth()
}

// barWidth is how wide the editor's scroll bars are, as State.Scrollbar
// says and its theme fills in: 10 DIPs unless it says otherwise.
func (ed *editor) barWidth() float32 { return ed.barStyle.TrackWidth }

// scrollbars reports which scroll bars the editor shows, and takes
// presses on: the vertical one while it scrolls, as it does past the end
// of a short text, and never for an editor as high as its content or the
// old side of a split diff; the horizontal one while a line runs under
// the vertical one's track or beyond; neither with NoScrollbars.
func (ed *editor) scrollbars() (vertical, horizontal bool) {
	if ed.o.hideScrollbars {
		return false, false
	}
	vertical = !ed.o.noScrollbar && !ed.o.fitContent && ed.scrollMax() > 0
	return vertical, !ed.view.wrap && ed.contentWidth() > ed.hTrack()
}

// hTrack is the length of the horizontal scroll bar's track: the text's
// width, short of the vertical one's.
func (ed *editor) hTrack() float32 {
	return ed.r.W - ed.textX - ed.trackWidth()
}

// contentWidth is how wide the lines are that scroll sideways: the
// widest the view knows, or as the last frame painted them, while an edit
// since may have left the widest unmeasured until the next frame lays
// out the lines in view, and brings the offset into their range.
func (ed *editor) contentWidth() float32 {
	return max(ed.paintedW, ed.view.measured.widest())
}

// maxScrollX is how far the content scrolls right.
func (ed *editor) maxScrollX() float32 {
	return max(0, ed.contentWidth()+ed.view.charWidth*4-(ed.r.W-ed.textX))
}

// laidScrollX is how far the content scrolls right as the last frame
// laid it out: 0 before it is laid out and while the lines wrap.
func (ed *editor) laidScrollX() float32 {
	if ed.r.W <= 0 || ed.view.wrap {
		return 0
	}
	return ed.maxScrollX()
}

// scrollbarPress grabs a thumb, or jumps to where the track was pressed.
func (ed *editor) scrollbarPress(ev InputEvent, horizontal bool) bool {
	bar := ed.bar(horizontal)
	t0, n := bar.Thumb()
	pos := ev.Y
	if horizontal {
		pos = ev.X
	}
	ed.scrollbar = scrollbarDrag{active: true, horizontal: horizontal}
	if bar.onThumb(pos) {
		ed.scrollbar.grab = pos - t0
	} else {
		ed.scrollbar.grab = n / 2
		ed.dragScrollbar(ev)
	}
	return true
}

func (ed *editor) dragScrollbar(ev InputEvent) {
	bar := ed.bar(ed.scrollbar.horizontal)
	if ed.scrollbar.horizontal {
		ed.scrollX = bar.OffsetAt(ev.X - ed.scrollbar.grab)
		if s := ed.o.sharedScroll; s != nil {
			s.setX(ed.scrollX)
		}
		return
	}
	ed.setScrollShared(float64(bar.OffsetAt(ev.Y - ed.scrollbar.grab)))
}

// setScrollShared scrolls, through the owner when it shares the scroll
// among editors.
func (ed *editor) setScrollShared(y float64) {
	if s := ed.o.sharedScroll; s != nil {
		s.scroll(y)
		return
	}
	ed.setScroll(y)
}

// bar returns a scroll bar, in the element's coordinates: the vertical
// one along its right edge, the horizontal one under the text, at the
// bottom of what shows (hbarY), short of the vertical one's track.
func (ed *editor) bar(horizontal bool) scrollbar {
	style := ed.barStyle
	if horizontal {
		return scrollbar{
			Box:        ui.Rect{X: ed.textX, W: ed.hTrack(), H: ed.hbarY + style.TrackWidth},
			Horizontal: true,
			View:       ed.r.W - ed.textX, Content: ed.contentWidth() + ed.view.charWidth*4, Offset: ed.scrollX,
			Style: style,
		}
	}
	return scrollbar{
		Box:  ui.Rect{W: ed.r.W, H: ed.viewH},
		View: ed.viewH, Content: float32(ed.scrollMax()) + ed.viewH, Offset: float32(ed.scrollY),
		Style: style,
	}
}

// gutterPress folds at a fold marker, selects lines at a number, or
// calls OnGutterClick.
func (ed *editor) gutterPress(ev InputEvent) bool {
	_, cy := ed.toContent(ev.X, ev.Y)
	line := ed.view.heights.lineAt(cy)
	g := ed.view.heights.geometry(line)
	if cy < g.rows || cy >= g.below {
		if b, r, ok := ed.blockAt(cy); ok && ed.o.decor != nil {
			return ed.o.decor.blockInput(ed, b, ev, r)
		}
		return false
	}
	if ed.o.decor != nil {
		if ed.o.decor.blockInput(ed, nil, ev, ui.Rect{Y: float32(g.rows - ed.scrollY), H: ed.view.lineHeight, W: ed.gutterW}) {
			return true
		}
	}
	if ed.o.folding && ed.o.decor == nil && ev.X >= ed.foldX() {
		if ed.foldable(line) || ed.isFolded(line) {
			ed.toggleFoldLine(line)
			return true
		}
	}
	if mw := ed.markWidth(); ed.o.onMarkClick != nil && mw > 0 && ev.X >= 0 && ev.X < 3+mw {
		ed.o.onMarkClick(line)
		return true
	}
	if ed.o.onGutterClick != nil {
		ed.o.onGutterClick(line)
		return true
	}
	// Select the line, and drag to select more.
	if ed.markedActive {
		ed.UnmarkText()
	}
	r := &ed.view.text
	off := r.LineStart(line)
	ed.gesture = gesture{active: true, mode: 2, origin: ed.newSel(off, off)}
	ed.gesture.origin.anchor = off
	ed.gesture.origin.head = min(r.Len(), r.LineStart(line+1))
	if line+1 >= r.LineCount() {
		ed.gesture.origin.head = r.Len()
	}
	if ev.Mods&ui.Shift != 0 {
		p := ed.primary()
		ed.gesture.origin.anchor, ed.gesture.origin.head = p.anchor, p.anchor
		ed.gesture.mode = 2
	}
	ed.extendGesture(off)
	return true
}

// foldX is where the fold markers are in the gutter.
func (ed *editor) foldX() float32 { return ed.gutterW - ed.view.lineHeight*0.8 - 4 }

// blockAt returns the block at height y of the content, and its box in
// the element.
func (ed *editor) blockAt(y float64) (*block, ui.Rect, bool) {
	h := &ed.view.heights
	line := h.lineAt(y)
	g := h.geometry(line)
	above, below := h.blocksOf(line)
	top := g.top
	for i := range above {
		if y >= top && y < top+float64(above[i].height) {
			return &above[i], ui.Rect{X: 0, Y: float32(top - ed.scrollY), W: ed.r.W, H: above[i].height}, true
		}
		top += float64(above[i].height)
	}
	top = g.below
	for i := range below {
		if y >= top && y < top+float64(below[i].height) {
			return &below[i], ui.Rect{X: 0, Y: float32(top - ed.scrollY), W: ed.r.W, H: below[i].height}, true
		}
		top += float64(below[i].height)
	}
	return nil, ui.Rect{}, false
}

// foldPlaceholderAt reports whether x, y is on the placeholder of a fold,
// after its line's text.
func (ed *editor) foldPlaceholderAt(x float32, y float64) (int, bool) {
	v := &ed.view
	line := v.heights.lineAt(y)
	if !ed.isFolded(line) {
		return 0, false
	}
	l := v.line(line)
	last := &l.rows[len(l.rows)-1]
	end := last.indent + last.width
	g := v.heights.geometry(line)
	rowTop := g.rows + float64(len(l.rows)-1)*float64(l.rowHeight)
	if y >= rowTop && y < rowTop+float64(l.rowHeight) && x >= end+4 && x <= end+4+v.charWidth*3+8 {
		return line, true
	}
	return 0, false
}

// The editor as the system's input methods see it: the newest selection,
// and a composition typed at every caret.

func (ed *editor) TextForRange(r ui.TextInputRange) (string, ui.TextInputRange) {
	ed.sync()
	t := &ed.view.text
	a, z := t.FromUTF16(min(r.Start, r.End)), t.FromUTF16(max(r.Start, r.End))
	return t.Slice(a, z), ui.TextInputRange{Start: t.UTF16(a), End: t.UTF16(z)}
}

// PrimarySelectionText includes all selections, in the same order as Copy.
func (ed *editor) PrimarySelectionText() string { return ed.selectedText() }

func (ed *editor) Selection() ui.TextInputSelection {
	ed.sync()
	t := &ed.view.text
	p := ed.primary()
	return ui.TextInputSelection{Range: ui.TextInputRange{Start: t.UTF16(p.start()), End: t.UTF16(p.end())}, Reversed: p.head < p.anchor}
}

func (ed *editor) MarkedRange() (ui.TextInputRange, bool) {
	if !ed.markedActive || len(ed.marked) == 0 {
		return ui.TextInputRange{}, false
	}
	t := &ed.view.text
	i := min(newest(ed.sels), len(ed.marked)-1)
	m := ed.marked[i]
	return ui.TextInputRange{Start: t.UTF16(m.Start), End: t.UTF16(m.End)}, true
}

// targets returns the ranges input replaces: those marked, else the
// selections, or the one range the input method names.
func (ed *editor) targets(r *ui.TextInputRange) []ui.TextInputRange {
	t := &ed.view.text
	if r != nil {
		a, z := t.FromUTF16(min(r.Start, r.End)), t.FromUTF16(max(r.Start, r.End))
		p := ed.primary()
		mr, marked := ed.MarkedRange()
		if !(a == p.start() && z == p.end()) && !(marked && *r == mr) {
			return []ui.TextInputRange{{Start: a, End: z}}
		}
	}
	if ed.markedActive && len(ed.marked) > 0 {
		return slices.Clone(ed.marked)
	}
	out := make([]ui.TextInputRange, len(ed.sels))
	for i, s := range ed.sels {
		out[i] = ui.TextInputRange{Start: s.start(), End: s.end()}
	}
	return out
}

func (ed *editor) ReplaceText(r *ui.TextInputRange, s string) {
	ed.followOptions()
	defer ed.afterInput()
	// Text typed at the selection is input; committing a composition, or
	// replacing other text, as the accents of press and hold replace the
	// letter before the caret, is the input method's.
	if !ed.markedActive && ed.atSelection(r) && ed.offer(InputEvent{Kind: InputText, Text: s}) {
		return
	}
	ed.retry(func() bool { ed.replaceText(r, s); return true })
}

// atSelection reports whether an input method's range is the newest
// selection: nil, or the same range.
func (ed *editor) atSelection(r *ui.TextInputRange) bool {
	if r == nil {
		return true
	}
	ed.sync()
	t := &ed.view.text
	p := ed.primary()
	return t.FromUTF16(min(r.Start, r.End)) == p.start() && t.FromUTF16(max(r.Start, r.End)) == p.end()
}

func (ed *editor) replaceText(r *ui.TextInputRange, s string) {
	if ed.o.readOnly {
		return
	}
	if r == nil && !ed.markedActive {
		ed.insert(s)
		return
	}
	ts := ed.targets(r)
	s = lf(s)
	ed.replaceRanges(ts, s, editCompose, -1, -1)
	if ed.stale {
		return
	}
	ed.markedActive, ed.marked = false, nil
	if b := ed.buf(); b != nil {
		b.EndGroup()
	}
	ed.complete.close()
	ed.afterTyping(s)
}

func (ed *editor) SetMarkedText(r *ui.TextInputRange, s string, selected ui.TextInputRange) {
	ed.followOptions()
	defer ed.afterInput()
	ed.retry(func() bool { ed.setMarkedText(r, s, selected); return true })
}

func (ed *editor) setMarkedText(r *ui.TextInputRange, s string, selected ui.TextInputRange) {
	if ed.o.readOnly {
		return
	}
	s = lf(s)
	ts := ed.targets(r)
	// Selected counts UTF-16 units of s.
	sa, sz := utf16ByteOffset(s, selected.Start), utf16ByteOffset(s, selected.End)
	ed.replaceRanges(ts, s, editCompose, sa, sz)
	if ed.stale {
		return
	}
	if b := ed.buf(); b != nil && s == "" {
		b.dropCompose(ed)
	}
	ed.markedActive = s != ""
	ed.marked = ed.marked[:0]
	lo := min(sa, sz)
	switch {
	case s == "":
	case len(ts) == 1 && len(ed.sels) > 1:
		// The range named alone holds the composition.
		p := ed.primary()
		ed.marked = append(ed.marked, ui.TextInputRange{Start: p.start() - lo, End: p.start() - lo + len(s)})
	default:
		for _, sel := range ed.sels {
			ed.marked = append(ed.marked, ui.TextInputRange{Start: sel.start() - lo, End: sel.start() - lo + len(s)})
		}
	}
}

func utf16ByteOffset(s string, u int) int {
	return ui.UTF16ByteOffset(s, max(0, u))
}

// replaceRanges replaces each range with s, selecting sa to sz of it, or
// putting the caret after it.
func (ed *editor) replaceRanges(ts []ui.TextInputRange, s string, kind editKind, sa, sz int) {
	edits := make([]Edit, len(ts))
	for i, t := range ts {
		edits[i] = Edit{Start: t.Start, End: t.End, Text: s}
	}
	single := len(ts) == 1 && len(ed.sels) > 1
	sels := slices.Clone(ed.sels)
	newest := ed.primary().id
	ok := ed.apply(edits, kind, func(move func(int, bias) int) []sel {
		if single {
			// One range the input method named: the newest caret goes in
			// it, where the input method says, the others move with the
			// text.
			for i := range sels {
				sl := &sels[i]
				if sl.id != newest {
					sl.anchor, sl.head = move(sl.anchor, biasRight), move(sl.head, biasRight)
					continue
				}
				start := move(ts[0].Start, biasLeft)
				sl.anchor, sl.head, sl.goal = start+len(s), start+len(s), -1
				if sa >= 0 {
					sl.anchor, sl.head = start+sa, start+sz
				}
			}
			return sels
		}
		var out []sel
		delta := 0
		for i, t := range ts {
			start := t.Start + delta
			delta += len(s) - (t.End - t.Start)
			id := ed.nextID
			if i < len(sels) {
				id = sels[i].id
			}
			sel := sel{anchor: start + len(s), head: start + len(s), goal: -1, id: id}
			if sa >= 0 {
				sel.anchor, sel.head = start+sa, start+sz
			}
			out = append(out, sel)
		}
		return out
	})
	if !ok && s == "" {
		return
	}
}

func (ed *editor) UnmarkText() {
	ed.markedActive, ed.marked = false, nil
	if b := ed.buf(); b != nil {
		b.EndGroup()
	}
}

// SetTextSelection moves the selection, as an on-screen keyboard's cursor
// does (ui.TextInputSelectionSetter): to one selection, leaving what was
// composed in as it is. The selection it has already keeps the composition,
// as Android's setSelection keeps the composing span.
func (ed *editor) SetTextSelection(r ui.TextInputRange) {
	ed.sync()
	if ed.markedActive && len(ed.sels) == 1 && (ui.TextInputRange{Start: min(r.Start, r.End), End: max(r.Start, r.End)}) == ed.Selection().Range {
		return
	}
	ed.UnmarkText()
	t := &ed.view.text
	ed.setSels([]sel{ed.newSel(t.FromUTF16(r.Start), t.FromUTF16(r.End))}, revealFit)
	ed.afterInput()
}

func (ed *editor) BoundsForRange(r ui.TextInputRange) (ui.Rect, ui.TextInputRange, bool) {
	ed.sync()
	t := &ed.view.text
	a := t.FromUTF16(min(r.Start, r.End))
	cr, ok := ed.caretRect(a)
	if !ok {
		return ui.Rect{}, r, false
	}
	x := ed.textX + cr.X - ed.scrollX
	y := float32(float64(cr.Y) - ed.scrollY)
	if y+cr.H < 0 || y > ed.viewH {
		return ui.Rect{}, r, false
	}
	z := t.FromUTF16(max(r.Start, r.End))
	w := float32(1)
	if z > a {
		if cz, ok := ed.caretRect(z); ok && cz.Y == cr.Y {
			w = max(1, cz.X-cr.X)
		}
	}
	return ui.Rect{X: x, Y: y, W: w, H: cr.H}, r, true
}

func (ed *editor) IndexForPoint(p ui.Point) (int, bool) {
	ed.sync()
	cx, cy := ed.toContent(p.X, p.Y)
	off := ed.offsetAt(cx, cy)
	return ed.view.text.UTF16(off), true
}

// autoscroll scrolls while a drag goes past the top or the bottom, or,
// without wrapping, past the text's left or right edge, and reports
// whether it did.
func (ed *editor) autoscroll() bool {
	if !ed.gesture.active {
		return false
	}
	ed.settleWraps()
	dy := past(ed.pointer.Y, 0, ed.viewH)
	before := ed.scrollX
	// As far as the time since the last step goes, in frames of 60 Hz:
	// the speed is a frame's, however far apart the steps.
	now := ed.now()
	frames := float32(1)
	if !ed.autoAt.IsZero() {
		frames = max(0, min(float32(now.Sub(ed.autoAt).Seconds()*60), 60))
	}
	ed.autoAt = now
	edgeSpeed := func(d float32) float32 { return edgeSpeed(d) * frames }
	// A drag of the editor's owner (startDrag) scrolls only up and down.
	if !ed.view.wrap && ed.gesture.drag == nil {
		// The vertical scroll bar's column counts as past the right edge, so
		// that an editor at the screen's edge still scrolls right.
		if dx := past(ed.pointer.X, ed.textX, ed.r.W-ed.trackWidth()); dx != 0 {
			x := ed.scrollX + edgeSpeed(dx)
			if s := ed.o.sharedScroll; s != nil {
				s.setX(x)
			} else {
				ed.scrollX = max(0, min(x, ed.maxScrollX()))
			}
		}
	}
	if dy == 0 && ed.scrollX == before {
		return false
	}
	if dy != 0 {
		ed.setScrollShared(ed.scrollY + float64(edgeSpeed(dy)))
	}
	ed.dragTo(ed.toContent(ed.pointer.X, ed.pointer.Y))
	return true
}

// startDrag has the drag a press begins, until its release, report the
// points of the content it goes over to drag, in place of selecting
// text: as the pointer moves, as the view scrolls under it with the wheel,
// and as it scrolls the view, only up and down, held past its top or
// bottom. A decor's blockInput calls it for a drag of its own.
func (ed *editor) startDrag(drag func(cx float32, cy float64)) {
	ed.gesture = gesture{active: true, drag: drag}
}

// dragTo extends the gesture to the point (cx, cy) of the content: the
// owner's drag (startDrag), or the columns or text it selects.
func (ed *editor) dragTo(cx float32, cy float64) {
	switch {
	case ed.gesture.drag != nil:
		ed.gesture.drag(cx, cy)
	case ed.gesture.mode == 3:
		ed.columnSelect(cx, cy)
	default:
		ed.extendGesture(ed.offsetAt(cx, cy))
	}
}

// past returns how far v lies outside [lo, hi]: negative below lo,
// positive above hi, and 0 within.
func past(v, lo, hi float32) float32 {
	switch {
	case v < lo:
		return v - lo
	case v > hi:
		return v - hi
	}
	return 0
}

// edgeSpeed returns how far a frame of autoscroll moves for a pointer
// d past the edge.
func edgeSpeed(d float32) float32 {
	s := min(abs(d), 300) / 4
	if d < 0 {
		return -s
	}
	return s
}

func abs(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

// firstRune returns the first rune of s.
func firstRune(s string) rune {
	r, _ := utf8.DecodeRuneInString(s)
	return r
}
