package ui

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/internal/text"
)

// A TextInput's and a TextArea's editor is the TextInputClient the
// system's input methods read and edit, as macOS's NSTextInputClient and
// Windows' Text Services Framework do: the whole text, not only the
// caret's paragraph. Their document is the text with what is being
// composed in place at the caret, which the value takes only once it is
// committed. Ranges count UTF-16 units of that document.

// client returns the editor as the platform's client, made once.
func (ed *textEdit) client() *clientEditor {
	if ed.cl == nil {
		ed.cl = &clientEditor{e: ed.e, id: ed.id, gen: ed.e.n(ed.id).gen, c: ed}
	}
	return ed.cl
}

// unitsOf returns the UTF-16 units of the text before rune i.
func (ed *textEdit) unitsOf(i int) int { return rope.Prefix(ed.doc.Root(), ed.byteOf(i)).Units }

// virtualRune returns the rune of the document at UTF-16 unit u.
func (ed *textEdit) virtualRune(u int) int {
	root := ed.doc.Root()
	if ed.composing == "" {
		return rope.RuneOfUnit(root, max(u, 0))
	}
	at := ed.unitsOf(ed.caret)
	units := UTF16Len(ed.composing)
	switch {
	case u <= at:
		return rope.RuneOfUnit(root, max(u, 0))
	case u <= at+units:
		return ed.caret + utf8.RuneCountInString(ed.composing[:UTF16ByteOffset(ed.composing, u-at)])
	}
	return rope.RuneOfUnit(root, u-units) + utf8.RuneCountInString(ed.composing)
}

// virtualUnits returns the UTF-16 units of the document before its rune
// v.
func (ed *textEdit) virtualUnits(v int) int {
	n := utf8.RuneCountInString(ed.composing)
	if v <= ed.caret || n == 0 {
		return ed.unitsOf(v)
	}
	if v <= ed.caret+n {
		return ed.unitsOf(ed.caret) + UTF16Len(ed.composing[:runeOffset(ed.composing, v-ed.caret)])
	}
	return ed.unitsOf(v-n) + UTF16Len(ed.composing)
}

// virtualLen returns how many runes the document has.
func (ed *textEdit) virtualLen() int { return ed.n() + utf8.RuneCountInString(ed.composing) }

// commitComposition makes what is composed part of the text, at the
// caret, in the composition's step of the history.
func (ed *textEdit) commitComposition() {
	if ed.composing == "" {
		return
	}
	s := ed.composing
	ed.setComposing("")
	ed.composeAt, ed.composeSel = 0, TextInputRange{}
	ed.edit(ed.caret, ed.caret, s, editComposing)
}

func (ed *textEdit) TextForRange(r TextInputRange) (string, TextInputRange) {
	r = platform.NormalizeTextRange(r)
	a, z := ed.virtualRune(r.Start), ed.virtualRune(r.End)
	z = min(z, ed.virtualLen())
	a = min(a, z)
	actual := TextInputRange{Start: ed.virtualUnits(a), End: ed.virtualUnits(z)}
	n := utf8.RuneCountInString(ed.composing)
	if n == 0 {
		return validText(ed.slice(a, z)), actual
	}
	var out strings.Builder
	if a < ed.caret {
		out.WriteString(ed.slice(a, min(z, ed.caret)))
	}
	if a < ed.caret+n && z > ed.caret {
		out.WriteString(ed.composing[runeOffset(ed.composing, max(0, a-ed.caret)):runeOffset(ed.composing, min(n, z-ed.caret))])
	}
	if z > ed.caret+n {
		out.WriteString(ed.slice(max(a-n, ed.caret), z-n))
	}
	return validText(out.String()), actual
}

// validText returns s as valid UTF-8, as the system's text services take
// it.
func validText(s string) string {
	if !utf8.ValidString(s) {
		return string([]rune(s))
	}
	return s
}

func (ed *textEdit) Selection() TextInputSelection {
	if ed.composing != "" {
		at := ed.unitsOf(ed.caret)
		return TextInputSelection{Range: TextInputRange{Start: at + ed.composeSel.Start, End: at + ed.composeSel.End}}
	}
	a, b := ed.sel()
	return TextInputSelection{Range: TextInputRange{Start: ed.unitsOf(a), End: ed.unitsOf(b)}, Reversed: ed.caret == a && a != b}
}

func (ed *textEdit) MarkedRange() (TextInputRange, bool) {
	if ed.composing == "" {
		return TextInputRange{}, false
	}
	at := ed.unitsOf(ed.caret)
	return TextInputRange{Start: at, End: at + UTF16Len(ed.composing)}, true
}

