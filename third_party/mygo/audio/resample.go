package audio

import (
	"math"
	"sync"
)

// Both upsampling and downsampling use a Kaiser-windowed sinc. Its cutoff
// is a fraction of the lower rate, and its reach counts frames at that
// rate. At 44.1 kHz the narrower transition above 20 kHz needs more taps.
const (
	fullBeta       = 12.0
	fullReach48    = 48
	fullCutoff48   = 22000.0 / 48000.0
	fullReach44    = 72
	fullCutoff44   = 21100.0 / 44100.0
	maxFullPhases  = 640
	fullCacheLimit = 16

	// A changing speed samples one shared kernel at the current scale.
	interBeta   = 9.6
	interReach  = 36
	interCutoff = 22000.0 / sampleRate
	interRes    = 256

	// Enough history for the widest kernel even after reading ahead.
	maxReach   = 512
	ringFrames = 2 * maxReach
)

// A fullTable holds one kernel for each phase visited at the two rates.
// Each output frame advances inStep/phases source frames. Voices share
// these tables, which never change once built.
type fullTable struct {
	srcRate, outRate int
	inStep, phases   int
	reach, taps      int
	sym              bool
	weights          []float32
}

var (
	fullCacheMu sync.Mutex
	fullCache   []*fullTable // most recently used last
)

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// getFullTable returns nil when the ratio needs too many phases. It can
// be called with mu held and never takes it.
func getFullTable(srcRate, outRate int) *fullTable {
	g := gcd(srcRate, outRate)
	inStep, phases := srcRate/g, outRate/g
	if phases > maxFullPhases {
		return nil
	}
	fullCacheMu.Lock()
	defer fullCacheMu.Unlock()
	for i, ft := range fullCache {
		if ft.srcRate == srcRate && ft.outRate == outRate {
			copy(fullCache[i:], fullCache[i+1:])
			fullCache[len(fullCache)-1] = ft
			return ft
		}
	}

	baseReach, cutoff := fullReach48, fullCutoff48
	if lim := min(srcRate, outRate); lim >= 40000 && lim <= 46000 {
		baseReach, cutoff = fullReach44, fullCutoff44
	}
	step := float64(srcRate) / float64(outRate)
	scale := max(step, 1.0)
	reach := min(int(math.Ceil(float64(baseReach)*scale)), maxReach)
	if float64(baseReach)*scale > maxReach {
		// A narrower window widens the transition. Lower the cutoff
		// to keep its upper edge at Nyquist as far as possible.
		half := (0.5 - cutoff) * float64(baseReach) * scale / maxReach
		cutoff = max(0.5-half, half)
	}
	cutoffSrc := cutoff / scale
	taps := 2 * reach
	if phases == 1 {
		// At phase zero the last tap vanishes. The rest are symmetric
		// about the source frame at reach-1.
		taps--
	}
	ft := &fullTable{
		srcRate: srcRate, outRate: outRate, inStep: inStep, phases: phases,
		reach: reach, taps: taps, sym: phases == 1,
		weights: make([]float32, phases*taps),
	}
	// Normalize each phase to unit DC gain before rounding its weights.
	row := make([]float64, taps)
	for p := range phases {
		d0 := float64(1-reach) - float64(p)/float64(phases)
		var sum float64
		for j := range row {
			d := d0 + float64(j)
			h := 0.0
			if u := math.Abs(d) / float64(reach); u < 1 {
				h = sinc(2*cutoffSrc*d) * kaiser(u, fullBeta)
			}
			row[j] = h
			sum += h
		}
		for j, h := range row {
			ft.weights[p*taps+j] = float32(h / sum)
		}
	}
	if len(fullCache) == fullCacheLimit {
		copy(fullCache, fullCache[1:])
		fullCache = fullCache[:fullCacheLimit-1]
	}
	fullCache = append(fullCache, ft)
	return ft
}

// Independent sums let several products accumulate at once. Stereo
// shares each weight between channels before loading the next.
func dotMono(w, x []float32) float32 {
	n := len(w)
	_ = x[n-1]
	var a0, a1, a2, a3 float32
	j := 0
	for ; j <= n-4; j += 4 {
		h := w[j]
		a0 += h * x[j]
		h = w[j+1]
		a1 += h * x[j+1]
		h = w[j+2]
		a2 += h * x[j+2]
		h = w[j+3]
		a3 += h * x[j+3]
	}
	for ; j < n; j++ {
		a0 += w[j] * x[j]
	}
	return (a0 + a1) + (a2 + a3)
}

func dotStereo(w, xl, xr []float32) (l, r float32) {
	n := len(w)
	_ = xl[n-1]
	_ = xr[n-1]
	var l0, r0, l1, r1 float32
	// The kernels with more than one phase always have an even length.
	for j := 0; j <= n-2; j += 2 {
		h := w[j]
		l0 += h * xl[j]
		r0 += h * xr[j]
		h = w[j+1]
		l1 += h * xl[j+1]
		r1 += h * xr[j+1]
	}
	return l0 + l1, r0 + r1
}

