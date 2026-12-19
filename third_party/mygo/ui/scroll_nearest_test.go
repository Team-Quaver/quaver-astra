package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// NearestContainer scrolls only the innermost container around the
// element, as the web's container: "nearest": the page around it stays.
func TestScrollIntoViewNearestContainer(t *testing.T) {
	for _, smooth := range []bool{false, true} {
		outer, inner := NewScrollState(), NewScrollState()
		var row Element
		tt := nestedTester(outer, inner, &row)
		outer.ScrollTo(0, 40)
		tt.Frame()
		o := ScrollIntoViewOptions{Align: style.Center, NearestContainer: true}
		if smooth {
			a := Smooth
			o.Animation = &a
		}
		row.ScrollIntoView(o)
		tt.Advance(2 * time.Second)
		// Row 8's middle, 425 DIPs into the inner container's content,
		// at the middle of its 150: 350.
		if math.Abs(float64(inner.Y()-350)) > 0.01 || outer.Y() != 40 {
			t.Errorf("smooth %v: inner at %v, outer at %v; want 350, 40", smooth, inner.Y(), outer.Y())
		}
	}
}

// The scope stays at the innermost container though it has nothing to
// scroll: the containers around it don't move.
func TestScrollIntoViewNearestContainerFits(t *testing.T) {
	outer := NewScrollState()
	var row Element
	tt := NewTester(func() {
		ScrollView().TrackScroll(outer).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(300), style.NoShrink(true))
			ScrollView().Style(style.Height(150), style.NoShrink(true)).Children(func() {
				Box().Label("row").Ref(&row).Style(style.Height(50), style.NoShrink(true))
			})
			Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 200, 200)
	tt.Frame()
	row.ScrollIntoView(ScrollIntoViewOptions{NearestContainer: true})
	tt.Frame()
	if outer.Y() != 0 {
		t.Errorf("outer at %v; want 0", outer.Y())
	}
	// Without it, the page scrolls the row into view.
	row.ScrollIntoView(ScrollIntoViewOptions{})
	tt.Frame()
	if outer.Y() == 0 {
		t.Error("without NearestContainer, the outer container didn't scroll")
	}
}
