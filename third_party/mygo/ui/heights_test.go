package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

func TestRowHeightsShift(t *testing.T) {
	const n = 5*heightBlock + 9
	for _, step := range []int{1, 3, 67} {
		for _, d := range []int{-n, -129, -65, -64, -63, -1, 0, 1, 63, 64, 65, 129, n} {
			got, want := rowHeights{n: n}, rowHeights{n: n}
			for i := 0; i < n; i += step {
				if i/heightBlock == 2 {
					continue
				}
				h := float32(i%37) / 3
				got.setE(i, h, 42, 800)
				want.set(i+d, h)
			}
			got.index()
			got.shift(d)
			if !slices.Equal(got.ids, want.ids) || !slices.EqualFunc(got.blocks, want.blocks, func(a, b *heights) bool { return *a == *b }) {
				t.Fatalf("step %d shift %d: shifted blocks differ from fresh estimates", step, d)
			}
			for i := 0; i <= n; i++ {
				if got.top(i, 2) != want.top(i, 2) {
					t.Fatalf("step %d shift %d: row %d offset", step, d, i)
				}
			}
		}
	}
}

func TestListShiftKeepsRowOffset(t *testing.T) {
	data := ints(600)
	items := NewSignalFunc(data[100:], nil)
	var list *ListElement[int, int]
	tt := NewTester(func() {
		list = List(items, self, func(i int, r ListRow) { Textf("Event %d", i).Style(style.Height(float32(20 + i%3*7))) }).Style(style.Grow(1))
	}, 800, 600)
	tt.Frame()
	list.v.setRowPlace(200, 7)
	tt.Frame()
	for _, start := range []int{99, 34, 100, 0, 100} {
		items.Set(data[start:])
		tt.Frame()
		v := list.v
		if v.anchorKey != data[300] || v.off != 7 || v.anchor != 300-start {
			t.Fatalf("start %d: anchor %d key %d offset %v", start, v.anchor, v.anchorKey, v.off)
		}
	}
}

func BenchmarkRowHeightsShift(b *testing.B) {
	for _, n := range []int{100, 5000, 20000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			hs := rowHeights{n: n + 1}
			for i := range n {
				hs.setE(i, float32(20+i%3*7), 1, 800)
			}
			d := 1
			b.ReportAllocs()
			for b.Loop() {
				hs.shift(d)
				d = -d
			}
		})
	}
}
