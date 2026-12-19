//go:build !js

package e2e

import (
	"fmt"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// gridCell makes a cell of a grid of the app's own named name, telling
// assistive technology more with set if given.
func gridCell(name string, set func(n *platform.AccessNode)) ui.Element {
	el := ui.Box().Role(ui.RoleCell).Label(name).Style(style.Padding(2)).Children(func() { ui.Text(name) })
	if set != nil {
		el.Access(set)
	}
	return el
}

// gridRow makes a row of a grid of the app's own, named label as screen
// readers name a row by its cells, telling assistive technology more with
// set.
func gridRow(label string, set func(n *platform.AccessNode), cells func()) ui.Element {
	return ui.Row().Role(ui.RoleRow).Label(label).Access(set).Children(cells)
}

// spreadsheet shows a spreadsheet of 10,000 rows built only where it shows, as
// a grid of the app's own whose size, rows' and cells' places and spans
// it tells through Access: a row of headers, two rows of which the second
// is chosen, their second cells in the third column, and a row whose
// first cell covers two columns.
func spreadsheet() ui.Element {
	return ui.Column().Role(ui.RoleGrid).Label("Sheet").Access(func(n *platform.AccessNode) {
		n.RowCount, n.ColCount = 10001, 3
		n.States |= platform.AccessMultiselectable
	}).Children(func() {
		ui.Row().Role(ui.RoleRow).Access(func(n *platform.AccessNode) { n.RowIndex = 1 }).Children(func() {
			for _, col := range []string{"A", "B", "C"} {
				ui.Box().Role(ui.RoleColumnHeader).Label(col).Style(style.Padding(2)).Children(func() { ui.Text(col) })
			}
		})
		for r := 4120; r < 4122; r++ {
			gridRow(fmt.Sprintf("A%d C%d", r, r), func(n *platform.AccessNode) {
				n.RowIndex = r + 1
				n.States |= platform.AccessSelectable
				if r == 4121 {
					n.States |= platform.AccessChecked
				}
			}, func() {
				gridCell(fmt.Sprintf("A%d", r), nil)
				gridCell(fmt.Sprintf("C%d", r), func(n *platform.AccessNode) { n.ColIndex = 3 })
			})
		}
		gridRow("Total Sum", func(n *platform.AccessNode) { n.RowIndex = 10001 }, func() {
			gridCell("Total", func(n *platform.AccessNode) { n.ColSpan = 2 })
			gridCell("Sum", nil)
		})
	})
}

// chosenCell returns an Access function telling that a cell of a table
// is one its table chooses among others, chosen or not, as ARIA's
// gridcells with aria-selected.
func chosenCell(chosen bool) func(n *platform.AccessNode) {
	return func(n *platform.AccessNode) {
		n.States |= platform.AccessSelectable
		if chosen {
			n.States |= platform.AccessChecked
		}
	}
}
