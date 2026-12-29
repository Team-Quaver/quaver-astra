package aac

import (
	"bytes"
	"fmt"
	"slices"
	"sync"
	"testing"
	"unsafe"
)

type fakeDesc struct {
	startOffset            int64
	variableFramesInPacket uint32
	dataByteSize           uint32
}

type fakeNativeAllocator struct {
	t         *testing.T
	mu        sync.Mutex
	nextID    int
	failOn    map[int]bool
	live      map[unsafe.Pointer][]uint64
	labels    map[unsafe.Pointer]string
	freed     []string
	events    []string
	doubleErr string
}

func newFakeNativeAllocator(t *testing.T) *fakeNativeAllocator {
	t.Helper()
	return &fakeNativeAllocator{
		t:      t,
		failOn: make(map[int]bool),
		live:   make(map[unsafe.Pointer][]uint64),
		labels: make(map[unsafe.Pointer]string),
	}
}

func (a *fakeNativeAllocator) malloc(size uintptr) unsafe.Pointer {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.nextID++
	id := a.nextID
	if a.failOn[id] {
		return nil
	}
	words := make([]uint64, max(1, (int(size)+7)/8))
	ptr := unsafe.Pointer(&words[0])
	label := fmt.Sprintf("alloc#%d", id)
	a.live[ptr] = words
	a.labels[ptr] = label
	return ptr
}

func (a *fakeNativeAllocator) free(ptr unsafe.Pointer) {
	a.mu.Lock()
	defer a.mu.Unlock()
	label, known := a.labels[ptr]
	if !known {
		a.doubleErr = fmt.Sprintf("free of unknown pointer %p", ptr)
		return
	}
	if _, alive := a.live[ptr]; !alive {
		a.doubleErr = fmt.Sprintf("double free of %s", label)
		return
	}
	delete(a.live, ptr)
	a.freed = append(a.freed, label)
	a.events = append(a.events, "free:"+label)
}

func (a *fakeNativeAllocator) recordEvent(ev string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, ev)
}

func (a *fakeNativeAllocator) isAlive(ptr unsafe.Pointer) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, ok := a.live[ptr]
	return ok
}

func (a *fakeNativeAllocator) label(ptr unsafe.Pointer) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.labels[ptr]
}

func (a *fakeNativeAllocator) liveCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.live)
}

func (a *fakeNativeAllocator) snapshotEvents() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.events)
}

func (a *fakeNativeAllocator) checkClean() {
	a.t.Helper()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.doubleErr != "" {
		a.t.Fatalf("allocator error: %s", a.doubleErr)
	}
}

func initFakeDesc(ptr unsafe.Pointer, size uint32) {
	*(*fakeDesc)(ptr) = fakeDesc{dataByteSize: size}
}

// simulateDecode mirrors codec.Decode's staging, output allocation, fill, and
// defer-discard sequence without requiring AudioToolbox.
func simulateDecode(
	state *converterInputState,
	alloc *fakeNativeAllocator,
	packet []byte,
	channels uint32,
	fill func(converter uintptr),
) error {
	pkt, err := allocNativePacket(packet, channels, unsafe.Sizeof(fakeDesc{}), alloc.malloc, alloc.free, initFakeDesc)
	if err != nil {
		return err
	}
	converter, ok := state.stagePending(pkt)
	if !ok {
		return fmt.Errorf("disposed")
	}
	defer state.discardPending()

	outData := alloc.malloc(FrameLength * 2 * 2 * 4)
	if outData == nil {
		return fmt.Errorf("out of memory for decoded packet")
	}
	defer alloc.free(outData)

	if fill != nil {
		fill(converter)
	}
	return nil
}

