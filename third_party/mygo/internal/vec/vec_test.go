package vec

import (
	"bytes"
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
)

// maskOf rasterizes what draw draws into a w×h mask of one byte per pixel.
func maskOf(w, h int, draw func(*Rasterizer)) []byte {
	var z Rasterizer
	z.Reset(w, h)
	draw(&z)
	dst := make([]byte, w*h)
	z.Mask(dst, w)
	return dst
}

// checkMask compares a mask with the rows wanted, each row a row of pixels.
func checkMask(t *testing.T, got []byte, w int, want [][]byte) {
	t.Helper()
	for y, row := range want {
		for x, wv := range row {
			if got[y*w+x] != wv {
				t.Errorf("pixel (%d,%d) = %d, want %d", x, y, got[y*w+x], wv)
				return
			}
		}
	}
}

// TestRasterizerRectangle checks a shape with straight edges: the pixels
// inside are covered whole, and the ones outside not at all.
func TestRasterizerRectangle(t *testing.T) {
	got := maskOf(8, 6, func(z *Rasterizer) {
		z.MoveTo(2, 2)
		z.LineTo(6, 2)
		z.LineTo(6, 5)
		z.LineTo(2, 5)
		z.ClosePath()
	})
	want := [][]byte{
		{0, 0, 0, 0, 0, 0, 0, 0},
		{0, 0, 0, 0, 0, 0, 0, 0},
		{0, 0, 255, 255, 255, 255, 0, 0},
		{0, 0, 255, 255, 255, 255, 0, 0},
		{0, 0, 255, 255, 255, 255, 0, 0},
		{0, 0, 0, 0, 0, 0, 0, 0},
	}
	checkMask(t, got, 8, want)

	// A path left open is closed by the mask itself.
	open := maskOf(8, 6, func(z *Rasterizer) {
		z.MoveTo(2, 2)
		z.LineTo(6, 2)
		z.LineTo(6, 5)
		z.LineTo(2, 5)
	})
	if !bytes.Equal(open, got) {
		t.Errorf("an open path covers %v, want %v", open, got)
	}
}

// TestRasterizerTriangle checks a slanted edge: the pixels it crosses are
// covered in part, by how much of them the edge covers.
func TestRasterizerTriangle(t *testing.T) {
	got := maskOf(4, 3, func(z *Rasterizer) {
		z.MoveTo(0, 0)
		z.LineTo(2, 0)
		z.LineTo(0, 2)
		z.ClosePath()
	})
	want := [][]byte{
		{255, 128, 0, 0},
		{128, 0, 0, 0},
		{0, 0, 0, 0},
	}
	checkMask(t, got, 4, want)
}

// TestRasterizerEvenOdd checks the even-odd rule: what two contours cover
// twice is outside the shape.
func TestRasterizerEvenOdd(t *testing.T) {
	draw := func(z *Rasterizer) {
		z.MoveTo(1, 1)
		z.LineTo(5, 1)
		z.LineTo(5, 4)
		z.LineTo(1, 4)
		z.ClosePath()
		z.MoveTo(3, 2)
		z.LineTo(7, 2)
		z.LineTo(7, 5)
		z.LineTo(3, 5)
		z.ClosePath()
	}

	var z Rasterizer
	z.Reset(8, 6)
	draw(&z)
	nonZero := make([]byte, 8*6)
	z.Mask(nonZero, 8)
	want := [][]byte{
		{0, 0, 0, 0, 0, 0, 0, 0},
		{0, 255, 255, 255, 255, 0, 0, 0},
		{0, 255, 255, 255, 255, 255, 255, 0},
		{0, 255, 255, 255, 255, 255, 255, 0},
		{0, 0, 0, 255, 255, 255, 255, 0},
		{0, 0, 0, 0, 0, 0, 0, 0},
	}
	checkMask(t, nonZero, 8, want)

	z.Reset(8, 6)
	draw(&z)
	evenOdd := make([]byte, 8*6)
	z.MaskEvenOdd(evenOdd, 8)
	want = [][]byte{
		{0, 0, 0, 0, 0, 0, 0, 0},
		{0, 255, 255, 255, 255, 0, 0, 0},
		{0, 255, 255, 0, 0, 255, 255, 0},
		{0, 255, 255, 0, 0, 255, 255, 0},
		{0, 0, 0, 255, 255, 255, 255, 0},
		{0, 0, 0, 0, 0, 0, 0, 0},
	}
	checkMask(t, evenOdd, 8, want)
}

