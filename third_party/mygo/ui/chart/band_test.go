package chart

import (
	"fmt"
	"math"
	"testing"
)

func TestBandCoordinates(t *testing.T) {
	for _, tc := range []struct {
		name                string
		count               int
		inner, outer, align float32
	}{
		{"empty", 0, 0, 0, .5},
		{"single", 1, .3, .1, .5},
		{"unpadded", 7, 0, 0, .5},
		{"aligned-start", 11, .13, .63, 0},
		{"aligned-end", 11, .13, .63, 1},
		{"zero-width", 12, 1, .25, .5},
		{"large", 20000, .19, .37, .5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := NewBand(make([]string, tc.count)...).Padding(tc.inner, tc.outer)
			b.Align = tc.align
			n := float32(tc.count)
			step := 1 / max(1, n-tc.inner+2*tc.outer)
			start := (1 - step*(n-tc.inner)) * tc.align
			width := float32(step * (1 - tc.inner))
			if got := b.Width(); math.Float32bits(got) != math.Float32bits(width) {
				t.Fatalf("Width() = %v, want %v", got, width)
			}
			for i := -1; i <= tc.count; i++ {
				lo := start + step*float32(i)
				hi := lo + width
				got := b.Band(i)
				if math.Float32bits(got.Lo) != math.Float32bits(lo) || math.Float32bits(got.Hi) != math.Float32bits(hi) {
					t.Fatalf("Band(%d) = {%v, %v}, want {%v, %v}", i, got.Lo, got.Hi, lo, hi)
				}
				if i >= 0 && i < tc.count {
					if index, ok := b.Index(got.Mid()); !ok || index != i {
						t.Fatalf("Index(Band(%d).Mid()) = %d, %v", i, index, ok)
					}
				}
			}
		})
	}
}

var bandSpanSum float32
var bandTickResults []Tick

func BenchmarkBandSpans(b *testing.B) {
	for _, n := range []int{20, 2000, 20000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			scale := NewBand(make([]string, n)...).Padding(.19, .37)
			var sum float32
			b.ReportAllocs()
			for b.Loop() {
				sum = 0
				for i := range n {
					span := scale.Band(i)
					sum += span.Lo + span.Hi
				}
			}
			bandSpanSum = sum
		})
	}
}

func BenchmarkBandTicks(b *testing.B) {
	for _, n := range []int{20, 2000, 20000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			labels := make([]string, n)
			for i := range labels {
				labels[i] = fmt.Sprintf("model-%05d", i)
			}
			scale := NewBand(labels...).Padding(.19, .37)
			b.ReportAllocs()
			for b.Loop() {
				bandTickResults = scale.Ticks()
			}
		})
	}
}
