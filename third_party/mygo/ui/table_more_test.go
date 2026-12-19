package ui

import (
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// Revealing a column scrolls the table as little as shows it in what the
// pinned columns leave, at the right right to left; one going back next
// to them is not left under them.
func TestCellSelectRevealsColumnsFrozen(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		rows, cells := NewSet[int](), NewSignal(ColumnRange{})
		cols := make([]TableColumn, 20)
		for j := range cols {
			cols[j] = TableColumn{Title: string(rune('A' + j)), Width: 100, Frozen: j < 2}
		}
		var tb *TableElement[int, int]
		tt := NewTester(func() {
			Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				tb = Table(ints(5), self, cols, func(row, col int) { Textf("r%dc%d", row, col) }).SelectMany(rows).CellSelect(cells)
			})
		}, 500, 300)
		away, back := KeyRight, KeyLeft
		if rtl {
			tt.SetDirection(RightToLeft)
			away, back = back, away
		}
		tt.Click("r1c0")
		list := tb.Rows.Bounds()
		// What the pinned two leave is 300 of the 500.
		from, to := list.X+200, list.X+list.W
		if rtl {
			from, to = list.X, list.X+list.W-200
		}
		inView := func(what string) {
			t.Helper()
			h := head(t, tt, cells.Peek().Cursor)
			if h.X < from || h.X+h.W > to {
				t.Fatalf("rtl %v, %s: cursor %q, its header at %v..%v, out of %v..%v", rtl, what, cells.Peek().Cursor, h.X, h.X+h.W, from, to)
			}
		}
		for range 12 {
			tt.Key(0, away)
		}
		if cells.Peek().Cursor != "M" {
			t.Fatalf("rtl %v: 12 keys from A: cursor %q", rtl, cells.Peek().Cursor)
		}
		inView("12 keys away")
		for range 10 {
			tt.Key(0, back)
		}
		if cells.Peek().Cursor != "C" {
			t.Fatalf("rtl %v: 10 keys back: cursor %q", rtl, cells.Peek().Cursor)
		}
		inView("10 keys back")
	}
}

// A table of files whose names edit in place: F2, or Return on macOS,
// edits the row chosen, Escape gives up, and a click on the name of the
// row chosen edits it once a double click is out of the question; the
// focus leaving keeps what was typed, and a double click activates.
func TestEditableTextInTable(t *testing.T) {
	names := []*Signal[string]{NewSignal("notes.txt"), NewSignal("photo.jpeg"), NewSignal("README")}
	sel := NewSignal(-1)
	var opened []int
	cols := []TableColumn{{Title: "Name"}, {Title: "Size", Width: 80}}
	var tb *TableElement[int, int]
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10)).Children(func() {
			tb = Table(ints(3), self, cols, func(row, col int) {
				if col == 0 {
					EditableText(names[row])
				} else {
					Text("1 KB")
				}
			}).Select(sel).OnActivate(func(i int) { opened = append(opened, i) })
		})
	}, 400, 300)
	rename := func() {
		if runtime.GOOS == "darwin" {
			tt.Key(0, KeyEnter)
		} else {
			tt.Key(0, KeyF2)
		}
	}
	tt.Click("photo.jpeg")
	rename()
	if len(opened) != 0 || editOfFocus(tt) == nil {
		t.Fatalf("the key editing the name: opened %v, editing %v", opened, editOfFocus(tt) != nil)
	}
	// The name before its extension is selected: typing replaces it.
	tt.Type("beach")
	tt.Key(0, KeyEnter)
	if names[1].Peek() != "beach.jpeg" || tt.e.focused != tb.Rows.id {
		t.Fatalf("renamed to %q, the table has the focus back %v", names[1].Peek(), tt.e.focused == tb.Rows.id)
	}
	// Escape goes back.
	tt.Key(0, KeyF2)
	tt.Type("gone")
	tt.Key(0, KeyEscape)
	if names[1].Peek() != "beach.jpeg" || !tt.HasText("beach.jpeg") {
		t.Errorf("Escape left %q", names[1].Peek())
	}
	// A click on the name of the row chosen edits it, once a double click
	// is out of the question; the focus leaving keeps what was typed.
	tt.Click("beach.jpeg")
	if editOfFocus(tt) != nil {
		t.Fatal("the click edited at once")
	}
	tt.Advance(renameDelay + 50*time.Millisecond)
	tt.Type("sea")
	tt.Click("notes.txt")
	if names[1].Peek() != "sea.jpeg" || sel.Peek() != 0 {
		t.Errorf("after a click elsewhere: %q, chose %d", names[1].Peek(), sel.Peek())
	}
	// A double click opens, and does not edit.
	r := textBox(tt, "notes.txt")
	tt.ClickCount(Point{r.X + 5, r.Y + 5}, 2)
	tt.Advance(renameDelay + 50*time.Millisecond)
	tt.Type("x")
	if !slices.Equal(opened, []int{0}) || names[0].Peek() != "notes.txt" {
		t.Errorf("a double click: opened %v, the name %q", opened, names[0].Peek())
	}
}

