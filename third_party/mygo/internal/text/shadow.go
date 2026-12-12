package text

import "math"

// blurBitmap returns the coverage of b blurred by a Gaussian of standard
// deviation sigma pixels, as a mask reaching three of them past b on each
// side: a glyph's shadow. From boxBlurFrom the Gaussian is three box
// blurs, as browsers blur shadows. Color glyphs blur their alpha, subpixel
// ones their most covered channel; a sigma of 0 leaves the coverage sharp.
func blurBitmap(b bitmap, sigma float32) bitmap {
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
		boxBlur(cov, w, h, sigma)
	} else if pad > 0 {
		// The kernel, normalized, and the blur in rows, then in columns.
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
		blur(tmp, cov, w, 1, h, w) // rows
		blur(cov, tmp, h, w, w, 1) // columns
	}
	pix := make([]byte, w*h)
	for i, c := range cov {
		pix[i] = uint8(min(max(c, 0), 1)*255 + 0.5)
	}
	return bitmap{left: b.left - pad, top: b.top - pad, w: w, h: h, pix: pix}
}

// boxBlurFrom is the sigma, in pixels, from which a shadow blurs by three
// box blurs rather than by its Gaussian kernel: the kernel takes 6 sigma
// multiplications a pixel and a pass, which for the large glows of big type
// on a dense screen (a sigma of 20 pixels and more) took 10 ms a glyph on a
// phone, and a frame that showed new glyphs 40 to 70. Three boxes cost the
// same for any sigma and differ from the Gaussian by at most 7 levels of
// coverage in 255, a bold glyph's at sigma 3, and fewer above it
// (TestBoxBlurNearGaussian); below it the kernel is cheap and stays exact.
const boxBlurFrom = 3

// boxBlur blurs cov, w by h, in place by three box blurs in rows, then
// three in columns, of the odd widths whose variances sum to sigma's square.
// Browsers approximate a shadow's Gaussian by three boxes too (W3C's filter
// effects, Skia from a sigma of 2, WebKit's ShadowBlur, Firefox's
// AlphaBoxBlur); odd widths keep the blur centered. What falls outside cov
// is zero: blurBitmap pads it by more than the boxes reach.
func boxBlur(cov []float32, w, h int, sigma float32) {
	var radii [3]int
	ideal := math.Sqrt(12*float64(sigma)*float64(sigma)/3 + 1)
	wl := int(math.Floor(ideal))
	if wl%2 == 0 {
		wl--
	}
	wu := wl + 2
	m := int(math.Round((12*float64(sigma)*float64(sigma) - float64(3*wl*wl) - float64(4*3*wl) - 9) / float64(-4*wl-4)))
	for i := range radii {
		if i < m {
			radii[i] = (wl - 1) / 2
		} else {
			radii[i] = (wu - 1) / 2
		}
	}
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
