package raster

import "github.com/egoist/mygo/internal/scene"

// imagePixels draws an unscaled image on whole pixels without bilinear
// sampling: every sample is exactly one texel. Clips and opacity still
// apply, and translucent pixels use the same blend as sampled images.
func (r *renderer) imagePixels(op *scene.Op, img *scene.Image, opacity float32) bool {
	src, dst := op.Src, op.Rect
	if img.Surface != nil || op.Grayscale || op.Pixelated || op.Color != (scene.Color{}) ||
		op.Radii != ([4]float32{}) || src.W != dst.W || src.H != dst.H ||
		src.W <= 0 || src.H <= 0 || src.X < 0 || src.Y < 0 ||
		src.X+src.W > float32(img.W) || src.Y+src.H > float32(img.H) || len(img.Pix) < 4*img.W*img.H {
		return false
	}
	// Keep pixel centres exactly representable through the sampled path's
	// float32 subtractions and additions too. Very large coordinates keep
	// that path's rounding rather than changing it to integer arithmetic.
	whole := func(v float32) bool { return v > -(1<<22) && v < 1<<22 && v == float32(int(v)) }
	if !whole(dst.X) || !whole(dst.Y) || !whole(dst.W) || !whole(dst.H) ||
		!whole(src.X) || !whole(src.Y) || !whole(src.X+src.W) || !whole(src.Y+src.H) {
		return false
	}
	x0, y0, x1, y1 := r.pixelBounds(dst)
	if x0 >= x1 || y0 >= y1 || opacity <= 0 {
		return true
	}
	dx, dy := int(src.X)-int(dst.X), int(src.Y)-int(dst.Y)
	for y := y0; y < y1; y++ {
		from := img.Pix[4*((y+dy)*img.W+x0+dx) : 4*((y+dy)*img.W+x1+dx)]
		to := r.dst.Pix[y*r.dst.Stride+4*x0 : y*r.dst.Stride+4*x1]
		cl, ch := r.clipSolid(y)
		sl := min(max(cl, x0), x1)
		sh := min(max(ch, sl), x1)
		if sl > x0 {
			r.imagePixelsClipped(from[:4*(sl-x0)], to[:4*(sl-x0)], x0, y, opacity)
		}
		if sh > sl {
			sf := from[4*(sl-x0) : 4*(sh-x0)]
			st := to[4*(sl-x0) : 4*(sh-x0)]
			if opacity == 1 {
				for i := 0; i < len(sf); i += 4 {
					p := sf[i : i+4 : i+4]
					a := p[3]
					if a == 0 {
						continue
					}
					q := st[i : i+4 : i+4]
					if a == 255 {
						q[0], q[1], q[2], q[3] = p[2], p[1], p[0], 255
						continue
					}
					inv := 255 - uint32(a)
					q[0] = over(p[2], q[0], inv)
					q[1] = over(p[1], q[1], inv)
					q[2] = over(p[0], q[2], inv)
					q[3] = over(a, q[3], inv)
				}
			} else {
				for i := 0; i < len(sf); i += 4 {
					p := sf[i : i+4 : i+4]
					if p[3] == 0 {
						continue
					}
					blend(st[i:i+4:i+4], [4]float32{float32(p[0]) / 255, float32(p[1]) / 255, float32(p[2]) / 255, float32(p[3]) / 255}, opacity)
				}
			}
		}
		if x1 > sh {
			r.imagePixelsClipped(from[4*(sh-x0):], to[4*(sh-x0):], sh, y, opacity)
		}
	}
	return true
}

func (r *renderer) imagePixelsClipped(from, to []byte, startX, y int, opacity float32) {
	for i := 0; i < len(from); i += 4 {
		p := from[i : i+4 : i+4]
		if p[3] == 0 {
			continue
		}
		cov := opacity * r.clipCoverage(startX+i/4, y)
		if cov <= 0 {
			continue
		}
		q := to[i : i+4 : i+4]
		if p[3] == 255 && cov == 1 {
			q[0], q[1], q[2], q[3] = p[2], p[1], p[0], 255
		} else {
			blend(q, [4]float32{float32(p[0]) / 255, float32(p[1]) / 255, float32(p[2]) / 255, float32(p[3]) / 255}, cov)
		}
	}
}

// samplePixelatedRGBA receives coordinates after the pixelated filter.
// At an exact texel center that needs no clamping, the other three
// bilinear taps have zero weight.
func samplePixelatedRGBA(img *scene.Image, u, v float32, src scene.Rect) [4]float32 {
	if p := imageCenterTexel(img, u, v, src); p != nil {
		return [4]float32{unitByte(p[0]), unitByte(p[1]), unitByte(p[2]), unitByte(p[3])}
	}
	return sample(img, u, v, src)
}

func imageCenterTexel(img *scene.Image, u, v float32, src scene.Rect) []byte {
	u, v = u-0.5, v-0.5
	x, y := int(u), int(v)
	// Bounds are conservative: anything needing the sampler's
	// edge rules (including fractional source origins) stays there.
	if float32(x) != u || float32(y) != v || uint(x) >= uint(img.W) || uint(y) >= uint(img.H) ||
		uint(img.W-1) >= 1<<22 || uint(img.H-1) >= 1<<22 ||
		uint64(img.W)*uint64(img.H) > uint64(len(img.Pix)/4) ||
		!(src.X <= u && u < src.X+src.W && src.Y <= v && v < src.Y+src.H) {
		return nil
	}
	return img.Pix[4*(y*img.W+x):][:4]
}

// This gives exactly float32(v)/255 for all byte values, without a
// division or a table. The extra precision rounds only at float32.
func unitByte(v byte) float32 { return float32(float64(v) * (1.0 / 255)) }
