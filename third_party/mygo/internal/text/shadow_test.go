package text

import (
	"fmt"
	"math"
	"slices"
	"sync"
	"testing"
)

// TestBlurBitmap blurs a square of coverage: it keeps its sum, spreads
// three standard deviations past it, symmetric, and shades a sharp
// shadow of a color glyph by its alpha.
func TestBlurBitmap(t *testing.T) {
	b := bitmap{left: 2, top: -8, w: 4, h: 4, pix: make([]byte, 16)}
	for i := range b.pix {
		b.pix[i] = 255
	}
	sharp := blurBitmap(b, 0)
	if sharp.w != 4 || sharp.h != 4 || sharp.left != 2 || sharp.top != -8 || sharp.pix[5] != 255 {
		t.Fatalf("unblurred: %dx%d at (%d, %d)", sharp.w, sharp.h, sharp.left, sharp.top)
	}
	soft := blurBitmap(b, 2)
	pad := (soft.w - 4) / 2
	if pad != 7 || soft.h != soft.w || soft.left != 2-pad || soft.top != -8-pad {
		t.Fatalf("blurred: %dx%d at (%d, %d)", soft.w, soft.h, soft.left, soft.top)
	}
	sum := 0
	for _, v := range soft.pix {
		sum += int(v)
	}
	if want := 16 * 255; sum < want*98/100 || sum > want*102/100 {
		t.Errorf("the blur sums %d, the square %d", sum, want)
	}
	center := soft.pix[(soft.h/2)*soft.w+soft.w/2]
	edge := soft.pix[(soft.h/2)*soft.w]
	if center <= edge || center == 255 || soft.pix[(soft.h/2)*soft.w+1] != soft.pix[(soft.h/2)*soft.w+soft.w-2] {
		t.Errorf("the blur shades the center %d, the edge %d, unevenly", center, edge)
	}
	emoji := bitmap{w: 1, h: 1, color: true, pix: []byte{200, 10, 10, 128}}
	if s := blurBitmap(emoji, 0); s.color || s.pix[0] != 128 {
		t.Errorf("a color glyph's shadow is %v", s.pix)
	}
}

// stripes is a glyph-sized bitmap of coverage with sharp edges: rows of
// 255, every seventh 0.
func stripes() bitmap {
	b := bitmap{w: 24, h: 30, pix: make([]byte, 24*30)}
	for i := range b.pix {
		if (i/24)%7 != 0 {
			b.pix[i] = 255
		}
	}
	return b
}

// TestBoxBlurNearGaussian: the three box blurs of a large sigma keep the
// bitmap's sum and stay within 6 levels of coverage in 255 of its
// Gaussian, computed exactly, and blurBitmap blurs by them from
// boxBlurFrom.
func TestBoxBlurNearGaussian(t *testing.T) {
	b := stripes()
	want := 0
	for _, v := range b.pix {
		want += int(v)
	}
	for _, sigma := range []float32{boxBlurFrom, 7.5, 21} {
		pad := int(math.Ceil(float64(3*sigma))) + 1
		w, h := b.w+2*pad, b.h+2*pad
		cov := make([]float32, w*h)
		for y := range b.h {
			for x := range b.w {
				cov[(y+pad)*w+x+pad] = float32(b.pix[y*b.w+x]) / 255
			}
		}
		kernel := make([]float64, 2*pad+1)
		var sum float64
		for i := range kernel {
			d := float64(i - pad)
			kernel[i] = math.Exp(-d * d / (2 * float64(sigma) * float64(sigma)))
			sum += kernel[i]
		}
		gauss := func(src []float32, n, step, lines, across int) []float32 {
			out := make([]float32, len(src))
			for l := range lines {
				for i := range n {
					var v float64
					for k, kv := range kernel {
						if j := i + k - pad; j >= 0 && j < n {
							v += float64(src[l*across+j*step]) * kv / sum
						}
					}
					out[l*across+i*step] = float32(v)
				}
			}
			return out
		}
		g := gauss(gauss(cov, w, 1, h, w), h, w, w, 1)
		boxBlur(cov, w, h, sigma)
		blurred := blurBitmap(b, sigma)
		var worst float64
		total := 0
		for i, v := range blurred.pix {
			total += int(v)
			worst = math.Max(worst, math.Abs(float64(cov[i]-g[i]))*255)
			if box := uint8(min(max(cov[i], 0), 1)*255 + 0.5); v != box {
				t.Fatalf("sigma %v: blurBitmap's pixel %d is %d, the boxes' %d", sigma, i, v, box)
			}
		}
		if total < want*98/100 || total > want*102/100 {
			t.Errorf("sigma %v: the boxes sum %d, the bitmap %d", sigma, total, want)
		}
		if worst > 6 {
			t.Errorf("sigma %v: the boxes are %v levels off the Gaussian", sigma, worst)
		}
	}
}

