package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

func BenchmarkForSnapshot(b *testing.B) {
	type record struct{ ID, Label string }
	for _, n := range []int{100, 3000, 10000} {
		a := make([]record, n)
		for i := range a {
			a[i] = record{fmt.Sprintf("item-%d", i), "online"}
		}
		z := append([]record(nil), a...)
		z[2].Label = "offline"
		for _, tc := range []struct {
			name  string
			other []record
		}{{"Refresh", append([]record(nil), a...)}, {"Change", z}, {"Append", append(append([]record(nil), a...), record{"more", "new"})}} {
			b.Run(fmt.Sprintf("%s%d", tc.name, n), func(b *testing.B) {
				items := NewSignalFunc(a, nil)
				tt := NewTester(func() {
					ScrollView().Style(style.Height(600)).Children(func() { For(items, func(r record) string { return r.ID }, func(r record) { Text(r.Label) }) })
				}, 800, 600)
				tt.Frame()
				b.ReportAllocs()
				for i := 0; b.Loop(); i++ {
					if i%2 == 0 {
						items.Set(tc.other)
					} else {
						items.Set(a)
					}
					tt.Frame()
				}
			})
		}
	}
}

func TestForSnapshotKeys(t *testing.T) {
	items := NewSignalFunc([]string{"a1", "b1", "c1"}, nil)
	made := map[string]int{}
	tt := NewTester(func() {
		Column().Children(func() {
			For(items, func(s string) byte { return s[0] }, func(s string) { made[s]++; Text(s) })
		})
	}, 300, 300)
	tt.Frame()
	for _, tc := range []struct{ in, want []string }{
		{[]string{"c1", "a1", "a2"}, []string{"c1", "a1"}},
		{[]string{"a2", "a1", "c1", "b1"}, []string{"a2", "c1", "b1"}},
		{nil, nil},
		{[]string{"c1", "c2"}, []string{"c1"}},
	} {
		items.Set(tc.in)
		tt.Frame()
		if got := tt.Texts(); !slices.Equal(got, tc.want) {
			t.Fatalf("items %v: got %v, want %v", tc.in, got, tc.want)
		}
	}
	if made["a1"] != 1 || made["a2"] != 1 || made["b1"] != 2 || made["c1"] != 2 || made["c2"] != 0 {
		t.Fatalf("rows built: %v", made)
	}
}

func TestForReplacementLayout(t *testing.T) {
	type entry struct {
		key   int
		label string
	}
	rows := make([]entry, 100)
	for i := range rows {
		rows[i] = entry{i, fmt.Sprintf("row %d", i)}
	}
	create := func(data []entry) (*Tester, *Signal[[]entry]) {
		items := NewSignalFunc(slices.Clone(data), nil)
		tt := NewTester(func() {
			ScrollView().Style(style.Height(420)).Children(func() {
				For(items, func(r entry) int { return r.key }, func(r entry) { Text(r.label) })
			})
		}, 360, 420)
		tt.Frame()
		return tt, items
	}
	tt, signal := create(rows)
	check := func(name string) {
		t.Helper()
		signal.Set(slices.Clone(rows))
		tt.Frame()
		ref, _ := create(rows)
		for i := range 12 {
			got, ok := tt.Find(rows[i].label)
			want, visible := ref.Find(rows[i].label)
			if got != want || ok != visible {
				t.Fatalf("%s: row %d got %v (%t), want %v (%t)", name, i, got, ok, want, visible)
			}
		}
		if !slices.Equal(tt.Image().Pix, ref.Image().Pix) {
			t.Fatalf("%s: rendered pixels differ", name)
		}
	}
	rows[2].label = "offline"
	check("same height")
	rows[2].label = "line one\nline two\nline three"
	check("taller")
	rows[2].label = "online"
	check("shorter")
	rows[0], rows[1] = rows[1], rows[0]
	rows[3].label = "changed during reorder"
	check("reorder")
	rows[3].label = "new first"
	rows[7].label = "new second"
	check("two changes")
	rows[95].label = "below the fold"
	check("offscreen")
	rows = rows[1:]
	check("remove")
}

// A text row replaced by one as high keeps its slot: the column doesn't
// lay out again. One of another height does.
func TestForReplacementKeepsSlot(t *testing.T) {
	rows := make([]string, 100)
	for i := range rows {
		rows[i] = fmt.Sprintf("%02d online", i)
	}
	items := NewSignalFunc(slices.Clone(rows), nil)
	tt := NewTester(func() {
		ScrollView().Style(style.Height(420)).Children(func() {
			For(items, func(s string) string { return s[:2] }, func(s string) { Text(s) })
		})
	}, 360, 420)
	tt.Frame()
	for _, tc := range []struct {
		row  string
		lays bool
	}{{"02 offline", false}, {"02 online", false}, {"02 two\nlines", true}, {"02 online", true}} {
		rows[2] = tc.row
		items.Set(slices.Clone(rows))
		before := tt.Stats().Arranged
		tt.Frame()
		if lays := tt.Stats().Arranged != before; lays != tc.lays {
			t.Errorf("%q: the column laid out: %t, want %t", tc.row, lays, tc.lays)
		}
		if !tt.HasText(tc.row) {
			t.Errorf("%q is not shown", tc.row)
		}
	}
}
