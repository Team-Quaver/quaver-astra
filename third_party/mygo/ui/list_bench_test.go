package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
)

// listOfMillion is a list of a million rows, each a label and a button,
// of one height.
func listOfMillion(items []int, sel *Signal[int]) func() {
	return func() {
		List(items, self, func(i int, r ListRow) {
			Textf("Row %d", i).Style(style.Grow(1))
			Button("Open")
		}).RowHeight(32).Select(sel)
	}
}

func benchList(b *testing.B, step func(t *Tester, i int)) {
	items := ints(1_000_000)
	t := NewTester(listOfMillion(items, NewSignal(0)), 800, 600)
	t.MoveTo(Point{400, 300})
	before := t.Stats()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		step(t, i)
	}
	d := diff(t.Stats(), before)
	per := func(n int) float64 { return float64(n) / float64(b.N) }
	b.ReportMetric(per(d.Made), "made/op")
	b.ReportMetric(per(d.Bindings), "bindings/op")
	b.ReportMetric(per(d.Measured), "measured/op")
	b.ReportMetric(per(d.Shaped), "shaped/op")
	b.ReportMetric(per(d.Painted), "painted/op")
}

// A step of the wheel, two rows' worth, down and back: two rows come into
// view and two go.
func BenchmarkList1MScroll(b *testing.B) {
	benchList(b, func(t *Tester, i int) {
		dy := float32(64)
		if i%40 >= 20 {
			dy = -64
		}
		t.Scroll(Point{400, 300}, 0, dy)
	})
}

// A jump far away, as the scroll bar dragged: every row in view is new.
func BenchmarkList1MJump(b *testing.B) {
	benchList(b, func(t *Tester, i int) {
		if i%2 == 0 {
			t.Scroll(Point{400, 300}, 0, 10_000_000)
		} else {
			t.Scroll(Point{400, 300}, 0, -10_000_000)
		}
	})
}

// The choice moves down a row with the keys: two rows change.
func BenchmarkList1MSelect(b *testing.B) {
	benchList(b, func(t *Tester, i int) {
		if i == 0 {
			t.Click("Row 3")
		}
		if i%20 < 10 {
			t.Key(0, KeyDown)
		} else {
			t.Key(0, KeyUp)
		}
	})
}

// Making a list of a million rows and its first frame.
func BenchmarkList1MMount(b *testing.B) {
	items := ints(1_000_000)
	sel := NewSignal(0)
	b.ReportAllocs()
	for b.Loop() {
		t := NewTester(listOfMillion(items, sel), 800, 600)
		t.e.close()
	}
}

// For comparison: the frame-cost fixture's 3,000 rows, made all at once,
// and in a List.
func BenchmarkList3000Mount(b *testing.B) {
	labels := make([]*Signal[string], 3000)
	for i := range labels {
		labels[i] = NewSignal(fmt.Sprintf("Row %d", i))
	}
	b.ReportAllocs()
	for b.Loop() {
		t := NewTester(func() {
			List(labels, func(s *Signal[string]) *Signal[string] { return s }, func(l *Signal[string], r ListRow) {
				Text(l).Style(style.Grow(1))
				Button("Open")
			}).RowHeight(36)
		}, 800, 600)
		t.e.close()
	}
}
