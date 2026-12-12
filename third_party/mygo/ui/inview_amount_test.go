package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestInViewAmount scrolls a card 100 DIPs tall into a container 200
// tall: it counts at a fifth, at half and whole as that much of it shows,
// with a margin as the container grown, more than whole as whole, and an
// invisible element not at all.
func TestInViewAmount(t *testing.T) {
	var view, card Element
	var some, fifth, half, all, over, grown, invisible, scaled, scaledHalf Reader[bool]
	var scaledBox Element
	tt := NewTester(func() {
		ScrollView().Ref(&view).Style(style.Height(200)).Children(func() {
			Box().Style(style.Height(195))
			card = Box().Label("card").Style(style.Height(100))
			Box().Style(style.Height(400))
			some, fifth, half, all = card.InView(InViewOptions{}), card.InView(InViewOptions{Amount: 0.2}),
				card.InView(InViewOptions{Amount: 0.5}), card.InView(InViewOptions{Amount: 1})
			over = card.InView(InViewOptions{Amount: 2})
			grown = card.InView(InViewOptions{Amount: 0.5, Margin: style.Edges{Bottom: 50}})
			invisible = Box().Label("hidden").Style(style.Height(10), style.Invisible(true)).InView(InViewOptions{Amount: 0.1})
		})
		// A box scaled twice as large around its center, at the window's
		// top left corner moved 40 left: 35 of its 100 DIPs across show,
		// and 75 of 100 down, a quarter of it, though more than its
		// unscaled area.
		scaledBox = Box().Label("scaled").Style(style.Position(style.Absolute), style.Top(0), style.Width(50), style.Height(50), style.X(-40), style.Scale(2))
		scaled, scaledHalf = scaledBox.InView(InViewOptions{Amount: 0.25}), scaledBox.InView(InViewOptions{Amount: 0.5})
	}, 200, 400)
	tt.Frame()
	tt.Frame()
	if !some.Peek() || fifth.Peek() || half.Peek() || all.Peek() || !grown.Peek() || invisible.Peek() {
		t.Fatalf("5 of 100 DIPs showing: some %v, a fifth %v, half %v, all %v, half within 50 below %v, invisible %v",
			some.Peek(), fifth.Peek(), half.Peek(), all.Peek(), grown.Peek(), invisible.Peek())
	}
	if !scaled.Peek() || scaledHalf.Peek() {
		t.Errorf("a box scaled about its center, a quarter of it showing: a quarter %v, half %v", scaled.Peek(), scaledHalf.Peek())
	}
	id, o := card.node(), InViewOptions{Amount: 0.5, Margin: style.Edges{Top: 20}}
	if allocs := testing.AllocsPerRun(10, func() { tt.e.inViewOf(id, o) }); allocs != 0 {
		t.Errorf("telling whether the card is in view allocated %v times", allocs)
	}
	for _, step := range []struct {
		y                float32
		fifth, half, all bool
	}{
		{25, true, false, false}, // 30 show
		{50, true, true, false},  // 55 show
		{100, true, true, true},  // all of it
	} {
		view.ScrollTo(0, step.y)
		tt.Frame()
		tt.Frame()
		if fifth.Peek() != step.fifth || half.Peek() != step.half || all.Peek() != step.all {
			t.Fatalf("scrolled to %v: a fifth %v, half %v, all %v", step.y, fifth.Peek(), half.Peek(), all.Peek())
		}
	}
	if !over.Peek() {
		t.Error("all of it showing does not count as more than all")
	}
}
