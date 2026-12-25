package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
)

// A focused button in a row of a list choosing rows clicks on Enter and
// Space, as it does in one that does not, rather than the list taking the
// key to activate the row.
func TestEnterOnAButtonInARow(t *testing.T) {
	for _, kind := range []string{"list", "table", "grid"} {
		for _, chooses := range []bool{false, true} {
			t.Run(fmt.Sprint(kind, chooses), func(t *testing.T) {
				clicks, activated := 0, 0
				edit := func(i int) { Button(fmt.Sprint("Edit ", i)).OnClick(func() { clicks++ }) }
				cols := []TableColumn{{Title: "Name"}, {Title: "Action"}}
				sel := NewSignal(0) // a row chosen, which Enter activates
				tt := NewTester(func() {
					Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
						h := style.Height(200)
						switch kind {
						case "list":
							l := List(ints(2), self, func(i int, r ListRow) {
								Row().Children(func() { Text("row"); edit(i) })
							}).Style(h).OnActivate(func(int) { activated++ })
							if chooses {
								l.Select(sel)
							}
						case "table":
							tb := Table(ints(2), self, cols, func(row, col int) {
								if col == 0 {
									Text("row")
									return
								}
								edit(row)
							}).Style(h).OnActivate(func(int) { activated++ })
							if chooses {
								tb.Select(sel)
							}
						case "grid":
							g := GridView(ints(2), self, func(i int, r ListRow) { edit(i) }).
								CellSize(120, 60).Style(h).OnActivate(func(int) { activated++ })
							if chooses {
								g.Select(sel)
							}
						}
					})
				}, 600, 400)
				tt.Focus("Edit 1")
				tt.Key(0, KeyEnter)
				if clicks != 1 || activated != 0 {
					t.Errorf("Enter on Edit 1: %d clicks, %d activated", clicks, activated)
				}
				tt.Key(0, KeySpace)
				if clicks != 2 || activated != 0 {
					t.Errorf("Space on Edit 1: %d clicks, %d activated", clicks, activated)
				}
			})
		}
	}
}

// Enter on the rows of a table activates the row and sorts nothing; Tab
// from the last header that sorts goes to the rows, in the order they
// show, then leaves the table.
func TestSortableHeaderByKeyboardLeaves(t *testing.T) {
	sort := NewSignal(SortOrder{})
	sel := NewSignal(-1)
	activated := 0
	cols := []TableColumn{{Title: "Name", Sortable: true}, {Title: "Kind"}, {Title: "Price", Sortable: true}}
	var tb *TableElement[int, int]
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Button("Before")
			tb = Table(ints(3), self, cols, func(row, col int) { Textf("%d %d", row, col) }).
				Sort(sort).Select(sel).OnActivate(func(int) { activated++ }).Style(style.Height(200)).Label("Items")
			Button("After")
		})
	}, 600, 400)
	tt.Click("Price")
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEnter)
	if sort.Peek() != (SortOrder{Column: "Price"}) || activated != 1 {
		t.Errorf("Enter on the rows: sorted %+v, activated %d", sort.Peek(), activated)
	}
	tt.Focus("Price")
	tt.Key(0, KeyTab)
	if tt.e.focused != tb.Rows.id {
		t.Error("Tab from Price did not go to the rows")
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("After") {
		t.Error("Tab from the rows did not leave the table for After")
	}
}
