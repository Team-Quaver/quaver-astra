package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// What the frame showed, an element's size and where a ScrollState's
// container is, is written in one batch: a watch reading both runs once
// per frame, with both as the frame showed them, never the new size with
// the last frame's scroll place.
func TestPostFrameSignalsInOneBatch(t *testing.T) {
	s := NewScrollState()
	h := NewSignal[float32](200)
	type seen struct{ h, y, maxY float32 }
	var runs []seen
	tt := NewTester(func() {
		view := ScrollView().TrackScroll(s).Style(style.Width(style.Fill), style.NoShrink(true),
			style.Dynamic(func() style.Attr { return style.Height(h.Get()) }))
		view.Children(func() {
			Box().Style(style.Height(500), style.NoShrink(true))
		})
		size := view.Size()
		Watch(func() seen { return seen{size.Get().Height, s.Y(), s.MaxY()} }, func(v, _ seen) {
			runs = append(runs, v)
		})
	}, 200, 400)
	tt.Frame()
	runs = nil
	h.Set(100)
	tt.Frame()
	if len(runs) != 1 || runs[0] != (seen{100, 0, 400}) {
		t.Errorf("a resize frame ran the watch with %v, want once with {100 0 400}", runs)
	}
}
