package ui

import (
	"runtime"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/internal/text"
)

// editKind is what an edit did, which the history joins runs of.
type editKind uint8

const (
	editOther editKind = iota
	editTyping
	editDeleting
	// editComposing is what an input method commits, one step with the
	// text it replaced while its composition lasts (textEdit.tx).
	editComposing
)

// textHistory is the edits a text input can take back.
type textHistory struct {
	undo, redo []textSnapshot
	// last is the kind of the last edit, at the caret after it, and when
	// it was made: typing on from there within a second joins it.
	last editKind
	at   int
	when time.Time
}

// textSnapshot is a text and its selection, as an edit found them: a
// version of the rope, which shares what later edits did not change. It
// keeps no string of the whole text, which a step would copy each.
type textSnapshot struct {
	doc           rope.Text
	caret, anchor int
	// vis is the selection as the arrows left it, its ranges its own.
	vis *visualSel
}

// maxUndo is how many edits a text input can take back.
const maxUndo = 200

// edit puts s in place of the runes from a to b, as an edit of kind k.
func (ed *textEdit) edit(a, b int, s string, k editKind) {
	if ed.readOnly {
		return
	}
	n := ed.n()
	a, b = max(0, min(a, n)), max(0, min(b, n))
	if a > b {
		a, b = b, a
	}
	if ed.code != nil && s != "" {
		// What the code takes of s, over what it replaces.
		var ok bool
		if a, b, s, ok = ed.code.accept(a, b, s); !ok {
			ed.changed()
			return
		}
	}
	dropped := false
	if ed.maxLen > 0 && s != "" {
		s = ed.fit(a, b, s)
		dropped = s == ""
	}
	if a == b && s == "" {
		if dropped {
			// No room for any of it: the text stays, but what was
			// composed of it, which the caller cleared, shows no more.
			ed.changed()
		}
		return
	}
	ed.historyStep(k)
	ed.replace(a, b, s)
	ed.edited(a+utf8.RuneCountInString(s), k)
	if ed.code != nil {
		ed.code.edited()
	}
}

// historyStep starts a step of the history for an edit of kind k, unless
// it goes on the last: typing on where the last typing left the caret.
func (ed *textEdit) historyStep(k editKind) {
	h := &ed.hist
	if k == editComposing && ed.tx {
		// In the composition's step, which its first change makes.
		if !ed.txStep {
			ed.pushHistory()
			ed.txStep = true
		}
	} else if k == editOther || k == editComposing || k != h.last || ed.caret != h.at || ed.caret != ed.anchor ||
		ed.e.clock().Sub(h.when) >= time.Second {
		// A pause of a second ends a step of typing.
		ed.pushHistory()
	}
	h.dropRedo()
}

// edited puts the caret at caret after an edit of kind k, and gives the
// app the text.
func (ed *textEdit) edited(caret int, k editKind) {
	ed.caret, ed.anchor = caret, caret
	ed.goal = false
	ed.commit()
	ed.changed()
	ed.hist.last, ed.hist.at, ed.hist.when = k, ed.caret, ed.e.clock()
}

// replaceAll makes s the whole text, as an edit the user can undo, with
// the caret at its end: a suggestion chosen, a field cleared.
func (ed *textEdit) replaceAll(s string) {
	if ed.composing != "" {
		ed.setComposing("")
		ed.changed()
	}
	if s == ed.doc.String() {
		n := ed.n()
		ed.caret, ed.anchor = n, n
		ed.moved()
		return
	}
	ed.edit(0, ed.n(), s, editOther)
}

// pushHistory starts a step of the history at the text as it is.
func (ed *textEdit) pushHistory() {
	h := &ed.hist
	h.undo = append(h.undo, ed.snapshot())
	if len(h.undo) > maxUndo {
		h.undo[0] = textSnapshot{}
		h.undo = h.undo[1:]
	}
	h.dropRedo()
}

