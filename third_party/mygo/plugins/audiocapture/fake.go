package audiocapture

import (
	"io"
	"math"
	"sync"
	"sync/atomic"
	"time"
)

// FakeBackend is an in-memory [Backend] for deterministic unit testing and
// audio pipeline simulation without physical microphone hardware.
type FakeBackend struct {
	mu      sync.Mutex
	devices []Device
	openFn  func(StreamRequest) (Stream, error)
}

// NewFakeBackend creates a FakeBackend reporting devices and delegating Open to
// openFn.
func NewFakeBackend(devices []Device, openFn func(StreamRequest) (Stream, error)) *FakeBackend {
	return &FakeBackend{
		devices: append([]Device(nil), devices...),
		openFn:  openFn,
	}
}

// Devices returns the fake backend's configured devices.
func (b *FakeBackend) Devices() ([]Device, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]Device(nil), b.devices...), nil
}

// Open invokes the configured stream factory.
func (b *FakeBackend) Open(req StreamRequest) (Stream, error) {
	if b.openFn == nil {
		return nil, ErrNoDevice
	}
	return b.openFn(req)
}

// NewToneBackend returns a FakeBackend that synthesizes a continuous sine wave
// at freqHz and amplitude amp in nativeFmt. When realtime is true, Read paces
// itself to wall-clock time; when false, Read produces frames immediately (for
// fast, deterministic unit tests). When maxFrames > 0, the stream ends cleanly
// with io.EOF after emitting maxFrames.
func NewToneBackend(freqHz float64, amp float32, nativeFmt Format, maxFrames int64, realtime bool) *FakeBackend {
	f, err := nativeFmt.normalize()
	if err != nil {
		f = PresetStudio
	}
	dev := Device{
		ID:         "fake-tone",
		Name:       "Fake Tone Generator",
		Kind:       KindMicrophone,
		Channels:   f.Channels,
		SampleRate: f.SampleRate,
		IsDefault:  true,
	}
	return NewFakeBackend([]Device{dev}, func(req StreamRequest) (Stream, error) {
		return &toneStream{
			format:    f,
			freqHz:    freqHz,
			amp:       amp,
			maxFrames: maxFrames,
			realtime:  realtime,
			closedCh:  make(chan struct{}),
		}, nil
	})
}

type toneStream struct {
	format    Format
	freqHz    float64
	amp       float32
	maxFrames int64
	realtime  bool
	pos       int64
	closed    atomic.Bool
	closedCh  chan struct{}
	closeOnce sync.Once
}

func (s *toneStream) Format() Format { return s.format }

func (s *toneStream) Read(dst []float32) (int, error) {
	if s.closed.Load() {
		return 0, io.EOF
	}
	ch := s.format.Channels
	frames := len(dst) / ch
	if frames == 0 {
		return 0, nil
	}
	if s.maxFrames > 0 {
		rem := s.maxFrames - s.pos
		if rem <= 0 {
			return 0, io.EOF
		}
		if int64(frames) > rem {
			frames = int(rem)
		}
	}
	if s.realtime {
		t := time.NewTimer(s.format.DurationForFrames(int64(frames)))
		select {
		case <-t.C:
		case <-s.closedCh:
			t.Stop()
			return 0, io.EOF
		}
	}
	w := 2 * math.Pi * s.freqHz / float64(s.format.SampleRate)
	for i := range frames {
		v := s.amp * float32(math.Sin(w*float64(s.pos+int64(i))))
		base := i * ch
		for c := range ch {
			dst[base+c] = v
		}
	}
	s.pos += int64(frames)
	return frames * ch, nil
}

func (s *toneStream) Close() error {
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		close(s.closedCh)
	})
	return nil
}

// NewSliceBackend returns a FakeBackend that replays the exact interleaved
// float32 samples in nativeFmt and then returns io.EOF. Useful for testing VAD,
// resampling, WAV output, and metering deterministically.
func NewSliceBackend(nativeFmt Format, samples []float32) *FakeBackend {
	f, err := nativeFmt.normalize()
	if err != nil {
		f = PresetSpeech
	}
	data := append([]float32(nil), samples...)
	dev := Device{
		ID:         "fake-slice",
		Name:       "Fake Slice Source",
		Kind:       KindMicrophone,
		Channels:   f.Channels,
		SampleRate: f.SampleRate,
		IsDefault:  true,
	}
	return NewFakeBackend([]Device{dev}, func(req StreamRequest) (Stream, error) {
		return &sliceStream{format: f, data: data}, nil
	})
}

type sliceStream struct {
	format Format
	data   []float32
	offset int
	closed atomic.Bool
}

func (s *sliceStream) Format() Format { return s.format }

func (s *sliceStream) Read(dst []float32) (int, error) {
	if s.closed.Load() || s.offset >= len(s.data) {
		return 0, io.EOF
	}
	ch := s.format.Channels
	avail := len(s.data) - s.offset
	take := min(len(dst)/ch*ch, avail/ch*ch)
	if take == 0 {
		return 0, io.EOF
	}
	copy(dst[:take], s.data[s.offset:s.offset+take])
	s.offset += take
	return take, nil
}

func (s *sliceStream) Close() error {
	s.closed.Store(true)
	return nil
}
