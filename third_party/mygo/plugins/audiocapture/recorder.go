package audiocapture

import (
	"context"
	"errors"
	"io"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/audio"
)

const (
	defaultFrameDuration  = 20 * time.Millisecond
	minFrameDuration      = 5 * time.Millisecond
	maxFrameDuration      = 200 * time.Millisecond
	defaultBufferDuration = 2 * time.Second
	maxBufferDuration     = 60 * time.Second
	// Accommodates up to 5 seconds + 200 ms margin at 192 kHz stereo (~7.6 MiB)
	// without silently truncating valid 5-second PreRoll / MinSpeech buffers.
	maxCandSpeechSamples = 192000*2*5 + 192000*2/5
)

// captureRun isolates per-Start ring buffer, wakeups, and terminal status so
// starting a new session never races with readers still draining a prior run.
type captureRun struct {
	ring       *RingBuffer
	ready      chan struct{}
	done       chan struct{}
	stopping   atomic.Bool
	stoppedVAD atomic.Bool

	closeOnce sync.Once
	mu        sync.Mutex
	stream    Stream
	err       error
}

func (cr *captureRun) signalReady() {
	select {
	case cr.ready <- struct{}{}:
	default:
	}
}

func (cr *captureRun) closeStream() {
	cr.closeOnce.Do(func() {
		cr.mu.Lock()
		s := cr.stream
		cr.mu.Unlock()
		if s != nil {
			_ = s.Close()
		}
	})
}

// requestStopAsync triggers stream shutdown without blocking the caller, so
// synchronous capture callbacks can never deadlock even if Stream.Close blocks.
func (cr *captureRun) requestStopAsync() {
	if cr.stopping.Swap(true) {
		return
	}
	go cr.closeStream()
}

// Recorder manages an audio capture session with real-time resampling,
// metering, optional high-pass filtering, smooth gain/mute control, VAD,
// rolling waveform peaks, and both push (OnSamples) and pull (ReadFloat32 /
// ReadPCM16) consumption.
//
// Every method on Recorder is safe to call from any goroutine.
type Recorder struct {
	opts      Options
	format    Format
	backend   Backend
	bufFrames int

	mu           sync.Mutex
	state        State
	starting     bool
	cancelStart  bool
	startDone    chan struct{}
	startWaiters atomic.Int32
	cur          *captureRun

	// Lock-free hot-path controls & metering.
	gainBits    atomic.Uint32 // math.Float32bits(gain)
	muted       atomic.Bool
	paused      atomic.Bool
	levelPacked atomic.Uint64 // low 32: peak bits, high 32: rms bits
	speaking    atomic.Bool
	totalFrames atomic.Uint64

	// Optional rolling waveform ring.
	waveform *waveformRing

	// Context-cancelable semaphore serializing ReadFloat32 and ReadPCM16 so a
	// canceled reader never waits indefinitely behind another blocked reader.
	readSem    chan struct{}
	pcmScratch []float32
}

// Open creates a new [Recorder] configured by opts in [StateIdle]. Call Start
// to open the hardware device and begin capturing, and Close when finished.
func Open(opts Options) (*Recorder, error) {
	f, err := opts.Format.normalize()
	if err != nil {
		return nil, err
	}
	if opts.FrameDuration <= 0 {
		opts.FrameDuration = defaultFrameDuration
	}
	if opts.FrameDuration < minFrameDuration {
		opts.FrameDuration = minFrameDuration
	}
	if opts.FrameDuration > maxFrameDuration {
		opts.FrameDuration = maxFrameDuration
	}
	if opts.BufferDuration <= 0 {
		opts.BufferDuration = defaultBufferDuration
	}
	if opts.BufferDuration > maxBufferDuration {
		opts.BufferDuration = maxBufferDuration
	}
	if opts.Gain <= 0 {
		opts.Gain = 1.0
	}
	if opts.VAD != nil {
		v := opts.VAD.normalized()
		opts.VAD = &v
	}
	backend := opts.Backend
	if backend == nil {
		backend = defaultBackend()
	}

	minBufDur := opts.BufferDuration
	if opts.VAD != nil && opts.VAD.TrimSilence {
		// Ensure the ring buffer can absorb a full PreRoll + MinSpeech burst
		// emitted on speech onset without dropping samples.
		burst := opts.VAD.PreRoll + opts.VAD.MinSpeech + time.Second
		if burst > minBufDur {
			minBufDur = min(burst, maxBufferDuration)
		}
	}
	bufFrames := max(f.FramesForDuration(minBufDur), f.FramesForDuration(opts.FrameDuration)*4)
	r := &Recorder{
		opts:      opts,
		format:    f,
		backend:   backend,
		bufFrames: bufFrames,
		state:     StateIdle,
		readSem:   make(chan struct{}, 1),
	}
	r.gainBits.Store(math.Float32bits(opts.Gain))
	r.muted.Store(opts.Muted)
	if opts.WaveformBins > 0 {
		r.waveform = newWaveformRing(opts.WaveformBins)
	}
	return r, nil
}

