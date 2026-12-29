package ui

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// sheet is a table choosing blocks of cells (CellSelect) in a test.
type sheet struct {
	tt    *Tester
	tb    *TableElement[int, int]
	rows  *Set[int]
	cells *Signal[ColumnRange]
}

// cellTable shows a table that chooses blocks of cells (CellSelect), of n
// rows: a column of row headers, "#", then columns A to the letter of
// count, each width wide (sharing the room for 0); cell r1c2 is row 1's
// in column B. Each cell has a context menu. opts adds to the table.
func cellTable(n, count int, width float32, opts func(tb *TableElement[int, int])) *sheet {
	s := &sheet{rows: NewSet[int](), cells: NewSignal(ColumnRange{})}
	cols := []TableColumn{{Title: "#", RowHeader: true, Width: 40, Fixed: true}}
	for k := range count {
		cols = append(cols, TableColumn{Title: string(rune('A' + k)), Width: width})
	}
	s.tt = NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			s.tb = Table(ints(n), self, cols, func(row, col int) {
				Textf("r%dc%d", row, col).ContextMenu(func(m *Menu) { m.Item("Copy") })
			}).SelectMany(s.rows)
			if opts != nil {
				opts(s.tb)
			}
			s.tb.CellSelect(s.cells).Label("Sheet")
		})
	}, 400, 300)
	return s
}

// want checks the rows chosen, the block's columns and what it chooses.
func (s *sheet) want(t *testing.T, what string, rows []int, cells ColumnRange, cols []string) {
	t.Helper()
	got := s.rows.PeekKeys()
	slices.Sort(got)
	if !slices.Equal(got, rows) || s.cells.Peek() != cells || !slices.Equal(s.tb.SelectedColumns(), cols) {
		t.Fatalf("%s: rows %v, cells %+v, columns %v; want %v, %+v, %v", what, got, s.cells.Peek(), s.tb.SelectedColumns(), rows, cells, cols)
	}
}

// A click on a cell chooses its row and its column, a Shift-click the
// rows and the columns from there, a Cmd-click adds the row and keeps the
// columns, and a drag chooses the rows and the columns it goes over.
func TestCellSelectClickShiftDrag(t *testing.T) {
	s := cellTable(8, 3, 0, nil)
	tt := s.tt
	tt.Click("r1c1")
	s.want(t, "click r1c1", []int{1}, ColumnRange{Cursor: "A", Anchor: "A"}, []string{"A"})
	clickWith(tt, "r3c3", Shift)
	s.want(t, "Shift-click r3c3", []int{1, 2, 3}, ColumnRange{Cursor: "C", Anchor: "A"}, []string{"A", "B", "C"})
	clickWith(tt, "r5c2", Cmd)
	s.want(t, "Cmd-click r5c2", []int{1, 2, 3, 5}, ColumnRange{Cursor: "C", Anchor: "A"}, []string{"A", "B", "C"})
	from, to := textBox(tt, "r0c2").Center(), textBox(tt, "r2c1").Center()
	tt.Press(from, 0)
	tt.MoveTo(Point{from.X, from.Y + 6})
	tt.MoveTo(to)
	tt.Release(to)
	s.want(t, "drag r0c2 to r2c1", []int{0, 1, 2}, ColumnRange{Cursor: "A", Anchor: "B"}, []string{"A", "B"})
}

// Left and Right move the column the keys move from, Shift with them
// extends the columns, and the keys that move the rows leave one column.
func TestCellSelectKeys(t *testing.T) {
	s := cellTable(8, 3, 0, nil)
	tt := s.tt
	tt.Click("r1c2")
	tt.Key(0, KeyRight)
	s.want(t, "Right from B", []int{1}, ColumnRange{Cursor: "C", Anchor: "C"}, []string{"C"})
	tt.Key(0, KeyRight)
	s.want(t, "Right from the last column", []int{1}, ColumnRange{Cursor: "C", Anchor: "C"}, []string{"C"})
	tt.Key(Shift, KeyLeft)
	s.want(t, "Shift+Left", []int{1}, ColumnRange{Cursor: "B", Anchor: "C"}, []string{"B", "C"})
	tt.Key(Shift, KeyDown)
	s.want(t, "Shift+Down", []int{1, 2}, ColumnRange{Cursor: "B", Anchor: "C"}, []string{"B", "C"})
	tt.Key(0, KeyDown)
	s.want(t, "Down", []int{3}, ColumnRange{Cursor: "B", Anchor: "B"}, []string{"B"})
	tt.Key(0, KeyLeft)
	tt.Key(0, KeyLeft)
	s.want(t, "Left twice, past the row headers", []int{3}, ColumnRange{Cursor: "A", Anchor: "A"}, []string{"A"})
	tt.Key(Cmd, KeyA)
	s.want(t, "Cmd+A", []int{0, 1, 2, 3, 4, 5, 6, 7}, ColumnRange{Cursor: "A", Anchor: "A", All: true}, []string{"A", "B", "C"})
	// Left and Right leave one cell, as in a spreadsheet; with Shift the
	// rows stay.
	tt.Click("r1c1")
	clickWith(tt, "r3c2", Shift)
	tt.Key(Shift, KeyLeft)
	s.want(t, "Shift+Left", []int{1, 2, 3}, ColumnRange{Cursor: "A", Anchor: "A"}, []string{"A"})
	clickWith(tt, "r3c2", Shift)
	tt.Key(0, KeyRight)
	s.want(t, "Right", []int{3}, ColumnRange{Cursor: "C", Anchor: "C"}, []string{"C"})

	// Right to left, Left goes to the column on the left of the screen.
	s = cellTable(8, 3, 0, nil)
	s.tt.SetDirection(RightToLeft)
	s.tt.Click("r1c2")
	s.tt.Key(0, KeyLeft)
	s.want(t, "Left from B right to left", []int{1}, ColumnRange{Cursor: "C", Anchor: "C"}, []string{"C"})
}

