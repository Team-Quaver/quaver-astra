package ui

import (
	"slices"
	"strconv"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// tableOf shows a table of names: name, kind and size, in a window w wide,
// with what opts gives the table.
func tableOf(cols []TableColumn, names []string, w float32, opts func(tb *TableElement[int, int])) (*Tester, **TableElement[int, int]) {
	var tb *TableElement[int, int]
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10)).Children(func() {
			tb = Table(ints(len(names)), self, cols, func(row, col int) {
				switch col {
				case 0:
					Text(names[row])
				case 1:
					Text("Document")
				case 2:
					Textf("%d KB", row+1)
				}
			})
			if opts != nil {
				opts(tb)
			}
		})
	}, w, 300)
	return tt, &tb
}

// head returns the box of a column's header.
func head(t *testing.T, tt *Tester, title string) Rect {
	t.Helper()
	b := accessNode(t, tt.accessTree(), RoleColumnHeader, title).Bounds
	return Rect{float32(b.X), float32(b.Y), float32(b.W), float32(b.H)}
}

// dragX presses at (x, y), moves by each of ds in turn, and lets go at
// the last.
func dragX(tt *Tester, x, y float32, ds ...float32) {
	tt.Press(Point{x, y}, 0)
	for _, d := range ds {
		tt.MoveTo(Point{x + d, y})
	}
	tt.Release(Point{x + ds[len(ds)-1], y})
}

func TestTableResize(t *testing.T) {
	layout := NewSignalFunc(TableLayout{}, TableLayout.Equal)
	cols := []TableColumn{{Title: "Name"}, {Title: "Kind", Width: 100, MinWidth: 60}, {Title: "Size", Width: 80, Fixed: true}}
	tt, _ := tableOf(cols, []string{"a.txt", "a much longer name.txt"}, 500, func(tb *TableElement[int, int]) { tb.Columns(layout) })
	kind := head(t, tt, "Kind")
	y := kind.Y + kind.H/2
	// Dragging the end edge of Kind's header.
	edge := kind.X + kind.W - 2
	dragX(tt, edge, y, 10, 30)
	if w, h := layout.Peek().Widths["Kind"], head(t, tt, "Kind"); w != 130 || h.W != 130 || h.X+h.W-2 != edge+30 {
		t.Fatalf("dragged 30 DIPs wider: %v, the header %v", w, h)
	}
	// The column before it, sharing the room left, kept its width, for the
	// edge to follow the pointer: the table's, less the others' and the
	// scroll bar's room after them.
	if w := layout.Peek().Widths["Name"]; w != 300-(ScrollbarStyle{}).Resolve(tt.e.theme).TrackWidth {
		t.Errorf("Name took %v", w)
	}
	// No narrower than its least.
	edge += 30
	dragX(tt, edge, y, -10, -130)
	if w := head(t, tt, "Kind").W; w != 60 {
		t.Errorf("dragged narrower than its least: %v", w)
	}
	// A double click fits it to its cells, and the cells follow.
	kind = head(t, tt, "Kind")
	edge = kind.X + kind.W - 2
	tt.ClickCount(Point{edge, y}, 1)
	tt.ClickCount(Point{edge, y}, 2)
	doc, _ := tt.Find("Document")
	if w := head(t, tt, "Kind").W; w < doc.W+20 || w > doc.W+21 {
		t.Errorf("fitted to %v for a text of %v", w, doc.W)
	}
	if doc2, _ := tt.Find("Document"); doc2.X != head(t, tt, "Kind").X+10 {
		t.Errorf("the cell at %v, not under its header", doc2.X)
	}
	// A fixed column has no edge to drag.
	size := head(t, tt, "Size")
	dragX(tt, size.X+size.W-1, y, 20, 40)
	if w := head(t, tt, "Size").W; w != 80 {
		t.Errorf("a fixed column resized to %v", w)
	}
}

func TestTableReorder(t *testing.T) {
	sort := NewSignal(SortOrder{})
	layout := NewSignalFunc(TableLayout{}, TableLayout.Equal)
	cols := []TableColumn{{Title: "Name", Fixed: true}, {Title: "Kind", Width: 100, Sortable: true}, {Title: "Size", Width: 80}}
	tt, _ := tableOf(cols, []string{"a.txt"}, 500, func(tb *TableElement[int, int]) { tb.Sort(sort).Columns(layout) })
	kind := head(t, tt, "Kind")
	y := kind.Y + kind.H/2
	// Kind dragged past the middle of Size.
	dragX(tt, kind.X+20, y, 5, 20, 50, 60)
	if got := layout.Peek().Order; !slices.Equal(got, []string{"Name", "Size", "Kind"}) {
		t.Fatalf("the order: %q", got)
	}
	if sort.Peek().Column != "" {
		t.Errorf("dragging the header sorted by %q", sort.Peek().Column)
	}
	kind, size := head(t, tt, "Kind"), head(t, tt, "Size")
	doc, _ := tt.Find("Document")
	if !(size.X < kind.X) || doc.X != kind.X+10 {
		t.Errorf("Size at %v, Kind at %v, its cell at %v", size.X, kind.X, doc.X)
	}
	// Assistive technology reads them in their new order.
	var order []string
	for _, n := range tt.accessTree().Nodes {
		if n.Role == RoleColumnHeader {
			order = append(order, n.Label)
		}
	}
	if !slices.Equal(order, []string{"Name", "Size", "Kind"}) {
		t.Errorf("the headers read %q", order)
	}
	// Name is fixed: it neither moves nor lets others past it.
	dragX(tt, size.X+10, y, -5, -40, -100, -200)
	if got := layout.Peek().Order; got[0] != "Name" {
		t.Errorf("moved past a fixed column: %q", got)
	}
	// Back, and a click on Kind sorts.
	kind = head(t, tt, "Kind")
	dragX(tt, kind.X+20, y, -5, -20, -60)
	if got := layout.Peek().Order; !slices.Equal(got, []string{"Name", "Kind", "Size"}) {
		t.Errorf("Kind let go past the middle of Size: %q", got)
	}
	tt.Click("Kind")
	if sort.Peek().Column != "Kind" {
		t.Errorf("a click on Kind sorted by %q", sort.Peek().Column)
	}
}