// FrameDuration returns the normalized chunk duration used by the recorder.
func (r *Recorder) FrameDuration() time.Duration { return r.opts.FrameDuration }

// Start opens the audio input stream and begins capturing. Calling Start again
// after Stop begins a fresh capture session. Start does not hold internal locks
// while waiting for hardware or OS permission prompts.
func (r *Recorder) Start() error {
	r.mu.Lock()
	if r.state == StateClosed {
		r.mu.Unlock()
		return ErrClosed
	}
	if r.starting || r.state == StateRecording || r.state == StatePaused {
		r.mu.Unlock()
		return ErrAlreadyStarted
	}
	startDone := make(chan struct{})
	r.starting = true
	r.cancelStart = false
	r.startDone = startDone
	r.mu.Unlock()

	req := StreamRequest{
		DeviceID:      r.opts.DeviceID,
		BuiltInMic:    r.opts.BuiltInMic,
		SystemAudio:   r.opts.SystemAudio,
		ExcludePIDs:   append([]int(nil), r.opts.ExcludePIDs...),
		Format:        r.format,
		FrameDuration: r.opts.FrameDuration,
	}
	stream, err := r.backend.Open(req)

	r.mu.Lock()
	canceled := r.cancelStart || r.state == StateClosed
	closed := r.state == StateClosed
	if err != nil {
		r.starting = false
		r.cancelStart = false
		r.startDone = nil
		close(startDone)
		r.mu.Unlock()
		return err
	}
	if canceled {
		// Keep r.starting=true and r.startDone live while stream.Close() runs
		// so concurrent Stop(), Close(), and new Start() callers wait until the
		// late stream is fully released.
		r.mu.Unlock()
		_ = stream.Close()
		r.mu.Lock()
		closed = closed || r.state == StateClosed
		r.starting = false
		r.cancelStart = false
		r.startDone = nil
		close(startDone)
		r.mu.Unlock()
		if closed {
			return ErrClosed
		}
		return context.Canceled
	}

	cr := &captureRun{
		ring:   NewRingBuffer(r.bufFrames * r.format.Channels),
		ready:  make(chan struct{}, 1),
		done:   make(chan struct{}),
		stream: stream,
	}
	r.totalFrames.Store(0)
	r.speaking.Store(false)
	r.levelPacked.Store(0)
	r.paused.Store(false)
	if r.waveform != nil {
		r.waveform.reset()
	}
	r.cur = cr
	r.state = StateRecording
	r.starting = false
	r.cancelStart = false
	r.startDone = nil
	close(startDone)
	r.mu.Unlock()

	go r.run(cr, stream)
	return nil
}

// Pause temporarily pauses audio emission and duration accumulation without
// closing the hardware device. Call Resume to continue.
func (r *Recorder) Pause() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.state == StateClosed {
		return ErrClosed
	}
	if r.state != StateRecording {
		return ErrNotRecording
	}
	r.paused.Store(true)
	r.state = StatePaused
	return nil
}

// Resume resumes a paused recording session.
func (r *Recorder) Resume() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.state == StateClosed {
		return ErrClosed
	}
	if r.state != StatePaused {
		return ErrNotRecording
	}
	r.paused.Store(false)
	r.state = StateRecording
	return nil
}

