package chart

import (
	"fmt"
	"math"
	"testing"
)

func bandTickLabels(n int) []string {
	labels := make([]string, n)
	for i := range labels {
		labels[i] = fmt.Sprintf("model-%05d", i)
	}
	return labels
}

func TestBandTicksMatchBandCenters(t *testing.T) {
	for _, tc := range []struct {
		name                string
		n                   int
		inner, outer, align float32
	}{
		{"empty", 0, 0, 0, .5},
		{"single", 1, .19, .37, .5},
		{"unpadded", 7, 0, 0, .5},
		{"start-aligned", 97, .47, .29, 0},
		{"end-aligned", 97, .47, .29, 1},
		{"zero-width", 17, 1, .37, .5},
		{"large", 20000, .19, .37, .5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scale := NewBand(bandTickLabels(tc.n)...).Padding(tc.inner, tc.outer)
			scale.Align = tc.align
			got := scale.Ticks()
			if got == nil || len(got) != len(scale.Labels) {
				t.Fatalf("Ticks() returned nil or the wrong length: %d, want %d", len(got), len(scale.Labels))
			}
			for i, tick := range got {
				if at := scale.At(i); math.Float32bits(tick.At) != math.Float32bits(at) || tick.Value != float64(i) || tick.Label != scale.Labels[i] {
					t.Fatalf("Ticks()[%d] = %+v, want At=%v Value=%d Label=%q", i, tick, at, i, scale.Labels[i])
				}
			}
		})
	}
}

var bandTicksSink []Tick

func BenchmarkBandTickGeneration(b *testing.B) {
	for _, n := range []int{0, 20, 2000, 20000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			scale := NewBand(bandTickLabels(n)...).Padding(.19, .37)
			b.ReportAllocs()
			for b.Loop() {
				bandTicksSink = scale.Ticks()
			}
		})
	}
}
