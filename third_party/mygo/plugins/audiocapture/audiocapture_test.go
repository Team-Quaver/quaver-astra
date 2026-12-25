package audiocapture

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/internal/wait"
)

func TestRingBufferBasicAndWrapAround(t *testing.T) {
	rb := NewRingBuffer(100)
	if rb.Cap() != 128 {
		t.Fatalf("Cap() = %d, want 128", rb.Cap())
	}

	in := make([]float32, 90)
	for i := range in {
		in[i] = float32(i)
	}
	if n := rb.Write(in); n != 90 {
		t.Fatalf("Write = %d, want 90", n)
	}
	if rb.Available() != 90 {
		t.Fatalf("Available = %d, want 90", rb.Available())
	}

	out := make([]float32, 60)
	if n := rb.Read(out); n != 60 {
		t.Fatalf("Read = %d, want 60", n)
	}
	for i := range 60 {
		if out[i] != float32(i) {
			t.Fatalf("out[%d] = %v, want %d", i, out[i], i)
		}
	}

	in2 := make([]float32, 110)
	for i := range in2 {
		in2[i] = float32(1000 + i)
	}
	if n := rb.Write(in2); n != 98 {
		t.Fatalf("Write wrap = %d, want 98", n)
	}
	if rb.Dropped() != 12 {
		t.Fatalf("Dropped = %d, want 12", rb.Dropped())
	}

	drain := make([]float32, 128)
	if n := rb.Read(drain); n != 128 {
		t.Fatalf("Read full = %d, want 128", n)
	}
	for i := range 30 {
		if drain[i] != float32(60+i) {
			t.Fatalf("drain[%d] = %v, want %d", i, drain[i], 60+i)
		}
	}
	for i := range 98 {
		if drain[30+i] != float32(1000+i) {
			t.Fatalf("drain[%d] = %v, want %d", 30+i, drain[30+i], 1000+i)
		}
	}
	if rb.Available() != 0 {
		t.Fatalf("Available after drain = %d, want 0", rb.Available())
	}
	rb.Reset()
	if rb.Dropped() != 0 {
		t.Fatalf("Dropped after Reset = %d, want 0", rb.Dropped())
	}
}

func TestRingBufferConcurrentSPSC(t *testing.T) {
	const total = 200_000
	rb := NewRingBuffer(4096)
	var wg sync.WaitGroup
	wg.Go(func() {
		chunk := make([]float32, 256)
		sent := 0
		for sent < total {
			n := min(len(chunk), total-sent)
			for i := range n {
				chunk[i] = float32(sent + i)
			}
			w := rb.Write(chunk[:n])
			sent += w
			if w == 0 {
				runtime.Gosched()
			}
		}
	})

	got := 0
	buf := make([]float32, 313)
	for got < total {
		n := rb.Read(buf)
		for i := range n {
			if buf[i] != float32(got+i) {
				t.Fatalf("sample %d = %v, want %d", got+i, buf[i], got+i)
			}
		}
		got += n
		if n == 0 {
			runtime.Gosched()
		}
	}
	wg.Wait()
}

func TestPCMConversions(t *testing.T) {
	src := []float32{-1.5, -1.0, -0.5, 0, 0.5, 0.99999, 1.0, 1.5, float32(math.NaN())}
	b16 := make([]byte, len(src)*2)
	if n := Float32ToPCM16(b16, src); n != len(b16) {
		t.Fatalf("Float32ToPCM16 = %d, want %d", n, len(b16))
	}
	back := make([]float32, len(src))
	if n := PCM16ToFloat32(back, b16); n != len(src) {
		t.Fatalf("PCM16ToFloat32 = %d, want %d", n, len(src))
	}
	want := []float32{-1.0, -1.0, -0.5, 0, 0.5, 32767.0 / 32768.0, 32767.0 / 32768.0, 32767.0 / 32768.0, 0}
	for i := range want {
		if math.Abs(float64(back[i]-want[i])) > 1e-4 {
			t.Fatalf("back[%d] = %v, want %v", i, back[i], want[i])
		}
	}

	b24 := make([]byte, len(src)*3)
	if n := Float32ToPCM24(b24, src); n != len(b24) {
		t.Fatalf("Float32ToPCM24 = %d, want %d", n, len(b24))
	}
}

