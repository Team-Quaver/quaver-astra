package richtext

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/ui"
)

// The editor is the client of the system's input methods
// (ui.TextInputClient): they read the whole text, select in it, compose
// and replace anywhere, and place their candidate windows by the boxes of
// its ranges, in UTF-16 units of the text with the composition, which is
// a virtual insertion at the caret until it is committed. An input
// method's edit, from the selection its first marked text replaces to its
// commit, is one step of undo.

var (
	_ ui.TextInputClient          = (*editor)(nil)
	_ ui.TextInputSelectionSetter = (*editor)(nil)
)

// setCompose sets what is composed, and where its caret is in it.
func (ed *editor) setCompose(s string, caret int) {
	ed.compose, ed.composeCaret = s, caret
	ed.composeShown = s
	if strings.Contains(s, "\n") {
		// The caret's line shows it whole.
		ed.composeShown = strings.ReplaceAll(s, "\n", " ")
	}
}

// dropCompose forgets what is composed, leaving the text as it is.
func (ed *editor) dropCompose() {
	ed.setCompose("", 0)
	ed.composeSelected = ui.TextInputRange{}
}

// takeVirtualRange resolves range r of the virtual document (the text with
// the composition at the caret) to rune range [a, z) of the underlying text
// and any prefix/suffix of the composition outside r. When r overlaps or
// covers the composition, the composition is dropped without committing it
// first so OnChange and undo never see uncommitted marked text. When r is
// disjoint, the composition is committed into the open IME undo step and
// [a, z) is adjusted by what was actually inserted.
func (ed *editor) takeVirtualRange(r ui.TextInputRange) (a, z int, keepBefore, keepAfter string) {
	va, vz := ed.virtualRune(r.Start), ed.virtualRune(r.End)
	if va > vz {
		va, vz = vz, va
	}
	if ed.compose == "" {
		return va, vz, "", ""
	}
	comp, c, m := ed.compose, ed.caret, ed.composeRunes()
	switch {
	case vz <= c:
		ed.dropCompose()
		ed.imeReplace(c, c, comp)
		n := ed.text.Len()
		return min(va, n), min(vz, n), "", ""
	case va >= c+m:
		before := ed.text.Len()
		ed.dropCompose()
		ed.imeReplace(c, c, comp)
		added := ed.text.Len() - before
		n := ed.text.Len()
		return max(0, min(va-m+added, n)), max(0, min(vz-m+added, n)), "", ""
	default:
		ed.dropCompose()
		if va > c {
			keepBefore = comp[:runeOffset(comp, va-c)]
		}
		if vz < c+m {
			keepAfter = comp[runeOffset(comp, vz-c):]
		}
		return min(va, c), max(c, vz-m), keepBefore, keepAfter
	}
}

// imeReplace replaces the runes from a to z with s as part of the input
// method's edit: its first change makes a step of undo, which the others
// join.
func (ed *editor) imeReplace(a, z int, s string) {
	d := ed.doc
	d.join = ed.imeEdit && ed.imeStep
	ed.replace(a, z, s, false)
	d.join = false
	if ed.imeEdit {
		ed.imeStep = true
	}
}

// units returns the UTF-16 offset of rune i of the text.
func (ed *editor) units(i int) int {
	t := ed.text.text
	return rope.Prefix(t, rope.ByteOfRune(t, max(0, min(i, ed.text.Len())))).Units
}

// runeOfUnits returns the rune holding UTF-16 unit u of the text, or
// after it.
func (ed *editor) runeOfUnits(u int) int {
	return min(rope.RuneOfUnit(ed.text.text, max(0, u)), ed.text.Len())
}

// composeRunes returns how many runes are composed.
func (ed *editor) composeRunes() int { return utf8.RuneCountInString(ed.compose) }

// virtualRune returns the rune of the text with the composition at UTF-16
// unit u of it.
func (ed *editor) virtualRune(u int) int {
	start, n := ed.units(ed.caret), ui.UTF16Len(ed.compose)
	if u <= start || ed.compose == "" {
		return ed.runeOfUnits(u)
	}
	if u <= start+n {
		return ed.caret + utf8.RuneCountInString(ed.compose[:ui.UTF16ByteOffset(ed.compose, u-start)])
	}
	return ed.runeOfUnits(u-n) + ed.composeRunes()
}

// virtualUnits returns the UTF-16 offset of rune i of the text with the
// composition.
func (ed *editor) virtualUnits(i int) int {
	n := ed.composeRunes()
	if i <= ed.caret || n == 0 {
		return ed.units(i)
	}
	if i <= ed.caret+n {
		return ed.units(ed.caret) + ui.UTF16Len(ed.compose[:runeOffset(ed.compose, i-ed.caret)])
	}
	return ed.units(i-n) + ui.UTF16Len(ed.compose)
}

// virtualCaret returns the rune of the text at rune i of the text with
// the composition, and how far into the composition i is.
func (ed *editor) virtualCaret(i int) (int, int) {
	n := ed.composeRunes()
	switch {
	case i <= ed.caret || n == 0:
		return i, 0
	case i <= ed.caret+n:
		return ed.caret, i - ed.caret
	default:
		return i - n, 0
	}
}

