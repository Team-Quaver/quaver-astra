package audio

import (
	"math"
	"slices"
)

// voices are the voices playing, or fading out, under mu.
var voices []*voice

// The rates the output may open at: what the system's devices take.
const (
	minRate = 8000
	maxRate = 192000
)

// primaryGen counts the players marked primary, so that the last one
// marked is the one that counts.
var primaryGen int64

// nextPrimary counts a player marked primary.
func nextPrimary() int64 {
	primaryGen++
	return primaryGen
}

// primaryRateLocked returns the rate of the voice the app marked primary
// last, or 0 when none of them plays.
func primaryRateLocked() int {
	var last int64
	rate := 0
	for _, v := range voices {
		if v.active && v.primary && v.primaryAt > last {
			last, rate = v.primaryAt, int(v.rate)
		}
	}
	if rate < minRate || rate > maxRate {
		return 0
	}
	return rate
}

// wantedRateLocked returns the rate the output should play at: the rate of
// the voice the app marked primary, or of the voice that started it, or 0
// when nothing plays.
func wantedRateLocked() int {
	if r := primaryRateLocked(); r != 0 {
		return r
	}
	for _, v := range voices {
		if v.active {
			if r := int(v.rate); r >= minRate && r <= maxRate {
				return r
			}
		}
	}
	return 0
}

// The output's clock, under mu: the frames mixed so far, how many of the
// latest the device holds, not heard yet, and how many it holds at most.
var (
	mixed   int64
	unheard int64
	held    int64
)

// setHeld tells the mixer that a device opened which holds n frames ahead
// of what is heard, and none of what was mixed before.
func setHeld(n int64) {
	mu.Lock()
	defer mu.Unlock()
	if !testMode {
		held, unheard = n, 0
	}
}

// heard returns the output's frame heard now: the frames mixed before it
// are.
func heard() int64 { return mixed - unheard }

// rampFrames is how long volume changes, fades in and fades out take: 5 ms.
const rampFrames = sampleRate / 200

// A source gives a voice its frames. Its methods run under mu and never
// block.
type source interface {
	// read reads frames into dst, interleaved, and returns how many it
	// read: fewer than fit only at the end, where ended is true, or while
	// a stream decodes, where it is false. It goes on from the start when
	// looping.
	read(dst []float32) (n int, ended bool)
	seek(frame int64, clearErr bool)
	// setLoop sets whether the source loops, from frame start to end
	// (0 for its end).
	setLoop(loop bool, start, end int64)
	close()
}

// A voice is a player's state: its source, where it is, and how it
// resamples to the output.
type voice struct {
	src    source
	rate   float64
	mono   bool
	length int64 // frames, or -1

	// The app marked this voice primary: the output plays at its rate.
	primary   bool
	primaryAt int64 // which mark came last: the one that counts

	playing bool // as the API sees it
	active  bool // in voices, which it stays in while fading out
	snap    bool // starts at its start: no fade in
	fadeIn  bool // resumes in the middle: fades in from silence
	closed  bool
	orphan  bool // its Player is gone: close at the end
	atEnd   bool // played to its end, for mix to tell the OnEnd listeners

	onEnd   []endListener
	nextEnd uint64

	volume, pan, speed float64
	pitch              bool // preserves pitch at its speed: stretched by st
	loop               bool
	loopStart, loopEnd int64 // frames, loopEnd 0 for the end

	// Each channel keeps frame f at f mod ringFrames and again ringFrames
	// later, so every kernel reads a contiguous slice. The output is
	// phase past frame idx, and head is the frame that comes in next.
	ringL []float32
	ringR []float32 // nil for mono
	idx   int64
	phase float64
	head  int64
	end   int64 // the frame after the last, once the source ended, or -1

	// On the shared table's grid, phase is exactly fullPhase/ft.phases.
	ft          *fullTable
	fullPhase   int
	fullAligned bool

	in    []float32 // frames read from the source and not yet used
	inPos int
	inLen int

	// Time-stretches the source once its player preserved pitch, which
	// counts where hist is in the source: nil for every other voice.
	st *stretcher

	// The gains applied, a 2×2 matrix from the source's channels to the
	// output's (ll, rl, lr, rr), ramping to target.
	gain, target, step [4]float32
	rampLeft           int

	// The last stereo sample this voice mixed, after its gain. A seek while
	// playing crossfades from it to the new source position.
	lastL, lastR         float32
	seekTailL, seekTailR float32
	seekRampLeft         int

	// Where the voice was in its source as the output mixed its frames,
	// oldest first, for Position to say where it is heard.
	marks []mark
}