// BenchmarkBlurBitmap blurs a glyph of 64 pixels by the sigmas of a small
// shadow and of a large glow.
func BenchmarkBlurBitmap(b *testing.B) {
	g := bitmap{w: 64, h: 64, pix: make([]byte, 64*64)}
	for i := range g.pix {
		g.pix[i] = byte(i)
	}
	for _, sigma := range []float32{2, 8, 24} {
		b.Run(fmt.Sprint("sigma=", sigma), func(b *testing.B) {
			for b.Loop() {
				blurBitmap(g, sigma)
			}
		})
	}
}

// blurBitmapRef is the straightforward blur blurBitmap was before it
// skipped the padding. blurBitmap may differ from it by one level in a few
// pixels: its box blurs leave the padding at zero, where this one leaves
// what rounding didn't cancel (around 1e-7) for later passes to sum, and
// the compiler may fuse the kernel's multiplications and additions
// (GOAMD64=v3) differently in the two.
func blurBitmapRef(b bitmap, sigma float32) bitmap {
	pad := 0
	if sigma > 0 {
		pad = int(math.Ceil(float64(3*sigma))) + 1
	}
	w, h := b.w+2*pad, b.h+2*pad
	cov := make([]float32, w*h)
	for y := range b.h {
		for x := range b.w {
			i := y*b.w + x
			var c byte
			switch {
			case b.color:
				c = b.pix[4*i+3]
			case b.subpixel:
				p := b.pix[4*i:]
				c = max(p[0], p[1], p[2])
			default:
				c = b.pix[i]
			}
			cov[(y+pad)*w+x+pad] = float32(c) / 255
		}
	}
	if pad > 0 && sigma >= boxBlurFrom {
		boxBlurRef(cov, w, h, sigma)
	} else if pad > 0 {
		kernel := make([]float32, 2*pad+1)
		var sum float32
		for i := range kernel {
			d := float64(i - pad)
			kernel[i] = float32(math.Exp(-d * d / (2 * float64(sigma) * float64(sigma))))
			sum += kernel[i]
		}
		for i := range kernel {
			kernel[i] /= sum
		}
		tmp := make([]float32, w*h)
		blur := func(dst, src []float32, n, step, lines, across int) {
			for l := range lines {
				for i := range n {
					var v float32
					for k, kv := range kernel {
						if j := i + k - pad; j >= 0 && j < n {
							v += src[l*across+j*step] * kv
						}
					}
					dst[l*across+i*step] = v
				}
			}
		}
		blur(tmp, cov, w, 1, h, w)
		blur(cov, tmp, h, w, w, 1)
	}
	pix := make([]byte, w*h)
	for i, c := range cov {
		pix[i] = uint8(min(max(c, 0), 1)*255 + 0.5)
	}
	return bitmap{left: b.left - pad, top: b.top - pad, w: w, h: h, pix: pix}
}