func (ed *editor) TextForRange(r ui.TextInputRange) (string, ui.TextInputRange) {
	ed.sync()
	if r.Start > r.End {
		r.Start, r.End = r.End, r.Start
	}
	a, z := ed.virtualRune(r.Start), ed.virtualRune(r.End)
	got := ui.TextInputRange{Start: ed.virtualUnits(a), End: ed.virtualUnits(z)}
	n := ed.composeRunes()
	if n == 0 {
		return ed.text.Slice(a, z).String(), got
	}
	var out strings.Builder
	if a < ed.caret {
		out.WriteString(ed.text.Slice(a, min(z, ed.caret)).String())
	}
	if a < ed.caret+n && z > ed.caret {
		s := ed.compose
		out.WriteString(s[runeOffset(s, max(0, a-ed.caret)):runeOffset(s, min(n, z-ed.caret))])
	}
	if z > ed.caret+n {
		out.WriteString(ed.text.Slice(max(a-n, ed.caret), z-n).String())
	}
	return out.String(), got
}

func (ed *editor) Selection() ui.TextInputSelection {
	ed.sync()
	if ed.compose != "" {
		start := ed.units(ed.caret)
		return ui.TextInputSelection{Range: ui.TextInputRange{Start: start + ed.composeSelected.Start, End: start + ed.composeSelected.End}}
	}
	a, z := ed.selection()
	return ui.TextInputSelection{Range: ui.TextInputRange{Start: ed.units(a), End: ed.units(z)}, Reversed: ed.caret == a && a != z}
}

func (ed *editor) MarkedRange() (ui.TextInputRange, bool) {
	if ed.compose == "" {
		return ui.TextInputRange{}, false
	}
	ed.sync()
	start := ed.units(ed.caret)
	return ui.TextInputRange{Start: start, End: start + ui.UTF16Len(ed.compose)}, true
}

// ReplaceText types s: in place of the composition, which it commits, of
// the selection, or of range r of the text with the composition, as an
// input method replaces what it read, or an accent the letter before it.
func (ed *editor) ReplaceText(r *ui.TextInputRange, s string) {
	if ed.opts.ReadOnly {
		return
	}
	ed.sync()
	s = normalizeNewlines(s)
	switch {
	case r == nil && (ed.compose != "" || ed.imeEdit):
		ed.setCompose("", 0)
		ed.imeReplace(ed.caret, ed.caret, s)
	case r == nil && s == "\n":
		ed.enter()
	case r == nil:
		ed.insert(s)
		ed.typed(s)
	default:
		if ed.compose != "" && !ed.imeEdit {
			ed.imeEdit, ed.imeStep = true, false
		}
		a, z, keepBefore, keepAfter := ed.takeVirtualRange(*r)
		repl := keepBefore + s + keepAfter
		if a == z && repl == "" {
			ed.setSel(a, a, text.Downstream)
		} else {
			ed.imeReplace(a, z, repl)
			if keepAfter != "" {
				at := min(a+utf8.RuneCountInString(keepBefore)+utf8.RuneCountInString(s), ed.caret)
				ed.setSel(at, at, text.Downstream)
			}
		}
	}
	ed.dropCompose()
	ed.imeEdit, ed.imeStep = false, false
	ed.reveal = true
	ed.restartBlink()
	ed.refresh()
}

// ReadOnly keeps input methods out of a read-only editor
// (ui.TextInputOptions), which still copies and selects.
func (ed *editor) ReadOnly() bool { return ed.opts.ReadOnly }

// NoInputMethod lets input methods compose in the editor.
func (ed *editor) NoInputMethod() bool { return false }

// SetMarkedText shows s as what is composed, in place of the composition,
// or of the selection, or of range r of the text with the composition,
// its selection selected in it.
func (ed *editor) SetMarkedText(r *ui.TextInputRange, s string, selected ui.TextInputRange) {
	if ed.opts.ReadOnly {
		return
	}
	ed.sync()
	s = normalizeNewlines(s)
	if s == "" && r == nil && ed.compose == "" && !ed.imeEdit {
		return
	}
	if ed.compose == "" || r != nil {
		if !ed.imeEdit {
			ed.imeEdit, ed.imeStep = true, false
		}
		if r == nil {
			if a, z := ed.selection(); a != z {
				ed.imeReplace(a, z, "")
			}
		} else {
			a, z, keepBefore, keepAfter := ed.takeVirtualRange(*r)
			keep := keepBefore + keepAfter
			if a != z || keep != "" {
				ed.imeReplace(a, z, keep)
				if keepAfter != "" {
					at := min(a+utf8.RuneCountInString(keepBefore), ed.caret)
					ed.setSel(at, at, text.Downstream)
				}
			} else {
				ed.setSel(a, a, text.Downstream)
			}
		}
	}
	if selected.Start > selected.End {
		selected.Start, selected.End = selected.End, selected.Start
	}
	n := ui.UTF16Len(s)
	selected.Start = ui.UTF16Len(s[:ui.UTF16ByteOffset(s, max(0, min(selected.Start, n)))])
	selected.End = ui.UTF16Len(s[:ui.UTF16ByteOffset(s, max(0, min(selected.End, n)))])
	ed.setCompose(s, utf8.RuneCountInString(s[:ui.UTF16ByteOffset(s, selected.End)]))
	ed.composeSelected = selected
	if s == "" && r != nil && !ed.imeStep {
		ed.imeEdit = false
	}
	ed.reveal = true
	ed.restartBlink()
	ed.refresh()
}

