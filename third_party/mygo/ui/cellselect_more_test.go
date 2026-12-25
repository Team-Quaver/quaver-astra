package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// A click chooses the column it pressed, though the pointer moves on
// before the frame that applies it.
func TestCellSelectClickColumnIsWherePressed(t *testing.T) {
	s := cellTable(8, 3, 0, nil)
	tt := s.tt
	p, p2 := textBox(tt, "r1c1").Center(), textBox(tt, "r1c3").Center()
	tt.pev(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(p.X), Y: float64(p.Y)})
	tt.pev(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(p.X), Y: float64(p.Y), Clicks: 1})
	tt.pev(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(p.X), Y: float64(p.Y)})
	tt.pev(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(p2.X), Y: float64(p.Y)})
	tt.Frame()
	s.want(t, "click r1c1, the pointer on r1c3 by the frame", []int{1}, ColumnRange{Cursor: "A", Anchor: "A"}, []string{"A"})
}

// The cells of the block show as chosen rows do, in the accent under
// their text, which takes the accent's text color; a cell holding the
// focus, as an editor in it, shows as it is, without the cursor's border,
// and still tells assistive technology it is chosen.
func TestCellSelectBlockLooksChosen(t *testing.T) {
	rows, cells := NewSet[int](), NewSignal(ColumnRange{})
	value := NewSignal("edit")
	cols := []TableColumn{{Title: "#", RowHeader: true, Width: 40, Fixed: true}, {Title: "A"}, {Title: "B"}}
	var tb *TableElement[int, int]
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			tb = Table(ints(4), self, cols, func(row, col int) {
				if row == 1 && col == 1 {
					TextInputBase(value).Label("editor").Style(style.Width(style.Fill))
					return
				}
				Textf("r%dc%d", row, col)
			}).SelectMany(rows).CellSelect(cells)
		})
	}, 400, 300)
	tt.Click("r1c2")
	tt.Key(Shift, KeyLeft)
	if c := cells.Peek(); c != (ColumnRange{Cursor: "A", Anchor: "B"}) {
		t.Fatalf("cells %+v", c)
	}
	edit, plain := cellNode(tt, "editor"), cellNode(tt, "r1c2")
	border := func() style.Color { return tb.t.strips[nodeOfRow(tb.Rows, 1)].look.border[1] }
	chosen := func(id nodeID) bool {
		st := tt.e.style(id)
		return st.Background == style.Palette.Accent && st.TextColor == style.Palette.AccentText
	}
	selected := func(id nodeID) bool { return tt.e.x(id).states&accessSelected != 0 }
	if !chosen(edit) || !chosen(plain) {
		t.Fatal("the block's cells do not show as chosen")
	}
	if !border().IsSet() {
		t.Fatal("the cursor's cell has no border")
	}
	tt.ClickAt(tt.e.absRect(edit).Center())
	if !tt.Focused("editor") {
		t.Fatal("the editor did not take the focus")
	}
	if chosen(edit) || border().IsSet() {
		t.Error("the focused editor's cell shows as chosen or has the border")
	}
	if !selected(edit) {
		t.Error("the focused editor's cell is not chosen for assistive technology")
	}
	// The other cells of the block stay chosen.
	if !selected(plain) || !tb.CellSelected(1, 2) || !tt.e.style(plain).Background.IsSet() {
		t.Errorf("the other cells of the block are no longer chosen: cells %+v, rows %v", cells.Peek(), rows.PeekKeys())
	}
}

// Whole rows chosen show their row header chosen, in the accent's text
// and to assistive technology; a block of some columns leaves it as it
// is.
func TestCellSelectRowHeaderShowsWholeRows(t *testing.T) {
	s := cellTable(4, 2, 0, nil)
	tt := s.tt
	tt.Click("r2c0")
	head := cellNode(tt, "r2c0")
	selected := func() bool { return tt.e.x(head).states&accessSelected != 0 }
	if st := tt.e.style(head); st.Background != style.Palette.Accent || st.TextColor != style.Palette.AccentText || !selected() {
		t.Fatalf("the row header of a whole row chosen: %v on %v, selected %v", st.TextColor, st.Background, selected())
	}
	// CellSelected agrees with what shows, for every cell.
	for c := range 3 {
		if !s.tb.CellSelected(2, c) || s.tb.CellSelected(1, c) {
			t.Errorf("row 2 chosen whole: CellSelected of column %d is %v, of row 1 %v", c, s.tb.CellSelected(2, c), s.tb.CellSelected(1, c))
		}
	}
	tt.Click("r2c1")
	if st := tt.e.style(head); st.Background.IsSet() || selected() || s.tb.CellSelected(2, 0) {
		t.Fatalf("the row header of a row chosen in one cell: on %v, selected %v, CellSelected %v", st.Background, selected(), s.tb.CellSelected(2, 0))
	}
}

