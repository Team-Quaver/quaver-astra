package audiocapture

import (
	"encoding/binary"
	"math"
	"sync"

	"github.com/egoist/mygo/audio"
)

const minDB = -100.0

// ComputeLevel computes peak, RMS, dBFS, and clipping info for interleaved
// float32 samples in O(N) with zero allocations.
func ComputeLevel(samples []float32) Level {
	if len(samples) == 0 {
		return Level{PeakDB: minDB, RMSDB: minDB}
	}
	var peak float32
	var sumSq float64
	for _, s := range samples {
		if s != s { // NaN
			continue
		}
		a := s
		if a < 0 {
			a = -a
		}
		if a > peak {
			peak = a
		}
		sumSq += float64(s) * float64(s)
	}
	rms := float32(math.Sqrt(sumSq / float64(len(samples))))
	return Level{
		Peak:    peak,
		RMS:     rms,
		PeakDB:  linearToDB(peak),
		RMSDB:   linearToDB(rms),
		Clipped: peak >= 0.999,
	}
}

func linearToDB(v float32) float32 {
	if v <= 1e-5 {
		return minDB
	}
	db := float32(20 * math.Log10(float64(v)))
	if db < minDB {
		return minDB
	}
	return db
}

// Float32ToPCM16 converts float32 samples in [-1, 1] into little-endian signed
// 16-bit PCM bytes in dst, returning the number of bytes written (2 * samples
// converted). Out-of-range values are clamped rather than wrapped; NaN becomes 0.
// Zero allocations.
func Float32ToPCM16(dst []byte, src []float32) int {
	n := min(len(src), len(dst)/2)
	for i := range n {
		v := src[i]
		var s int16
		if v == v { // not NaN
			if v >= 1 {
				s = 32767
			} else if v <= -1 {
				s = -32768
			} else {
				// Fast round-to-nearest matching audio.WriteWAV.
				f := v * 32768
				if f >= 0 {
					f += 0.5
				} else {
					f -= 0.5
				}
				if f >= 32767 {
					s = 32767
				} else if f <= -32768 {
					s = -32768
				} else {
					s = int16(f)
				}
			}
		}
		binary.LittleEndian.PutUint16(dst[i*2:], uint16(s))
	}
	return n * 2
}

// PCM16ToFloat32 converts little-endian signed 16-bit PCM bytes in src into
// float32 samples in [-1, 1] in dst, returning the number of float32 samples
// written. Zero allocations.
func PCM16ToFloat32(dst []float32, src []byte) int {
	n := min(len(dst), len(src)/2)
	const inv = 1.0 / 32768.0
	for i := range n {
		s := int16(binary.LittleEndian.Uint16(src[i*2:]))
		dst[i] = float32(s) * inv
	}
	return n
}

// Float32ToPCM24 converts float32 samples in [-1, 1] into little-endian signed
// 24-bit PCM bytes in dst, returning the number of bytes written (3 * samples
// converted). Zero allocations.
func Float32ToPCM24(dst []byte, src []float32) int {
	n := min(len(src), len(dst)/3)
	for i := range n {
		v := src[i]
		var s int32
		if v == v {
			if v >= 1 {
				s = 8388607
			} else if v <= -1 {
				s = -8388608
			} else {
				f := float64(v) * 8388608.0
				if f >= 0 {
					f += 0.5
				} else {
					f -= 0.5
				}
				if f >= 8388607 {
					s = 8388607
				} else if f <= -8388608 {
					s = -8388608
				} else {
					s = int32(f)
				}
			}
		}
		off := i * 3
		dst[off] = byte(s)
		dst[off+1] = byte(s >> 8)
		dst[off+2] = byte(s >> 16)
	}
	return n * 3
}

// highPassFilter is a per-channel 1st-order high-pass filter (default 80 Hz)
// that removes DC offset and low-frequency microphone rumble with zero
// allocations: y[n] = alpha * (y[n-1] + x[n] - x[n-1]).
type highPassFilter struct {
	alpha    float32
	channels int
	prevX    [2]float32
	prevY    [2]float32
}

