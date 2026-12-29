package richtext

import (
	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// pointer handles the pointer pressing, dragging and releasing on the
// editor.
func (ed *editor) pointer(ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerPress:
		// The editor placed the caret for this press: a block's
		// OnPressInside, which runs after it, leaves it there.
		ed.pressTaken = true
		ed.c.Post(func() { ed.pressTaken = false })
		ed.press(ev)
	case ui.PointerMove:
		ed.drag(ev)
	case ui.PointerRelease, ui.PointerCancel:
		ed.release(ev)
	}
}

// at returns where ev is in the box the layout gave the editor, from the
// window's top left: where the editor finds its rows and the text in
// them, whatever pose a parent shows it with (ev.Window is where the
// pose shows the pointer).
func (ed *editor) at(ev ui.PointerEvent) ui.Point {
	b := ed.el.LayoutBounds()
	return ui.Point{X: b.X + ev.X, Y: b.Y + ev.Y}
}

// press puts the caret where the pointer pressed, or selects the word or
// the paragraph there for a double or triple press; on a task's box, it
// checks the task.
func (ed *editor) press(ev ui.PointerEvent) {
	if ev.Button != 0 {
		return
	}
	ed.sync()
	ed.commitCompose()
	ed.pressLink = ""
	p := ed.at(ev)
	if i, ok := ed.taskBox(p); ok && ev.Clicks <= 1 && !ed.opts.ReadOnly {
		ed.doc.ToggleChecked(ed.text.paraStart(i))
		ed.sync()
		ed.changed()
		return
	}
	i, aff := ed.hit(p)
	ed.pressAt = ev.Window
	if ev.Clicks <= 1 && ev.Mods&ui.Shift == 0 {
		ed.pressLink = ed.linkAt(p, i)
	}
	ed.dragging = true
	ed.dragAt = p
	ed.hasDesired = false
	ed.dragUnit = min(max(ev.Clicks, 1), 3)
	switch ed.dragUnit {
	case 1:
		ed.moveTo(i, aff, ev.Mods&ui.Shift != 0)
	case 2:
		a, z := ed.wordAt(i)
		ed.setSel(a, z, text.Downstream)
	default:
		a, z := ed.text.ParagraphRange(i)
		ed.setSel(a, min(z+1, ed.text.Len()), text.Downstream)
	}
	ed.dragStart = [2]int{ed.anchor, ed.caret}
}

// menuPress puts the caret where a right-click opening the context menu
// is, at p in the window, unless it is in the selection, as in a
// TextArea, so that the menu acts there; the editor takes the focus.
func (ed *editor) menuPress(p ui.Point) {
	ed.sync()
	if x, y, ok := ed.el.WindowToLocal(p.X, p.Y); ok {
		b := ed.el.LayoutBounds()
		p = ui.Point{X: b.X + x, Y: b.Y + y}
	}
	if !ed.el.Focused() {
		ed.el.Focus()
	}
	// Not on the scroll bar, right of the rows.
	for _, pv := range ed.rows {
		if pv.el.Valid() {
			if b := pv.el.LayoutBounds(); p.X >= b.X+b.W {
				return
			}
			break
		}
	}
	i, aff := ed.hit(p)
	if a, z := ed.selection(); a == z || i < a || i > z {
		ed.commitCompose()
		ed.hasDesired = false
		ed.moveTo(i, aff, false)
	}
}

// drag extends the selection as the pointer moves pressed, and scrolls
// the text while it is past the editor's top or bottom.
func (ed *editor) drag(ev ui.PointerEvent) {
	if !ed.dragging {
		return
	}
	ed.dragAt = ed.at(ev)
	ed.dragTo(ed.dragAt)
	dx, dy := ev.Window.X-ed.pressAt.X, ev.Window.Y-ed.pressAt.Y
	if ed.caret != ed.dragStart[0] || ed.dragUnit != 1 || dx*dx+dy*dy >= 16 {
		ed.pressLink = ""
	}
	ed.dragScroll()
}