// The header of the row headers chooses every row and does not sort,
// though Sortable.
func TestCellSelectRowHeaderDoesNotSort(t *testing.T) {
	sort := NewSignal(SortOrder{})
	rows, cells := NewSet[int](), NewSignal(ColumnRange{})
	cols := []TableColumn{{Title: "#", RowHeader: true, Sortable: true, Width: 40}, {Title: "A", Sortable: true}}
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Table(ints(3), self, cols, func(row, col int) { Textf("r%dc%d", row, col) }).
				Sort(sort).SelectMany(rows).CellSelect(cells)
		})
	}, 400, 300)
	tt.Click("#")
	if sort.Peek() != (SortOrder{}) || rows.PeekLen() != 3 {
		t.Fatalf("a click on the header of the row headers, Sortable: sort %+v, rows %v", sort.Peek(), rows.PeekKeys())
	}
}

// A click without a press, as assistive technology makes, chooses the
// row and leaves the columns of the block as they are.
func TestCellSelectClickWithoutPressKeepsColumns(t *testing.T) {
	s := cellTable(8, 3, 0, nil)
	tt := s.tt
	tt.Click("r1c2")
	row4 := nodeOfRow(s.tb.Rows, 4)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: uint64(row4), Action: platform.AccessPress})
	s.want(t, "assistive technology pressing row 4", []int{4}, ColumnRange{Cursor: "B", Anchor: "B"}, []string{"B"})
}

// A click chooses the cell under the pointer as the table shows it, moved
// by a pose of an element around it.
func TestCellSelectUnderTransform(t *testing.T) {
	rows, cells := NewSet[int](), NewSignal(ColumnRange{})
	cols := []TableColumn{{Title: "A", Width: 100, Fixed: true}, {Title: "B", Width: 100, Fixed: true}, {Title: "C", Width: 100, Fixed: true}}
	var tb *TableElement[int, int]
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.X(-60)).Children(func() {
			tb = Table(ints(6), self, cols, func(row, col int) { Textf("r%dc%d", row, col) }).SelectMany(rows).CellSelect(cells)
		})
	}, 400, 300)
	s := &sheet{tt: tt, tb: tb, rows: rows, cells: cells}
	tt.Click("r1c1")
	s.want(t, "click r1c1 moved 60 left", []int{1}, ColumnRange{Cursor: "B", Anchor: "B"}, []string{"B"})
}

// A drag over the row headers chooses whole rows though their column has
// no title, which makes its ID "".
func TestCellSelectRowHeaderDragUntitled(t *testing.T) {
	rows, cells := NewSet[int](), NewSignal(ColumnRange{})
	cols := []TableColumn{{RowHeader: true, Width: 40, Fixed: true}, {Title: "A"}, {Title: "B"}}
	var tb *TableElement[int, int]
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			tb = Table(ints(6), self, cols, func(row, col int) { Textf("r%dc%d", row, col) }).SelectMany(rows).CellSelect(cells)
		})
	}, 400, 300)
	s := &sheet{tt: tt, tb: tb, rows: rows, cells: cells}
	from, to := textBox(tt, "r1c0").Center(), textBox(tt, "r3c0").Center()
	tt.Press(from, 0)
	tt.MoveTo(Point{from.X, from.Y + 6})
	tt.MoveTo(to)
	tt.Release(to)
	s.want(t, "drag the untitled row headers of rows 1 to 3", []int{1, 2, 3}, ColumnRange{Cursor: "A", Anchor: "A", All: true}, []string{"A", "B"})
}