func newHighPassFilter(sampleRate, channels int, cutoffHz float64) *highPassFilter {
	rc := 1.0 / (2 * math.Pi * cutoffHz)
	dt := 1.0 / float64(sampleRate)
	alpha := float32(rc / (rc + dt))
	return &highPassFilter{alpha: alpha, channels: channels}
}

func (f *highPassFilter) process(samples []float32) {
	ch := f.channels
	a := f.alpha
	if ch == 1 {
		px, py := f.prevX[0], f.prevY[0]
		for i, x := range samples {
			y := a * (py + x - px)
			samples[i] = y
			px, py = x, y
		}
		f.prevX[0], f.prevY[0] = px, py
		return
	}
	px0, py0 := f.prevX[0], f.prevY[0]
	px1, py1 := f.prevX[1], f.prevY[1]
	for i := 0; i+1 < len(samples); i += 2 {
		x0, x1 := samples[i], samples[i+1]
		y0 := a * (py0 + x0 - px0)
		y1 := a * (py1 + x1 - px1)
		samples[i], samples[i+1] = y0, y1
		px0, py0 = x0, y0
		px1, py1 = x1, y1
	}
	f.prevX[0], f.prevY[0] = px0, py0
	f.prevX[1], f.prevY[1] = px1, py1
}

// gainRamp smoothly ramps gain over 5 ms so mute/unmute and volume adjustments
// never introduce audible clicks.
type gainRamp struct {
	current   float32
	rampSteps int
	channels  int
}

func newGainRamp(sampleRate, channels int, initial float32) gainRamp {
	steps := max(1, sampleRate/200) // 5 ms
	return gainRamp{current: initial, rampSteps: steps, channels: channels}
}

func (g *gainRamp) apply(samples []float32, target float32) {
	if g.current == target {
		if target == 1 {
			return
		}
		if target == 0 {
			clear(samples)
			return
		}
		for i := range samples {
			samples[i] *= target
		}
		return
	}
	ch := g.channels
	frames := len(samples) / ch
	step := (target - g.current) / float32(g.rampSteps)
	cur := g.current
	for i := range frames {
		if (step > 0 && cur < target) || (step < 0 && cur > target) {
			cur += step
			if (step > 0 && cur > target) || (step < 0 && cur < target) {
				cur = target
			}
		} else {
			cur = target
		}
		base := i * ch
		for c := range ch {
			samples[base+c] *= cur
		}
	}
	g.current = cur
}

// Resampler converts interleaved float32 audio between arbitrary sample rates
// and channel counts (1 or 2) in streaming chunks with zero allocations per
// Process call.
//
// When downsampling (e.g. 48 kHz -> 16 kHz for speech recognition), it applies
// a Kaiser-windowed sinc FIR low-pass filter so frequencies above the target
// Nyquist do not alias into the passband.
type Resampler struct {
	srcFmt  Format
	dstFmt  Format
	ratio   float64   // srcRate / dstRate (source frames per output frame)
	phase   float64   // fractional position inside history buffer (in frames)
	halfTap int       // taps on each side of the sinc kernel
	cutoff  float64   // normalized cutoff in source cycles/sample (<= 0.5)
	kernel  []float32 // precomputed 2*fc*sinc(2*fc*d)*kaiser(|d|/halfTap) over [0, halfTap]
	hist    []float32
	histLen int // valid frames currently in hist (interleaved in dstFmt.Channels)
	convBuf []float32
}

const (
	resamplerBaseHalfTap = 12
	resamplerMaxHalfTap  = 64
	resamplerKaiserBeta  = 6.0 // ~63 dB stopband attenuation
	resamplerTableSize   = 4096
	resamplerKernelRes   = 256 // table entries per tap for linear interpolation
)

var (
	kaiserOnce  sync.Once
	kaiserTable [resamplerTableSize + 1]float64
)