// A mark is the voice at output frame out: at frame pos of its source,
// counted on past its loop's end. Between two marks the voice moved
// evenly, or stood still where they are at the same pos.
type mark struct {
	out int64
	pos float64
}

// reset starts the voice over at frame f of its source, which the caller
// has moved there.
func (v *voice) reset(f int64) {
	// Silence before f.
	clear(v.ringL)
	if v.ringR != nil {
		clear(v.ringR)
	}
	v.idx, v.phase, v.head = f, 0, f
	v.ft, v.fullPhase, v.fullAligned = nil, 0, true
	v.end = -1
	v.inPos, v.inLen = 0, 0
	if v.st != nil {
		v.st.reset(f, v.pitch)
	}
	// What it mixed before is not where it is any more, even while heard.
	v.marks = v.marks[:0]
	v.lastL, v.lastR = 0, 0
	v.seekRampLeft = 0
}

// ended reports whether the voice played to the end of its source.
func (v *voice) ended() bool { return v.end >= 0 && v.idx >= v.end }

// at returns the source frame the voice mixes next, counted on past its
// loop's end.
func (v *voice) at() float64 {
	if st := v.st; st != nil {
		a := st.tags[v.idx&(ringFrames-1)]
		return a + v.phase*(st.tags[(v.idx+1)&(ringFrames-1)]-a)
	}
	return float64(v.idx) + v.phase
}

// stretch gives the voice a stretcher, which goes on from the frames it
// holds, as its player starts to preserve pitch.
func (v *voice) stretch() {
	ch := 2
	if v.mono {
		ch = 1
	}
	st := newStretcher(int(v.rate), ch)
	// The frame coming in next is at head, and those in the ring at
	// themselves.
	st.reset(v.head, true)
	for f := v.idx; f < v.head; f++ {
		st.tags[f&(ringFrames-1)] = float64(f)
	}
	st.n = copy(st.buf, v.in[v.inPos:v.inLen]) / ch
	st.rd += int64(st.n)
	v.inPos = v.inLen
	v.st = st
}

// mark notes that the output mixes frame out with the voice where it is,
// and forgets the marks before the frame heard.
func (v *voice) mark(out, heard int64) {
	m := mark{out, v.at()}
	if n := len(v.marks); n > 0 && v.marks[n-1] == m {
		return
	}
	k := 0
	for k+1 < len(v.marks) && v.marks[k+1].out <= heard {
		k++
	}
	v.marks = append(v.marks[:copy(v.marks, v.marks[k:])], m)
}

// heardAt returns the source frame the voice was at when the output mixed
// what is heard now, counted on past its loop's end. Until the output plays
// what it mixed since a seek, that is where it seeked to.
func (v *voice) heardAt() float64 {
	h := heard()
	k := slices.IndexFunc(v.marks, func(m mark) bool { return m.out > h })
	switch k {
	case -1:
		return v.at()
	case 0:
		return v.marks[0].pos
	}
	a, b := v.marks[k-1], v.marks[k]
	return a.pos + (b.pos-a.pos)*float64(h-a.out)/float64(b.out-a.out)
}

// position returns source frame p, counted on past the loop's end, as a
// frame of the source.
func (v *voice) position(p float64) float64 {
	p = max(p, 0)
	if v.length == 0 {
		return 0
	}
	if v.loop {
		end := float64(v.loopEnd)
		if end <= 0 {
			end = float64(v.length)
		}
		if start := float64(v.loopStart); end > start && p >= end {
			p = start + math.Mod(p-start, end-start)
		}
		return p
	}
	if v.length > 0 {
		p = min(p, float64(v.length))
	}
	return p
}

func (v *voice) close() {
	if v.closed {
		return
	}
	v.closed = true
	v.playing = false
	v.src.close()
}

