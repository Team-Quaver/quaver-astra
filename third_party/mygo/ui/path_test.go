package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// renderView renders a view width×height DIPs at scale.
func renderView(view func(), width, height int, scale float32) *image.RGBA {
	t := NewTester(view, float32(width), float32(height))
	t.SetScale(scale)
	return t.Image()
}

// TestPathsLargerThanAMaskDraw fills and strokes paths 2480 DIPs wide at
// twice the pixels, wider than the mask atlas: they draw from end to end.
func TestPathsLargerThanAMaskDraw(t *testing.T) {
	blue := style.RGB(20, 60, 230)
	img := renderView(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(func(p *Painter, r Rect) {
			var line, band Path
			line.MoveTo(10, 20).LineTo(2490, 20)
			p.StrokePath(&line, 4, blue)
			band.MoveTo(10, 40).LineTo(2490, 40).LineTo(2490, 60).LineTo(10, 60).Close()
			p.FillPath(&band, blue)
		})
	}, 2500, 100, 2)
	isBlue := func(c color.RGBA) bool { return c.B > 180 && c.R < 120 && c.G < 120 }
	for _, x := range []int{30, 2500, 4970} {
		if c := img.RGBAAt(x, 40); !isBlue(c) {
			t.Errorf("the stroke shows %v at (%d, 40)", c, x)
		}
		if c := img.RGBAAt(x, 100); !isBlue(c) {
			t.Errorf("the fill shows %v at (%d, 100)", c, x)
		}
	}
}

// TestTiledPathsMatchOneMask draws paths from one mask each, and again in
func TestTiledPathsMatchOneMask(t *testing.T) {
	blue, red := style.RGB(20, 60, 230), style.RGB(230, 40, 20)
	view := func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(func(p *Painter, r Rect) {
			var star, ring, wave, frame Path
			star.MoveTo(60, 8).LineTo(92, 110).LineTo(8, 46).LineTo(112, 46).LineTo(28, 110).Close()
			p.FillPath(&star, blue)
			ring.Circle(180, 60, 50).Circle(180, 60, 25).Circle(205.3, 60.2, 20)
			p.FillPath(&ring, red)
			wave.MoveTo(240, 100).CubeTo(270, -40, 300, 200, 330, 20).QuadTo(380, 140, 250, 30)
			p.StrokePath(&wave, 7.5, blue)
			frame.MoveTo(20.3, 130.6).LineTo(150.1, 140.2).LineTo(110.7, 200.9).Close()
			p.StrokePath(&frame, 3, red)
			var lens Path
			lens.Circle(220, 170, 40)
			p.FillPath(&lens, red)
			var spike Path
			spike.MoveTo(140, 200).LineTo(170, 150).LineTo(176, 210).LineTo(200, 160)
			p.StrokePath(spike.Cap(SquareCap).Join(MiterJoin).MiterLimit(8).Dash(2, 40, 6), 5, blue)
		})
	}
	whole := coverage(view, 380, 220)
	defer func(most, tile int) { pathMaskMax, pathTile = most, tile }(pathMaskMax, pathTile)
	pathMaskMax, pathTile = 0, 17
	tiled := coverage(view, 380, 220)
	worst := 0
	for i := range whole.Pix {
		d := int(whole.Pix[i]) - int(tiled.Pix[i])
		worst = max(worst, d, -d)
	}
	if worst > 1 {
		t.Errorf("tiled paths differ by up to %d levels from paths of one mask", worst)
	}
}

func coverage(view func(), w, h int) *image.RGBA {
	tt := NewTester(view, float32(w), float32(h))
	tt.SetScale(2)
	s := tt.h.last
	s.Text = scene.TextParams{}
	var r raster.Renderer
	r.Render(s)
	return &image.RGBA{Pix: r.Image.RGBA(), Stride: 4 * r.Image.W, Rect: image.Rect(0, 0, r.Image.W, r.Image.H)}
}

