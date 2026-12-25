// Package vec rasterizes vector paths (lines, quadratic and cubic Bézier
// curves) into anti-aliased coverage masks, with the signed area
// accumulation of font-rs: every edge adds the area it covers to the cells
// it crosses, and a running sum along each row gives the coverage.
package vec

import (
	"encoding/binary"
	"math"
	"unsafe"
)

// Rasterizer accumulates the area of a path's edges. Reuse it with Reset.
type Rasterizer struct {
	w, h, stride   int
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
	stride := w
	// Pad widths near power-of-two cache-line multiples by one cache line
	// (16 float32s) so tall vertical edges avoid L1D cache-set and 4K aliasing.
	if w >= 256 && w&16 == 0 {
		stride = w + 16
	}
	size := stride * h
	if cap(z.acc) < size {
		z.acc = make([]float32, size)
	} else {
		// Only the spans edges added to hold anything but zeros.
		acc := z.acc
		os := z.stride
		rowOff := 0
		for _, s := range z.span[:z.h] {
			if s[0] <= s[1] {
				clear(acc[rowOff+int(s[0]) : rowOff+int(s[1])+1])
			}
			rowOff += os
		}
		z.acc = acc[:size]
	}
	z.w, z.h, z.stride = w, h, stride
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

// finite reports whether v is neither NaN nor infinite.
func finite(v float32) bool { return v-v == 0 }

// LineTo draws a line from the pen.
func (z *Rasterizer) LineTo(bx, by float32) {
	ax, ay := z.penX, z.penY
	z.penX, z.penY = bx, by
	if z.w <= 0 {
		return
	}
	dir := float32(1)
	if ay > by {
		dir = -1
		ax, ay, bx, by = bx, by, ax, ay
	}
	if !(by-ay > 0) || by <= 0 || ay >= float32(z.h) {
		return
	}
	// An endpoint that is NaN or infinite makes dxdy, or x below, NaN or
	// infinite: such an edge is dropped, not let poison the rows.
	dxdy := (bx - ax) / (by - ay)
	if !finite(dxdy) {
		return
	}
	x := ax
	var y0 int
	if ay < 0 {
		// Skip the rows above the mask.
		x += dxdy * (0 - ay)
		if !finite(x) {
			return
		}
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
	st := z.stride
	wLimit := float32(w - 2)
	wMax := float32(w - 1)
	acc := z.acc
	span := z.span
	y := y0
	if y >= y1 {
		return
	}
	if x >= 1 && bx >= 1 && x < wLimit && bx < wLimit && w < 1<<24 {
		spSlice := span[y:y1]
		_ = acc[(y1-1)*st+w-1]
		accBase := unsafe.Pointer(&acc[0])
		rowOff := uintptr(y*st) * 4
		rowBytes := uintptr(st) * 4
		last := len(spSlice) - 1
		if dxdy == 0 {
			x0i := int(x)
			x1i := x0i + 1
			x0i32, x1i32 := int32(x0i), int32(x1i)
			xmf := x - float32(x0i)
			v0, v1 := dir*(1-xmf), dir*xmf
			colOff := rowOff + uintptr(x0i)*4
			for i := range spSlice {
				a0, a1 := v0, v1
				if i == 0 || i == last {
					fy := float32(y + i)
					dy := min(fy+1, by) - max(fy, ay)
					a0, a1 = dy*v0, dy*v1
				}
				sp := &spSlice[i]
				if x0i32 < sp[0] {
					sp[0] = x0i32
				}
				if x1i32 > sp[1] {
					sp[1] = x1i32
				}
				*(*float32)(unsafe.Add(accBase, colOff)) += a0
				*(*float32)(unsafe.Add(accBase, colOff+4)) += a1
				colOff += rowBytes
			}
			return
		}
		neg := dxdy < 0
		for i := range spSlice {
			var d, xNext float32
			if i > 0 && i < last {
				d = dir
				xNext = x + dxdy
			} else {
				fy := float32(y + i)
				dy := min(fy+1, by) - max(fy, ay)
				d = dy * dir
				xNext = x + dy*dxdy
			}
			x0, x1 := x, xNext
			if neg {
				x0, x1 = xNext, x
			}
			if x0 < 0 {
				y += i
				goto fallback
			}
			x0i := int(x0)
			x0f := float32(x0i)
			if x1 <= x0f+1 {
				hi := x0i + 1
				if hi >= w {
					y += i
					goto fallback
				}
				sp := &spSlice[i]
				if int32(x0i) < sp[0] {
					sp[0] = int32(x0i)
				}
				if int32(hi) > sp[1] {
					sp[1] = int32(hi)
				}
				xmf := 0.5*(x+xNext) - x0f
				dm := d * xmf
				cellOff := rowOff + uintptr(x0i)*4
				*(*float32)(unsafe.Add(accBase, cellOff)) += d - dm
				*(*float32)(unsafe.Add(accBase, cellOff+4)) += dm
			} else {
				if x1 > wMax {
					y += i
					goto fallback
				}
				var x1i int
				if x1 <= x0f+2 {
					x1i = x0i + 2
				} else {
					x1i = int(x1)
					if float32(x1i) < x1 {
						x1i++
					}
				}
				sp := &spSlice[i]
				if int32(x0i) < sp[0] {
					sp[0] = int32(x0i)
				}
				if int32(x1i) > sp[1] {
					sp[1] = int32(x1i)
				}
				row := unsafe.Slice((*float32)(unsafe.Add(accBase, rowOff)), w)
				_ = row[x1i]
				s := 1 / (x1 - x0)
				x0fr := x0 - x0f
				omx := 1 - x0fr
				a0 := 0.5 * s * omx * omx
				x1fr := x1 - float32(x1i) + 1
				am := 0.5 * s * x1fr * x1fr
				row[x0i] += d * a0
				if x1i == x0i+2 {
					row[x0i+1] += d * (1 - a0 - am)
				} else {
					a1 := s * (1.5 - x0fr)
					row[x0i+1] += d * (a1 - a0)
					ds := d * s
					mid := row[x0i+2 : x1i-1]
					for len(mid) >= 4 {
						m := mid[:4:4]
						m[0] += ds
						m[1] += ds
						m[2] += ds
						m[3] += ds
						mid = mid[4:]
					}
					for k := range mid {
						mid[k] += ds
					}
					a2 := a1 + s*float32(x1i-x0i-3)
					row[x1i-1] += d * (1 - a2 - am)
				}
				row[x1i] += d * am
			}
			x = xNext
			rowOff += rowBytes
		}
		return
	}
fallback:
	for ; y < y1; y++ {
		fy := float32(y)
		dy := min(fy+1, by) - max(fy, ay)
		xNext := x + dy*dxdy
		d := dy * dir
		row := acc[y*st : y*st+w]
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
	w, h, st := z.w, z.h, z.stride
	if w <= 0 || h <= 0 {
		return
	}
	accBuf := z.acc
	spans := z.span[:h]
	dstOff, accOff := 0, 0
	for y := range h {
		out := dst[dstOff : dstOff+w]
		s := spans[y]
		if s[0] > s[1] {
			clear(out)
			dstOff += stride
			accOff += st
			continue
		}
		x0, x1 := int(s[0]), int(s[1])
		if x0 > 0 {
			clear(out[:x0])
		}
		row := accBuf[accOff+x0 : accOff+x1+1]
		outSpan := out[x0 : x1+1]
		n := len(row)
		accP := unsafe.Pointer(&row[0])
		outP := unsafe.Pointer(&outSpan[0])
		var acc float32
		var cur uint8
		x := 0
		for x+3 < n {
			off := uintptr(x) * 4
			if *(*uint32)(unsafe.Add(accP, off))|*(*uint32)(unsafe.Add(accP, off+4))|
				*(*uint32)(unsafe.Add(accP, off+8))|*(*uint32)(unsafe.Add(accP, off+12)) == 0 {
				v32 := uint32(cur) * 0x01010101
				binary.LittleEndian.PutUint32(unsafe.Slice((*byte)(unsafe.Add(outP, uintptr(x))), 4), v32)
				x += 4
				if x+7 < n {
					v64 := uint64(v32) | uint64(v32)<<32
					for x+7 < n {
						o8 := uintptr(x) * 4
						if (*(*uint32)(unsafe.Add(accP, o8))|*(*uint32)(unsafe.Add(accP, o8+4))|
							*(*uint32)(unsafe.Add(accP, o8+8))|*(*uint32)(unsafe.Add(accP, o8+12)))|
							(*(*uint32)(unsafe.Add(accP, o8+16))|*(*uint32)(unsafe.Add(accP, o8+20))|
								*(*uint32)(unsafe.Add(accP, o8+24))|*(*uint32)(unsafe.Add(accP, o8+28))) != 0 {
							break
						}
						binary.LittleEndian.PutUint64(unsafe.Slice((*byte)(unsafe.Add(outP, uintptr(x))), 8), v64)
						x += 8
					}
				}
				continue
			}
			o := unsafe.Slice((*byte)(unsafe.Add(outP, uintptr(x))), 4)
			acc += *(*float32)(unsafe.Add(accP, off))
			o[0] = nonZero(acc)
			acc += *(*float32)(unsafe.Add(accP, off+4))
			o[1] = nonZero(acc)
			acc += *(*float32)(unsafe.Add(accP, off+8))
			o[2] = nonZero(acc)
			acc += *(*float32)(unsafe.Add(accP, off+12))
			cur = nonZero(acc)
			o[3] = cur
			x += 4
		}
		for ; x < n; x++ {
			acc += row[x]
			cur = nonZero(acc)
			outSpan[x] = cur
		}
		if rest := out[x1+1:]; len(rest) > 0 {
			fillByte(rest, cur)
		}
		dstOff += stride
		accOff += st
	}
}

// nonZero returns the coverage of a running sum by the non-zero rule.
func nonZero(a float32) uint8 {
	v := int32(a * 510)
	m := v >> 31
	u := uint32((v ^ m) - m)
	return uint8(min((u+1)>>1, 255))
}

// fillByte sets every byte of b to v.
func fillByte(b []byte, v uint8) {
	if v == 0 {
		clear(b)
		return
	}
	v64 := uint64(v) * 0x0101010101010101
	for len(b) >= 8 {
		binary.LittleEndian.PutUint64(b, v64)
		b = b[8:]
	}
	for i := range b {
		b[i] = v
	}
}

// MaskEvenOdd is Mask with the even-odd rule: what the path's contours
// cover an odd number of times is inside it.
func (z *Rasterizer) MaskEvenOdd(dst []byte, stride int) {
	z.ClosePath()
	w, h, st := z.w, z.h, z.stride
	if w <= 0 || h <= 0 {
		return
	}
	accBuf := z.acc
	spans := z.span[:h]
	dstOff, accOff := 0, 0
	for y := range h {
		out := dst[dstOff : dstOff+w]
		s := spans[y]
		if s[0] > s[1] {
			clear(out)
			dstOff += stride
			accOff += st
			continue
		}
		x0, x1 := int(s[0]), int(s[1])
		if x0 > 0 {
			clear(out[:x0])
		}
		row := accBuf[accOff+x0 : accOff+x1+1]
		outSpan := out[x0 : x1+1]
		n := len(row)
		accP := unsafe.Pointer(&row[0])
		outP := unsafe.Pointer(&outSpan[0])
		var acc float32
		var cur uint8
		x := 0
		for x+3 < n {
			off := uintptr(x) * 4
			b0 := *(*uint32)(unsafe.Add(accP, off))
			b1 := *(*uint32)(unsafe.Add(accP, off+4))
			b2 := *(*uint32)(unsafe.Add(accP, off+8))
			b3 := *(*uint32)(unsafe.Add(accP, off+12))
			if b0|b1|b2|b3 == 0 {
				v32 := uint32(cur) * 0x01010101
				binary.LittleEndian.PutUint32(unsafe.Slice((*byte)(unsafe.Add(outP, uintptr(x))), 4), v32)
				x += 4
				if x+7 < n {
					v64 := uint64(v32) | uint64(v32)<<32
					for x+7 < n {
						o8 := uintptr(x) * 4
						if (*(*uint32)(unsafe.Add(accP, o8))|*(*uint32)(unsafe.Add(accP, o8+4))|
							*(*uint32)(unsafe.Add(accP, o8+8))|*(*uint32)(unsafe.Add(accP, o8+12)))|
							(*(*uint32)(unsafe.Add(accP, o8+16))|*(*uint32)(unsafe.Add(accP, o8+20))|
								*(*uint32)(unsafe.Add(accP, o8+24))|*(*uint32)(unsafe.Add(accP, o8+28))) != 0 {
							break
						}
						binary.LittleEndian.PutUint64(unsafe.Slice((*byte)(unsafe.Add(outP, uintptr(x))), 8), v64)
						x += 8
					}
				}
				continue
			}
			o := unsafe.Slice((*byte)(unsafe.Add(outP, uintptr(x))), 4)
			if b0 != 0 {
				acc += *(*float32)(unsafe.Add(accP, off))
				cur = evenOdd(acc)
			}
			o[0] = cur
			if b1 != 0 {
				acc += *(*float32)(unsafe.Add(accP, off+4))
				cur = evenOdd(acc)
			}
			o[1] = cur
			if b2 != 0 {
				acc += *(*float32)(unsafe.Add(accP, off+8))
				cur = evenOdd(acc)
			}
			o[2] = cur
			if b3 != 0 {
				acc += *(*float32)(unsafe.Add(accP, off+12))
				cur = evenOdd(acc)
			}
			o[3] = cur
			x += 4
		}
		for ; x < n; x++ {
			if v := row[x]; v != 0 {
				acc += v
				cur = evenOdd(acc)
			}
			outSpan[x] = cur
		}
		if rest := out[x1+1:]; len(rest) > 0 {
			fillByte(rest, cur)
		}
		dstOff += stride
		accOff += st
	}
}

// evenOdd returns the coverage of a running sum by the even-odd rule.
func evenOdd(a float32) uint8 {
	a = math.Float32frombits(math.Float32bits(a) & 0x7fffffff)
	// Fold the winding number: 0, 2, 4… are outside, 1, 3, 5… inside,
	// and coverage in between ramps.
	a -= 2 * float32(int(a*0.5))
	if a > 1 {
		a = 2 - a
	}
	return uint8(a*255 + 0.5)
}