func TestComputeLevel(t *testing.T) {
	silent := make([]float32, 480)
	lvl := ComputeLevel(silent)
	if lvl.Peak != 0 || lvl.RMS != 0 || lvl.PeakDB != -100 || lvl.RMSDB != -100 || lvl.Clipped {
		t.Fatalf("unexpected silent level: %+v", lvl)
	}

	sine := make([]float32, 4800)
	for i := range sine {
		sine[i] = 0.5 * float32(math.Sin(2*math.Pi*1000*float64(i)/48000))
	}
	lvl = ComputeLevel(sine)
	if math.Abs(float64(lvl.Peak-0.5)) > 0.01 {
		t.Fatalf("Peak = %v, want ~0.5", lvl.Peak)
	}
	wantRMS := 0.5 / math.Sqrt2
	if math.Abs(float64(lvl.RMS)-wantRMS) > 0.01 {
		t.Fatalf("RMS = %v, want ~%v", lvl.RMS, wantRMS)
	}
	if lvl.Clipped {
		t.Fatalf("0.5 sine should not be clipped")
	}

	clipped := []float32{0.1, -1.0, 0.2}
	if !ComputeLevel(clipped).Clipped {
		t.Fatalf("expected Clipped=true for -1.0")
	}
}

func TestHighPassFilterRemovesDC(t *testing.T) {
	hp := newHighPassFilter(48000, 1, 80)
	buf := make([]float32, 48000)
	for i := range buf {
		buf[i] = 0.5 + 0.2*float32(math.Sin(2*math.Pi*1000*float64(i)/48000))
	}
	hp.process(buf)
	var mean, sumSq float64
	tail := buf[24000:]
	for _, v := range tail {
		mean += float64(v)
		sumSq += float64(v) * float64(v)
	}
	mean /= float64(len(tail))
	rms := math.Sqrt(sumSq / float64(len(tail)))
	if math.Abs(mean) > 0.005 {
		t.Fatalf("DC mean after high-pass = %v, want ~0", mean)
	}
	wantRMS := 0.2 / math.Sqrt2
	if math.Abs(rms-wantRMS) > 0.01 {
		t.Fatalf("1 kHz tone RMS = %v, want ~%v", rms, wantRMS)
	}
}

func TestResamplerDownsampleAntiAliasingAndFlush(t *testing.T) {
	srcFmt := PresetStudio // 48 kHz stereo
	dstFmt := PresetSpeech // 16 kHz mono

	// Exact frame count with Flush: 12,000 frames @ 48 kHz -> exact 4,000 frames @ 16 kHz.
	r := NewResampler(srcFmt, dstFmt)
	src := make([]float32, 12000*2)
	for i := range 12000 {
		v := 0.8 * float32(math.Sin(2*math.Pi*1000*float64(i)/48000))
		src[i*2] = v
		src[i*2+1] = v
	}
	dst := make([]float32, r.MaxOutputSamples(len(src)))
	n := r.Process(dst, src)
	flushed := r.Flush(dst[n:])
	total := n + flushed
	if total != 4000 {
		t.Fatalf("downsampled total with Flush = %d, want exact 4000 (process=%d flush=%d)", total, n, flushed)
	}
	passLvl := ComputeLevel(dst[200 : total-200])
	wantRMS := float32(0.8 / math.Sqrt2)
	if math.Abs(float64(passLvl.RMS-wantRMS)) > 0.03 {
		t.Fatalf("passband 1 kHz RMS = %v, want ~%v", passLvl.RMS, wantRMS)
	}

	// Anti-aliasing: 12 kHz tone must be attenuated by >= 45 dB.
	r.Reset()
	srcFull := make([]float32, 48000*2)
	for i := range 48000 {
		v := 0.8 * float32(math.Sin(2*math.Pi*12000*float64(i)/48000))
		srcFull[i*2] = v
		srcFull[i*2+1] = v
	}
	dstFull := make([]float32, r.MaxOutputSamples(len(srcFull)))
	m := r.Process(dstFull, srcFull)
	stopLvl := ComputeLevel(dstFull[500 : m-500])
	attenuationDB := passLvl.RMSDB - stopLvl.RMSDB
	if attenuationDB < 45 {
		t.Fatalf("anti-aliasing attenuation = %.1f dB, want >= 45 dB (stopRMS=%.5f)", attenuationDB, stopLvl.RMS)
	}
}