// TestLargePathsDrawOnlyWhatShows draws paths tens of thousands of pixels
func TestLargePathsDrawOnlyWhatShows(t *testing.T) {
	blue := style.RGB(20, 60, 230)
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(func(p *Painter, r Rect) {
			var square, line, diagonal Path
			square.MoveTo(-9000, -9000).LineTo(9000, -9000).LineTo(9000, 9000).LineTo(-9000, 9000).Close()
			p.FillPath(&square, style.RGB(230, 230, 230))
			line.MoveTo(-20000, 100).LineTo(20000, 100)
			p.StrokePath(&line, 4, blue)
			diagonal.MoveTo(-10000, -10000).LineTo(10000, 10000)
			p.StrokePath(&diagonal, 4, blue)
		})
	}, 400, 200)
	tt.SetScale(2)
	img := tt.Image()
	for _, pt := range [][2]int{{4, 200}, {796, 200}, {300, 300}, {10, 10}} {
		if c := img.RGBAAt(pt[0], pt[1]); c.B < 180 || c.R > 120 {
			t.Errorf("(%d, %d) is %v, not the lines' blue", pt[0], pt[1], c)
		}
	}
	if c := img.RGBAAt(700, 50); c != (color.RGBA{230, 230, 230, 255}) {
		t.Errorf("the square shows %v", c)
	}
	// 800×400 pixels show, in two by two tiles of the square's mask and
	// the diagonal's (511 pixels, from their masks' corners), one by two of
	// the line's. The square has no edge there: its tiles share one mask.
	tiles, masks := map[uint8]int{}, map[[2]uint16]bool{}
	for _, g := range tt.h.last.Glyphs {
		tiles[g.Color.G]++
		masks[[2]uint16{g.U, g.V}] = true
	}
	if tiles[230] != 4 || tiles[60] > 2+4 || len(masks) > 1+2+4 {
		t.Errorf("the square draws %d tiles, the lines %d, from %d masks", tiles[230], tiles[60], len(masks))
	}
}

// TestStrokeStylesMatchSVG strokes paths with butt and square caps, miter
func TestStrokeStylesMatchSVG(t *testing.T) {
	zig, zigD := func(p *Path, x, y float32) {
		p.MoveTo(x+10.375, y+70.125).LineTo(x+40.25, y+10.625).LineTo(x+70.5, y+70.875).LineTo(x+110.125, y+5.375).LineTo(x+112.75, y+60.25)
	}, "M10.375 70.125L40.25 10.625L70.5 70.875L110.125 5.375L112.75 60.25"
	quad, quadD := func(p *Path, x, y float32) {
		p.MoveTo(x+10.375, y+10.125).LineTo(x+100.625, y+12.25).LineTo(x+100.25, y+60.5).LineTo(x+10.875, y+60.375).Close()
	}, "M10.375 10.125L100.625 12.25L100.25 60.5L10.875 60.375Z"
	spike, spikeD := func(p *Path, x, y float32) {
		p.MoveTo(x+10.5, y+20.25).LineTo(x+110.125, y+35.5).LineTo(x+10.25, y+50.75).MoveTo(x+10.5, y+60.25).LineTo(x+60.125, y+66.5).LineTo(x+10.25, y+72.75)
	}, "M10.5 20.25L110.125 35.5L10.25 50.75M10.5 60.25L60.125 66.5L10.25 72.75"
	styles := []struct {
		path        func(p *Path, x, y float32)
		d           string
		cap         LineCap
		join        LineJoin
		limit       float32
		dash        []float32
		offset      float32
		width       float32
		svgCap      string
		svgJoin     string
		svgDash     string
		svgMiterMax string
	}{
		{zig, zigD, ButtCap, MiterJoin, 0, nil, 0, 9, "butt", "miter", "none", "4"},
		{zig, zigD, SquareCap, BevelJoin, 0, nil, 0, 9, "square", "bevel", "none", "4"},
		{zig, zigD, ButtCap, MiterJoin, 0, []float32{14, 6}, 3, 5, "butt", "miter", "14 6", "4"},
		{quad, quadD, SquareCap, MiterJoin, 0, []float32{17, 9, 3}, -4, 5, "square", "miter", "17 9 3", "4"},
		{quad, quadD, ButtCap, BevelJoin, 0, nil, 0, 7, "butt", "bevel", "none", "4"},
		{spike, spikeD, ButtCap, MiterJoin, 10, nil, 0, 4, "butt", "miter", "none", "10"},
	}
	const cell = 130
	w, h := 2*cell, (len(styles)+1)/2*90
	var svg strings.Builder
	fmt.Fprintf(&svg, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" fill="none" stroke="black">`, w, h, w, h)
	for i, s := range styles {
		fmt.Fprintf(&svg, `<path transform="translate(%d %d)" d="%s" stroke-width="%v" stroke-linecap="%s" stroke-linejoin="%s" stroke-miterlimit="%s" stroke-dasharray="%s" stroke-dashoffset="%v"/>`,
			i%2*cell, i/2*90, s.d, s.width, s.svgCap, s.svgJoin, s.svgMiterMax, s.svgDash, s.offset)
	}
	svg.WriteString(`</svg>`)
	icon := MustParseSVG([]byte(svg.String()))
	draw := func(viaSVG bool) func() {
		return func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(func(p *Painter, r Rect) {
				if viaSVG {
					p.Icon(icon, Rect{0, 0, float32(w), float32(h)}, style.RGB(0, 0, 0))
					return
				}
				for i, s := range styles {
					var path Path
					s.path(&path, float32(i%2*cell), float32(i/2*90))
					path.Cap(s.cap).Join(s.join)
					if s.limit > 0 {
						path.MiterLimit(s.limit)
					}
					if s.dash != nil {
						path.Dash(s.offset, s.dash...)
					}
					p.StrokePath(&path, s.width, style.RGB(0, 0, 0))
				}
			})
		}
	}
	got, want := coverage(draw(false), w, h), coverage(draw(true), w, h)
	worst, ink := 0, 0
	for i := range got.Pix {
		d := int(got.Pix[i]) - int(want.Pix[i])
		worst = max(worst, d, -d)
		if got.Pix[i] < 128 {
			ink++
		}
	}
	if worst > 1 || ink < 10000 {
		t.Errorf("the strokes differ from the SVG's by up to %d levels, with %d dark channels", worst, ink)
	}
}

