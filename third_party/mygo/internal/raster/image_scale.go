package raster

import (
	"math"

	"github.com/egoist/mygo/internal/scene"
)

// imageColumn describes the two RGBA texels in a row and the horizontal
// sample and edge weights shared by all rows of a scaled image.
type imageColumn struct {
	left, right      int32
	weight, coverage float32
}

// imageScaleScratch belongs to a raster band and is allocated only on
// a fast-path hit. Row keys are scoped to one draw, not to this storage.
type imageScaleScratch struct {
	columns []imageColumn
	rows    [2][][4]float32
}

// imageAxis clamps texel indices, not fractional sample coordinates.
func imageAxis(p float32, lo, hi int) (int, int, float32) {
	p -= 0.5
	i := int(math.Floor(float64(p)))
	return max(lo, min(i, hi)), max(lo, min(i+1, hi)), p - float32(i)
}

// imageEdge is one axis of areaCoverage.
func imageEdge(start, end, center float32) float32 {
	return clamp01(min(end, center+0.5) - max(start, center-0.5))
}

// scaledImage hoists sampling coordinates and coverage for square-corner images.
func (r *renderer) scaledImage(op *scene.Op, img *scene.Image, opacity, sx, sy float32, x0, y0, x1, y1 int) bool {
	n := x1 - x0
	if n < 32 || n > 8192 || y1-y0 < 8 || op.Pixelated || op.Grayscale || op.Color != (scene.Color{}) ||
		!(opacity > 0 && opacity <= 1) {
		return false
	}
	if s := img.Surface; s != nil && s.Format == scene.SurfaceNV12 && s.Planes[1].Pix != nil {
		return false
	}
	// Bound buffer arithmetic and coordinates; leave exceptional values
	// to the reference path instead of changing their fallback behavior.
	if img.W <= 0 || img.H <= 0 || img.W > 1<<22 || img.H > len(img.Pix)/4/img.W {
		return false
	}
	src, dst := unflipped(op.Src), op.Rect
	sane := func(v float32) bool { return v > -(1<<22) && v < 1<<22 }
	if !sane(src.X) || !sane(src.Y) || !sane(src.X+src.W) || !sane(src.Y+src.H) ||
		!sane(dst.X) || !sane(dst.Y) || !sane(dst.X+dst.W) || !sane(dst.Y+dst.H) ||
		!sane(sx) || !sane(sy) {
		return false
	}
	minX, minY := min(max(int(src.X), 0), img.W-1), min(max(int(src.Y), 0), img.H-1)
	maxX := min(max(int(math.Ceil(float64(src.X+src.W)))-1, 0), img.W-1)
	maxY := min(max(int(math.Ceil(float64(src.Y+src.H)))-1, 0), img.H-1)
	if minX > maxX || minY > maxY {
		return false
	}

	if r.imageScale == nil {
		r.imageScale = &imageScaleScratch{}
	}
	scratch := r.imageScale
	if cap(scratch.columns) < n {
		scratch.columns = make([]imageColumn, n)
	}
	cols := scratch.columns[:n]
	for i := range cols {
		px := float32(x0+i) + 0.5
		left, right, w := imageAxis(op.Src.X+(px-dst.X)*sx, minX, maxX)
		cols[i] = imageColumn{int32(4 * left), int32(4 * right), w, imageEdge(dst.X, dst.X+dst.W, px)}
	}
	// When a source row spans at least two device rows, the horizontal
	// pass is reusable. Bound the extra scratch and keep short damage
	// and downscaling on the single-pass path.
	if sy >= -0.5 && sy <= 0.5 && n <= 4096 && y1-y0 >= 24 {
		r.scaledImageReuseRows(op, img, opacity, sy, cols, minY, maxY, x0, y0, y1)
		return true
	}
	stride := 4 * img.W
	for y := y0; y < y1; y++ {
		py := float32(y) + 0.5
		up, down, wy := imageAxis(op.Src.Y+(py-dst.Y)*sy, minY, maxY)
		top, bottom := img.Pix[up*stride:][:stride], img.Pix[down*stride:][:stride]
		row := r.dst.Pix[y*r.dst.Stride+4*x0:][:4*n]
		cy := imageEdge(dst.Y, dst.Y+dst.H, py)
		cl, ch := r.clipSolid(y)
		for i, col := range cols {
			cov := opacity * (col.coverage * cy)
			if x := x0 + i; x < cl || x >= ch {
				cov *= r.clipCoverage(x, y)
			}
			if cov <= 0 {
				continue
			}
			a, b := (*[4]byte)(top[col.left:]), (*[4]byte)(top[col.right:])
			c, d := (*[4]byte)(bottom[col.left:]), (*[4]byte)(bottom[col.right:])
			wx, ix, iy := col.weight, 1-col.weight, 1-wy
			color := [4]float32{
				scaleChannel(a[0], b[0], c[0], d[0], wx, ix, wy, iy),
				scaleChannel(a[1], b[1], c[1], d[1], wx, ix, wy, iy),
				scaleChannel(a[2], b[2], c[2], d[2], wx, ix, wy, iy),
				scaleChannel(a[3], b[3], c[3], d[3], wx, ix, wy, iy),
			}
			p := row[4*i:][:4]
			// Rounded 8-bit alpha is not enough to skip compositing.
			if color[3]*cov == 1 {
				p[0], p[1], p[2], p[3] = to8(color[2]*cov), to8(color[1]*cov), to8(color[0]*cov), 255
			} else {
				blend(p, color, cov)
			}
		}
	}
	return true
}