func TestWAVWriterRoundTripPaddingAndFactChunk(t *testing.T) {
	for _, tc := range []struct {
		name string
		enc  WAVEncoding
		tol  float64
	}{
		{"pcm16", WAVPCM16, 2e-4},
		{"pcm24", WAVPCM24, 1e-5},
		{"float32", WAVFloat32, 1e-6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tc.name+".wav")
			f, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			ww, err := NewWAVWriter(f, PresetCD, tc.enc)
			if err != nil {
				t.Fatal(err)
			}
			samples := make([]float32, 4410*2)
			for i := range 4410 {
				samples[i*2] = 0.6 * float32(math.Sin(2*math.Pi*440*float64(i)/44100))
				samples[i*2+1] = -0.4 * float32(math.Cos(2*math.Pi*880*float64(i)/44100))
			}
			if err := ww.WriteFloat32(samples); err != nil {
				t.Fatal(err)
			}
			if err := ww.Close(); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}

			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if tc.enc == WAVFloat32 && !bytes.Contains(raw[:64], []byte("fact")) {
				t.Fatalf("expected standard fact chunk in IEEE float32 WAV")
			}
			dec, fmtName, err := audio.NewDecoder(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("audio.NewDecoder failed: %v", err)
			}
			if fmtName != "wav" || dec.SampleRate() != 44100 || dec.Channels() != 2 || dec.Len() != 4410 {
				t.Fatalf("decoded metadata = %q %d Hz %d ch %d frames", fmtName, dec.SampleRate(), dec.Channels(), dec.Len())
			}
			got := make([]float32, len(samples))
			n, err := dec.Read(got)
			if err != nil && !errors.Is(err, io.EOF) {
				t.Fatal(err)
			}
			if n != len(samples) {
				t.Fatalf("decoded %d samples, want %d", n, len(samples))
			}
			for i := range samples {
				if math.Abs(float64(got[i]-samples[i])) > tc.tol {
					t.Fatalf("sample[%d] = %v, want %v (tol %v)", i, got[i], samples[i], tc.tol)
				}
			}
		})
	}

	// Odd-length mono PCM24: 3 samples = 9 bytes -> must append 1 pad byte
	// included in RIFF size (44-8+9+1=46) while data chunk size stays 9.
	path := filepath.Join(t.TempDir(), "odd24.wav")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	ww, err := NewWAVWriter(f, PresetSpeech, WAVPCM24)
	if err != nil {
		t.Fatal(err)
	}
	if err := ww.WriteFloat32([]float32{0.25, -0.25, 0.5}); err != nil {
		t.Fatal(err)
	}
	if err := ww.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 44+9+1 {
		t.Fatalf("odd mono PCM24 size = %d, want %d", len(raw), 54)
	}
	riffSize := binary.LittleEndian.Uint32(raw[4:8])
	dataSize := binary.LittleEndian.Uint32(raw[40:44])
	if riffSize != 46 || dataSize != 9 || raw[len(raw)-1] != 0 {
		t.Fatalf("odd mono PCM24 header riffSize=%d dataSize=%d pad=%d", riffSize, dataSize, raw[len(raw)-1])
	}
}

