package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// typeSheet is a table choosing cells (CellSelect) whose cells A and B
// are EditableTexts, typing into them (TypeToEdit) unless plain.
type typeSheet struct {
	tt     *Tester
	tb     *TableElement[int, int]
	text   [3][2]*Signal[string]
	opened []int
}

func newTypeSheet(plain bool) *typeSheet {
	s := &typeSheet{}
	for r := range 3 {
		for c := range 2 {
			s.text[r][c] = NewSignal(string(rune('a'+r)) + string(rune('1'+c)) + ".txt")
		}
	}
	rows, cells := NewSet[int](), NewSignal(ColumnRange{})
	cols := []TableColumn{{Title: "#", RowHeader: true, Width: 40, Fixed: true}, {Title: "A", Width: 150}, {Title: "B", Width: 150}}
	s.tt = NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			s.tb = Table(ints(3), self, cols, func(row, col int) {
				if col == 0 {
					Textf("%d", row)
					return
				}
				EditableText(s.text[row][col-1])
			}).SelectMany(rows).CellSelect(cells).RowLabel(func(i int) string { return s.text[i][0].Peek() }).
				OnActivate(func(i int) {
					s.opened = append(s.opened, i)
					s.tb.EditChosen()
				})
			if !plain {
				s.tb.TypeToEdit()
			}
		})
	}, 400, 300)
	return s
}

// Text typed while a table typing into its cells has the focus edits the
// cursor's cell, replacing its text, as a spreadsheet; F2 edits the
// cursor's cell keeping its text; an input method composes in the cell;
// a double click edits the cell from the app (EditChosen).
func TestTableTypeToEdit(t *testing.T) {
	s := newTypeSheet(false)
	tt := s.tt
	if err := tt.Click("b2.txt"); err != nil {
		t.Fatal(err)
	}
	if tt.e.focused != s.tb.Rows.id {
		t.Fatal("the click did not focus the table")
	}
	if active, _ := tt.TextInputActive(); !active {
		t.Fatal("the table takes no text, for input methods")
	}
	// A key, then the text it types.
	tt.Key(Shift, KeyH)
	tt.Type("H")
	if editOfFocus(tt) == nil {
		t.Fatal("typing did not edit the cursor's cell")
	}
	tt.Type("i")
	tt.Key(0, KeyEnter)
	if got := s.text[1][1].Peek(); got != "Hi" || s.text[1][0].Peek() != "b1.txt" || tt.e.focused != s.tb.Rows.id {
		t.Fatalf("typed into B2: %q, A2 %q, the table has the focus back %v", got, s.text[1][0].Peek(), tt.e.focused == s.tb.Rows.id)
	}
	// Left moves to A; F2 edits it keeping its text, the name selected.
	tt.Key(0, KeyLeft)
	tt.Key(0, KeyF2)
	ed := editOfFocus(tt)
	if ed == nil || ed.text != "b1.txt" || ed.anchor != 0 || ed.caret != 2 {
		t.Fatalf("F2 on A2: editing %v", ed != nil)
	}
	tt.Key(0, KeyEscape)
	// An input method composes in the cell, from the first key.
	tt.Compose("に", 1)
	ed = editOfFocus(tt)
	if ed == nil || s.text[1][0].Peek() != "b1.txt" {
		t.Fatalf("composing edits A2: %v", ed != nil)
	}
	tt.Compose("にほ", 2)
	tt.Type("日本")
	tt.Key(0, KeyEnter)
	if got := s.text[1][0].Peek(); got != "日本" {
		t.Fatalf("composed into A2: %q", got)
	}
	// Space types too, rather than choosing or activating.
	tt.Key(0, KeyDown)
	tt.Key(0, KeySpace)
	tt.Type(" ")
	tt.Type("x")
	tt.Key(0, KeyEnter)
	if got := s.text[2][0].Peek(); got != " x" || len(s.opened) != 0 {
		t.Fatalf("Space in A3: %q, opened %v", got, s.opened)
	}
	// A double click edits the cell from the app's OnActivate.
	p := tt.e.windowRect(tt.e.shownBox(tt.find("a2.txt"))).Center()
	tt.ClickCount(p, 1)
	tt.ClickCount(p, 2)
	ed = editOfFocus(tt)
	if len(s.opened) != 1 || ed == nil || ed.text != "a2.txt" {
		t.Fatalf("double click on B1: opened %v, editing %v", s.opened, ed != nil)
	}
	tt.Key(0, KeyEscape)
}

// Without TypeToEdit, letters choose a row by its first letters, and
// the keys edit the cursor's cell, not the row's first.
func TestTableTypeSelectsWithoutTypeToEdit(t *testing.T) {
	s := newTypeSheet(true)
	tt := s.tt
	tt.Click("a2.txt")
	if active, _ := tt.TextInputActive(); active {
		t.Fatal("a table not typing into its cells takes text")
	}
	tt.Key(0, KeyC)
	tt.Type("c")
	if editOfFocus(tt) != nil || s.tb.Rows.ch.sel.Peek() != 2 {
		t.Fatalf("type select: editing %v, chosen %v", editOfFocus(tt) != nil, s.tb.Rows.ch.sel.Peek())
	}
	tt.Key(0, KeyF2)
	if ed := editOfFocus(tt); ed == nil || ed.text != "c2.txt" {
		t.Fatal("F2 did not edit the cursor's cell, B3")
	}
}
