package editor

import (
	"slices"
	"testing"
)

func TestStickyBlocksFastPaths(t *testing.T) {
	a := block{kind: blockDeleted, height: 10, sticky: true, from: 1}
	b := block{kind: blockAnnotation, height: 20, sticky: true, from: 2}
	c := block{kind: blockSeparator, height: 30, sticky: true, from: 3}
	x := block{kind: blockSpacer, height: 40, from: 4}
	for _, tc := range []struct {
		name   string
		in     []block
		want   []block
		allocs float64
	}{
		{"nil", nil, nil, 0},
		{"empty", make([]block, 0, 3), nil, 0},
		{"one-sticky", []block{a}, []block{a}, 0},
		{"one-hidden", []block{x}, nil, 0},
		{"all-sticky", []block{a, b, c}, []block{a, b, c}, 0},
		{"none", []block{x, x, x}, nil, 0},
		{"mixed", []block{x, a, x, b, c, x}, []block{a, b, c}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := slices.Clone(tc.in[:cap(tc.in)])
			var got []block
			allocs := testing.AllocsPerRun(20, func() { got = stickyBlocks(tc.in) })
			if allocs != tc.allocs {
				t.Errorf("filter allocated %v times, want %v", allocs, tc.allocs)
			}
			if !slices.Equal(got, tc.want) || !slices.Equal(tc.in[:cap(tc.in)], before) {
				t.Fatalf("filter changed its input or order: got %+v, input %+v", got, tc.in)
			}
			if len(got) == len(tc.in) {
				if cap(got) != cap(tc.in) || cap(got) > 0 && &got[:cap(got)][0] != &tc.in[:cap(tc.in)][0] {
					t.Error("an unfiltered slice must retain its original backing array")
				}
			} else if len(got) > 0 {
				// Mixed diff blocks need their own filtered slice, not an
				// in-place compaction that corrupts the height snapshot.
				got[0].height++
				if !slices.Equal(tc.in[:cap(tc.in)], before) {
					t.Error("mixed output aliases and mutates the input")
				}
			}
		})
	}
}
