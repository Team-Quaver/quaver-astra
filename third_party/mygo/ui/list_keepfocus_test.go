package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestListKeepFocus: a list with KeepFocus chooses its rows without taking
// the focus, as a combo box's options under its field: a press on a row
// chooses it and leaves the field focused, as does one between the rows;
// Tab passes the list; neither it nor its rows are focusable to assistive
// technology; and the row chosen shows in the accent.
func TestListKeepFocus(t *testing.T) {
	sel := NewSignal(0)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(4)).Children(func() {
			TextInput(NewSignal("")).Label("field")
			l = List(ints(3), self, func(i int, r ListRow) {
				Textf("row %d", i)
				r.Element().ContextMenu(func(m *Menu) { m.Item("Copy") })
			}).Select(sel).KeepFocus().
				Style(style.Height(200)).Label("rows")
			Button("After")
		})
	}, 300, 300)
	tt.Focus("field")
	tt.Click("row 2")
	if sel.Peek() != 2 || !tt.Focused("field") {
		t.Errorf("a press on a row: chosen %d, the field focused %v", sel.Peek(), tt.Focused("field"))
	}
	if err := tt.RightClick("row 1"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Copy"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("field") {
		t.Error("a row's context menu took the focus from the field")
	}
	r, _ := tt.Find("rows")
	tt.ClickAt(Point{r.X + r.W/2, r.Y + r.H - 10})
	if !tt.Focused("field") {
		t.Error("a press between the rows took the focus")
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("After") {
		t.Error("Tab did not pass the list")
	}
	for _, a := range tt.AccessAll() {
		if (a.Role == RoleList || a.Role == RoleListItem) && a.Focusable {
			t.Errorf("%v %q is focusable", a.Role, a.Name)
		}
	}
	if !sbAccent(tt, l, 2) {
		t.Error("the row chosen does not show in the accent")
	}
}

// Setting a list to keep the accent, or the focus elsewhere, writes no
// signal of the view's: it is the list's own state, set as it is made, as
// a command palette's list is each time the palette opens.
func TestListKeepFocusWritesNothing(t *testing.T) {
	items := NewSignalFunc[[]string]([]string{"a", "b"}, nil)
	tt := NewTester(func() {
		List(items, func(s string) string { return s }, func(s string, row ListRow) { Text(s) }).KeepFocus()
		List(items, func(s string) string { return s }, func(s string, row ListRow) { Text(s) }).KeepAccent()
	}, 200, 200)
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("writes while the view is made: %v", w)
	}
}