func TestRecorderVADSpeechOnsetAdaptiveFloorAndTimeout(t *testing.T) {
	// 16 kHz mono: 400 ms silence, 600 ms speech (440 Hz), 1000 ms silence.
	// With TrimSilence=true and PreRoll=0, MinSpeech confirmation frames MUST
	// still be emitted so the onset of speech is not clipped.
	const rate = 16000
	s1 := make([]float32, rate*4/10)
	s2 := make([]float32, rate*6/10)
	for i := range s2 {
		s2[i] = 0.5 * float32(math.Sin(2*math.Pi*440*float64(i)/rate))
	}
	s3 := make([]float32, rate)
	all := append(append(s1, s2...), s3...)

	var starts, ends, timeouts atomic.Int32
	rec, err := Open(Options{
		Format:        PresetSpeech,
		FrameDuration: 20 * time.Millisecond,
		Backend:       NewSliceBackend(PresetSpeech, all),
		VAD: &VADOptions{
			ThresholdDB:             -35,
			MinSpeech:               100 * time.Millisecond,
			MinSilence:              120 * time.Millisecond,
			SilenceTimeout:          400 * time.Millisecond,
			RequireSpeechForTimeout: true,
			PreRoll:                 0,
			TrimSilence:             true,
		},
		OnSpeechStart:    func(time.Duration) { starts.Add(1) },
		OnSpeechEnd:      func(time.Duration, time.Duration) { ends.Add(1) },
		OnSilenceTimeout: func(time.Duration) { timeouts.Add(1) },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer rec.Close()
	if err := rec.Start(); err != nil {
		t.Fatal(err)
	}

	var captured []float32
	buf := make([]float32, 512)
	for {
		n, err := rec.ReadFloat32(context.Background(), buf)
		if n > 0 {
			captured = append(captured, buf[:n]...)
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if starts.Load() != 1 || ends.Load() != 1 || timeouts.Load() != 1 || !rec.StoppedBySilence() {
		t.Fatalf("starts=%d ends=%d timeouts=%d stopped=%v", starts.Load(), ends.Load(), timeouts.Load(), rec.StoppedBySilence())
	}
	// Entire 600 ms speech + 120 ms MinSilence tail must be preserved (~720 ms), not clipped to 500 ms.
	dur := PresetSpeech.DurationForFrames(int64(len(captured)))
	if dur < 680*time.Millisecond || dur > 800*time.Millisecond {
		t.Fatalf("captured duration with PreRoll=0 = %v, want ~720ms (onset preserved)", dur)
	}

	// AdaptiveNoiseFloor must learn steady -30 dB background noise and stop
	// classifying it as speech after stationaryWindow.
	vad := NewVAD(VADOptions{
		ThresholdDB:        -40,
		AdaptiveNoiseFloor: true,
		NoiseMarginDB:      10,
		MinSpeech:          60 * time.Millisecond,
		MinSilence:         200 * time.Millisecond,
	})
	steady := Level{RMS: 0.0316, RMSDB: -30, Peak: 0.04, PeakDB: -28}
	for range 150 { // 3 seconds @ 20 ms
		vad.Process(steady, 20*time.Millisecond)
	}
	if vad.Speaking() {
		t.Fatalf("steady -30 dB background should adapt out of speaking state (noiseFloor=%.1f dB)", vad.NoiseFloorDB())
	}
	if vad.NoiseFloorDB() < -35 {
		t.Fatalf("NoiseFloorDB = %.1f, expected adaptation near -30 dB", vad.NoiseFloorDB())
	}
}

// A recording that ends in the middle of speech detects none anymore,
// however it ends.
func TestRecorderNotSpeakingOnceEnded(t *testing.T) {
	for name, end := range map[string]func(*Recorder) error{
		"Stop":  (*Recorder).Stop,
		"Close": (*Recorder).Close,
	} {
		t.Run(name, func(t *testing.T) {
			speech := make(chan struct{})
			rec, err := Open(Options{
				Format:        PresetSpeech,
				Backend:       NewToneBackend(440, 0.5, PresetSpeech, 0, false),
				VAD:           &VADOptions{},
				OnSpeechStart: func(time.Duration) { close(speech) },
			})
			if err != nil {
				t.Fatal(err)
			}
			defer rec.Close()
			if err := rec.Start(); err != nil {
				t.Fatal(err)
			}
			wait.For(t, "speech", speech)
			if !rec.Speaking() {
				t.Fatal("not speaking once speech started")
			}
			if err := end(rec); err != nil {
				t.Fatal(err)
			}
			if rec.Speaking() {
				t.Fatal("still speaking once the recording ended")
			}
		})
	}
}

func TestRecorderConcurrentReadsAndNoDuplicateFrames(t *testing.T) {
	const totalFrames = 32_000
	src := make([]float32, totalFrames)
	for i := range src {
		src[i] = float32(i) / totalFrames
	}
	rec, err := Open(Options{
		Format:         PresetSpeech,
		FrameDuration:  20 * time.Millisecond,
		BufferDuration: 5 * time.Second,
		Backend:        NewSliceBackend(PresetSpeech, src),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer rec.Close()
	if err := rec.Start(); err != nil {
		t.Fatal(err)
	}

	// Two concurrent readers (ReadFloat32 + ReadPCM16) must serialize cleanly
	// without data races or duplicate frames.
	var gotSamples atomic.Int64
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		buf := make([]float32, 256)
		for {
			n, err := rec.ReadFloat32(context.Background(), buf)
			gotSamples.Add(int64(n))
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				t.Errorf("ReadFloat32: %v", err)
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		buf := make([]byte, 512)
		for {
			n, err := rec.ReadPCM16(context.Background(), buf)
			gotSamples.Add(int64(n / 2))
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				t.Errorf("ReadPCM16: %v", err)
				return
			}
		}
	}()
	wg.Wait()

	if gotSamples.Load() != totalFrames || rec.DroppedFrames() != 0 {
		t.Fatalf("concurrent reads got %d frames (dropped=%d), want exact %d", gotSamples.Load(), rec.DroppedFrames(), totalFrames)
	}
}

func TestRecorderLifecycleRequestStopAndSmallPCM16Reader(t *testing.T) {
	var rec *Recorder
	var cbStopped atomic.Bool
	var err error
	rec, err = Open(Options{
		Format:        PresetSpeech,
		FrameDuration: 20 * time.Millisecond,
		WaveformBins:  32,
		HighPass:      true,
		Backend:       NewToneBackend(440, 0.5, PresetStudio, 0, false),
		OnSamples: func(_ []float32, info FrameInfo) {
			if info.Position >= 60*time.Millisecond && cbStopped.CompareAndSwap(false, true) {
				// RequestStop from inside synchronous callback must never deadlock.
				rec.RequestStop()
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer rec.Close()

	if err := rec.Start(); err != nil {
		t.Fatal(err)
	}
	// Read 1 byte at a time via PCM16Reader (smaller than 2-byte frame) to verify
	// general io.Reader compliance.
	r := rec.PCM16Reader(context.Background())
	var one [1]byte
	totalBytes := 0
	for {
		n, rerr := r.Read(one[:])
		totalBytes += n
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			t.Fatalf("PCM16Reader 1-byte Read: %v", rerr)
		}
	}
	if !cbStopped.Load() || totalBytes == 0 || totalBytes%2 != 0 {
		t.Fatalf("cbStopped=%v totalBytes=%d", cbStopped.Load(), totalBytes)
	}
}

func TestRecordToWAVAtomicAndPreservesExistingOnError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "existing.wav")
	sentinel := []byte("ORIGINAL-RECORDING-DATA")
	if err := os.WriteFile(path, sentinel, 0o600); err != nil {
		t.Fatal(err)
	}

	// When backend Open fails, existing file MUST remain untouched.
	failBackend := NewFakeBackend(nil, func(StreamRequest) (Stream, error) {
		return nil, ErrPermissionDenied
	})
	if _, err := RecordToWAV(context.Background(), path, Options{Backend: failBackend}); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("expected ErrPermissionDenied, got %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, sentinel) {
		t.Fatalf("existing file was damaged after failed RecordToWAV: got=%q err=%v", got, err)
	}

	// Successful RecordToWAV downsampling 48 kHz stereo -> 16 kHz mono preserves exact 4,000 frames.
	res, err := RecordToWAV(context.Background(), path, Options{
		Format:  PresetSpeech,
		Backend: NewToneBackend(660, 0.4, PresetStudio, 12000, false),
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Frames != 4000 {
		t.Fatalf("RecordToWAV resampled frames = %d, want exact 4000", res.Frames)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := audio.DecodeSound(data)
	if err != nil {
		t.Fatalf("audio.DecodeSound failed: %v", err)
	}
	if s.Duration() != 250*time.Millisecond {
		t.Fatalf("decoded duration = %v, want 250ms", s.Duration())
	}

	snd, err := RecordToSound(context.Background(), Options{
		Format:  PresetVoice,
		Backend: NewToneBackend(440, 0.5, PresetVoice, 4800, false),
	})
	if err != nil {
		t.Fatal(err)
	}
	if snd.Duration() != 200*time.Millisecond {
		t.Fatalf("RecordToSound duration = %v, want 200ms", snd.Duration())
	}
}

func TestHotPathZeroAllocs(t *testing.T) {
	rb := NewRingBuffer(4096)
	src := make([]float32, 960)
	dst := make([]float32, 960)
	for i := range src {
		src[i] = 0.25 * float32(math.Sin(float64(i)*0.1))
	}
	pcm16 := make([]byte, len(src)*2)
	pcm24 := make([]byte, len(src)*3)

	if a := testing.AllocsPerRun(100, func() {
		rb.Write(src)
		rb.Read(dst)
	}); a != 0 {
		t.Fatalf("RingBuffer Write/Read allocs = %v, want 0", a)
	}
	if a := testing.AllocsPerRun(100, func() {
		_ = ComputeLevel(src)
	}); a != 0 {
		t.Fatalf("ComputeLevel allocs = %v, want 0", a)
	}
	if a := testing.AllocsPerRun(100, func() {
		Float32ToPCM16(pcm16, src)
	}); a != 0 {
		t.Fatalf("Float32ToPCM16 allocs = %v, want 0", a)
	}
	if a := testing.AllocsPerRun(100, func() {
		Float32ToPCM24(pcm24, src)
	}); a != 0 {
		t.Fatalf("Float32ToPCM24 allocs = %v, want 0", a)
	}

	resampler := NewResampler(PresetStudio, PresetSpeech)
	stereo := make([]float32, 960*2)
	resOut := make([]float32, resampler.MaxOutputSamples(len(stereo)))
	resampler.Process(resOut, stereo)
	if a := testing.AllocsPerRun(100, func() {
		resampler.Process(resOut, stereo)
	}); a != 0 {
		t.Fatalf("Resampler.Process allocs = %v, want 0", a)
	}

	vad := NewVAD(VADOptions{AdaptiveNoiseFloor: true})
	lvl := ComputeLevel(src)
	if a := testing.AllocsPerRun(100, func() {
		vad.Process(lvl, 20*time.Millisecond)
	}); a != 0 {
		t.Fatalf("VAD.Process allocs = %v, want 0", a)
	}
}

func BenchmarkRingBufferWriteRead(b *testing.B) {
	rb := NewRingBuffer(4096)
	src := make([]float32, 960)
	dst := make([]float32, 960)
	b.ReportAllocs()
	for b.Loop() {
		rb.Write(src)
		rb.Read(dst)
	}
}

func BenchmarkResampler48kStereoTo16kMono(b *testing.B) {
	r := NewResampler(PresetStudio, PresetSpeech)
	src := make([]float32, 960*2)
	dst := make([]float32, r.MaxOutputSamples(len(src)))
	r.Process(dst, src)
	b.ReportAllocs()
	for b.Loop() {
		r.Process(dst, src)
	}
}

func BenchmarkFloat32ToPCM16(b *testing.B) {
	src := make([]float32, 960)
	dst := make([]byte, len(src)*2)
	b.ReportAllocs()
	for b.Loop() {
		Float32ToPCM16(dst, src)
	}
}

func BenchmarkComputeLevel(b *testing.B) {
	src := make([]float32, 960)
	b.ReportAllocs()
	for b.Loop() {
		_ = ComputeLevel(src)
	}
}

func TestRingBufferWriteAlignedMultiChannelOverflow(t *testing.T) {
	// 64-sample ring buffer with 6-channel frames -> max 10 whole frames (60 samples).
	rb := NewRingBuffer(64)
	if rb.Cap() != 64 {
		t.Fatalf("Cap = %d, want 64", rb.Cap())
	}
	in := make([]float32, 12*6) // 12 six-channel frames
	for f := range 12 {
		for c := range 6 {
			in[f*6+c] = float32(f*10 + c)
		}
	}
	written := rb.WriteAligned(in, 6)
	if written != 60 || rb.Dropped() != 12 {
		t.Fatalf("WriteAligned = %d (dropped=%d), want 60 (dropped=12)", written, rb.Dropped())
	}
	out := make([]float32, 60)
	if n := rb.Read(out); n != 60 {
		t.Fatalf("Read = %d, want 60", n)
	}
	// Channel alignment must remain intact.
	for f := range 10 {
		for c := range 6 {
			if out[f*6+c] != float32(f*10+c) {
				t.Fatalf("frame %d ch %d = %v, want %v", f, c, out[f*6+c], float32(f*10+c))
			}
		}
	}
}

type blockingStream struct {
	format       Format
	closed       chan struct{}
	closeEntered chan struct{}
	closeRelease chan struct{}
	closeExited  atomic.Bool
	once         sync.Once
}

func (b *blockingStream) Format() Format { return b.format }
func (b *blockingStream) Read([]float32) (int, error) {
	<-b.closed
	return 0, io.EOF
}
func (b *blockingStream) Close() error {
	b.once.Do(func() {
		if b.closeEntered != nil {
			close(b.closeEntered)
		}
		if b.closeRelease != nil {
			<-b.closeRelease
		}
		b.closeExited.Store(true)
		close(b.closed)
	})
	return nil
}

func TestRecorderCanceledReaderAndInFlightStartCancel(t *testing.T) {
	// 1. A canceled reader must return immediately even while another reader is
	// blocked waiting for samples.
	bs := &blockingStream{format: PresetSpeech, closed: make(chan struct{})}
	fb := NewFakeBackend(nil, func(StreamRequest) (Stream, error) { return bs, nil })
	rec, err := Open(Options{Format: PresetSpeech, Backend: fb})
	if err != nil {
		t.Fatal(err)
	}
	if err := rec.Start(); err != nil {
		t.Fatal(err)
	}

	r1Done := make(chan error, 1)
	go func() {
		buf := make([]float32, 64)
		_, err := rec.ReadFloat32(context.Background(), buf)
		r1Done <- err
	}()

	// Let reader 1 acquire readSem by probing with a canceled ctx until ErrCanceled.
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	buf := make([]float32, 64)
	if _, err := rec.ReadFloat32(canceledCtx, buf); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled reader returned %v, want context.Canceled", err)
	}
	_ = rec.Close()
	if err := <-r1Done; !errors.Is(err, io.EOF) {
		t.Fatalf("reader 1 after Close = %v, want io.EOF", err)
	}

	// 2. Stop() during an in-flight Backend.Open must cancel startup and hold
	// subsequent Stop(), Close(), and new Start() callers until the late
	// stream's Close() completes.
	openEntered := make(chan struct{})
	releaseOpen := make(chan struct{})
	closeEntered := make(chan struct{})
	releaseStreamClose := make(chan struct{})
	lateStream := &blockingStream{
		format:       PresetSpeech,
		closed:       make(chan struct{}),
		closeEntered: closeEntered,
		closeRelease: releaseStreamClose,
	}
	fbSlow := NewFakeBackend(nil, func(StreamRequest) (Stream, error) {
		close(openEntered)
		<-releaseOpen
		return lateStream, nil
	})
	rec2, err := Open(Options{Format: PresetSpeech, Backend: fbSlow})
	if err != nil {
		t.Fatal(err)
	}
	startErrCh := make(chan error, 1)
	go func() { startErrCh <- rec2.Start() }()
	<-openEntered

	stop1Done := make(chan struct{})
	go func() {
		_ = rec2.Stop()
		close(stop1Done)
	}()
	// Wait until Stop() has registered cancelStart before releasing Open().
	wait.Until(t, "Stop() to register cancelStart", func() bool {
		rec2.mu.Lock()
		c := rec2.cancelStart
		rec2.mu.Unlock()
		return c
	})
	close(releaseOpen)
	// Wait until Start() is actively blocked inside lateStream.Close().
	<-closeEntered

	// A second Stop() entering during lateStream.Close() must NOT return early.
	stop2Done := make(chan struct{})
	go func() {
		_ = rec2.Stop()
		close(stop2Done)
	}()
	// Wait deterministically until both Stop() goroutines are blocked on startDone,
	// failing immediately if either returns early while lateStream.Close() is blocked.
	wait.Until(t, "both Stop() calls to block on startDone", func() bool {
		select {
		case <-stop1Done:
			t.Fatal("first Stop returned while late stream.Close was blocked")
		case <-stop2Done:
			t.Fatal("second Stop returned while late stream.Close was blocked")
		default:
		}
		return rec2.startWaiters.Load() >= 2
	})
	// A new Start() entering during lateStream.Close() must NOT overlap cleanup.
	if err := rec2.Start(); !errors.Is(err, ErrAlreadyStarted) {
		t.Fatalf("Start during late-stream cleanup = %v, want ErrAlreadyStarted", err)
	}
	select {
	case <-stop1Done:
		t.Fatal("first Stop returned while late stream.Close was blocked")
	case <-stop2Done:
		t.Fatal("second Stop returned while late stream.Close was blocked")
	default:
	}

	// Release stream.Close() and verify both Stop() calls complete only after exit.
	close(releaseStreamClose)
	<-stop1Done
	<-stop2Done
	if !lateStream.closeExited.Load() {
		t.Fatal("Recorder.Stop returned before late stream.Close finished")
	}
	if err := <-startErrCh; !errors.Is(err, context.Canceled) {
		t.Fatalf("Start after Stop during Open = %v, want context.Canceled", err)
	}

	// 3. closeAsync() before Start() must prevent Start() from opening hardware.
	rec3, err := Open(Options{Format: PresetSpeech, Backend: fb})
	if err != nil {
		t.Fatal(err)
	}
	rec3.closeAsync()
	if err := rec3.Start(); !errors.Is(err, ErrClosed) {
		t.Fatalf("Start after closeAsync = %v, want ErrClosed", err)
	}
}

func TestBuiltInMicRequest(t *testing.T) {
	for _, builtIn := range []bool{false, true} {
		backend := NewFakeBackend(nil, func(req StreamRequest) (Stream, error) {
			if req.BuiltInMic != builtIn {
				t.Errorf("BuiltInMic = %v, want %v", req.BuiltInMic, builtIn)
			}
			return nil, ErrNoDevice
		})
		rec, err := Open(Options{Backend: backend, BuiltInMic: builtIn})
		if err != nil {
			t.Fatal(err)
		}
		if err := rec.Start(); !errors.Is(err, ErrNoDevice) {
			t.Fatal(err)
		}
		rec.Close()
	}
}