// Columns writes the layout once the user lets go, when it is new, and
// once a column fits its cells, not as the pointer moves; a layout the
// app gives moves and resizes the columns.
func TestTableColumnsSaved(t *testing.T) {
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
	y := kind.Y + kind.H/2
	edge := kind.X + kind.W - 2
	tt.Press(Point{edge, y}, 0)
	tt.MoveTo(Point{edge + 10, y})
	tt.MoveTo(Point{edge + 30, y})
	expect(0, "resizing, held")
	tt.Release(Point{edge + 30, y})
	expect(1, "resized")
	// A press on the edge that comes back where it started changes nothing.
	edge += 30
	dragX(tt, edge, y, 20, 0)
	expect(1, "resized and back")
	// Moving Kind past Size: saved on release only.
	kind = head(t, tt, "Kind")
	x := kind.X + 20
	tt.Press(Point{x, y}, 0)
	for _, d := range []float32{5, 20, 80, 90} {
		tt.MoveTo(Point{x + d, y})
	}
	expect(1, "moving, held")
	tt.Release(Point{x + 90, y})
	expect(2, "moved")
	if got := layout.Peek().Order; !slices.Equal(got, []string{"Name", "Size", "Kind"}) {
		t.Fatalf("the order saved: %q", got)
	}
	// A layout the app restores.
	layout.Set(TableLayout{Order: []string{"Size", "Kind", "Name"}, Widths: map[string]float32{"Kind": 150}})
	tt.Frame()
	if s, k, n := head(t, tt, "Size"), head(t, tt, "Kind"), head(t, tt, "Name"); !(s.X < k.X && k.X < n.X) || k.W != 150 {
		t.Errorf("restored: Size %v, Kind %v, Name %v", s, k, n)
	}
}

// A column dragged past several others stays the one dragged: its header
// keeps the press as the others move aside.
func TestTableReorderFar(t *testing.T) {
	layout := NewSignalFunc(TableLayout{}, TableLayout.Equal)
	cols := []TableColumn{{Title: "Name"}, {Title: "Kind", Width: 80}, {Title: "Size", Width: 80}, {Title: "Date", Width: 80}}
	tt, _ := tableOf(cols, []string{"a.txt"}, 600, func(tb *TableElement[int, int]) { tb.Columns(layout) })
	kind := head(t, tt, "Kind")
	var ds []float32
	for d := float32(5); d <= 180; d += 15 {
		ds = append(ds, d)
	}
	dragX(tt, kind.X+20, kind.Y+kind.H/2, ds...)
	if got := layout.Peek().Order; !slices.Equal(got, []string{"Name", "Size", "Date", "Kind"}) {
		t.Fatalf("the order after dragging Kind past Size and Date: %q", got)
	}
}

// The last column sharing the room left ends at the table's end: its
// header has no edge, as AppKit's. A last column with a width keeps its.
func TestTableLastColumnEdge(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		layout := NewSignalFunc(TableLayout{}, TableLayout.Equal)
		cols := []TableColumn{{Title: "Name", Width: 150}, {Title: "Kind", Width: 100}, {Title: "Size"}}
		tt, _ := tableOf(cols, []string{"a.txt"}, 500, func(tb *TableElement[int, int]) { tb.Columns(layout) })
		if rtl {
			tt.SetDirection(RightToLeft)
		}
		// edge reports whether the end of a column's header resizes it.
		edge := func(title string) bool {
			t.Helper()
			h := head(t, tt, title)
			x, y, dx := h.X+h.W-2, h.Y+h.H/2, float32(-30)
			if rtl {
				x, dx = h.X+2, 30
			}
			tt.MoveTo(Point{x, y})
			cursor := tt.Cursor() == style.CursorResizeColumn
			before := h.W
			dragX(tt, x, y, dx/2, dx)
			after := head(t, tt, title).W
			if cursor != (after != before) {
				t.Errorf("rtl %v, %s: the resize pointer %v, but dragged from %v to %v", rtl, title, cursor, before, after)
			}
			return cursor
		}
		if edge("Size") {
			t.Errorf("rtl %v: the last column, sharing the room left, has an edge", rtl)
		}
		if _, ok := layout.Peek().Widths["Size"]; ok {
			t.Errorf("rtl %v: the last column took a width: %v", rtl, layout.Peek().Widths)
		}
		if !edge("Kind") {
			t.Errorf("rtl %v: a column with a width before it has no edge", rtl)
		}
		// Moved before the others, it has its edge back, and the last one,
		// with a width, keeps its own.
		layout.Set(TableLayout{Order: []string{"Size", "Name", "Kind"}, Widths: layout.Peek().Widths})
		tt.Frame()
		if !edge("Size") {
			t.Errorf("rtl %v: moved first, Size has no edge", rtl)
		}
		if !edge("Kind") {
			t.Errorf("rtl %v: the last column, Kind, with a width, has no edge", rtl)
		}
	}
}