// 1. First packet handed over in callback must stay alive after Decode exits.
func TestConverterInputStateFirstPacketSurvivesDecodeExit(t *testing.T) {
	alloc := newFakeNativeAllocator(t)
	state := newConverterInputState(0x1001, alloc.free)

	payload := []byte{0xde, 0xad, 0xbe, 0xef}
	var delivered nativePacket
	err := simulateDecode(state, alloc, payload, 2, func(conv uintptr) {
		if conv != 0x1001 {
			t.Fatalf("converter = %#x, want 0x1001", conv)
		}
		var ok bool
		delivered, ok = state.deliverNext()
		if !ok {
			t.Fatal("deliverNext() returned false on first callback")
		}
		gotBytes := unsafe.Slice((*byte)(delivered.data), delivered.size)
		if !bytes.Equal(gotBytes, payload) {
			t.Fatalf("delivered bytes = %x, want %x", gotBytes, payload)
		}
		desc := *(*fakeDesc)(delivered.desc)
		if desc != (fakeDesc{dataByteSize: uint32(len(payload))}) {
			t.Fatalf("delivered desc = %+v, want dataByteSize=%d", desc, len(payload))
		}
	})
	if err != nil {
		t.Fatalf("simulateDecode() error = %v", err)
	}
	alloc.checkClean()

	if !alloc.isAlive(delivered.data) || !alloc.isAlive(delivered.desc) {
		t.Fatalf("first delivered packet was freed on Decode exit: dataAlive=%v descAlive=%v",
			alloc.isAlive(delivered.data), alloc.isAlive(delivered.desc))
	}
	if got := alloc.liveCount(); got != 2 {
		t.Fatalf("live allocations after Decode = %d, want 2 (data + desc)", got)
	}

	state.dispose(func(uintptr) {})
	alloc.checkClean()
	if got := alloc.liveCount(); got != 0 {
		t.Fatalf("live allocations after dispose = %d, want 0", got)
	}
}

// 2. If the next Fill returns without invoking the input callback, the
// previously delivered packet stays alive and the unconsumed pending packet is
// freed when Decode exits.
func TestConverterInputStateFillWithoutCallbackKeepsDeliveredFreesPending(t *testing.T) {
	alloc := newFakeNativeAllocator(t)
	state := newConverterInputState(0x1002, alloc.free)

	var p1 nativePacket
	if err := simulateDecode(state, alloc, []byte{1, 2, 3}, 2, func(uintptr) {
		var ok bool
		p1, ok = state.deliverNext()
		if !ok {
			t.Fatal("first deliverNext() failed")
		}
	}); err != nil {
		t.Fatalf("first Decode error = %v", err)
	}

	// Second Decode stages P2, but Fill returns without calling deliverNext.
	if err := simulateDecode(state, alloc, []byte{4, 5, 6, 7}, 2, func(uintptr) {
		// Intentionally do not invoke state.deliverNext().
	}); err != nil {
		t.Fatalf("second Decode error = %v", err)
	}
	alloc.checkClean()

	if !alloc.isAlive(p1.data) || !alloc.isAlive(p1.desc) {
		t.Fatalf("P1 was freed even though second Fill did not invoke callback: dataAlive=%v descAlive=%v",
			alloc.isAlive(p1.data), alloc.isAlive(p1.desc))
	}
	if got := alloc.liveCount(); got != 2 {
		t.Fatalf("live allocations = %d, want 2 (only P1 data + desc; P2 pending and outData must be freed)", got)
	}

	state.dispose(func(uintptr) {})
	alloc.checkClean()
	if got := alloc.liveCount(); got != 0 {
		t.Fatalf("live allocations after dispose = %d, want 0", got)
	}
}

