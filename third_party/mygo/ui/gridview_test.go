package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// The app takes items chosen away: Shift with the keys or a click goes on
// from an item that is there.
func TestGridViewShiftAfterItemsRemoved(t *testing.T) {
	all := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"}
	names := NewSignalFunc(slices.Clone(all), nil)
	sel := NewSignal("")
	chosen := NewSet[string]()
	tt := NewTester(func() {
		GridView(names, pathKey, func(s string, r ListRow) { Text(s) }).
			CellSize(100, 60).Select(sel).SelectMany(chosen).Style(style.Padding(0))
	}, 448, 300)
	click := func(mods Modifiers, name string) {
		t.Helper()
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("no item %q", name)
		}
		tt.HoldModifiers(mods)
		tt.ClickAt(Point{r.X, r.Y})
		tt.HoldModifiers(0)
	}
	reset := func() {
		names.Set(slices.Clone(all))
		chosen.Clear()
		tt.Frame()
	}
	gone := func(left ...string) {
		names.Set(left)
		chosen.Clear()
		tt.Frame()
	}
	// Shift chose b to j from j, which the app deletes: Shift with an
	// arrow chooses from an item there.
	reset()
	click(0, "j")
	click(Shift, "b")
	if sel.Peek() != "b" || chosen.PeekLen() != 9 {
		t.Fatalf("Shift-click from j to b: chose %q, %d chosen", sel.Peek(), chosen.PeekLen())
	}
	gone("a", "k", "l")
	tt.Key(Shift, KeyRight)
	if chosen.PeekLen() != 1 || !chosen.PeekHas(sel.Peek()) {
		t.Errorf("Shift-Right after the items chosen went: chose %q, %v chosen", sel.Peek(), chosen.PeekKeys())
	}
	tt.Key(Shift, KeyLeft)
	if chosen.PeekLen() == 0 || !chosen.PeekHas(sel.Peek()) {
		t.Errorf("Shift-Left then: chose %q, %v chosen", sel.Peek(), chosen.PeekKeys())
	}

	// The item clicked is past the items left.
	reset()
	click(0, "j")
	gone("a", "b", "c")
	tt.Key(Shift, KeyRight)
	if sel.Peek() != "a" || chosen.PeekLen() != 1 || !chosen.PeekHas("a") {
		t.Errorf("Shift-Right with the item chosen gone: chose %q, %v chosen", sel.Peek(), chosen.PeekKeys())
	}

	// A Shift-click then.
	reset()
	click(0, "j")
	gone("a", "b", "c")
	click(Shift, "c")
	if sel.Peek() != "c" || chosen.PeekLen() != 1 || !chosen.PeekHas("c") {
		t.Errorf("Shift-click with the item chosen gone: chose %q, %v chosen", sel.Peek(), chosen.PeekKeys())
	}
}

func TestGridViewTypeToChoose(t *testing.T) {
	names := []string{"Apple", "Banana", "Cherry", "Chestnut", "Avocado", "Citrus"}
	sel := NewSignal("")
	var g *GridElement[string, string]
	tt := NewTester(func() {
		g = GridView(names, pathKey, func(s string, r ListRow) { Text(s) }).
			CellSize(100, 60).Select(sel).ItemLabel(pathKey)
	}, 448, 400)
	tt.e.setFocus(g.id, true)
	tt.Key(0, KeyA)
	if sel.Peek() != "Apple" {
		t.Fatalf("A with no item chosen went to %q", sel.Peek())
	}
	pause := func() { tt.Advance(2 * time.Second) }
	pause()
	// The same letter again goes to the next item starting with it.
	var went []string
	for range 4 {
		tt.Key(0, KeyC)
		went = append(went, sel.Peek())
	}
	if !slices.Equal(went, []string{"Cherry", "Chestnut", "Citrus", "Cherry"}) {
		t.Fatalf("c, c, c, c went to %v", went)
	}
	// Letters typed quickly add up.
	pause()
	went = went[:0]
	for _, k := range []Key{KeyC, KeyH, KeyE, KeyR} {
		tt.Key(0, k)
		went = append(went, sel.Peek())
	}
	if !slices.Equal(went, []string{"Chestnut", "Chestnut", "Chestnut", "Cherry"}) {
		t.Fatalf("c, h, e, r went to %v", went)
	}
	// The app chose an item that is not there: from the first again.
	pause()
	sel.Set("Durian")
	tt.Frame()
	tt.Key(0, KeyA)
	if sel.Peek() != "Apple" {
		t.Fatalf("A with an item not there chosen went to %q", sel.Peek())
	}
}