// RequestStop asynchronously requests that any active or in-flight capture
// session stop without blocking the caller. Safe to call from synchronous
// callbacks (OnSamples, OnLevel, OnSpeechStart, OnSpeechEnd) without deadlocking.
func (r *Recorder) RequestStop() {
	r.mu.Lock()
	if r.starting {
		r.cancelStart = true
	}
	cr := r.cur
	r.mu.Unlock()
	if cr != nil {
		cr.requestStopAsync()
	}
}

// closeAsync marks the recorder closed immediately without blocking the caller
// and asynchronously stops any active or in-flight stream. Any subsequent
// Start() immediately returns ErrClosed.
func (r *Recorder) closeAsync() {
	r.mu.Lock()
	r.state = StateClosed
	if r.starting {
		r.cancelStart = true
	}
	cr := r.cur
	r.mu.Unlock()
	if cr != nil {
		cr.requestStopAsync()
	}
}

// Stop stops any active or in-flight capture session, closes the underlying
// hardware stream, and waits for the capture goroutine to exit. Samples already
// buffered in the ring buffer remain readable via ReadFloat32 / ReadPCM16 until
// drained. Do not call Stop from inside synchronous callbacks; use RequestStop.
func (r *Recorder) Stop() error {
	r.mu.Lock()
	if r.starting {
		r.cancelStart = true
	}
	startDone := r.startDone
	cr := r.cur
	r.mu.Unlock()

	if startDone != nil {
		r.startWaiters.Add(1)
		<-startDone
		r.startWaiters.Add(-1)
		// Re-check r.cur in case Start published a run right before seeing cancelStart.
		r.mu.Lock()
		cr = r.cur
		r.mu.Unlock()
	}
	if cr == nil {
		return nil
	}
	cr.stopping.Store(true)
	cr.closeStream()
	<-cr.done
	return nil
}

// Close reserves the closed state immediately (preventing any concurrent Start
// from opening a new stream), cancels any in-flight startup, stops any active
// capture, and waits for cleanup.
func (r *Recorder) Close() error {
	r.mu.Lock()
	r.state = StateClosed
	if r.starting {
		r.cancelStart = true
	}
	startDone := r.startDone
	cr := r.cur
	r.mu.Unlock()

	if startDone != nil {
		r.startWaiters.Add(1)
		<-startDone
		r.startWaiters.Add(-1)
		r.mu.Lock()
		cr = r.cur
		r.mu.Unlock()
	}
	if cr != nil {
		cr.stopping.Store(true)
		cr.closeStream()
		<-cr.done
		cr.signalReady()
	}
	return nil
}

// State returns the current lifecycle state of the Recorder.
func (r *Recorder) State() State {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state
}

// Format returns the Recorder's output audio format.
func (r *Recorder) Format() Format { return r.format }

// Duration returns the active recorded duration (excluding paused time).
func (r *Recorder) Duration() time.Duration {
	return r.format.DurationForFrames(int64(r.totalFrames.Load()))
}

// DroppedFrames returns the number of frames dropped in the current/last run
// due to consumer backpressure.
func (r *Recorder) DroppedFrames() uint64 {
	r.mu.Lock()
	cr := r.cur
	r.mu.Unlock()
	if cr == nil {
		return 0
	}
	return cr.ring.Dropped() / uint64(r.format.Channels)
}

// Speaking reports whether VAD currently detects speech.
func (r *Recorder) Speaking() bool { return r.speaking.Load() }

// StoppedBySilence reports whether the last session stopped because
// VADOptions.SilenceTimeout elapsed.
func (r *Recorder) StoppedBySilence() bool {
	r.mu.Lock()
	cr := r.cur
	r.mu.Unlock()
	return cr != nil && cr.stoppedVAD.Load()
}

// Err returns any fatal stream error that ended the last session.
func (r *Recorder) Err() error {
	r.mu.Lock()
	cr := r.cur
	r.mu.Unlock()
	if cr == nil {
		return nil
	}
	cr.mu.Lock()
	defer cr.mu.Unlock()
	return cr.err
}

// SetGain sets the linear gain multiplier (clamped to >= 0), smoothly ramped
// over 5 ms to prevent clicks. Returns r for chaining.
func (r *Recorder) SetGain(gain float32) *Recorder {
	if gain < 0 || gain != gain {
		gain = 0
	}
	r.gainBits.Store(math.Float32bits(gain))
	return r
}

