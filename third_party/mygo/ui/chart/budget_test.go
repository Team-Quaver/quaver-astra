package chart

import (
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestStreamingRepaintsOnlyThePlot appends samples to a line chart beside
// fifty labels: the frame runs the one binding that repaints the area,
// measures and shapes nothing, and paints the area and its ancestors
// alone, the labels and the axes copied from the last frame.
func TestStreamingRepaintsOnlyThePlot(t *testing.T) {
	samples := ui.NewSignalFunc([]float32{0.5}, func(a, b []float32) bool { return false })
	var xs []float32
	strokes := 0
	y := NewLinear(0, 1)
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			for i := range 50 {
				ui.Text(fmt.Sprintf("label %d", i))
			}
			Plot(Axes{Left: y.Ticks(4), Gap: 4}, func(area ui.Element) {
				area.Draw(func(p *ui.Painter, r ui.Rect) {
					ys := samples.Peek()
					xs = xs[:0]
					for i := range ys {
						xs = append(xs, float32(i)/float32(max(len(ys)-1, 1)))
					}
					p.StrokePath(Line(r, xs, ys, CurveLinear), 2, style.Palette.Accent)
					strokes++
				})
				ui.Effect(func() {
					samples.Get()
					area.Repaint()
				})
			}).Style(style.Grow(1))
		})
	}, 400, 1200)
	add := func(i int) {
		samples.Update(func(s []float32) []float32 { return append(s, 0.5+0.4*float32(math.Sin(float64(i)))) })
	}
	// The first samples may find the shared atlas full of what other
	// tests drew, which then makes room and paints the frame anew.
	for i := range 2 {
		add(i)
		tt.Frame()
	}
	strokes = 0
	// A frame in which the atlas the windows share makes room paints
	// everything anew: allow one.
	over := 0
	for i := range 5 {
		before := tt.Stats()
		add(i)
		tt.Frame()
		d := tt.Stats()
		if b := d.Bindings - before.Bindings; b != 1 {
			t.Errorf("a sample ran %d bindings", b)
		}
		if m, s := d.Measured-before.Measured, d.Shaped-before.Shaped; m != 0 || s != 0 {
			t.Errorf("a sample measured %d and shaped %d", m, s)
		}
		if p, r := d.Painted-before.Painted, d.Reused-before.Reused; p > 6 || r < 50 {
			over++
			if over > 1 {
				t.Errorf("sample %d painted %d nodes anew and reused %d subtrees", i, p, r)
			}
		}
	}
	// A frame whose mask finds the atlas full paints again, once room is
	// made: at most twice each.
	if strokes < 5 || strokes > 10 {
		t.Errorf("the line was stroked %d times in 5 frames", strokes)
	}
}