func initKaiserTable() {
	kaiserOnce.Do(func() {
		denom := besselI0(resamplerKaiserBeta)
		for i := range kaiserTable {
			u := float64(i) / float64(resamplerTableSize) // [0, 1]
			arg := 1 - u*u
			if arg < 0 {
				arg = 0
			}
			kaiserTable[i] = besselI0(resamplerKaiserBeta*math.Sqrt(arg)) / denom
		}
	})
}

func besselI0(x float64) float64 {
	sum := 1.0
	term := 1.0
	half := x * 0.5
	for k := 1; k <= 25; k++ {
		term *= (half / float64(k)) * (half / float64(k))
		sum += term
		if term < 1e-12*sum {
			break
		}
	}
	return sum
}

// NewResampler creates a streaming Resampler converting from src to dst.
func NewResampler(src, dst Format) *Resampler {
	initKaiserTable()
	r := &Resampler{
		srcFmt: src,
		dstFmt: dst,
		ratio:  float64(src.SampleRate) / float64(dst.SampleRate),
	}
	if src.SampleRate != dst.SampleRate {
		scale := 1.0
		if r.ratio > 1.0 {
			scale = r.ratio
		}
		r.halfTap = min(resamplerMaxHalfTap, max(resamplerBaseHalfTap, int(math.Ceil(resamplerBaseHalfTap*scale))))
		// Place cutoff at 0.45 * min(srcRate, dstRate) / srcRate for flat passband
		// and strong anti-aliasing before target Nyquist (0.5 * dstRate).
		if r.ratio > 1.0 {
			r.cutoff = 0.45 / r.ratio
		} else {
			r.cutoff = 0.45
		}
		// Precompute symmetric windowed-sinc table over d in [0, halfTap] so
		// Process executes only multiply-adds with zero trigonometry.
		tableLen := r.halfTap*resamplerKernelRes + 2
		r.kernel = make([]float32, tableLen)
		twoCutoff := 2.0 * r.cutoff
		invHalfTap := 1.0 / float64(r.halfTap)
		for i := range tableLen {
			d := float64(i) / float64(resamplerKernelRes)
			u := d * invHalfTap
			if u >= 1.0 {
				r.kernel[i] = 0
				continue
			}
			var s float64
			if d < 1e-9 {
				s = twoCutoff
			} else {
				x := math.Pi * twoCutoff * d
				s = twoCutoff * (math.Sin(x) / x)
			}
			kIdx := int(u * resamplerTableSize)
			r.kernel[i] = float32(s * kaiserTable[kIdx])
		}
		// Pre-fill halfTap zero frames so the filter starts smoothly at t=0.
		r.hist = make([]float32, 0, (r.halfTap*4+4096)*dst.Channels)
		for range r.halfTap * dst.Channels {
			r.hist = append(r.hist, 0)
		}
		r.histLen = r.halfTap
		r.phase = float64(r.halfTap)
	}
	return r
}

// Reset clears internal filter history.
func (r *Resampler) Reset() {
	if r.srcFmt.SampleRate == r.dstFmt.SampleRate {
		return
	}
	n := r.halfTap * r.dstFmt.Channels
	r.hist = r.hist[:n]
	clear(r.hist)
	r.histLen = r.halfTap
	r.phase = float64(r.halfTap)
}

// MaxOutputSamples returns an upper bound on the number of float32 samples
// Process will produce for an input slice of len(src) float32 samples,
// including any backlog currently retained in the filter history.
func (r *Resampler) MaxOutputSamples(srcSamples int) int {
	srcFrames := srcSamples / r.srcFmt.Channels
	if r.srcFmt.SampleRate == r.dstFmt.SampleRate {
		return srcFrames * r.dstFmt.Channels
	}
	pendingSrc := float64(r.histLen) - r.phase + float64(srcFrames)
	if pendingSrc < 0 {
		pendingSrc = 0
	}
	dstFrames := int(math.Ceil(pendingSrc/r.ratio)) + r.halfTap + 4
	return dstFrames * r.dstFmt.Channels
}