// CellSelected is false out of range, and in a table with no selection.
func TestCellSelectedOutOfRange(t *testing.T) {
	s := cellTable(8, 3, 0, nil)
	s.tt.Click("r2c0")
	for _, rc := range [][2]int{{-1, 1}, {8, 1}, {2, 9}, {2, -1}} {
		if s.tb.CellSelected(rc[0], rc[1]) {
			t.Errorf("row 2 chosen whole: CellSelected(%d, %d) out of range is true", rc[0], rc[1])
		}
	}
	var none *TableElement[int, int]
	NewTester(func() {
		none = Table(ints(4), self, []TableColumn{{Title: "A"}}, func(row, col int) { Textf("n%d", row) })
	}, 400, 300)
	if none.CellSelected(0, 0) {
		t.Error("a table with no selection reports a cell chosen")
	}
}

// cursorBorder returns the color of the cursor's border on the cell of
// row and col, unset for none.
func (s *sheet) cursorBorder(row, col int) style.Color {
	return s.tb.t.strips[nodeOfRow(s.tb.Rows, row)].look.border[col]
}

// The zero CellsStyle draws the block as the table does without one: the
// accent under its text, the cursor's border in that text in the block
// and in the accent alone out of it, and no row painted.
func TestCellsStyleZeroDrawsAsTheAccent(t *testing.T) {
	s := cellTable(4, 2, 0, func(tb *TableElement[int, int]) { tb.CellsStyle(CellsStyle{}) })
	tt := s.tt
	tt.Click("r1c2")
	tt.Key(Shift, KeyLeft)
	if got, want := s.cells.Peek(), (ColumnRange{Cursor: "A", Anchor: "B"}); got != want {
		t.Fatalf("cells %+v, want %+v", got, want)
	}
	for _, text := range []string{"r1c1", "r1c2"} {
		if st := tt.e.style(cellNode(tt, text)); st.Background != style.Palette.Accent || st.TextColor != style.Palette.AccentText {
			t.Fatalf("cell %s: %v on %v; want the accent and its text", text, st.TextColor, st.Background)
		}
	}
	if c := s.cursorBorder(1, 1); c != style.Palette.AccentText {
		t.Errorf("the cursor's border in the block is %v, not the accent's text color", c)
	}
	for _, row := range []int{0, 1, 3} {
		if bg := tt.e.style(nodeOfRow(s.tb.Rows, row)).Background; bg.IsSet() {
			t.Errorf("row %d is painted %v without a CellsStyle", row, bg)
		}
	}
	// The cursor out of the block, in a row a Cmd-click took out of the
	// choice: its border is the accent alone.
	clickWith(tt, "r1c1", Cmd)
	if s.tb.CellSelected(1, 1) {
		t.Fatal("Cmd-clicking the cursor's cell kept its row chosen")
	}
	if c := s.cursorBorder(1, 1); c != style.Palette.Accent {
		t.Errorf("the cursor's border out of the block is %v, not the accent", c)
	}
}

// A CellsStyle's cursor border takes the block's text color in the block
// and the block's own out of it, or the accent and its text when they are
// zero.
func TestCellsStyleCursorBorder(t *testing.T) {
	green, red := style.RGB(0, 160, 0), style.RGB(200, 0, 0)
	for _, tc := range []struct {
		name  string
		style CellsStyle
	}{
		{"zero", CellsStyle{}},
		{"Cell", CellsStyle{Cell: green}},
		{"CellText", CellsStyle{CellText: red}},
		{"Cell and CellText", CellsStyle{Cell: green, CellText: red}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := cellTable(4, 2, 0, func(tb *TableElement[int, int]) { tb.CellsStyle(tc.style) })
			tt := s.tt
			or := func(def, c style.Color) style.Color {
				if !c.IsSet() {
					return def
				}
				return c
			}
			bg, text := or(style.Palette.Accent, tc.style.Cell), or(style.Palette.AccentText, tc.style.CellText)
			tt.Click("r1c2")
			tt.Key(Shift, KeyLeft)
			if st := tt.e.style(cellNode(tt, "r1c1")); st.Background != bg || st.TextColor != text {
				t.Fatalf("the cursor's cell in the block: %v on %v; want %v on %v", st.TextColor, st.Background, text, bg)
			}
			if c := s.cursorBorder(1, 1); c != text {
				t.Errorf("the cursor's border in the block is %v, not the text color %v", c, text)
			}
			clickWith(tt, "r1c1", Cmd)
			if c := s.cursorBorder(1, 1); c != bg {
				t.Errorf("the cursor's border out of the block is %v, not %v", c, bg)
			}
		})
	}
}

