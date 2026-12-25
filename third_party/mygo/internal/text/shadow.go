package text

import (
	"math"
	"sync"
)

// blurPool reuses temporary float32 work buffers across blurBitmap calls.
// Buffers larger than blurPoolMax floats are dropped rather than retained.
var blurPool sync.Pool

const blurPoolMax = 1 << 18 // 1 MiB of float32

func getBlurScratch(n int) (*[]float32, []float32) {
	p, _ := blurPool.Get().(*[]float32)
	if p == nil || cap(*p) < n {
		s := make([]float32, n)
		return &s, s
	}
	s := (*p)[:n]
	return p, s
}

func putBlurScratch(p *[]float32) {
	if cap(*p) <= blurPoolMax {
		blurPool.Put(p)
	}
}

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
	if pad == 0 {
		pix := make([]byte, w*h)
		switch {
		case b.color:
			for i := range pix {
				pix[i] = b.pix[4*i+3]
			}
		case b.subpixel:
			for i := range pix {
				p := b.pix[4*i:]
				pix[i] = max(p[0], p[1], p[2])
			}
		default:
			copy(pix, b.pix)
		}
		return bitmap{left: b.left, top: b.top, w: w, h: h, pix: pix}
	}
	if b.w == 0 || b.h == 0 {
		return bitmap{left: b.left - pad, top: b.top - pad, w: w, h: h, pix: make([]byte, w*h)}
	}
	if sigma >= boxBlurFrom {
		var radii [3]int
		maxR := boxRadii(sigma, &radii)
		scratchNeed := w + max(maxR*w, h)
		poolPtr, buf := getBlurScratch(w*h + scratchNeed)
		defer putBlurScratch(poolPtr)
		cov := buf[:w*h]
		clear(cov)
		fillCov(cov, b, w, pad)
		if maxR > 0 {
			boxBlurBands(cov, w, h, pad, pad+b.w, pad, pad+b.h, radii, buf[w*h:])
		}
		return covToBitmap(cov, b.left-pad, b.top-pad, w, h)
	}
	// Exact Gaussian kernel (sigma < boxBlurFrom, so pad <= 10 and 2*pad+1 <= 21).
	var kBuf [32]float32
	var kernel []float32
	if 2*pad+1 <= len(kBuf) {
		kernel = kBuf[:2*pad+1]
	} else {
		kernel = make([]float32, 2*pad+1)
	}
	var sum float32
	inv2s2 := 1 / (2 * float64(sigma) * float64(sigma))
	for i := range kernel {
		d := float64(i - pad)
		kernel[i] = float32(math.Exp(-d * d * inv2s2))
		sum += kernel[i]
	}
	for i := range kernel {
		kernel[i] /= sum
	}
	poolPtr, buf := getBlurScratch(w*h + b.h*w)
	defer putBlurScratch(poolPtr)
	cov := buf[:w*h]
	tmp := buf[w*h:]
	// Only active rows [pad, pad+b.h) are read by the horizontal pass.
	for y := range b.h {
		row := cov[(y+pad)*w : (y+pad)*w+w]
		clear(row[:pad])
		clear(row[pad+b.w:])
	}
	fillCov(cov, b, w, pad)
	for y := range b.h {
		src := cov[(y+pad)*w : (y+pad)*w+w]
		dst := tmp[y*w : y*w+w]
		_ = src[w-1]
		_ = dst[w-1]
		// Left edge: x in [0, pad)
		for x := range pad {
			k0 := 2*pad - x
			k1 := min(len(kernel), 2*pad+b.w-x)
			var v float32
			base := x - pad
			for k := k0; k < k1; k++ {
				v += src[base+k] * kernel[k]
			}
			dst[x] = v
		}
		// Middle: x in [pad, w-pad), full symmetric kernel in bounds
		kLen := len(kernel)
		midEnd := w - pad
		for x := pad; x < midEnd; x++ {
			s := src[x-pad : x-pad+kLen]
			_ = s[kLen-1]
			var v float32
			k := 0
			// One addition at a time, in the kernel's order, so that the
			// sum rounds as the plain loop does.
			for ; k+3 < kLen; k += 4 {
				v += s[k] * kernel[k]
				v += s[k+1] * kernel[k+1]
				v += s[k+2] * kernel[k+2]
				v += s[k+3] * kernel[k+3]
			}
			for ; k < kLen; k++ {
				v += s[k] * kernel[k]
			}
			dst[x] = v
		}
		// Right edge: x in [w-pad, w)
		for x := midEnd; x < w; x++ {
			k0 := max(0, 2*pad-x)
			k1 := 2*pad + b.w - x
			var v float32
			base := x - pad
			for k := k0; k < k1; k++ {
				v += src[base+k] * kernel[k]
			}
			dst[x] = v
		}
	}
	for y := range h {
		dst := cov[y*w : y*w+w]
		k0 := max(0, 2*pad-y)
		k1 := min(len(kernel), 2*pad+b.h-y)
		if k0 >= k1 {
			clear(dst)
			continue
		}
		kv := kernel[k0]
		src := tmp[(y+k0-2*pad)*w : (y+k0-2*pad)*w+w]
		_ = dst[w-1]
		_ = src[w-1]
		x := 0
		for ; x+3 < w; x += 4 {
			dst[x] = src[x] * kv
			dst[x+1] = src[x+1] * kv
			dst[x+2] = src[x+2] * kv
			dst[x+3] = src[x+3] * kv
		}
		for ; x < w; x++ {
			dst[x] = src[x] * kv
		}
		for k := k0 + 1; k < k1; k++ {
			kv = kernel[k]
			src = tmp[(y+k-2*pad)*w : (y+k-2*pad)*w+w]
			_ = src[w-1]
			x = 0
			for ; x+3 < w; x += 4 {
				dst[x] += src[x] * kv
				dst[x+1] += src[x+1] * kv
				dst[x+2] += src[x+2] * kv
				dst[x+3] += src[x+3] * kv
			}
			for ; x < w; x++ {
				dst[x] += src[x] * kv
			}
		}
	}
	return covToBitmap(cov, b.left-pad, b.top-pad, w, h)
}