// UnmarkText leaves what is composed in the text, as it is.
func (ed *editor) UnmarkText() {
	ed.sync()
	edit := ed.imeEdit
	made := ed.compose != "" || ed.imeStep
	ed.commitCompose()
	// GTK and IMM32 can end the composition before committing their
	// replacement, which shares its step of undo.
	ed.imeEdit, ed.imeStep = edit, edit && made
	ed.refresh()
}

// SetTextSelection selects range r of the text, as an on-screen
// keyboard's cursor does. The selection it has already keeps what is
// composed, as Android's setSelection keeps the composing span.
func (ed *editor) SetTextSelection(r ui.TextInputRange) {
	ed.sync()
	if ed.compose != "" && (ui.TextInputRange{Start: min(r.Start, r.End), End: max(r.Start, r.End)}) == ed.Selection().Range {
		return
	}
	ed.commitCompose()
	ed.hasDesired = false
	ed.doc.coalesce = false
	ed.setSel(ed.runeOfUnits(r.Start), ed.runeOfUnits(r.End), text.Downstream)
}

// BoundsForRange returns the box of range r of the text with the
// composition, from the top left of the box the layout gave the editor:
// the caret's at its start, as wide as the range on that line. The text
// client poses that box itself, so a parent's pose is not in it. It
// reports false when the range's paragraph is not laid out in view.
func (ed *editor) BoundsForRange(r ui.TextInputRange) (ui.Rect, ui.TextInputRange, bool) {
	ed.sync()
	start, end := ed.virtualRune(min(r.Start, r.End)), ed.virtualRune(max(r.Start, r.End))
	aff := text.Downstream
	if end == start && start == ed.caret && ed.compose == "" {
		aff = ed.affinity
	}
	base, extra := ed.virtualCaret(start)
	b, ok := ed.caretBox(base, extra, aff)
	if !ok {
		return ui.Rect{}, ui.TextInputRange{}, false
	}
	u := ed.virtualUnits(start)
	got := ui.TextInputRange{Start: u, End: u}
	if end > start {
		eb, ee := ed.virtualCaret(end)
		if e, ok := ed.caretBox(eb, ee, text.Upstream); ok && e.Y == b.Y && e.X >= b.X {
			b.W = max(1, e.X-b.X)
			got.End = ed.virtualUnits(end)
		}
	}
	eb := ed.el.LayoutBounds()
	b.X, b.Y = b.X-eb.X, b.Y-eb.Y
	return b, got, b.Y+b.H > 0 && b.Y < eb.H
}

// caretBox returns the caret's box at rune i of the text, extra runes
// into the composition, in the window, if its paragraph is laid out in
// view.
func (ed *editor) caretBox(i, extra int, aff text.Affinity) (ui.Rect, bool) {
	p := ed.text.paraAt(i)
	pv := ed.rows[seqAt(ed.text.seq(), p).id]
	if pv == nil || !pv.el.Valid() || pv.t == nil && !pv.block {
		return ui.Rect{}, false
	}
	b := pv.el.LayoutBounds()
	ps := ed.text.paraStart(p)
	if pv.block {
		x := b.X
		if i > ps {
			x += b.W
		}
		return ui.Rect{X: x, Y: b.Y, W: 1, H: b.H}, true
	}
	d := ed.display(p, i-ps) + extra
	x, y, h := pv.t.caretAt(text.CaretPosition{Index: d, Affinity: aff})
	if h <= 0 {
		_, _, h = ed.ts.Metrics(ed.look.paraStyle(pv.key.style))
	}
	return ui.Rect{X: b.X + pv.left + x, Y: b.Y + pv.above + y, W: 1, H: h}, true
}

// IndexForPoint returns the UTF-16 offset of the text with the
// composition at p, from the top left of the editor.
func (ed *editor) IndexForPoint(p ui.Point) (int, bool) {
	ed.sync()
	eb := ed.el.LayoutBounds()
	i, d, _, ok := ed.hitShown(ui.Point{X: eb.X + p.X, Y: eb.Y + p.Y})
	if !ok {
		return 0, false
	}
	// The caret's paragraph shows the composition: the runes it shows
	// are those of the text with it, as are the runes before it; those
	// of the paragraphs after it are past it.
	v := ed.text.paraStart(i) + d
	if cp := ed.caretPara(); ed.compose != "" && i > cp {
		v += ed.composeRunes()
	}
	return ed.virtualUnits(v), true
}