// TestRasterizerCurves checks what a curve draws: a curve whose control
// points lie on a straight line draws that line, and a curve that bows
// away from it covers more than the line does.
func TestRasterizerCurves(t *testing.T) {
	straight := maskOf(8, 6, func(z *Rasterizer) {
		z.MoveTo(2, 2)
		z.LineTo(6, 2)
		z.LineTo(6, 5)
		z.LineTo(2, 5)
		z.ClosePath()
	})

	// A quadratic curve with its control point on the line draws the line.
	quad := maskOf(8, 6, func(z *Rasterizer) {
		z.MoveTo(2, 2)
		z.QuadTo(4, 2, 6, 2)
		z.LineTo(6, 5)
		z.QuadTo(4, 5, 2, 5)
		z.ClosePath()
	})
	if !bytes.Equal(quad, straight) {
		t.Errorf("a quadratic curve on a line covers %v, want %v", quad, straight)
	}

	// A cubic one does too.
	cube := maskOf(8, 6, func(z *Rasterizer) {
		z.MoveTo(2, 2)
		z.CubeTo(4, 2, 4, 2, 6, 2)
		z.LineTo(6, 5)
		z.CubeTo(4, 5, 4, 5, 2, 5)
		z.ClosePath()
	})
	if !bytes.Equal(cube, straight) {
		t.Errorf("a cubic curve on a line covers %v, want %v", cube, straight)
	}

	// A curve that bows above its chord covers more than the chord does,
	// and the pixels of the bow are covered in part.
	bulge := maskOf(4, 4, func(z *Rasterizer) {
		z.MoveTo(0, 2)
		z.QuadTo(2, 0, 4, 2)
		z.LineTo(4, 4)
		z.LineTo(0, 4)
		z.ClosePath()
	})
	for y := 2; y < 4; y++ {
		for x := range 4 {
			if bulge[y*4+x] != 255 {
				t.Errorf("pixel (%d,%d) below the bow = %d, want 255", x, y, bulge[y*4+x])
			}
		}
	}
	if coverage(bulge[:4]) != 0 {
		t.Errorf("the first row of the bow is covered: %v", bulge[:4])
	}
	if coverage(bulge[4:8]) == 0 || coverage(bulge[4:8]) >= 4*255 {
		t.Errorf("the row of the bow is covered %d, want in part", coverage(bulge[4:8]))
	}
	// The shape is the rectangle below the chord and the bow above it: the
	// bow's area is between two thirds of its width times its height and
	// that height times its width.
	if area := float64(coverage(bulge)) / 255; area <= 8 || area >= 13.4 {
		t.Errorf("the area of the bowed shape = %v, want between 8 and 13.4", area)
	}

	// A cubic curve bows above its chord as well.
	cubic := maskOf(4, 4, func(z *Rasterizer) {
		z.MoveTo(0, 2)
		z.CubeTo(2, 0, 2, 0, 4, 2)
		z.LineTo(4, 4)
		z.LineTo(0, 4)
		z.ClosePath()
	})
	for y := 2; y < 4; y++ {
		for x := range 4 {
			if cubic[y*4+x] != 255 {
				t.Errorf("pixel (%d,%d) below the cubic bow = %d, want 255", x, y, cubic[y*4+x])
			}
		}
	}
	if coverage(cubic[:8]) == 0 {
		t.Errorf("the cubic curve bows nowhere: %v", cubic[:8])
	}
	if area := float64(coverage(cubic)) / 255; area <= 8 || area >= 13.4 {
		t.Errorf("the area of the cubic shape = %v, want between 8 and 13.4", area)
	}
}