// dropRedo forgets what could be redone, and lets go of its texts.
func (h *textHistory) dropRedo() {
	clear(h.redo)
	h.redo = h.redo[:0]
}

// snapshot returns the text and the selection, for the history.
func (ed *textEdit) snapshot() textSnapshot {
	s := textSnapshot{doc: ed.doc, caret: ed.caret, anchor: ed.anchor}
	if v := ed.visual(); v != nil {
		c := *v
		c.ranges = slices.Clone(v.ranges)
		s.vis = &c
	}
	return s
}

// commit gives the text the user changed to the app: its value, or its
// buffer, and runs the input's OnChange.
func (ed *textEdit) commit() {
	if ed.buf != nil {
		v, ok := ed.buf.commit(ed.bver, ed.doc.Root())
		ed.bver = v
		if !ok {
			// The buffer changed under the editor: its text wins.
			snap := ed.buf.Snapshot()
			ed.load(rope.TextOf(snap.root))
			ed.bver = snap.version
			n := ed.n()
			ed.caret, ed.anchor = min(ed.caret, n), min(ed.anchor, n)
			return
		}
		ed.e.userChanged(ed.id)
		return
	}
	was := ed.text
	ed.text = ed.doc.String()
	ed.value.Set(ed.text)
	if ed.text != was && !ed.ownText {
		ed.e.userChanged(ed.id)
	}
}

// restore makes the text and the selection those of s.
func (ed *textEdit) restore(s textSnapshot) {
	was := ed.text
	if ed.buf == nil {
		ed.setText(s.doc.String())
		// Keep the prior text so commit sees the change and fires OnChange.
		ed.text = was
	} else {
		ed.load(s.doc)
	}
	ed.doc = s.doc
	n := ed.n()
	ed.caret, ed.anchor = min(s.caret, n), min(s.anchor, n)
	if v := s.vis; v != nil && ed.caret == v.caret && ed.anchor == v.anchor {
		// The selection the arrows made, over the text as it was.
		ed.vis = *v
		ed.vis.ranges = slices.Clone(v.ranges)
		ed.vis.root = ed.doc.Root()
	}
	ed.goal = false
	ed.commit()
	ed.changed()
}

// takeBack undoes the last edit, or redoes the last undone.
func (ed *textEdit) takeBack(redo bool) {
	from, to := &ed.hist.undo, &ed.hist.redo
	if redo {
		from, to = to, from
	}
	if len(*from) == 0 || ed.readOnly {
		return
	}
	s := (*from)[len(*from)-1]
	(*from)[len(*from)-1] = textSnapshot{}
	*from = (*from)[:len(*from)-1]
	*to = append(*to, ed.snapshot())
	ed.setComposing("")
	ed.restore(s)
	ed.hist.last = editOther
}

// The textEditor methods: what input methods type and compose, as events
// (a Tester's Type and Compose, and platforms without the client).

func (ed *textEdit) insert(s string, replace bool, from, to int) {
	rs := ed.ranges()
	ed.setComposing("")
	replace = replace && !ed.password // it told the input method no text
	a, b := ed.sel()
	if replace {
		a, b, rs = ed.imeBase+from, ed.imeBase+to, nil
	}
	k := editOther
	switch {
	case ed.tx:
		// What was composed, committed: one step of the history with
		// the selection the composition replaced, as through the client.
		k = editComposing
	case !replace && a == b && utf8.RuneCountInString(s) == 1:
		k = editTyping
	}
	if s == "" && a == b {
		// A composition taken back: the text is as it was.
		ed.tx = false
		ed.changed()
		return
	}
	if len(rs) > 1 {
		ed.editSelection(ed.clean(s), k)
	} else {
		ed.edit(a, b, ed.clean(s), k)
	}
	ed.tx = false
}

