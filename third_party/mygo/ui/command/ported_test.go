package command

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/uihook"
	"github.com/egoist/mygo/ui"
)

// TestCompositionAndAccessibleStructure: what an input method composes
// neither filters nor chooses; assistive technology reads the field as a
// combo box opening a list box it controls, and the option chosen with
// its place in the results and its detail.
func TestCompositionAndAccessibleStructure(t *testing.T) {
	items := itemsOf(Item{ID: "a", Title: "中文设置", Detail: "Editor settings"}, Item{ID: "b", Title: "Open File"})
	s, tt, picked := paletteTest(items)
	click(t, tt, "Open palette")
	tt.Compose("中文", 2)
	tt.Frame()
	if s.Query.Peek() != "" || len(*picked) != 0 {
		t.Fatal("preedit ran or filtered commands")
	}
	tt.Compose("", 0)
	tt.Type("中文")
	tt.Frame()
	var field, option platform.AccessNode
	options := 0
	for _, n := range uihook.AccessTree(tt).Nodes {
		switch {
		case n.Role == ui.RoleComboBox:
			field = n
		case n.Role == ui.RoleListItem:
			options++
			if n.Label == "中文设置" {
				option = n
			}
		}
	}
	if options != 1 {
		t.Fatalf("%d options, want 1", options)
	}
	if field.AutoComplete != platform.AutoCompleteList || field.HasPopup != platform.PopupListBox || field.States&platform.AccessExpanded == 0 || len(field.Controls) != 1 {
		t.Fatalf("combobox: %+v", field)
	}
	if option.States&platform.AccessSelected == 0 || option.PosInSet != 1 || option.SetSize != 1 || option.Description != "Editor settings" {
		t.Fatalf("option: %+v", option)
	}
	tt.Key(0, ui.KeyEnter)
	if !slices.Equal(*picked, []string{"a"}) {
		t.Fatal(*picked)
	}
}

// TestItemsDoNotScroll: items changing while the palette shows leave the
// results where they were scrolled, and so does one inserted above the
// choice, which keeps the choice; removing the chosen item scrolls to the
// new choice.
func TestItemsDoNotScroll(t *testing.T) {
	list := make([]Item, 200)
	for i := range list {
		list[i] = Item{ID: fmt.Sprint(i), Title: fmt.Sprintf("Command %03d", i)}
	}
	items := itemsOf(list...)
	_, tt, _ := paletteTest(items)
	click(t, tt, "Open palette")
	// The palette comes in.
	for tt.Animating() {
		tt.Frame()
	}
	first, ok := tt.Find("Command 000")
	if !ok {
		t.Fatal("first command not found")
	}
	// top returns the window's y of the row titled title, and whether
	// it is made.
	top := func(title string) (float32, bool) {
		r, ok := tt.Find(title)
		return r.Y, ok
	}
	tt.Scroll(ui.Point{X: first.X + 10, Y: first.Y + 10}, 0, 2000)
	// The wheel's notches glide in.
	for tt.Animating() {
		tt.Frame()
	}
	// A row in view after the scroll, and where it is.
	row := ""
	var at float32
	for i := 30; i < 200; i++ {
		if y, ok := top(fmt.Sprintf("Command %03d", i)); ok && y > first.Y {
			row, at = fmt.Sprintf("Command %03d", i), y
			break
		}
	}
	if row == "" {
		t.Fatal("the wheel did not scroll the results")
	}
	changed := slices.Clone(items.Peek())
	changed[0].Detail = "changed"
	items.Set(changed)
	tt.Frame()
	if y, ok := top(row); !ok || y != at {
		t.Fatalf("items changed moved %s from %v to %v (%v)", row, at, y, ok)
	}
	items.Set(append([]Item{{ID: "new", Title: "Command new"}}, changed...))
	tt.Frame()
	if y, ok := top(row); !ok || y != at {
		t.Fatalf("an insert above the choice moved %s from %v to %v (%v)", row, at, y, ok)
	}
	items.Set(slices.DeleteFunc(slices.Clone(items.Peek()), func(it Item) bool { return it.ID == "0" }))
	tt.Frame()
	for tt.Animating() {
		tt.Frame()
	}
	got := chosen(tt)
	if got == "" || got == "Command 000" {
		t.Fatalf("removing the chosen item chose %q", got)
	}
	if r, ok := tt.Find(got); !ok || r.Y < first.Y-1 || r.Y > first.Y+320 {
		t.Fatalf("removing the chosen item did not scroll to the new choice %q: %+v %v (the first row was at %v)", got, r, ok, first.Y)
	}
	// In view, an item inserted above the choice keeps it.
	items = itemsOf(list...)
	_, tt, picked := paletteTest(items)
	click(t, tt, "Open palette")
	tt.Key(0, ui.KeyDown)
	items.Set(append([]Item{{ID: "new", Title: "Command new"}}, list...))
	tt.Frame()
	if got := chosen(tt); got != "Command 001" {
		t.Fatalf("the choice moved to %q", got)
	}
	tt.Key(0, ui.KeyEnter)
	if !slices.Equal(*picked, []string{"1"}) {
		t.Fatal(*picked)
	}
}