// TestRasterizerWideEdge checks a slanted edge that crosses many pixels
// of a row: each of them is covered by how much of the shape falls in it.
func TestRasterizerWideEdge(t *testing.T) {
	got := maskOf(10, 2, func(z *Rasterizer) {
		z.MoveTo(0, 0)
		z.LineTo(9, 1)
		z.LineTo(0, 1)
		z.ClosePath()
	})
	// The shape is a triangle a pixel high: its height over a column x is
	// 1 - x/9, so the pixels of the row are covered by that much of them.
	want := []float64{
		1 - 1.0/18, 1 - 3.0/18, 1 - 5.0/18, 1 - 7.0/18, 0.5,
		1 - 11.0/18, 1 - 13.0/18, 1 - 15.0/18, 1 - 17.0/18, 0,
	}
	for x, w := range want {
		got := float64(got[x]) / 255
		if got < w-0.01 || got > w+0.01 {
			t.Errorf("pixel (%d,0) = %v, want %v", x, got, w)
		}
	}
	if coverage(got[10:]) != 0 {
		t.Errorf("the row below the shape is covered: %v", got[10:])
	}
}

// An edge millions of pixels wide covers half of the row it crosses: what
// is left of the mask counts at once, as adding up its cells, each too
// little for float32, would not come to half.
func TestRasterizerEdgeFarWider(t *testing.T) {
	const far = 11.25e6
	got := maskOf(4, 1, func(z *Rasterizer) {
		z.MoveTo(-far, 0)
		z.LineTo(far, 1)
		z.LineTo(-far, 1)
	})
	for x, v := range got {
		if v < 127 || v > 128 {
			t.Errorf("pixel %d covers %d of 255, want half", x, v)
		}
	}
}

// TestRasterizerEvenOddPartial checks the even-odd rule where a contour
// covers a pixel in part: what is covered twice is outside, and what is
// covered once and a half is half covered.
func TestRasterizerEvenOddPartial(t *testing.T) {
	draw := func(z *Rasterizer) {
		z.MoveTo(0, 0)
		z.LineTo(2, 0)
		z.LineTo(2, 2)
		z.LineTo(0, 2)
		z.ClosePath()
		z.MoveTo(0, 0)
		z.LineTo(2, 0)
		z.LineTo(0, 2)
		z.ClosePath()
	}

	var z Rasterizer
	z.Reset(3, 3)
	draw(&z)
	nonZero := make([]byte, 3*3)
	z.Mask(nonZero, 3)
	checkMask(t, nonZero, 3, [][]byte{
		{255, 255, 0},
		{255, 255, 0},
		{0, 0, 0},
	})

	z.Reset(3, 3)
	draw(&z)
	evenOdd := make([]byte, 3*3)
	z.MaskEvenOdd(evenOdd, 3)
	checkMask(t, evenOdd, 3, [][]byte{
		{0, 128, 0},
		{128, 255, 0},
		{0, 0, 0},
	})
}

// TestRasterizerOutside checks what a shape that reaches out of the mask
// covers: the part of it inside, and nothing else.
func TestRasterizerOutside(t *testing.T) {
	// Above the mask: only the part of the shape that falls in the first
	// row is covered.
	above := maskOf(4, 3, func(z *Rasterizer) {
		z.MoveTo(0, -1)
		z.LineTo(2, -1)
		z.LineTo(2, 0.5)
		z.LineTo(0, 0.5)
		z.ClosePath()
	})
	checkMask(t, above, 4, [][]byte{
		{128, 128, 0, 0},
		{0, 0, 0, 0},
		{0, 0, 0, 0},
	})

	// Below the mask, the same.
	below := maskOf(4, 3, func(z *Rasterizer) {
		z.MoveTo(0, 2.5)
		z.LineTo(2, 2.5)
		z.LineTo(2, 4)
		z.LineTo(0, 4)
		z.ClosePath()
	})
	checkMask(t, below, 4, [][]byte{
		{0, 0, 0, 0},
		{0, 0, 0, 0},
		{128, 128, 0, 0},
	})

	// To the left of the mask: the part of the shape that is inside it.
	left := maskOf(4, 3, func(z *Rasterizer) {
		z.MoveTo(-1, 0)
		z.LineTo(1, 0)
		z.LineTo(1, 2)
		z.LineTo(-1, 2)
		z.ClosePath()
	})
	checkMask(t, left, 4, [][]byte{
		{255, 0, 0, 0},
		{255, 0, 0, 0},
		{0, 0, 0, 0},
	})

	// A shape that is nowhere near the mask covers nothing.
	away := maskOf(4, 3, func(z *Rasterizer) {
		z.MoveTo(10, 10)
		z.LineTo(12, 10)
		z.LineTo(12, 12)
		z.LineTo(10, 12)
		z.ClosePath()
	})
	checkMask(t, away, 4, [][]byte{
		{0, 0, 0, 0},
		{0, 0, 0, 0},
		{0, 0, 0, 0},
	})
}

