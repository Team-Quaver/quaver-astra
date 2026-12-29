//go:build darwin && !ios

package aac

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo/audio/mp4"
)

const (
	kAudioFormatLinearPCM                   = 0x6c70636d // 'lpcm'
	kAudioFormatMPEG4AAC                    = 0x61616320 // 'aac '
	kAudioFormatFlagIsFloat                 = 1
	kAudioFormatFlagIsPacked                = 8
	kAudioConverterDecompressionMagicCookie = 0x646d6763 // 'dmgc'
	noMoreInput                             = 0x6e616461 // 'nada'
)

type audioStreamBasicDescription struct {
	sampleRate       float64
	formatID         uint32
	formatFlags      uint32
	bytesPerPacket   uint32
	framesPerPacket  uint32
	bytesPerFrame    uint32
	channelsPerFrame uint32
	bitsPerChannel   uint32
	reserved         uint32
}

type audioBuffer struct {
	numberChannels uint32
	dataByteSize   uint32
	data           unsafe.Pointer
}

type audioBufferList struct {
	numberBuffers uint32
	buffers       [1]audioBuffer
}

type audioStreamPacketDescription struct {
	startOffset            int64
	variableFramesInPacket uint32
	dataByteSize           uint32
}

var (
	converterInputs sync.Map
	nextInputID     atomic.Uint64
)

var converterInputCallback = purego.NewCallback(func(_ uintptr, packets *uint32, data *audioBufferList, descriptions **audioStreamPacketDescription, user uintptr) uintptr {
	value, ok := converterInputs.Load(user)
	if !ok {
		*packets = 0
		return noMoreInput
	}
	state := value.(*converterInputState)
	pkt, ok := state.deliverNext()
	if !ok {
		*packets = 0
		return noMoreInput
	}
	*packets = 1
	data.numberBuffers = 1
	data.buffers[0] = audioBuffer{
		numberChannels: pkt.channels,
		dataByteSize:   pkt.size,
		data:           pkt.data,
	}
	if descriptions != nil {
		*descriptions = (*audioStreamPacketDescription)(pkt.desc)
	}
	return 0
})

var (
	converterOnce                   sync.Once
	converterErr                    error
	audioConverterNew               func(*audioStreamBasicDescription, *audioStreamBasicDescription, *uintptr) int32
	audioConverterSetProperty       func(uintptr, uint32, uint32, unsafe.Pointer) int32
	audioConverterFillComplexBuffer func(uintptr, uintptr, uintptr, *uint32, *audioBufferList, **audioStreamPacketDescription) int32
	audioConverterReset             func(uintptr) int32
	audioConverterDispose           func(uintptr) int32
	nativeMalloc                    func(uintptr) unsafe.Pointer
	nativeFree                      func(unsafe.Pointer)
)

func loadAudioConverter() error {
	converterOnce.Do(func() {
		lib, err := purego.Dlopen("/System/Library/Frameworks/AudioToolbox.framework/AudioToolbox", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			converterErr = err
			return
		}
		purego.RegisterLibFunc(&audioConverterNew, lib, "AudioConverterNew")
		purego.RegisterLibFunc(&audioConverterSetProperty, lib, "AudioConverterSetProperty")
		purego.RegisterLibFunc(&audioConverterFillComplexBuffer, lib, "AudioConverterFillComplexBuffer")
		purego.RegisterLibFunc(&audioConverterReset, lib, "AudioConverterReset")
		purego.RegisterLibFunc(&audioConverterDispose, lib, "AudioConverterDispose")
		system, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			converterErr = err
			return
		}
		purego.RegisterLibFunc(&nativeMalloc, system, "malloc")
		purego.RegisterLibFunc(&nativeFree, system, "free")
	})
	return converterErr
}

type codec struct {
	state    *converterInputState
	rate     int
	channels uint32
}

func initPacketDescription(ptr unsafe.Pointer, size uint32) {
	*(*audioStreamPacketDescription)(ptr) = audioStreamPacketDescription{dataByteSize: size}
}

func resetAudioConverter(converter uintptr)   { audioConverterReset(converter) }
func disposeAudioConverter(converter uintptr) { audioConverterDispose(converter) }
func cleanupConverterState(state *converterInputState) {
	state.dispose(disposeAudioConverter)
}

