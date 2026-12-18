package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
)

// BenchmarkPlaceDiffSeparators measures placing the same visible separators,
// both when their UI elements are already mounted and when they need building.
func BenchmarkPlaceDiffSeparators(b *testing.B) {
	for _, tc := range []struct {
		name       string
		connectors bool
		cold       bool
	}{
		{"split_reuse", false, false},
		{"split_create", false, true},
		{"connectors_reuse", true, false},
		{"connectors_create", true, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			old, nw := accessDiff()
			built := 0
			d := &DiffState{
				Old: NewBuffer(old), New: NewBuffer(nw), Connectors: tc.connectors,
				RenderSeparator: func(el ui.Element, s *DiffSeparator) {
					built++
					DefaultSeparator(el, s)
				},
			}
			tt := newTester(func() { DiffView(d).Style(fillStyle) }, 900, 600)
			tt.Frame()
			place := func() {
				ed := &d.eds[1]
				if !tc.connectors {
					d.placeSeparators(ed, 0, max(d.width-ed.trackWidth(), 0), -1)
					return
				}
				w := d.split.widths(d.width)
				d.placeSeparators(&d.eds[0], 0, w[0], 0)
				d.placeSeparators(ed, w[0]+d.split.gapW(), max(w[1]-ed.trackWidth(), 0), 1)
			}
			clearSeparators := func() {
				for key, n := range d.elems {
					if strings.HasPrefix(key, "separator ") {
						n.drop()
						delete(d.elems, key)
					}
				}
			}
			clearSeparators()
			before := built
			place()
			want := built - before
			if want == 0 {
				b.Fatal("fixture did not build any visible separators")
			}
			before = built
			b.ReportAllocs()
			for b.Loop() {
				if tc.cold {
					b.StopTimer()
					clearSeparators()
					b.StartTimer()
				}
				place()
			}
			got := built - before
			if !tc.cold {
				want = 0
			}
			if got != want*b.N {
				b.Fatalf("built %d separators, want %d", got, want*b.N)
			}
			b.ReportMetric(float64(want), "builds/op")
		})
	}
}

// BenchmarkDiffSeparatorScrollReady scrolls a large diff after the background
// comparison and initial separator layout have finished.
func BenchmarkDiffSeparatorScrollReady(b *testing.B) {
	for _, tc := range []struct {
		name   string
		layout DiffLayout
	}{{"split", DiffSplit}, {"unified", DiffUnified}} {
		b.Run(tc.name, func(b *testing.B) {
			tt := newFitBench(20_000, tc.layout, false)
			d := tt.diffs[0]
			wait.Until(b, "the background comparison", func() bool { return !d.Comparing() })
			tt.Frame()
			hasSeparator := false
			for k := range d.elems {
				if strings.HasPrefix(k, "separator ") {
					hasSeparator = true
					break
				}
			}
			if !hasSeparator {
				b.Fatal("fixture has no visible separator")
			}
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				dy := float32(61)
				if i/200%2 == 1 {
					dy = -61
				}
				tt.Scroll(700, 400, 0, dy)
			}
		})
	}
}