// TestDashesStayAsTrimmed trims a dashed line, from its start and from its
func TestDashesStayAsTrimmed(t *testing.T) {
	var from, to float32 = 0, 1
	view := func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(func(p *Painter, r Rect) {
			var line Path
			line.MoveTo(10, 10).LineTo(110, 10).LineTo(110, 30).Dash(3, 7, 4).Cap(ButtCap).Trim(from, to)
			p.StrokePath(&line, 4, style.RGB(0, 0, 0))
		})
	}
	whole := coverage(view, 120, 40)
	// along returns how far along the line, 120 DIPs long, the pixel
	// (x, y) is, but for those around its corner.
	along := func(x, y int) (float32, bool) {
		px, py := (float32(x)+0.5)/2, (float32(y)+0.5)/2
		switch {
		case px < 106 && py < 14:
			return px - 10, true
		case px > 106 && py > 14:
			return 100 + py - 10, true
		}
		return 0, false
	}
	for _, trim := range [][2]float32{{0, 0.5}, {0.25, 0.9}} {
		from, to = trim[0], trim[1]
		trimmed := coverage(view, 120, 40)
		for y := range 80 {
			for x := range 240 {
				at, ok := along(x, y)
				a, b := whole.RGBAAt(x, y), trimmed.RGBAAt(x, y)
				switch {
				case !ok:
				case at > from*120+1 && at < to*120-1 && a != b:
					t.Fatalf("trimmed from %v to %v, (%d, %d) shows %v, not %v", from, to, x, y, b, a)
				case (at < from*120-1 || at > to*120+1) && b != (color.RGBA{255, 255, 255, 255}):
					t.Fatalf("trimmed from %v to %v, (%d, %d) shows %v", from, to, x, y, b)
				}
			}
		}
	}
}

// TestStrokeStylesHaveMasksOfTheirOwn strokes a path at whole DIPs apart,
func TestStrokeStylesHaveMasksOfTheirOwn(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *Painter, r Rect) {
			for i, st := range []func(*Path){
				func(*Path) {},
				func(p *Path) { p.Cap(ButtCap) },
				func(p *Path) { p.Join(BevelJoin) },
				func(p *Path) { p.Dash(0, 6, 3) },
				func(p *Path) { p.Dash(1, 6, 3) },
			} {
				var path Path
				x := float32(i * 50)
				path.MoveTo(x+10, 10).LineTo(x+40, 20).LineTo(x+10, 30)
				st(&path)
				p.StrokePath(&path, 4, style.RGB(20, 60, 230))
			}
		})
	}, 260, 40)
	masks := map[[2]uint16]bool{}
	for _, g := range tt.h.last.Glyphs {
		masks[[2]uint16{g.U, g.V}] = true
	}
	if len(masks) != 5 {
		t.Errorf("five strokes draw from %d masks", len(masks))
	}
}

// TestMiterLimitsOfOtherJoinsShareAMask strokes a path with round joins
func TestMiterLimitsOfOtherJoinsShareAMask(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *Painter, r Rect) {
			for i, join := range []LineJoin{RoundJoin, RoundJoin, BevelJoin, BevelJoin} {
				var path Path
				y := float32(10 + 30*i)
				path.MoveTo(10, y).LineTo(40, y+10).LineTo(10, y+20).Join(join).MiterLimit(float32(4 + 6*(i%2)))
				p.StrokePath(&path, 4, style.RGB(20, 60, 230))
			}
		})
	}, 60, 130)
	masks := map[[2]uint16]bool{}
	for _, g := range tt.h.last.Glyphs {
		masks[[2]uint16{g.U, g.V}] = true
	}
	if len(masks) != 2 {
		t.Errorf("two joins draw from %d masks", len(masks))
	}
}