func aacMagicCookie(asc []byte) []byte {
	// AudioToolbox's AAC converter consumes an MPEG-4 ES descriptor rather
	// than the bare ASC. Descriptor lengths use three continuation bytes.
	putLength := func(dst []byte, n int) []byte {
		return append(dst, byte(n>>21)|0x80, byte(n>>14)|0x80, byte(n>>7)|0x80, byte(n&0x7f))
	}
	esLength := 3 + 5 + 13 + 5 + len(asc)
	decoderLength := 13 + 5 + len(asc)
	cookie := []byte{3}
	cookie = putLength(cookie, esLength)
	cookie = append(cookie, 0, 0, 0, 4)
	cookie = putLength(cookie, decoderLength)
	cookie = append(cookie, 0x40, 0x15, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 5)
	cookie = putLength(cookie, len(asc))
	return append(cookie, asc...)
}

// NewCodec returns a decoder of raw AAC packets configured by asc. macOS
// delegates decoding to AudioToolbox and does not link an LGPL decoder.
func NewCodec(asc []byte) (mp4.Codec, error) {
	config, err := parseASC(asc)
	if err != nil {
		return nil, err
	}
	if err := loadAudioConverter(); err != nil {
		return nil, fmt.Errorf("aac: AudioToolbox unavailable: %w", err)
	}
	source := audioStreamBasicDescription{
		sampleRate:       float64(config.rate),
		formatID:         kAudioFormatMPEG4AAC,
		framesPerPacket:  FrameLength,
		channelsPerFrame: uint32(config.channels),
	}
	destination := audioStreamBasicDescription{
		sampleRate:       float64(config.rate),
		formatID:         kAudioFormatLinearPCM,
		formatFlags:      kAudioFormatFlagIsFloat | kAudioFormatFlagIsPacked,
		bytesPerPacket:   8,
		framesPerPacket:  1,
		bytesPerFrame:    8,
		channelsPerFrame: 2,
		bitsPerChannel:   32,
	}
	var converter uintptr
	if status := audioConverterNew(&source, &destination, &converter); status != 0 {
		return nil, fmt.Errorf("aac: AudioConverterNew failed (OSStatus %d)", status)
	}
	// The cookie is the AudioSpecificConfig from the MP4 sample entry.
	cookie := aacMagicCookie(asc)
	status := audioConverterSetProperty(converter, kAudioConverterDecompressionMagicCookie, uint32(len(cookie)), unsafe.Pointer(&cookie[0]))
	runtime.KeepAlive(cookie)
	if status != 0 {
		audioConverterDispose(converter)
		return nil, fmt.Errorf("aac: AudioConverterSetProperty(kAudioConverterDecompressionMagicCookie) failed (OSStatus %d)", status)
	}
	state := newConverterInputState(converter, nativeFree)
	c := &codec{state: state, rate: config.rate, channels: uint32(config.channels)}
	runtime.AddCleanup(c, cleanupConverterState, state)
	return c, nil
}

func (c *codec) SampleRate() int { return c.rate }
func (c *codec) Reset() {
	defer runtime.KeepAlive(c)
	c.state.reset(resetAudioConverter)
}
func (c *codec) Preroll() int      { return 1 }
func (c *codec) PacketFrames() int { return FrameLength }

func (c *codec) Decode(dst []float32, packet []byte) ([]float32, error) {
	defer runtime.KeepAlive(c)
	pkt, err := allocNativePacket(packet, c.channels, unsafe.Sizeof(audioStreamPacketDescription{}), nativeMalloc, nativeFree, initPacketDescription)
	if err != nil {
		return dst, err
	}
	converter, ok := c.state.stagePending(pkt)
	if !ok {
		return dst, errors.New("aac: codec is disposed")
	}
	defer c.state.discardPending()

	pcm := make([]float32, FrameLength*2*2)
	outData := nativeMalloc(uintptr(len(pcm) * 4))
	if outData == nil {
		return dst, errors.New("aac: out of memory for decoded packet")
	}
	defer nativeFree(outData)

	inputID := uintptr(nextInputID.Add(1))
	converterInputs.Store(inputID, c.state)
	defer converterInputs.Delete(inputID)

	output := audioBufferList{numberBuffers: 1}
	output.buffers[0] = audioBuffer{
		numberChannels: 2,
		dataByteSize:   uint32(len(pcm) * 4),
		data:           outData,
	}
	packets := uint32(len(pcm) / 2)
	if status := audioConverterFillComplexBuffer(converter, converterInputCallback, inputID, &packets, &output, nil); status != 0 {
		if status != noMoreInput || packets == 0 {
			return dst, fmt.Errorf("aac: AudioConverterFillComplexBuffer failed (OSStatus %d)", status)
		}
	}
	frames, err := decodedStereoFrames(packets, len(pcm))
	if err != nil {
		return dst, err
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(&pcm[0])), frames*2*4), unsafe.Slice((*byte)(outData), frames*2*4))
	dst = append(dst, pcm[:frames*2]...)
	return dst, nil
}