// Flush drains any remaining delayed output frames from the FIR lookahead
// buffer by zero-padding the tail, preserving exact output frame counts at EOF.
// Reset the resampler before reusing it after Flush.
func (r *Resampler) Flush(dst []float32) int {
	if r.srcFmt.SampleRate == r.dstFmt.SampleRate || r.histLen <= r.halfTap {
		return 0
	}
	dstCh := r.dstFmt.Channels
	// Append halfTap zero frames so phase can advance right up to the end of
	// the real input frames (which ended at r.histLen before padding).
	realEnd := float64(r.histLen)
	for range r.halfTap * dstCh {
		r.hist = append(r.hist, 0)
	}
	r.histLen += r.halfTap

	maxOutFrames := len(dst) / dstCh
	outFrames := r.convolve(dst, maxOutFrames, realEnd)

	// Discard consumed history frames.
	discard := int(math.Floor(r.phase)) - r.halfTap
	if discard > 0 {
		if discard > r.histLen {
			discard = r.histLen
		}
		rem := r.histLen - discard
		copy(r.hist[:rem*dstCh], r.hist[discard*dstCh:r.histLen*dstCh])
		r.histLen = rem
		r.hist = r.hist[:rem*dstCh]
		r.phase -= float64(discard)
	}
	return outFrames * dstCh
}

// Process converts src (interleaved in srcFmt) into dst (interleaved in dstFmt),
// returning the number of float32 samples written to dst. dst must be large
// enough to hold MaxOutputSamples(len(src)); if smaller, output is capped at
// len(dst) aligned to dstFmt.Channels. After warm-up, Process makes 0 heap
// allocations as long as chunk sizes do not grow.
func (r *Resampler) Process(dst, src []float32) int {
	srcCh := r.srcFmt.Channels
	dstCh := r.dstFmt.Channels
	srcFrames := len(src) / srcCh
	if srcFrames == 0 {
		return 0
	}

	// Fast path: identical sample rate.
	if r.srcFmt.SampleRate == r.dstFmt.SampleRate {
		maxFrames := min(srcFrames, len(dst)/dstCh)
		convertChannels(dst[:maxFrames*dstCh], src[:maxFrames*srcCh], srcCh, dstCh)
		return maxFrames * dstCh
	}

	// Convert channels first into scratch buffer (zero alloc once sized).
	need := srcFrames * dstCh
	if cap(r.convBuf) < need {
		r.convBuf = make([]float32, need)
	}
	conv := r.convBuf[:need]
	convertChannels(conv, src[:srcFrames*srcCh], srcCh, dstCh)

	// Append to history buffer.
	r.hist = append(r.hist[:r.histLen*dstCh], conv...)
	r.histLen += srcFrames

	// Produce output frames while we have at least halfTap lookahead frames.
	maxOutFrames := len(dst) / dstCh
	limit := float64(r.histLen - r.halfTap)
	outFrames := r.convolve(dst, maxOutFrames, limit)

	// Discard consumed history frames, keeping halfTap frames before phase.
	discard := int(math.Floor(r.phase)) - r.halfTap
	if discard > 0 {
		if discard > r.histLen {
			discard = r.histLen
		}
		rem := r.histLen - discard
		copy(r.hist[:rem*dstCh], r.hist[discard*dstCh:r.histLen*dstCh])
		r.histLen = rem
		r.hist = r.hist[:rem*dstCh]
		r.phase -= float64(discard)
	}
	return outFrames * dstCh
}