// TestCapsOfLinesOfNoLength strokes subpaths of no length: a round cap
func TestCapsOfLinesOfNoLength(t *testing.T) {
	img := coverage(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(func(p *Painter, r Rect) {
			var dot, square, none Path
			dot.MoveTo(10, 10).LineTo(50, 10).MoveTo(30, 10).LineTo(30, 10)
			p.StrokePath(&dot, 6, style.RGB(0, 0, 0))
			square.MoveTo(70, 10).LineTo(70, 10).Cap(SquareCap)
			p.StrokePath(&square, 6, style.RGB(0, 0, 0))
			none.MoveTo(90, 10).LineTo(90, 10).Cap(ButtCap)
			p.StrokePath(&none, 6, style.RGB(0, 0, 0))
		})
	}, 100, 20)
	black, white := color.RGBA{0, 0, 0, 255}, color.RGBA{255, 255, 255, 255}
	for _, c := range []struct {
		x, y int
		want color.RGBA
	}{{60, 20, black}, {61, 21, black}, {137, 17, black}, {180, 20, white}} {
		if got := img.RGBAAt(c.x, c.y); got != c.want {
			t.Errorf("(%d, %d) is %v, not %v", c.x, c.y, got, c.want)
		}
	}
	f := flatPath{trimmed: true, kept: 0.5, cap: ButtCap}
	if k := f.capFade(4); k != 1 {
		t.Errorf("trimmed short, a stroke with butt caps shows %v as opaque", k)
	}
}

// TestMiterMasksReachAsFarAsTheirPoints strokes a square with miter joins
func TestMiterMasksReachAsFarAsTheirPoints(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *Painter, r Rect) {
			var square Path
			square.MoveTo(100, 100).LineTo(200, 100).LineTo(200, 200).LineTo(100, 200).Close()
			p.StrokePath(square.Join(MiterJoin).MiterLimit(100), 10, style.RGB(20, 60, 230))
		})
	}, 300, 300)
	g := tt.h.last.Glyphs
	// 100 DIPs and √2 times 5 to each side, and a pixel or two of
	// rounding, where the limit would make it 1100.
	if len(g) != 1 || g[0].W < 114 || g[0].W > 118 || g[0].H < 114 || g[0].H > 118 {
		t.Errorf("the square's mask is %v", g)
	}
}

// TestDottedLines dashes lines with dashes of no length, which show as
func TestDottedLines(t *testing.T) {
	img := coverage(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(func(p *Painter, r Rect) {
			var dots, gap Path
			dots.MoveTo(10, 10).LineTo(90, 10).Dash(0, 0, 8)
			p.StrokePath(&dots, 4, style.RGB(0, 0, 0))
			gap.MoveTo(10, 30).LineTo(90, 30).Dash(5, 5, 5)
			p.StrokePath(&gap, 4, style.RGB(0, 0, 0))
		})
	}, 100, 40)
	black, white := color.RGBA{0, 0, 0, 255}, color.RGBA{255, 255, 255, 255}
	for x := 10; x < 90; x += 8 {
		if c := img.RGBAAt(2*x, 20); c != black {
			t.Errorf("the dot at %d is %v", x, c)
		}
		if c := img.RGBAAt(2*x+8, 20); c != white {
			t.Errorf("between dots, %d is %v", x+4, c)
		}
	}
	if c := img.RGBAAt(20, 60); c != white {
		t.Errorf("starting in the gap, the line shows %v", c)
	}
	if c := img.RGBAAt(36, 60); c != black {
		t.Errorf("its first dash shows %v", c)
	}
}

// TestDashesTurnAroundClosedSubpaths dashes squares with butt caps and
func TestDashesTurnAroundClosedSubpaths(t *testing.T) {
	square := func(p *Path, x float32) *Path {
		return p.MoveTo(x+10, 10).LineTo(x+50, 10).LineTo(x+50, 50).LineTo(x+10, 50).Close().Cap(ButtCap).Join(MiterJoin)
	}
	img := coverage(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(func(p *Painter, r Rect) {
			var through, long, whole Path
			// 160 DIPs around, ten patterns: the first starts 4 into a
			// dash, and the last ends there.
			p.StrokePath(square(&through, 0).Dash(4, 10, 6), 6, style.RGB(0, 0, 0))
			p.StrokePath(square(&long, 60).Dash(0, 1000, 10), 6, style.RGB(0, 0, 0))
			p.StrokePath(square(&whole, 120), 6, style.RGB(0, 0, 0))
		})
	}, 180, 60)
	if c := img.RGBAAt(2*10-4, 2*10-4); c != (color.RGBA{0, 0, 0, 255}) {
		t.Errorf("the point of the first corner is %v", c)
	}
	for y := range 120 {
		for x := 130; x < 236; x++ {
			if a, b := img.RGBAAt(x+120, y), img.RGBAAt(x, y); a != b {
				t.Fatalf("a dash around the square differs from it whole at (%d, %d): %v, %v", x, y, b, a)
			}
		}
	}
}

