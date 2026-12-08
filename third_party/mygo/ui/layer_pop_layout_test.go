package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A list in a dialog that retires a row whose context menu is open, as
// the window shrinks, closes the menu as it lays the dialog out: the
// layers after it are laid out as they are then (#2976).
func TestLayerClosedWhileLayersLayOut(t *testing.T) {
	open := NewSignal(true)
	items := NewSignalFunc(ints(100), nil)
	tt := NewTester(func() {
		Dialog(open, func(panel Element) {
			panel.Style(style.Height(style.Percent(80)))
			panel.Children(func() {
				List(items, self, func(i int, r ListRow) {
					Textf("Row %d", i)
					r.Element().PopoverMenu(func(m *Menu) { m.Item("Delete") })
				}).RowHeight(30).Style(style.Grow(1))
			})
		})
	}, 400, 600)
	const last = "Row 10"
	if err := tt.RightClick(last); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("Delete"); !ok {
		t.Fatalf("right-click on %s opened no menu", last)
	}
	items.Set(ints(5))
	tt.Frame()
	if _, ok := tt.Find(last); ok {
		t.Fatalf("%s still shows in the smaller window", last)
	}
	if _, ok := tt.Find("Delete"); ok {
		t.Error("the menu of a row retired stays open")
	}
	if _, ok := tt.Find("Row 0"); !ok {
		t.Error("the dialog's first row does not show")
	}
}
