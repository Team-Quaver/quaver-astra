package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// A row's RowLabel name follows the signals its function reads, as a
// Label given a function does, in a List and in a Table's rows.
func TestRowLabelFollowsWhatItReads(t *testing.T) {
	for _, table := range []bool{false, true} {
		status := NewSignal("pending")
		label := func(s string) string { return s + ", " + status.Get() }
		tt := NewTester(func() {
			if table {
				Table([]string{"a.go", "b.go"}, func(s string) string { return s }, []TableColumn{{Title: "Name"}}, func(s string, col int) {
					Text(s)
				}).RowLabel(label).Style(style.Grow(1))
				return
			}
			List([]string{"a.go", "b.go"}, func(s string) string { return s }, func(s string, r ListRow) {
				Text(s)
			}).RowLabel(label).Style(style.Grow(1))
		}, 400, 300)
		tt.Frame()
		if _, ok := tt.AccessNamed("a.go, pending"); !ok {
			t.Fatalf("table %v: the row is not named as made", table)
		}
		status.Set("modified")
		tt.Frame()
		if _, ok := tt.AccessNamed("a.go, modified"); !ok {
			_, stale := tt.AccessNamed("a.go, pending")
			t.Errorf("table %v: the row's name did not follow its signal; still the first: %v", table, stale)
		}
	}
}

// A row the row function names with Label keeps that name, as it is made,
// as what it reads changes and as the row is placed again, while
// RowLabel's names still serve type-ahead.
func TestRowLabelKeepsTheRowsOwnLabel(t *testing.T) {
	status := NewSignal("pending")
	items := NewSignalFunc([]string{"a.go", "b.go"}, slices.Equal[[]string])
	chosen := NewSignal("")
	tt := NewTester(func() {
		List(items, func(s string) string { return s }, func(s string, r ListRow) {
			Text(s)
			r.Element().Label(func() string { return s + ", " + status.Get() })
		}).Select(chosen).RowLabel(func(s string) string { return s }).
			Label("files").Style(style.Grow(1))
	}, 400, 300)
	tt.Frame()
	if _, ok := tt.AccessNamed("a.go, pending"); !ok {
		t.Error("as made, the row lost its own Label")
	}
	status.Set("modified")
	tt.Frame()
	if _, ok := tt.AccessNamed("a.go, modified"); !ok {
		t.Error("its signal changed, the row lost its own Label")
	}
	items.Set([]string{"new.go", "a.go", "b.go"}) // a.go placed again, at row 1
	tt.Frame()
	if _, ok := tt.AccessNamed("a.go, modified"); !ok {
		t.Error("placed again, the row lost its own Label")
	}
	tt.Click("a.go, modified")
	tt.Key(0, KeyB)
	tt.Frame()
	if chosen.Peek() != "b.go" {
		t.Errorf("type-ahead chose %q, not b.go", chosen.Peek())
	}
}

// A Tree's and an OutlineTable's rows are named as a List's: the name
// follows what RowLabel reads, and a row's own Label wins.
func TestTreeRowLabel(t *testing.T) {
	kids := func(s string) []string {
		if s == "src" {
			return []string{"a.go"}
		}
		return nil
	}
	for _, outline := range []bool{false, true} {
		status := NewSignal("pending")
		label := func(s string) string { return s + ", " + status.Get() }
		tt := NewTester(func() {
			if outline {
				OutlineTable([]string{"src", "b.go"}, func(s string) string { return s }, kids, []TableColumn{{Title: "Name"}}, func(s string, col int) {
					Text(s)
				}).Expanded(NewSet("src")).RowLabel(label).Style(style.Grow(1))
				return
			}
			Tree([]string{"src", "b.go"}, func(s string) string { return s }, kids, func(s string, r TreeRow) {
				Text(s)
				if s == "b.go" {
					r.Element().Label(func() string { return "own " + status.Get() })
				}
			}).Expanded(NewSet("src")).RowLabel(label).Style(style.Grow(1))
		}, 400, 300)
		tt.Frame()
		if _, ok := tt.AccessNamed("own pending"); !outline && !ok {
			t.Error("as made, a tree row lost its own Label")
		}
		status.Set("modified")
		tt.Frame()
		if _, ok := tt.AccessNamed("a.go, modified"); !ok {
			t.Errorf("outline %v: the row's name did not follow its signal", outline)
		}
		if _, ok := tt.AccessNamed("own modified"); !outline && !ok {
			t.Error("a tree row lost its own Label")
		}
	}
}