func fillCov(cov []float32, b bitmap, w, pad int) {
	for y := range b.h {
		dst := cov[(y+pad)*w+pad : (y+pad)*w+pad+b.w]
		switch {
		case b.color:
			src := b.pix[4*y*b.w:]
			for x := range b.w {
				dst[x] = float32(src[4*x+3]) / 255
			}
		case b.subpixel:
			src := b.pix[4*y*b.w:]
			for x := range b.w {
				p := src[4*x:]
				dst[x] = float32(max(p[0], p[1], p[2])) / 255
			}
		default:
			src := b.pix[y*b.w : y*b.w+b.w]
			for x, c := range src {
				dst[x] = float32(c) / 255
			}
		}
	}
}

func covToBitmap(cov []float32, left, top, w, h int) bitmap {
	pix := make([]byte, w*h)
	if len(cov) > 0 {
		_ = pix[len(cov)-1]
		for i, c := range cov {
			pix[i] = uint8(min(max(c, 0), 1)*255 + 0.5)
		}
	}
	return bitmap{left: left, top: top, w: w, h: h, pix: pix}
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

func boxRadii(sigma float32, radii *[3]int) int {
	ideal := math.Sqrt(12*float64(sigma)*float64(sigma)/3 + 1)
	wl := int(math.Floor(ideal))
	if wl%2 == 0 {
		wl--
	}
	wu := wl + 2
	m := int(math.Round((12*float64(sigma)*float64(sigma) - float64(3*wl*wl) - float64(4*3*wl) - 9) / float64(-4*wl-4)))
	maxR := 0
	for i := range radii {
		if i < m {
			radii[i] = (wl - 1) / 2
		} else {
			radii[i] = (wu - 1) / 2
		}
		if radii[i] > maxR {
			maxR = radii[i]
		}
	}
	return maxR
}

// boxBlur blurs cov, w by h, in place by three box blurs in rows, then
// three in columns, of the odd widths whose variances sum to sigma's square.
// Browsers approximate a shadow's Gaussian by three boxes too (W3C's filter
// effects, Skia from a sigma of 2, WebKit's ShadowBlur, Firefox's
// AlphaBoxBlur); odd widths keep the blur centered. What falls outside cov
// is zero: blurBitmap pads it by more than the boxes reach.
func boxBlur(cov []float32, w, h int, sigma float32) {
	if w <= 0 || h <= 0 {
		return
	}
	var radii [3]int
	maxR := boxRadii(sigma, &radii)
	if maxR <= 0 {
		return
	}
	need := w + max(maxR*w, h)
	poolPtr, scratch := getBlurScratch(need)
	defer putBlurScratch(poolPtr)
	boxBlurBands(cov, w, h, 0, w, 0, h, radii, scratch)
}

// boxBlurBands blurs cov, w by h, in place, where pixels outside
// [x0, x1) × [y0, y1) are known to be zero. Each pass expands the active
// band by its radius r, skipping untouched zero borders.
func boxBlurBands(cov []float32, w, h, x0, x1, y0, y1 int, radii [3]int, scratch []float32) {
	rowBuf := scratch[:w]
	ring := scratch[w:]

	// Horizontal passes: process each active row through all three radii
	// while it stays hot in L1 cache, expanding the active x-band per pass.
	for y := y0; y < y1; y++ {
		fullRow := cov[y*w : y*w+w]
		cx0, cx1 := x0, x1
		for _, r := range radii {
			if r <= 0 {
				continue
			}
			cx0 = max(0, cx0-r)
			cx1 = min(w, cx1+r)
			n := cx1 - cx0
			if n <= 0 {
				continue
			}
			row := fullRow[cx0:cx1]
			tmp := rowBuf[:n]
			copy(tmp, row)
			inv := 1 / float32(2*r+1)
			if 2*r+1 <= n {
				var acc float32
				for j := 0; j <= r; j++ {
					acc += tmp[j]
				}
				_ = row[n-1]
				_ = tmp[n-1]
				add := tmp[r+1:]
				for i := range r {
					row[i] = acc * inv
					acc += add[i]
				}
				midEnd := n - r - 1
				sub := tmp[:midEnd-r]
				_ = add[midEnd-1]
				for i := r; i < midEnd; i++ {
					row[i] = acc * inv
					acc += add[i]
					acc -= sub[i-r]
				}
				for i := midEnd; i < n; i++ {
					row[i] = acc * inv
					acc -= tmp[i-r]
				}
			} else {
				var acc float32
				for j := 0; j <= r && j < n; j++ {
					acc += tmp[j]
				}
				for i := range n {
					row[i] = acc * inv
					if j := i + r + 1; j < n {
						acc += tmp[j]
					}
					if j := i - r; j >= 0 {
						acc -= tmp[j]
					}
				}
			}
		}
	}

	// Vertical passes: row-major streaming with an r-row ring buffer,
	// expanding the active y-band by r on each pass.
	acc := rowBuf
	cy0, cy1 := y0, y1
	for _, r := range radii {
		if r <= 0 {
			continue
		}
		cy0 = max(0, cy0-r)
		cy1 = min(h, cy1+r)
		subH := cy1 - cy0
		if subH <= 0 {
			continue
		}
		subCov := cov[cy0*w : cy1*w]
		inv := 1 / float32(2*r+1)
		if 2*r+1 > subH {
			colTmp := ring[:subH]
			for x := range w {
				for y := range subH {
					colTmp[y] = subCov[y*w+x]
				}
				var a float32
				for j := 0; j <= r && j < subH; j++ {
					a += colTmp[j]
				}
				for y := range subH {
					subCov[y*w+x] = a * inv
					if j := y + r + 1; j < subH {
						a += colTmp[j]
					}
					if j := y - r; j >= 0 {
						a -= colTmp[j]
					}
				}
			}
			continue
		}
		clear(acc)
		_ = acc[w-1]
		for j := 0; j <= r; j++ {
			src := subCov[j*w : j*w+w]
			_ = src[w-1]
			for x := range w {
				acc[x] += src[x]
			}
		}
		for y := range r {
			row := subCov[y*w : y*w+w]
			save := ring[y*w : y*w+w]
			add := subCov[(y+r+1)*w : (y+r+1)*w+w]
			_ = row[w-1]
			_ = save[w-1]
			_ = add[w-1]
			for x := range w {
				save[x] = row[x]
				row[x] = acc[x] * inv
				acc[x] += add[x]
			}
		}
		slot := 0
		midEnd := subH - r - 1
		for y := r; y < midEnd; y++ {
			row := subCov[y*w : y*w+w]
			save := ring[slot*w : slot*w+w]
			add := subCov[(y+r+1)*w : (y+r+1)*w+w]
			_ = row[w-1]
			_ = save[w-1]
			_ = add[w-1]
			for x := range w {
				old := save[x]
				save[x] = row[x]
				row[x] = acc[x] * inv
				acc[x] += add[x]
				acc[x] -= old
			}
			if slot++; slot == r {
				slot = 0
			}
		}
		for y := midEnd; y < subH; y++ {
			row := subCov[y*w : y*w+w]
			save := ring[slot*w : slot*w+w]
			_ = row[w-1]
			_ = save[w-1]
			for x := range w {
				old := save[x]
				save[x] = row[x]
				row[x] = acc[x] * inv
				acc[x] -= old
			}
			if slot++; slot == r {
				slot = 0
			}
		}
	}
}