// CellMenu gives the cells a context menu over the whole cell, its padding
// too, told the item and the column; one filled with no items does not
// open.
func TestTableCellMenu(t *testing.T) {
	cols := []TableColumn{{Title: "A", Width: 100, Fixed: true}, {Title: "B", Width: 100, Fixed: true}}
	gotRow, gotCol := -1, -1
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Table(ints(4), self, cols, func(row, col int) { Textf("r%dc%d", row, col) }).
				CellMenu(func(m *Menu, row, col int) {
					gotRow, gotCol = row, col
					if col == 1 {
						m.Item("Open")
					}
				})
		})
	}, 400, 300)
	r := textBox(tt, "r2c1")
	tt.RightClickAt(Point{r.X + r.W + 20, r.Center().Y}) // past the text, in the cell
	if m := tt.Menu(); len(m) != 1 || m[0] != "Open" || gotRow != 2 || gotCol != 1 {
		t.Fatalf("right-click in r2c1 past its text: menu %q, row %d, col %d", m, gotRow, gotCol)
	}
	tt.CloseMenu()
	r = textBox(tt, "r1c0")
	tt.RightClickAt(Point{r.X + 2, r.Center().Y})
	if m := tt.Menu(); m != nil || gotRow != 1 || gotCol != 0 {
		t.Fatalf("a menu filled without items opened: %q (row %d, col %d)", m, gotRow, gotCol)
	}
}

// Without HeaderMenu a header has no menu; with it, the menu is filled
// for the column of the header, whatever its place.
func TestTableHeaderMenu(t *testing.T) {
	built, chosen := -1, -1
	menu := NewSignal(false)
	layout := NewSignalFunc(TableLayout{Order: []string{"Size", "Name", "Kind"}}, TableLayout.Equal)
	cols := []TableColumn{{Title: "Name"}, {Title: "Kind", Width: 100}, {Title: "Size", Width: 80}}
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Show(menu, func() {
				Table(ints(1), self, cols, func(row, col int) { Text("x") }).Columns(layout).
					HeaderMenu(func(m *Menu, col int) {
						built = col
						m.Item("Hide Column").OnClick(func() { chosen = col })
					})
			}, func() {
				Table(ints(1), self, cols, func(row, col int) { Text("x") }).Columns(layout)
			})
		})
	}, 500, 300)
	tt.RightClick("Kind")
	if m := tt.Menu(); m != nil {
		t.Fatalf("a menu without HeaderMenu: %q", m)
	}
	menu.Set(true)
	tt.Frame()
	// Kind shows third, and is the second of the columns.
	if s, k := head(t, tt, "Size"), head(t, tt, "Kind"); s.X > k.X {
		t.Fatalf("Size at %v, Kind at %v", s.X, k.X)
	}
	tt.RightClick("Kind")
	if m := tt.Menu(); len(m) != 1 || m[0] != "Hide Column" || built != 1 {
		t.Fatalf("the menu %q, filled for column %d", m, built)
	}
	if err := tt.ChooseMenuItem("Hide Column"); err != nil {
		t.Fatal(err)
	}
	if chosen != 1 {
		t.Errorf("chose the item for column %d", chosen)
	}
}