func (ed *textEdit) compose(s string, caret int, replace bool, from, to int) {
	if ed.readOnly {
		return
	}
	if !ed.tx {
		// The composition is one step of the history, with what it
		// replaces, as through the client (SetMarkedText).
		ed.tx, ed.txStep = true, false
	}
	if replace && !ed.password {
		ed.edit(ed.imeBase+from, ed.imeBase+to, "", editComposing)
	} else if a, b := ed.sel(); a != b {
		ed.editSelection("", editComposing)
	}
	ed.setComposing(ed.clean(s))
	if ed.composing == "" && !ed.txStep {
		// Given up having changed nothing: no step.
		ed.tx = false
	}
	ed.composeAt = max(0, min(caret, utf8.RuneCountInString(ed.composing)))
	at := UTF16Len(string([]rune(ed.composing)[:ed.composeAt]))
	ed.composeSel = TextInputRange{Start: at, End: at}
	ed.changed()
}

func (ed *textEdit) blur() {
	ed.stopDrag()
	// What is composed stays, committed in the composition's step of the
	// history, as the system's text fields keep it: the value has it
	// before the element's OnFocus(false), and a button's OnClick that
	// took the focus. What is typed next is a step of its own.
	ed.commitComposition()
	ed.tx, ed.txStep = false, false
}

// focusIn shows the caret as the input takes the focus.
func (ed *textEdit) focusIn() { ed.blink() }

func (ed *textEdit) inputState() platform.TextInputState {
	if ed.readOnly {
		// A read-only input takes no text: the window has no session of
		// text input, no input method and no on-screen keyboard, while
		// keys still move and select.
		return platform.TextInputState{}
	}
	r := ed.e.absRect(ed.id)
	l, t, _, _ := ed.e.style(ed.id).edges()
	ed.relayout()
	cx, cy, ch := ed.caretXY(ed.caret)
	k := ed.paraOf(ed.caret)
	pa, pb := ed.edges(k)
	ed.imeBase = pa
	a, b := ed.sel()
	st := platform.TextInputState{
		Active:        true,
		Caret:         rectF(ed.e.posedRect(ed.id, Rect{r.X + l + cx - ed.scrollX, r.Y + t + cy - ed.scrollY, 1, ch})),
		Text:          ed.paraText(k),
		Start:         max(0, min(a-pa, pb-pa)),
		End:           max(0, min(b-pa, pb-pa)),
		Client:        ed.client(),
		Traits:        ed.textTraits(),
		NoInputMethod: ed.noInputMethod,
	}
	if ed.password {
		// Input methods read none of a password, as the system's secure
		// fields tell them nothing.
		st.Text, st.Start, st.End, st.Client = "", 0, 0, nil
	}
	return st
}

// accessEdit does what assistive technology asks of the text: select a
// range of runes, replace it all, or type at the selection.
func (ed *textEdit) accessEdit(ev platform.SurfaceEvent) {
	switch ev.Action {
	case platform.AccessSelectText:
		n := ed.n()
		ed.anchor, ed.caret = max(0, min(ev.From, n)), max(0, min(ev.To, n))
		ed.vis = visualSel{}
		ed.goal = false
		ed.setComposing("")
		ed.moved()
	case platform.AccessSetValue:
		ed.anchor, ed.caret = 0, ed.n()
		ed.insert(ev.Text, false, 0, 0)
	case platform.AccessInsertText:
		ed.insert(ev.Text, false, 0, 0)
	}
}

// TextKey is a key pressed in a text input, as OnTextKey's function sees
// it, before the input takes it. Text and SetText are valid while the
// function runs, and panic after.
type TextKey struct {
	Key  Key
	Mods Modifiers
	ed   *textEdit
	seq  uint64
}

// valid returns the editor, and panics unless k's function is running.
func (k TextKey) valid() *textEdit {
	if k.ed == nil || !k.ed.keying || k.ed.keySeq != k.seq {
		panic("ui: a TextKey is valid only while its OnTextKey function runs")
	}
	return k.ed
}