func TestTableScrollsSideways(t *testing.T) {
	cols := []TableColumn{{Title: "Name", Width: 200}, {Title: "Kind", Width: 200}, {Title: "Size", Width: 200}}
	names := make([]string, 50)
	for i := range names {
		names[i] = "file"
	}
	tt, tb := tableOf(cols, names, 400, nil)
	if size := head(t, tt, "Size"); size.X < 390 {
		t.Fatalf("the third column of 200 shows at %v in a table 380 wide", size.X)
	}
	tt.Scroll(Point{200, 150}, 300, 0)
	size := head(t, tt, "Size")
	cell, _ := tt.Find("1 KB")
	if size.X > 300 || cell.X != size.X+10 {
		t.Errorf("scrolled sideways: the header at %v, the text of its cell at %v", size.X, cell.X)
	}
	// Down still moves the rows, and the header stays.
	before := size.Y
	tt.Scroll(Point{200, 150}, 0, 300)
	if first, _ := (*tb).Rows.Visible(); head(t, tt, "Size").Y != before || first == 0 {
		t.Errorf("scrolled down: the header at %v (was %v), first row %d", head(t, tt, "Size").Y, before, first)
	}
	// Right to left, the columns start at the right, and the header and
	// the cells scroll together.
	tt.Scroll(Point{200, 150}, -1000, 0)
	tt.SetDirection(RightToLeft)
	tt.Frame()
	if name := head(t, tt, "Name"); name.X+name.W != 390 {
		t.Errorf("right to left, Name at %v", name)
	}
	tt.Scroll(Point{200, 150}, -300, 0)
	size = head(t, tt, "Size")
	first, _ := (*tb).Rows.Visible()
	cell = textBox(tt, strconv.Itoa(first+1)+" KB")
	// The scroll bar's room is after the last column, on the left.
	if room := (ScrollbarStyle{}).Resolve(tt.e.theme).TrackWidth; size.X != 10+room || cell.X+cell.W != size.X+size.W-10 {
		t.Errorf("right to left, scrolled: Size at %v, its cell at %v", size, cell)
	}
}

func TestTableHeaderCell(t *testing.T) {
	// The columns as wide as their titles and their marks in any font.
	cols := []TableColumn{{Title: "Name"}, {Title: "Kind", Width: 160}, {Title: "Size", Width: 160}}
	clicked := -1
	tt, _ := tableOf(cols, []string{"a.txt"}, 500, func(tb *TableElement[int, int]) {
		tb.HeaderCell(func(cell Element, col int) {
			Button("mark " + strconv.Itoa(col)).OnClick(func() { clicked = col })
		})
	})
	if !tt.HasText("mark 0") || !tt.HasText("mark 2") {
		t.Fatalf("marks: %q", tt.Texts())
	}
	name, mark := textBox(tt, "Name"), textBox(tt, "mark 0")
	if mark.X < name.X+name.W || mark.Y > name.Y+name.H {
		t.Errorf("the mark at %+v, not after the title at %+v", mark, name)
	}
	tt.Click("mark 2")
	if clicked != 2 {
		t.Errorf("clicked %d", clicked)
	}
}

// Rows are 32 high, and with RowHeight that high, a short one as a tall
// one would be; the header keeps its height.
func TestTableRowHeight(t *testing.T) {
	names := []string{"a.txt", "b.txt", "c.txt"}
	cols := []TableColumn{{Title: "Name"}, {Title: "Size", Width: 80, Align: style.End}}
	tt, tb := tableOf(cols, names, 500, nil)
	r0, _ := rowBox((*tb).Rows, 0)
	if r0.H != 32 {
		t.Fatalf("a row by default is %v high, want 32", r0.H)
	}
	if h := head(t, tt, "Name"); h.H != 32 {
		t.Errorf("the header is %v high", h.H)
	}
	for _, h := range []float32{22, 0} {
		_, tb = tableOf(cols, names, 500, func(tb *TableElement[int, int]) { tb.RowHeight(h) })
		want := h
		if h == 0 {
			want = 32 // measured: as high as the header at least
		}
		for i := range names {
			r, _ := rowBox((*tb).Rows, i)
			if r.H != want {
				t.Errorf("RowHeight(%v): row %d is %v high, want %v", h, i, r.H, want)
			}
			if r.Y != r0.Y+float32(i)*want {
				t.Errorf("RowHeight(%v): row %d starts at %v", h, i, r.Y)
			}
		}
	}
}

