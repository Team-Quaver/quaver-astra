// Package vec rasterizes vector paths (lines, quadratic and cubic Bézier
// curves) into anti-aliased coverage masks, with the signed area
// accumulation of font-rs: every edge adds the area it covers to the cells
// it crosses, and a running sum along each row gives the coverage.
package vec

import "math"

// Rasterizer accumulates the area of a path's edges. Reuse it with Reset.
type Rasterizer struct {
	w, h           int
	acc            []float32
	penX, penY     float32
	firstX, firstY float32
	open           bool
	// span holds, for each row, the first and last cells of acc that
	// edges added to, or an empty span: the rest of the row adds
	// nothing to its running sum. A long thin path's mask is mostly such
	// cells, which Mask then fills without summing, and Reset need not
	// clear.
	span [][2]int32
}

// Reset prepares the rasterizer for a w×h mask.
func (z *Rasterizer) Reset(w, h int) {
	// Only the spans edges added to hold anything but zeros.
	for y, s := range z.span[:z.h] {
		if s[0] <= s[1] {
			clear(z.acc[y*z.w+int(s[0]) : y*z.w+int(s[1])+1])
		}
	}
	z.w, z.h = w, h
	if cap(z.acc) < w*h {
		z.acc = make([]float32, w*h)
	} else {
		z.acc = z.acc[:w*h]
	}
	if cap(z.span) < h {
		z.span = make([][2]int32, h)
	}
	z.span = z.span[:h]
	for y := range z.span {
		z.span[y] = [2]int32{math.MaxInt32, -1}
	}
	z.open = false
}

// Size returns the size of the mask the rasterizer draws.
func (z *Rasterizer) Size() (w, h int) { return z.w, z.h }

// touch notes that edges add to cells x0 to x1 of row y: add moves those
// left of the row to its first cell, and leaves out those right of it.
func (z *Rasterizer) touch(y, x0, x1 int) {
	if x0 >= z.w {
		return
	}
	s := &z.span[y]
	s[0] = min(s[0], int32(max(x0, 0)))
	s[1] = max(s[1], int32(min(max(x1, 0), z.w-1)))
}

// MoveTo starts a contour, closing the previous one.
func (z *Rasterizer) MoveTo(x, y float32) {
	z.ClosePath()
	z.firstX, z.firstY, z.penX, z.penY = x, y, x, y
	z.open = true
}

// ClosePath draws a line back to the start of the contour.
func (z *Rasterizer) ClosePath() {
	if z.open {
		z.LineTo(z.firstX, z.firstY)
		z.open = false
	}
}

// QuadTo draws a quadratic Bézier curve with control point (bx, by).
func (z *Rasterizer) QuadTo(bx, by, cx, cy float32) {
	ax, ay := z.penX, z.penY
	dx, dy := ax-2*bx+cx, ay-2*by+cy
	n := int(math.Ceil(math.Sqrt(math.Sqrt(float64(dx*dx+dy*dy)) * 2)))
	n = max(1, min(n, 100))
	for i := 1; i <= n; i++ {
		t := float32(i) / float32(n)
		u := 1 - t
		z.LineTo(u*u*ax+2*u*t*bx+t*t*cx, u*u*ay+2*u*t*by+t*t*cy)
	}
}

// CubeTo draws a cubic Bézier curve with control points (bx, by) and (cx,
// cy).
func (z *Rasterizer) CubeTo(bx, by, cx, cy, dx, dy float32) {
	ax, ay := z.penX, z.penY
	ex, ey := ax-2*bx+cx, ay-2*by+cy
	fx, fy := bx-2*cx+dx, by-2*cy+dy
	dd := max(ex*ex+ey*ey, fx*fx+fy*fy)
	n := int(math.Ceil(math.Sqrt(math.Sqrt(float64(dd)) * 3)))
	n = max(1, min(n, 100))
	for i := 1; i <= n; i++ {
		t := float32(i) / float32(n)
		u := 1 - t
		a, b, c, d := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
		z.LineTo(a*ax+b*bx+c*cx+d*dx, a*ay+b*by+c*cy+d*dy)
	}
}