// Gain returns the current linear gain multiplier.
func (r *Recorder) Gain() float32 {
	return math.Float32frombits(r.gainBits.Load())
}

// SetMuted mutes or unmutes captured audio with a smooth 5 ms ramp. Returns r
// for chaining.
func (r *Recorder) SetMuted(muted bool) *Recorder {
	r.muted.Store(muted)
	return r
}

// Muted reports whether capture is currently muted.
func (r *Recorder) Muted() bool { return r.muted.Load() }

// Level returns the most recent chunk's peak, RMS, dBFS, and clipping info.
// Lock-free and zero-allocation: safe to poll at 60 fps from a UI loop.
func (r *Recorder) Level() Level {
	packed := r.levelPacked.Load()
	peak := math.Float32frombits(uint32(packed))
	rms := math.Float32frombits(uint32(packed >> 32))
	return Level{
		Peak:    peak,
		RMS:     rms,
		PeakDB:  linearToDB(peak),
		RMSDB:   linearToDB(rms),
		Clipped: peak >= 0.999,
	}
}

// Peaks copies the rolling live waveform peaks (enabled via Options.WaveformBins)
// in chronological order into dst and returns the populated slice.
func (r *Recorder) Peaks(dst []audio.Peak) []audio.Peak {
	if r.waveform == nil {
		return dst[:0]
	}
	return r.waveform.snapshot(dst)
}