// TestRasterizerReset checks that a rasterizer used again draws only what
// it is given, in the mask it is given.
func TestRasterizerReset(t *testing.T) {
	var z Rasterizer
	z.Reset(8, 6)
	z.MoveTo(2, 2)
	z.LineTo(6, 2)
	z.LineTo(6, 5)
	z.LineTo(2, 5)
	z.ClosePath()
	dst := make([]byte, 8*6)
	z.Mask(dst, 8)
	if coverage(dst) == 0 {
		t.Fatal("the rectangle covers nothing")
	}

	// A smaller mask, and only what is drawn in it.
	z.Reset(4, 3)
	z.MoveTo(0, 0)
	z.LineTo(2, 0)
	z.LineTo(2, 2)
	z.LineTo(0, 2)
	z.ClosePath()
	small := make([]byte, 4*3)
	z.Mask(small, 4)
	checkMask(t, small, 4, [][]byte{
		{255, 255, 0, 0},
		{255, 255, 0, 0},
		{0, 0, 0, 0},
	})

	// A bigger mask again: what was drawn before is gone.
	z.Reset(8, 6)
	z.MoveTo(0, 0)
	z.LineTo(1, 0)
	z.LineTo(1, 1)
	z.LineTo(0, 1)
	z.ClosePath()
	big := make([]byte, 8*6)
	z.Mask(big, 8)
	checkMask(t, big, 8, [][]byte{
		{255, 0, 0, 0, 0, 0, 0, 0},
		{0, 0, 0, 0, 0, 0, 0, 0},
		{0, 0, 0, 0, 0, 0, 0, 0},
		{0, 0, 0, 0, 0, 0, 0, 0},
		{0, 0, 0, 0, 0, 0, 0, 0},
		{0, 0, 0, 0, 0, 0, 0, 0},
	})
}

// TestRasterizerStride checks a mask whose rows are wider than the shape
// in it: the rest of the row is left as it was.
func TestRasterizerStride(t *testing.T) {
	var z Rasterizer
	z.Reset(4, 2)
	z.MoveTo(0, 0)
	z.LineTo(2, 0)
	z.LineTo(2, 2)
	z.LineTo(0, 2)
	z.ClosePath()
	dst := bytes.Repeat([]byte{0xAB}, 6*2)
	z.Mask(dst, 6)
	for y := range 2 {
		for x := range 4 {
			want := byte(0)
			if x < 2 {
				want = 255
			}
			if dst[y*6+x] != want {
				t.Errorf("pixel (%d,%d) = %d, want %d", x, y, dst[y*6+x], want)
			}
		}
		if dst[y*6+4] != 0xAB || dst[y*6+5] != 0xAB {
			t.Errorf("row %d past the shape = %v, want untouched", y, dst[y*6+4:y*6+6])
		}
	}
}

// coverage adds the coverage of a mask.
func coverage(b []byte) int {
	n := 0
	for _, v := range b {
		n += int(v)
	}
	return n
}

