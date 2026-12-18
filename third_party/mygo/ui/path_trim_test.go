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

// Trimming a continuous curve must keep it as a single polyline regardless of
// position, without float32 rounding splitting interior segments into extra
// subpaths (which also churns the path mask cache while scrolling).
func TestPathTrimContinuousAcrossTranslation(t *testing.T) {
	var f flatPath
	for _, span := range [][2]float32{{0, 0.37}, {0.2, 0.85}, {0, 0.99}} {
		wantPts := -1
		var wantRelStart, wantRelEnd [2]float32
		for step := range 40 {
			cy := float32(100 + step*12)
			(&Path{}).Circle(100, cy, 18).Cap(RoundCap).Dash(4, 3).Trim(span[0], span[1]).flatten(&f, 2)
			if f.polys() != 1 {
				t.Fatalf("trim %v at cy=%v split into %d subpaths (pts=%d), want 1", span, cy, f.polys(), len(f.pts))
			}
			if len(f.phase) != 1 {
				t.Fatalf("trim %v at cy=%v produced %d dash phases, want 1", span, cy, len(f.phase))
			}
			if span[0] == 0 {
				wantStart := [2]float32{(100 + 18) * 2, cy * 2}
				if f.pts[0] != wantStart {
					t.Fatalf("trim %v at cy=%v start=%v, want exact %v", span, cy, f.pts[0], wantStart)
				}
			}
			relStart := [2]float32{f.pts[0][0] - 200, f.pts[0][1] - cy*2}
			relEnd := [2]float32{f.pts[len(f.pts)-1][0] - 200, f.pts[len(f.pts)-1][1] - cy*2}
			if wantPts < 0 {
				wantPts = len(f.pts)
				wantRelStart, wantRelEnd = relStart, relEnd
			} else {
				if len(f.pts) != wantPts {
					t.Fatalf("trim %v at cy=%v produced %d points, want %d", span, cy, len(f.pts), wantPts)
				}
				if math.Abs(float64(relStart[0]-wantRelStart[0])) > 1e-3 || math.Abs(float64(relStart[1]-wantRelStart[1])) > 1e-3 ||
					math.Abs(float64(relEnd[0]-wantRelEnd[0])) > 1e-3 || math.Abs(float64(relEnd[1]-wantRelEnd[1])) > 1e-3 {
					t.Fatalf("trim %v at cy=%v endpoints drifted: start=%v end=%v, want %v %v", span, cy, relStart, relEnd, wantRelStart, wantRelEnd)
				}
			}
		}
	}
}

// TestPathTrimCacheStableAcrossScroll verifies that scrolling a trimmed curve
// by integer steps does not churn MaskAtlas (the chosen offsets keep
// quarter-pixel rounding consistent).
func TestPathTrimCacheStableAcrossScroll(t *testing.T) {
	off := NewSignal(float32(0))
	red := style.RGB(255, 0, 0)
	tt := NewTester(func() {
		el := Box().Style(style.Width(200), style.Height(400)).Draw(func(p *Painter, r Rect) {
			cy := r.Y + 300 - off.Peek()
			p.StrokePath((&Path{}).Circle(r.X+100, cy, 18).Cap(RoundCap).Trim(0, 0.73), 4, red)
		})
		Effect(func() { off.Get(); el.Repaint() })
	}, 200, 400)
	// First two frames promote the mask from transient to lasting in the atlas.
	off.Set(12)
	tt.Frame()
	before := tt.Image().RGBAAt(118, 288)
	ver := tt.e.text.MaskAtlas.Version()
	for step := 2; step <= 12; step++ {
		off.Set(float32(step * 12))
		tt.Frame()
		if got := tt.e.text.MaskAtlas.Version(); got != ver {
			t.Fatalf("step %d: MaskAtlas version advanced from %d to %d on integer scroll", step, ver, got)
		}
	}
	// Confirm the stroke actually moved rather than stalling repaints
	// (default canvas background is white, stroke is red).
	after := tt.Image().RGBAAt(118, 288)
	moved := tt.Image().RGBAAt(118, 156)
	if before.R < 200 || before.G > 50 || after.G < 200 || moved.R < 200 || moved.G > 50 {
		t.Fatalf("stroke did not move as expected: before=%v after=%v moved=%v", before, after, moved)
	}
}

// Trimming at an exact float32 subpath boundary (e.g. 0.1 of length 100) must
// not widen into a degenerate sliver on the adjacent subpath, which RoundCap
// would draw as a visible dot.
func TestPathTrimDisjointBoundary(t *testing.T) {
	red := style.RGB(255, 0, 0)
	check := func(from, to float32, wantPoly int, emptyX, emptyY int) {
		t.Helper()
		var f flatPath
		(&Path{}).MoveTo(10, 10).LineTo(20, 10).MoveTo(100, 50).LineTo(190, 50).Cap(RoundCap).Trim(from, to).flatten(&f, 1)
		if f.polys() != wantPoly {
			t.Fatalf("Trim(%v, %v): got %d subpaths (%v), want %d", from, to, f.polys(), f.pts, wantPoly)
		}
		tt := NewTester(func() {
			Box().Style(style.Width(220), style.Height(80)).Draw(func(p *Painter, r Rect) {
				p.StrokePath(
					(&Path{}).MoveTo(r.X+10, r.Y+10).LineTo(r.X+20, r.Y+10).
						MoveTo(r.X+100, r.Y+50).LineTo(r.X+190, r.Y+50).
						Cap(RoundCap).Trim(from, to),
					4, red,
				)
			})
		}, 220, 80)
		if px := tt.Image().RGBAAt(emptyX, emptyY); px.G < 200 {
			t.Fatalf("Trim(%v, %v): unexpected cap dot at (%d,%d): %v", from, to, emptyX, emptyY, px)
		}
	}
	check(0, 0.1, 1, 100, 50)
	check(0.1, 1, 1, 20, 10)
}

// Positive-length segments too short to advance cumulative float32 length must
// not leave the preceding polyline open across skipped endpoints, which would
// connect a later segment with a diagonal shortcut.
func TestPathTrimNonAdvancingSegmentsNoDiagonal(t *testing.T) {
	p := (&Path{}).MoveTo(10, 1048586).LineTo(10, 10)
	for i := 1; i <= 256; i++ {
		p.LineTo(10+float32(i)/16, 10)
	}
	p.LineTo(26, 26)
	var f flatPath
	p.Trim(1-1.0/32768, 1).flatten(&f, 1)
	if f.polys() != 2 {
		t.Fatalf("got %d subpaths (%v), want 2 without diagonal bridge", f.polys(), f.pts)
	}
	last := f.poly(f.polys() - 1)
	if len(last) != 2 || last[0] != [2]float32{26, 10} || last[1] != [2]float32{26, 26} {
		t.Fatalf("final subpath = %v, want [(26,10) (26,26)]", last)
	}
}
