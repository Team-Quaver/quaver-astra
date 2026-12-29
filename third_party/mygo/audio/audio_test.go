package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/internal/wait"
)

// setup mixes by hand, with nothing playing.
func setup(t *testing.T) {
	t.Helper()
	mu.Lock()
	testMode = true
	for _, v := range voices {
		v.active = false
	}
	voices = nil
	volume = 1
	held, unheard = 0, 0
	mu.Unlock()
}

// hold makes the output hold n frames ahead of what is heard, as a device
// that just opened.
func hold(n int64) {
	mu.Lock()
	defer mu.Unlock()
	held, unheard = n, 0
}

// render mixes n frames.
func render(n int) []float32 {
	out := make([]float32, n*channels)
	for i := 0; i < n; i += 256 {
		mix(out[i*channels : min(n, i+256)*channels])
	}
	return out
}

func near(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-4 }

func ramp(n int) []float32 {
	s := make([]float32, n)
	for i := range s {
		s[i] = float32(i%100) / 200
	}
	return s
}

func TestSoundPlaysAsDecoded(t *testing.T) {
	setup(t)
	samples := ramp(1000)
	p := NewSound(sampleRate, 1, samples).Play()
	out := render(1200)
	for i, s := range samples {
		if !near(out[2*i], s) || !near(out[2*i+1], s) {
			t.Fatalf("frame %d = %v %v, want %v", i, out[2*i], out[2*i+1], s)
		}
	}
	for i := 1000; i < 1200; i++ {
		if out[2*i] != 0 {
			t.Fatalf("frame %d after the end = %v", i, out[2*i])
		}
	}
	if p.Playing() {
		t.Error("still playing after its end")
	}
	if got := p.Position(); got != p.Duration() {
		t.Errorf("Position = %v at the end, want %v", got, p.Duration())
	}
	if len(voices) != 0 {
		t.Errorf("%d voices left", len(voices))
	}
}

func TestStereoKeepsChannels(t *testing.T) {
	setup(t)
	NewSound(sampleRate, 2, []float32{0.1, 0.2, 0.3, 0.4}).Play()
	out := render(4)
	if !near(out[0], 0.1) || !near(out[1], 0.2) || !near(out[2], 0.3) || !near(out[3], 0.4) {
		t.Errorf("out = %v", out)
	}
}

func TestPlayAgainAfterEnd(t *testing.T) {
	setup(t)
	p := NewSound(sampleRate, 1, ramp(100)).Play()
	render(200)
	p.Play()
	if !p.Playing() {
		t.Fatal("Play at the end did not start again")
	}
	out := render(100)
	if !near(out[2*50], 0.25) {
		t.Errorf("frame 50 = %v, want 0.25", out[2*50])
	}
}

func TestOnEnd(t *testing.T) {
	setup(t)
	p := NewSound(sampleRate, 1, ramp(100)).NewPlayer()
	ended := make(chan struct{}, 4)
	off := p.OnEnd(func() { ended <- struct{}{} })
	p.Play()
	render(200)
	wait.For(t, "the end", ended)
	render(200) // ended once
	p.Play()
	render(50)
	p.Pause()
	render(200) // paused, not at the end
	p.Seek(0)
	off()
	p.Play()
	render(200)
	if n := len(ended); n != 0 {
		t.Errorf("%d more ends, want 0", n)
	}

	loop := NewSound(sampleRate, 1, ramp(100)).NewPlayer().SetLoop(true)
	loop.OnEnd(func() { ended <- struct{}{} })
	loop.Play()
	render(350)
	loop.Stop()
	render(200)
	if n := len(ended); n != 0 {
		t.Errorf("a loop or a stopped player ended %d times", n)
	}
}

func TestSoundsOverlap(t *testing.T) {
	setup(t)
	s := NewSound(sampleRate, 1, []float32{0.25, 0.25, 0.25, 0.25})
	s.Play()
	s.Play()
	out := render(2)
	if !near(out[0], 0.5) {
		t.Errorf("two players mix to %v, want 0.5", out[0])
	}
}

func TestClipping(t *testing.T) {
	setup(t)
	s := NewSound(sampleRate, 1, []float32{0.8, 0.8})
	s.Play()
	s.Play()
	if out := render(1); out[0] != 1 {
		t.Errorf("out = %v, want clipped to 1", out[0])
	}
}

func TestLoop(t *testing.T) {
	setup(t)
	samples := ramp(100)
	p := NewSound(sampleRate, 1, samples).NewPlayer().SetLoop(true)
	p.Play()
	out := render(350)
	for i := range 350 {
		if want := samples[i%100]; !near(out[2*i], want) {
			t.Fatalf("frame %d = %v, want %v", i, out[2*i], want)
		}
	}
	if !p.Playing() {
		t.Error("a loop stopped")
	}
	if got, want := p.Position(), frames(50, sampleRate); got != want {
		t.Errorf("Position = %v, want %v", got, want)
	}
}

func TestPauseFadesOutAndResumes(t *testing.T) {
	setup(t)
	samples := make([]float32, 10000)
	for i := range samples {
		samples[i] = 0.5
	}
	p := NewSound(sampleRate, 1, samples).Play()
	render(1000)
	p.Pause()
	if p.Playing() {
		t.Error("Playing after Pause")
	}
	out := render(rampFrames + 10)
	if !(out[0] > 0.45 && out[2*(rampFrames/2)] < 0.3 && out[2*(rampFrames/2)] > 0.2) {
		t.Errorf("fade out = %v, %v", out[0], out[2*(rampFrames/2)])
	}
	if out[2*(rampFrames+5)] != 0 || len(voices) != 0 {
		t.Errorf("after the fade: %v, %d voices", out[2*(rampFrames+5)], len(voices))
	}
	at := p.Position()
	render(500)
	if p.Position() != at {
		t.Error("a paused player moved")
	}
	p.Play()
	out = render(rampFrames + 10)
	if !(out[0] < 0.05 && near(out[2*(rampFrames+5)], 0.5)) {
		t.Errorf("fade in = %v … %v", out[0], out[2*(rampFrames+5)])
	}
}

func TestVolumeRamps(t *testing.T) {
	setup(t)
	samples := make([]float32, 10000)
	for i := range samples {
		samples[i] = 0.5
	}
	p := NewSound(sampleRate, 1, samples).Play()
	render(10)
	p.SetVolume(0.5)
	out := render(rampFrames * 2)
	if !(out[0] > 0.45 && near(out[2*(rampFrames+10)], 0.25)) {
		t.Errorf("volume ramp = %v … %v", out[0], out[2*(rampFrames+10)])
	}
	SetVolume(0)
	out = render(rampFrames * 2)
	if out[2*(rampFrames+10)] != 0 {
		t.Errorf("master volume 0 = %v", out[2*(rampFrames+10)])
	}
}