// 3. Allocation failures before Fill must keep previously delivered buffers
// alive and free any partially allocated buffers cleanly.
func TestConverterInputStateAllocFailureBeforeFillKeepsDelivered(t *testing.T) {
	t.Run("packet data alloc failure keeps delivered", func(t *testing.T) {
		alloc := newFakeNativeAllocator(t)
		state := newConverterInputState(0x1002, alloc.free)

		var p1 nativePacket
		if err := simulateDecode(state, alloc, []byte{1, 2}, 2, func(uintptr) {
			var ok bool
			p1, ok = state.deliverNext()
			if !ok {
				t.Fatal("first deliverNext() failed")
			}
		}); err != nil {
			t.Fatalf("first Decode error = %v", err)
		}

		// Alloc #1..#3 were P1.data, P1.desc, out1.
		// Next Decode: #4 is P2.data (fails).
		alloc.failOn[4] = true
		if err := simulateDecode(state, alloc, []byte{3, 4}, 2, func(uintptr) {
			t.Fatal("Fill should not run after packet data alloc failure")
		}); err == nil {
			t.Fatal("expected error on packet data allocation failure")
		}
		alloc.checkClean()

		if !alloc.isAlive(p1.data) || !alloc.isAlive(p1.desc) {
			t.Fatalf("P1 freed on packet data OOM: dataAlive=%v descAlive=%v",
				alloc.isAlive(p1.data), alloc.isAlive(p1.desc))
		}
		if got := alloc.liveCount(); got != 2 {
			t.Fatalf("live allocations after packet data OOM = %d, want 2", got)
		}

		state.dispose(func(uintptr) {})
		alloc.checkClean()
		if got := alloc.liveCount(); got != 0 {
			t.Fatalf("live allocations after dispose = %d, want 0", got)
		}
	})

	t.Run("desc alloc failure frees packet data", func(t *testing.T) {
		alloc := newFakeNativeAllocator(t)
		state := newConverterInputState(0x1003, alloc.free)

		var p1 nativePacket
		if err := simulateDecode(state, alloc, []byte{1, 2}, 2, func(uintptr) {
			var ok bool
			p1, ok = state.deliverNext()
			if !ok {
				t.Fatal("first deliverNext() failed")
			}
		}); err != nil {
			t.Fatalf("first Decode error = %v", err)
		}

		// Alloc #1..#3 were P1.data, P1.desc, out1.
		// Next Decode: #4 is P2.data (succeeds), #5 is P2.desc (fails).
		alloc.failOn[5] = true
		if err := simulateDecode(state, alloc, []byte{3, 4}, 2, func(uintptr) {
			t.Fatal("Fill should not run after desc alloc failure")
		}); err == nil {
			t.Fatal("expected error on desc allocation failure")
		}
		alloc.checkClean()

		if !alloc.isAlive(p1.data) || !alloc.isAlive(p1.desc) {
			t.Fatalf("P1 freed on desc OOM: dataAlive=%v descAlive=%v",
				alloc.isAlive(p1.data), alloc.isAlive(p1.desc))
		}
		if got := alloc.liveCount(); got != 2 {
			t.Fatalf("live allocations after desc OOM = %d, want 2 (P2.data must be freed)", got)
		}

		state.dispose(func(uintptr) {})
		alloc.checkClean()
		if got := alloc.liveCount(); got != 0 {
			t.Fatalf("live allocations after dispose = %d, want 0", got)
		}
	})

	t.Run("output alloc failure frees staged pending packet", func(t *testing.T) {
		alloc := newFakeNativeAllocator(t)
		state := newConverterInputState(0x1004, alloc.free)

		var p1 nativePacket
		if err := simulateDecode(state, alloc, []byte{1, 2}, 2, func(uintptr) {
			var ok bool
			p1, ok = state.deliverNext()
			if !ok {
				t.Fatal("first deliverNext() failed")
			}
		}); err != nil {
			t.Fatalf("first Decode error = %v", err)
		}

		// Alloc #1..#3 were P1.data, P1.desc, out1.
		// Next Decode: #4 is P2.data, #5 is P2.desc, #6 is out2 (fails).
		alloc.failOn[6] = true
		if err := simulateDecode(state, alloc, []byte{3, 4}, 2, func(uintptr) {
			t.Fatal("Fill should not run after output alloc failure")
		}); err == nil {
			t.Fatal("expected error on output allocation failure")
		}
		alloc.checkClean()

		if !alloc.isAlive(p1.data) || !alloc.isAlive(p1.desc) {
			t.Fatalf("P1 freed on output OOM: dataAlive=%v descAlive=%v",
				alloc.isAlive(p1.data), alloc.isAlive(p1.desc))
		}
		if got := alloc.liveCount(); got != 2 {
			t.Fatalf("live allocations after output OOM = %d, want 2 (P2 pending must be freed)", got)
		}

		state.dispose(func(uintptr) {})
		alloc.checkClean()
		if got := alloc.liveCount(); got != 0 {
			t.Fatalf("live allocations after dispose = %d, want 0", got)
		}
	})
}