func scaleChannel(a, b, c, d byte, wx, ix, wy, iy float32) float32 {
	top := float32(float32(a)*ix) + float32(b)*wx
	bottom := float32(float32(c)*ix) + float32(d)*wx
	return (float32(top*iy) + bottom*wy) / 255
}

// interpolateHorizontal retains the original float32 order of the horizontal pass.
func interpolateHorizontal(out [][4]float32, texels []byte, cols []imageColumn) {
	for i, c := range cols {
		a, b := (*[4]byte)(texels[c.left:]), (*[4]byte)(texels[c.right:])
		w, inv := c.weight, 1-c.weight
		out[i] = [4]float32{
			float32(float32(a[0])*inv) + float32(b[0])*w,
			float32(float32(a[1])*inv) + float32(b[1])*w,
			float32(float32(a[2])*inv) + float32(b[2])*w,
			float32(float32(a[3])*inv) + float32(b[3])*w,
		}
	}
}

// scaledImageReuseRows caches only the current sample's two horizontal rows.
func (r *renderer) scaledImageReuseRows(op *scene.Op, img *scene.Image, opacity, scaleY float32, cols []imageColumn, minY, maxY, x0, y0, y1 int) {
	n := len(cols)
	scratch := r.imageScale
	for i := range scratch.rows {
		if cap(scratch.rows[i]) < n {
			scratch.rows[i] = make([][4]float32, n)
		}
	}
	pix := img.Pix
	stride := 4 * img.W
	rows := scratch.rows
	keys := [2]int{-1, -1}
	for y := y0; y < y1; y++ {
		py := float32(y) + 0.5
		a, b, wy := imageAxis(op.Src.Y+(py-op.Rect.Y)*scaleY, minY, maxY)
		i, j := 0, 1
		// Keep the slot we already have if the next row uses it.
		if keys[1] == a || keys[0] == b && keys[0] != a {
			i, j = 1, 0
		}
		if keys[i] != a {
			interpolateHorizontal(rows[i][:n], pix[a*stride:][:stride], cols)
			keys[i] = a
		}
		if b == a {
			j = i
		} else if keys[j] != b {
			interpolateHorizontal(rows[j][:n], pix[b*stride:][:stride], cols)
			keys[j] = b
		}
		top, bot := rows[i][:n], rows[j][:n]
		cy := imageEdge(op.Rect.Y, op.Rect.Y+op.Rect.H, py)
		cl, ch := r.clipSolid(y)
		row := r.dst.Pix[y*r.dst.Stride+4*x0:][:4*n]
		iy := 1 - wy
		for x, c := range cols {
			cov := opacity * (c.coverage * cy)
			if p := x + x0; p < cl || p >= ch {
				cov *= r.clipCoverage(p, y)
			}
			if cov <= 0 {
				continue
			}
			t, u := &top[x], &bot[x]
			k := [4]float32{
				(float32(t[0]*iy) + u[0]*wy) / 255,
				(float32(t[1]*iy) + u[1]*wy) / 255,
				(float32(t[2]*iy) + u[2]*wy) / 255,
				(float32(t[3]*iy) + u[3]*wy) / 255,
			}
			p := row[4*x:][:4]
			if k[3]*cov == 1 {
				p[0], p[1], p[2], p[3] = to8(k[2]*cov), to8(k[1]*cov), to8(k[0]*cov), 255
			} else {
				blend(p, k, cov)
			}
		}
	}
}