// TestRasterizerSumsOnlyWhatEdgesReach rasterizes thin strokes and dots
// across masks much larger than them, as of long thin paths, with edges
// past every side of the mask, by both rules, reusing one rasterizer at
// sizes that grow and shrink: each mask, which sums each row only where
// edges reached it, is the running sum of its whole rows, and each Reset
// leaves nothing of the path before.
func TestRasterizerSumsOnlyWhatEdgesReach(t *testing.T) {
	rnd := rand.New(rand.NewPCG(3433, 2))
	var z Rasterizer
	for i := range 40 {
		w, h := 1+rnd.IntN(300), 1+rnd.IntN(200)
		z.Reset(w, h)
		for range 1 + rnd.IntN(6) {
			// A quadrilateral, often thin, its points reaching past the mask.
			x, y := rnd.Float32()*float32(w+80)-40, rnd.Float32()*float32(h+80)-40
			dx, dy := rnd.Float32()*400-200, rnd.Float32()*400-200
			k := 0.2 + rnd.Float32()*3
			z.MoveTo(x, y)
			z.LineTo(x+dx, y+dy)
			z.LineTo(x+dx-dy/(dx*dx+dy*dy+1)*k*20, y+dy+dx/(dx*dx+dy*dy+1)*k*20+k)
			z.LineTo(x+k, y+k/2)
			z.ClosePath()
		}
		z.ClosePath()
		// The masks of the whole rows' running sums.
		nonZeroWant, evenOddWant := make([]byte, w*h), make([]byte, w*h)
		for y := range h {
			var acc float32
			for x := range w {
				acc += z.acc[y*w+x]
				nonZeroWant[y*w+x], evenOddWant[y*w+x] = nonZero(acc), evenOdd(acc)
			}
		}
		got := make([]byte, w*h)
		for i := range got {
			got[i] = 7 // what Mask must write over
		}
		z.Mask(got, w)
		if !bytes.Equal(got, nonZeroWant) {
			t.Fatalf("mask %d (%d×%d) differs from its rows' running sums", i, w, h)
		}
		z.MaskEvenOdd(got, w)
		if !bytes.Equal(got, evenOddWant) {
			t.Fatalf("even-odd mask %d (%d×%d) differs from its rows' running sums", i, w, h)
		}
		if i%2 == 1 {
			// Emptied, it draws nothing.
			z.Reset(w, h)
			for _, v := range z.acc {
				if v != 0 {
					t.Fatalf("mask %d keeps %v after Reset", i, v)
				}
			}
		}
	}
}