// 4. When the next callback delivers P2, P1 is freed inside that delivery and
// P2 stays alive after Decode exits.
func TestConverterInputStateSecondCallbackReplacesAndFreesPrevious(t *testing.T) {
	alloc := newFakeNativeAllocator(t)
	state := newConverterInputState(0x1005, alloc.free)

	var p1, p2 nativePacket
	if err := simulateDecode(state, alloc, []byte{0x11, 0x22}, 2, func(uintptr) {
		var ok bool
		p1, ok = state.deliverNext()
		if !ok {
			t.Fatal("first deliverNext() failed")
		}
	}); err != nil {
		t.Fatalf("first Decode error = %v", err)
	}

	if err := simulateDecode(state, alloc, []byte{0x33, 0x44, 0x55}, 2, func(uintptr) {
		// Before deliverNext runs inside Fill, P1 must STILL be alive!
		if !alloc.isAlive(p1.data) || !alloc.isAlive(p1.desc) {
			t.Fatalf("P1 was freed before second input callback fired: dataAlive=%v descAlive=%v",
				alloc.isAlive(p1.data), alloc.isAlive(p1.desc))
		}
		var ok bool
		p2, ok = state.deliverNext()
		if !ok {
			t.Fatal("second deliverNext() failed")
		}
		// Immediately after deliverNext hands over P2, P1 must be freed and P2 alive.
		if alloc.isAlive(p1.data) || alloc.isAlive(p1.desc) {
			t.Fatalf("P1 was not freed when second callback delivered P2: dataAlive=%v descAlive=%v",
				alloc.isAlive(p1.data), alloc.isAlive(p1.desc))
		}
		if !alloc.isAlive(p2.data) || !alloc.isAlive(p2.desc) {
			t.Fatalf("P2 is not alive after delivery: dataAlive=%v descAlive=%v",
				alloc.isAlive(p2.data), alloc.isAlive(p2.desc))
		}
	}); err != nil {
		t.Fatalf("second Decode error = %v", err)
	}
	alloc.checkClean()

	if !alloc.isAlive(p2.data) || !alloc.isAlive(p2.desc) {
		t.Fatalf("P2 was freed on second Decode exit: dataAlive=%v descAlive=%v",
			alloc.isAlive(p2.data), alloc.isAlive(p2.desc))
	}
	if got := alloc.liveCount(); got != 2 {
		t.Fatalf("live allocations = %d, want 2 (only P2 data + desc)", got)
	}

	state.dispose(func(uintptr) {})
	alloc.checkClean()
	if got := alloc.liveCount(); got != 0 {
		t.Fatalf("live allocations after dispose = %d, want 0", got)
	}
}

// 5. A second callback invocation within the same Fill (returning noMoreInput)
// must keep the just-delivered packet alive until the next delivery, Reset, or
// Dispose.
func TestConverterInputStateSecondCallbackNoMoreDataKeepsDelivered(t *testing.T) {
	alloc := newFakeNativeAllocator(t)
	state := newConverterInputState(0x1006, alloc.free)

	var p1 nativePacket
	if err := simulateDecode(state, alloc, []byte{0xaa, 0xbb}, 2, func(uintptr) {
		var ok bool
		p1, ok = state.deliverNext()
		if !ok {
			t.Fatal("first callback in Fill should deliver P1")
		}
		// AudioConverter invokes callback a second time in the same Fill asking
		// for more packets; we report no more data.
		if extra, ok := state.deliverNext(); ok || extra != (nativePacket{}) {
			t.Fatalf("second callback in same Fill = (%+v, %v), want (zero, false)", extra, ok)
		}
		if !alloc.isAlive(p1.data) || !alloc.isAlive(p1.desc) {
			t.Fatalf("P1 freed on second noMoreData callback: dataAlive=%v descAlive=%v",
				alloc.isAlive(p1.data), alloc.isAlive(p1.desc))
		}
	}); err != nil {
		t.Fatalf("Decode error = %v", err)
	}
	alloc.checkClean()

	if !alloc.isAlive(p1.data) || !alloc.isAlive(p1.desc) {
		t.Fatalf("P1 freed after Fill with noMoreData second callback: dataAlive=%v descAlive=%v",
			alloc.isAlive(p1.data), alloc.isAlive(p1.desc))
	}

	state.dispose(func(uintptr) {})
	alloc.checkClean()
	if got := alloc.liveCount(); got != 0 {
		t.Fatalf("live allocations after dispose = %d, want 0", got)
	}
}

