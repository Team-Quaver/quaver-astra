package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// What applying a Style costs: mounting 1,000 boxes in a Show and
// removing them (a frame, empty), with each way of styling them, and a binding restyling
// elements every frame. Compare each with BenchmarkStyleMountBare for the
// cost of the style alone; ns/box is per element.

var benchCard = style.Of(style.Gap(8), style.Padding(4, 8), style.Radius(6), style.Background(style.Palette.Surface), style.Width(style.Fill))

const benchBoxes = 1000

func benchMount(b *testing.B, box func(i int)) {
	on := NewSignal(false)
	t := NewTester(func() {
		Show(on, func() {
			for i := range benchBoxes {
				box(i)
			}
		})
	}, 800, 600)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		on.Set(true)
		on.Set(false)
		t.Frame() // recycles the nodes, sweeps the styles
	}
	b.StopTimer()
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/benchBoxes, "ns/box")
}

func BenchmarkStyleMountBare(b *testing.B) {
	benchMount(b, func(int) { Box() })
}

// A style of a package variable, the same for every box.
func BenchmarkStyleMountShared(b *testing.B) {
	benchMount(b, func(int) { Box().Style(benchCard) })
}

// Two calls, the second merging over the first.
func BenchmarkStyleMountTwoLayers(b *testing.B) {
	benchMount(b, func(int) { Box().Style(benchCard).Style(style.Width(40)) })
}

// A literal different for each box.
func BenchmarkStyleMountVaried(b *testing.B) {
	benchMount(b, func(i int) { Box().Style(style.Width(float32(i)), style.Background(style.Palette.Surface)) })
}

// A function giving the style, which the box then follows.
func BenchmarkStyleMountBound(b *testing.B) {
	benchMount(b, func(int) { Box().Style(style.Dynamic(func() style.Attr { return benchCard })) })
}

// benchRestyle runs frames in which a binding of each of n boxes gives
// a style that follows a signal: a color, one of two, or a width, new
// each frame as an animated one.
func benchRestyle(b *testing.B, n int, width bool) {
	v := NewSignal(0)
	colors := [2]style.Color{style.RGB(200, 40, 40), style.RGB(40, 200, 40)}
	t := NewTester(func() {
		Column().Children(func() {
			for range n {
				Box().Style(benchCard).Style(style.Dynamic(func() style.Attr {
					i := v.Get()
					if width {
						return style.Width(10 + float32(i)/64)
					}
					return style.Background(colors[i%2])
				}))
			}
		})
	}, 800, 600)
	t.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 1; b.Loop(); i++ {
		v.Set(i)
		t.Frame()
	}
}

func BenchmarkStyleRestyleColor1(b *testing.B)    { benchRestyle(b, 1, false) }
func BenchmarkStyleRestyleColor1000(b *testing.B) { benchRestyle(b, 1000, false) }
func BenchmarkStyleRestyleWidth1(b *testing.B)    { benchRestyle(b, 1, true) }
func BenchmarkStyleRestyleWidth1000(b *testing.B) { benchRestyle(b, 1000, true) }
