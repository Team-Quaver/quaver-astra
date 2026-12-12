package audiocapture

import "sync/atomic"

// RingBuffer is a lock-free single-producer single-consumer (SPSC) ring buffer
// of float32 samples. It is designed so the real-time capture goroutine can
// push samples with zero allocations and zero mutex contention while a consumer
// goroutine drains samples for disk I/O, network streaming, or transcription.
//
// Write must be called by at most one producer goroutine at a time; Read must
// be called by at most one consumer goroutine at a time. Available, Cap, and
// Dropped are safe from any goroutine.
type RingBuffer struct {
	buf  []float32
	mask uint64

	// Cache-line padding separates producer-hot and consumer-hot atomics to
	// avoid false sharing across CPU cores.
	_       [56]byte
	write   atomic.Uint64
	dropped atomic.Uint64
	_       [48]byte
	read    atomic.Uint64
	_       [56]byte
}

// NewRingBuffer allocates a lock-free SPSC RingBuffer with capacity rounded up
// to the next power of two >= minSamples (at least 64).
func NewRingBuffer(minSamples int) *RingBuffer {
	capPow2 := uint64(64)
	for capPow2 < uint64(minSamples) {
		capPow2 <<= 1
	}
	return &RingBuffer{
		buf:  make([]float32, capPow2),
		mask: capPow2 - 1,
	}
}

// Cap returns the maximum number of float32 samples the buffer can hold.
func (r *RingBuffer) Cap() int { return len(r.buf) }

// Available returns the number of float32 samples currently readable.
func (r *RingBuffer) Available() int {
	w := r.write.Load()
	rd := r.read.Load()
	if w < rd {
		return 0
	}
	return int(w - rd)
}

// Dropped returns the cumulative number of float32 samples dropped because the
// consumer fell behind and the buffer was full.
func (r *RingBuffer) Dropped() uint64 { return r.dropped.Load() }

// Reset clears any buffered samples and resets the drop counter. Call only when
// neither Write nor Read is running concurrently.
func (r *RingBuffer) Reset() {
	w := r.write.Load()
	r.read.Store(w)
	r.dropped.Store(0)
}

// Write appends as many samples from src as fit without overwriting unread data.
// Any overflow samples are counted in Dropped. It returns the number of samples
// written. Write never allocates and never blocks.
func (r *RingBuffer) Write(src []float32) int {
	return r.WriteAligned(src, 1)
}

// WriteAligned appends whole stride-sample frames from src without overwriting
// unread data or splitting a multi-channel frame across an overflow boundary.
// Any dropped samples are counted in Dropped. Never allocates and never blocks.
func (r *RingBuffer) WriteAligned(src []float32, stride int) int {
	if stride < 1 {
		stride = 1
	}
	n := len(src) - len(src)%stride
	if n == 0 {
		return 0
	}
	w := r.write.Load()
	rd := r.read.Load()
	free := len(r.buf) - int(w-rd)
	free -= free % stride
	if free <= 0 {
		r.dropped.Add(uint64(n))
		return 0
	}
	take := n
	if take > free {
		r.dropped.Add(uint64(n - free))
		take = free
	}
	pos := int(w & r.mask)
	first := len(r.buf) - pos
	if first > take {
		first = take
	}
	copy(r.buf[pos:pos+first], src[:first])
	if take > first {
		copy(r.buf[0:take-first], src[first:take])
	}
	r.write.Store(w + uint64(take))
	return take
}

// Read copies up to len(dst) samples into dst and advances the read cursor.
// It returns the number of samples read (0 if empty). Read never allocates and
// never blocks.
func (r *RingBuffer) Read(dst []float32) int {
	if len(dst) == 0 {
		return 0
	}
	w := r.write.Load()
	rd := r.read.Load()
	avail := int(w - rd)
	if avail <= 0 {
		return 0
	}
	take := len(dst)
	if take > avail {
		take = avail
	}
	pos := int(rd & r.mask)
	first := len(r.buf) - pos
	if first > take {
		first = take
	}
	copy(dst[:first], r.buf[pos:pos+first])
	if take > first {
		copy(dst[first:take], r.buf[0:take-first])
	}
	r.read.Store(rd + uint64(take))
	return take
}