// Text returns the text of the input as the key comes.
func (k TextKey) Text() string { return k.valid().whole() }

// SetText replaces the text of the input, and its value or buffer, as the
// app setting them does: a composer clears the draft it sent, Up puts the
// last message back.
func (k TextKey) SetText(s string) {
	ed := k.valid()
	ed.setComposing("")
	if ed.buf != nil {
		ed.buf.Set(s)
		return
	}
	ed.value.Set(s)
}

// typesText reports whether a key types text as it is pressed, which
// OnTextKey does not see: a character without Cmd or Ctrl.
func typesText(k KeyEvent) bool {
	if k.Mods&(Cmd|Ctrl) != 0 {
		return false
	}
	switch k.Key {
	case KeyEnter, KeyTab, KeyEscape, KeyBackspace, KeyDelete, KeyInsert, KeyLeft, KeyRight, KeyUp, KeyDown,
		KeyHome, KeyEnd, KeyPageUp, KeyPageDown:
		return false
	}
	return true
}

// key handles a key pressed while the input has the focus: OnTextKey's
// function sees it first.
func (ed *textEdit) key(k KeyEvent) bool {
	if ed.e.focused != ed.id {
		// The key of an element inside the input that has the focus, as an
		// app's own clear button: not one for the text.
		return false
	}
	if ed.keys != nil && ed.keys(k) {
		return true
	}
	if ed.appKey(k) {
		return true
	}
	return ed.editKey(k)
}

// appKey offers the key to the app's OnTextKey, reporting whether it took
// it.
func (ed *textEdit) appKey(k KeyEvent) bool {
	if ed.onTextKey == nil || ed.composing != "" || typesText(k) {
		return false
	}
	ed.keySeq++
	ed.keying = true
	took := ed.onTextKey(TextKey{Key: k.Key, Mods: k.Mods, ed: ed, seq: ed.keySeq})
	ed.keying = false
	return took
}

// emacsKeys are the Control keys of macOS text fields that act as other
// keys, after Emacs.
var emacsKeys = [...]struct{ from, to Key }{
	{KeyB, KeyLeft}, {KeyF, KeyRight}, {KeyP, KeyUp}, {KeyN, KeyDown}, {KeyH, KeyBackspace}, {KeyD, KeyDelete},
}

