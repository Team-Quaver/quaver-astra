//go:build !js

package e2e

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// gridCell makes a cell of a grid of the app's own named name.
func gridCell(name string) ui.Element {
	return ui.Box().Role(ui.RoleCell).Label(name).Style(style.Padding(2)).Children(func() { ui.Text(name) })
}

// gridRow makes a row of a grid of the app's own, named label as screen
// readers name a row by its cells.
func gridRow(label string, cells func()) ui.Element {
	return ui.Row().Role(ui.RoleRow).Label(label).Children(cells)
}

// spreadsheet shows a spreadsheet of 10,000 rows built only where it shows, as
// a grid of the app's own whose size, rows' and cells' places and spans
// it tells with ui's methods: a row of headers, two rows of which the
// second is chosen, their second cells in the third column, and a row
// whose first cell covers two columns (its style's ColumnSpan, which a
// row lays out as any other cell).
func spreadsheet() ui.Element {
	return ui.Column().Role(ui.RoleGrid).Label("Sheet").RowCount(10001).ColumnCount(3).Multiselectable(true).Children(func() {
		ui.Row().Role(ui.RoleRow).RowIndex(1).Children(func() {
			for _, col := range []string{"A", "B", "C"} {
				ui.Box().Role(ui.RoleColumnHeader).Label(col).Style(style.Padding(2)).Children(func() { ui.Text(col) })
			}
		})
		for r := 4120; r < 4122; r++ {
			gridRow(fmt.Sprintf("A%d C%d", r, r), func() {
				gridCell(fmt.Sprintf("A%d", r))
				gridCell(fmt.Sprintf("C%d", r)).ColumnIndex(3)
			}).RowIndex(r + 1).AccessSelected(r == 4121)
		}
		gridRow("Total Sum", func() {
			gridCell("Total").Style(style.ColumnSpan(2))
			gridCell("Sum")
		}).RowIndex(10001)
	})
}

// chosenCell tells that a cell of a table is one its table chooses
// among others, chosen or not, as ARIA's gridcells with aria-selected.
func chosenCell(el ui.Element, chosen bool) ui.Element { return el.AccessSelected(chosen) }
