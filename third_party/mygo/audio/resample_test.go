package audio

import (
	"fmt"
	"math"
	"testing"
	"time"
)

func mixAtRate(out []float32, rate int) {
	mu.Lock()
	defer mu.Unlock()
	mixLocked(out, rate)
}

var fullRates = []struct{ src, out int }{
	{44100, 48000}, {88200, 48000}, {96000, 48000}, {192000, 48000},
	{48000, 44100}, {88200, 44100}, {96000, 44100}, {192000, 44100},
	{44100, 96000}, {48000, 88200}, {96000, 88200},
}

// Mix one looping stereo voice, a buffer of 10 ms at a time.
func BenchmarkMix(b *testing.B) {
	b.Run("48000->48000", func(b *testing.B) {
		benchmarkMix(b, 48000, 48000, false)
	})
	for _, r := range fullRates {
		b.Run(fmt.Sprintf("%d->%d", r.src, r.out), func(b *testing.B) {
			benchmarkMix(b, r.src, r.out, false)
		})
	}
	b.Run("inter/48000->48000", func(b *testing.B) {
		benchmarkMix(b, 48000, 48000, true)
	})
}

func benchmarkMix(b *testing.B, src, rate int, inter bool) {
	mu.Lock()
	testMode = true
	voices = nil
	volume = 1
	held, unheard = 0, 0
	mu.Unlock()
	p := NewSound(src, 2, sine(src, 1, 440, 660)).NewPlayer().SetLoop(true)
	speeds := [...]float64{0.8, 1.25, 2, 3}
	if inter {
		p.SetSpeed(speeds[0])
	}
	p.Play()
	buf := make([]float32, rate/100*channels)
	mixAtRate(buf, rate) // Allocate the ring and build the table before timing.
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		if inter {
			i = (i + 1) % len(speeds)
			p.SetSpeed(speeds[i])
		}
		mixAtRate(buf, rate)
	}
}

func TestDownsampleAlias(t *testing.T) {
	for _, tc := range []struct {
		name              string
		rate, tone, alias int // Hz
	}{
		{"88k2", 88200, 30000, 18000},
		{"96k", 96000, 30000, 18000},
		{"192k", 192000, 90000, 6000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setup(t)
			input := make([]float32, 2*tc.rate)
			for i := range tc.rate {
				phase := 2 * math.Pi * float64(i) / float64(tc.rate)
				input[2*i] = float32(0.1 * math.Sin(6000*phase))
				input[2*i+1] = float32(0.1 * math.Sin(float64(tc.tone)*phase))
			}
			NewSound(tc.rate, 2, input).Play()
			out := render(9600)[2*4800:] // Analyze 100 ms after startup.
			pass := measuredAmplitude(out, 0, 6000)
			alias := measuredAmplitude(out, 1, tc.alias)
			t.Logf("control %.6f, alias %.6f", pass, alias)
			if math.Abs(pass-0.1) > 0.005 {
				t.Fatalf("invalid passband control: %g", pass)
			}
			if alias > 0.1*0.001 {
				t.Errorf("alias at %d Hz exceeds -60 dB relative to input", tc.alias)
			}
		})
	}
}

// measuredAmplitude returns the peak amplitude of channel ch of out at hz.
func measuredAmplitude(out []float32, ch, hz int) float64 {
	var re, im float64
	n := len(out) / 2
	for i := range n {
		phase := 2 * math.Pi * float64(hz*i) / 48000
		x := float64(out[2*i+ch])
		re += x * math.Cos(phase)
		im += x * math.Sin(phase)
	}
	return 2 * math.Hypot(re, im) / float64(n)
}

// fold returns the frequency that hz plays at at the output's rate.
func fold(hz int) int {
	hz %= sampleRate
	return min(hz, sampleRate-hz)
}

