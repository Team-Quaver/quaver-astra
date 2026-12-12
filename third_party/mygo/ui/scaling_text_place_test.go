package ui

import (
	"fmt"
	"math"
	"runtime"
	"testing"

	"github.com/egoist/mygo/style"
)

// Text whose scale goes evenly from one size to another, then stays,
// moves evenly, and stops where it arrived, as a button's label that
// shrinks while pressed and a number that pops: the frame its scale
// starts or stops changing in doesn't move it by most of a pixel (#2752).
// Its baselines settle onto the frame's pixels over a few frames once it
// rests, and off them while its scale changes.
func TestScalingTextMovesEvenly(t *testing.T) {
	if runtime.GOOS != "darwin" {
		// Pango and DirectWrite hint glyphs at a bucket of 1 and not at
		// the scale itself, which moves their ink apart from the baseline.
		t.Skip("checked with Core Text's glyphs")
	}
	for _, c := range []struct{ from, to float32 }{{1, 0.95}, {1.1, 1}} {
		for _, size := range []float32{13, 16, 24} {
			for _, top := range []float32{30, 39.4} {
				t.Run(fmt.Sprintf("%v to %v, %v DIPs at %v", c.from, c.to, size, top), func(t *testing.T) {
					k := c.from
					var canvas Element
					tt := newScaleTester(func() {
						canvas = Box().Style(style.Position(style.Absolute), style.Width(200), style.Height(200), style.Background(style.RGB(255, 255, 255))).
							Draw(func(p *Painter, r Rect) {
								l := p.ShapeText("11", style.FontSize(size), 0)
								p.Transform(Scaling(k, k).Around(50, 50), func() {
									p.Text(l, 40, top, style.RGB(0, 0, 0))
								})
							})
					}, 200, 200, 2)
					// The vertical center of the text's ink, in pixels.
					center := func() float64 {
						img := tt.Image()
						var sum, at float64
						for y := range img.Bounds().Dy() {
							for x := range img.Bounds().Dx() {
								ink := float64(255 - img.RGBAAt(x, y).R)
								sum, at = sum+ink, at+ink*float64(y)
							}
						}
						return at / sum
					}
					const frames = 18
					// The most it moves in a frame: as the scale moves it, and
					// a quarter of a pixel as it settles.
					most := math.Abs(float64((c.to-c.from)/frames)*float64(50-top-size/2))*2 + 0.25
					last := math.NaN()
					for i := range frames + 10 {
						k = c.from + (c.to-c.from)*min(max(float32(i-2)/frames, 0), 1)
						canvas.Repaint()
						tt.Frame() // one a step, as a window draws them
						y := center()
						if step := y - last; math.Abs(step) > most {
							t.Errorf("frame %d, at %.3f: moved %+.2f px, most %.2f", i, k, step, most)
						}
						last = y
					}
					if tt.FrameRequested() {
						t.Error("still settling 8 frames after the scale stopped")
					}
				})
			}
		}
	}
}

// One element painting several runs of glyphs in a paint, each under its
// own transform, one of them only scaling by a whole bucket and moving
// (drawn where it shows) between two that settle their baselines, as the
// letters of a karaoke-style sweep: each run keeps its own place to
// settle from, paint after paint (#3444).
func TestScalingTextRunsUnderMixedTransforms(t *testing.T) {
	lift := float32(0)
	var canvas Element
	tt := newScaleTester(func() {
		canvas = Box().Style(style.Position(style.Absolute), style.Width(200), style.Height(200)).
			Draw(func(p *Painter, r Rect) {
				gs := Shape("ab", Font{Size: 16})
				for i, m := range []Matrix{
					Scaling(1.5, 1).Around(20, 20),               // settles
					Scaling(2, 2).Then(Translation(10, 40+lift)), // where it shows
					Scaling(1.25, 1).Around(20, 100),             // settles
				} {
					p.Transform(m, func() { p.Glyphs(gs, 10, float32(20+40*i), style.RGB(0, 0, 0)) })
				}
			})
	}, 200, 200, 2)
	for i := range 12 {
		if i >= 6 {
			lift = float32(i-5) * 0.3 // the middle run moves, at rest in scale
		}
		canvas.Repaint()
		tt.Frame()
	}
	if tt.FrameRequested() {
		t.Error("still settling after the runs stopped")
	}
}