// next takes in the source's next frame, at head, and reports false while
// a stream has none decoded yet.
func (v *voice) next() bool {
	ch := 2
	if v.mono {
		ch = 1
	}
	if v.ringL == nil {
		v.ringL = make([]float32, 2*ringFrames)
	}
	if !v.mono && v.ringR == nil {
		v.ringR = make([]float32, 2*ringFrames)
	}
	if v.inPos >= v.inLen {
		if v.end >= 0 {
			// Past the end, silence.
			if v.st != nil {
				v.st.push(v.head, v.st.next)
			}
			v.push(0, 0)
			return true
		}
		var n int
		var ended bool
		if v.st != nil {
			n, ended = v.readStretched()
		} else {
			if v.in == nil {
				v.in = make([]float32, 256*ch)
			}
			n, ended = v.src.read(v.in)
		}
		v.inPos, v.inLen = 0, n*ch
		if n == 0 {
			if !ended {
				return false
			}
			v.end = v.head
			if v.st != nil {
				v.st.push(v.head, v.st.next)
			}
			v.push(0, 0)
			return true
		}
	}
	l := v.in[v.inPos]
	r := l
	if !v.mono {
		r = v.in[v.inPos+1]
	}
	if st := v.st; st != nil {
		st.push(v.head, st.tag0+float64(v.inPos/ch)*st.tagStep)
	}
	v.inPos += ch
	v.push(l, r)
	return true
}

// push puts frame head into the ring.
func (v *voice) push(l, r float32) {
	k := v.head & (ringFrames - 1)
	v.ringL[k], v.ringL[k+ringFrames] = l, l
	if !v.mono {
		v.ringR[k], v.ringR[k+ringFrames] = r, r
	}
	v.head++
}

// gains returns the matrix of the voice's volume and pan, and the master
// volume.
func (v *voice) gains(master float64) [4]float32 {
	g := v.volume * master
	if !v.playing {
		g = 0
	}
	if v.mono {
		// Equal power, the middle as decoded.
		x := (v.pan + 1) / 2 * math.Pi / 2
		return [4]float32{float32(g * math.Sqrt2 * math.Cos(x)), 0, 0, float32(g * math.Sqrt2 * math.Sin(x))}
	}
	// Web Audio's StereoPannerNode for stereo input.
	if v.pan <= 0 {
		x := (v.pan + 1) * math.Pi / 2
		return [4]float32{float32(g), 0, float32(g * math.Cos(x)), float32(g * math.Sin(x))}
	}
	x := v.pan * math.Pi / 2
	return [4]float32{float32(g * math.Cos(x)), float32(g * math.Sin(x)), 0, float32(g)}
}

// retarget ramps the gains to t from now.
func (v *voice) retarget(t [4]float32) {
	switch {
	case v.snap:
		v.snap, v.fadeIn = false, false
		v.gain, v.target, v.rampLeft = t, t, 0
		return
	case v.fadeIn:
		v.fadeIn = false
		v.gain = [4]float32{}
	case t == v.target:
		return
	}
	v.target = t
	for i := range t {
		v.step[i] = (t[i] - v.gain[i]) / rampFrames
	}
	v.rampLeft = rampFrames
}

// advanceGain moves the voice's gain by one sample toward its target.
func (v *voice) advanceGain() {
	if v.rampLeft > 0 {
		for k := range v.gain {
			v.gain[k] += v.step[k]
		}
		v.rampLeft--
		if v.rampLeft == 0 {
			v.gain = v.target
		}
	}
}

// mix adds the voice's next frames to out, which the output mixes from
// its frame at, and reports whether it is still active: false once at its
// end, or faded out.
func (v *voice) mix(out []float32, master float64, at, heard int64, rate int) bool {
	v.mark(at, heard)
	n, ok := v.play(out, master, rate)
	v.mark(at+int64(n), heard)
	return ok
}

const (
	modePass = iota
	modeFull
	modeInter
)

