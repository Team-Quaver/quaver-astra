package aac

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"unsafe"
)

// nativePacket owns a pair of C-allocated buffers for one AAC packet:
// the raw packet bytes (data) and its AudioStreamPacketDescription (desc).
type nativePacket struct {
	data     unsafe.Pointer
	desc     unsafe.Pointer
	size     uint32
	channels uint32
}

func (p nativePacket) valid() bool {
	return p.data != nil && p.desc != nil && p.size > 0
}

// allocNativePacket allocates C memory for packet bytes and its packet
// description, initializes both, and cleans up partial allocations on error.
func allocNativePacket(
	packet []byte,
	channels uint32,
	descSize uintptr,
	malloc func(uintptr) unsafe.Pointer,
	free func(unsafe.Pointer),
	initDesc func(unsafe.Pointer, uint32),
) (nativePacket, error) {
	if len(packet) == 0 {
		return nativePacket{}, errors.New("aac: empty packet")
	}
	if uint64(len(packet)) > math.MaxUint32 {
		return nativePacket{}, errors.New("aac: packet too large")
	}
	inData := malloc(uintptr(len(packet)))
	if inData == nil {
		return nativePacket{}, errors.New("aac: out of memory staging packet")
	}
	inDesc := malloc(descSize)
	if inDesc == nil {
		if free != nil {
			free(inData)
		}
		return nativePacket{}, errors.New("aac: out of memory allocating packet description")
	}
	copy(unsafe.Slice((*byte)(inData), len(packet)), packet)
	size := uint32(len(packet))
	if initDesc != nil {
		initDesc(inDesc, size)
	}
	return nativePacket{
		data:     inData,
		desc:     inDesc,
		size:     size,
		channels: channels,
	}, nil
}

// converterInputState tracks native AudioConverter input buffers across
// AudioConverterComplexInputDataProc callbacks without referencing *codec,
// so runtime.AddCleanup can dispose the converter when *codec is collected.
//
// Per Apple's AudioConverterComplexInputDataProc contract, a packet handed
// to the converter (delivered) must remain valid until the callback hands
// over a subsequent packet, or until AudioConverterReset or
// AudioConverterDispose completes. No lock is held while invoking native
// AudioConverter functions or free.
type converterInputState struct {
	mu        sync.Mutex
	converter uintptr
	disposed  bool
	free      func(unsafe.Pointer)
	delivered nativePacket
	pending   nativePacket
}

func newConverterInputState(converter uintptr, free func(unsafe.Pointer)) *converterInputState {
	return &converterInputState{
		converter: converter,
		free:      free,
	}
}

func (s *converterInputState) releasePacket(pkt nativePacket) {
	if s.free == nil {
		return
	}
	if pkt.data != nil {
		s.free(pkt.data)
	}
	if pkt.desc != nil {
		s.free(pkt.desc)
	}
}

// stagePending installs pkt for the next input callback and returns the
// converter handle. Previously delivered buffers remain untouched until
// deliverNext hands over pkt. If already disposed, pkt is freed immediately.
func (s *converterInputState) stagePending(pkt nativePacket) (uintptr, bool) {
	s.mu.Lock()
	if s.disposed || s.converter == 0 {
		s.mu.Unlock()
		s.releasePacket(pkt)
		return 0, false
	}
	oldPending := s.pending
	s.pending = pkt
	converter := s.converter
	s.mu.Unlock()
	s.releasePacket(oldPending)
	return converter, true
}

// discardPending frees any staged packet not consumed by an input callback,
// leaving the previously delivered packet alive.
func (s *converterInputState) discardPending() {
	s.mu.Lock()
	pkt := s.pending
	s.pending = nativePacket{}
	s.mu.Unlock()
	s.releasePacket(pkt)
}

// deliverNext hands over the staged packet to the converter callback.
// When a new packet is delivered, the previously delivered packet is freed.
// When no pending packet exists (for example, a second callback within the
// same FillComplexBuffer call), the currently delivered packet stays alive
// until a subsequent delivery, reset, or dispose.
func (s *converterInputState) deliverNext() (nativePacket, bool) {
	s.mu.Lock()
	if s.disposed || !s.pending.valid() {
		s.mu.Unlock()
		return nativePacket{}, false
	}
	prev := s.delivered
	next := s.pending
	s.delivered = next
	s.pending = nativePacket{}
	s.mu.Unlock()
	s.releasePacket(prev)
	return next, true
}

// reset runs resetConverter without holding s.mu, then frees any previously
// delivered packet once the converter has reset.
func (s *converterInputState) reset(resetConverter func(uintptr)) {
	s.mu.Lock()
	if s.disposed || s.converter == 0 {
		s.mu.Unlock()
		return
	}
	converter := s.converter
	s.mu.Unlock()

	if resetConverter != nil {
		resetConverter(converter)
	}

	s.mu.Lock()
	prev := s.delivered
	s.delivered = nativePacket{}
	s.mu.Unlock()
	s.releasePacket(prev)
}

// dispose tears down the converter once without holding s.mu, then frees
// any retained native input buffers. Calling dispose more than once is a no-op.
func (s *converterInputState) dispose(disposeConverter func(uintptr)) {
	s.mu.Lock()
	if s.disposed {
		s.mu.Unlock()
		return
	}
	s.disposed = true
	converter := s.converter
	s.converter = 0
	s.mu.Unlock()

	if converter != 0 && disposeConverter != nil {
		disposeConverter(converter)
	}

	s.mu.Lock()
	delivered := s.delivered
	pending := s.pending
	s.delivered = nativePacket{}
	s.pending = nativePacket{}
	s.mu.Unlock()

	s.releasePacket(delivered)
	s.releasePacket(pending)
}

// decodedStereoFrames validates the stereo frame count returned by
// AudioConverterFillComplexBuffer against the length of a stereo float32
// output slice (2 samples per frame).
func decodedStereoFrames(packets uint32, pcmLen int) (int, error) {
	if packets == 0 {
		return 0, errors.New("aac: decoder produced no frames")
	}
	maxFrames := pcmLen / 2
	if maxFrames <= 0 || uint64(packets) > uint64(maxFrames) {
		return 0, fmt.Errorf("aac: decoder returned %d frames, exceeding stereo buffer capacity %d", packets, maxFrames)
	}
	return int(packets), nil
}