// A click or a drag on the row headers chooses whole rows, and a click on
// their header every row; that header does not sort.
func TestCellSelectRowHeaders(t *testing.T) {
	s := cellTable(6, 3, 0, nil)
	tt := s.tt
	tt.Click("r2c0")
	s.want(t, "click the row header of row 2", []int{2}, ColumnRange{Cursor: "A", Anchor: "A", All: true}, []string{"A", "B", "C"})
	clickWith(tt, "r4c0", Shift)
	s.want(t, "Shift-click the row header of row 4", []int{2, 3, 4}, ColumnRange{Cursor: "A", Anchor: "A", All: true}, []string{"A", "B", "C"})
	tt.Click("r1c2")
	from, to := textBox(tt, "r0c0").Center(), textBox(tt, "r1c0").Center()
	tt.Press(from, 0)
	tt.MoveTo(Point{from.X, from.Y + 6})
	tt.MoveTo(to)
	tt.Release(to)
	s.want(t, "drag the row headers of rows 0 to 1", []int{0, 1}, ColumnRange{Cursor: "B", Anchor: "B", All: true}, []string{"A", "B", "C"})
	tt.Click("r3c3")
	tt.Click("#")
	s.want(t, "click the header of the row headers", []int{0, 1, 2, 3, 4, 5}, ColumnRange{Cursor: "C", Anchor: "C", All: true}, []string{"A", "B", "C"})
	// The row header of a whole row chosen shows chosen; with one cell of
	// its row, it does not.
	look := func(text string) style.Color { return tt.e.style(cellNode(tt, text)).Background }
	tt.Click("r2c0")
	if bg := look("r2c0"); bg != style.Palette.Accent {
		t.Errorf("the row header of a whole row chosen is on %v", bg)
	}
	tt.Click("r2c1")
	if bg := look("r2c0"); bg.IsSet() {
		t.Errorf("the row header of a row chosen in one cell is on %v", bg)
	}
}

// A right-click on a cell outside the block chooses that cell; one inside
// keeps the block.
func TestCellSelectRightClick(t *testing.T) {
	s := cellTable(8, 3, 0, nil)
	tt := s.tt
	tt.Click("r1c1")
	tt.RightClick("r4c2")
	s.want(t, "right-click r4c2", []int{4}, ColumnRange{Cursor: "B", Anchor: "B"}, []string{"B"})
	tt.CloseMenu()
	tt.Click("r1c1")
	clickWith(tt, "r3c2", Shift)
	tt.RightClick("r2c1")
	s.want(t, "right-click r2c1 in the block", []int{1, 2, 3}, ColumnRange{Cursor: "B", Anchor: "A"}, []string{"A", "B"})
	tt.CloseMenu()
	tt.RightClick("r2c3")
	s.want(t, "right-click r2c3, a chosen row out of the block's columns", []int{2}, ColumnRange{Cursor: "C", Anchor: "C"}, []string{"C"})
	tt.CloseMenu()
	// The row headers of whole rows chosen are in the block, and those
	// beside a block of some columns are not.
	all, letters := ColumnRange{Cursor: "A", Anchor: "A", All: true}, []string{"A", "B", "C"}
	tt.Click("r1c1")
	tt.Click("r1c0")
	clickWith(tt, "r3c0", Shift)
	tt.RightClick("r2c0")
	s.want(t, "right-click the row header of whole rows chosen", []int{1, 2, 3}, all, letters)
	tt.CloseMenu()
	tt.RightClick("r5c0")
	s.want(t, "right-click the row header of another row", []int{5}, all, letters)
	tt.CloseMenu()
	tt.Click("r1c1")
	clickWith(tt, "r3c2", Shift)
	tt.RightClick("r2c0")
	s.want(t, "right-click a row header beside the block", []int{2}, all, letters)
	tt.CloseMenu()
}

