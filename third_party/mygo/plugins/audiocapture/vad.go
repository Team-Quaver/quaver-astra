package audiocapture

import "time"

const (
	// maxPreRollDuration bounds PreRoll to prevent unbounded allocations.
	maxPreRollDuration = 5 * time.Second
	// maxMinSpeechDuration bounds MinSpeech to prevent multi-gigabyte candidate
	// speech buffers when TrimSilence is enabled.
	maxMinSpeechDuration = 5 * time.Second
	// stationaryWindow is how long steady energy must stay within a narrow band
	// before AdaptiveNoiseFloor treats it as background noise (e.g., HVAC / fan).
	stationaryWindow = 1200 * time.Millisecond
)

// VADOptions configures the built-in energy + adaptive noise-floor Voice
// Activity Detector.
type VADOptions struct {
	// ThresholdDB is the fixed speech threshold in dBFS (default -40 dBFS).
	// When AdaptiveNoiseFloor is true, the effective threshold is
	// max(ThresholdDB, noiseFloorDB + NoiseMarginDB).
	ThresholdDB float32 `json:"thresholdDB,omitempty"`
	// AdaptiveNoiseFloor tracks the background noise floor (including steady
	// stationary background noise above ThresholdDB) and adapts the speech
	// threshold automatically to noisy rooms.
	AdaptiveNoiseFloor bool `json:"adaptiveNoiseFloor,omitempty"`
	// NoiseMarginDB is how many dB above the adaptive noise floor audio must
	// rise to trigger speech (default 10 dB).
	NoiseMarginDB float32 `json:"noiseMarginDB,omitempty"`

	// MinSpeech is how long audio must stay above threshold before firing
	// OnSpeechStart (default 100 ms), filtering out short clicks and key taps.
	MinSpeech time.Duration `json:"minSpeech,omitempty"`
	// MinSilence is how long audio must stay below threshold after speech before
	// firing OnSpeechEnd (default 400 ms), bridging brief pauses between words.
	MinSilence time.Duration `json:"minSilence,omitempty"`
	// SilenceTimeout, when > 0, automatically stops recording after continuous
	// silence of this duration. Ideal for push-to-talk / dictation auto-stop.
	SilenceTimeout time.Duration `json:"silenceTimeout,omitempty"`
	// RequireSpeechForTimeout, when true, only triggers SilenceTimeout after at
	// least one speech segment was detected (so waiting for the user to start
	// speaking does not immediately time out).
	RequireSpeechForTimeout bool `json:"requireSpeechForTimeout,omitempty"`

	// PreRoll keeps the most recent duration of audio before speech onset so
	// that when speech starts, the leading syllables are not clipped. Clamped
	// to [0, 10s]. Only used when TrimSilence is true.
	PreRoll time.Duration `json:"preRoll,omitempty"`
	// TrimSilence, when true, suppresses non-speech frames from OnSamples and
	// ReadFloat32/ReadPCM16, flushing PreRoll + MinSpeech onset frames right
	// before speech begins.
	TrimSilence bool `json:"trimSilence,omitempty"`
}

func (o VADOptions) normalized() VADOptions {
	if o.ThresholdDB == 0 {
		o.ThresholdDB = -40
	}
	if o.NoiseMarginDB == 0 {
		o.NoiseMarginDB = 10
	}
	if o.MinSpeech == 0 {
		o.MinSpeech = 100 * time.Millisecond
	}
	if o.MinSpeech < 0 {
		o.MinSpeech = 0
	}
	if o.MinSpeech > maxMinSpeechDuration {
		o.MinSpeech = maxMinSpeechDuration
	}
	if o.MinSilence == 0 {
		o.MinSilence = 400 * time.Millisecond
	}
	if o.MinSilence < 0 {
		o.MinSilence = 0
	}
	if o.PreRoll < 0 {
		o.PreRoll = 0
	}
	if o.PreRoll > maxPreRollDuration {
		o.PreRoll = maxPreRollDuration
	}
	return o
}

// VADEvent is returned by [VAD.Process] to report state transitions.
type VADEvent int

const (
	VADNone VADEvent = iota
	VADSpeechStart
	VADSpeechEnd
	VADSilenceTimeout
)

// VAD is a stateful, zero-allocation Voice Activity Detector. It can be used
// standalone or automatically via Options.VAD.
type VAD struct {
	opts          VADOptions
	speaking      bool
	hadSpeech     bool
	noiseFloorDB  float32
	aboveDur      time.Duration
	belowDur      time.Duration
	speechDur     time.Duration
	lastSpeechDur time.Duration
	silenceTotal  time.Duration
	timedOut      bool

	// Minimum-statistics / stationary background tracker for AdaptiveNoiseFloor.
	steadyRefDB float32
	steadyDur   time.Duration
	hasSteady   bool
}

// NewVAD creates a standalone Voice Activity Detector with opts.
func NewVAD(opts VADOptions) *VAD {
	n := opts.normalized()
	return &VAD{
		opts:         n,
		noiseFloorDB: n.ThresholdDB - n.NoiseMarginDB,
	}
}

