package ui

import (
	"github.com/egoist/mygo/internal/platform"
)

// TypeToEdit has text typed while the table has the focus edit the
// EditableText of the chosen row, and in a table choosing cells
// (CellSelect) that of the cursor's cell, as a spreadsheet does: the
// first character typed replaces the cell's text, and editing goes on in
// the cell. An input method composes there too, as Chinese and Japanese
// are typed. Letters then no longer choose a row by its first letters
// (RowLabel). F2, and Enter on macOS, edit the cell keeping its text, as
// without it; EditChosen does from the app's own gestures:
//
//	ui.Table(rows, Row.Key, cols, cell).SelectMany(app.rows).CellSelect(app.cells).
//		TypeToEdit().OnActivate(func(Row) { grid.EditChosen() })
func (tb *TableElement[T, K]) TypeToEdit() *TableElement[T, K] {
	l := tb.Rows
	l.ch.noTypeAhead = true
	l.c.e.x(l.id).widget = &typeEditor[T, K]{tb: tb}
	return tb
}

// EditChosen starts editing the EditableText of the chosen row, in a table
// choosing cells (CellSelect) that of the cursor's cell, as F2 does, and
// reports whether there is one: for the app's own gestures, as a double
// click (OnActivate).
func (tb *TableElement[T, K]) EditChosen() bool { return tb.Rows.EditChosen() }

// cellEditor returns the EditableText of the row's cell at the cursor's
// column, nil for none.
func (tb *TableElement[T, K]) cellEditor(row nodeID, eds []*rowEditor) *rowEditor {
	t := tb.t
	s := t.strips[row]
	j := tb.colIndex(tb.cells.Peek().Cursor)
	if s == nil || j < 0 || j >= len(s.cells) || s.cells[j] == 0 {
		return nil
	}
	cell := s.cells[j]
	for _, ed := range eds {
		if ed.text == cell || t.e.inside(ed.text, cell) {
			return ed
		}
	}
	return nil
}

// typeEditor is a table typing into its cells (TypeToEdit): the editor of
// the window while the table has the focus, for the text typed and what
// input methods compose to start editing the cursor's cell, and still the
// host of the EditableTexts of its rows.
type typeEditor[T any, K comparable] struct {
	tb *TableElement[T, K]
}

func (t *typeEditor[T, K]) addEditor(row nodeID, ed *rowEditor) func() {
	return t.tb.Rows.addEditor(row, ed)
}

func (t *typeEditor[T, K]) editDone() { t.tb.Rows.editDone() }

// start edits the cursor's cell, with all its text selected for what is
// typed to replace it, and returns its input; nil where there is none.
func (t *typeEditor[T, K]) start() *textEdit {
	l := t.tb.Rows
	e := l.c.e
	if e.disabledIn(l.id, 0) {
		return nil
	}
	ed := l.chosenEditor()
	if ed == nil || !ed.start() {
		return nil
	}
	// The input shows, and takes the focus, now.
	Flush()
	in, _ := e.editor().(*textEdit)
	if in == nil || e.focused == l.id {
		return nil
	}
	in.anchor, in.caret = 0, in.n()
	return in
}

func (t *typeEditor[T, K]) insert(s string, _ bool, _, _ int) {
	if s == "" {
		return
	}
	if in := t.start(); in != nil {
		in.insert(s, false, 0, 0)
	}
}

func (t *typeEditor[T, K]) compose(s string, caret int, _ bool, _, _ int) {
	if s == "" {
		return
	}
	if in := t.start(); in != nil {
		in.compose(s, caret, false, 0, 0)
	}
}

// inputState puts input methods at the cursor's cell, with no text: what
// they compose starts editing it.
func (t *typeEditor[T, K]) inputState() platform.TextInputState {
	l := t.tb.Rows
	e := l.c.e
	box := e.shownBox(l.id)
	if i, ok := l.ch.cursor(); ok {
		if r := l.v.rows[l.ch.key(i)]; r != nil {
			box = e.shownBox(r.node)
			if s := t.tb.t.strips[r.node]; s != nil && t.tb.cells != nil {
				if j := t.tb.colIndex(t.tb.cells.Peek().Cursor); j >= 0 && j < len(s.cells) && s.cells[j] != 0 {
					box = e.shownBox(s.cells[j])
				}
			}
		}
	}
	return platform.TextInputState{Active: true, Caret: rectF(Rect{X: box.X, Y: box.Y, W: 1, H: box.H})}
}

func (t *typeEditor[T, K]) blur() {}

// The table moves its rows and cells with the keys, and takes text.
func (t *typeEditor[T, K]) ownsKeys() bool  { return false }
func (t *typeEditor[T, K]) takesText() bool { return true }