func boxBlurRef(cov []float32, w, h int, sigma float32) {
	var radii [3]int
	boxRadii(sigma, &radii)
	tmp := make([]float32, max(w, h))
	line := func(n, start, step int) {
		for _, r := range radii {
			if r <= 0 {
				continue
			}
			inv := 1 / float32(2*r+1)
			for i := range n {
				tmp[i] = cov[start+i*step]
			}
			var acc float32
			for j := 0; j <= r && j < n; j++ {
				acc += tmp[j]
			}
			for i := range n {
				cov[start+i*step] = acc * inv
				if j := i + r + 1; j < n {
					acc += tmp[j]
				}
				if j := i - r; j >= 0 {
					acc -= tmp[j]
				}
			}
		}
	}
	for y := range h {
		line(w, y*w, 1)
	}
	for x := range w {
		line(h, x, w)
	}
}

func TestBlurBitmapMatchesReference(t *testing.T) {
	makeBitmap := func(w, h int, color, subpixel bool) bitmap {
		stride := 1
		if color || subpixel {
			stride = 4
		}
		pix := make([]byte, w*h*stride)
		for i := range pix {
			pix[i] = byte((i*37 + 13) & 0xff)
		}
		return bitmap{left: 3, top: -5, w: w, h: h, color: color, subpixel: subpixel, pix: pix}
	}
	dims := [][2]int{{0, 0}, {1, 1}, {1, 5}, {5, 1}, {2, 2}, {4, 4}, {17, 13}, {32, 24}}
	sigmas := []float32{0, 0.5, 1, 2, 2.9, 3, 4.5, 8, 16}
	for _, dim := range dims {
		for _, mode := range []struct {
			name            string
			color, subpixel bool
		}{
			{"gray", false, false},
			{"color", true, false},
			{"subpixel", false, true},
		} {
			b := makeBitmap(dim[0], dim[1], mode.color, mode.subpixel)
			for _, sigma := range sigmas {
				got := blurBitmap(b, sigma)
				want := blurBitmapRef(b, sigma)
				if got.left != want.left || got.top != want.top || got.w != want.w || got.h != want.h || got.color != want.color || got.subpixel != want.subpixel {
					t.Fatalf("%s %dx%d sigma=%v: header got %+v, want %+v", mode.name, dim[0], dim[1], sigma, got, want)
				}
				for i := range got.pix {
					d := int(got.pix[i]) - int(want.pix[i])
					if d > 1 || d < -1 {
						t.Fatalf("%s %dx%d sigma=%v: pixel %d got %d, want %d", mode.name, dim[0], dim[1], sigma, i, got.pix[i], want.pix[i])
					}
				}
			}
		}
	}

	// Direct boxBlur calls on small non-padded dimensions (including 2*r+1 >= dim).
	for _, dim := range [][2]int{{1, 1}, {1, 5}, {5, 1}, {2, 2}, {3, 3}, {5, 5}, {7, 7}, {11, 9}} {
		for _, sigma := range []float32{1, 3, 5} {
			w, h := dim[0], dim[1]
			got := make([]float32, w*h)
			want := make([]float32, w*h)
			for i := range got {
				v := float32((i*29+7)%256) / 255
				got[i], want[i] = v, v
			}
			boxBlur(got, w, h, sigma)
			boxBlurRef(want, w, h, sigma)
			for i := range got {
				if got[i] != want[i] {
					t.Fatalf("boxBlur %dx%d sigma=%v: idx %d got %g, want %g", w, h, sigma, i, got[i], want[i])
				}
			}
		}
	}

	// Concurrent blurBitmap calls exercising blurPool across goroutines
	// give what one call alone does.
	src := makeBitmap(24, 30, false, false)
	want2 := blurBitmap(src, 2)
	want8 := blurBitmap(src, 8)
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for k := range 16 {
				if (id+k)%2 == 0 {
					if got := blurBitmap(src, 2); !slices.Equal(got.pix, want2.pix) {
						t.Errorf("concurrent sigma=2 mismatch")
					}
				} else {
					if got := blurBitmap(src, 8); !slices.Equal(got.pix, want8.pix) {
						t.Errorf("concurrent sigma=8 mismatch")
					}
				}
			}
		}(g)
	}
	wg.Wait()
}