// dragTo extends the selection of a drag to the text at p, in the window.
func (ed *editor) dragTo(p ui.Point) {
	i, aff := ed.hit(p)
	switch ed.dragUnit {
	case 2:
		s, e := ed.wordAt(i)
		if i < ed.dragStart[0] {
			ed.setSel(ed.dragStart[1], s, text.Downstream)
		} else {
			ed.setSel(ed.dragStart[0], max(e, ed.dragStart[1]), text.Downstream)
		}
	case 3:
		a, z := ed.text.ParagraphRange(i)
		if i < ed.dragStart[0] {
			ed.setSel(ed.dragStart[1], a, text.Downstream)
		} else {
			ed.setSel(ed.dragStart[0], min(z+1, ed.text.Len()), text.Downstream)
		}
	default:
		ed.setSel(ed.anchor, i, aff)
	}
}

// release ends a drag, and opens the link a click began on.
func (ed *editor) release(ev ui.PointerEvent) {
	if !ed.dragging {
		return
	}
	ed.stopDrag()
	link := ed.pressLink
	ed.pressLink = ""
	if link == "" || ev.Kind == ui.PointerCancel || ed.caret != ed.anchor {
		return
	}
	p := ed.at(ev)
	if i, _ := ed.hit(p); ed.linkAt(p, i) != link {
		return
	}
	if ed.opts.OnLink != nil {
		ed.opts.OnLink(link)
	} else if ui.SafeToOpen(link) {
		ed.c.OpenURL(link)
	}
}

// rowAt returns the view of the row at p, in the window, its paragraph
// and its box.
func (ed *editor) rowAt(p ui.Point) (*paraView, int, ui.Rect, bool) {
	for _, pv := range ed.rows {
		if !pv.el.Valid() || pv.t == nil {
			continue
		}
		b := pv.el.LayoutBounds()
		if b.Contains(p) {
			i, ok := ed.index(pv.id)
			return pv, i, b, ok
		}
	}
	return nil, 0, ui.Rect{}, false
}

// linkAt returns the link drawn at p, in the window, where the caret i
// is near: hit only where its text or attachment is.
func (ed *editor) linkAt(p ui.Point, i int) string {
	pv, pi, b, ok := ed.rowAt(p)
	if !ok || pv.block {
		return ""
	}
	x, y := p.X-b.X-pv.left, p.Y-b.Y-pv.above
	ps := ed.text.paraStart(pi)
	cl, cn := ed.composing(pi)
	start := 0
	for k := range pv.runs {
		rl := &pv.runs[k]
		a := ed.text.AttributesAt(ps + ed.undisplay(pi, start))
		if cl >= 0 && start >= cl && rl.end <= cl+cn {
			// What is composed is not the link's yet.
			a.Link = ""
		}
		if a.Link != "" && start < rl.end {
			for _, r := range pv.t.selection(start, rl.end) {
				if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
					return a.Link
				}
			}
		}
		start = rl.end
	}
	return ""
}

// PointerCursor returns the pointer's shape at (x, y) in the editor: a
// hand over a link, an arrow over a task's box, and elsewhere the editor's
// I-beam, or an arrow where the text is only read.
func (ed *editor) PointerCursor(x, y float32) style.CursorShape {
	// (x, y) is in the box the layout gave the editor (the pointer is
	// unposed before it arrives), not where a parent's pose shows it.
	b := ed.el.LayoutBounds()
	p := ui.Point{X: b.X + x, Y: b.Y + y}
	if _, ok := ed.taskBox(p); ok {
		return style.CursorDefault
	}
	if ed.linkAt(p, 0) != "" {
		return style.CursorPointer
	}
	if ed.opts.ReadOnly {
		return style.CursorDefault
	}
	return 0
}

// taskBox returns the task whose check box is at p, in the window.
func (ed *editor) taskBox(p ui.Point) (int, bool) {
	pv, i, b, ok := ed.rowAt(p)
	if !ok || pv.block || pv.key.style.List != Tasks {
		return 0, false
	}
	x, lo, hi := p.X-b.X, pv.left-ed.look.indent, pv.left-2
	if in := ed.look.taskInset(); in > 0 {
		// The box's 1em at the start of the task's own room.
		lo, hi = pv.left-in, pv.left-in+ed.look.size
	}
	if x < lo || x >= hi {
		return 0, false
	}
	_, ly, lh := pv.t.caretAt(text.CaretPosition{})
	y := p.Y - b.Y - pv.above
	return i, y >= ly && y < ly+lh
}