// The cells of the block show in the accent and tell assistive technology
// they are chosen, the rows not tinted whole; the cursor's cell has a
// border while the table has the focus.
func TestCellSelectLooks(t *testing.T) {
	s := cellTable(8, 3, 0, nil)
	tt := s.tt
	tt.Click("r1c1")
	clickWith(tt, "r2c2", Shift)
	tree := tt.accessTree()
	cell := func(text string) platform.AccessNode {
		t.Helper()
		id := uint64(cellNode(tt, text))
		for _, n := range tree.Nodes {
			if n.ID == id {
				return n
			}
		}
		t.Fatalf("no cell holding %q", text)
		return platform.AccessNode{}
	}
	for _, text := range []string{"r1c1", "r1c2", "r2c1", "r2c2"} {
		if cell(text).States&platform.AccessSelected == 0 {
			t.Errorf("cell %s in the block is not chosen", text)
		}
		if bg := tt.e.style(cellNode(tt, text)).Background; bg != style.Palette.Accent {
			t.Errorf("cell %s in the block is on %v", text, bg)
		}
	}
	for _, text := range []string{"r1c3", "r0c1", "r3c2"} {
		if cell(text).States&platform.AccessSelected != 0 {
			t.Errorf("cell %s out of the block is chosen", text)
		}
	}
	if bg := tt.e.style(nodeOfRow(s.tb.Rows, 1)).Background; bg.IsSet() {
		t.Errorf("chosen row 1 is tinted whole: %v", bg)
	}
	// The cursor's cell, r2c2, has the border; without the focus the block
	// is gray, without the border.
	cur := tt.e.x(cellNode(tt, "r2c2"))
	if cur.more.draw == nil || !s.tb.t.strips[nodeOfRow(s.tb.Rows, 2)].look.border[2].IsSet() {
		t.Error("the cursor's cell has no border")
	}
	tt.SetFocused(false)
	tt.e.setFocus(0, false)
	tt.Frame()
	if bg := tt.e.style(cellNode(tt, "r1c1")).Background; bg != style.Palette.SurfacePressed {
		t.Errorf("without the focus, the block is on %v", bg)
	}
	if s.tb.t.strips[nodeOfRow(s.tb.Rows, 2)].look.border[2].IsSet() {
		t.Error("without the focus, the cursor's cell has a border")
	}
}

// CellSelected agrees with what the table shows, and SelectColumns
// chooses columns of every row.
func TestCellSelected(t *testing.T) {
	s := cellTable(6, 3, 0, nil)
	tt := s.tt
	tt.Click("r1c1")
	clickWith(tt, "r3c2", Shift)
	for r := range 6 {
		for c := range 4 {
			text := "r" + strconv.Itoa(r) + "c" + strconv.Itoa(c)
			shown := tt.e.style(cellNode(tt, text)).Background == style.Palette.Accent
			if got := s.tb.CellSelected(r, c); got != shown {
				t.Errorf("%s: shown chosen %v, CellSelected %v", text, shown, got)
			}
		}
	}
	s.tb.SelectColumns("B", "C")
	tt.Frame()
	s.want(t, "SelectColumns B to C", []int{0, 1, 2, 3, 4, 5}, ColumnRange{Cursor: "C", Anchor: "B"}, []string{"B", "C"})
	// A table not choosing cells: every cell of a chosen row is.
	sel := NewSignal(2)
	var tb *TableElement[int, int]
	NewTester(func() {
		tb = Table(ints(4), self, []TableColumn{{Title: "A"}, {Title: "B"}}, func(row, col int) { Textf("%d", row) }).Select(sel)
	}, 400, 300)
	if !tb.CellSelected(2, 0) || !tb.CellSelected(2, 1) || tb.CellSelected(1, 0) {
		t.Error("a table not choosing cells: the cells of the chosen row are not all chosen, or another is")
	}
}

