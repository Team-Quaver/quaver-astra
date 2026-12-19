package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// A list's texts share the selection of Selectable on the list, as those
// of a column do (#3120).
func TestSelectableList(t *testing.T) {
	items := []string{"First row.", "Second row.", "Third row."}
	tt := NewTester(func() {
		List(items, func(s string) string { return s }, func(s string, r ListRow) {
			Text(s)
		}).Selectable()
	}, 400, 200)
	selectBetween(t, tt, items[0], 6, items[2], 5)
	if got, want := copied(tt), "row.\nSecond row.\nThird"; got != want {
		t.Fatalf("copied %q, want %q", got, want)
	}
	tt.SetClipboard("")
	if !tt.Command("copy") || tt.Clipboard() != "row.\nSecond row.\nThird" {
		t.Errorf("the Edit menu's Copy copied %q", tt.Clipboard())
	}
	tt.RightClickAt(textAt(t, tt, items[1], 2))
	if !slices.Equal(tt.Menu(), []string{"Copy", "-", "Select All"}) {
		t.Fatalf("selection menu: %q", tt.Menu())
	}
	tt.SetClipboard("")
	if err := tt.ChooseMenuItem("Copy"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != "row.\nSecond row.\nThird" {
		t.Errorf("the context menu's Copy copied %q", tt.Clipboard())
	}
	tt.Key(Cmd, KeyA)
	if got, want := copied(tt), "First row.\nSecond row.\nThird row."; got != want {
		t.Errorf("Select All copied %q, want %q", got, want)
	}
}

// A drag down a Selectable list that scrolls selects the rows it shows.
func TestSelectableListScrolled(t *testing.T) {
	tt := NewTester(func() {
		List(ints(100), self, func(i int, r ListRow) {
			Textf("Row %02d", i)
		}).RowHeight(20).Style(style.Height(100)).Selectable()
	}, 300, 200)
	tt.Scroll(Point{50, 50}, 0, 200)
	from, to := "Row 10", "Row 12"
	if !tt.HasText(from) || !tt.HasText(to) {
		t.Fatalf("scrolled to %q", tt.Texts())
	}
	selectBetween(t, tt, from, 4, to, 6)
	if got, want := copied(tt), "10\nRow 11\nRow 12"; got != want {
		t.Fatalf("copied %q, want %q", got, want)
	}
}

// Unselectable keeps a list's texts out of the selection around it, and
// a list choosing its rows still chooses them with a click.
func TestSelectableListUnselectableAndChoosing(t *testing.T) {
	sel := NewSignal(-1)
	tt := NewTester(func() {
		Column().Selectable().Children(func() {
			Text("Before")
			List(ints(2), self, func(i int, r ListRow) { Textf("Kept out %d", i) }).Unselectable()
			Text("After")
		})
		List(ints(3), self, func(i int, r ListRow) { Textf("Choice %d", i) }).Select(sel).Selectable()
	}, 300, 300)
	selectBetween(t, tt, "Before", 0, "After", 5)
	if got := copied(tt); got != "Before\nAfter" {
		t.Errorf("copied %q, want the list kept out", got)
	}
	if err := tt.Click("Choice 1"); err != nil {
		t.Fatal(err)
	}
	if sel.Peek() != 1 {
		t.Errorf("a click chose row %d, want 1", sel.Peek())
	}
}