// runeAt returns rune i of the text shown.
func (ed *editor) runeAt(i int) rune {
	r, _ := rope.TextOf(ed.text.text).RuneAt(rope.ByteOfRune(ed.text.text, i))
	return r
}

// nextWord returns the end of the word after i; prevWord the start of the
// word before it.
func (ed *editor) nextWord(i int) int {
	n, word, prev := ed.text.Len(), false, rune(0)
	for ; i < n; i++ {
		r := ed.runeAt(i)
		if word && text.WordBoundary(prev, r) {
			break
		}
		word, prev = word || text.IsWordRune(r), r
	}
	return i
}

func (ed *editor) prevWord(i int) int {
	word, next := false, rune(0)
	for ; i > 0; i-- {
		r := ed.runeAt(i - 1)
		if word && text.WordBoundary(r, next) {
			break
		}
		word, next = word || text.IsWordRune(r), r
	}
	return i
}

// wordAt returns the word, or the run of other runes, around i, within its
// paragraph.
func (ed *editor) wordAt(i int) (int, int) {
	n := ed.text.Len()
	if n == 0 {
		return 0, 0
	}
	i = max(0, min(i, n-1))
	at := ed.runeAt(i)
	if at == '\n' {
		return i, i
	}
	a, z := i, i
	for next := at; a > 0; a-- {
		r := ed.runeAt(a - 1)
		if r == '\n' || text.WordBoundary(r, next) {
			break
		}
		next = r
	}
	for prev := at; z < n; z++ {
		r := ed.runeAt(z)
		if r == '\n' || z > i && text.WordBoundary(prev, r) {
			break
		}
		prev = r
	}
	return a, z
}

// visual returns the caret one grapheme left (dir < 0) or right on
// screen, and to the next paragraph at the edge of one.
func (ed *editor) visual(dir int) (int, text.Affinity) {
	i := ed.caretPara()
	ps := ed.text.paraStart(i)
	pv := ed.view(i, ed.layWidth())
	if pv.block {
		if dir < 0 {
			if ed.caret > ps {
				return ps, text.Downstream
			}
			return max(ps-1, 0), text.Downstream
		}
		if pe := ps + seqAt(ed.text.seq(), i).n; ed.caret < pe {
			return pe, text.Downstream
		}
		return min(ed.caret+1, ed.text.Len()), text.Downstream
	}
	pos := text.CaretPosition{Index: ed.display(i, ed.caret-ps), Affinity: ed.affinity}
	next := pv.t.moveCaret(pos, dir)
	if next == pos {
		if dir < 0 {
			return max(ps-1, 0), text.Downstream
		}
		return min(ps+seqAt(ed.text.seq(), i).n+1, ed.text.Len()), text.Downstream
	}
	return ps + ed.undisplay(i, next.Index), next.Affinity
}

// layWidth returns the width the rows are laid out at.
func (ed *editor) layWidth() float32 {
	if ed.width > 0 {
		return ed.width
	}
	return 600
}

// lineEdges returns the start and end of the visual line the caret is
// on.
func (ed *editor) lineEdges() (int, int) {
	i := ed.caretPara()
	ps := ed.text.paraStart(i)
	pv := ed.view(i, ed.layWidth())
	if pv.block {
		return ps, ps + seqAt(ed.text.seq(), i).n
	}
	s, e, _, _ := pv.t.line(text.CaretPosition{Index: ed.display(i, ed.caret-ps), Affinity: ed.affinity})
	s, e = ed.undisplay(i, s), ed.undisplay(i, e)
	n := seqAt(ed.text.seq(), i).n
	if e < n && e > s {
		// Before the space a wrapped line ends with.
		if r := ed.runeAt(ps + e - 1); r == ' ' || r == '\t' {
			e--
		}
	}
	return ps + s, ps + min(e, n)
}

