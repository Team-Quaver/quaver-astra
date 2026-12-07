package chart

import (
	"bytes"
	"image"
	"math"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestLineInto(t *testing.T) {
	xs := []float32{0, .1, .3, .6, .8, 1}
	ys := []float32{.1, .5, .2, float32(math.NaN()), .4, .8}
	var path ui.Path
	for _, curve := range []Curve{CurveLinear, CurveMonotone, CurveStep, CurveStepBefore, CurveStepAfter} {
		fresh := render(func() {
			ui.Box().Style(fill).Draw(func(p *ui.Painter, r ui.Rect) { p.StrokePath(Line(r, xs, ys, curve), 2, style.RGB(30, 100, 240)) })
		}, 100, 100, 2)
		path.MoveTo(0, 0).LineTo(90, 90).Trim(0, .1)
		reused := render(func() {
			ui.Box().Style(fill).Draw(func(p *ui.Painter, r ui.Rect) {
				p.StrokePath(LineInto(&path, r, xs, ys, curve), 2, style.RGB(30, 100, 240))
			})
		}, 100, 100, 2)
		if !bytes.Equal(fresh.Pix, reused.Pix) {
			t.Fatal("reuse changes geometry or retains Trim", curve)
		}
	}
	LineInto(&path, ui.Rect{W: 100, H: 100}, xs, ys, CurveLinear)
	if a := testing.AllocsPerRun(20, func() { LineInto(&path, ui.Rect{W: 100, H: 100}, xs, ys, CurveLinear) }); a != 0 {
		t.Fatal("linear reuse allocates", a)
	}
}

// render renders a view w×h DIPs at scale.
func render(view func(), w, h, scale float32) *image.RGBA {
	tt := ui.NewTester(view, w, h)
	tt.SetScale(scale)
	return tt.Image()
}

var fill = style.Of(style.Width(style.Fill), style.Height(style.Fill))