// 6. Reset must invoke the converter reset callback FIRST (while delivered
// buffers are still alive and without holding the lock) and free delivered
// buffers only AFTER reset completes.
func TestConverterInputStateResetFreesAfterConverterReset(t *testing.T) {
	alloc := newFakeNativeAllocator(t)
	state := newConverterInputState(0x1007, alloc.free)

	var p1 nativePacket
	if err := simulateDecode(state, alloc, []byte{1, 2, 3}, 2, func(uintptr) {
		var ok bool
		p1, ok = state.deliverNext()
		if !ok {
			t.Fatal("deliverNext() failed")
		}
	}); err != nil {
		t.Fatalf("Decode error = %v", err)
	}

	p1DataLabel := alloc.label(p1.data)
	p1DescLabel := alloc.label(p1.desc)

	state.reset(func(conv uintptr) {
		if conv != 0x1007 {
			t.Fatalf("reset converter = %#x, want 0x1007", conv)
		}
		// Delivered buffers must STILL be alive during AudioConverterReset!
		if !alloc.isAlive(p1.data) || !alloc.isAlive(p1.desc) {
			t.Fatalf("P1 freed before AudioConverterReset ran: dataAlive=%v descAlive=%v",
				alloc.isAlive(p1.data), alloc.isAlive(p1.desc))
		}
		// Verify no lock is held across resetConverter by checking deliverNext does not deadlock.
		if _, ok := state.deliverNext(); ok {
			t.Fatal("deliverNext() unexpectedly succeeded during reset")
		}
		alloc.recordEvent("reset")
	})
	alloc.checkClean()

	if alloc.isAlive(p1.data) || alloc.isAlive(p1.desc) {
		t.Fatalf("P1 still alive after Reset: dataAlive=%v descAlive=%v",
			alloc.isAlive(p1.data), alloc.isAlive(p1.desc))
	}
	if got := alloc.liveCount(); got != 0 {
		t.Fatalf("live allocations after Reset = %d, want 0", got)
	}

	events := alloc.snapshotEvents()
	resetIdx := slices.Index(events, "reset")
	dataFreeIdx := slices.Index(events, "free:"+p1DataLabel)
	descFreeIdx := slices.Index(events, "free:"+p1DescLabel)
	if resetIdx < 0 || dataFreeIdx <= resetIdx || descFreeIdx <= resetIdx {
		t.Fatalf("unexpected reset/free order: %v (want free:%s and free:%s after reset)",
			events, p1DataLabel, p1DescLabel)
	}
}

// 7. Dispose / cleanup must invoke the converter dispose callback FIRST (while
// delivered buffers are still alive and without holding the lock) and free
// delivered buffers only AFTER dispose completes.
func TestConverterInputStateDisposeFreesAfterConverterDispose(t *testing.T) {
	alloc := newFakeNativeAllocator(t)
	state := newConverterInputState(0x1008, alloc.free)

	var p1 nativePacket
	if err := simulateDecode(state, alloc, []byte{9, 8, 7}, 2, func(uintptr) {
		var ok bool
		p1, ok = state.deliverNext()
		if !ok {
			t.Fatal("deliverNext() failed")
		}
	}); err != nil {
		t.Fatalf("Decode error = %v", err)
	}

	p1DataLabel := alloc.label(p1.data)
	p1DescLabel := alloc.label(p1.desc)

	state.dispose(func(conv uintptr) {
		if conv != 0x1008 {
			t.Fatalf("dispose converter = %#x, want 0x1008", conv)
		}
		if !alloc.isAlive(p1.data) || !alloc.isAlive(p1.desc) {
			t.Fatalf("P1 freed before AudioConverterDispose ran: dataAlive=%v descAlive=%v",
				alloc.isAlive(p1.data), alloc.isAlive(p1.desc))
		}
		// Verify no lock is held across disposeConverter.
		if _, ok := state.deliverNext(); ok {
			t.Fatal("deliverNext() unexpectedly succeeded during dispose")
		}
		alloc.recordEvent("dispose")
	})
	alloc.checkClean()

	if alloc.isAlive(p1.data) || alloc.isAlive(p1.desc) {
		t.Fatalf("P1 still alive after Dispose: dataAlive=%v descAlive=%v",
			alloc.isAlive(p1.data), alloc.isAlive(p1.desc))
	}
	if got := alloc.liveCount(); got != 0 {
		t.Fatalf("live allocations after Dispose = %d, want 0", got)
	}

	events := alloc.snapshotEvents()
	disposeIdx := slices.Index(events, "dispose")
	dataFreeIdx := slices.Index(events, "free:"+p1DataLabel)
	descFreeIdx := slices.Index(events, "free:"+p1DescLabel)
	if disposeIdx < 0 || dataFreeIdx <= disposeIdx || descFreeIdx <= disposeIdx {
		t.Fatalf("unexpected dispose/free order: %v (want free:%s and free:%s after dispose)",
			events, p1DataLabel, p1DescLabel)
	}
}