// Downsampled, what is below 20 kHz plays as it is, within 0.1 dB, and
// where the source is.
func TestDownsamplePassband(t *testing.T) {
	for _, rate := range []int{88200, 96000, 192000} {
		for _, hz := range [][2]float64{{1000, 15000}, {6000, 20000}} {
			setup(t)
			p := NewSound(rate, 2, sine(rate, 0.5, hz[0], hz[1])).Play()
			out := render(9600)
			for c, f := range hz {
				got := measuredAmplitude(out[2*4800:], c, int(f))
				if db := 20 * math.Log10(got/0.5); math.Abs(db) > 0.1 {
					t.Errorf("%d Hz at %d Hz plays at %+.3f dB", int(f), rate, db)
				}
			}
			if got, want := p.Position(), 200*time.Millisecond; got-want > time.Microsecond || want-got > time.Microsecond {
				t.Errorf("at %d Hz: Position = %v, want %v", rate, got, want)
			}
		}
	}
}

// Downsampled, at the sound's rate or its speed, what is above 24 kHz
// does not fold back below it: 80 dB down from 24.5 kHz.
func TestDownsampleStopband(t *testing.T) {
	// A sound at rate played at speed: a tone of pass Hz on the left, one
	// of stop Hz on the right.
	type tones struct {
		rate       int
		speed      float64
		pass, stop int
	}
	var cases []tones
	for _, rate := range []int{88200, 96000, 192000} {
		for hz := 24500; hz < rate/2; hz += 3000 + hz/4 {
			cases = append(cases, tones{rate, 1, 1000, hz})
		}
	}
	cases = append(cases,
		tones{48000, 1.25, 1000, 20000}, // 25 kHz
		tones{44100, 2, 1000, 15000},    // 30 kHz
		tones{96000, 3, 1000, 9000},     // 27 kHz
		// Wider kernels than the ring holds.
		tones{48000, 12, 1000, 2500}, // 30 kHz
		tones{96000, 16, 500, 2000},  // 32 kHz
		tones{192000, 16, 250, 4000}, // 64 kHz
		tones{96000, 16, 500, 1580},  // 25.3 kHz
	)
	for _, tc := range cases {
		setup(t)
		p := NewSound(tc.rate, 2, sine(tc.rate, 0.25*tc.speed, float64(tc.pass), float64(tc.stop))).NewPlayer()
		p.SetSpeed(tc.speed).Play()
		out := render(9600)[2*4800:]
		heard := int(float64(tc.stop) * tc.speed)
		pass := measuredAmplitude(out, 0, int(float64(tc.pass)*tc.speed))
		alias := measuredAmplitude(out, 1, fold(heard))
		if db := 20 * math.Log10(pass/0.5); math.Abs(db) > 0.1 {
			t.Errorf("%d Hz at %v×: %v Hz plays at %+.3f dB", tc.rate, tc.speed, float64(tc.pass)*tc.speed, db)
		}
		if db := 20 * math.Log10(alias/0.5); db > -80 {
			t.Errorf("%d Hz at %v×: %d Hz folds to %d Hz at %.1f dB", tc.rate, tc.speed, heard, fold(heard), db)
		}
	}
}

// Downsampling goes on from one buffer to the next as if it mixed them
// all at once.
func TestDownsampleAcrossBuffers(t *testing.T) {
	const n = 9600
	samples := sine(88200, 0.2, 1000, 17000)
	for i := 1000; i < 1100; i++ {
		// A step, which rings.
		samples[2*i] += 0.3
	}
	setup(t)
	NewSound(88200, 2, samples).Play()
	whole := make([]float32, n*channels)
	mix(whole)
	setup(t)
	NewSound(88200, 2, samples).Play()
	parts := make([]float32, n*channels)
	sizes := []int{1, 7, 64, 333, 2, 480, 129}
	for i, k := 0, 0; i < n; k++ {
		m := min(sizes[k%len(sizes)], n-i)
		mix(parts[i*channels : (i+m)*channels])
		i += m
	}
	for i := range whole {
		if whole[i] != parts[i] {
			t.Fatalf("frame %d channel %d = %v in parts, %v at once", i/2, i%2, parts[i], whole[i])
		}
	}
}

// Changing speed, a voice switches kernels without a click.
func TestDownsampleSpeedChanges(t *testing.T) {
	setup(t)
	p := NewSound(sampleRate, 1, sine(sampleRate, 2, 1000)).NewPlayer()
	p.Play()
	var out []float32
	for _, s := range []float64{1, 1.5, 3, 0.8, 2, 9, 1} {
		p.SetSpeed(s)
		out = append(out, render(480)...)
	}
	// The steepest a sine of 0.5 at 9 kHz is.
	steep := 2 * math.Pi * 9000 / sampleRate * 0.5
	for i := 1; i < len(out)/2; i++ {
		if d := math.Abs(float64(out[2*i] - out[2*(i-1)])); d > 1.05*steep {
			t.Fatalf("a click at frame %d: %v to %v", i, out[2*(i-1)], out[2*i])
		}
	}
}