// editKey edits, moves the caret or selects as the key says.
func (ed *textEdit) editKey(k KeyEvent) bool {
	mac := platform.MacKeys
	shift := k.Mods&Shift != 0
	mods := k.Mods &^ Shift
	if mac && mods == Ctrl {
		// macOS's text fields take Emacs's keys (NSStandardKeyBindingResponding).
		for _, m := range emacsKeys {
			if k.Key == m.from {
				k.Key, k.Mods, mods = m.to, k.Mods&Shift, 0
				break
			}
		}
		if mods == Ctrl && ed.emacsKey(k.Key, shift) {
			return true
		}
	}
	word := Ctrl
	if mac {
		word = Alt
	}
	n := ed.n()
	a, b := ed.sel()
	vertical := false
	move := func(to int) {
		ed.vis = visualSel{}
		ed.caret = max(0, min(to, n))
		if !shift {
			ed.anchor = ed.caret
		}
		ed.goal = ed.goal && vertical
		ed.moved()
	}
	ed.relayout()
	switch {
	case (k.Key == KeyLeft || k.Key == KeyRight) && mods == 0:
		// As the text shows, through words of both directions: a
		// selection ends at its edge on that side, and Shift selects
		// what shows between the anchor and the caret.
		dir := 1
		if k.Key == KeyLeft {
			dir = -1
		}
		if a != b && !shift {
			ed.movePosition(ed.collapseVisual(dir), false)
		} else {
			ed.movePosition(ed.visualNext(dir), shift)
		}
	case (k.Key == KeyLeft || k.Key == KeyRight) && (mods == word || mac && mods == Super):
		// Words and line ends go the way the arrow points, as AppKit's
		// moveWordLeft: and moveToLeftEndOfLine: do: back in the text of
		// a left-to-right paragraph, forward in a right-to-left one.
		forward := (k.Key == KeyRight) != ed.caretParagraphRTL()
		switch {
		case mods == word && forward:
			move(ed.nextWord(ed.caret))
		case mods == word:
			move(ed.prevWord(ed.caret))
		case forward:
			_, e := ed.lineEdges(ed.caret)
			move(e)
		default:
			s, _ := ed.lineEdges(ed.caret)
			move(s)
		}
	case k.Key == KeyHome && mods == 0:
		s, _ := ed.lineEdges(ed.caret)
		move(s)
	case k.Key == KeyEnd && mods == 0:
		_, e := ed.lineEdges(ed.caret)
		move(e)
	case k.Key == KeyHome && mods == Ctrl, mac && k.Key == KeyUp && mods == Super:
		move(0)
	case k.Key == KeyEnd && mods == Ctrl, mac && k.Key == KeyDown && mods == Super:
		move(n)
	case (k.Key == KeyUp || k.Key == KeyDown) && mods == word:
		// By paragraphs, as the rich text editor (package richtext): up
		// to the start of the caret's paragraph, or the one before's when
		// it is there; down to its end, or the one after's, on macOS
		// (AppKit's moveParagraphForwardAndModifySelection:), and to the
		// start of the next elsewhere, as Windows' rich edit controls.
		// An input's are its start and its end. A selection collapses to
		// its edge on the arrow's side first.
		at := ed.caret
		collapse := a != b && !shift
		if collapse {
			at = b
			if k.Key == KeyUp {
				at = a
			}
		}
		p := ed.paraOf(at)
		s, e := ed.edges(p)
		switch {
		case k.Key == KeyUp && (at > s || collapse):
			move(s)
		case k.Key == KeyUp:
			s, _ = ed.edges(max(p-1, 0))
			move(s)
		case !mac:
			move(e + 1)
		case at < e || collapse:
			move(e)
		default:
			_, e = ed.edges(min(p+1, ed.count()-1))
			move(e)
		}
	case ed.multi && mods == 0 && (k.Key == KeyUp || k.Key == KeyDown):
		vertical = true
		move(ed.vertical(k.Key))
	case k.Key == KeyPageUp || k.Key == KeyPageDown:
		// Alone they page a text area's text, and with Alt on macOS any
		// input's, as NSTextView's pageDown:. With another modifier they
		// go to shortcuts first, as Ctrl+PageDown switching tabs, and
		// page the text once none took them (unclaimedKey).
		if !(mods == 0 && ed.multi || mods == Alt && mac || mods != 0 && ed.unclaimed) {
			return false
		}
		switch {
		case ed.multi:
			vertical = true
			move(ed.vertical(k.Key))
		case k.Key == KeyPageUp:
			move(0)
		default:
			move(n)
		}
	case k.Key == KeyBackspace && (mods == 0 || mods == word || mac && mods == Super):
		if a == b {
			switch mods {
			case 0:
				// A mark after a letter goes alone, as an accent typed
				// apart, or a vowel of Thai; the rest a grapheme at a time.
				if a > 0 && text.IsCombiningMark(ed.runeBefore(a)) {
					a--
				} else {
					a = ed.prevGrapheme(a)
				}
			case word:
				a = ed.prevWord(a)
			default:
				a, _ = ed.lineEdges(a)
				if a == b {
					a = max(a-1, 0)
				}
			}
			ed.edit(a, b, "", editDeleting)
		} else {
			ed.editSelection("", editDeleting)
		}
	case !mac && k.Key == KeyDelete && k.Mods == Shift && ed.Command("cut", false):
		// Shift+Delete cuts, as in Windows' and GTK's fields (CUA), when
		// there is a selection to cut; with none it deletes as Delete.
		ed.Command("cut", true)
	case k.Key == KeyDelete && (mods == 0 || mods == word):
		if a == b {
			if mods == 0 {
				b = ed.nextGrapheme(b)
			} else {
				b = ed.nextWord(b)
			}
			ed.edit(a, b, "", editDeleting)
		} else {
			ed.editSelection("", editDeleting)
		}
	case k.Key == KeyA && k.Mods == Cmd:
		ed.Command("selectAll", true)
	case k.Key == KeyC && k.Mods == Cmd:
		ed.Command("copy", true)
	case k.Key == KeyX && k.Mods == Cmd:
		ed.Command("cut", true)
	case k.Key == KeyV && k.Mods == Cmd:
		ed.Command("paste", true)
	case !mac && k.Key == KeyInsert && k.Mods == Ctrl:
		ed.Command("copy", true)
	case !mac && k.Key == KeyInsert && k.Mods == Shift:
		ed.Command("paste", true)
	case k.Key == KeyZ && mods == Cmd:
		ed.takeBack(shift)
	case !mac && k.Key == KeyY && k.Mods == Ctrl:
		ed.takeBack(true)
	case k.Key == KeyEnter && (mods == 0 && !ed.multi || mods == Cmd && ed.multi):
		if ed.submit == nil {
			return false
		}
		ed.submit()
	case k.Key == KeyEnter && mods == 0 && ed.multi:
		ed.editSelection("\n", editOther)
	default:
		return false
	}
	return true
}