func TestPan(t *testing.T) {
	setup(t)
	mono := NewSound(sampleRate, 1, []float32{0.5, 0.5, 0.5})
	mono.NewPlayer().SetPan(-1).Play()
	out := render(2)
	if !near(out[0], 0.5*math.Sqrt2) || !near(out[1], 0) {
		t.Errorf("mono panned left = %v %v", out[0], out[1])
	}
	setup(t)
	stereo := NewSound(sampleRate, 2, []float32{0.2, 0.4, 0.2, 0.4})
	stereo.NewPlayer().SetPan(1).Play()
	out = render(1)
	if !near(out[0], 0) || !near(out[1], 0.6) {
		t.Errorf("stereo panned right = %v %v", out[0], out[1])
	}
}

func TestSpeed(t *testing.T) {
	setup(t)
	p := NewSound(sampleRate, 1, ramp(1000)).NewPlayer().SetSpeed(2)
	p.Play()
	out := render(100)
	if !near(out[2*10], ramp(1000)[20]) {
		t.Errorf("frame 10 at speed 2 = %v, want %v", out[2*10], ramp(1000)[20])
	}
	if got, want := p.Position(), frames(200, sampleRate); got != want {
		t.Errorf("Position = %v, want %v", got, want)
	}
}

func TestResamples(t *testing.T) {
	setup(t)
	// A 1 kHz sine at 24 kHz plays at 1 kHz.
	const rate = 24000
	samples := make([]float32, rate/10)
	for i := range samples {
		samples[i] = float32(math.Sin(2 * math.Pi * 1000 * float64(i) / rate))
	}
	p := NewSound(rate, 1, samples).Play()
	out := render(sampleRate / 20)
	for i := 100; i < sampleRate/20; i++ {
		want := math.Sin(2 * math.Pi * 1000 * float64(i) / sampleRate)
		if math.Abs(float64(out[2*i])-want) > 0.01 {
			t.Fatalf("frame %d = %v, want %v", i, out[2*i], want)
		}
	}
	if got, want := p.Position(), 50*time.Millisecond; got != want {
		t.Errorf("Position = %v, want %v", got, want)
	}
}

func TestSeek(t *testing.T) {
	setup(t)
	samples := ramp(48000)
	p := NewSound(sampleRate, 1, samples).NewPlayer()
	p.Seek(500 * time.Millisecond)
	if got := p.Position(); got != 500*time.Millisecond {
		t.Errorf("Position = %v after Seek", got)
	}
	p.Play()
	out := render(rampFrames + 20)
	if i := rampFrames + 10; !near(out[2*i], samples[24000+i]) {
		t.Errorf("frame %d after seeking = %v, want %v", i, out[2*i], samples[24000+i])
	}
	p.Stop()
	if p.Playing() || p.Position() != 0 {
		t.Errorf("after Stop: playing %v at %v", p.Playing(), p.Position())
	}
}

// Seeking while playing ramps the discontinuity instead of stepping from the
// old signal to the new one in one sample.
func TestSeekRampsDiscontinuity(t *testing.T) {
	setup(t)
	samples := make([]float32, 2*sampleRate)
	for i := range samples {
		if i >= sampleRate {
			samples[i] = -0.8
		} else {
			samples[i] = 0.8
		}
	}
	p := NewSound(sampleRate, 1, samples).Play()
	before := render(1000)
	p.Seek(time.Second)
	out := render(rampFrames + 20)
	wantJump := 2 / float64(rampFrames)
	if jump := math.Abs(float64(out[0] - before[len(before)-channels])); jump > wantJump+1e-4 {
		t.Fatalf("seek boundary jump = %v, want <= %v", jump, wantJump)
	}
	for i := 1; i < len(out)/channels; i++ {
		jump := math.Abs(float64(out[i*channels] - out[(i-1)*channels]))
		if jump > wantJump+1e-4 {
			t.Fatalf("frame %d jump = %v, want <= %v", i, jump, wantJump)
		}
	}
	if got := out[(rampFrames+10)*channels]; !near(got, -0.8) {
		t.Fatalf("frame %d after seeking = %v, want -0.8", rampFrames+10, got)
	}
}

// A pause during a seek ramp keeps the output step bounded while fading out.
func TestSeekRampContinuesAfterPause(t *testing.T) {
	setup(t)
	samples := make([]float32, 2*sampleRate)
	for i := range samples {
		if i >= sampleRate {
			samples[i] = -0.8
		} else {
			samples[i] = 0.8
		}
	}
	p := NewSound(sampleRate, 1, samples).Play()
	before := render(1000)
	p.Seek(time.Second)
	first := render(rampFrames / 2)
	p.Pause()
	after := render(rampFrames)
	maxJump := 2 / float64(rampFrames)
	if jump := math.Abs(float64(first[0] - before[len(before)-channels])); jump > maxJump+1e-4 {
		t.Fatalf("seek boundary jump = %v, want <= %v", jump, maxJump)
	}
	if jump := math.Abs(float64(after[0] - first[len(first)-channels])); jump > maxJump+1e-4 {
		t.Fatalf("pause boundary jump = %v, want <= %v", jump, maxJump)
	}
	for i := 1; i < len(after)/channels; i++ {
		jump := math.Abs(float64(after[i*channels] - after[(i-1)*channels]))
		if jump > maxJump+1e-4 {
			t.Fatalf("frame %d jump = %v, want <= %v", i, jump, maxJump)
		}
	}
}

// Seeking and resuming before a paused voice becomes inactive keeps its output continuous.
func TestSeekRampAfterPauseAndPlay(t *testing.T) {
	setup(t)
	samples := make([]float32, 2*sampleRate)
	for i := range samples {
		if i >= sampleRate {
			samples[i] = -0.8
		} else {
			samples[i] = 0.8
		}
	}
	p := NewSound(sampleRate, 1, samples).Play()
	before := render(1000)
	p.Pause()
	p.Seek(time.Second)
	p.Play()
	out := render(rampFrames + 20)
	maxJump := 2 / float64(rampFrames)
	if jump := math.Abs(float64(out[0] - before[len(before)-channels])); jump > maxJump+1e-4 {
		t.Fatalf("pause-seek-play boundary jump = %v, want <= %v", jump, maxJump)
	}
	for i := 1; i < len(out)/channels; i++ {
		jump := math.Abs(float64(out[i*channels] - out[(i-1)*channels]))
		if jump > maxJump+1e-4 {
			t.Fatalf("frame %d jump = %v, want <= %v", i, jump, maxJump)
		}
	}
}

// A second seek during an existing seek ramp starts from the current blended output.
func TestBackToBackSeekRamps(t *testing.T) {
	setup(t)
	samples := make([]float32, 2*sampleRate)
	for i := range samples {
		if i >= sampleRate {
			samples[i] = -0.8
		} else {
			samples[i] = 0.8
		}
	}
	p := NewSound(sampleRate, 1, samples).Play()
	before := render(1000)
	p.Seek(time.Second)
	first := render(rampFrames / 2)
	p.Seek(0)
	second := render(rampFrames)
	maxJump := 2 / float64(rampFrames)
	if jump := math.Abs(float64(first[0] - before[len(before)-channels])); jump > maxJump+1e-4 {
		t.Fatalf("first seek boundary jump = %v, want <= %v", jump, maxJump)
	}
	if jump := math.Abs(float64(second[0] - first[len(first)-channels])); jump > maxJump+1e-4 {
		t.Fatalf("second seek boundary jump = %v, want <= %v", jump, maxJump)
	}
	for i := 1; i < len(second)/channels; i++ {
		jump := math.Abs(float64(second[i*channels] - second[(i-1)*channels]))
		if jump > maxJump+1e-4 {
			t.Fatalf("frame %d jump = %v, want <= %v", i, jump, maxJump)
		}
	}
}