// TestStrokesPastTheCutsDrawWhole cuts a dashed line into more dashes and
func TestStrokesPastTheCutsDrawWhole(t *testing.T) {
	defer func(most int) { strokeCutsMax = most }(strokeCutsMax)
	strokeCutsMax = 10
	img := coverage(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(func(p *Painter, r Rect) {
			var lines Path
			lines.MoveTo(10, 10).LineTo(90, 10).MoveTo(10, 30).LineTo(90, 30).Dash(0, 2, 2).Cap(ButtCap)
			p.StrokePath(&lines, 4, style.RGB(0, 0, 0))
		})
	}, 100, 40)
	// Ten cuts take the line to 30 DIPs; past them, gaps are stroked.
	for _, pt := range [][2]int{{2*15 + 1, 20}, {2*80 + 1, 20}, {2*15 + 1, 60}, {2*80 + 1, 60}} {
		if c := img.RGBAAt(pt[0], pt[1]); c != (color.RGBA{0, 0, 0, 255}) {
			t.Errorf("(%d, %d) is %v", pt[0], pt[1], c)
		}
	}
	if c := img.RGBAAt(2*12+1, 20); c != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("a gap before the cuts run out is %v", c)
	}
}

// TestDashOffsetsAPatternApartShareAMask strokes a dashed line with
func TestDashOffsetsAPatternApartShareAMask(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *Painter, r Rect) {
			for i, offset := range []float32{1, 10, -8} {
				var line Path
				y := float32(10 + 20*i)
				p.StrokePath(line.MoveTo(10, y).LineTo(90, y).Dash(offset, 6, 3), 2, style.RGB(20, 60, 230))
			}
		})
	}, 100, 70)
	masks := map[[2]uint16]bool{}
	for _, g := range tt.h.last.Glyphs {
		masks[[2]uint16{g.U, g.V}] = true
	}
	if len(masks) != 1 {
		t.Errorf("three lines dashed alike draw from %d masks", len(masks))
	}
}

// TestResetRemovesTheStrokesStyle resets a path whose stroke has caps,
func TestResetRemovesTheStrokesStyle(t *testing.T) {
	var p Path
	p.Cap(SquareCap).Join(BevelJoin).MiterLimit(9).Dash(2, 3, 4).Reset()
	if p.cap != RoundCap || p.join != RoundJoin || p.miter != 0 || len(p.dash) != 0 || p.dashOffset != 0 {
		t.Errorf("reset, the path keeps %v %v %v %v %v", p.cap, p.join, p.miter, p.dash, p.dashOffset)
	}
	for _, lengths := range [][]float32{{}, {3, -1}, {0, 0}} {
		if p.Dash(0, lengths...); len(p.dash) != 0 {
			t.Errorf("dashed %v, the path keeps %v", lengths, p.dash)
		}
	}
}

// TestFillRule fills and clips to rings of two squares and of two
func TestFillRule(t *testing.T) {
	blue := style.RGB(20, 60, 230)
	isBlue := func(c color.RGBA) bool { return c.B > 180 && c.R < 120 }
	isWhite := func(c color.RGBA) bool { return c.R > 240 && c.G > 240 && c.B > 240 }
	view := func(rule FillRule) func() {
		return func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(func(p *Painter, r Rect) {
				var ring Path
				ring.MoveTo(0, 0).LineTo(100, 0).LineTo(100, 100).LineTo(0, 100).Close()
				ring.MoveTo(25, 25).LineTo(75, 25).LineTo(75, 75).LineTo(25, 75).Close()
				ring.FillRule(rule)
				p.FillPath(&ring, blue)
				var circles Path
				circles.Circle(200, 50, 45).Circle(200, 50, 25).FillRule(rule)
				p.FillPath(&circles, blue)
			})
		}
	}
	for _, tiled := range []bool{false, true} {
		for _, rule := range []FillRule{NonZero, EvenOdd} {
			func() {
				if tiled {
					defer func(most, tile int) { pathMaskMax, pathTile = most, tile }(pathMaskMax, pathTile)
					pathMaskMax, pathTile = 0, 17
				}
				img := renderView(view(rule), 380, 100, 1)
				for _, x := range []int{50, 200} {
					hole := img.RGBAAt(x, 50)
					if rule == NonZero && !isBlue(hole) || rule == EvenOdd && !isWhite(hole) {
						t.Errorf("tiled %v, rule %d: the hole at x=%d shows %v", tiled, rule, x, hole)
					}
				}
				for _, x := range []int{12, 162} {
					if band := img.RGBAAt(x, 50); !isBlue(band) {
						t.Errorf("tiled %v, rule %d: the band at x=%d shows %v", tiled, rule, x, band)
					}
				}
			}()
		}
	}
}

