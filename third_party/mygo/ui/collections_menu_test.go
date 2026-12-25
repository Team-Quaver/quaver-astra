package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

func TestListRightClickChooses(t *testing.T) {
	for _, keep := range []bool{false, true} {
		t.Run(fmt.Sprint("keeps ", keep), func(t *testing.T) {
			set := NewSet[int]()
			var acted []int
			tt := NewTester(func() {
				l := List(ints(20), self, func(i int, r ListRow) {
					Textf("Row %d", i)
					r.Element().ContextMenu(func(m *Menu) {
						m.Item("Delete").OnClick(func() { acted = set.PeekKeys() })
					})
				}).SelectMany(set)
				if keep {
					l.MenuKeepsSelection()
				}
			}, 300, 400)
			tt.Click("Row 1")
			tt.HoldModifiers(Cmd)
			tt.Click("Row 2")
			tt.HoldModifiers(0)
			// On a row chosen: the rows chosen stay.
			tt.RightClick("Row 2")
			if got := tt.Menu(); !slices.Equal(got, []string{"Delete"}) {
				t.Fatalf("menu %q", got)
			}
			tt.ChooseMenuItem("Delete")
			if slices.Sort(acted); !slices.Equal(acted, []int{1, 2}) {
				t.Errorf("right-click on a chosen row: acted on %v, want 1 and 2", acted)
			}
			// On a row not chosen: it alone, unless the list keeps them.
			tt.RightClick("Row 5")
			tt.ChooseMenuItem("Delete")
			want := []int{5}
			if keep {
				want = []int{1, 2}
			}
			if slices.Sort(acted); !slices.Equal(acted, want) {
				t.Errorf("right-click on row 5: acted on %v, want %v", acted, want)
			}
		})
	}
}

func TestListRightClickChoosingOne(t *testing.T) {
	// Choosing one row, a right-click chooses nothing: the menu acts on
	// the row it opened on.
	sel := NewSignal(1)
	tt := NewTester(func() {
		List(ints(20), self, func(i int, r ListRow) {
			Textf("Row %d", i)
			r.Element().ContextMenu(func(m *Menu) { m.Item("Open") })
		}).Select(sel)
	}, 300, 400)
	tt.RightClick("Row 4")
	if sel.Peek() != 1 {
		t.Errorf("chose %d", sel.Peek())
	}
}

func TestGridViewRightClickChooses(t *testing.T) {
	set := NewSet[int]()
	tt := NewTester(func() {
		GridView(ints(30), self, func(i int, r ListRow) {
			Textf("Item %d", i)
			r.Element().ContextMenu(func(m *Menu) { m.Item("Open") })
		}).SelectMany(set)
	}, 500, 400)
	tt.RightClick("Item 3")
	if got := set.PeekKeys(); !slices.Equal(got, []int{3}) {
		t.Errorf("chose %v", got)
	}
}

func TestTableMenus(t *testing.T) {
	set := NewSet[int]()
	var header []string
	var cell string
	cols := []TableColumn{{Title: "Name"}, {Title: "Size", Width: 80}}
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Table(files, func(f file) int { return f.id }, cols, func(f file, col int) {
				if col == 0 {
					Text(f.name)
				} else {
					Textf("%d KB", f.size)
				}
			}).SelectMany(set).
				HeaderMenu(func(m *Menu, col int) {
					m.Item("Hide " + cols[col].Title).OnClick(func() { header = append(header, cols[col].Title) })
				}).
				CellMenu(func(m *Menu, f file, col int) {
					m.Item("Copy").OnClick(func() { cell = fmt.Sprintf("%s/%d", f.name, col) })
				})
		})
	}, 500, 300)
	if err := tt.RightClick("Size"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Menu(); !slices.Equal(got, []string{"Hide Size"}) {
		t.Fatalf("header menu %q", got)
	}
	tt.ChooseMenuItem("Hide Size")
	if !slices.Equal(header, []string{"Size"}) {
		t.Errorf("header menu chose %v", header)
	}
	tt.RightClick("10 KB")
	if got := tt.Menu(); !slices.Equal(got, []string{"Copy"}) {
		t.Fatalf("cell menu %q", got)
	}
	tt.ChooseMenuItem("Copy")
	if cell != "a.txt/1" {
		t.Errorf("cell menu acted on %q", cell)
	}
	if got := set.PeekKeys(); !slices.Equal(got, []int{2}) {
		t.Errorf("the right-click chose %v, want a.txt's row", got)
	}
}