// One frame at a time always computes the weights afresh. Longer buffers
// can reuse them, including after a speed change left a fractional phase.
func TestSpeedChangesAcrossBuffers(t *testing.T) {
	const n = 257
	for _, tones := range [][]float64{{997}, {997, 17003}} {
		sound := NewSound(sampleRate, len(tones), sine(sampleRate, 1, tones...))
		speeds := []float64{0.8, 1.25, 1.5, 2, 0.75, 1.75, 2.25, 1.37, 3, 1}
		play := func(block int) []float32 {
			setup(t)
			p := sound.Play()
			out := make([]float32, len(speeds)*n*channels)
			for i, speed := range speeds {
				p.SetSpeed(speed)
				for j := i * n; j < (i+1)*n; j += block {
					mix(out[j*channels : (j+block)*channels])
				}
			}
			return out
		}
		want, got := play(1), play(n)
		for i, x := range want {
			if math.Float32bits(got[i]) != math.Float32bits(x) {
				t.Fatalf("%d channels, %v×, frame %d channel %d: got %v, want %v",
					len(tones), speeds[i/channels/n], i/channels%n, i%channels, got[i], x)
			}
		}
	}
}

// Downsampling allocates nothing as it mixes, as its speed changes.
func TestDownsampleAllocatesNothing(t *testing.T) {
	setup(t)
	p := NewSound(96000, 2, sine(96000, 0.5, 200, 300)).NewPlayer().SetLoop(true)
	p.Play()
	buf := make([]float32, 480*channels)
	speeds := []float64{1, 1.3, 0.7, 3.7, 12, 1.001, 0.625, 0.75, 2}
	i := 0
	if n := testing.AllocsPerRun(600, func() {
		mix(buf)
		if i++; i%50 == 0 {
			p.SetSpeed(speeds[i/50%len(speeds)])
		}
	}); n != 0 {
		t.Errorf("%v allocations a buffer", n)
	}
}

// hannDB measures a tone relative to the 0.5 peak of sine. Project at the
// exact frequency, even between bins, and normalize by the Hann window's sum.
func hannDB(out []float32, rate, ch, hz int) float64 {
	n := len(out) / channels
	var re, im, sum float64
	for i := range n {
		w := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n))
		s, c := math.Sincos(2 * math.Pi * float64(hz) * float64(i) / float64(rate))
		x := w * float64(out[i*channels+ch])
		re += x * c
		im += x * s
		sum += w
	}
	peak := 2 * math.Hypot(re, im) / sum
	return 20 * math.Log10(peak/0.5)
}

// fullTones returns 100 ms clear of startup and the end of the sound.
func fullTones(t *testing.T, src, rate int, hz ...float64) []float32 {
	t.Helper()
	setup(t)
	p := NewSound(src, len(hz), sine(src, 0.25, hz...)).Play()
	// The extra frame checks Position between source frames at fractional ratios.
	n := rate/5 + 1
	out := make([]float32, n*channels)
	mixAtRate(out, rate)
	if got, want := p.Position(), frames(int64(n), rate); (got - want).Abs() > time.Microsecond {
		t.Errorf("%d->%d: Position = %v, want %v", src, rate, got, want)
	}
	return out[(n-rate/10)*channels:]
}

func TestFullPassband(t *testing.T) {
	for _, r := range fullRates {
		// Exercise both mono and stereo kernels.
		mono := fullTones(t, r.src, r.out, 1000)
		stereo := fullTones(t, r.src, r.out, 15000, 20000)
		low := hannDB(mono, r.out, 0, 1000)
		mid := hannDB(stereo, r.out, 0, 15000)
		high := hannDB(stereo, r.out, 1, 20000)
		t.Logf("%d->%d: 1/15/20 kHz: %+.6f, %+.6f, %+.6f dB", r.src, r.out, low, mid, high)
		if !(math.Abs(low) <= 0.1 && math.Abs(mid) <= 0.1 && math.Abs(high) <= 0.1) {
			t.Errorf("%d->%d: passband outside ±0.1 dB", r.src, r.out)
		}
	}
}