// At integer ratios, add the samples at equal distances from the
// center before multiplying by their common weight.
func dotMonoSym(w, x []float32) float32 {
	n := len(w)
	_ = x[n-1]
	c := n / 2
	a0 := w[c] * x[c]
	w = w[:c]
	var a1 float32
	j := 0
	for ; j <= len(w)-2; j += 2 {
		k := n - 1 - j
		h := w[j]
		a0 += h * (x[j] + x[k])
		h = w[j+1]
		a1 += h * (x[j+1] + x[k-1])
	}
	if j < len(w) {
		a0 += w[j] * (x[j] + x[n-1-j])
	}
	return a0 + a1
}

func dotStereoSym(w, xl, xr []float32) (l, r float32) {
	n := len(w)
	_ = xl[n-1]
	_ = xr[n-1]
	c := n / 2
	h := w[c]
	l0, r0 := h*xl[c], h*xr[c]
	w = w[:c]
	var l1, r1 float32
	j := 0
	for ; j <= len(w)-2; j += 2 {
		k := n - 1 - j
		h := w[j]
		l0 += h * (xl[j] + xl[k])
		r0 += h * (xr[j] + xr[k])
		h = w[j+1]
		l1 += h * (xl[j+1] + xl[k-1])
		r1 += h * (xr[j+1] + xr[k-1])
	}
	if j < len(w) {
		k := n - 1 - j
		h := w[j]
		l0 += h * (xl[j] + xl[k])
		r0 += h * (xr[j] + xr[k])
	}
	return l0 + l1, r0 + r1
}

// interTable holds the kernel from its center to its edge, each weight
// with the difference to the next, padded with zeros for a rounded reach.
var interTable = sync.OnceValue(func() [][2]float32 {
	n := interReach * interRes
	t := make([][2]float32, n+2*interRes)
	next := 0.0
	for i := n; i >= 0; i-- {
		x := float64(i) / interRes
		h := sinc(2*interCutoff*x) * kaiser(x/interReach, interBeta)
		t[i] = [2]float32{float32(h), float32(next - h)}
		next = h
	}
	return t
})

// kaiserTable is the window from its middle to its edge, for kernels the
// ring cannot hold whole.
var kaiserTable = sync.OnceValue(func() []float64 {
	t := make([]float64, 1025)
	for i := range t {
		t[i] = kaiser(float64(i)/float64(len(t)-1), interBeta)
	}
	return t
})

// sampleInter evaluates the kernel at the voice's fractional position
// without building a table for each change of speed.
func (v *voice) sampleInter(step, scale float64, reach int) (l, r float32) {
	o := int((v.idx - int64(reach) + 1) & (ringFrames - 1))
	n := 2 * reach
	xl := v.ringL[o : o+n]
	_ = xl[n-1]
	xr := xl
	if !v.mono {
		xr = v.ringR[o : o+n]
	}
	_ = xr[n-1]
	d0 := float64(1-reach) - v.phase
	var sum float64
	if interReach*scale <= maxReach {
		t := interTable()
		dx := interRes / scale
		for j := range n {
			x := math.Abs(d0+float64(j)) * dx
			i := int(x)
			e := t[i]
			h := e[0] + float32(x-float64(i))*e[1]
			sum += float64(h)
			l += h * xl[j]
			if !v.mono {
				r += h * xr[j]
			}
		}
	} else {
		// The window is capped at maxReach. Rotate the sine by one
		// source frame per tap at the adjusted cutoff.
		half := (0.5 - interCutoff) * interReach * scale / maxReach
		cutoff := max(0.5-half, half)
		k := kaiserTable()
		end := len(k) - 1
		dk := float64(end) / float64(reach)
		a := 2 * math.Pi * cutoff / step
		s, c := math.Sincos(a * d0)
		sa, ca := math.Sincos(a)
		for j := range n {
			d := d0 + float64(j)
			u := math.Abs(d) * dk
			if i := int(u); i < end {
				h := k[i] + (u-float64(i))*(k[i+1]-k[i])
				if th := a * d; math.Abs(th) > 1e-9 {
					h *= s / th
				}
				sum += h
				l += float32(h) * xl[j]
				if !v.mono {
					r += float32(h) * xr[j]
				}
			}
			s, c = s*ca+c*sa, c*ca-s*sa
		}
	}
	inv := 1 / sum
	l = float32(float64(l) * inv)
	if v.mono {
		return l, l
	}
	return l, float32(float64(r) * inv)
}

func sinc(x float64) float64 {
	if x == 0 {
		return 1
	}
	return math.Sin(math.Pi*x) / (math.Pi * x)
}

// kaiser returns the Kaiser window at u, from -1 to 1.
func kaiser(u, beta float64) float64 {
	return bessel0(beta*math.Sqrt(max(1-u*u, 0))) / bessel0(beta)
}

// bessel0 returns the modified Bessel function of the first kind, of order
// zero.
func bessel0(x float64) float64 {
	sum, term := 1.0, 1.0
	for k := 1; term > 1e-13*sum; k++ {
		h := x / 2 / float64(k)
		term *= h * h
		sum += term
	}
	return sum
}