// emacsKey does Control-A, -E and -K of macOS's text fields, which move
// to the start and the end of the paragraph and delete to its end, and
// reports whether key was one of them.
func (ed *textEdit) emacsKey(key Key, shift bool) bool {
	start, end := ed.edges(ed.paraOf(ed.caret))
	move := func(to int) {
		ed.caret = to
		if !shift {
			ed.anchor = to
		}
		ed.goal = false
		ed.moved()
	}
	ed.relayout()
	switch key {
	case KeyA:
		move(start)
	case KeyE:
		move(end)
	case KeyK:
		if end == ed.caret && end < ed.n() {
			end++ // at the end, joins the next paragraph
		}
		ed.edit(ed.caret, end, "", editDeleting)
	default:
		return false
	}
	return true
}

// unclaimedKey pages the text with PageUp or PageDown and a modifier
// that no shortcut took, as before shortcuts came first, and reports
// whether it did.
func (ed *textEdit) unclaimedKey(k KeyEvent) bool {
	if ed.readOnly || k.Key != KeyPageUp && k.Key != KeyPageDown || k.Mods&^Shift == 0 {
		return false
	}
	ed.unclaimed = true
	defer func() { ed.unclaimed = false }()
	var took bool
	ed.e.handle(func() { took = ed.editKey(k) })
	return took
}

// Command does, or with run false only tells whether it would act, the
// Edit menu's command name on the text: "undo", "redo", "cut", "copy",
// "paste", "pasteAndMatchStyle", "delete" and "selectAll".
func (ed *textEdit) Command(name string, run bool) bool {
	a, b := ed.sel()
	n := ed.n()
	editable := !ed.readOnly
	switch name {
	case "copy", "cut", "delete":
		if a == b || name != "copy" && !editable || name != "delete" && ed.password {
			return false
		}
		if run {
			if name != "delete" {
				if cb := ed.e.host.clipboard(); cb != nil {
					cb.WriteText(ed.selected())
				}
			}
			if name != "copy" {
				ed.editSelection("", editOther)
			}
		}
	case "paste", "pasteAndMatchStyle":
		cb := ed.e.host.clipboard()
		if !editable || cb == nil {
			return false
		}
		s := cb.ReadText()
		if s == "" && ed.onPaste == nil {
			return false
		}
		if run && (ed.onPaste == nil || !ed.onPaste(s)) && s != "" {
			ed.setComposing("")
			// Over the selection as it is now: OnPaste may have moved it.
			ed.editSelection(ed.clean(s), editOther)
		}
	case "selectAll":
		if n == 0 {
			return false
		}
		if run {
			ed.setComposing("")
			ed.anchor, ed.caret = 0, n
			ed.moved()
		}
	case "undo", "redo":
		h := ed.hist.undo
		if name == "redo" {
			h = ed.hist.redo
		}
		if !editable || len(h) == 0 {
			return false
		}
		if run {
			ed.takeBack(name == "redo")
		}
	default:
		return false
	}
	return true
}