// TestPathContains tests points of a ring of two circles by both rules,
func TestPathContains(t *testing.T) {
	var ring Path
	ring.Circle(50, 50, 40).Circle(50, 50, 20)
	for _, tc := range []struct {
		x, y             float32
		nonZero, evenOdd bool
	}{
		{50, 50, true, false},  // the hole
		{50, 20, true, true},   // the band
		{88, 50, true, true},   // inside the curve near its edge
		{91, 50, false, false}, // just outside it
		{80, 80, false, false}, // outside the corner of the circle
		{-5, 50, false, false},
	} {
		ring.FillRule(NonZero)
		if got := ring.Contains(tc.x, tc.y); got != tc.nonZero {
			t.Errorf("NonZero: Contains(%v, %v) = %v", tc.x, tc.y, got)
		}
		ring.FillRule(EvenOdd)
		if got := ring.Contains(tc.x, tc.y); got != tc.evenOdd {
			t.Errorf("EvenOdd: Contains(%v, %v) = %v", tc.x, tc.y, got)
		}
	}
	// A subpath drawn the other way round leaves a hole by either rule.
	hole := new(Path).MoveTo(0, 0).LineTo(100, 0).LineTo(100, 100).LineTo(0, 100).Close().
		MoveTo(25, 25).LineTo(25, 75).LineTo(75, 75).LineTo(75, 25).Close()
	if hole.Contains(50, 50) || !hole.Contains(10, 50) {
		t.Error("a subpath wound the other way round does not leave a hole")
	}
	// Open subpaths close, as filling closes them.
	var tri Path
	tri.MoveTo(0, 0).LineTo(100, 0).LineTo(0, 100)
	if !tri.Contains(20, 20) || tri.Contains(80, 80) {
		t.Error("an open triangle does not contain what it fills")
	}
	// Trim keeps what it fills: the first half of a square's outline is
	// the triangle under its diagonal.
	var sq Path
	sq.MoveTo(0, 0).LineTo(100, 0).LineTo(100, 100).LineTo(0, 100).Close().Trim(0, 0.5)
	if !sq.Contains(80, 20) || sq.Contains(20, 80) {
		t.Error("a trimmed path does not contain what it fills")
	}
	if (&Path{}).Contains(0, 0) {
		t.Error("an empty path contains a point")
	}
	ring.Contains(50, 50)
	if n := testing.AllocsPerRun(100, func() { ring.Contains(50, 20) }); n != 0 && !raceEnabled {
		t.Errorf("Contains allocates %v times", n)
	}
}

func polylineTester(points [][2]float32, fast bool, color style.Color, scale float32) *Tester {
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *Painter, r Rect) {
			p.Clip(Rect{X: 5, Y: 5, W: 190, H: 90}, 0, func() {
				if fast {
					saved := gpuLines
					gpuLines = func(*engine) bool { return true }
					defer func() { gpuLines = saved }()
				}
				p.StrokePolyline(points, 3, color)
			})
		})
	}, 200, 100)
	tt.SetScale(scale)
	return tt
}

func TestStrokePolylineFallback(t *testing.T) {
	nan := float32(math.NaN())
	points := [][2]float32{{10, 20}, {30, 70}, {60, 20}, {60, 20}, {80, 60}, {nan, nan}, {110, 25}, {170, 60}}
	for _, color := range []style.Color{style.RGB(20, 60, 230), style.RGBA(20, 60, 230, .4)} {
		got := polylineTester(points, false, color, 2)
		want := NewTester(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *Painter, r Rect) {
				var path Path
				move := true
				for _, pt := range points {
					if math.IsNaN(float64(pt[0])) {
						move = true
						continue
					}
					if move {
						path.MoveTo(pt[0], pt[1])
						move = false
					} else {
						path.LineTo(pt[0], pt[1])
					}
				}
				p.Clip(Rect{X: 5, Y: 5, W: 190, H: 90}, 0, func() { p.StrokePath(&path, 3, color) })
			})
		}, 200, 100)
		want.SetScale(2)
		if !bytes.Equal(got.Image().Pix, want.Image().Pix) {
			t.Fatal("CPU fallback differs", color)
		}
		if color.A < 255 {
			fast := polylineTester(points, true, color, 2)
			if !bytes.Equal(fast.Image().Pix, want.Image().Pix) {
				t.Fatal("translucent GPU line accumulates alpha")
			}
		}
	}
}