// RoundRows rounds the rows' corners.
func TestTableRoundRows(t *testing.T) {
	sel := NewSignal(1)
	tt, tb := tableOf([]TableColumn{{Title: "Name"}}, []string{"a", "b"}, 300, func(tb *TableElement[int, int]) { tb.Select(sel).RoundRows() })
	if st := tt.e.style(nodeOfRow((*tb).Rows, 1)); st.Radius != 6 {
		t.Errorf("a chosen row's corners: %v", st.Radius)
	}
}

// Header makes the rows of items heading sections span the columns.
func TestTableSections(t *testing.T) {
	names := []string{"Today", "a.txt", "b.txt", "Yesterday", "c.txt"}
	sel := NewSignal(1)
	cols := []TableColumn{{Title: "Name"}, {Title: "Kind", Width: 100}}
	tt, _ := tableOf(cols, names, 400, func(tb *TableElement[int, int]) {
		tb.Select(sel).Header(func(i int) bool { return names[i] == "Today" || names[i] == "Yesterday" })
	})
	today, _ := tt.Find("Today")
	if docs := 0; true {
		for _, s := range tt.Texts() {
			if s == "Document" {
				docs++
			}
		}
		if docs != 3 {
			t.Errorf("%d cells of Kind, want 3: the headers span the columns", docs)
		}
	}
	if today.X != 20 {
		t.Errorf("Today at %v", today)
	}
	tt.Click("a.txt")
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	if sel.Peek() != 4 {
		t.Errorf("Down twice from a.txt chose %d, past the header, want 4", sel.Peek())
	}
}

// wideTable shows a table of 20 rows and count columns of width wide, the
// first frozen of them Frozen, whose cell r2c5 is row 2's in column 5, and
// counts the cells made, by column.
func wideTable(count int, width float32, frozen int, virtual bool, made map[int]int) (*Tester, **TableElement[int, int]) {
	cols := make([]TableColumn, count)
	for j := range cols {
		cols[j] = TableColumn{Title: "H" + strconv.Itoa(j), Width: width, Frozen: j < frozen}
	}
	var tb *TableElement[int, int]
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			tb = Table(ints(20), self, cols, func(row, col int) {
				if made != nil {
					made[col]++
				}
				Text("r" + strconv.Itoa(row) + "c" + strconv.Itoa(col))
			}).Label("Sheet")
			if virtual {
				tb.VirtualColumns()
			}
		})
	}, 500, 300)
	return tt, &tb
}

// madeColumns returns the columns of the cells made, in order.
func madeColumns(made map[int]int) []int {
	var cols []int
	for j := range made {
		cols = append(cols, j)
	}
	slices.Sort(cols)
	return cols
}

func TestTableVirtualColumnsMakesThoseInView(t *testing.T) {
	for _, virtual := range []bool{false, true} {
		made := map[int]int{}
		wideTable(100, 100, 0, virtual, made)
		cols := madeColumns(made)
		switch {
		case !virtual && len(cols) != 100:
			t.Errorf("off: made %d columns, want all", len(cols))
		case virtual && (cols[0] != 0 || cols[len(cols)-1] > 9 || len(cols) < 5):
			t.Errorf("on, at the start: made columns %v", cols)
		}
	}
}

// The columns in view are those made as the table scrolls, and the
// headers and the cells stay as aligned as with every column made.
func TestTableVirtualColumnsScrolls(t *testing.T) {
	made := map[int]int{}
	tt, tb := wideTable(100, 100, 0, true, made)
	ref, rtb := wideTable(100, 100, 0, false, nil)
	for _, dx := range []float32{3000, 300, -1000, 6000, 20000, -20000} {
		tt.Scroll(Point{250, 150}, dx, 0)
		ref.Scroll(Point{250, 150}, dx, 0)
		if (*tb).Rows.ScrollX() != (*rtb).Rows.ScrollX() {
			t.Fatalf("scrolled by %v: at %v, want %v", dx, (*tb).Rows.ScrollX(), (*rtb).Rows.ScrollX())
		}
		x := int((*tb).Rows.ScrollX() / 100)
		for _, j := range []int{x, x + 1, x + 2} {
			name := "r2c" + strconv.Itoa(j)
			got, ok := tt.Find(name)
			want, wok := ref.Find(name)
			if !ok || !wok || got != want {
				t.Fatalf("scrolled by %v: %s at %v (%v), want %v (%v)", dx, name, got, ok, want, wok)
			}
			if h := head(t, tt, "H"+strconv.Itoa(j)); got.X != h.X+10 {
				t.Errorf("scrolled by %v: %s at %v, its header at %v", dx, name, got.X, h.X)
			}
		}
	}
	// Not all of them: the columns far from view are not made.
	clear(made)
	tt.Scroll(Point{250, 150}, -1e6, 0)
	tt.Scroll(Point{250, 150}, 5000, 0)
	if cols := madeColumns(made); len(cols) > 12 {
		t.Errorf("scrolled far: made %v", cols)
	}
	// Only the cells in view are in the window: as many as at the start.
	if n := len(tt.Texts()); n > 400 {
		t.Errorf("%d texts in the window", n)
	}
}