// A CellsStyle paints only what its colors name: Row the chosen rows,
// Stripe every other, and Cell the block, which shows in the accent when
// Cell is zero.
func TestCellsStylePartial(t *testing.T) {
	green, blue := style.RGB(0, 160, 0), style.RGB(0, 0, 200)
	rowBg := func(s *sheet, row int) style.Color { return s.tt.e.style(nodeOfRow(s.tb.Rows, row)).Background }

	s := cellTable(4, 2, 0, func(tb *TableElement[int, int]) { tb.CellsStyle(CellsStyle{Row: green}) })
	s.tt.Click("r1c1")
	if st := s.tt.e.style(cellNode(s.tt, "r1c1")); st.Background != style.Palette.Accent || st.TextColor != style.Palette.AccentText {
		t.Errorf("Row alone: the block's cell %v on %v; want the accent and its text", st.TextColor, st.Background)
	}
	if rowBg(s, 1) != green || rowBg(s, 0).IsSet() || rowBg(s, 3).IsSet() {
		t.Errorf("Row alone: rows 1, 0 and 3 are %v, %v, %v; want %v, none, none", rowBg(s, 1), rowBg(s, 0), rowBg(s, 3), green)
	}

	s = cellTable(4, 2, 0, func(tb *TableElement[int, int]) { tb.CellsStyle(CellsStyle{Stripe: blue}) })
	s.tt.Click("r1c1")
	if rowBg(s, 1).IsSet() || rowBg(s, 3) != blue || rowBg(s, 0).IsSet() {
		t.Errorf("Stripe alone: rows 1, 3 and 0 are %v, %v, %v; want none, %v, none", rowBg(s, 1), rowBg(s, 3), rowBg(s, 0), blue)
	}

	s = cellTable(4, 2, 0, func(tb *TableElement[int, int]) { tb.CellsStyle(CellsStyle{Cell: green}) })
	s.tt.Click("r1c1")
	if st := s.tt.e.style(cellNode(s.tt, "r1c1")); st.Background != green || st.TextColor != style.Palette.AccentText {
		t.Errorf("Cell alone: the block's cell %v on %v; want the accent's text on %v", st.TextColor, st.Background, green)
	}
	if rowBg(s, 1).IsSet() || rowBg(s, 3).IsSet() {
		t.Errorf("Cell alone: rows 1 and 3 are %v and %v; want none", rowBg(s, 1), rowBg(s, 3))
	}
}

// In an OutlineTable choosing cells, Right and Left still expand and
// collapse the row chosen, and leave the columns as they are.
func TestOutlineTableCellSelectKeys(t *testing.T) {
	rows, cells := NewSet[string](), NewSignal(ColumnRange{})
	open := NewSet[string]()
	cols := []TableColumn{{Title: "Name"}, {Title: "Kind", Width: 100}}
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			OutlineTable([]string{"src", "docs", "README.md"}, pathKey, outlineKids, cols, func(p string, col int) {
				Textf("%s/%d", baseName(p), col)
			}).SelectMany(rows).CellSelect(cells).Expanded(open)
		})
	}, 400, 300)
	tt.Click("src/0")
	want := ColumnRange{Cursor: "Name", Anchor: "Name"}
	tt.Key(0, KeyRight)
	if !open.PeekHas("src") || cells.Peek() != want {
		t.Fatalf("Right: open %v, cells %+v", open.PeekHas("src"), cells.Peek())
	}
	tt.Key(0, KeyLeft)
	if open.PeekHas("src") || cells.Peek() != want {
		t.Fatalf("Left: open %v, cells %+v", open.PeekHas("src"), cells.Peek())
	}
	if got := rows.PeekKeys(); !slices.Equal(got, []string{"src"}) {
		t.Errorf("chose %v", got)
	}
}