// LineTo draws a line from the pen.
func (z *Rasterizer) LineTo(bx, by float32) {
	ax, ay := z.penX, z.penY
	z.penX, z.penY = bx, by
	dir := float32(1)
	if ay > by {
		dir = -1
		ax, ay, bx, by = bx, by, ax, ay
	}
	if !(by-ay > 0) || by <= 0 || ay >= float32(z.h) {
		return
	}
	dxdy := (bx - ax) / (by - ay)
	x := ax
	var y0 int
	if ay < 0 {
		// Skip the rows above the mask.
		x += dxdy * (0 - ay)
		ay = 0
		y0 = 0
	} else {
		y0 = int(ay)
	}
	var y1 int
	if by >= float32(z.h) {
		y1 = z.h
	} else {
		y1 = int(by)
		if float32(y1) < by {
			y1++
		}
	}
	w := z.w
	wLimit := float32(w - 2)
	acc := z.acc
	span := z.span
	y := y0
	if x >= 1 && bx >= 1 && x < wLimit && bx < wLimit {
		for ; y < y1; y++ {
			var dy float32
			if y > y0 && y < y1-1 {
				dy = 1
			} else {
				fy := float32(y)
				dy = min(fy+1, by) - max(fy, ay)
			}
			xNext := x + dy*dxdy
			d := dy * dir
			x0, x1 := x, xNext
			if dxdy < 0 {
				x0, x1 = xNext, x
			}
			x0i := int(x0)
			x0f := float32(x0i)
			x1i := int(x1)
			if float32(x1i) < x1 {
				x1i++
			}
			hi := max(x1i, x0i+1)
			if x0 < 0 || hi >= w {
				// An edge from far away strays past bx, by the rounding
				// of its x, and out of the row: the loop below takes the
				// rest of it.
				break
			}
			row := acc[y*w : y*w+w]
			sp := &span[y]
			if int32(x0i) < sp[0] {
				sp[0] = int32(x0i)
			}
			if int32(hi) > sp[1] {
				sp[1] = int32(hi)
			}
			_ = row[hi]
			if x1i <= x0i+1 {
				xmf := 0.5*(x+xNext) - x0f
				dm := d * xmf
				row[x0i] += d - dm
				row[x0i+1] += dm
			} else {
				x1c := float32(x1i)
				s := 1 / (x1 - x0)
				x0fr := x0 - x0f
				omx := 1 - x0fr
				a0 := 0.5 * s * omx * omx
				x1fr := x1 - x1c + 1
				am := 0.5 * s * x1fr * x1fr
				row[x0i] += d * a0
				if x1i == x0i+2 {
					row[x0i+1] += d * (1 - a0 - am)
				} else {
					a1 := s * (1.5 - x0fr)
					row[x0i+1] += d * (a1 - a0)
					ds := d * s
					for xi := x0i + 2; xi < x1i-1; xi++ {
						row[xi] += ds
					}
					a2 := a1 + s*float32(x1i-x0i-3)
					row[x1i-1] += d * (1 - a2 - am)
				}
				row[x1i] += d * am
			}
			x = xNext
		}
	}
	for ; y < y1; y++ {
		fy := float32(y)
		dy := min(fy+1, by) - max(fy, ay)
		xNext := x + dy*dxdy
		d := dy * dir
		row := acc[y*w : y*w+w]
		x0, x1 := x, xNext
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		x0i := int(math.Floor(float64(x0)))
		x0f := float32(x0i)
		x1i := int(math.Ceil(float64(x1)))
		x1c := float32(x1i)
		z.touch(y, x0i, max(x1i, x0i+1))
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
				ds := d * s
				// The cells between, as add counts them, without a step
				// for each of the millions there may be past the sides.
				from, to := x0i+2, x1i-1
				if from < 0 {
					row[0] += ds * float32(min(to, 0)-from)
					from = 0
				}
				for xi := from; xi < min(to, w); xi++ {
					row[xi] += ds
				}
				a2 := a1 + s*float32(x1i-x0i-3)
				add(row, x1i-1, d*(1-a2-am))
			}
			add(row, x1i, d*am)
		}
		x = xNext
	}
}

// add adds v at x; area left of the mask counts at its first pixel and
// area right of it is dropped, since rows are summed from the left.
func add(row []float32, x int, v float32) {
	if x < 0 {
		x = 0
	}
	if x < len(row) {
		row[x] += v
	}
}

// Mask writes the coverage of the accumulated path (non-zero winding) as
// one byte per pixel into dst, rows of stride bytes.
func (z *Rasterizer) Mask(dst []byte, stride int) {
	z.ClosePath()
	for y := 0; y < z.h; y++ {
		out := dst[y*stride : y*stride+z.w]
		row, from := z.row(y, out)
		var acc float32
		var cur uint8
		if len(row) > 0 {
			outSpan := out[from : from+len(row)]
			for x, v := range row {
				if v != 0 {
					acc += v
					cur = nonZero(acc)
				}
				outSpan[x] = cur
			}
		}
		z.fillPast(y, out, cur)
	}
}

// nonZero returns the coverage of a running sum by the non-zero rule.
func nonZero(a float32) uint8 {
	if a < 0 {
		a = -a
	}
	if a > 1 {
		a = 1
	}
	return uint8(a*255 + 0.5)
}

// row returns the cells of row y of acc that edges added to, and the
// first's index, and zeroes out before it.
func (z *Rasterizer) row(y int, out []byte) ([]float32, int) {
	s := z.span[y]
	if s[0] > s[1] {
		return nil, 0
	}
	clear(out[:s[0]])
	return z.acc[y*z.w+int(s[0]) : y*z.w+int(s[1])+1], int(s[0])
}

// fillPast sets the cells of out past row y's span to v, the coverage of
// the running sum there: all of them for a row edges added nothing to.
func (z *Rasterizer) fillPast(y int, out []byte, v uint8) {
	from := 0
	if s := z.span[y]; s[0] <= s[1] {
		from = int(s[1]) + 1
	}
	rest := out[from:]
	if v == 0 {
		clear(rest)
		return
	}
	for i := range rest {
		rest[i] = v
	}
}

// MaskEvenOdd is Mask with the even-odd rule: what the path's contours
// cover an odd number of times is inside it.
func (z *Rasterizer) MaskEvenOdd(dst []byte, stride int) {
	z.ClosePath()
	for y := 0; y < z.h; y++ {
		out := dst[y*stride : y*stride+z.w]
		row, from := z.row(y, out)
		var acc float32
		var cur uint8
		if len(row) > 0 {
			outSpan := out[from : from+len(row)]
			for x, v := range row {
				if v != 0 {
					acc += v
					cur = evenOdd(acc)
				}
				outSpan[x] = cur
			}
		}
		z.fillPast(y, out, cur)
	}
}

// evenOdd returns the coverage of a running sum by the even-odd rule.
func evenOdd(a float32) uint8 {
	if a < 0 {
		a = -a
	}
	// Fold the winding number: 0, 2, 4… are outside, 1, 3, 5… inside,
	// and coverage in between ramps.
	a -= 2 * float32(int(a/2))
	if a > 1 {
		a = 2 - a
	}
	return uint8(a*255 + 0.5)
}