func TestTableSortBy(t *testing.T) {
	by := NewSignalFunc([]SortOrder{{Column: "Kind"}}, nil)
	first := NewSignal(SortOrder{})
	cols := []TableColumn{{Title: "Name", Sortable: true}, {Title: "Kind", Sortable: true}, {Title: "Size", Width: 80, Sortable: true}}
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Table(files, func(f file) int { return f.id }, cols, func(f file, col int) { Text(f.name) }).
				SortBy(by).Sort(first)
		})
	}, 500, 300)
	header := func(title string) platform.AccessNode { return accessNode(t, tt.accessTree(), RoleColumnHeader, title) }
	check := func(step string, want []SortOrder, arrows ...string) {
		t.Helper()
		if !slices.Equal(by.Peek(), want) {
			t.Fatalf("%s: sorted by %+v, want %+v", step, by.Peek(), want)
		}
		var w SortOrder
		if len(want) > 0 {
			w = want[0]
		}
		if first.Peek() != w {
			t.Errorf("%s: Sort %+v, want the first %+v", step, first.Peek(), w)
		}
		shown := sortArrows(tt)
		for _, a := range arrows {
			if !slices.Contains(shown, a) {
				t.Errorf("%s: no %q among %q", step, a, shown)
			}
		}
		for _, o := range want {
			bit := platform.AccessSortAscending
			if o.Descending {
				bit = platform.AccessSortDescending
			}
			if n := header(o.Column); n.States&bit == 0 {
				t.Errorf("%s: header %s tells %v", step, o.Column, n.States)
			}
		}
	}
	tt.Click("Name")
	check("a click", []SortOrder{{Column: "Name"}}, "▲")
	tt.HoldModifiers(Shift)
	tt.Click("Size")
	check("a Shift-click", []SortOrder{{Column: "Name"}, {Column: "Size"}}, "1 ▲", "2 ▲")
	tt.HoldModifiers(Cmd)
	tt.Click("Kind")
	tt.Click("Size")
	check("Cmd-clicks", []SortOrder{{Column: "Name"}, {Column: "Size", Descending: true}, {Column: "Kind"}}, "2 ▼", "3 ▲")
	tt.Click("Size")
	check("a third", []SortOrder{{Column: "Name"}, {Column: "Kind"}}, "2 ▲")
	if n := header("Size"); n.States&(platform.AccessSortAscending|platform.AccessSortDescending) != 0 {
		t.Errorf("Size taken out: %v", n.States)
	}
	tt.HoldModifiers(0)
	tt.Click("Name")
	check("a click on the first", []SortOrder{{Column: "Name", Descending: true}}, "▼")
	tt.Click("Kind")
	check("a click on another", []SortOrder{{Column: "Kind"}})
}

func TestListAsAGrid(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(500), self, func(i int, r ListRow) {
			Box().Role(RoleCell).Label(fmt.Sprint("File ", i)).Children(func() { Textf("File %d", i) })
		}).RowLabel(func(i int) string { return fmt.Sprint("File ", i) }).Role(RoleGrid).Label("Files")
	}, 300, 300)
	tree := tt.accessTree()
	if g := accessNode(t, tree, RoleGrid, "Files"); g.Role != RoleGrid {
		t.Errorf("the list: %+v", g)
	}
	r := accessNode(t, tree, RoleRow, "File 1")
	if r.PosInSet != 2 || r.SetSize != 500 {
		t.Errorf("a row: %+v", r)
	}
	// Back to a list: list items.
	l.Role(RoleList)
	tt.Frame()
	accessNode(t, tt.accessTree(), RoleListItem, "File 1")
}

// sortArrows returns the arrows the headers of a table show, each after
// its place among the columns sorting when they show one: "▲", or "2 ▼".
func sortArrows(tt *Tester) []string {
	var out []string
	for _, n := range tt.accessTree().Nodes {
		if n.Role != RoleColumnHeader {
			continue
		}
		arrow := ""
		switch {
		case n.States&platform.AccessSortAscending != 0:
			arrow = "▲"
		case n.States&platform.AccessSortDescending != 0:
			arrow = "▼"
		default:
			continue
		}
		e := tt.e
		var walk func(id nodeID)
		walk = func(id nodeID) {
			for c := e.n(id).first; c != 0; c = e.n(c).next {
				if e.n(c).kind == kindText && e.texts[c] != "" && e.texts[c] != n.Label {
					arrow = e.texts[c] + " " + arrow
				}
				walk(c)
			}
		}
		walk(nodeID(n.ID))
		out = append(out, arrow)
	}
	return out
}