// play adds the voice's next frames to out and returns how many it moved
// through its source for, and whether it is still active.
func (v *voice) play(out []float32, master float64, rate int) (int, bool) {
	v.retarget(v.gains(master))
	effSpeed := v.speed
	if v.st != nil && v.st.on {
		// Stretched to the speed already.
		effSpeed = 1
	}
	ratio := v.rate / float64(rate)
	step := ratio * effSpeed
	scale := max(step, 1.0)
	mode, reach := modeInter, 0
	if effSpeed == 1 && !v.fullAligned && v.phase == math.Trunc(v.phase) {
		// A speed change left us exactly on a source frame.
		v.idx += int64(v.phase)
		v.phase, v.fullAligned = 0, true
	}
	if effSpeed == 1 && v.fullAligned {
		srcRate := int(v.rate)
		switch {
		case srcRate == rate:
			if v.phase == 0 {
				mode = modePass
			}
		case v.ft != nil && v.ft.srcRate == srcRate && v.ft.outRate == rate:
			mode = modeFull
		default:
			// A change of output rate can put the voice between phases
			// of the new table. Keep that position instead of rounding it.
			if ft := getFullTable(srcRate, rate); ft != nil {
				pf := v.phase * float64(ft.phases)
				pi := int(math.Round(pf))
				if math.Abs(pf-float64(pi)) < 1e-6 {
					if pi == ft.phases {
						v.idx++
						pi = 0
					}
					v.ft, v.fullPhase = ft, pi
					v.phase = float64(pi) / float64(ft.phases)
					mode = modeFull
				}
			}
		}
	}
	switch mode {
	case modeFull:
		reach = v.ft.reach
	case modeInter:
		v.ft, v.fullPhase, v.fullAligned = nil, 0, false
		reach = min(int(math.Ceil(interReach*scale)), maxReach)
		// Give each row at least two uses in a full buffer.
		if p := rowPeriod(step, reach); p != 0 && len(out)/channels >= 2*p {
			return v.playRows(out, reach, ratio, effSpeed, scale, p)
		}
	}
	return v.playFrames(out, mode, reach, ratio, effSpeed, scale, nil)
}

// Keep the row cache off the stack of voices that don't use it.
func (v *voice) playRows(out []float32, reach int, ratio, effSpeed, scale float64, p int) (int, bool) {
	rows := interRows{mask: p - 1}
	return v.playFrames(out, modeInter, reach, ratio, effSpeed, scale, &rows)
}