// A table made wider, still narrower than its columns, makes those that
// come into view.
func TestTableVirtualColumnsWidened(t *testing.T) {
	for _, frozen := range []int{0, 1} {
		tt, _ := wideTable(100, 100, frozen, true, nil)
		tt.Resize(1500, 300)
		for _, name := range []string{"r0c0", "r0c14", "r5c14"} {
			if !tt.HasExactText(name) {
				t.Errorf("%d frozen: %s is not made", frozen, name)
			}
		}
		tt.Resize(500, 300)
		if tt.HasExactText("r0c14") {
			t.Errorf("%d frozen: r0c14 stays made, far from view", frozen)
		}
	}
}

// A column sharing the room left cannot be placed without the others:
// every column is made then.
func TestTableVirtualColumnsNeedsWidths(t *testing.T) {
	made := map[int]int{}
	cols := []TableColumn{{Title: "A"}, {Title: "B", Width: 300}, {Title: "C", Width: 300}, {Title: "D", Width: 300}}
	NewTester(func() {
		Table(ints(3), self, cols, func(row, col int) {
			made[col]++
			Text("x")
		}).VirtualColumns()
	}, 400, 300)
	if cols := madeColumns(made); len(cols) != 4 {
		t.Errorf("with a flexible column: made %v", cols)
	}
}

// A table making only the columns in view tells assistive technology how
// many it has and which place each cell and header has among them, for
// the cells to be paired with their headers; its headers are all made.
func TestTableVirtualColumnsAccess(t *testing.T) {
	tt, _ := wideTable(60, 100, 0, true, nil)
	tt.Scroll(Point{250, 150}, 3000, 0)
	tree := tt.accessTree()
	if table := accessNode(t, tree, RoleTable, "Sheet"); table.ColCount != 60 {
		t.Errorf("the table says %d columns, want all 60", table.ColCount)
	}
	for _, j := range []int{0, 50, 59} {
		accessNode(t, tree, RoleColumnHeader, "H"+strconv.Itoa(j))
	}
	h := accessNode(t, tree, RoleColumnHeader, "H31")
	if h.ColIndex != 32 {
		t.Errorf("H31 is column %d, want 32", h.ColIndex)
	}
	under := 0
	for _, a := range tree.Nodes {
		if a.Role == RoleCell && a.Bounds.X == h.Bounds.X {
			under++
			if a.ColIndex != h.ColIndex {
				t.Errorf("a cell under H31 is column %d, want %d", a.ColIndex, h.ColIndex)
			}
		}
	}
	if under == 0 {
		t.Error("no cell under H31 in the tree")
	}
}

// Frozen columns stay at the table's start as the others scroll beside
// them: their headers and their cells keep their places, and what scrolls
// does not show over them.
func TestTableFrozenColumns(t *testing.T) {
	for _, virtual := range []bool{false, true} {
		tt, tb := wideTable(40, 100, 2, virtual, nil)
		h0, h1 := head(t, tt, "H0"), head(t, tt, "H1")
		c0, _ := tt.Find("r3c0")
		c1, _ := tt.Find("r3c1")
		tt.Scroll(Point{250, 150}, 1050, 0)
		if got := head(t, tt, "H0"); got != h0 {
			t.Errorf("virtual %v: H0 moved from %v to %v", virtual, h0, got)
		}
		if got := head(t, tt, "H1"); got != h1 {
			t.Errorf("virtual %v: H1 moved from %v to %v", virtual, h1, got)
		}
		if got, _ := tt.Find("r3c0"); got != c0 {
			t.Errorf("virtual %v: r3c0 moved from %v to %v", virtual, c0, got)
		}
		if got, _ := tt.Find("r3c1"); got != c1 {
			t.Errorf("virtual %v: r3c1 moved from %v to %v", virtual, c1, got)
		}
		if x := (*tb).Rows.ScrollX(); x != 1050 {
			t.Fatalf("virtual %v: scrolled to %v", virtual, x)
		}
		// The others went by as far as the table scrolled, header and cell.
		h12 := head(t, tt, "H12")
		if cell, ok := tt.Find("r3c12"); !ok || cell.X != h12.X+10 || h12.X != h0.X-1050+1200 {
			t.Errorf("virtual %v: H12 at %v, r3c12 at %v (%v)", virtual, h12.X, cell.X, ok)
		}
		// What scrolls shows beside the pinned columns, not under them.
		if w := tt.e.absRect(tt.e.n(cellNode(tt, "r3c12")).parent); w.X != 200 {
			t.Errorf("virtual %v: the cells scrolling show from %v", virtual, w.X)
		}
		// Right to left, they stay at the right.
		tt.SetDirection(RightToLeft)
		tt.Frame()
		if h := head(t, tt, "H0"); h.X+h.W != 500 {
			t.Errorf("virtual %v: right to left, H0 at %v", virtual, h)
		}
		tt.Scroll(Point{250, 150}, -500, 0)
		if h, c := head(t, tt, "H0"), cellNode(tt, "r3c0"); h.X+h.W != 500 || tt.e.absRect(c).X+tt.e.absRect(c).W != 500 {
			t.Errorf("virtual %v: right to left and scrolled, H0 at %v, its cell at %v", virtual, h, tt.e.absRect(c))
		}
	}
}

// cellNode returns the cell holding the text s.
func cellNode(tt *Tester, s string) nodeID {
	id := tt.find(s)
	for id != 0 && tt.e.x(id).role != RoleCell && tt.e.x(id).role != RoleRowHeader {
		id = tt.e.n(id).parent
	}
	return id
}