// The header past the columns has HeaderMenu's menu for column -1, which
// does not open when it has no items.
func TestTableHeaderMenuPastTheColumns(t *testing.T) {
	built := 0
	items := true
	cols := []TableColumn{{Title: "Name", Width: 120}, {Title: "Kind", Width: 100}}
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Table(ints(1), self, cols, func(row, col int) { Text("x") }).
				HeaderMenu(func(m *Menu, col int) {
					built = col
					if items {
						m.Item("Reset Columns")
					}
				})
		})
	}, 500, 300)
	kind := head(t, tt, "Kind")
	tt.RightClickAt(Point{450, kind.Center().Y})
	if m := tt.Menu(); len(m) != 1 || m[0] != "Reset Columns" || built != -1 {
		t.Fatalf("past the columns: the menu %q, filled for column %d", m, built)
	}
	tt.CloseMenu()
	items = false
	tt.RightClickAt(Point{450, kind.Center().Y})
	if m := tt.Menu(); m != nil {
		t.Fatalf("a menu without items opened: %q", m)
	}
	items = true
	tt.RightClick("Kind")
	if built != 1 {
		t.Fatalf("a column's header filled the menu for column %d", built)
	}
}

// Columns writes the layout once per gesture: a double click on an edge
// fits the column once, and not again when it fits; a drag that leaves
// a column where it was, and a click on a header that does not sort,
// write nothing.
func TestTableColumnsSavedOncePerGesture(t *testing.T) {
	layout := NewSignalFunc(TableLayout{}, TableLayout.Equal)
	saves := 0
	cols := []TableColumn{{Title: "Name"}, {Title: "Kind", Width: 100}, {Title: "Size", Width: 80}}
	tt, _ := tableOf(cols, []string{"a.txt"}, 500, func(tb *TableElement[int, int]) {
		tb.Columns(layout)
		Effect(func() {
			layout.Get()
			saves++
		})
	})
	expect := func(n int, what string) {
		t.Helper()
		if saves-1 != n {
			t.Fatalf("%s: saved %d times, want %d (%+v)", what, saves-1, n, layout.Peek())
		}
	}
	kind := head(t, tt, "Kind")
	y := kind.Center().Y
	edge := kind.X + kind.W - 2
	tt.ClickCount(Point{edge, y}, 1)
	tt.ClickCount(Point{edge, y}, 2)
	expect(1, "fitted")
	kind = head(t, tt, "Kind")
	edge = kind.X + kind.W - 2
	tt.ClickCount(Point{edge, y}, 1)
	tt.ClickCount(Point{edge, y}, 2)
	expect(1, "fitted again")
	// A drag that leaves the column where it was.
	dragX(tt, kind.X+20, y, -5, -10)
	if got := layout.Peek().Order; len(got) != 0 && got[1] != "Kind" {
		t.Fatalf("Kind moved: %q", got)
	}
	expect(1, "dragged in place")
	tt.Click("Size")
	expect(1, "clicked")
}

// Set with SortBy, Sort follows its first column, also as the app sets
// SortBy itself.
func TestTableSortFollowsSortBy(t *testing.T) {
	by := NewSignalFunc([]SortOrder(nil), nil)
	first := NewSignal(SortOrder{})
	cols := []TableColumn{{Title: "Name", Sortable: true}, {Title: "Kind", Width: 100, Sortable: true}}
	tt, _ := tableOf(cols, []string{"a.txt", "b.txt"}, 500, func(tb *TableElement[int, int]) { tb.SortBy(by).Sort(first) })
	tt.Click("Name")
	clickWith(tt, "Kind", Shift)
	if first.Peek() != (SortOrder{Column: "Name"}) || len(by.Peek()) != 2 {
		t.Fatalf("a click on Name, a Shift-click on Kind: SortBy %+v, Sort %+v", by.Peek(), first.Peek())
	}
	by.Set([]SortOrder{{Column: "Kind", Descending: true}})
	tt.Frame()
	if first.Peek() != (SortOrder{Column: "Kind", Descending: true}) {
		t.Errorf("SortBy set by the app: Sort %+v", first.Peek())
	}
}