// A right-click on a cell of a table choosing cells, between a change of
// the rows and the next frame, chooses the row's item where it went, or
// nothing where it went away.
func TestCellSelectRightClickAfterRowsChanged(t *testing.T) {
	rows := NewSignalFunc([]int{0, 1, 2, 3, 4, 5}, nil)
	set, cells := NewSet[int](), NewSignal(ColumnRange{})
	menuOf := -1
	cols := []TableColumn{{Title: "#", RowHeader: true, Width: 40, Fixed: true}, {Title: "A"}}
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Table(rows, self, cols, func(row, col int) {
				Textf("r%dc%d", row, col).ContextMenu(func(m *Menu) {
					menuOf = row
					m.Item("Copy")
				})
			}).SelectMany(set).CellSelect(cells)
		})
	}, 400, 300)
	r5, _ := tt.Find("r5c1")
	rows.Set([]int{0, 1})
	tt.RightClickAt(r5.Center())
	if set.PeekLen() != 0 || tt.Menu() != nil {
		t.Errorf("right-click on a row gone: chose %v, menu %v", set.PeekKeys(), tt.Menu())
	}
	tt.CloseMenu()
	rows.Set([]int{0, 1, 2, 3})
	tt.Frame()
	r1, _ := tt.Find("r1c1")
	rows.Set([]int{8, 9, 0, 1, 2, 3})
	tt.RightClickAt(r1.Center())
	if got := set.PeekKeys(); !slices.Equal(got, []int{1}) || menuOf != 1 || cells.Peek() != (ColumnRange{Cursor: "A", Anchor: "A"}) {
		t.Errorf("right-click on row 1 with rows added above: chose %v, cells %+v, menu of %d", got, cells.Peek(), menuOf)
	}
}

// Pressing a cell inside a chosen block waits for release with both rows
// and columns intact (no multi-row x 1-col tear); pressing an unchosen
// cell on a chosen row chooses it at once; dragging from a held cell
// starts a fresh block from that cell.
func TestCellSelectHeldPressMatchesRowsAndColumns(t *testing.T) {
	s := cellTable(6, 3, 0, nil)
	tt := s.tt
	selectBlock := func() {
		tt.Click("r1c1")
		clickWith(tt, "r2c2", Shift)
		s.want(t, "2x2 block", []int{1, 2}, ColumnRange{Cursor: "B", Anchor: "A"}, []string{"A", "B"})
	}

	// Press inside 2x2 block keeps both rows and columns until release.
	selectBlock()
	p11 := textBox(tt, "r1c1").Center()
	tt.Press(p11, 0)
	s.want(t, "press r1c1 inside 2x2 block", []int{1, 2}, ColumnRange{Cursor: "B", Anchor: "A"}, []string{"A", "B"})
	tt.Release(p11)
	s.want(t, "release r1c1 inside 2x2 block", []int{1}, ColumnRange{Cursor: "A", Anchor: "A"}, []string{"A"})

	// Dragging horizontally from a held cell collapses rows and drags from it.
	selectBlock()
	p13 := textBox(tt, "r1c3").Center()
	tt.Press(p11, 0)
	tt.MoveTo(Point{p11.X + 8, p11.Y})
	tt.MoveTo(p13)
	tt.Release(p13)
	s.want(t, "drag r1c1 to r1c3 from 2x2 block", []int{1}, ColumnRange{Cursor: "C", Anchor: "A"}, []string{"A", "B", "C"})

	// Press on an unchosen column of a chosen row selects that cell on press.
	selectBlock()
	tt.Press(p13, 0)
	s.want(t, "press unchosen r1c3 on chosen row", []int{1}, ColumnRange{Cursor: "C", Anchor: "C"}, []string{"C"})
	tt.Release(p13)
	s.want(t, "release r1c3", []int{1}, ColumnRange{Cursor: "C", Anchor: "C"}, []string{"C"})

	// Press inside a 1x2 single-row block also waits for release.
	tt.Click("r1c1")
	clickWith(tt, "r1c2", Shift)
	tt.Press(p11, 0)
	s.want(t, "press r1c1 inside 1x2 block", []int{1}, ColumnRange{Cursor: "B", Anchor: "A"}, []string{"A", "B"})
	tt.Release(p11)
	s.want(t, "release r1c1 inside 1x2 block", []int{1}, ColumnRange{Cursor: "A", Anchor: "A"}, []string{"A"})
}