// A Frozen column is dragged to another place and resized like any other,
// and the pinned run follows the order after the move.
func TestTableFrozenMovesAndResizes(t *testing.T) {
	layout := NewSignalFunc(TableLayout{}, TableLayout.Equal)
	cols := []TableColumn{{Title: "Name", Width: 100, Frozen: true}, {Title: "Kind", Width: 100, Frozen: true}, {Title: "Size", Width: 80}}
	tt, tb := tableOf(cols, []string{"a.txt"}, 500, func(tb *TableElement[int, int]) { tb.Columns(layout) })
	core := (*tb).t
	name := head(t, tt, "Name")
	y := name.Y + name.H/2
	dragX(tt, name.X+20, y, 5, 20, 50, 60)
	if got := layout.Peek().Order; !slices.Equal(got, []string{"Kind", "Name", "Size"}) {
		t.Fatalf("the order after moving a frozen column: %q", got)
	}
	if core.order(); core.frozenN != 2 || core.frozenW != 200 {
		t.Errorf("pinned run after the move: %d frozen, %v wide", core.frozenN, core.frozenW)
	}
	// Moved past the unfrozen Size, it leaves the pinned run.
	name = head(t, tt, "Name")
	dragX(tt, name.X+20, y, 5, 20, 50, 60)
	if got := layout.Peek().Order; got[2] != "Name" {
		t.Fatalf("the order after the second move: %q", got)
	}
	if core.order(); core.frozenN != 1 || core.frozenW != 100 {
		t.Errorf("pinned run once Name left it: %d frozen, %v wide", core.frozenN, core.frozenW)
	}
	// Its cell went with it, out of what is pinned.
	if doc, _ := tt.Find("a.txt"); doc.X != head(t, tt, "Name").X+10 {
		t.Errorf("Name's cell at %v, its header at %v", doc.X, head(t, tt, "Name").X)
	}
	// Kind, still pinned, resizes from the edge of its header.
	kind := head(t, tt, "Kind")
	dragX(tt, kind.X+kind.W-1, y, 20, 40)
	if w := head(t, tt, "Kind").W; w != 140 {
		t.Errorf("a frozen column resized to %v", w)
	}
}

// Tab reaches the headers that sort, which Enter and Space sort by, and a
// click on one leaves the focus with the rows.
func TestTableSortableHeaderByKeyboard(t *testing.T) {
	sort := NewSignal(SortOrder{})
	sel := NewSignal(-1)
	cols := []TableColumn{{Title: "Name", Sortable: true}, {Title: "Kind"}, {Title: "Price", Sortable: true}}
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Button("Before")
			Table(ints(3), self, cols, func(row, col int) { Textf("%d %d", row, col) }).
				Sort(sort).Select(sel).Style(style.Height(200)).Label("Items")
			Button("After")
		})
	}, 600, 400)
	tt.Click("Price")
	if sort.Peek() != (SortOrder{Column: "Price"}) {
		t.Fatalf("a click on Price: %+v", sort.Peek())
	}
	if tt.Focused("Price") {
		t.Error("a click on Price kept the focus on it")
	}
	tt.Key(0, KeyDown)
	if sel.Peek() != 0 {
		t.Errorf("Down after the click chose %d", sel.Peek())
	}
	tt.Focus("Before")
	tt.Key(0, KeyTab)
	if !tt.Focused("Name") {
		t.Fatal("Tab from Before did not reach Name")
	}
	tt.Key(0, KeyEnter)
	if sort.Peek() != (SortOrder{Column: "Name"}) {
		t.Errorf("Enter on Name: %+v", sort.Peek())
	}
	tt.Key(0, KeySpace)
	if sort.Peek() != (SortOrder{Column: "Name", Descending: true}) {
		t.Errorf("Space on Name: %+v", sort.Peek())
	}
	tree := tt.accessTree()
	if n := accessNode(t, tree, RoleColumnHeader, "Kind"); n.States&platform.AccessFocusable != 0 {
		t.Error("Kind, which does not sort, takes the focus")
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("Price") {
		t.Error("Tab from Name did not go to Price")
	}
}

// Reorder and DragRows are the rows'.
func TestTableReorderRows(t *testing.T) {
	var moves [][]int
	tt, _ := tableOf([]TableColumn{{Title: "Name"}, {Title: "Kind", Width: 100}}, []string{"a", "b", "c", "d"}, 400, func(tb *TableElement[int, int]) {
		tb.Select(NewSignal(-1)).Reorder(func(rows []int, to int) { moves = append(moves, append(slices.Clone(rows), to)) })
	})
	a, c := textBox(tt, "a"), textBox(tt, "c")
	tt.Drag(a.Center(), Point{c.X, c.Y + c.H})
	if len(moves) != 1 || moves[0][0] != 0 {
		t.Errorf("moves %v", moves)
	}
}