// Frozen columns move like any other: the pinned run is the leading
// Frozen columns of the order the layout gives, and only a run from the
// first is pinned. Fixed ones stay where they are.
func TestTableFrozenArrangeAndGeometry(t *testing.T) {
	core := func(cols []TableColumn, lay TableLayout) *tableCore {
		return &tableCore{cols: cols, lay: lay, ordVer: -1, gVer: -1}
	}
	cols := []TableColumn{{Title: "A", Width: 50, Frozen: true}, {Title: "B", Width: 60, Frozen: true}, {Title: "C", Width: 70}, {Title: "D", Width: 80, Frozen: true}, {Title: "E", Width: 90}}
	c := core(cols, TableLayout{})
	if order := c.order(); !slices.Equal(order, []int{0, 1, 2, 3, 4}) {
		t.Errorf("order: %v", order)
	}
	g := c.geom(350)
	if c.frozenN != 2 || c.frozenW != 110 || g.x[2] != 110 || g.x[4]+g.w[4] != 350 {
		t.Errorf("geometry: starts %v, %d frozen, %v wide", g.x, c.frozenN, c.frozenW)
	}
	// Moved: D takes the first place, then B, A; C and E follow.
	c = core(cols, TableLayout{Order: []string{"D", "B", "A", "E", "C"}})
	if order := c.order(); !slices.Equal(order, []int{3, 1, 0, 4, 2}) {
		t.Errorf("order after the move: %v", order)
	}
	if g := c.geom(350); c.frozenN != 3 || c.frozenW != 190 || g.x[3] != 190 {
		t.Errorf("pinned run after the move: starts %v, %d frozen, %v wide", g.x, c.frozenN, c.frozenW)
	}
	// An unfrozen column first pins nothing, and a Frozen one after it
	// scrolls.
	c = core(cols, TableLayout{Order: []string{"C", "A", "B", "D", "E"}})
	if c.order(); c.frozenN != 0 || c.frozenW != 0 {
		t.Errorf("an unfrozen first column: %d frozen, %v wide", c.frozenN, c.frozenW)
	}
	// A Fixed column stays where it is, Frozen or not.
	fixed := []TableColumn{{Title: "A", Width: 50, Fixed: true, Frozen: true}, {Title: "B", Width: 60, Frozen: true}, {Title: "C", Width: 70}}
	if order := core(fixed, TableLayout{Order: []string{"C", "B", "A"}}).order(); !slices.Equal(order, []int{0, 2, 1}) {
		t.Errorf("a fixed column moved: %v", order)
	}
	// One sharing the room left cannot pin, nor can a column after it.
	flex := []TableColumn{{Title: "A", Frozen: true}, {Title: "B", Width: 60, Frozen: true}}
	if c = core(flex, TableLayout{}); c.order() != nil && c.frozenN != 0 {
		t.Errorf("a frozen column sharing the room left: %d frozen", c.frozenN)
	}
}

// A pinned header follows the pointer as the others do as it is moved,
// scrolled or not.
func TestTableFrozenHeaderFollowsThePointer(t *testing.T) {
	for _, scrolled := range []bool{false, true} {
		cols := []TableColumn{{Title: "A", Width: 100, Frozen: true}, {Title: "B", Width: 100, Frozen: true}, {Title: "C", Width: 100}, {Title: "D", Width: 300}, {Title: "E", Width: 300}}
		tt, _ := tableOf(cols, []string{"a.txt"}, 500, nil)
		if scrolled {
			tt.Scroll(Point{300, 150}, 150, 0)
		}
		b := head(t, tt, "B")
		y, x := b.Center().Y, b.X+20
		tt.Press(Point{x, y}, 0)
		for _, d := range []float32{5, 20, 40} {
			tt.MoveTo(Point{x + d, y})
		}
		if got := head(t, tt, "B"); got.X != b.X+40 {
			t.Errorf("scrolled %v: B at %v after a 40 DIP drag from %v, want %v", scrolled, got.X, b.X, b.X+40)
		}
		tt.Release(Point{x + 40, y})
	}
}