// editItems are the items of a text's menu of editing commands: its
// platform's text fields'.
func editItems(readOnly, selectable bool) []string {
	switch {
	case readOnly || selectable:
		return []string{"copy", "", "selectAll"}
	case platform.MacKeys:
		return []string{"cut", "copy", "paste", "", "selectAll"}
	case runtime.GOOS == "windows":
		return []string{"undo", "", "cut", "copy", "paste", "delete", "", "selectAll"}
	}
	return []string{"cut", "copy", "paste", "delete", "", "selectAll"}
}

// vertical returns where Up, Down, Page Up or Page Down move the caret
// to, keeping its x.
func (ed *textEdit) vertical(key Key) int {
	x, y, h := ed.caretXY(ed.caret)
	if !ed.goal {
		ed.goalX, ed.goal = x, true
	}
	page := max(ed.viewH-h, h)
	var to float32
	switch key {
	case KeyUp:
		to = y - 1
	case KeyDown:
		to = y + h + 1
	case KeyPageUp:
		to = y - page
	default:
		to = y + h + page
	}
	if to < 0 {
		return 0
	}
	if to >= ed.height() {
		return ed.n()
	}
	return ed.indexAt(ed.goalX, to)
}

// pointer places the caret, and selects, as the pointer presses and drags
// on the input: a double press selects words, a triple press paragraphs.
func (ed *textEdit) pointer(ev PointerEvent) {
	if ev.Kind == PointerCancel || ev.Kind == PointerRelease && ev.Button == 0 {
		ed.stopDrag()
		return
	}
	if ev.Kind != PointerPress && ev.Kind != PointerMove || ev.Button != 0 {
		return
	}
	l, t, _, _ := ed.e.style(ed.id).edges()
	ed.relayout()
	x, y := ev.X-l+ed.scrollX, ev.Y-t+ed.scrollY
	if !ed.multi {
		y = 1
	}
	if ed.composing != "" {
		ed.insert(ed.composing, false, 0, 0)
		ed.relayout()
	}
	i := ed.indexAt(x, y)
	ed.goal = false
	ed.vis = visualSel{}
	if ev.Kind == PointerPress {
		ed.stopDrag()
		ed.unit = max(1, min(ev.Clicks, 3))
		if ev.Mods&Shift != 0 && ed.unit == 1 {
			ed.caret = i
			ed.from, ed.to = ed.anchor, ed.anchor
		} else {
			ed.from, ed.to = ed.unitAt(i, ed.unit)
			ed.anchor, ed.caret = ed.from, ed.to
		}
		ed.moved()
		return
	}
	a, b := ed.unitAt(i, ed.unit)
	na, nc := ed.from, max(b, ed.to)
	if a < ed.from {
		na, nc = ed.to, a
	}
	if na != ed.anchor || nc != ed.caret {
		ed.anchor, ed.caret = na, nc
		ed.moved()
	}
	// Past an edge, the text scrolls along, frame after frame.
	ed.dragAt = Point{ev.X, ev.Y}
	ed.dragStep()
}

func (ed *textEdit) canPastePrimary(Point) bool {
	return ed.alive() && !ed.readOnly
}