// 8. Double Dispose / cleanup must be idempotent (neither double-disposes the
// converter nor double-frees native buffers).
func TestConverterInputStateDoubleDisposeIsIdempotent(t *testing.T) {
	alloc := newFakeNativeAllocator(t)
	state := newConverterInputState(0x1009, alloc.free)

	if err := simulateDecode(state, alloc, []byte{1, 2, 3, 4}, 2, func(uintptr) {
		if _, ok := state.deliverNext(); !ok {
			t.Fatal("deliverNext() failed")
		}
	}); err != nil {
		t.Fatalf("Decode error = %v", err)
	}

	disposeCalls := 0
	disposeFn := func(conv uintptr) {
		disposeCalls++
		alloc.recordEvent(fmt.Sprintf("dispose#%d", disposeCalls))
	}
	state.dispose(disposeFn)
	eventsAfterFirst := alloc.snapshotEvents()

	state.dispose(disposeFn)
	eventsAfterSecond := alloc.snapshotEvents()
	alloc.checkClean()

	if disposeCalls != 1 {
		t.Fatalf("dispose callback invoked %d times, want 1", disposeCalls)
	}
	if !slices.Equal(eventsAfterFirst, eventsAfterSecond) {
		t.Fatalf("second dispose mutated events: first=%v second=%v", eventsAfterFirst, eventsAfterSecond)
	}
	if got := alloc.liveCount(); got != 0 {
		t.Fatalf("live allocations after double dispose = %d, want 0", got)
	}

	// Staging after dispose must reject and immediately release the new packet.
	if err := simulateDecode(state, alloc, []byte{5, 6}, 2, func(uintptr) {
		t.Fatal("Fill should not run on disposed state")
	}); err == nil {
		t.Fatal("expected error staging packet on disposed state")
	}
	alloc.checkClean()
	if got := alloc.liveCount(); got != 0 {
		t.Fatalf("live allocations after post-dispose decode = %d, want 0", got)
	}
}

// 9. Stereo frame capacity validation must check against len(pcm)/2 stereo
// frames and return an explicit error instead of slicing out of bounds.
func TestDecodedStereoFramesCapacityValidation(t *testing.T) {
	const pcmLen = FrameLength * 2 * 2 // 4096 samples = 2048 stereo frames

	tests := []struct {
		name    string
		packets uint32
		pcmLen  int
		want    int
		wantErr bool
	}{
		{name: "zero frames", packets: 0, pcmLen: pcmLen, wantErr: true},
		{name: "single AAC frame", packets: FrameLength, pcmLen: pcmLen, want: FrameLength},
		{name: "exact stereo capacity", packets: pcmLen / 2, pcmLen: pcmLen, want: pcmLen / 2},
		{name: "one past stereo capacity", packets: pcmLen/2 + 1, pcmLen: pcmLen, wantErr: true},
		{name: "equal to sample count (would panic on pcm[:frames*2])", packets: pcmLen, pcmLen: pcmLen, wantErr: true},
		{name: "huge uint32", packets: ^uint32(0), pcmLen: pcmLen, wantErr: true},
		{name: "odd sample buffer exact fit", packets: 1, pcmLen: 3, want: 1},
		{name: "odd sample buffer overflow", packets: 2, pcmLen: 3, wantErr: true},
		{name: "empty buffer", packets: 1, pcmLen: 0, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := decodedStereoFrames(tt.packets, tt.pcmLen)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("decodedStereoFrames(%d, %d) = (%d, nil), want error", tt.packets, tt.pcmLen, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("decodedStereoFrames(%d, %d) unexpected error: %v", tt.packets, tt.pcmLen, err)
			}
			if got != tt.want {
				t.Fatalf("decodedStereoFrames(%d, %d) = %d, want %d", tt.packets, tt.pcmLen, got, tt.want)
			}
			// Verify slicing pcm[:got*2] is always in bounds.
			pcm := make([]float32, tt.pcmLen)
			if len(pcm[:got*2]) != got*2 {
				t.Fatalf("sliced length mismatch")
			}
		})
	}
}