// A CellsStyle paints the block, the rows chosen and every other row.
func TestCellsStyle(t *testing.T) {
	look := CellsStyle{Cell: style.Hex("#2060c0"), CellText: style.Hex("#ffffff"), Row: style.Hex("#e0e8f8"), Stripe: style.Hex("#f4f4f4")}
	s := cellTable(4, 2, 0, func(tb *TableElement[int, int]) { tb.CellsStyle(look) })
	tt := s.tt
	tt.Click("r1c1")
	if st := tt.e.style(cellNode(tt, "r1c1")); st.Background != look.Cell || st.TextColor != look.CellText {
		t.Errorf("the chosen cell: %v on %v", st.TextColor, st.Background)
	}
	if bg := tt.e.style(cellNode(tt, "r1c2")).Background; bg.IsSet() {
		t.Errorf("a cell of the row out of the block is on %v", bg)
	}
	for row, want := range map[int]style.Color{0: {}, 1: look.Row, 3: look.Stripe} {
		if bg := tt.e.style(nodeOfRow(s.tb.Rows, row)).Background; bg != want {
			t.Errorf("row %d on %v, want %v", row, bg, want)
		}
	}
}

// Keys move the cursor to a column out of view, which scrolls into view
// past the pinned ones, made though the table makes only the columns in
// view; a click where a column scrolled under the pinned ones lands on the
// pinned one.
func TestCellSelectFrozen(t *testing.T) {
	cells := NewSignal(ColumnRange{})
	rows := NewSet[int]()
	cols := []TableColumn{{Title: "#", RowHeader: true, Width: 40, Frozen: true}, {Title: "A", Width: 100, Frozen: true}}
	for k := range 40 {
		cols = append(cols, TableColumn{Title: "C" + strconv.Itoa(k), Width: 100})
	}
	tt := NewTester(func() {
		Table(ints(5), self, cols, func(row, col int) { Textf("r%dc%d", row, col) }).
			SelectMany(rows).CellSelect(cells).VirtualColumns()
	}, 500, 300)
	tt.Click("r0c1")
	for range 20 {
		tt.Key(0, KeyRight)
	}
	if cells.Peek().Cursor != "C19" {
		t.Fatalf("the cursor is in %q", cells.Peek().Cursor)
	}
	cell, ok := tt.Find("r0c21")
	pinned := textBox(tt, "r0c1")
	if !ok || cell.X < pinned.X+90 || cell.X > 500 {
		t.Errorf("the cursor's cell at %v (%v), under the pinned one at %v or out of the view", cell.X, ok, pinned.X)
	}
	a := textBox(tt, "r2c1")
	tt.ClickAt(Point{a.X + 60, a.Center().Y})
	if c := cells.Peek(); c.Cursor != "A" {
		t.Errorf("a click over the pinned A chose %+v", c)
	}
}

// A drag choosing cells held near a side of the columns that scroll, or
// past it, scrolls them sideways, a step a frame, choosing the columns
// coming into view; the frozen ones stay.
func TestCellSelectDragScrollsSideways(t *testing.T) {
	cells := NewSignal(ColumnRange{})
	rows := NewSet[int]()
	cols := []TableColumn{{Title: "#", RowHeader: true, Width: 40, Frozen: true}}
	for k := range 20 {
		cols = append(cols, TableColumn{Title: "C" + strconv.Itoa(k), Width: 100})
	}
	var tb *TableElement[int, int]
	tt := NewTester(func() {
		tb = Table(ints(5), self, cols, func(row, col int) { Textf("r%dc%d", row, col) }).
			SelectMany(rows).CellSelect(cells)
	}, 500, 300)
	from := textBox(tt, "r1c2").Center()
	tt.Press(from, 0)
	tt.MoveTo(Point{from.X + 6, from.Y})
	// Past the right edge: the columns scroll on.
	tt.MoveTo(Point{510, from.Y})
	for range 30 {
		tt.Advance(16 * time.Millisecond)
	}
	sx := tb.Rows.v.side.sx
	if sx <= 0 {
		t.Fatal("a drag past the right edge did not scroll sideways")
	}
	c := cells.Peek()
	if c.Anchor != "C1" || c.Cursor == "C1" || c.Cursor == "C2" {
		t.Errorf("the drag scrolled to %v and chose %+v", sx, c)
	}
	// Near the left edge of the columns that scroll, beside the frozen
	// one, it scrolls back.
	tt.MoveTo(Point{45, from.Y})
	for range 300 {
		tt.Advance(16 * time.Millisecond)
	}
	tt.Release(Point{45, from.Y})
	if got := tb.Rows.v.side.sx; got != 0 {
		t.Errorf("a drag near the left edge scrolled back to %v", got)
	}
	if c := cells.Peek(); c.Anchor != "C1" || c.Cursor != "C0" {
		t.Errorf("back at the start, the drag chose %+v", c)
	}
	// It stopped with the drag.
	tt.Advance(time.Second)
	if tt.Animating() || tt.FrameRequested() {
		t.Error("the drag's scrolling goes on")
	}
}