// Seeking an active voice to EOF ramps its last sample to silence before it ends.
func TestSeekToEOFRampsToSilence(t *testing.T) {
	setup(t)
	samples := make([]float32, rampFrames*2)
	for i := range samples {
		samples[i] = 0.8
	}
	p := NewSound(sampleRate, 1, samples).NewPlayer()
	ended := make(chan struct{}, 1)
	p.OnEnd(func() { ended <- struct{}{} })
	p.Play()
	before := render(10)
	p.Seek(p.Duration())
	out := render(rampFrames + 10)
	maxJump := 0.8 / float64(rampFrames)
	if jump := math.Abs(float64(out[0] - before[len(before)-channels])); jump > maxJump+1e-4 {
		t.Fatalf("EOF seek boundary jump = %v, want <= %v", jump, maxJump)
	}
	for i := 1; i < len(out)/channels; i++ {
		jump := math.Abs(float64(out[i*channels] - out[(i-1)*channels]))
		if jump > maxJump+1e-4 {
			t.Fatalf("frame %d jump = %v, want <= %v", i, jump, maxJump)
		}
	}
	if out[2*rampFrames] != 0 || p.Playing() || len(voices) != 0 {
		t.Fatalf("after EOF ramp: sample %v, playing %v, voices %d", out[2*rampFrames], p.Playing(), len(voices))
	}
	wait.For(t, "the end", ended)
}

// A pending streaming seek fades its held sample out when the player pauses.
func TestPauseWhileSeekWaitingFadesOut(t *testing.T) {
	setup(t)
	src := &pendingSeekSource{ready: true}
	p := newPlayer(src, sampleRate, 1, -1)
	p.Play()
	before := render(10)
	src.ready = false
	p.Seek(0)
	p.Pause()
	out := render(rampFrames + 10)
	maxJump := float64(before[len(before)-channels]) / rampFrames
	if jump := math.Abs(float64(out[0] - before[len(before)-channels])); jump > maxJump+1e-4 {
		t.Fatalf("pause boundary jump = %v, want <= %v", jump, maxJump)
	}
	if out[2*(rampFrames+5)] != 0 || len(voices) != 0 {
		t.Fatalf("after pause fade: sample %v, voices %d", out[2*(rampFrames+5)], len(voices))
	}
}

// A stream late after a seek holds no level: the last sample fades out
// over the ramp, the output is silent while it waits, and its samples
// then fade in from silence instead of starting at full level.
func TestSeekWaitingLongFadesOutAndIn(t *testing.T) {
	setup(t)
	src := &pendingSeekSource{ready: true}
	p := newPlayer(src, sampleRate, 1, -1)
	p.Play()
	before := render(10)
	src.ready = false
	p.Seek(0)
	out := render(rampFrames * 3)
	last := float64(before[len(before)-channels])
	maxStep := last/rampFrames + 1e-4
	prev := last
	for f := range rampFrames {
		v := float64(out[f*channels])
		if math.Abs(v-prev) > maxStep {
			t.Fatalf("waiting, frame %d steps from %v to %v", f, prev, v)
		}
		prev = v
	}
	for f := rampFrames; f < rampFrames*3; f++ {
		if out[f*channels] != 0 {
			t.Fatalf("still waiting, frame %d is %v, want silence", f, out[f*channels])
		}
	}
	src.ready = true
	in := render(rampFrames + 10)
	if first := float64(in[0]); first > 0.5/rampFrames*2+1e-4 {
		t.Errorf("the stream's first sample comes in at %v, not fading in", first)
	}
	if end := in[(rampFrames+5)*channels]; math.Abs(float64(end)-0.5) > 1e-3 {
		t.Errorf("after the fade, the stream is at %v, want 0.5", end)
	}
}

func TestClose(t *testing.T) {
	setup(t)
	p := NewSound(sampleRate, 1, ramp(1000)).Play()
	p.Close()
	p.Play()
	if p.Playing() {
		t.Error("a closed player plays")
	}
	render(10)
	if len(voices) != 0 {
		t.Errorf("%d voices after Close", len(voices))
	}
}

// genDecoder generates frames i/1000 of a channel each, with a length.
type genDecoder struct {
	ch     int
	pos    int64
	length int64
	closed atomic.Bool
}

func (d *genDecoder) SampleRate() int { return sampleRate }
func (d *genDecoder) Channels() int   { return d.ch }
func (d *genDecoder) Len() int64      { return d.length }
func (d *genDecoder) Close() error    { d.closed.Store(true); return nil }