func (v *voice) playFrames(out []float32, mode, reach int, ratio, effSpeed, scale float64, rows *interRows) (int, bool) {
	// Keep the product in the same function as the phase update so that
	// arm64 can still fuse the multiply and add as in the original loop.
	step := ratio * effSpeed
	// Pass-through needs no filter taps. Keep two frames ahead for the
	// stretcher's position tags and the same underrun boundary on streams.
	ahead := int64(max(reach, 2))
	// The last sample mixed, which a seek fades out from, kept in
	// locals while mixing and in the voice once it stops.
	lastL, lastR := v.lastL, v.lastR
	for i := 0; i < len(out); i += 2 {
		var n int64
		if mode == modeInter {
			n = int64(v.phase)
		}
		for v.head <= v.idx+n+ahead {
			if !v.next() {
				v.lastL, v.lastR = lastL, lastR
				// The stream is late: silence until it catches up.
				if v.seekRampLeft > 0 || !v.playing && v.rampLeft > 0 {
					// While a seek waits for the stream, the last sample
					// fades out over what is left of its ramp, as it would
					// under the new samples, which then crossfade in from
					// where it is: a stream late by more than the ramp
					// holds no level, its samples fading in with the gain.
					if v.playing {
						for j := i; j < len(out) && v.seekRampLeft > 0; j += 2 {
							k := float32(v.seekRampLeft-1) / float32(v.seekRampLeft)
							v.lastL, v.lastR = v.lastL*k, v.lastR*k
							out[j] += v.lastL
							out[j+1] += v.lastR
							v.seekRampLeft--
						}
						if v.seekRampLeft == 0 {
							v.lastL, v.lastR = 0, 0
							v.fadeIn = true
							v.retarget(v.target)
						}
						return len(out) / 2, true
					}

					// A paused voice still has to fade the held sample out.
					heldL, heldR := v.lastL, v.lastR
					for j := i; j < len(out); j += 2 {
						if v.rampLeft == 0 {
							return j / 2, false
						}
						v.advanceGain()
						fade := float32(v.rampLeft) / rampFrames
						v.lastL, v.lastR = heldL*fade, heldR*fade
						out[j] += v.lastL
						out[j+1] += v.lastR
						if v.seekRampLeft > 0 {
							v.seekRampLeft--
						}
					}
					if v.rampLeft == 0 {
						return len(out) / 2, false
					}
					return len(out) / 2, true
				}
				return i / 2, true
			}
		}
		if n != 0 {
			v.idx += n
			v.phase -= float64(n)
		}
		if v.ended() {
			v.lastL, v.lastR = lastL, lastR
			v.atEnd = v.atEnd || v.playing
			v.playing = false
			if v.seekRampLeft > 0 {
				// Finish the seek ramp to silence before removing the voice.
				j := i
				for ; j < len(out) && v.seekRampLeft > 0; j += 2 {
					remaining := float32(v.seekRampLeft)
					v.lastL *= (remaining - 1) / remaining
					v.lastR *= (remaining - 1) / remaining
					out[j] += v.lastL
					out[j+1] += v.lastR
					v.seekRampLeft--
				}
				if v.seekRampLeft > 0 {
					return len(out) / 2, true
				}
				return j / 2, false
			}
			return i / 2, false
		}
		if v.rampLeft > 0 {
			v.advanceGain()
		} else if !v.playing {
			// Faded out.
			v.lastL, v.lastR = lastL, lastR
			return i / 2, false
		}
		var l, r float32
		switch mode {
		case modePass:
			k := v.idx & (ringFrames - 1)
			l = v.ringL[k]
			r = l
			if !v.mono {
				r = v.ringR[k]
			}
			v.idx++
		case modeFull:
			ft := v.ft
			o := int((v.idx - int64(ft.reach) + 1) & (ringFrames - 1))
			xl := v.ringL[o : o+ft.taps]
			start := v.fullPhase * ft.taps
			w := ft.weights[start : start+ft.taps]
			if v.mono {
				if ft.sym {
					l = dotMonoSym(w, xl)
				} else {
					l = dotMono(w, xl)
				}
				r = l
			} else {
				xr := v.ringR[o : o+ft.taps]
				if ft.sym {
					l, r = dotStereoSym(w, xl, xr)
				} else {
					l, r = dotStereo(w, xl, xr)
				}
			}
			// Both terms are below phases, so there is at most one carry.
			v.idx += int64(ft.whole)
			v.fullPhase += ft.remainder
			if v.fullPhase >= ft.phases {
				v.fullPhase -= ft.phases
				v.idx++
			}
			v.phase = float64(v.fullPhase) / float64(ft.phases)
		case modeInter:
			if rows != nil {
				l, r = v.sampleRow(rows, (i/2)&rows.mask, reach, scale)
			} else {
				l, r = v.sampleInter(step, scale, reach)
			}
			v.phase += step
		}
		left := l*v.gain[0] + r*v.gain[2]
		right := l*v.gain[1] + r*v.gain[3]
		if v.seekRampLeft > 0 {
			old := float32(v.seekRampLeft) / rampFrames
			left = v.seekTailL*old + left*(1-old)
			right = v.seekTailR*old + right*(1-old)
			v.seekRampLeft--
		}
		lastL, lastR = left, right
		out[i] += left
		out[i+1] += right
	}
	v.lastL, v.lastR = lastL, lastR
	return len(out) / 2, true
}

// mix fills out, interleaved stereo, with the voices playing, and reports
// whether any is.
func mix(out []float32) bool {
	mu.Lock()
	defer mu.Unlock()
	return mixLocked(out, sampleRate)
}

// mixLocked is mix, under mu, at the rate the output plays at.
func mixLocked(out []float32, rate int) bool {
	clear(out)
	at, h := mixed, heard()
	n := 0
	for _, v := range voices {
		if v.closed || !v.mix(out, volume, at, h, rate) {
			if v.atEnd {
				v.atEnd = false
				for _, l := range v.onEnd {
					go l.fn()
				}
			}
			v.active = false
			v.seekRampLeft = 0
			if v.orphan {
				v.close()
			}
			continue
		}
		voices[n] = v
		n++
	}
	clear(voices[n:])
	voices = voices[:n]
	f := int64(len(out) / channels)
	mixed += f
	unheard = min(unheard+f, held)
	for i, s := range out {
		out[i] = min(max(s, -1), 1)
	}
	return n > 0
}
