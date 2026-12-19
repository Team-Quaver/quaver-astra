package audio

import (
	"io"
	"sync"
)

// A memSource reads a sound's samples.
type memSource struct {
	samples    []float32
	channels   int
	pos        int // sample
	loop       bool
	start, end int64 // the frames looped, end 0 for all
}

func (s *memSource) read(dst []float32) (int, bool) {
	n := 0
	for n < len(dst) {
		limit := len(s.samples)
		if s.loop && s.end > 0 {
			limit = min(limit, int(s.end)*s.channels)
		}
		if s.pos >= limit {
			if !s.loop || limit == 0 {
				return n / s.channels, true
			}
			s.pos = int(s.start) * s.channels
			if s.pos >= limit {
				s.pos = 0
			}
		}
		c := copy(dst[n:], s.samples[s.pos:limit])
		c -= c % s.channels
		if c == 0 {
			break
		}
		n += c
		s.pos += c
	}
	return n / s.channels, false
}

func (s *memSource) err() error { return nil }

func (s *memSource) seek(frame int64, _ bool) {
	s.pos = int(min(frame*int64(s.channels), int64(len(s.samples))))
}

func (s *memSource) setLoop(loop bool, start, end int64) {
	s.loop, s.start, s.end = loop, start, end
}
func (s *memSource) close() {}

// decodeFrames is how many frames a stream's decoder decodes at a time.
const decodeFrames = 2048

// A stream decodes ahead of a voice on a goroutine of its own, into a ring
// the voice reads without waiting. The decoder fills the ring and sleeps
// until a quarter of it is free, waking a few times a second.
type stream struct {
	d        Decoder
	channels int // of d
	keep     int // channels kept: 1 or 2

	mu        sync.Mutex
	cond      sync.Cond
	ring      []float32 // frames of keep channels
	r, n      int       // where the next sample is read, and how many there are
	loop      bool
	start     int64 // the frames looped, end 0 for all
	end       int64
	pos       int64 // the frame d decodes next
	wrap      bool  // d decoded to the loop's end: it goes on from its start
	atEOF     bool  // d reached its end
	decodeErr error // the first non-EOF error from d
	seekTo    int64 // where to seek d next, or -1
	clearErr  bool  // whether that seek is an explicit seek that clears errors
	gen       int   // counts seeks, to drop what was decoded before one
	closed    bool
	full      bool // the decoder sleeps until a quarter of the ring is free
}

func newStream(d Decoder) *stream {
	ch := max(d.Channels(), 1)
	s := &stream{d: d, channels: ch, keep: min(ch, 2), seekTo: -1}
	s.cond.L = &s.mu
	// About a second ahead, and a quarter holds what the decoder decodes.
	frames := max(d.SampleRate(), 4*decodeFrames)
	s.ring = make([]float32, frames*s.keep)
	go s.decode()
	return s
}

func (s *stream) decode() {
	buf := make([]float32, decodeFrames*s.channels)
	var kept []float32
	if s.keep != s.channels {
		kept = make([]float32, decodeFrames*s.keep)
	}
	s.mu.Lock()
	for {
		for !s.closed && s.seekTo < 0 && !s.wrap && (s.atEOF && !s.loop || s.full) {
			s.cond.Wait()
		}
		if s.closed {
			// Close can call back into the player, as Read and SetPosition can.
			s.mu.Unlock()
			if c, ok := s.d.(io.Closer); ok {
				c.Close()
			}
			return
		}
		if s.seekTo >= 0 || s.wrap || s.atEOF {
			// A seek, or a loop back to its start.
			clearErr := s.seekTo >= 0 && s.clearErr
			to := s.seekTo
			if to < 0 {
				to = s.start
			}
			s.seekTo, s.clearErr, s.wrap = -1, false, false
			gen := s.gen
			s.mu.Unlock()
			err := s.d.SetPosition(to)
			s.mu.Lock()
			if gen == s.gen {
				// Where it cannot go, the stream ends.
				if err == nil && clearErr {
					s.decodeErr = nil
				} else if err != io.EOF && s.decodeErr == nil {
					s.decodeErr = err
				}
				s.atEOF = err != nil
				s.loop = s.loop && err == nil
				s.pos = to
			}
			continue
		}
		if len(s.ring)-s.n < decodeFrames*s.keep {
			s.full = true
			continue
		}
		gen := s.gen
		s.mu.Unlock()
		n, err := s.d.Read(buf)
		n -= n % s.channels
		samples := buf[:n]
		if kept != nil {
			k := 0
			for i := 0; i < n; i += s.channels {
				k += copy(kept[k:], buf[i:i+s.keep])
			}
			samples = kept[:k]
		}
		s.mu.Lock()
		if gen != s.gen {
			// Seeked meanwhile.
			continue
		}
		frames := int64(n / s.channels)
		if s.loop && s.end > 0 && s.pos+frames >= s.end {
			// Past the loop's end: what is before it, then its start.
			samples = samples[:max(s.end-s.pos, 0)*int64(s.keep)]
			s.wrap = true
		}
		s.pos += frames
		for len(samples) > 0 {
			w := (s.r + s.n) % len(s.ring)
			c := copy(s.ring[w:min(len(s.ring), w+len(s.ring)-s.n)], samples)
			s.n += c
			samples = samples[c:]
		}
		if err != nil || n == 0 {
			// The end, or an error, which ends the stream as well.
			if err != nil && err != io.EOF && s.decodeErr == nil {
				s.decodeErr = err
			}
			s.atEOF = true
			if err != io.EOF && err != nil || n == 0 && err == nil {
				// A decoder that fails or makes no progress loops no more.
				s.loop = false
				if err != nil && err != io.EOF {
					s.wrap = false
				}
			}
		}
	}
}

func (s *stream) err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.decodeErr
}

func (s *stream) read(dst []float32) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	want := min(len(dst), s.n)
	want -= want % s.keep
	got := 0
	for got < want {
		c := copy(dst[got:want], s.ring[s.r:])
		got += c
		s.r = (s.r + c) % len(s.ring)
		s.n -= c
	}
	if s.full && len(s.ring)-s.n >= len(s.ring)/4 {
		s.full = false
		s.cond.Signal()
	}
	ended := got < len(dst)/s.keep*s.keep && s.n == 0 && s.atEOF && !s.loop && s.seekTo < 0
	return got / s.keep, ended
}

func (s *stream) seek(frame int64, clearErr bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seekTo = frame
	s.clearErr = clearErr
	s.atEOF, s.wrap = false, false
	s.r, s.n = 0, 0
	s.gen++
	s.full = false
	s.cond.Signal()
}

func (s *stream) setLoop(loop bool, start, end int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.wrap && !loop {
		// Looping no more at its end: from there, where it decoded past.
		s.wrap, s.seekTo, s.clearErr = false, s.end, false
	}
	s.loop, s.start, s.end = loop, start, end
	s.cond.Signal()
}

func (s *stream) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.cond.Signal()
}