func TestStrokePolylineCapsules(t *testing.T) {
	points := [][2]float32{{-10, 20}, {30, 70}, {60, 20}, {80, 60}, {float32(math.Inf(1)), 0}, {110, 25}, {170, 60}, {210, 20}}
	for _, scale := range []float32{1, 2} {
		tt := polylineTester(points, true, style.RGB(20, 60, 230), scale)
		if n := countBlue(tt.Image()); n < 500*int(scale*scale) {
			t.Fatal("missing line", n)
		}
		img := tt.Image()
		for y := 0; y < img.Rect.Dy(); y++ {
			for x := 0; x < img.Rect.Dx(); x++ {
				c := img.RGBAAt(x, y)
				if (x < int(5*scale) || x >= int(195*scale) || y < int(5*scale) || y >= int(95*scale)) && c.B > 180 && c.R < 120 {
					t.Fatal("line escapes clip", x, y)
				}
			}
		}
	}
}

// A translucent line of one segment has nothing to overlap, so on a GPU it
// takes no mask, and looks as the mask would. With more, it keeps to the
// mask.
func TestStrokePolylineOneSegment(t *testing.T) {
	nan := float32(math.NaN())
	translucent := style.RGBA(20, 60, 230, .4)
	for _, tc := range []struct {
		name   string
		points [][2]float32
		color  style.Color
		mask   bool
	}{
		{"opaque", [][2]float32{{10, 90}, {90, 10}}, style.RGB(20, 60, 230), false},
		{"translucent", [][2]float32{{10, 90}, {90, 10}}, translucent, false},
		{"beside points alone", [][2]float32{{50, 50}, {nan, nan}, {10, 90}, {90, 10}, {nan, nan}, {20, 20}}, translucent, false},
		{"two segments", [][2]float32{{10, 90}, {50, 10}, {90, 90}}, translucent, true},
		{"two lines", [][2]float32{{10, 90}, {90, 10}, {nan, nan}, {10, 10}, {90, 90}}, translucent, true},
	} {
		for _, scale := range []float32{1, 2} {
			tt := polylineTester(tc.points, true, tc.color, scale)
			img := tt.Image()
			if mask := len(tt.h.last.Glyphs) > 0; mask != tc.mask {
				t.Errorf("%s at scale %v: drew a mask: %v, want %v", tc.name, scale, mask, tc.mask)
			}
			want := polylineTester(tc.points, false, tc.color, scale).Image()
			blank := polylineTester(nil, false, tc.color, scale).Image()
			// Against what the line itself draws, as most of the picture
			// is the same without it.
			diff, ink := 0, 0
			for i, v := range want.Pix {
				diff += int(math.Abs(float64(int(v) - int(img.Pix[i]))))
				ink += int(math.Abs(float64(int(v) - int(blank.Pix[i]))))
			}
			if ink == 0 || diff*10 > ink {
				t.Errorf("%s at scale %v: differs from the mask by %d, of the %d it draws", tc.name, scale, diff, ink)
			}
		}
	}
}

func TestStrokePolylineInvalid(t *testing.T) {
	for _, points := range [][][2]float32{nil, {{20, 20}}, {{float32(math.NaN()), 0}}, {{10, 10}, {float32(math.Inf(1)), 20}, {30, 30}}} {
		if n := countBlue(polylineTester(points, true, style.RGB(20, 60, 230), 1).Image()); n != 0 {
			t.Fatal("isolated point draws", n)
		}
	}
}

func TestStrokePolylineOutline(t *testing.T) {
	points := make([][2]float32, 100)
	for i := range points {
		points[i] = [2]float32{10 + float32(i)*1.8, 50 + 25*float32(math.Sin(float64(i)/3))}
	}
	for _, scale := range []float32{1, 2} {
		outline := polylineTester(points, false, style.RGB(20, 60, 230), scale).Image()
		capsules := polylineTester(points, true, style.RGB(20, 60, 230), scale).Image()
		diff := 0
		for i, v := range outline.Pix {
			diff += int(math.Abs(float64(int(v) - int(capsules.Pix[i]))))
		}
		// Capsule edges blend independently; interiors and geometry agree.
		if float64(diff)/float64(len(outline.Pix)) > 3 {
			t.Fatal("capsules change the outline", diff)
		}
	}
}