func (ed *textEdit) ReplaceText(r *TextInputRange, s string) {
	if ed.readOnly {
		return
	}
	s = ed.clean(s)
	switch {
	case r == nil && ed.composing != "":
		// What was composed, committed as s.
		ed.setComposing("")
		ed.composeAt, ed.composeSel = 0, TextInputRange{}
		ed.edit(ed.caret, ed.caret, s, editComposing)
	case r == nil && ed.tx:
		// The input method ended the composition before its commit
		// delivered the text, as GTK's fcitx module does: the
		// composition's step of the history takes it.
		ed.editSelection(s, editComposing)
	case r == nil:
		a, b := ed.sel()
		k := editOther
		if a == b && utf8.RuneCountInString(s) == 1 {
			k = editTyping
		}
		ed.editSelection(s, k)
	default:
		wanted := platform.NormalizeTextRange(*r)
		tx := ed.tx
		ed.commitComposition()
		a, z := ed.virtualRune(wanted.Start), ed.virtualRune(wanted.End)
		k := editOther
		if tx {
			k = editComposing
		}
		if a == z && s == "" {
			ed.changed()
		} else {
			ed.edit(a, z, s, k)
		}
	}
	ed.tx = false
	ed.goal = false
}

func (ed *textEdit) SetMarkedText(r *TextInputRange, s string, selected TextInputRange) {
	if ed.readOnly {
		return
	}
	s = ed.clean(s)
	if s == "" && r == nil && ed.composing == "" {
		// A composition already gone, as GTK clears it after a commit
		// delivered the text: nothing to mark, and no step to start.
		return
	}
	if ed.composing == "" || r != nil {
		a, z := ed.sel()
		if r != nil {
			wanted := platform.NormalizeTextRange(*r)
			ed.commitComposition()
			a, z = ed.virtualRune(wanted.Start), ed.virtualRune(wanted.End)
		}
		if !ed.tx {
			// The composition is one step of the history, from the text
			// before it to the text it commits, which its first change
			// makes: given up, it leaves none.
			ed.tx, ed.txStep = true, false
		}
		if a != z && r == nil {
			ed.editSelection("", editComposing)
		} else if a != z {
			ed.edit(a, z, "", editComposing)
		} else {
			ed.caret, ed.anchor = a, a
		}
	}
	selected = platform.NormalizeTextRange(selected)
	n := UTF16Len(s)
	selected.Start, selected.End = min(selected.Start, n), min(selected.End, n)
	selected.Start = UTF16Len(s[:UTF16ByteOffset(s, selected.Start)])
	selected.End = UTF16Len(s[:UTF16ByteOffset(s, selected.End)])
	ed.setComposing(s)
	ed.composeSel = selected
	ed.composeAt = utf8.RuneCountInString(s[:UTF16ByteOffset(s, selected.End)])
	ed.goal = false
	ed.changed()
}

func (ed *textEdit) UnmarkText() {
	// The text stays, no longer composed; an input method that ends the
	// composition before committing its replacement (GTK, IMM32) keeps
	// the step of the history open for it.
	tx := ed.tx
	ed.commitComposition()
	ed.tx = tx
	ed.changed()
}

// SetTextSelection moves the selection, as an on-screen keyboard's cursor
// does. The selection it has already keeps what is composed, as Android's
// setSelection keeps the composing span: a keyboard that sets it between
// the results of voice input replaces them rather than following them.
func (ed *textEdit) SetTextSelection(r TextInputRange) {
	if ed.composing != "" && platform.NormalizeTextRange(r) == ed.Selection().Range {
		return
	}
	ed.commitComposition()
	ed.tx = false
	r = platform.NormalizeTextRange(r)
	root := ed.doc.Root()
	ed.anchor, ed.caret = rope.RuneOfUnit(root, r.Start), rope.RuneOfUnit(root, r.End)
	ed.goal = false
	ed.moved()
}

// docRune returns the rune of the text at rune v of the document, and the
// paragraph holding it.
func (ed *textEdit) docRune(v int) int {
	n := utf8.RuneCountInString(ed.composing)
	switch {
	case v <= ed.caret || n == 0:
		return v
	case v <= ed.caret+n:
		return ed.caret
	}
	return v - n
}

// local returns paragraph k's layout and where rune v of the document is
// in it.
func (ed *textEdit) local(v int) (int, *text.Layout, int) {
	k := ed.paraOf(ed.docRune(v))
	l := ed.layoutOf(k)
	local := v - ed.start(k)
	if ed.composing != "" && k > ed.paraOf(ed.caret) {
		local -= utf8.RuneCountInString(ed.composing)
	}
	return k, l, max(0, min(local, len(l.Runes)))
}