// Sideways, a table places only the rows it has again: the work of a
// frame scrolling it is bounded by the rows in view, not by the rows, nor
// by the columns of a table making those in view.
func TestTableSidewaysBudget(t *testing.T) {
	for _, frozen := range []int{0, 2} {
		made := map[int]int{}
		var tb *TableElement[int, int]
		cols := make([]TableColumn, 1000)
		for j := range cols {
			cols[j] = TableColumn{Title: "H" + strconv.Itoa(j), Width: 100, Frozen: j < frozen}
		}
		tt := NewTester(func() {
			tb = Table(ints(100000), self, cols, func(row, col int) {
				made[col]++
				Text("x")
			}).VirtualColumns()
		}, 500, 300)
		tt.Scroll(Point{250, 150}, 100, 0)
		before := tt.Stats()
		clear(made)
		for range 10 {
			tt.Scroll(Point{250, 150}, 100, 0)
		}
		d := tt.Stats()
		cells := 0
		for _, n := range made {
			cells += n
		}
		// Ten scrolls of a column each make the column coming in each of
		// the rows in view (about 10), and those pinned stay.
		if first, last := tb.Rows.Visible(); cells > 10*(last-first+2) {
			t.Errorf("frozen %d: made %d cells scrolling 10 columns over rows %d to %d", frozen, cells, first, last)
		}
		if n := d.Arranged - before.Arranged; n > 20000 {
			t.Errorf("frozen %d: %d arranged", frozen, n)
		}
	}
}

// A header being moved is drawn above the headers it goes over, and takes
// the pointer there, until it is let go.
func TestTableMovedHeaderAbove(t *testing.T) {
	cols := []TableColumn{{Title: "Name", Width: 100}, {Title: "Kind", Width: 100}, {Title: "Size", Width: 80}}
	tt, tb := tableOf(cols, []string{"a.txt"}, 500, nil)
	core := (*tb).t
	name := head(t, tt, "Name")
	y := name.Y + name.H/2
	cell := core.head.cells[0]
	last := func() nodeID {
		e := tt.e
		p := e.n(cell).parent
		if !e.zOrdered(p) {
			return e.n(p).last
		}
		base := e.zKids(p)
		defer func() { e.zBuf = e.zBuf[:base] }()
		return e.zBuf[len(e.zBuf)-1]
	}
	// Short of half of Kind, Name goes over it without taking its place.
	tt.Press(Point{name.X + 20, y}, 0)
	tt.MoveTo(Point{name.X + 25, y})
	tt.MoveTo(Point{name.X + 60, y})
	if got := core.order(); got[0] != 0 {
		t.Fatalf("Name moved to %v", got)
	}
	if last() != cell {
		t.Error("the header moved is drawn below the others")
	}
	if b := tt.e.absRect(cell); b.X+b.W <= head(t, tt, "Kind").X {
		t.Fatalf("Name's header at %v does not go over Kind", b)
	}
	tt.Release(Point{name.X + 60, y})
	if tt.e.style(cell).ZIndex != 0 {
		t.Error("let go, the header stays above the others")
	}
}

// The last column's text stays clear of the rows' scroll bar, which lies
// over them at their side, in the header and the rows alike, whether the
// bar shows or not, and on the left right to left.
func TestTableLastColumnClearsTheScrollbar(t *testing.T) {
	cols := []TableColumn{{Title: "Name"}, {Title: "Size", Width: 90, Align: style.End}}
	for _, rtl := range []bool{false, true} {
		for _, n := range []int{3, 200} {
			tt := NewTester(func() {
				Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					Table(ints(n), self, cols, func(row, col int) {
						if col == 0 {
							Textf("file %d", row)
						} else {
							Text("974 MB")
						}
					}).Style(style.Grow(1))
				})
			}, 400, 300)
			if rtl {
				tt.SetDirection(RightToLeft)
			}
			room := ScrollbarStyle{}.Resolve(tt.e.theme).TrackWidth
			for _, label := range []string{"Size", "974 MB"} {
				r, ok := tt.Find(label)
				if !ok {
					t.Fatalf("no %q", label)
				}
				if !rtl && r.X+r.W > 400-room || rtl && r.X < room {
					t.Errorf("rtl %v, %d rows: %q at %v, under the scroll bar's %v", rtl, n, label, r, room)
				}
			}
		}
	}
}

// A finger dragging a column's edge resizes the column, not a row around
// the table that drags across.
func TestTableResizeTouchInDraggable(t *testing.T) {
	layout := NewSignalFunc(TableLayout{}, TableLayout.Equal)
	off := NewSignal(Point{})
	cols := []TableColumn{{Title: "Name"}, {Title: "Kind", Width: 100, MinWidth: 60}}
	tt := NewTester(func() {
		Box().Style(style.Width(500), style.Height(300)).Draggable(off, DraggableOptions{Axis: style.Horizontal}).Children(func() {
			Table(ints(2), self, cols, func(row, col int) { Text("cell") }).
				Columns(layout).Style(style.Width(style.Fill), style.Height(style.Fill))
		})
	}, 500, 300)
	kind := head(t, tt, "Kind")
	from := Point{kind.X + kind.W - 2, kind.Y + kind.H/2}
	tt.FingerDown(from)
	for d := float32(3); d <= 30; d += 3 {
		tt.FingerMove(Point{from.X + d, from.Y})
	}
	tt.FingerUp(Point{from.X + 30, from.Y})
	if w := layout.Peek().Widths["Kind"]; w != 130 || off.Peek() != (Point{}) {
		t.Errorf("Kind %v, row %v, want 130 and the row still", w, off.Peek())
	}
}