func (d *genDecoder) Read(buf []float32) (int, error) {
	n := 0
	for ; n+d.ch <= len(buf) && d.pos < d.length; n += d.ch {
		for c := range d.ch {
			buf[n+c] = float32(d.pos%1000)/1000 + float32(c)
		}
		d.pos++
	}
	if n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

func (d *genDecoder) SetPosition(f int64) error {
	if f > d.length {
		return errors.New("out of range")
	}
	d.pos = f
	return nil
}

func waitDecoded(t *testing.T, p *Player) {
	t.Helper()
	s := p.v.src.(*stream)
	for range 1000 {
		s.mu.Lock()
		n := s.n
		s.mu.Unlock()
		if n > 0 {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("the stream decoded nothing")
}

func TestStream(t *testing.T) {
	setup(t)
	d := &genDecoder{ch: 3, length: 5000}
	p := NewPlayer(d)
	if p.Duration() != frames(5000, sampleRate) {
		t.Errorf("Duration = %v", p.Duration())
	}
	waitDecoded(t, p)
	p.Play()
	out := render(1000)
	for i := range 1000 {
		if l, r := out[2*i], out[2*i+1]; !near(l, float32(i)/1000) || !near(r, float32(i)/1000+1) && r != 1 {
			t.Fatalf("frame %d = %v %v", i, l, r)
		}
	}
	p.Close()
	for range 1000 {
		if d.closed.Load() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Error("Close did not close the decoder")
}

// errorDecoder returns frames up to failAfter, then a decoder error. A
// successful seek can clear that failure and let it reach a clean EOF.
type errorDecoder struct {
	ch            int
	length        int64
	failAfter     int64
	readErr       error
	seekErr       error
	recoverOnSeek bool
	failNextSeek  bool
	seeked        chan struct{}
	pos           int64
}

func (d *errorDecoder) SampleRate() int { return sampleRate }
func (d *errorDecoder) Channels() int   { return d.ch }
func (d *errorDecoder) Len() int64      { return d.length }
func (d *errorDecoder) Close() error    { return nil }

func (d *errorDecoder) Read(buf []float32) (int, error) {
	if d.readErr != nil && d.failAfter >= 0 && d.pos >= d.failAfter {
		return 0, d.readErr
	}
	frames := min(int64(len(buf)/d.ch), d.length-d.pos)
	if frames <= 0 {
		return 0, io.EOF
	}
	for i := range frames {
		for c := range d.ch {
			buf[i*int64(d.ch)+int64(c)] = float32(d.pos+i) / 1000
		}
	}
	d.pos += frames
	return int(frames) * d.ch, nil
}

func (d *errorDecoder) SetPosition(frame int64) error {
	if d.seeked != nil {
		d.seeked <- struct{}{}
	}
	if d.failNextSeek {
		d.failNextSeek = false
		return d.seekErr
	}
	d.pos = frame
	if d.recoverOnSeek {
		d.failAfter = -1
	}
	return nil
}

// A decoder error reaches OnEnd and is available through Player.Err.
func TestPlayerErrOnDecodeFailure(t *testing.T) {
	setup(t)
	decodeErr := errors.New("connection reset")
	d := &errorDecoder{ch: 1, length: 64, failAfter: 32, readErr: decodeErr}
	p := NewPlayer(d)
	endedErr := make(chan error, 1)
	p.OnEnd(func() { endedErr <- p.Err() })
	wait.Until(t, "the decoder error", func() bool { return p.Err() != nil })
	p.Play()
	render(128)
	if got := wait.For(t, "OnEnd after decoder error", endedErr); got != decodeErr {
		t.Errorf("OnEnd Err = %v, want %v", got, decodeErr)
	}
	if got := p.Err(); got != decodeErr {
		t.Errorf("Err = %v, want %v", got, decodeErr)
	}
	p.Close()
	if got := p.Err(); got != decodeErr {
		t.Errorf("Err after Close = %v, want %v", got, decodeErr)
	}
}

// Internal rewinds preserve a decoder error, while an explicit Seek clears it.
func TestPlayerErrOnlyExplicitSeekClears(t *testing.T) {
	setup(t)
	decodeErr := errors.New("temporary read failure")
	d := &errorDecoder{
		ch:            1,
		length:        64,
		failAfter:     32,
		readErr:       decodeErr,
		recoverOnSeek: true,
		seeked:        make(chan struct{}, 3),
	}
	p := NewPlayer(d)
	ended := make(chan struct{}, 1)
	p.OnEnd(func() { ended <- struct{}{} })
	wait.Until(t, "the decoder error", func() bool { return p.Err() == decodeErr })

	p.Play()
	render(128)
	wait.For(t, "the end after the decoder error", ended)
	p.Play()
	wait.For(t, "the internal Play rewind", d.seeked)
	if got := p.Err(); got != decodeErr {
		t.Errorf("Err after Play rewind = %v, want %v", got, decodeErr)
	}

	p.Stop()
	wait.For(t, "the internal Stop rewind", d.seeked)
	if got := p.Err(); got != decodeErr {
		t.Errorf("Err after Stop = %v, want %v", got, decodeErr)
	}

	p.Seek(0)
	wait.For(t, "the explicit Seek", d.seeked)
	wait.Until(t, "the explicit Seek to clear the decoder error", func() bool { return p.Err() == nil })
	p.Close()
}

// A partial read error at a loop boundary keeps the error through the end
// instead of clearing it with an internal loop seek.
func TestPlayerErrOnLoopRangeDecodeFailure(t *testing.T) {
	setup(t)
	decodeErr := errors.New("partial loop read failure")
	d := &loopErrorDecoder{err: decodeErr, ready: make(chan struct{})}
	p := NewPlayer(d).SetLoopRange(frames(16, sampleRate), frames(32, sampleRate))
	close(d.ready)
	endedErr := make(chan error, 1)
	p.OnEnd(func() { endedErr <- p.Err() })
	wait.Until(t, "the loop-range decoder error", func() bool { return p.Err() == decodeErr })
	p.Play()
	render(128)
	if got := wait.For(t, "OnEnd after loop-range decoder error", endedErr); got != decodeErr {
		t.Errorf("OnEnd Err = %v, want %v", got, decodeErr)
	}
	if got := p.Err(); got != decodeErr {
		t.Errorf("Err = %v, want %v", got, decodeErr)
	}
	p.Close()
}

type loopErrorDecoder struct {
	err   error
	pos   int64
	ready chan struct{}
}

func (d *loopErrorDecoder) SampleRate() int { return sampleRate }
func (d *loopErrorDecoder) Channels() int   { return 1 }
func (d *loopErrorDecoder) Len() int64      { return 64 }
func (d *loopErrorDecoder) Close() error    { return nil }

func (d *loopErrorDecoder) Read(buf []float32) (int, error) {
	if d.ready != nil {
		<-d.ready
		d.ready = nil
	}
	if d.err != nil {
		n := min(int64(len(buf)), int64(40)-d.pos)
		for i := range n {
			buf[i] = float32(d.pos + i)
		}
		d.pos += n
		err := d.err
		d.err = nil
		return int(n), err
	}
	return 0, io.EOF
}

func (d *loopErrorDecoder) SetPosition(frame int64) error {
	d.pos = frame
	return nil
}

// Seek errors are reported, and a successful seek clears a previous decoder error.
func TestPlayerErrOnSeekFailureAndRecovery(t *testing.T) {
	setup(t)
	seekErr := errors.New("seek failed")
	d := &errorDecoder{ch: 1, length: 32, failNextSeek: true, seekErr: seekErr}
	p := NewPlayer(d)
	p.Seek(time.Second)
	wait.Until(t, "the seek error", func() bool { return p.Err() != nil })
	if got := p.Err(); got != seekErr {
		t.Errorf("Err after Seek = %v, want %v", got, seekErr)
	}
	p.Close()

	decodeErr := errors.New("temporary read failure")
	d = &errorDecoder{ch: 1, length: 64, failAfter: 32, readErr: decodeErr, recoverOnSeek: true}
	p = NewPlayer(d)
	wait.Until(t, "the decoder error before recovery", func() bool { return p.Err() == decodeErr })
	p.Seek(0)
	wait.Until(t, "Seek to clear the decoder error", func() bool { return p.Err() == nil })
	if got := p.Err(); got != nil {
		t.Errorf("Err after successful Seek = %v, want nil", got)
	}
	p.Play()
	ended := make(chan struct{}, 1)
	p.OnEnd(func() { ended <- struct{}{} })
	render(128)
	wait.For(t, "OnEnd after recovered clean EOF", ended)
	if got := p.Err(); got != nil {
		t.Errorf("Err after clean EOF = %v, want nil", got)
	}

	sound := NewSound(sampleRate, 1, ramp(8)).NewPlayer()
	if got := sound.Err(); got != nil {
		t.Errorf("sound Err = %v, want nil", got)
	}
	p.Close()
}

func TestStreamLoopsWithoutGap(t *testing.T) {
	setup(t)
	d := &genDecoder{ch: 1, length: 300}
	p := NewPlayer(d).SetLoop(true)
	waitDecoded(t, p)
	p.Play()
	out := make([]float32, 0, 2000*channels)
	for len(out) < 2000*channels {
		chunk := make([]float32, 64*channels)
		// The decoder keeps a second ahead: wait for it, as the device
		// would not.
		for {
			s := p.v.src.(*stream)
			s.mu.Lock()
			n := s.n
			s.mu.Unlock()
			if n >= 64 {
				break
			}
			time.Sleep(time.Millisecond)
		}
		mix(chunk)
		out = append(out, chunk...)
	}
	for i := range 2000 {
		if want := float32(i%300) / 1000; !near(out[2*i], want) {
			t.Fatalf("frame %d = %v, want %v", i, out[2*i], want)
		}
	}
	p.Close()
}

func TestStreamSeek(t *testing.T) {
	setup(t)
	d := &genDecoder{ch: 1, length: 48000}
	p := NewPlayer(d)
	p.Seek(frames(700, sampleRate))
	waitDecoded(t, p)
	p.Play()
	out := render(rampFrames + 20)
	if i := rampFrames + 10; !near(out[2*i], float32((700+i)%1000)/1000) {
		t.Errorf("frame %d = %v, want %v", i, out[2*i], float32((700+i)%1000)/1000)
	}
	p.Close()
}

func TestOrphanedStreamPlaysToItsEnd(t *testing.T) {
	setup(t)
	d := &genDecoder{ch: 1, length: 500}
	v := NewPlayer(d).v
	for range 1000 {
		s := v.src.(*stream)
		s.mu.Lock()
		n := s.n
		s.mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	mu.Lock()
	v.playing, v.active, v.snap = true, true, true
	voices = append(voices, v)
	v.orphan = true
	mu.Unlock()
	render(600)
	if !v.closed {
		t.Error("an orphaned stream was not closed at its end")
	}
}

func wav(tag, bits, ch int, data []byte) []byte {
	var b bytes.Buffer
	w := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	w(uint32(36 + len(data) + 10))
	b.WriteString("WAVE")
	b.WriteString("LIST")
	w(uint32(1)) // odd, padded
	b.Write([]byte{0, 0})
	b.WriteString("fmt ")
	w(uint32(16))
	w(uint16(tag))
	w(uint16(ch))
	w(uint32(22050))
	w(uint32(22050 * ch * bits / 8))
	w(uint16(ch * bits / 8))
	w(uint16(bits))
	b.WriteString("data")
	w(uint32(len(data)))
	b.Write(data)
	return b.Bytes()
}

func TestWAV(t *testing.T) {
	le := binary.LittleEndian
	for _, tc := range []struct {
		name      string
		tag, bits int
		data      []byte
	}{
		{"u8", 1, 8, []byte{128, 192, 64, 0}},
		{"s16", 1, 16, le.AppendUint16(le.AppendUint16(le.AppendUint16(le.AppendUint16(nil, 0), 0x4000), 0xc000), 0x8000)},
		{"s24", 1, 24, []byte{0, 0, 0, 0, 0, 0x40, 0, 0, 0xc0, 0, 0, 0x80}},
		{"s32", 1, 32, le.AppendUint32(le.AppendUint32(le.AppendUint32(le.AppendUint32(nil, 0), 0x40000000), 0xc0000000), 0x80000000)},
		{"f32", 3, 32, le.AppendUint32(le.AppendUint32(le.AppendUint32(le.AppendUint32(nil, 0), math.Float32bits(0.5)), math.Float32bits(-0.5)), math.Float32bits(-1))},
		{"f64", 3, 64, le.AppendUint64(le.AppendUint64(le.AppendUint64(le.AppendUint64(nil, 0), math.Float64bits(0.5)), math.Float64bits(-0.5)), math.Float64bits(-1))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := DecodeSound(wav(tc.tag, tc.bits, 2, tc.data))
			if err != nil {
				t.Fatal(err)
			}
			want := []float32{0, 0.5, -0.5, -1}
			if s.rate != 22050 || s.channels != 2 || len(s.samples) != 4 {
				t.Fatalf("decoded %d Hz, %d channels, %d samples", s.rate, s.channels, len(s.samples))
			}
			for i := range want {
				if s.samples[i] != want[i] {
					t.Errorf("sample %d = %v, want %v", i, s.samples[i], want[i])
				}
			}
			if s.Duration() != frames(2, 22050) {
				t.Errorf("Duration = %v", s.Duration())
			}
		})
	}
}

// A header can say any length: ReadSound reserves no more than a start
// for it, and keeps what the decoder had.
func TestSoundOfAWrongLength(t *testing.T) {
	t.Run("a WAV cut short", func(t *testing.T) {
		b := wav(1, 8, 1, []byte{128, 192, 64, 0})
		binary.LittleEndian.PutUint32(b[len(b)-8:], 0xfffffffe) // the data chunk's size
		s, err := DecodeSound(b)
		if err != nil {
			t.Fatal(err)
		}
		if len(s.samples) != 4 {
			t.Errorf("decoded %d samples, want 4", len(s.samples))
		}
		if cap(s.samples) > reserveFrames {
			t.Errorf("reserved %d samples for 4", cap(s.samples))
		}
	})
	t.Run("a decoder of any length", func(t *testing.T) {
		s, err := ReadSound(wrongLength{&genDecoder{ch: 2, length: 8}})
		if err != nil {
			t.Fatal(err)
		}
		if len(s.samples) != 16 {
			t.Errorf("decoded %d samples, want 16", len(s.samples))
		}
		if cap(s.samples) > 2*reserveFrames {
			t.Errorf("reserved %d samples for 16", cap(s.samples))
		}
	})
}

// wrongLength says its decoder is longer than any sound.
type wrongLength struct{ *genDecoder }

func (wrongLength) Len() int64 { return math.MaxInt64 }

func TestWAVSeek(t *testing.T) {
	data := make([]byte, 0, 200)
	for i := range 100 {
		data = binary.LittleEndian.AppendUint16(data, uint16(i*100))
	}
	d, name, err := NewDecoder(bytes.NewReader(wav(1, 16, 1, data)))
	if err != nil || name != "wav" {
		t.Fatal(name, err)
	}
	if d.Len() != 100 {
		t.Errorf("Len = %d", d.Len())
	}
	if err := d.SetPosition(40); err != nil {
		t.Fatal(err)
	}
	buf := make([]float32, 4)
	if n, err := d.Read(buf); n != 4 || err != nil || buf[0] != float32(4000)/(1<<15) {
		t.Errorf("after SetPosition(40): %d %v %v", n, err, buf)
	}
}

func TestUnknownFormat(t *testing.T) {
	if _, err := DecodeSound([]byte("not audio at all")); err != ErrFormat {
		t.Errorf("err = %v, want ErrFormat", err)
	}
}

// The output plays on time where no device opens, and says why.
func TestNullOutput(t *testing.T) {
	setup(t)
	mu.Lock()
	testMode = false
	mu.Unlock()
	defer func() {
		mu.Lock()
		testMode = true
		mu.Unlock()
	}()
	failure := errors.New("no device here")
	openOutput = func(time.Duration, int) (device, int, int, error) { return nil, 0, 0, failure }
	defer func() { openOutput = openDevice }()
	p := NewSound(sampleRate, 1, make([]float32, sampleRate/10)).Play()
	// How long it takes is TestNullDeviceKeepsTime's: a minute only
	// guards against a hang.
	for start := time.Now(); p.Playing(); time.Sleep(5 * time.Millisecond) {
		if time.Since(start) > time.Minute {
			t.Fatal("100 ms still playing after a minute")
		}
	}
	if Err() != failure {
		t.Errorf("Err = %v", Err())
	}
}

// Setting the latency opens the output again, to hold as far ahead as it
// says.
func TestSetLatencyReopens(t *testing.T) {
	setup(t)
	opened := make(chan time.Duration, 8)
	openOutput = func(ahead time.Duration, rate int) (device, int, int, error) {
		opened <- ahead
		return pacedDevice{}, nullFrames, rate, nil
	}
	defer func() { openOutput = openDevice }()
	mu.Lock()
	testMode = false
	mu.Unlock()
	defer func() {
		mu.Lock()
		testMode = true
		latency = LatencyInteractive
		mu.Unlock()
	}()
	p := NewSound(sampleRate, 1, make([]float32, sampleRate)).NewPlayer().SetLoop(true)
	p.Play()
	defer p.Close()
	if got := wait.For(t, "the output to open", opened); got != 40*time.Millisecond {
		t.Errorf("opened %v ahead, want 40ms", got)
	}
	SetLatency(LatencyPlayback)
	if got := wait.For(t, "the output to open again", opened); got != 250*time.Millisecond {
		t.Errorf("opened again %v ahead, want 250ms", got)
	}
}

// liveOutput runs the output on open, as apps do, until the test ends,
// when it waits for the output to close: an output left open would play on
// into the next test with this one's device.
func liveOutput(t *testing.T, open openDeviceFunc) {
	t.Helper()
	openOutput = open
	mu.Lock()
	testMode = false
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		testMode = true
		mu.Unlock()
		// The output closes and waits for a voice, which with testMode it
		// will not take: OutputRate alone also reads 0 between opening a
		// device of this test and storing its rate, after which the
		// output would play on into this test's device in the next test.
		wait.Until(t, "the output to park", parked.Load)
		openOutput = openDevice
	})
}

// A pacedDevice takes what it is given a little at a time.
type pacedDevice struct{}

func (pacedDevice) write([]float32) error { time.Sleep(time.Millisecond); return nil }
func (pacedDevice) close()                {}

// The output opens at the rate of the voice that starts it, so that a
// sound of 44.1 kHz is not resampled to 48 kHz first.
func TestOutputOpensAtTheVoiceRate(t *testing.T) {
	setup(t)
	opened := make(chan int, 8)
	liveOutput(t, func(ahead time.Duration, rate int) (device, int, int, error) {
		opened <- rate
		return pacedDevice{}, nullFrames, rate, nil
	})
	p := NewSound(44100, 1, make([]float32, 44100)).NewPlayer().SetLoop(true)
	p.Play()
	defer p.Close()
	if got := wait.For(t, "the output to open", opened); got != 44100 {
		t.Errorf("opened at %d Hz, want 44100", got)
	}
	wait.Until(t, "the output's rate", func() bool { return OutputRate() == 44100 })
}

// A player the app marks primary takes the output's rate, and the output
// opens again when another player becomes primary at another rate.
func TestPrimaryTakesTheOutputRate(t *testing.T) {
	setup(t)
	opened := make(chan int, 8)
	liveOutput(t, func(ahead time.Duration, rate int) (device, int, int, error) {
		opened <- rate
		return pacedDevice{}, nullFrames, rate, nil
	})
	snd := NewSound(48000, 1, make([]float32, 48000)).NewPlayer().SetLoop(true)
	snd.Play()
	defer snd.Close()
	if got := wait.For(t, "the output to open", opened); got != 48000 {
		t.Errorf("opened at %d Hz, want 48000", got)
	}
	// A stream at another rate, marked primary, takes the output over.
	music := NewSound(44100, 1, make([]float32, 44100)).NewPlayer().SetLoop(true)
	music.SetPrimary(true)
	music.Play()
	defer music.Close()
	if got := wait.For(t, "the output to open again", opened); got != 44100 {
		t.Errorf("opened again at %d Hz, want 44100", got)
	}
}

// Without a primary voice, the output keeps the rate it opened at while
// anything plays: a voice of another rate left playing as the first ends
// is resampled, rather than the output opening again and dropping what it
// held.
func TestOutputKeepsItsRateWithoutPrimary(t *testing.T) {
	setup(t)
	opened := make(chan int, 8)
	liveOutput(t, func(ahead time.Duration, rate int) (device, int, int, error) {
		opened <- rate
		return pacedDevice{}, nullFrames, rate, nil
	})
	first := NewSound(48000, 1, make([]float32, 48000)).NewPlayer().SetLoop(true)
	first.Play()
	if got := wait.For(t, "the output to open", opened); got != 48000 {
		t.Errorf("opened at %d Hz, want 48000", got)
	}
	second := NewSound(44100, 1, make([]float32, 44100)).NewPlayer().SetLoop(true)
	second.Play()
	defer second.Close()
	first.Close()
	wait.Until(t, "the first voice to leave", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(voices) == 1
	})
	// Mixes go on at 48 kHz: had the output opened again, it would have
	// at 44.1 kHz before these.
	mu.Lock()
	m := mixed
	mu.Unlock()
	wait.Until(t, "the output to mix on", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return mixed > m+4*nullFrames
	})
	select {
	case r := <-opened:
		t.Errorf("opened again at %d Hz", r)
	default:
	}
	if r := OutputRate(); r != 48000 {
		t.Errorf("OutputRate %d, want 48000", r)
	}
}

