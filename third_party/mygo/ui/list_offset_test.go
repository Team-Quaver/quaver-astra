package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
)

type mixedRow struct {
	key  string
	h    float32
	text string
}

// mixedRows are sections of rows of mixed heights, each headed by a row
// of its own height.
func mixedRows() []mixedRow {
	var out []mixedRow
	for g := range 20 {
		out = append(out, mixedRow{key: fmt.Sprintf("g%d", g), h: 28})
		for i := range 7 {
			h := float32(20)
			if i%3 == 0 {
				h = 34
			}
			out = append(out, mixedRow{key: fmt.Sprintf("g%d/%d", g, i), h: h})
		}
	}
	return out
}

// A List of rows of mixed heights keeps its offset as its items function
// runs again, returning the same items, or an item changed whose height
// did not, with or without headers, and a ScrollTo after lands where it
// says (#3461).
func TestListKeepsOffsetAsItemsRunAgain(t *testing.T) {
	for _, tc := range []struct {
		name    string
		headers bool
		change  bool
	}{
		{name: "same items"},
		{name: "headers", headers: true},
		{name: "item changed", change: true},
		{name: "headers, item changed", headers: true, change: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rev, st := NewSignal(0), NewScrollState()
			fixed := mixedRows()
			src := func() []mixedRow {
				if rev.Get() == 0 || !tc.change {
					return fixed
				}
				changed := append([]mixedRow(nil), fixed...)
				changed[13].text = "changed"
				return changed
			}
			tt := NewTester(func() {
				l := List(src, func(r mixedRow) string { return r.key }, func(r mixedRow, _ ListRow) {
					Text(r.key + r.text).Style(style.Height(r.h))
				})
				if tc.headers {
					l.Header(func(r mixedRow) bool { return r.h == 28 })
				}
				l.Style(style.Height(300)).TrackScroll(st)
			}, 300, 400)
			tt.Frame()
			st.ScrollTo(0, 120)
			tt.Frame()
			tt.Frame()
			if st.Y() != 120 {
				t.Fatalf("ScrollTo landed at %v", st.Y())
			}
			top, ok := tt.Find("g1/5")
			if !ok {
				t.Fatal("row g1/5 is not made")
			}
			was := top.Y
			for r := 1; r <= 3; r++ {
				rev.Set(r)
				tt.Frame()
				if st.Y() != 120 {
					t.Fatalf("run %d: the offset moved to %v, want 120", r, st.Y())
				}
				if el, ok := tt.Find("g1/5"); !ok || el.Y != was {
					t.Fatalf("run %d: row g1/5 moved from %v to %v", r, was, el.Y)
				}
			}
			st.ScrollTo(0, 200)
			tt.Frame()
			tt.Frame()
			if st.Y() != 200 {
				t.Fatalf("ScrollTo after landed at %v, want 200", st.Y())
			}
		})
	}
}