func (r *Resampler) convolve(dst []float32, maxOutFrames int, limit float64) int {
	dstCh := r.dstFmt.Channels
	outFrames := 0
	kernel := r.kernel
	maxKIdx := len(kernel) - 2
	hist := r.hist

	for r.phase < limit && outFrames < maxOutFrames {
		center := int(math.Floor(r.phase))
		start := center - r.halfTap + 1
		end := center + r.halfTap
		if start < 0 {
			start = 0
		}
		if end >= r.histLen {
			end = r.histLen - 1
		}
		var sum0, sum1, wSum float32
		if dstCh == 1 {
			for k := start; k <= end; k++ {
				d := r.phase - float64(k)
				if d < 0 {
					d = -d
				}
				pos := d * resamplerKernelRes
				idx := int(pos)
				if idx > maxKIdx {
					continue
				}
				frac := float32(pos - float64(idx))
				w := kernel[idx] + frac*(kernel[idx+1]-kernel[idx])
				wSum += w
				sum0 += w * hist[k]
			}
			if wSum > 1e-6 {
				dst[outFrames] = sum0 / wSum
			} else {
				dst[outFrames] = 0
			}
		} else {
			for k := start; k <= end; k++ {
				d := r.phase - float64(k)
				if d < 0 {
					d = -d
				}
				pos := d * resamplerKernelRes
				idx := int(pos)
				if idx > maxKIdx {
					continue
				}
				frac := float32(pos - float64(idx))
				w := kernel[idx] + frac*(kernel[idx+1]-kernel[idx])
				wSum += w
				base := k * 2
				sum0 += w * hist[base]
				sum1 += w * hist[base+1]
			}
			outBase := outFrames * 2
			if wSum > 1e-6 {
				invW := 1 / wSum
				dst[outBase] = sum0 * invW
				dst[outBase+1] = sum1 * invW
			} else {
				dst[outBase] = 0
				dst[outBase+1] = 0
			}
		}
		outFrames++
		r.phase += r.ratio
	}
	return outFrames
}

func convertChannels(dst, src []float32, srcCh, dstCh int) {
	if srcCh == dstCh {
		copy(dst, src)
		return
	}
	if srcCh == 2 && dstCh == 1 {
		for i := range len(dst) {
			dst[i] = 0.5 * (src[i*2] + src[i*2+1])
		}
		return
	}
	if srcCh == 1 && dstCh == 2 {
		for i, v := range src {
			dst[i*2] = v
			dst[i*2+1] = v
		}
		return
	}
	// General fallback for >2 source channels: average down or take first 2.
	frames := len(dst) / dstCh
	for f := range frames {
		sBase := f * srcCh
		dBase := f * dstCh
		if dstCh == 1 {
			var sum float32
			for c := range srcCh {
				sum += src[sBase+c]
			}
			dst[dBase] = sum / float32(srcCh)
		} else {
			dst[dBase] = src[sBase]
			dst[dBase+1] = src[sBase+1]
		}
	}
}

// waveformRing stores the most recent N audio.Peak buckets for live scrolling
// waveform visualization in UI.
type waveformRing struct {
	mu    sync.Mutex
	peaks []audio.Peak
	head  int
	count int
}

func newWaveformRing(bins int) *waveformRing {
	return &waveformRing{peaks: make([]audio.Peak, bins)}
}

func (w *waveformRing) push(samples []float32) {
	if len(samples) == 0 {
		return
	}
	var lo, hi float32
	lo, hi = samples[0], samples[0]
	for _, s := range samples[1:] {
		if s < lo {
			lo = s
		}
		if s > hi {
			hi = s
		}
	}
	w.mu.Lock()
	w.peaks[w.head] = audio.Peak{Min: lo, Max: hi}
	w.head = (w.head + 1) % len(w.peaks)
	if w.count < len(w.peaks) {
		w.count++
	}
	w.mu.Unlock()
}

func (w *waveformRing) snapshot(dst []audio.Peak) []audio.Peak {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.count == 0 {
		return dst[:0]
	}
	if cap(dst) < w.count {
		dst = make([]audio.Peak, w.count)
	} else {
		dst = dst[:w.count]
	}
	start := (w.head - w.count + len(w.peaks)) % len(w.peaks)
	first := min(w.count, len(w.peaks)-start)
	copy(dst[:first], w.peaks[start:start+first])
	if w.count > first {
		copy(dst[first:], w.peaks[:w.count-first])
	}
	return dst
}

func (w *waveformRing) reset() {
	w.mu.Lock()
	w.head = 0
	w.count = 0
	w.mu.Unlock()
}
