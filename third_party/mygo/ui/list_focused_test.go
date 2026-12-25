package ui

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// keyRows records which rows report ListRow.Focused, and how often
// their bindings ran.
type keyRows struct {
	on   map[int]bool
	runs int
}

func newKeyRows() *keyRows { return &keyRows{on: map[int]bool{}} }

func (f *keyRows) row(i int, r ListRow) {
	Textf("Row %d", i)
	Effect(func() {
		f.on[i] = r.Focused()
		f.runs++
	})
}

func (f *keyRows) check(t *testing.T, what string, want ...int) {
	t.Helper()
	var got []int
	for _, i := range slices.Sorted(maps.Keys(f.on)) {
		if f.on[i] {
			got = append(got, i)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s: rows focused %v, want %v", what, got, want)
	}
}

func TestListRowFocused(t *testing.T) {
	f := newKeyRows()
	sel := NewSignal(2)
	tt := NewTester(func() {
		Column().Children(func() {
			Button("Other")
			List(ints(50), self, f.row).RowHeight(20).Select(sel).Style(style.Height(300))
		})
	}, 300, 400)
	f.check(t, "without the focus")
	if err := tt.Focus("Row 0"); err != nil {
		t.Fatal(err)
	}
	f.check(t, "focused", 2)
	runs := f.runs
	tt.Key(0, KeyDown)
	f.check(t, "Down", 3)
	if n := f.runs - runs; n != 2 {
		t.Errorf("Down ran %d rows' bindings, want 2", n)
	}
	sel.Set(7)
	tt.Frame()
	f.check(t, "the app chose", 7)
	if err := tt.Focus("Other"); err != nil {
		t.Fatal(err)
	}
	f.check(t, "the focus gone")
	if !tt.Focused("Other") {
		t.Fatal("Other has not the focus")
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("untracked reads %v", u)
	}
}

func TestListRowFocusedSelectMany(t *testing.T) {
	f := newKeyRows()
	set := NewSet[int]()
	tt := NewTester(func() {
		List(ints(50), self, f.row).RowHeight(20).SelectMany(set)
	}, 300, 400)
	if err := tt.Focus("Row 0"); err != nil {
		t.Fatal(err)
	}
	// The keys are on no row yet, though the key of none is row 0's.
	f.check(t, "focused, the keys on none")
	tt.Key(0, KeyDown)
	f.check(t, "Down", 0)
	tt.Key(Shift, KeyDown)
	tt.Key(Shift, KeyDown)
	f.check(t, "Shift+Down twice", 2)
	if got := set.PeekKeys(); len(got) != 3 {
		t.Errorf("chosen %v", got)
	}
	clickWith(tt, "Row 6", Cmd)
	f.check(t, "Cmd-click", 6)
}

func TestListRowFocusedNoSelection(t *testing.T) {
	f := newKeyRows()
	tt := NewTester(func() {
		List(ints(50), self, f.row).RowHeight(20).Focusable()
	}, 300, 400)
	if err := tt.Focus("Row 0"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyDown)
	f.check(t, "a list choosing none")
}

func TestTreeRowFocused(t *testing.T) {
	on := map[int]bool{}
	sel := NewSignal(0)
	tt := NewTester(func() {
		Tree(ints(5), self, func(int) []int { return nil }, func(i int, r TreeRow) {
			Textf("item %d", i)
			Effect(func() { on[i] = r.Focused() })
		}).Select(sel)
	}, 300, 400)
	if err := tt.Focus("item 0"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyDown)
	if !on[1] || on[0] {
		t.Errorf("Down: focused %v, want item 1", on)
	}
}

func TestGridViewCellFocused(t *testing.T) {
	on := map[int]bool{}
	sel := NewSignal(0)
	tt := NewTester(func() {
		GridView(ints(20), self, func(i int, r ListRow) {
			Text(fmt.Sprint("cell ", i))
			Effect(func() { on[i] = r.Focused() })
		}).CellSize(50, 50).Select(sel)
	}, 300, 400)
	if on[0] {
		t.Error("focused before the grid has the focus")
	}
	if err := tt.Focus("cell 0"); err != nil {
		t.Fatal(err)
	}
	if !on[0] {
		t.Errorf("focused %v, want cell 0", on)
	}
	tt.Key(0, KeyRight)
	if !on[1] || on[0] {
		t.Errorf("Right: focused %v, want cell 1", on)
	}
}
