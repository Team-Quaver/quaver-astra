package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
)

// scrollRows is a scroll view of rows that are not virtualized, each a
// label bound to a signal of its own, and its bottom margin to another.
type scrollRows struct {
	labels  []*Signal[string]
	margins []*Signal[float32]
	// texts has the labels be the scroll view's children, not rows'.
	texts bool
	rows  []Element
	words []Element
}

func newScrollRows(n int, texts bool) *scrollRows {
	v := &scrollRows{texts: texts, rows: make([]Element, n), words: make([]Element, n)}
	for i := range n {
		v.labels = append(v.labels, NewSignal(fmt.Sprintf("Row %d", i)))
		v.margins = append(v.margins, NewSignal[float32](0))
	}
	return v
}

func (v *scrollRows) view() {
	ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		for i, l := range v.labels {
			if v.texts {
				v.words[i] = Text(l).Style(style.MarginBottom(v.margins[i]))
				v.rows[i] = v.words[i]
				continue
			}
			v.rows[i] = Row().Style(style.Gap(8), style.Padding(4, 8), style.MarginBottom(v.margins[i])).Children(func() {
				v.words[i] = Text(l).Style(style.Grow(1))
				Button("Open")
			})
		}
	})
}

// fresh returns a tester of the rows as they are now, laid out at once.
func (v *scrollRows) fresh() (*Tester, *scrollRows) {
	w := newScrollRows(len(v.labels), v.texts)
	for i := range v.labels {
		w.labels[i].Set(v.labels[i].Peek())
		w.margins[i].Set(v.margins[i].Peek())
	}
	return NewTester(w.view, 300, 400), w
}

// sameAsFresh fails t unless every row has the box a layout from scratch
// gives it, and every label, shown, the box it has there.
func (v *scrollRows) sameAsFresh(t *testing.T, tt *Tester, what string) {
	t.Helper()
	ft, w := v.fresh()
	defer ft.Close()
	box := func(tt *Tester, el Element) Rect {
		n := tt.e.n(el.node())
		return Rect{n.x, n.y, n.w, n.h}
	}
	for i := range v.rows {
		if got, want := box(tt, v.rows[i]), box(ft, w.rows[i]); got != want {
			t.Fatalf("%s: row %d is at %+v, laid out from scratch at %+v", what, i, got, want)
		}
	}
	for _, i := range []int{0, len(v.rows) / 2, len(v.rows) - 1} {
		if got, want := v.words[i].LayoutBounds(), w.words[i].LayoutBounds(); got != want {
			t.Fatalf("%s: the label of row %d is at %+v, laid out from scratch at %+v", what, i, got, want)
		}
	}
}

// A row of a long column that changes keeps the box it had, or not: the
// column lays out as a layout from scratch would.
func TestColumnRowChangesInPlace(t *testing.T) {
	for _, texts := range []bool{false, true} {
		v := newScrollRows(300, texts)
		tt := NewTester(v.view, 300, 400)
		step := func(what string, change func()) {
			t.Helper()
			change()
			tt.Frame()
			v.sameAsFresh(t, tt, fmt.Sprintf("texts %v, %s", texts, what))
		}
		step("a row in view keeps its size", func() { v.labels[3].Set("Changed") })
		step("a row out of view keeps its size", func() { v.labels[150].Set("Changed") })
		step("a row in view grows", func() { v.labels[4].Set("Two\nlines") })
		step("a row out of view grows", func() { v.labels[200].Set("Two\nlines") })
		step("a row out of view shrinks back", func() { v.labels[200].Set("One line") })
		// Its margin, which places the rows after it, changes as its
		// text does, its own box the same.
		step("a row's margin changes", func() { v.margins[5].Set(12) })
		step("a row's margin and label change", func() {
			v.margins[6].Set(20)
			v.labels[6].Set("Changed too")
		})
		step("a row out of view's margin changes", func() { v.margins[250].Set(30) })
		step("the last row changes", func() { v.labels[299].Set("The end") })
		tt.Close()
	}
}

// A row of a long column that changes and keeps its size lays out alone:
// the column does not lay its other rows out again, nor measure them,
// however many there are (#3453).
func TestColumnRowKeepingItsSizeLaysOutAlone(t *testing.T) {
	for _, texts := range []bool{false, true} {
		for _, at := range []string{"in view", "out of view"} {
			var stats []Stats
			for _, n := range []int{100, 1000} {
				v := newScrollRows(n, texts)
				tt := NewTester(v.view, 300, 400)
				i := 2
				if at == "out of view" {
					i = n / 2
				}
				before := tt.Stats()
				v.labels[i].Set("Changed")
				tt.Frame()
				stats = append(stats, diff(tt.Stats(), before))
				tt.Close()
			}
			if stats[0] != stats[1] {
				t.Errorf("texts %v, a row %s changing: with 100 rows %+v, with 1,000 %+v", texts, at, stats[0], stats[1])
			}
			// The row in view lays out what is in it; the one out of view
			// stays deferred, and a text lays out no children. The scroll
			// view, which would walk all its rows, does not lay out.
			want := 0
			if !texts && at == "in view" {
				want = 1
			}
			if s := stats[1]; s.Arranged != want || s.Measured > 4 {
				t.Errorf("texts %v, a row %s changing: arranged %d and measured %d nodes, want %d arranged, the row's alone measured", texts, at, s.Arranged, s.Measured, want)
			}
		}
	}
}