func (r *Recorder) acquireRead(ctx context.Context) error {
	select {
	case r.readSem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Recorder) releaseRead() {
	<-r.readSem
}

// ReadFloat32 reads interleaved float32 samples from the active capture ring
// buffer into dst (always a whole number of frames). It is safe to call from
// any goroutine; concurrent readers are serialized and respect ctx cancellation
// even while waiting to acquire the read turn.
func (r *Recorder) ReadFloat32(ctx context.Context, dst []float32) (int, error) {
	if err := r.acquireRead(ctx); err != nil {
		return 0, err
	}
	defer r.releaseRead()
	return r.readFloat32Locked(ctx, dst)
}

func (r *Recorder) readFloat32Locked(ctx context.Context, dst []float32) (int, error) {
	ch := r.format.Channels
	dst = dst[:len(dst)/ch*ch]
	if len(dst) == 0 {
		return 0, nil
	}
	r.mu.Lock()
	cr := r.cur
	r.mu.Unlock()
	if cr == nil {
		return 0, io.EOF
	}
	for {
		if n := cr.ring.Read(dst); n > 0 {
			return n, nil
		}
		select {
		case <-cr.done:
			if n := cr.ring.Read(dst); n > 0 {
				return n, nil
			}
			cr.mu.Lock()
			err := cr.err
			cr.mu.Unlock()
			if err != nil {
				return 0, err
			}
			return 0, io.EOF
		default:
		}
		select {
		case <-cr.ready:
		case <-cr.done:
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
}

// ReadPCM16 reads little-endian signed 16-bit PCM bytes directly from the
// capture ring buffer into dst (always a whole number of frames). Ideal for
// feeding speech-to-text APIs, WebSockets, or encoders.
func (r *Recorder) ReadPCM16(ctx context.Context, dst []byte) (int, error) {
	frameBytes := r.format.Channels * 2
	maxFrames := len(dst) / frameBytes
	if maxFrames == 0 {
		return 0, nil
	}
	if err := r.acquireRead(ctx); err != nil {
		return 0, err
	}
	defer r.releaseRead()

	need := maxFrames * r.format.Channels
	if cap(r.pcmScratch) < need {
		r.pcmScratch = make([]float32, need)
	}
	n, err := r.readFloat32Locked(ctx, r.pcmScratch[:need])
	if n == 0 {
		return 0, err
	}
	written := Float32ToPCM16(dst, r.pcmScratch[:n])
	return written, err
}

// PCM16Reader returns an io.Reader streaming little-endian signed 16-bit PCM
// bytes until ctx is canceled or recording stops. It retains leftover bytes
// when callers read with buffers smaller than a single audio frame.
func (r *Recorder) PCM16Reader(ctx context.Context) io.Reader {
	return &pcm16Reader{r: r, ctx: ctx}
}

type pcm16Reader struct {
	r    *Recorder
	ctx  context.Context
	mu   sync.Mutex
	rem  [4]byte
	nRem int
}

func (p *pcm16Reader) Read(dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.nRem > 0 {
		n := copy(dst, p.rem[:p.nRem])
		copy(p.rem[:], p.rem[n:p.nRem])
		p.nRem -= n
		return n, nil
	}
	frameBytes := p.r.format.Channels * 2
	if len(dst) >= frameBytes {
		return p.r.ReadPCM16(p.ctx, dst)
	}
	var frame [4]byte
	n, err := p.r.ReadPCM16(p.ctx, frame[:frameBytes])
	if n == 0 {
		return 0, err
	}
	copied := copy(dst, frame[:n])
	if copied < n {
		p.nRem = copy(p.rem[:], frame[copied:n])
	}
	return copied, nil
}

func (r *Recorder) run(cr *captureRun, stream Stream) {
	defer func() {
		cr.closeStream()
		r.mu.Lock()
		r.speaking.Store(false) // before StateIdle lets Start begin another run
		if r.cur == cr && r.state != StateClosed {
			r.state = StateIdle
		}
		r.mu.Unlock()
		close(cr.done)
		cr.signalReady()
	}()

	srcFmt := stream.Format()
	dstFmt := r.format

	needResample := srcFmt.SampleRate != dstFmt.SampleRate || srcFmt.Channels != dstFmt.Channels
	var resampler *Resampler
	if needResample {
		resampler = NewResampler(srcFmt, dstFmt)
	}

	rawFrames := max(1, srcFmt.FramesForDuration(r.opts.FrameDuration))
	rawBuf := make([]float32, rawFrames*srcFmt.Channels)

	var outBuf []float32
	if needResample {
		outBuf = make([]float32, resampler.MaxOutputSamples(len(rawBuf))+dstFmt.Channels*32)
	}

	var hp *highPassFilter
	if r.opts.HighPass {
		hp = newHighPassFilter(dstFmt.SampleRate, dstFmt.Channels, 80)
	}

	initialGain := r.Gain()
	if r.Muted() {
		initialGain = 0
	}
	ramp := newGainRamp(dstFmt.SampleRate, dstFmt.Channels, initialGain)

	var vad *VAD
	var preRoll *preRollBuffer
	var preRollBuf []float32
	var candSpeech []float32
	trimSilence := false
	if r.opts.VAD != nil {
		vad = NewVAD(*r.opts.VAD)
		trimSilence = r.opts.VAD.TrimSilence
		if trimSilence {
			if r.opts.VAD.PreRoll > 0 {
				preSamples := min(dstFmt.FramesForDuration(r.opts.VAD.PreRoll)*dstFmt.Channels, maxCandSpeechSamples)
				preRoll = newPreRollBuffer(preSamples)
				preRollBuf = make([]float32, preSamples)
			}
			candCap := (dstFmt.FramesForDuration(r.opts.VAD.MinSpeech) + dstFmt.FramesForDuration(r.opts.FrameDuration)*2) * dstFmt.Channels
			candCap = min(max(candCap, dstFmt.Channels*64), maxCandSpeechSamples)
			candSpeech = make([]float32, 0, candCap)
		}
	}

	emit := func(samples []float32, lvl Level, ts time.Time, speaking bool) {
		frames := len(samples) / dstFmt.Channels
		if frames == 0 {
			return
		}
		prevFrames := r.totalFrames.Add(uint64(frames)) - uint64(frames)
		cr.ring.WriteAligned(samples, dstFmt.Channels)
		cr.signalReady()

		if r.opts.OnLevel != nil {
			r.opts.OnLevel(lvl)
		}
		if r.opts.OnSamples != nil {
			r.opts.OnSamples(samples, FrameInfo{
				Frames:    frames,
				Format:    dstFmt,
				Position:  dstFmt.DurationForFrames(int64(prevFrames)),
				Timestamp: ts,
				Level:     lvl,
				Speaking:  speaking,
			})
		}
	}

	var processChunk func(chunk []float32, ts time.Time, allowTimeout bool) bool
	flushResampler := func() {
		if !needResample {
			return
		}
		needCap := resampler.MaxOutputSamples(0)
		if cap(outBuf) < needCap {
			outBuf = make([]float32, needCap)
		}
		if m := resampler.Flush(outBuf[:cap(outBuf)]); m > 0 {
			processChunk(outBuf[:m], time.Now(), false)
		}
	}

	processChunk = func(chunk []float32, ts time.Time, allowTimeout bool) bool {
		if len(chunk) == 0 {
			return true
		}
		if hp != nil {
			hp.process(chunk)
		}
		targetGain := r.Gain()
		if r.Muted() {
			targetGain = 0
		}
		ramp.apply(chunk, targetGain)

		lvl := ComputeLevel(chunk)
		packed := uint64(math.Float32bits(lvl.Peak)) | (uint64(math.Float32bits(lvl.RMS)) << 32)
		r.levelPacked.Store(packed)

		if r.waveform != nil {
			r.waveform.push(chunk)
		}

		if vad == nil {
			emit(chunk, lvl, ts, false)
			return true
		}

		chunkDur := dstFmt.DurationForFrames(int64(len(chunk) / dstFmt.Channels))
		ev := vad.Process(lvl, chunkDur)
		speaking := vad.Speaking()
		r.speaking.Store(speaking)
		pos := r.Duration()

		switch ev {
		case VADSpeechStart:
			if r.opts.OnSpeechStart != nil {
				r.opts.OnSpeechStart(pos)
			}
			if trimSilence {
				if preRoll != nil {
					flushed := preRoll.drain(preRollBuf)
					if len(flushed) > 0 {
						emit(flushed, ComputeLevel(flushed), ts, true)
					}
				}
				if len(candSpeech) > 0 {
					emit(candSpeech, ComputeLevel(candSpeech), ts, true)
					candSpeech = candSpeech[:0]
				}
			}
		case VADSpeechEnd:
			if r.opts.OnSpeechEnd != nil {
				r.opts.OnSpeechEnd(pos, vad.LastSpeechDuration())
			}
		case VADSilenceTimeout:
			if allowTimeout {
				// Emit the triggering chunk first when not trimming silence so
				// flushing the FIR tail never splices across a missing chunk.
				if !trimSilence {
					emit(chunk, lvl, ts, speaking)
					flushResampler()
				}
				cr.stoppedVAD.Store(true)
				if r.opts.OnSilenceTimeout != nil {
					r.opts.OnSilenceTimeout(r.Duration())
				}
				return false
			}
		}

		if !trimSilence || speaking {
			emit(chunk, lvl, ts, speaking)
		} else if vad.CandidateSpeech() {
			if len(candSpeech)+len(chunk) <= maxCandSpeechSamples {
				candSpeech = append(candSpeech, chunk...)
			}
		} else {
			if len(candSpeech) > 0 {
				if preRoll != nil {
					preRoll.push(candSpeech)
				}
				candSpeech = candSpeech[:0]
			}
			if preRoll != nil {
				preRoll.push(chunk)
			}
		}
		return true
	}

	sawUnpausedAudio := false
	for {
		n, err := stream.Read(rawBuf)
		if n > 0 {
			n -= n % srcFmt.Channels
		}
		if n > 0 && !r.paused.Load() {
			sawUnpausedAudio = true
			ts := time.Now()
			var chunk []float32
			if needResample {
				needCap := resampler.MaxOutputSamples(n)
				if cap(outBuf) < needCap {
					outBuf = make([]float32, needCap)
				}
				m := resampler.Process(outBuf[:cap(outBuf)], rawBuf[:n])
				chunk = outBuf[:m]
			} else {
				chunk = rawBuf[:n]
			}
			if !processChunk(chunk, ts, true) {
				return
			}
		}

		if err != nil {
			// Flush delayed FIR tail frames on clean stop / EOF (including stop-while-paused
			// if audio was captured before pausing).
			if sawUnpausedAudio && (cr.stopping.Load() || errors.Is(err, io.EOF)) {
				flushResampler()
			}
			if cr.stopping.Load() || errors.Is(err, io.EOF) {
				return
			}
			cr.mu.Lock()
			cr.err = err
			cr.mu.Unlock()
			if r.opts.OnError != nil {
				r.opts.OnError(err)
			}
			return
		}
	}
}