// The mixer mixes at the rate the output plays at: a voice of that rate
// has its frames for the output's frames, and one of another rate is
// resampled into them.
func TestMixesAtTheOutputRate(t *testing.T) {
	setup(t)
	samples := ramp(1000)
	p := NewSound(44100, 1, samples).NewPlayer()
	p.Play()
	// One frame more than the voice has: it ends with them.
	out := make([]float32, 1001*channels)
	mu.Lock()
	mixLocked(out, 44100)
	mu.Unlock()
	for i, s := range samples {
		if !near(out[2*i], s) {
			t.Fatalf("at 44100: frame %d = %v, want %v", i, out[2*i], s)
		}
	}
	if p.Playing() {
		t.Error("at 44100: the voice did not end with its frames")
	}
	// At another rate, the same voice takes more of the output's frames.
	setup(t)
	p = NewSound(44100, 1, samples).NewPlayer()
	p.Play()
	out = make([]float32, 1001*channels)
	mu.Lock()
	mixLocked(out, 48000)
	mu.Unlock()
	if !p.Playing() {
		t.Error("at 48000: the voice ended before its frames")
	}
}

// A null device takes as long as what it plays would, on a clock of its
// own here, does not hurry to catch up once behind, and fails after a
// while for the device to be tried again.
func TestNullDeviceKeepsTime(t *testing.T) {
	start := time.Date(2026, 10, 16, 12, 0, 0, 0, time.UTC)
	clock := start
	d := newNullDevice(true, sampleRate)
	d.next, d.retry = start, start.Add(2*time.Second)
	d.now = func() time.Time { return clock }
	d.sleep = func(dt time.Duration) { clock = clock.Add(max(dt, 0)) }
	chunk := make([]float32, nullFrames*channels) // 10 ms
	for range 10 {
		if err := d.write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	if got := clock.Sub(start); got != 100*time.Millisecond {
		t.Errorf("100 ms played in %v", got)
	}
	// Late by a second, as after the computer slept: the next chunk takes
	// its 10 ms from now.
	clock = clock.Add(time.Second)
	late := clock
	if err := d.write(chunk); err != nil {
		t.Fatal(err)
	}
	if got := clock.Sub(late); got != 10*time.Millisecond {
		t.Errorf("10 ms played late in %v", got)
	}
	clock = start.Add(2*time.Second + time.Millisecond)
	if err := d.write(chunk); err != errRetry {
		t.Errorf("after 2 s: %v, want errRetry", err)
	}
}

// A stream's decoder sleeps while the ring is mostly full, rather than
// waking on every mix to find nothing to do.
func TestStreamWakesItsDecoderRarely(t *testing.T) {
	setup(t)
	const total = 10 * sampleRate // 10 s
	d := &heldDecoder{
		ch: 2, length: total,
		held:    make(chan struct{}),
		release: make(chan struct{}),
	}
	p := NewPlayer(d)
	defer p.Close()
	s := p.v.src.(*stream)
	// Count from its first read, while it can't be in the cond's Wait.
	wait.For(t, "the first read", d.held)
	s.mu.Lock()
	wakes := &wakeCounter{Locker: s.cond.L}
	s.cond.L = wakes
	s.mu.Unlock()
	close(d.release)
	decoded := func(n int) bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.n >= n*s.keep || s.atEOF
	}
	wait.Until(t, "the ring to fill", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.ring)-s.n < decodeFrames*s.keep
	})
	p.Play()
	const chunk = 512 // as macOS mixes
	out := make([]float32, chunk*channels)
	for range total / chunk {
		// As fast as the decoder goes, never faster.
		wait.Until(t, "the stream to decode", func() bool { return decoded(chunk) })
		mix(out)
	}
	s.mu.Lock()
	n := wakes.n
	s.mu.Unlock()
	// Every wake but the last follows a quarter of the ring read, less
	// the chunk the decoder may have left free.
	if limit := total/(len(s.ring)/4/s.keep-decodeFrames) + 1; n > limit {
		t.Errorf("the decoder woke %d times in 10 s, want at most %d", n, limit)
	}
}

