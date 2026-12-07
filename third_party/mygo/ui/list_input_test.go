package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// A click on a row chooses it in a split's pane as in a column (#364).
func TestListChangedInSplit(t *testing.T) {
	rows := []string{"row 0", "row 1", "row 2"}
	for _, place := range []string{"column", "SplitVertical", "Split"} {
		sel := NewSignal("")
		var changes []string
		list := func() {
			List(rows, func(s string) string { return s }, func(s string, r ListRow) { Text(s) }).
				Select(sel).Style(style.Grow(1))
		}
		tt := NewTester(func() {
			Watch(sel.Get, func(s, _ string) { changes = append(changes, s) })
			size := NewSignal[float32](60)
			switch place {
			case "column":
				Column().Style(style.Grow(1), style.Height(style.Fill)).Children(list)
			case "SplitVertical":
				SplitVertical(size, list, func() { Text("other") }).Style(style.Grow(1))
			case "Split":
				Split(size, func() { Text("other") }, list).Style(style.Grow(1))
			}
		}, 300, 300)
		changes = nil
		if err := tt.Click("row 1"); err != nil {
			t.Fatal(err)
		}
		if sel.Peek() != "row 1" || len(changes) != 1 {
			t.Errorf("%s: chose %q, changes %q", place, sel.Peek(), changes)
		}
	}
}

// A click on a row, and the first letters of another typed before the
// window draws a frame, as macOS delivers them: the click applies before
// the list takes the typing.
func TestListClickThenTypeInOneFrame(t *testing.T) {
	words := []string{"alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf", "hotel"}
	label := func(i int) string { return fmt.Sprintf("%s %d", words[i%len(words)], i) }
	items := make([]int, 100)
	for i := range items {
		items[i] = i
	}
	chosen := NewSignal(-1)
	tt := NewTester(func() {
		List(items, func(i int) int { return i }, func(i int, r ListRow) {
			Text(label(i)).Style(style.Padding(6, 10))
		}).Select(chosen).RowLabel(label).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 300, 300)
	r, ok := tt.Find("alpha 0")
	if !ok {
		t.Fatal("no row alpha 0")
	}
	x, y := float64(r.X+r.W/2), float64(r.Y+r.H/2)
	events := []platform.SurfaceEvent{
		{Kind: platform.PointerMove, X: x, Y: y},
		{Kind: platform.PointerDown, X: x, Y: y, Clicks: 1},
		{Kind: platform.PointerUp, X: x, Y: y, Clicks: 1},
	}
	for _, k := range []Key{KeyH, KeyO, KeyT} {
		events = append(events,
			platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(k)},
			platform.SurfaceEvent{Kind: platform.KeyReleased, Key: platform.Key(k)})
	}
	for _, ev := range events {
		tt.e.event(ev)
	}
	tt.Frame()
	if chosen.Peek() != 7 {
		t.Errorf("clicking alpha 0 and typing hot chose %d, want 7 (hotel 7)", chosen.Peek())
	}
}