func TestFullStopband(t *testing.T) {
	for _, src := range []int{48000, 88200, 96000} {
		out := fullTones(t, src, 44100, 1000, 22100)
		db := hannDB(out, 44100, 1, 22000)
		t.Logf("%d->44100: 22100 Hz alias at 22000 Hz: %.3f dB", src, db)
		if !(db <= -65) {
			t.Errorf("%d->44100: 22100 Hz alias exceeds -65 dB", src)
		}
	}
	for _, r := range fullRates {
		tones := []int{24500, 25000, 30000, 33625, 40000, 60000, 90000}
		if r.out == 44100 {
			tones = append([]int{22400, 23000, 23755}, tones...)
		}
		if r.src < r.out {
			tones = []int{16000, 18000, 20000}
		} else if r.out == 88200 {
			tones = []int{44200, 45000, 46000, 47000, 47900}
		}
		for _, hz := range tones {
			if hz >= r.src/2 {
				break
			}
			out := fullTones(t, r.src, r.out, 1000, float64(hz))
			control := hannDB(out, r.out, 0, 1000)
			kind, freq := "alias", hz
			if r.src < r.out {
				// The first image at src-hz folds about the output Nyquist.
				kind, freq = "image", r.src-hz
				control = hannDB(out, r.out, 1, hz)
			}
			if !(math.Abs(control) <= 0.1) {
				t.Errorf("%d->%d: %d Hz test control = %+.6f dB", r.src, r.out, hz, control)
			}
			freq %= r.out
			freq = min(freq, r.out-freq)
			db := hannDB(out, r.out, 1, freq)
			t.Logf("%d->%d: %d Hz %s at %d Hz: %.3f dB", r.src, r.out, hz, kind, freq, db)
			if !(db <= -115) {
				t.Errorf("%d->%d: %d Hz %s exceeds -115 dB", r.src, r.out, hz, kind)
			}
		}
	}
}

func TestFullAcrossBuffers(t *testing.T) {
	for _, r := range fullRates {
		sound := NewSound(r.src, 2, sine(r.src, 0.25, 997, 17003))
		n := r.out / 5
		whole := make([]float32, n*channels)
		setup(t)
		sound.Play()
		mixAtRate(whole, r.out)

		parts := make([]float32, len(whole))
		setup(t)
		p := sound.Play()
		sizes := [...]int{1, 7, 64, 333, 2, 480, 129}
		for i, k := 0, 0; i < n; k++ {
			end := min(i+sizes[k%len(sizes)], n)
			mixAtRate(parts[i*channels:end*channels], r.out)
			// Check the accumulated carries against the exact source position.
			num := int64(end) * int64(r.src)
			want := num / int64(r.out)
			phase := int(num%int64(r.out)) / gcd(r.src, r.out)
			if p.v.idx != want || p.v.fullPhase != phase {
				t.Fatalf("%d->%d after %d frames: position (%d, %d), want (%d, %d)",
					r.src, r.out, end, p.v.idx, p.v.fullPhase, want, phase)
			}
			i = end
		}
		for i, want := range whole {
			if math.Float32bits(parts[i]) != math.Float32bits(want) {
				t.Fatalf("%d->%d: frame %d channel %d = %v in parts, %v at once",
					r.src, r.out, i/channels, i%channels, parts[i], want)
			}
		}
	}
}

func TestFullAllocatesNothing(t *testing.T) {
	for _, r := range []struct{ src, out int }{{44100, 48000}, {48000, 44100}, {96000, 44100}} {
		setup(t)
		NewSound(r.src, 2, sine(r.src, 0.5, 200, 300)).NewPlayer().SetLoop(true).Play()
		buf := make([]float32, r.out/100*channels)
		mixAtRate(buf, r.out)
		n := testing.AllocsPerRun(100, func() { mixAtRate(buf, r.out) })
		t.Logf("%d->%d: %v allocs/op", r.src, r.out, n)
		if n != 0 {
			t.Errorf("%d->%d: %v allocations a buffer", r.src, r.out, n)
		}
	}
}