// The columns that scroll do not show under the pinned ones, their
// headers either, hovered or not, nor do the pinned cells cover the
// rounded corners of a chosen row.
func TestTableFrozenCoversWhatScrolls(t *testing.T) {
	red := style.RGB(255, 0, 0)
	cols := []TableColumn{{Title: "A", Width: 100, Frozen: true, Sortable: true}, {Title: "B", Width: 400}, {Title: "C", Width: 400}}
	sel := NewSignal(1)
	theme := *LightTheme()
	theme.SurfaceHover = style.RGBA(0, 0, 0, 0.1)
	var tb *TableElement[int, int]
	tt := NewTester(func() {
		cur().SetTheme(&theme)
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			tb = Table(ints(3), self, cols, func(row, col int) {
				if col == 0 {
					Text("x")
					return
				}
				Box().Style(style.Width(style.Fill), style.Height(20), style.Background(red))
			}).Select(sel).RoundRows().Sort(NewSignal(SortOrder{}))
		})
	}, 300, 200)
	tt.Scroll(Point{200, 100}, 250, 0)
	a := head(t, tt, "A")
	tt.MoveTo(a.Center())
	img := tt.Image()
	isRed := func(x, y int) bool {
		c := img.RGBAAt(x, y)
		return c.R > 200 && c.G < 80 && c.B < 80
	}
	r1, _ := rowBox(tb.Rows, 1)
	for x := int(a.X) + 1; x < int(a.X+a.W)-1; x++ {
		for _, y := range []int{int(r1.Y + r1.H/2), int(a.Center().Y)} {
			if isRed(x, y) {
				t.Fatalf("a column that scrolls shows under the pinned one at %d, %d", x, y)
			}
		}
	}
	// The chosen row's start corner is rounded: the pinned cell paints no
	// square over it.
	c := img.RGBAAt(int(r1.X), int(r1.Y))
	accent := theme.Accent
	if c.R == accent.R && c.G == accent.G && c.B == accent.B {
		t.Errorf("the chosen row's start corner is square: %v", c)
	}
}

// Without VirtualColumns, the focus moving among a table's cells makes,
// lays out and binds nothing of the table.
func TestTableFocusInCellsCostsNothing(t *testing.T) {
	cols := []TableColumn{{Title: "A", Width: 100}, {Title: "B", Width: 100}}
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Table(ints(3), self, cols, func(row, col int) {
				Box().Label("cell r" + strconv.Itoa(row) + "c" + strconv.Itoa(col)).Focusable().Children(func() {
					Text("r" + strconv.Itoa(row) + "c" + strconv.Itoa(col))
				})
			})
		})
	}, 400, 300)
	tt.Click("r0c0")
	before := tt.Stats()
	tt.Click("r2c1")
	after := tt.Stats()
	if !tt.Focused("r2c1") {
		t.Fatal("the cell did not take the focus")
	}
	if after.Made != before.Made || after.Arranged != before.Arranged {
		t.Errorf("the focus moving made %d nodes and laid out %d", after.Made-before.Made, after.Arranged-before.Arranged)
	}
}

// The cursor's column is kept made out of view (VirtualColumns), for the
// keys to move from its cell.
func TestTableVirtualColumnsKeepTheCursorColumn(t *testing.T) {
	s := cellTable(8, 30, 100, func(tb *TableElement[int, int]) { tb.VirtualColumns() })
	tt := s.tt
	tt.Click("r1c2")
	tt.Scroll(Point{200, 150}, 1500, 0)
	if !tt.HasText("r1c18") {
		t.Fatalf("the table did not scroll: texts %q", tt.Texts())
	}
	if !tt.HasText("r1c2") {
		t.Fatalf("the cell of the cursor %q, scrolled out of view, is gone", s.cells.Peek().Cursor)
	}
	tt.Key(0, KeyRight)
	if c := s.cells.Peek().Cursor; c != "C" {
		t.Errorf("Right from B, out of view, went to %q", c)
	}
}

// The column a drag over the cells started in is kept made, for the drag
// to go on from it as the table scrolls away.
func TestTableVirtualColumnsKeepTheDragColumn(t *testing.T) {
	s := cellTable(8, 30, 100, func(tb *TableElement[int, int]) { tb.VirtualColumns() })
	tt := s.tt
	from, to := textBox(tt, "r1c2").Center(), textBox(tt, "r1c3")
	tt.Press(from, 0)
	tt.MoveTo(Point{from.X + 6, from.Y})
	// The pointer moves the cursor on, to the column under it.
	tt.MoveTo(Point{to.X + 60, from.Y})
	if c := s.cells.Peek(); !s.tb.Rows.DragSelecting() || c.Anchor != "B" || c.Cursor == "B" {
		t.Fatalf("the drag is not on, or the cursor did not leave its column: %v, %+v", s.tb.Rows.DragSelecting(), c)
	}
	tt.Scroll(Point{200, 150}, 1500, 0)
	if !tt.HasText("r1c18") {
		t.Fatalf("the table did not scroll: texts %q", tt.Texts())
	}
	if !tt.HasText("r1c2") {
		t.Fatal("the column the drag started in, scrolled out of view, is gone")
	}
	tt.Release(Point{to.X + 60, from.Y})
}