// Keys unhandled by a focused text input inside a Table or List row do
// not move the collection's selection, while window shortcuts still run.
func TestListAndTableIgnoreBubbledKeysFromTextInput(t *testing.T) {
	rows, cells := NewSet[int](), NewSignal(ColumnRange{})
	value := NewSignal("edit")
	saved := 0
	cols := []TableColumn{{Title: "#", RowHeader: true, Width: 40, Fixed: true}, {Title: "A"}, {Title: "B"}}
	tt := NewTester(func() {
		Shortcut(Cmd, KeyS, func() { saved++ })
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Table(ints(4), self, cols, func(row, col int) {
				if row == 1 && col == 1 {
					TextInputBase(value).Label("editor").Style(style.Width(style.Fill))
					return
				}
				Textf("r%dc%d", row, col)
			}).SelectMany(rows).CellSelect(cells)
		})
	}, 400, 300)
	tt.Click("r1c2")
	tt.Key(Shift, KeyLeft)
	tt.ClickAt(tt.e.absRect(cellNode(tt, "editor")).Center())
	if !tt.Focused("editor") {
		t.Fatal("editor did not take focus")
	}
	tt.Key(Shift, KeyDown)
	tt.Key(0, KeyDown)
	tt.Key(Cmd, KeyS)
	if got := chosenKeys(rows); !slices.Equal(got, []int{1}) || cells.Peek() != (ColumnRange{Cursor: "A", Anchor: "B"}) {
		t.Errorf("bubbled keys from table cell editor mutated selection: rows %v, cells %+v", got, cells.Peek())
	}
	if saved != 1 {
		t.Errorf("window shortcut Cmd+S ran %d times while cell editor focused, want 1", saved)
	}

	// EditableText inside a List row: Down / Shift+Down do not shift selection.
	names := []*Signal[string]{NewSignal("a.txt"), NewSignal("b.txt"), NewSignal("c.txt")}
	lsel, lset := NewSignal(-1), NewSet[int]()
	lt := NewTester(func() {
		List(ints(len(names)), self, func(i int, r ListRow) {
			EditableText(names[i])
		}).RowHeight(28).Select(lsel).SelectMany(lset)
	}, 300, 200)
	lt.Click("a.txt")
	lt.Key(0, KeyF2)
	if editOfFocus(lt) == nil {
		t.Fatal("F2 did not open EditableText")
	}
	lt.Key(Shift, KeyDown)
	lt.Key(0, KeyDown)
	if lsel.Peek() != 0 || !slices.Equal(chosenKeys(lset), []int{0}) {
		t.Errorf("bubbled keys from EditableText mutated list selection: sel %d, set %v", lsel.Peek(), chosenKeys(lset))
	}
}

// In a table whose rows reorder, a press on a cell out of the block, on
// one of several rows chosen, keeps the rows for the drag, as without
// CellSelect, and the release chooses the cell alone.
func TestCellSelectReorderHoldsRowsOutOfBlock(t *testing.T) {
	var moved []int
	s := cellTable(6, 3, 0, func(tb *TableElement[int, int]) {
		tb.Reorder(func(rows []int, to int) { moved = slices.Clone(rows) })
	})
	tt := s.tt
	tt.Click("r1c1")
	clickWith(tt, "r2c2", Shift)
	s.want(t, "2x2 block", []int{1, 2}, ColumnRange{Cursor: "B", Anchor: "A"}, []string{"A", "B"})

	p13 := textBox(tt, "r1c3").Center()
	tt.Press(p13, 0)
	s.want(t, "press r1c3 out of the block", []int{1, 2}, ColumnRange{Cursor: "B", Anchor: "A"}, []string{"A", "B"})
	tt.Release(p13)
	s.want(t, "release r1c3", []int{1}, ColumnRange{Cursor: "C", Anchor: "C"}, []string{"C"})

	// The drag carries both rows chosen.
	tt.Click("r1c1")
	clickWith(tt, "r2c2", Shift)
	p43 := textBox(tt, "r4c3").Center()
	tt.Press(p13, 0)
	tt.MoveTo(Point{p13.X, p13.Y + 8})
	tt.MoveTo(p43)
	tt.Release(p43)
	if !slices.Equal(moved, []int{1, 2}) {
		t.Errorf("drag from r1c3 moved rows %v, want [1 2]", moved)
	}
}