// A heldDecoder holds its first Read until released.
type heldDecoder struct {
	genDecoder
	held, release chan struct{}
	once          sync.Once
}

func (d *heldDecoder) Read(buf []float32) (int, error) {
	d.once.Do(func() { close(d.held); <-d.release })
	return d.genDecoder.Read(buf)
}

// A wakeCounter counts the wakes of a cond whose L it is, as Wait locks
// L again on each.
type wakeCounter struct {
	sync.Locker
	n int
}

func (l *wakeCounter) Lock() { l.Locker.Lock(); l.n++ }

// Mixing allocates nothing once playing, sounds and streams alike.
func TestMixDoesNotAllocate(t *testing.T) {
	setup(t)
	p := NewPlayer(&genDecoder{ch: 2, length: 1 << 40})
	defer p.Close()
	s := p.v.src.(*stream)
	wait.Until(t, "the stream to decode", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.n > 0
	})
	p.Play()
	// 1.1 s, which ends within the 2.1 s mixed: ending allocates nothing
	// either.
	snd := NewSound(22050, 1, ramp(sampleRate/2)).Play()
	out := make([]float32, 512*channels)
	if n := testing.AllocsPerRun(200, func() { mix(out) }); n != 0 {
		t.Errorf("mix allocated %v times a call", n)
	}
	if snd.Playing() {
		t.Error("the sound still plays")
	}
}

