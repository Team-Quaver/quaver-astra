package text

import (
	"fmt"
	"math"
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
