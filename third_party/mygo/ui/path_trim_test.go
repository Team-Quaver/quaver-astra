package ui

import (
	"math"
	"testing"

	"github.com/egoist/mygo/style"
)

// Ported from before 1.0 (docs/rfc/pre-1.0-tests/motion.md): Trim keeps
// the part of a path's length it says, across its sides and subpaths,
// and a stroke trimmed to almost nothing fades rather than shows a dot.
func TestPathTrim(t *testing.T) {
	var f flatPath
	line := (&Path{}).MoveTo(0, 0).LineTo(100, 0)
	line.Trim(0.25, 0.75).flatten(&f, 2)
	if f.polys() != 1 || len(f.pts) != 2 || f.pts[0] != [2]float32{50, 0} || f.pts[1] != [2]float32{150, 0} {
		t.Fatalf("a line trimmed to its middle: %v", f.pts)
	}
	square := (&Path{}).MoveTo(0, 0).LineTo(10, 0).LineTo(10, 10).LineTo(0, 10).Close()
	square.Trim(0, 0.625).flatten(&f, 1)
	want := [][2]float32{{0, 0}, {10, 0}, {10, 10}, {5, 10}}
	if f.polys() != 1 || f.closed[0] || len(f.pts) != len(want) {
		t.Fatalf("a square trimmed: %v", f.pts)
	}
	for i := range want {
		if f.pts[i] != want[i] {
			t.Fatalf("a square trimmed: %v", f.pts)
		}
	}
	// Into the closing side, and across subpaths.
	two := (&Path{}).MoveTo(0, 0).LineTo(10, 0).MoveTo(0, 5).LineTo(10, 5)
	two.Trim(0.25, 0.75).flatten(&f, 1)
	if f.polys() != 2 || f.poly(0)[0] != [2]float32{5, 0} || f.poly(1)[1] != [2]float32{5, 5} {
		t.Fatalf("two lines trimmed: %v %v", f.pts, f.starts)
	}
	square.Trim(0.9, 1).flatten(&f, 1)
	if f.polys() != 1 || math.Abs(float64(f.pts[0][1]-4)) > 1e-4 || f.pts[0][0] != 0 || f.pts[1] != [2]float32{0, 0} {
		t.Fatalf("the closing side trimmed: %v", f.pts)
	}
	square.Trim(0.5, 0.5).flatten(&f, 1)
	if f.polys() != 0 {
		t.Fatalf("nothing kept, %v", f.pts)
	}
	// Painted, a trimmed stroke shows only its part.
	red := style.RGB(255, 0, 0)
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(20)).Draw(func(p *Painter, r Rect) {
			p.StrokePath((&Path{}).MoveTo(r.X, r.Y+10).LineTo(r.X+100, r.Y+10).Trim(0, 0.5), 4, red)
		})
	}, 100, 20)
	if p := tt.Image().RGBAAt(25, 10); p.R < 200 || p.G > 50 {
		t.Errorf("the half kept is %v", p)
	}
	if p := tt.Image().RGBAAt(75, 10); p.R > 200 && p.G < 50 {
		t.Errorf("the half trimmed away is %v", p)
	}
	// Trimmed to almost nothing, the stroke's round caps fade rather than
	// show a dot that goes at once.
	kept := NewSignal(float32(0.004)) // 0.4 of a 4 wide stroke
	tt = NewTester(func() {
		el := Box().Style(style.Width(100), style.Height(20)).Draw(func(p *Painter, r Rect) {
			p.StrokePath((&Path{}).MoveTo(r.X+10, r.Y+10).LineTo(r.X+110, r.Y+10).Trim(0, kept.Peek()), 4, red)
		})
		Effect(func() { kept.Get(); el.Repaint() })
	}, 120, 20)
	if p := tt.Image().RGBAAt(10, 10); p.G < 120 {
		t.Errorf("trimmed to almost nothing, the stroke shows as %v", p)
	}
	kept.Set(0.04)
	tt.Frame()
	if p := tt.Image().RGBAAt(10, 10); p.G > 30 {
		t.Errorf("as long as it is wide, the stroke shows as %v", p)
	}
}