// Process feeds one chunk's Level and duration into the detector and returns
// any state transition event. Zero allocations.
func (v *VAD) Process(lvl Level, dur time.Duration) VADEvent {
	// Track stationary background noise: real speech modulates significantly
	// over >1 s, whereas fans / room hum stay within a narrow +/- 3 dB band.
	if v.opts.AdaptiveNoiseFloor {
		if !v.hasSteady {
			v.steadyRefDB = lvl.RMSDB
			v.steadyDur = dur
			v.hasSteady = true
		} else {
			diff := lvl.RMSDB - v.steadyRefDB
			if diff < 0 {
				diff = -diff
			}
			if diff <= 3.0 {
				v.steadyRefDB = v.steadyRefDB*0.9 + lvl.RMSDB*0.1
				v.steadyDur += dur
				if v.steadyDur >= stationaryWindow {
					// Stationary signal detected: adapt noise floor toward it.
					v.noiseFloorDB = v.noiseFloorDB*0.8 + v.steadyRefDB*0.2
				}
			} else {
				v.steadyRefDB = lvl.RMSDB
				v.steadyDur = dur
			}
		}
	}

	thresh := v.opts.ThresholdDB
	if v.opts.AdaptiveNoiseFloor {
		adaptive := v.noiseFloorDB + v.opts.NoiseMarginDB
		if adaptive > thresh {
			thresh = adaptive
		}
	}

	active := lvl.RMSDB >= thresh

	if !v.speaking {
		if v.opts.AdaptiveNoiseFloor && !active {
			if lvl.RMSDB < v.noiseFloorDB {
				v.noiseFloorDB = v.noiseFloorDB*0.8 + lvl.RMSDB*0.2
			} else {
				v.noiseFloorDB = v.noiseFloorDB*0.98 + lvl.RMSDB*0.02
			}
		}

		if active {
			v.aboveDur += dur
			v.silenceTotal = 0
			if v.aboveDur >= v.opts.MinSpeech {
				v.speaking = true
				v.hadSpeech = true
				v.speechDur = v.aboveDur
				v.belowDur = 0
				v.aboveDur = 0
				return VADSpeechStart
			}
		} else {
			v.aboveDur = 0
			v.silenceTotal += dur
			if v.opts.SilenceTimeout > 0 && !v.timedOut && (!v.opts.RequireSpeechForTimeout || v.hadSpeech) {
				if v.silenceTotal >= v.opts.SilenceTimeout {
					v.timedOut = true
					return VADSilenceTimeout
				}
			}
		}
		return VADNone
	}

	// Currently speaking.
	v.speechDur += dur
	if active {
		v.belowDur = 0
		return VADNone
	}
	v.belowDur += dur
	if v.belowDur >= v.opts.MinSilence {
		v.speaking = false
		v.lastSpeechDur = v.speechDur - v.belowDur
		if v.lastSpeechDur < 0 {
			v.lastSpeechDur = 0
		}
		v.silenceTotal = v.belowDur
		v.speechDur = 0
		v.belowDur = 0
		return VADSpeechEnd
	}
	return VADNone
}

// Speaking reports whether speech is currently detected.
func (v *VAD) Speaking() bool { return v.speaking }

// CandidateSpeech reports whether the detector is currently accumulating
// candidate speech frames prior to confirming MinSpeech.
func (v *VAD) CandidateSpeech() bool { return !v.speaking && v.aboveDur > 0 }

// LastSpeechDuration returns the duration of the most recently completed speech segment.
func (v *VAD) LastSpeechDuration() time.Duration { return v.lastSpeechDur }

// SilenceDuration returns how long continuous silence has lasted.
func (v *VAD) SilenceDuration() time.Duration { return v.silenceTotal }

// NoiseFloorDB returns the current estimated background noise floor in dBFS.
func (v *VAD) NoiseFloorDB() float32 { return v.noiseFloorDB }

// Reset clears the detector's state for a new recording session.
func (v *VAD) Reset() {
	v.speaking = false
	v.hadSpeech = false
	v.noiseFloorDB = v.opts.ThresholdDB - v.opts.NoiseMarginDB
	v.aboveDur = 0
	v.belowDur = 0
	v.speechDur = 0
	v.lastSpeechDur = 0
	v.silenceTotal = 0
	v.timedOut = false
	v.steadyRefDB = 0
	v.steadyDur = 0
	v.hasSteady = false
}

// preRollBuffer keeps the last N float32 samples in a circular slice so
// TrimSilence can flush pre-speech audio without allocating.
type preRollBuffer struct {
	buf   []float32
	head  int
	count int
}

func newPreRollBuffer(samples int) *preRollBuffer {
	if samples <= 0 {
		return nil
	}
	return &preRollBuffer{buf: make([]float32, samples)}
}

func (p *preRollBuffer) push(src []float32) {
	if p == nil || len(p.buf) == 0 || len(src) == 0 {
		return
	}
	capN := len(p.buf)
	if len(src) >= capN {
		copy(p.buf, src[len(src)-capN:])
		p.head = 0
		p.count = capN
		return
	}
	first := min(len(src), capN-p.head)
	copy(p.buf[p.head:p.head+first], src[:first])
	if len(src) > first {
		copy(p.buf[:len(src)-first], src[first:])
	}
	p.head = (p.head + len(src)) % capN
	p.count = min(capN, p.count+len(src))
}

// drain copies buffered samples in chronological order into dst (resizing dst
// only if cap(dst) < count) and resets the buffer.
func (p *preRollBuffer) drain(dst []float32) []float32 {
	if p == nil || p.count == 0 {
		return dst[:0]
	}
	if cap(dst) < p.count {
		dst = make([]float32, p.count)
	} else {
		dst = dst[:p.count]
	}
	start := (p.head - p.count + len(p.buf)) % len(p.buf)
	first := min(p.count, len(p.buf)-start)
	copy(dst[:first], p.buf[start:start+first])
	if p.count > first {
		copy(dst[first:], p.buf[:p.count-first])
	}
	p.head = 0
	p.count = 0
	return dst
}

func (p *preRollBuffer) reset() {
	if p == nil {
		return
	}
	p.head = 0
	p.count = 0
}
