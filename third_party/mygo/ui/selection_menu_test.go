package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A selection stays drawn while the context menu drawn in the window,
// opened on it, holds the focus, as a native menu leaves it; Escape gives
// it back.
func TestSelectionShowsUnderItsPopoverMenu(t *testing.T) {
	const s = "Selected words"
	highlight := style.RGB(255, 200, 0)
	tt := NewTester(func() {
		Column().Style(style.Padding(20)).Children(func() {
			Column().Selectable().Style(style.SelectionColor(highlight)).Children(func() { Text(s) }).PopoverMenu(func(m *Menu) {
				m.Item("Quote")
				m.EditItems()
			})
		})
	}, 300, 300)
	// The left of the selected words, which the menu opened right of them
	// never covers.
	painted := func() bool {
		r, _ := tt.Find(s)
		r.W *= 0.25
		r.H = r.H/2 - 1
		return selectionPixels(tt, highlight, r) > 0
	}
	selectBetween(t, tt, s, 0, s, len(s))
	if !painted() {
		t.Fatal("the selection is not drawn")
	}
	r, _ := tt.Find(s)
	tt.RightClickAt(Point{r.X + r.W*0.3, r.Y + r.H/2})
	if !tt.HasText("Quote") {
		t.Fatal("no menu")
	}
	if !painted() {
		t.Error("the selection is not drawn under its menu")
	}
	tt.Key(0, KeyDown) // the menu keeps the keys
	tt.Key(0, KeyEscape)
	rest(tt)
	if tt.HasText("Quote") {
		t.Error("Escape left the menu open")
	}
	if !painted() {
		t.Error("the selection is not drawn after the menu")
	}
}

// A text input's selection stays drawn under its context menu drawn in
// the window too.
func TestInputSelectionShowsUnderItsDrawnMenu(t *testing.T) {
	highlight := style.RGB(255, 200, 0)
	var input Element
	tt := NewTester(func() {
		Current().SetMenuPresentation(PopoverMenus)
		input = TextInput(NewSignal("Selected words")).Style(style.Width(200), style.SelectionColor(highlight)).AutoFocus()
	}, 300, 300)
	tt.Key(Cmd, KeyA)
	box := input.Bounds()
	box.W *= 0.25
	if selectionPixels(tt, highlight, box) == 0 {
		t.Fatal("the selection is not drawn")
	}
	tt.RightClickAt(Point{box.X + box.W*2, box.Y + box.H/2})
	if !tt.HasText("Select All") {
		t.Fatal("no menu")
	}
	if selectionPixels(tt, highlight, box) == 0 {
		t.Error("the selection is not drawn under its menu")
	}
	tt.Key(0, KeyEscape)
	rest(tt)
	if tt.HasText("Select All") {
		t.Error("Escape left the menu open")
	}
	if selectionPixels(tt, highlight, box) == 0 {
		t.Error("the selection is not drawn after the menu")
	}
}