// TestStrokePolylineAfterAStyledPath strokes a polyline right after a path
// with butt caps, miter joins and dashes, which shares its flattened form:
// the polyline draws round and whole, as it does alone.
func TestStrokePolylineAfterAStyledPath(t *testing.T) {
	points := [][2]float32{{10, 20}, {30, 70}, {60, 20}, {float32(math.NaN()), 0}, {110, 25}, {170, 60}}
	draw := func(styled bool) []byte {
		tt := NewTester(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *Painter, r Rect) {
				if styled {
					var path Path
					path.MoveTo(20, 90).LineTo(180, 90).Cap(ButtCap).Join(MiterJoin).Dash(0, 4, 4)
					p.StrokePath(&path, 0.5, style.RGBA(0, 0, 0, 0.01))
				}
				p.StrokePolyline(points, 3, style.RGB(20, 60, 230))
			})
		}, 200, 100)
		img := tt.Image()
		return img.Pix[:img.Stride*80]
	}
	if !bytes.Equal(draw(true), draw(false)) {
		t.Fatal("the polyline takes the style of the path stroked before it")
	}
}

func countBlue(img *image.RGBA) int {
	n := 0
	for i := 0; i < len(img.Pix); i += 4 {
		if p := img.Pix[i:]; p[2] > 180 && p[0] < 120 && p[1] < 120 {
			n++
		}
	}
	return n
}

// TestShapesTakeNoTextCorrection draws paths, filled in colors and a
// gradient, stroked and rotated, and an icon, under the gamma and contrast
// Windows corrects text with (scene.TextParams, #3692): their edges are
// geometric, the same as without them, while text beside them is
// corrected.
func TestShapesTakeNoTextCorrection(t *testing.T) {
	blue := style.RGB(30, 100, 220)
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(80)).Draw(func(p *Painter, r Rect) {
			p.Fill(r, style.RGB(255, 255, 255), 0)
			var wedge Path
			wedge.MoveTo(2, 2).LineTo(12, 30).LineTo(2, 30).Close()
			p.FillPath(&wedge, blue)
			var faint Path
			faint.MoveTo(20, 2).LineTo(30, 30).LineTo(20, 30).Close()
			p.FillPath(&faint, style.RGBA(30, 100, 220, 0.28))
			var area Path
			area.MoveTo(40, 30).LineTo(55, 4).LineTo(70, 22).LineTo(70, 30).Close()
			p.FillPathGradient(&area, LinearGradient{From: blue, To: style.RGB(220, 40, 60), Angle: 90})
			var line Path
			line.MoveTo(80, 28).LineTo(110, 3)
			p.StrokePath(&line, 1.5, blue)
			p.Transform(Rotation(17).Then(Translation(130, 16)), func() {
				var tilted Path
				tilted.MoveTo(-10, -10).LineTo(10, -6).LineTo(0, 12).Close()
				p.FillPath(&tilted, blue)
			})
			p.Icon(circleSVG, Rect{X: 160, Y: 4, W: 25, H: 25}, blue)
			p.Text(p.ShapeText("Hello", style.FontSize(14), 0), 4, 40, blue)
		})
	}, 200, 80)
	s := *tt.scene()
	render := func(text scene.TextParams) *image.RGBA {
		s := s
		s.Text = text
		var r raster.Renderer
		r.Render(&s)
		return &image.RGBA{Pix: r.Image.RGBA(), Stride: 4 * r.Image.W, Rect: image.Rect(0, 0, r.Image.W, r.Image.H)}
	}
	plain := render(scene.TextParams{})
	windows := render(scene.TextParams{GammaRatios: scene.GammaRatios(1.8), Contrast: 1, SubpixelContrast: 0.5})
	differ := func(y0, y1 int) (n int) {
		for y := y0; y < y1; y++ {
			for x := range plain.Rect.Dx() {
				i := plain.PixOffset(x, y)
				if !bytes.Equal(plain.Pix[i:i+4], windows.Pix[i:i+4]) {
					n++
				}
			}
		}
		return n
	}
	if n := differ(0, 36); n != 0 {
		t.Errorf("%d pixels of shapes take the text's correction", n)
	}
	if n := differ(38, 80); n == 0 {
		t.Error("the text took no correction: the test checks nothing")
	}
}