// vertical moves the caret up (lines < 0) or down lines, keeping its x,
// across paragraphs.
func (ed *editor) vertical(lines int, extend bool) {
	if !extend {
		if a, z := ed.selection(); a != z {
			edge := z
			if lines < 0 {
				edge = a
			}
			aff := text.Downstream
			if edge == ed.caret {
				aff = ed.affinity
			}
			ed.moveTo(edge, aff, false)
			ed.hasDesired = false
		}
	}
	w := ed.layWidth()
	i := ed.caretPara()
	ps := ed.text.paraStart(i)
	pv := ed.view(i, w)
	var x float32
	if !pv.block {
		x, _, _ = ed.caretIn(i, pv)
	}
	if !ed.hasDesired {
		ed.desiredX, ed.hasDesired = x, true
	}
	pos := text.CaretPosition{Index: ed.display(i, ed.caret-ps), Affinity: ed.affinity}
	count := ed.text.ParagraphCount()
	for step := 0; step < abs(lines); step++ {
		moved := false
		if !pv.block {
			_, _, ly, lh := pv.t.line(pos)
			try := ly + lh + 1
			if lines < 0 {
				try = ly - 1
			}
			if _, th := pv.t.size(); try >= 0 && try < th {
				np := pv.t.positionAt(ed.desiredX, try)
				if _, _, ny, _ := pv.t.line(np); ny != ly {
					pos, moved = np, true
				}
			}
		}
		if moved {
			continue
		}
		switch {
		case lines < 0 && i > 0:
			i--
			pv = ed.view(i, w)
			pos = text.CaretPosition{}
			if !pv.block {
				_, th := pv.t.size()
				pos = pv.t.positionAt(ed.desiredX, max(th-1, 0))
			}
		case lines < 0:
			pos = text.CaretPosition{}
			step = abs(lines)
		case lines > 0 && i+1 < count:
			i++
			pv = ed.view(i, w)
			pos = text.CaretPosition{}
			if !pv.block {
				pos = pv.t.positionAt(ed.desiredX, 0)
			}
		default:
			pos = text.CaretPosition{Index: ed.displayLen(i, pv)}
			step = abs(lines)
		}
	}
	at := ed.text.paraStart(i) + ed.undisplay(i, pos.Index)
	desired := ed.desiredX
	ed.moveTo(at, pos.Affinity, extend)
	ed.desiredX, ed.hasDesired = desired, true
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// emacsKeys are the Control keys of macOS text views that act as other
// keys.
var emacsKeys = map[ui.Key]ui.Key{ui.KeyB: ui.KeyLeft, ui.KeyF: ui.KeyRight, ui.KeyP: ui.KeyUp, ui.KeyN: ui.KeyDown, ui.KeyH: ui.KeyBackspace, ui.KeyD: ui.KeyDelete}

// key handles a key pressed while the editor has the focus, and reports
// whether it took it.
func (ed *editor) key(k ui.KeyEvent) bool {
	if !ed.el.Focused() {
		// A key the element of a block let go: Escape brings the focus
		// back to the text, and the others are not the text's.
		if k.Key == ui.KeyEscape && k.Mods == 0 {
			ed.backToText()
			return true
		}
		return false
	}
	if ed.opts.OnKey != nil && ed.opts.OnKey(k.Key, k.Mods) {
		return true
	}
	ed.sync()
	took := ed.keyDown(k.Key, k.Mods)
	ed.sync()
	return took
}

func (ed *editor) keyDown(key ui.Key, mods ui.Modifiers) bool {
	if cmd, ok := shortcut(key, mods); ok {
		return ed.run(cmd)
	}
	mac := platform.MacKeys
	shift := mods&ui.Shift != 0
	m := mods &^ ui.Shift
	if mac && m == ui.Ctrl {
		if to, ok := emacsKeys[key]; ok {
			key, m = to, 0
		} else {
			ps, pe := ed.text.ParagraphRange(ed.caret)
			switch key {
			case ui.KeyA:
				ed.moveTo(ps, text.Downstream, shift)
				return true
			case ui.KeyE:
				ed.moveTo(pe, text.Downstream, shift)
				return true
			case ui.KeyK:
				if ed.opts.ReadOnly {
					return true
				}
				if pe == ed.caret && pe < ed.text.Len() {
					pe++
				}
				ed.deleteRange(ed.caret, pe, false)
				return true
			}
		}
	}
	word := (!mac && m == ui.Ctrl) || (mac && m == ui.Alt)
	if key == ui.KeyV && shift && (m == ui.Cmd || m == ui.Cmd|ui.Alt) {
		// Paste and Match Style: ⇧⌥⌘V, and ⇧⌘V as Notes has it.
		return ed.editCommand("pasteAndMatchStyle")
	}
	a, z := ed.selection()
	n := ed.text.Len()
	if key != ui.KeyUp && key != ui.KeyDown && key != ui.KeyPageUp && key != ui.KeyPageDown {
		defer func() { ed.hasDesired = false }()
	}
	switch key {
	case ui.KeyLeft, ui.KeyRight:
		left := key == ui.KeyLeft
		ed.commitCompose()
		switch {
		case m == ui.Alt && !mac:
			return false // back and forward
		case mac && m == ui.Super:
			s, e := ed.lineEdges()
			if left {
				ed.moveTo(s, text.Downstream, shift)
			} else {
				ed.moveTo(e, text.Upstream, shift)
			}
		case word && left:
			ed.moveTo(ed.prevWord(ed.caret), text.Downstream, shift)
		case word:
			ed.moveTo(ed.nextWord(ed.caret), text.Downstream, shift)
		case m != 0:
			return false
		case a != z && !shift && left:
			ed.moveTo(a, text.Downstream, false)
		case a != z && !shift:
			ed.moveTo(z, text.Downstream, false)
		case left:
			i, aff := ed.visual(-1)
			ed.moveTo(i, aff, shift)
		default:
			i, aff := ed.visual(1)
			ed.moveTo(i, aff, shift)
		}
		return true
	case ui.KeyUp, ui.KeyDown:
		ed.commitCompose()
		if mac && m == ui.Super {
			if key == ui.KeyUp {
				ed.moveTo(0, text.Downstream, shift)
			} else {
				ed.moveTo(n, text.Downstream, shift)
			}
			return true
		}
		if mac && m == ui.Alt || !mac && m == ui.Ctrl {
			// By paragraphs.
			a, z := ed.text.ParagraphRange(ed.caret)
			switch {
			case key == ui.KeyUp && ed.caret == a && a > 0:
				a, _ = ed.text.ParagraphRange(a - 1)
				ed.moveTo(a, text.Downstream, shift)
			case key == ui.KeyUp:
				ed.moveTo(a, text.Downstream, shift)
			case mac && ed.caret == z && z < n:
				_, z = ed.text.ParagraphRange(z + 1)
				ed.moveTo(z, text.Upstream, shift)
			case mac:
				ed.moveTo(z, text.Upstream, shift)
			default:
				ed.moveTo(min(z+1, n), text.Downstream, shift)
			}
			ed.hasDesired = false
			return true
		}
		if m != 0 {
			return false
		}
		d := 1
		if key == ui.KeyUp {
			d = -1
		}
		ed.vertical(d, shift)
		return true
	case ui.KeyPageUp, ui.KeyPageDown:
		if m != 0 {
			return false
		}
		ed.commitCompose()
		view := ed.el.LayoutBounds().H
		lines := max(int(view/(ed.look.size*1.3))-1, 1)
		if key == ui.KeyPageUp {
			lines = -lines
		}
		ed.vertical(lines, shift)
		return true
	case ui.KeyHome, ui.KeyEnd:
		ed.commitCompose()
		if m == ui.Ctrl || mac && m == ui.Super {
			if key == ui.KeyHome {
				ed.moveTo(0, text.Downstream, shift)
			} else {
				ed.moveTo(n, text.Downstream, shift)
			}
			return true
		}
		if m != 0 {
			return false
		}
		s, e := ed.lineEdges()
		if key == ui.KeyHome {
			ed.moveTo(s, text.Downstream, shift)
		} else {
			ed.moveTo(e, text.Upstream, shift)
		}
		return true
	case ui.KeyA:
		if m == ui.Cmd {
			return ed.editCommand("selectAll")
		}
	case ui.KeyC, ui.KeyX, ui.KeyV, ui.KeyZ, ui.KeyY:
		if m != ui.Cmd {
			break
		}
		switch key {
		case ui.KeyC:
			return ed.editCommand("copy")
		case ui.KeyX:
			return ed.editCommand("cut")
		case ui.KeyV:
			return ed.editCommand("paste")
		case ui.KeyZ:
			if shift {
				return ed.editCommand("redo")
			}
			return ed.editCommand("undo")
		case ui.KeyY:
			if !mac {
				return ed.editCommand("redo")
			}
		}
	}
	if ed.opts.ReadOnly {
		return false
	}
	p := ed.caretPara()
	st := seqAt(ed.text.seq(), p).style
	ps := ed.text.paraStart(p)
	switch key {
	case ui.KeyBackspace:
		ed.commitCompose()
		a, z = ed.selection()
		switch {
		case a != z:
			ed.deleteRange(a, z, false)
		case m == 0 && ed.caret == ps && special(st):
			// At the start of a list's item, a heading, a quotation or a
			// block of code, Backspace takes the style away before joining.
			ed.command(func(d *Document) { d.FormatParagraphs(unstyle) })
		case mac && m == ui.Super:
			s, _ := ed.lineEdges()
			ed.deleteRange(s, ed.caret, false)
		case word:
			ed.deleteRange(ed.prevWord(ed.caret), ed.caret, false)
		case m != 0:
			return false
		case ed.caret > ps && text.IsCombiningMark(ed.runeAt(ed.caret-1)):
			ed.deleteRange(ed.caret-1, ed.caret, true)
		case ed.caret > 0:
			to, _ := ed.visualFrom(ed.caret, -1)
			ed.deleteRange(min(to, ed.caret-1), ed.caret, true)
		}
		return true
	case ui.KeyDelete:
		ed.commitCompose()
		a, z = ed.selection()
		switch {
		case a != z:
			ed.deleteRange(a, z, false)
		case word:
			ed.deleteRange(ed.caret, ed.nextWord(ed.caret), false)
		case m != 0:
			return false
		case ed.caret < n:
			to, _ := ed.visualFrom(ed.caret, 1)
			ed.deleteRange(ed.caret, max(to, ed.caret+1), false)
		}
		return true
	case ui.KeyEnter:
		if m != 0 {
			return false
		}
		ed.commitCompose()
		if ed.focusBlock() {
			return true
		}
		ed.enter()
		return true
	case ui.KeyTab:
		switch {
		case m != 0:
			return false
		case st.Row != NoRow:
			return ed.tableTab(shift)
		case st.List != NoList:
			if shift {
				return ed.run("outdent")
			}
			return ed.run("indent")
		case st.CodeBlock && !shift:
			ed.insert("\t")
			return true
		}
		return false
	}
	return false
}

// focusBlock gives the focus to the element of the block the caret is
// on, as Enter does to a card, and reports whether there was one: the
// caret on the attachment itself, with no selection, so that Return
// after it makes a new paragraph, and one with a selection deletes it.
func (ed *editor) focusBlock() bool {
	if a, z := ed.selection(); a != z {
		return false
	}
	p := ed.caretPara()
	if ed.caret != ed.text.paraStart(p) {
		return false
	}
	pv := ed.rows[seqAt(ed.text.seq(), p).id]
	if pv == nil || !pv.block || !pv.blockEl.Valid() {
		return false
	}
	pv.blockEl.Focus()
	return true
}

// backToText brings the focus back from the element of a block to the
// text, with the caret on the block's attachment, as Escape pressed in
// the element does.
func (ed *editor) backToText() {
	ed.sync()
	for id, pv := range ed.rows {
		if pv.block && pv.blockEl.Valid() && pv.blockEl.FocusWithin() {
			if i, ok := ed.index(id); ok {
				at := ed.text.paraStart(i)
				ed.selectQuietly(at)
			}
			break
		}
	}
	ed.el.Focus()
}

// pressBlock brings the caret to the attachment of block id as the
// element of the block is pressed, without scrolling the text: the press
// is the element's, as a button's.
func (ed *editor) pressBlock(id uint64) {
	if ed.pressTaken {
		// The press was on the room beside the element, which the
		// editor took and put the caret by.
		return
	}
	ed.sync()
	i, ok := ed.index(id)
	if !ok || blockAttachment(seqAt(ed.text.seq(), i)) == nil {
		return
	}
	ed.commitCompose()
	ed.hasDesired = false
	ed.selectQuietly(ed.text.paraStart(i))
}

// selectQuietly puts the caret at i, as the user did, without scrolling
// it into view.
func (ed *editor) selectQuietly(i int) {
	ed.selectRange(i, i, text.Downstream, false)
}

// visualFrom returns the grapheme's edge after i (dir > 0) or before it
// in logical order: one grapheme, a newline one.
func (ed *editor) visualFrom(i, dir int) (int, bool) {
	p := ed.text.paraAt(i)
	ps := ed.text.paraStart(p)
	pe := ps + seqAt(ed.text.seq(), p).n
	if dir < 0 && i == ps {
		return max(i-1, 0), true
	}
	if dir > 0 && i >= pe {
		return min(i+1, ed.text.Len()), true
	}
	runes := []rune(lineOf(ed.text, p))
	var b text.Boundaries
	b.Reset(runes)
	if dir < 0 {
		return ps + b.PrevGrapheme(i-ps), true
	}
	return ps + b.NextGrapheme(i-ps), true
}

// shortcut returns the command a key with mods runs: ⌘B, ⌘I, ⌘U, ⇧⌘X, ⌘E,
// ⌘K, ⇧⌘7, ⇧⌘8, ⇧⌘L, ⌘], ⌘[, ⇧⌘{, ⇧⌘|, ⇧⌘} and ⌥⌘0–6 on macOS, as Pages,
// Notes and Google Docs have them, with Control in place of Command
// elsewhere, where Ctrl+L, Ctrl+E, Ctrl+R align, as in Word.
func shortcut(key ui.Key, mods ui.Modifiers) (string, bool) {
	mac := platform.MacKeys
	switch mods {
	case ui.Cmd:
		switch key {
		case ui.KeyB:
			return "bold", true
		case ui.KeyI:
			return "italic", true
		case ui.KeyU:
			return "underline", true
		case ui.KeyK:
			return "link", true
		case ui.KeyBracketRight:
			return "indent", true
		case ui.KeyBracketLeft:
			return "outdent", true
		case ui.KeyE:
			if mac {
				return "code", true
			}
			return "alignCenter", true
		case ui.KeyL:
			if !mac {
				return "alignLeft", true
			}
		case ui.KeyR:
			if !mac {
				return "alignRight", true
			}
		}
	case ui.Cmd | ui.Shift:
		switch key {
		case ui.KeyX:
			return "strikethrough", true
		case ui.Key7:
			return "numbers", true
		case ui.Key8:
			return "bullets", true
		case ui.KeyL:
			return "tasks", true
		case ui.KeyBracketLeft:
			if mac {
				return "alignLeft", true
			}
		case ui.KeyBracketRight:
			if mac {
				return "alignRight", true
			}
		case ui.KeyBackslash:
			if mac {
				return "alignCenter", true
			}
		case ui.KeyE:
			if !mac {
				return "code", true
			}
		}
	case ui.Cmd | ui.Alt:
		if key >= ui.Key0 && key <= ui.Key6 {
			return "heading" + string(rune('0'+int(key-ui.Key0))), true
		}
	}
	return "", false
}

// menu builds the editor's context menu.
func (ed *editor) menu(m *ui.Menu) {
	a, z := ed.selection()
	ro := ed.opts.ReadOnly
	m.Item(l10n.Cut()).Shortcut(ui.Cmd, ui.KeyX).Disabled(ro || a == z).OnClick(func() { ed.editCommand("cut") })
	m.Item(l10n.Copy()).Shortcut(ui.Cmd, ui.KeyC).Disabled(a == z).OnClick(func() { ed.editCommand("copy") })
	m.Item(l10n.Paste()).Shortcut(ui.Cmd, ui.KeyV).Disabled(ro).OnClick(func() { ed.editCommand("paste") })
	m.Separator()
	m.Item(l10n.SelectAll()).Shortcut(ui.Cmd, ui.KeyA).OnClick(func() { ed.editCommand("selectAll") })
}