func TestTableFlexColumnsWithUnequalMinWidths(t *testing.T) {
	cols := []TableColumn{
		{ID: "name", Title: "Name", Width: 112, Fixed: true, Frozen: true},
		{ID: "cpu", Title: "CPU", MinWidth: 68, Align: style.End},
		{ID: "memory", Title: "Memory", MinWidth: 92, Align: style.End},
		{ID: "network", Title: "Network", MinWidth: 92, Align: style.End},
	}
	tt, _ := tableOf(cols, []string{"App"}, 376, nil)
	for _, want := range []struct {
		title string
		minW  float32
	}{
		{"Name", 112},
		{"CPU", 68},
		{"Memory", 92},
		{"Network", 92},
	} {
		r, ok := tt.Find(want.title)
		if !ok {
			t.Fatalf("missing column header %q", want.title)
		}
		if r.W < want.minW {
			t.Errorf("header %q width = %v, want >= %v (rect=%+v)", want.title, r.W, want.minW, r)
		}
	}
}

func TestTableHeaderTouch(t *testing.T) {
	cells := func(row, col int) { Text("cell") }

	t.Run("drag moves the column", func(t *testing.T) {
		scroll := NewScrollState()
		cols := []TableColumn{{Title: "A", Width: 100}, {Title: "B", Width: 100}, {Title: "C", Width: 100}}
		tt := NewTester(func() {
			Row().TrackScroll(scroll).Style(style.Width(300), style.Height(300), style.Overflow(style.ScrollX)).Children(func() {
				Table(ints(4), self, cols, cells).Style(style.Width(600), style.Height(style.Fill), style.NoShrink(true))
			})
		}, 300, 300)
		defer tt.Close()
		a := head(t, tt, "A")
		from := Point{a.X + a.W/2, a.Y + a.H/2}
		tt.FingerDown(from)
		for d := float32(5); d <= 60; d += 5 {
			tt.FingerMove(Point{from.X + d, from.Y})
		}
		tt.FingerUp(Point{from.X + 60, from.Y})
		if got := head(t, tt, "A").X; got < a.X+40 {
			t.Errorf("a 60 DIP drag left A at %v, from %v, want past %v", got, a.X, a.X+40)
		}
		if scroll.X() != 0 {
			t.Errorf("dragging the header scrolled %v", scroll.X())
		}
	})

	t.Run("fixed column's header scrolls", func(t *testing.T) {
		scroll := NewScrollState()
		cols := []TableColumn{{Title: "A", Width: 100, Fixed: true}, {Title: "B", Width: 100}, {Title: "C", Width: 100}}
		tt := NewTester(func() {
			Row().TrackScroll(scroll).Style(style.Width(300), style.Height(300), style.Overflow(style.ScrollX)).Children(func() {
				Table(ints(4), self, cols, cells).Style(style.Width(600), style.Height(style.Fill), style.NoShrink(true))
			})
		}, 300, 300)
		defer tt.Close()
		a := head(t, tt, "A")
		from := Point{a.X + a.W/2, a.Y + a.H/2}
		tt.FingerDown(from)
		for d := float32(-5); d >= -60; d -= 5 {
			tt.FingerMove(Point{from.X + d, from.Y})
		}
		tt.FingerUp(Point{from.X - 60, from.Y})
		if scroll.X() <= 0 {
			t.Errorf("a swipe on a fixed column's header scrolled %v", scroll.X())
		}
		if got := head(t, tt, "A").X; got >= a.X {
			t.Errorf("the swipe left A at %v, from %v: the column moved, not the content", got, a.X)
		}
	})

	t.Run("down over a header scrolls", func(t *testing.T) {
		scroll := NewScrollState()
		cols := []TableColumn{{Title: "A", Width: 100}, {Title: "B", Width: 100}}
		tt := NewTester(func() {
			ScrollView().TrackScroll(scroll).Style(style.Width(300), style.Height(300)).Children(func() {
				Table(ints(4), self, cols, cells).Style(style.Width(style.Fill), style.Height(600), style.NoShrink(true))
			})
		}, 300, 300)
		defer tt.Close()
		a := head(t, tt, "A")
		from := Point{a.X + a.W/2, a.Y + a.H/2}
		tt.FingerDown(from)
		for d := float32(-5); d >= -60; d -= 5 {
			tt.FingerMove(Point{from.X, from.Y + d})
		}
		tt.FingerUp(Point{from.X, from.Y - 60})
		if scroll.Y() <= 0 {
			t.Errorf("a finger going down over a header scrolled %v", scroll.Y())
		}
	})

	t.Run("tap sorts", func(t *testing.T) {
		first := NewSignal(SortOrder{})
		cols := []TableColumn{{Title: "Name", Sortable: true}, {Title: "Kind", Width: 100}}
		tt, _ := tableOf(cols, []string{"a.txt", "b.txt"}, 500, func(tb *TableElement[int, int]) { tb.Sort(first) })
		defer tt.Close()
		at := head(t, tt, "Name").Center()
		tt.FingerDown(at)
		tt.FingerUp(at)
		if first.Peek() != (SortOrder{Column: "Name"}) {
			t.Errorf("a tap on a sortable header sorted by %+v", first.Peek())
		}
	})
}