// focusTable shows a table of 60 columns, 100 wide, making only those in
// view, whose cell in row 1 and column 1, in a column of title col1, holds
// a focusable box showing name; it counts the cells made by column.
func focusTable(col1, name string, made map[int]int) *Tester {
	cols := make([]TableColumn, 60)
	for j := range cols {
		cols[j] = TableColumn{Title: "H" + strconv.Itoa(j), Width: 100}
	}
	cols[1].Title = col1
	return NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Table(ints(5), self, cols, func(row, col int) {
				made[col]++
				if row == 1 && col == 1 {
					Box().Label(name).Focusable().Children(func() { Text(name) })
					return
				}
				Text("r" + strconv.Itoa(row) + "c" + strconv.Itoa(col))
			}).VirtualColumns()
		})
	}, 400, 300)
}

// A List keeps the row holding the focus made as it scrolls out of view,
// and VirtualColumns the column: a cell holding the keyboard keeps it. It
// lets the column go once the keyboard is elsewhere.
func TestTableVirtualColumnsKeepTheFocusedColumn(t *testing.T) {
	made := map[int]int{}
	tt := focusTable("H1", "editor", made)
	tt.Click("editor")
	tt.Scroll(Point{200, 150}, 3000, 0)
	if !tt.HasText("r1c30") || !tt.HasText("editor") || !tt.Focused("editor") {
		t.Fatalf("the column holding the focus, scrolled out of view, is gone: texts %q", tt.Texts())
	}
	// The keyboard goes to a cell in view, and the column goes with it.
	tt.Click("r1c30")
	tt.Scroll(Point{200, 150}, 10, 0)
	if tt.HasText("editor") {
		t.Error("the column is kept made once the keyboard left it")
	}
}

// A column with no title or ID, a checkbox column say, is kept made while
// it holds the keyboard as the others are.
func TestTableVirtualColumnsKeepTheFocusedUntitledColumn(t *testing.T) {
	tt := focusTable("", "check", map[int]int{})
	tt.Click("check")
	tt.Scroll(Point{200, 150}, 3000, 0)
	if !tt.HasText("check") {
		t.Fatal("the untitled column holding the focus, scrolled out of view, is gone")
	}
}

// Right to left, the columns made follow the scroll as left to right: the
// columns from the start, at the right, then the others as it scrolls,
// counted from the start.
func TestTableVirtualColumnsRightToLeft(t *testing.T) {
	made := map[int]int{}
	tt, _ := wideTable(100, 100, 0, true, made)
	tt.SetDirection(RightToLeft)
	if cols := madeColumns(made); cols[0] != 0 || cols[len(cols)-1] > 9 {
		t.Errorf("at the start: made columns %v", cols)
	}
	tt.Scroll(Point{250, 150}, -3000, 0) // right to left, the start is on the right
	var shown []int
	for j := range 100 {
		if tt.HasExactText("r1c" + strconv.Itoa(j)) {
			shown = append(shown, j)
		}
	}
	if len(shown) == 0 || shown[0] < 20 || shown[len(shown)-1] > 40 || len(shown) > 12 {
		t.Errorf("scrolled to 3000: columns made %v", shown)
	}
	// One in view shows where its header is.
	j := shown[len(shown)/2]
	if c, h := textBox(tt, "r1c"+strconv.Itoa(j)), head(t, tt, "H"+strconv.Itoa(j)); c.X+c.W > h.X+h.W || c.X < h.X {
		t.Errorf("r1c%d at %v, its header at %v", j, c, h)
	}
}

// A cell that stays in view as the table scrolls sideways is the same
// element, keeping its state.
func TestTableVirtualColumnsKeepTheCellsInView(t *testing.T) {
	tt, _ := wideTable(60, 100, 0, true, nil)
	tt.Scroll(Point{250, 150}, 1500, 0)
	before := tt.find("r0c17")
	tt.Scroll(Point{250, 150}, 200, 0)
	if after := tt.find("r0c17"); before == 0 || after != before {
		t.Errorf("r0c17 was %d, is %d", before, after)
	}
}
