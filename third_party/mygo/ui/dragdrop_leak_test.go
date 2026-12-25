package ui

import (
	"runtime"
	"testing"
	"weak"
)

// TestRemovedSourcesAndTargetsGo removes elements that drag and take
// values, at a new node each time: their records go with them, and so
// does what their closures hold, as the list of DragRows (#4131).
func TestRemovedSourcesAndTargetsGo(t *testing.T) {
	const cycles = 50
	var alive []weak.Pointer[ListElement[treeEntry[int], int]]
	show := NewSignal(false)
	padding := 0 // moves the elements to new nodes each cycle
	tt := NewTester(func() {
		Show(show, func() {
			for range padding {
				Box()
			}
			list := Tree([]int{1}, func(id int) int { return id }, func(int) []int { return nil },
				func(int, TreeRow) { Text("Willow") })
			list.DragRows(func([]int) any { return nil })
			alive = append(alive, weak.Make(list.ListElement))
			Box().DragFrom(func() any { return 1 }).OnDrop(func(int, Point) {})
		})
	}, 360, 240)
	defer tt.Close()
	for cycle := 1; cycle <= cycles; cycle++ {
		show.Set(true)
		tt.Frame()
		show.Set(false)
		tt.Frame()
		padding = cycle
	}
	if d, ok := tt.e.gesture.(*dragger); ok && len(d.sources) != 0 {
		t.Errorf("%d drag sources left of elements removed", len(d.sources))
	}
	if dr := tt.e.madeDrops(); dr != nil && len(dr.targets) != 0 {
		t.Errorf("%d drop targets left of elements removed", len(dr.targets))
	}
	runtime.GC()
	runtime.GC()
	kept := 0
	for _, p := range alive {
		if p.Value() != nil {
			kept++
		}
	}
	if kept != 0 {
		t.Errorf("%d of %d removed lists still reachable", kept, len(alive))
	}
}