// TestLineToInteriorMatchesGeneral verifies that the interior scanline fast
// path in LineTo accumulates what the general floor/ceil path does across
// steep, shallow, horizontal, vertical, and subpixel edges, and random
// polygons, and that Mask reads it as a plain running sum would. The two
// paths agree to a few ulps, not bit for bit: Go may fuse their multiplies
// and adds differently (FMA on arm64 and amd64 v3).
func TestLineToInteriorMatchesGeneral(t *testing.T) {
	const w, h = 64, 48
	refLineTo := func(acc []float32, ax, ay, bx, by float32) {
		dir := float32(1)
		if ay > by {
			dir = -1
			ax, ay, bx, by = bx, by, ax, ay
		}
		if by-ay <= 0 || by <= 0 || ay >= float32(h) {
			return
		}
		dxdy := (bx - ax) / (by - ay)
		x := ax
		y0 := int(math.Floor(float64(ay)))
		y1 := int(math.Ceil(float64(by)))
		if y0 < 0 {
			x += dxdy * (0 - ay)
			ay = 0
			y0 = 0
		}
		y1 = min(y1, h)
		for y := y0; y < y1; y++ {
			fy := float32(y)
			dy := min(fy+1, by) - max(fy, ay)
			xNext := x + dy*dxdy
			d := dy * dir
			row := acc[y*w : (y+1)*w]
			x0, x1 := x, xNext
			if x0 > x1 {
				x0, x1 = x1, x0
			}
			x0i := int(math.Floor(float64(x0)))
			x0f := float32(x0i)
			x1i := int(math.Ceil(float64(x1)))
			x1c := float32(x1i)
			if x1i <= x0i+1 {
				xmf := 0.5*(x+xNext) - x0f
				add(row, x0i, d-d*xmf)
				add(row, x0i+1, d*xmf)
			} else {
				s := 1 / (x1 - x0)
				x0fr := x0 - x0f
				omx := 1 - x0fr
				a0 := 0.5 * s * omx * omx
				x1fr := x1 - x1c + 1
				am := 0.5 * s * x1fr * x1fr
				add(row, x0i, d*a0)
				if x1i == x0i+2 {
					add(row, x0i+1, d*(1-a0-am))
				} else {
					a1 := s * (1.5 - x0fr)
					add(row, x0i+1, d*(a1-a0))
					for xi := x0i + 2; xi < x1i-1; xi++ {
						add(row, xi, d*s)
					}
					a2 := a1 + s*float32(x1i-x0i-3)
					add(row, x1i-1, d*(1-a2-am))
				}
				add(row, x1i, d*am)
			}
			x = xNext
		}
	}

	var z Rasterizer
	ref := make([]float32, w*h)
	mask, want := make([]byte, w*h), make([]byte, w*h)
	draw := func(name string, pts [][2]float32) {
		t.Helper()
		z.Reset(w, h)
		clear(ref)
		z.MoveTo(pts[0][0], pts[0][1])
		for i := 1; i < len(pts); i++ {
			z.LineTo(pts[i][0], pts[i][1])
			refLineTo(ref, pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1])
		}
		refLineTo(ref, pts[len(pts)-1][0], pts[len(pts)-1][1], pts[0][0], pts[0][1])
		z.ClosePath()
		for i := range ref {
			if d := z.acc[i] - ref[i]; d > 1e-5 || d < -1e-5 {
				t.Fatalf("%s: acc[%d] (x=%d,y=%d) = %v, want %v", name, i, i%w, i/w, z.acc[i], ref[i])
			}
		}
		// Mask, which sums only the spans edges reached, as a running
		// sum of every cell would.
		for y := range h {
			var a float32
			for x := range w {
				a += z.acc[y*w+x]
				want[y*w+x] = nonZero(a)
			}
		}
		z.Mask(mask, w)
		for i := range mask {
			if mask[i] != want[i] {
				t.Fatalf("%s: mask[%d] (x=%d,y=%d) = %d, want %d", name, i, i%w, i/w, mask[i], want[i])
			}
		}
	}

	// Mix interior edges ([1, w-2)), border-adjacent edges, and out-of-bounds edges.
	draw("fixed", [][2]float32{
		{2.25, 1.1}, {58.75, 42.9}, {3.5, 41.2}, {61.9, 3.3},
		{1.0, 10.0}, {61.999, 10.5}, {30.0, 2.0}, {30.0, 46.0},
		{-4.5, -2.0}, {68.5, 50.0}, {12.3, 24.7}, {12.31, 24.72},
		{55.1, 15.0}, {4.9, 15.0}, {1.01, 0.25}, {61.95, 47.75},
	})
	r := rand.New(rand.NewPCG(7, 11))
	for n := range 500 {
		pts := make([][2]float32, 3+r.IntN(6))
		for i := range pts {
			// Mostly inside, some across the edges and beyond.
			pts[i] = [2]float32{r.Float32()*(w+16) - 8, r.Float32()*(h+16) - 8}
			if r.IntN(4) == 0 {
				pts[i][0] = 1 + r.Float32()*(w-3)
			}
		}
		draw(fmt.Sprintf("random %d", n), pts)
	}

	// Edges to the mask's sides from millions of pixels away, whose x
	// float32 rounds by pixels: they may stray out of the mask, though it
	// holds where they enter it and where they end.
	for n := range 4000 {
		x, y := float32(1), h*(0.5+r.Float32()/2)
		if n%2 == 0 {
			x = w - 2.25
		}
		k := (0.5 + r.Float32()/2) * (1 << 24) / w
		from := [2]float32{x + (1+r.Float32()*(w-4)-x)*k, y - y*k}
		draw(fmt.Sprintf("far %d", n), [][2]float32{from, {x, y}, {x, from[1]}})
	}

	// NaN coordinates must be ignored without panicking.
	nan := float32(math.NaN())
	z.Reset(w, h)
	z.MoveTo(nan, nan)
	z.LineTo(10, 10)
	z.MoveTo(10, 10)
	z.LineTo(nan, 20)
	z.MoveTo(10, nan)
	z.LineTo(20, 30)
	z.MoveTo(10, 10)
	z.LineTo(20, nan)
	dst := make([]byte, w*h)
	z.Mask(dst, w)
}