func (ed *textEdit) pastePrimary(at Point, text string) {
	if !ed.alive() || ed.readOnly || text == "" {
		return
	}
	l, t, _, _ := ed.e.style(ed.id).edges()
	ed.relayout()
	x, y := at.X-l+ed.scrollX, at.Y-t+ed.scrollY
	if !ed.multi {
		y = 1
	}
	if ed.composing != "" {
		ed.insert(ed.composing, false, 0, 0)
		ed.relayout()
	}
	i := ed.indexAt(x, y)
	ed.goal = false
	ed.vis = visualSel{}
	ed.anchor, ed.caret = i, i
	if ed.onPaste != nil && ed.onPaste(text) {
		ed.moved()
		return
	}
	if s := ed.clean(text); s != "" {
		ed.editSelection(s, editOther)
	} else {
		ed.moved()
	}
}

// setSelection selects the runes from start to end, kept within the
// text.
// replaceText puts s in place of the runes from start to end as the
// app's edit, a step of undo of its own (ReplaceText).
func (ed *textEdit) replaceText(start, end int, s string) {
	if !ed.alive() {
		return
	}
	n := ed.n()
	start, end = max(0, min(start, n)), max(0, min(end, n))
	start, end = min(start, end), max(start, end)
	// As the input takes it: a text it holds already is no edit.
	s = ed.clean(s)
	if ed.composing == "" && ed.slice(start, end) == s {
		return
	}
	if ed.composing != "" {
		ed.setComposing("")
		ed.composeAt, ed.composeSel = 0, TextInputRange{}
	}
	ed.tx, ed.txStep = false, false
	// The app's text: MaxLength does not cut it, as it does not cut a
	// value the app sets, and a read-only input takes it too.
	maxLen, ro := ed.maxLen, ed.readOnly
	ed.maxLen, ed.readOnly = 0, false
	ed.edit(start, end, s, editOther)
	ed.maxLen, ed.readOnly = maxLen, ro
}

// carry takes the caret, the selection and the history of edits of the
// editor from, which a Dynamic remade ed in place of, when both edit the
// same value or buffer and have the same text: the user goes on typing
// where they were, and undo takes back what they typed before.
func (ed *textEdit) carry(from any) {
	old, ok := from.(*textEdit)
	if !ok || old == ed || !ed.alive() || old.multi != ed.multi || old.value != ed.value || old.buf != ed.buf ||
		old.composing != "" || ed.buf == nil && old.text != ed.text || ed.buf != nil && old.bver != ed.bver {
		return
	}
	n := ed.n()
	ed.caret, ed.anchor = min(old.caret, n), min(old.anchor, n)
	ed.vis = old.vis
	ed.goal, ed.goalX = false, 0
	ed.moved()
	ed.hist = old.hist
	old.hist = textHistory{}
}

func (ed *textEdit) setSelection(start, end int) {
	if !ed.alive() {
		return
	}
	ed.commitComposition()
	ed.tx = false
	n := ed.n()
	ed.anchor, ed.caret = max(0, min(start, n)), max(0, min(end, n))
	ed.vis = visualSel{}
	ed.goal = false
	ed.moved()
}

// menuAt readies the input for its context menu opened at p in the
// window: it takes the focus, and a press outside the selection moves
// the caret there.
func (ed *textEdit) menuAt(p Point, keys bool) {
	e := ed.e
	e.setFocus(ed.id, false)
	if keys {
		return
	}
	// Where the input shows p, posed, in the box the layout gave it.
	p = e.unpose(ed.id, p)
	r := e.absRect(ed.id)
	l, t, _, _ := e.style(ed.id).edges()
	ed.relayout()
	x, y := p.X-r.X-l+ed.scrollX, p.Y-r.Y-t+ed.scrollY
	if !ed.multi {
		y = 1
	}
	i := ed.indexAt(x, y)
	if a, b := ed.sel(); i < a || i > b || a == b {
		ed.setComposing("")
		ed.caret, ed.anchor = i, i
		ed.moved()
	}
}