func (ed *textEdit) BoundsForRange(r TextInputRange) (Rect, TextInputRange, bool) {
	r = platform.NormalizeTextRange(r)
	ed.relayout()
	v := min(ed.virtualRune(r.Start), ed.virtualLen())
	el, et, _, _ := ed.e.style(ed.id).edges()
	if ed.code != nil {
		// The box the rune shows in, or its left for none.
		b := ed.code.box(v)
		b.X, b.Y = b.X+el, b.Y+et
		actual := TextInputRange{Start: ed.virtualUnits(v), End: ed.virtualUnits(v)}
		if r.End > r.Start && v < ed.virtualLen() {
			actual.End = ed.virtualUnits(v + 1)
		} else {
			b.W = 1
		}
		return b, actual, true
	}
	k, l, local := ed.local(v)
	ox, oy := el-ed.scrollX, et+ed.paraTop(k)-ed.scrollY
	x, y, h := l.Caret(local)
	if h == 0 {
		h = ed.paras[k].h
	}
	b := Rect{ox + x, oy + y, 1, h}
	actual := TextInputRange{Start: ed.virtualUnits(v), End: ed.virtualUnits(v)}
	if r.End > r.Start && local < len(l.Runes) {
		var bd text.Boundaries
		bd.Reset(l.Runes)
		// A range within a rune, as half of a surrogate pair, takes it.
		end := min(bd.NextGrapheme(local), local+max(1, ed.virtualRune(r.End)-v))
		if rects := l.SelectionVisual(local, end, false); len(rects) > 0 {
			q := rects[0]
			b = Rect{ox + q.X, oy + q.Y, q.W, q.H}
			actual.End = ed.virtualUnits(v + end - local)
		}
	}
	box := ed.e.absRect(ed.id)
	visible := b.Y+b.H > 0 && b.Y < box.H && b.X+b.W > 0 && b.X < box.W
	return b, actual, visible
}

func (ed *textEdit) IndexForPoint(p Point) (int, bool) {
	ed.relayout()
	el, et, _, _ := ed.e.style(ed.id).edges()
	x, y := p.X-el+ed.scrollX, p.Y-et+ed.scrollY
	if ed.code != nil {
		return ed.virtualUnits(min(ed.code.index(x), ed.virtualLen())), true
	}
	if !ed.multi {
		y = 1
	}
	k := ed.paraAt(y)
	l := ed.layoutOf(k)
	v := ed.start(k) + l.IndexAt(x, y-ed.paraTop(k))
	if ed.composing != "" && k > ed.paraOf(ed.caret) {
		v += utf8.RuneCountInString(ed.composing)
	}
	return ed.virtualUnits(v), true
}

// describe tells assistive technology the text, the selection, what the
// input shows while empty, and where the lines in view are.
func (ed *textEdit) describe(an *platform.AccessNode) {
	if ed.buf != nil {
		an.Value = ed.doc.String()
	}
	a, b := ed.sel()
	an.SelStart, an.SelEnd = a, b
	an.Placeholder = ed.placeholder
	an.AutoComplete = ed.complete
	if ed.search {
		an.States |= platform.AccessSearch
	}
	if ed.password {
		// Assistive technology reads none of a password.
		an.States |= platform.AccessPassword
		an.Value, an.SelStart, an.SelEnd = "", 0, 0
	}
	if ed.multi {
		an.States |= platform.AccessMultiline
	}
	if ed.readOnly {
		an.States |= platform.AccessReadOnly
	}
	if !ed.multi || ed.viewH <= 0 {
		return
	}
	box := ed.e.absRect(ed.id)
	_, t, _, _ := ed.e.style(ed.id).edges()
	for k := ed.top; k < len(ed.paras); k++ {
		py := ed.paraTop(k)
		if py > ed.scrollY+ed.viewH {
			break
		}
		an.LineBoxes = append(an.LineBoxes, platform.AccessLineBox{Line: k,
			Bounds: rectF(Rect{box.X, box.Y + t + py - ed.scrollY, box.W, ed.paras[k].h})})
	}
}

// setComposing sets what the input method composes, telling those
// reading Composing as composing starts or ends.
func (ed *textEdit) setComposing(s string) {
	was := ed.composing != ""
	ed.composing = s
	if was != (s != "") {
		ed.e.changed(ed.composeSig)
	}
}