type fakeDecoder struct{}

func (d fakeDecoder) SampleRate() int             { return 44100 }
func (d fakeDecoder) Channels() int               { return 2 }
func (d fakeDecoder) Len() int64                  { return 44100 }
func (d fakeDecoder) Read([]float32) (int, error) { return 0, io.EOF }
func (d fakeDecoder) SetPosition(int64) error     { return nil }

type readCloseSeeker struct {
	*bytes.Reader
	closes atomic.Int32
}

func (r *readCloseSeeker) Close() error { r.closes.Add(1); return nil }

type closeCountingDecoder struct {
	fakeDecoder
	closes atomic.Int32
	err    error
}

func (d *closeCountingDecoder) Close() error {
	d.closes.Add(1)
	return d.err
}

// The player's volume, pan and speed are gains a game sets, clamped to
// the ranges they take.
func TestPlayerSettings(t *testing.T) {
	p := NewPlayer(fakeDecoder{})
	defer p.Close()
	if p.Volume() != 1 || p.Pan() != 0 || p.Speed() != 1 {
		t.Fatalf("volume %v, pan %v, speed %v", p.Volume(), p.Pan(), p.Speed())
	}
	if p.SetVolume(-3).Volume() != 0 || p.SetVolume(2).Volume() != 2 {
		t.Error("a volume not clamped to 0 and above")
	}
	if p.SetPan(-2).Pan() != -1 || p.SetPan(3).Pan() != 1 || p.SetPan(0.5).Pan() != 0.5 {
		t.Error("a pan not clamped to the speakers")
	}
	if p.SetSpeed(0).Speed() != 1 || p.SetSpeed(-1).Speed() != 1 || p.SetSpeed(math.Inf(1)).Speed() != 1 {
		t.Error("a non-positive or infinite speed took")
	}
	if p.SetSpeed(32).Speed() != 16 || p.SetSpeed(0.5).Speed() != 0.5 {
		t.Error("a speed not clamped to 16")
	}
}

// The volume everything plays at is a gain too.
func TestGlobalVolume(t *testing.T) {
	SetVolume(0.5)
	defer SetVolume(1)
	if Volume() != 0.5 {
		t.Errorf("volume %v, want 0.5", Volume())
	}
	SetVolume(-2)
	if Volume() != 0 {
		t.Errorf("volume %v, want 0", Volume())
	}
}

// registerTestFormat keeps the first match for FAKE local to this test.
func registerTestFormat(t *testing.T, open func(io.ReadSeeker) (Decoder, error)) {
	t.Helper()
	formatsMu.Lock()
	saved := formats
	formatsMu.Unlock()
	t.Cleanup(func() {
		formatsMu.Lock()
		formats = saved
		formatsMu.Unlock()
	})
	RegisterFormat("faketone", "FAKE", open)
}

