package ui

import (
	"fmt"
	"slices"
	"testing"
)

func TestListShiftRangeUpdatesEdges(t *testing.T) {
	if macKeys {
		t.Skip("macOS uses its own range-selection behavior")
	}
	const rows = 1000
	items := ints(rows)
	source := NewSignalFunc(items, nil)
	selected := NewSet[int]()
	reads := 0
	tt := NewTester(func() {
		List(source, func(i int) int {
			reads++
			return i
		}, func(i int, _ ListRow) { Textf("Row %d", i) }).RowHeight(24).SelectMany(selected).Label("Files")
	}, 480, 360)
	defer tt.Close()
	if err := tt.Click("Row 0"); err != nil {
		t.Fatal(err)
	}
	tt.Key(Shift, KeyEnd)
	if selected.PeekLen() != rows {
		t.Fatalf("selected %d rows, want %d", selected.PeekLen(), rows)
	}

	reads = 0
	tt.Key(Shift, KeyUp)
	if selected.PeekLen() != rows-1 || selected.PeekHas(rows-1) {
		t.Fatal("Shift+Up did not remove just the last row")
	}
	if reads >= rows {
		t.Errorf("one edge move read %d keys", reads)
	}
	tt.Key(Shift, KeyDown)

	// An application can replace a member of the set without changing its length.
	selected.Delete(2)
	selected.Add(rows + 1)
	tt.Key(Shift, KeyUp)
	if !selected.PeekHas(2) || selected.PeekHas(rows+1) || selected.PeekHas(rows-1) {
		t.Fatal("range reused an externally modified selection")
	}

	changed := slices.Clone(items)
	changed[2] = rows + 2
	source.Set(changed)
	tt.Frame()
	tt.Key(Shift, KeyDown)
	if selected.PeekHas(2) || !selected.PeekHas(rows+2) || selected.PeekLen() != rows {
		t.Fatal("range reused rows from the previous data generation")
	}
}

func TestListShiftRangeSkipsHeaders(t *testing.T) {
	if macKeys {
		t.Skip("macOS uses its own range-selection behavior")
	}
	selected := NewSet[int]()
	tt := NewTester(func() {
		List(NewSignalFunc(ints(30), nil), self, func(i int, _ ListRow) { Textf("Row %d", i) }).
			RowHeight(24).SelectMany(selected).Header(func(i int) bool { return i%10 == 0 })
	}, 480, 900)
	defer tt.Close()
	if err := tt.Click("Row 1"); err != nil {
		t.Fatal(err)
	}
	// Within the first section the range is cached; the next keys cross
	// the header of the second one.
	for range 14 {
		tt.Key(Shift, KeyDown)
	}
	if selected.PeekHas(10) || selected.PeekLen() != 15 {
		t.Fatalf("chose %d items, header 10 among them: %v; want the 15 rows from 1 to 16", selected.PeekLen(), selected.PeekHas(10))
	}
}

func TestListShiftRangeFollowsPlainSliceEdits(t *testing.T) {
	if macKeys {
		t.Skip("macOS uses its own range-selection behavior")
	}
	items := ints(30)
	selected := NewSet[int]()
	tt := NewTester(func() {
		List(items, self, func(i int, _ ListRow) { Textf("Row %d", i) }).RowHeight(24).SelectMany(selected)
	}, 480, 360)
	defer tt.Close()
	if err := tt.Click("Row 0"); err != nil {
		t.Fatal(err)
	}
	tt.Key(Shift, KeyEnd)
	items[2] = 31
	tt.Key(Shift, KeyUp)
	if selected.PeekHas(2) || !selected.PeekHas(31) || selected.PeekHas(29) || selected.PeekLen() != 29 {
		t.Fatal("selection did not follow the plain slice edit")
	}
}

func BenchmarkListShiftRange(b *testing.B) {
	if macKeys {
		b.Skip("macOS uses its own range-selection behavior")
	}
	for _, rows := range []int{5_000, 50_000, 150_000} {
		b.Run(fmt.Sprint(rows), func(b *testing.B) {
			source := NewSignalFunc(ints(rows), nil)
			selected := NewSet[int]()
			reads := 0
			tt := NewTester(func() {
				List(source, func(i int) int {
					reads++
					return i
				}, func(i int, _ ListRow) { Textf("Row %d", i) }).RowHeight(24).SelectMany(selected)
			}, 480, 360)
			defer tt.Close()
			if err := tt.Click("Row 0"); err != nil {
				b.Fatal(err)
			}
			tt.Key(Shift, KeyEnd)
			if selected.PeekLen() != rows {
				b.Fatalf("selected %d rows, want %d", selected.PeekLen(), rows)
			}
			reads = 0
			for i := 0; b.Loop(); i++ {
				key, want := KeyUp, rows-1
				if i%2 != 0 {
					key, want = KeyDown, rows
				}
				tt.Key(Shift, key)
				if selected.PeekLen() != want {
					b.Fatalf("selected %d rows, want %d", selected.PeekLen(), want)
				}
			}
			b.ReportMetric(float64(reads)/float64(b.N), "row-key-reads/key")
		})
	}
}