func TestSharedMagic(t *testing.T) {
	registerTestFormat(t, func(r io.ReadSeeker) (Decoder, error) {
		if _, err := r.Seek(1, io.SeekCurrent); err != nil {
			return nil, err
		}
		return nil, ErrFormat
	})
	bad := errors.New("bad packet")
	RegisterFormat("other", "FAKE", func(r io.ReadSeeker) (Decoder, error) {
		var b [4]byte
		if _, err := io.ReadFull(r, b[:]); err != nil || string(b[:]) != "FAKE" {
			t.Fatalf("second decoder read %q, %v", b, err)
		}
		return nil, bad
	})
	r := bytes.NewReader([]byte("xxFAKEdata"))
	r.Seek(2, io.SeekStart)
	if _, name, err := NewDecoder(r); name != "other" || err != bad {
		t.Fatalf("got %q, %v", name, err)
	}
}

// OpenStream opens a player of the format the data starts with, and
// closing it closes a reader that closes.
func TestOpenStream(t *testing.T) {
	registerTestFormat(t, func(io.ReadSeeker) (Decoder, error) { return fakeDecoder{}, nil })
	p, err := OpenStream(bytes.NewReader([]byte("FAKEdata")))
	if err != nil {
		t.Fatal(err)
	}
	p.Close()

	r := &readCloseSeeker{Reader: bytes.NewReader([]byte("FAKEdata"))}
	p, err = OpenStream(r)
	if err != nil {
		t.Fatal(err)
	}
	p.Close()
	wait.Until(t, "the reader closes", func() bool { return r.closes.Load() > 0 })

	r = &readCloseSeeker{Reader: bytes.NewReader([]byte("NOTHING"))}
	if _, err := OpenStream(r); !errors.Is(err, ErrFormat) {
		t.Errorf("OpenStream = %v, want ErrFormat", err)
	}
	if r.closes.Load() != 0 {
		t.Error("OpenStream closed the reader on failure")
	}
}

// A reader with a Close method used to hide the decoder's Close.
func TestOpenStreamClosesDecoder(t *testing.T) {
	for _, tc := range []struct {
		name        string
		closeReader bool
		closeErr    error
	}{
		{"decoder only", false, nil},
		{"decoder and reader", true, nil},
		{"decoder close fails", true, errors.New("close failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &closeCountingDecoder{err: tc.closeErr}
			registerTestFormat(t, func(r io.ReadSeeker) (Decoder, error) {
				if _, ok := r.(io.Closer); ok != tc.closeReader {
					t.Errorf("factory received a closer = %v, want %v", ok, tc.closeReader)
				}
				return d, nil
			})
			r := &readCloseSeeker{Reader: bytes.NewReader([]byte("FAKEdata"))}
			var src io.ReadSeeker = r.Reader
			if tc.closeReader {
				src = r
			}
			p, err := OpenStream(src)
			if err != nil {
				t.Fatal(err)
			}
			p.Close()
			p.Close()
			if tc.closeReader {
				wait.Until(t, "the reader closes", func() bool { return r.closes.Load() > 0 })
				if got := r.closes.Load(); got != 1 {
					t.Errorf("reader closed %d times, want 1", got)
				}
			} else {
				wait.Until(t, "the decoder closes", func() bool { return d.closes.Load() > 0 })
			}
			if got := d.closes.Load(); got != 1 {
				t.Errorf("decoder closed %d times, want 1", got)
			}
		})
	}
}

// A failed format constructor leaves ownership of the reader with the caller.
func TestOpenStreamDecoderFails(t *testing.T) {
	want := errors.New("bad header")
	registerTestFormat(t, func(io.ReadSeeker) (Decoder, error) { return nil, want })
	r := &readCloseSeeker{Reader: bytes.NewReader([]byte("FAKEdata"))}
	if _, err := OpenStream(r); !errors.Is(err, want) {
		t.Errorf("OpenStream = %v, want %v", err, want)
	}
	if got := r.closes.Load(); got != 0 {
		t.Errorf("reader closed %d times, want 0", got)
	}
}

type sharedDecoder struct {
	fakeDecoder
	io.ReadSeekCloser
}

func (d sharedDecoder) Read(buf []float32) (int, error) { return d.fakeDecoder.Read(buf) }

// A decoder that inherits Close from its input used to close the reader twice.
func TestOpenStreamSharedClose(t *testing.T) {
	registerTestFormat(t, func(r io.ReadSeeker) (Decoder, error) {
		if _, ok := r.(io.ReaderAt); !ok {
			t.Error("the stream lost ReaderAt")
		}
		return sharedDecoder{ReadSeekCloser: r.(io.ReadSeekCloser)}, nil
	})
	r := &readCloseSeeker{Reader: bytes.NewReader([]byte("FAKEdata"))}
	synctest.Test(t, func(t *testing.T) {
		p, err := OpenStream(r)
		if err != nil {
			t.Fatal(err)
		}
		go p.Close()
		p.Close()
	})
	if got := r.closes.Load(); got != 1 {
		t.Errorf("reader closed %d times, want 1", got)
	}
}

type reentrantDecoder struct {
	heldDecoder
	player *Player
	done   chan struct{}
	cancel <-chan struct{}
}

func (d *reentrantDecoder) Close() error {
	// Run the callback separately so a failed test can still release Close
	// and the mixer lock held by Err.
	go func() {
		d.player.Err()
		d.player.Close()
		d.player = nil
		close(d.done)
	}()
	select {
	case <-d.done:
	case <-d.cancel:
	}
	return d.heldDecoder.Close()
}

// Closing a stream must let Read finish and the decoder call back into
// the player. Holding the stream lock across Close used to deadlock Err.
func TestOpenStreamCloseCallsPlayer(t *testing.T) {
	d := &reentrantDecoder{done: make(chan struct{}), cancel: t.Context().Done()}
	d.ch = 1
	d.held, d.release = make(chan struct{}), make(chan struct{})
	registerTestFormat(t, func(io.ReadSeeker) (Decoder, error) { return d, nil })
	r := &readCloseSeeker{Reader: bytes.NewReader([]byte("FAKEdata"))}
	p, err := OpenStream(struct{ io.ReadSeekCloser }{r})
	if err != nil {
		t.Fatal(err)
	}
	d.player = p
	wait.For(t, "the first read", d.held)
	p.Close()
	if d.closed.Load() || r.closes.Load() != 0 {
		t.Error("closed a resource during Read")
	}
	close(d.release)
	wait.For(t, "the decoder calls Err and Close", d.done)
	wait.Until(t, "the reader closes", func() bool { return r.closes.Load() > 0 })
	if !d.closed.Load() || r.closes.Load() != 1 {
		t.Errorf("decoder closed = %v, reader closes = %d", d.closed.Load(), r.closes.Load())
	}
}

type pendingSeekSource struct {
	ready bool
}

func (s *pendingSeekSource) read(dst []float32) (int, bool) {
	if !s.ready {
		return 0, false
	}
	for i := range dst {
		dst[i] = 0.5
	}
	return len(dst), false
}

func (s *pendingSeekSource) seek(int64, bool) {
	s.ready = false
}
func (*pendingSeekSource) setLoop(bool, int64, int64) {}
func (*pendingSeekSource) close()                     {}
