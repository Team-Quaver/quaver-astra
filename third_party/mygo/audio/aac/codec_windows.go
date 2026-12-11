//go:build windows

package aac

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/egoist/mygo/audio/mp4"
)

const (
	coinitMultithreaded              = 0
	clsctxInprocServer               = 1
	mfVersion                        = 0x00020070
	mftMessageCommandFlush           = 0
	mftMessageCommandDrain           = 1
	mftOutputStreamProvidesSamples   = 0x00000100
	mftOutputStreamCanProvideSamples = 0x00000200
	mfENoMoreTypes                   = 0xc00d36b9
	mfENotAccepting                  = 0xc00d36b5
	mfETransformStreamChange         = 0xc00d6d61
	mfENeedMoreInput                 = 0xc00d6d72
	rpcEChangedMode                  = 0x80010106
	mftOutputDataBufferFormatChange  = 0x00000100
	mftOutputDataBufferNoSample      = 0x00000300
	mftOutputDataBufferStatusMask    = 0x00000300
	mftOutputDataBufferIncomplete    = 0x01000000
)

// windowsGUID is a Windows GUID, as COM lays it out.
type windowsGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	clsidCMSAACDecMFT          = windowsGUID{Data1: 0x32d186a7, Data2: 0x218f, Data3: 0x4c75, Data4: [8]byte{0x88, 0x76, 0xdd, 0x77, 0x27, 0x3a, 0x89, 0x99}}
	iidIMFTransform            = windowsGUID{Data1: 0xbf94c121, Data2: 0x5b05, Data3: 0x4e6f, Data4: [8]byte{0x80, 0x00, 0xba, 0x59, 0x89, 0x61, 0x41, 0x4d}}
	mfMTMajorType              = windowsGUID{Data1: 0x48eba18e, Data2: 0xf8c9, Data3: 0x4687, Data4: [8]byte{0xbf, 0x11, 0x0a, 0x74, 0xc9, 0xf9, 0x6a, 0x8f}}
	mfMTSubtype                = windowsGUID{Data1: 0xf7e34c9a, Data2: 0x42e8, Data3: 0x4714, Data4: [8]byte{0xb7, 0x4b, 0xcb, 0x29, 0xd7, 0x2c, 0x35, 0xe5}}
	mfMTAudioNumChannels       = windowsGUID{Data1: 0x37e48bf5, Data2: 0x645e, Data3: 0x4c5b, Data4: [8]byte{0x89, 0xde, 0xad, 0xa9, 0xe2, 0x9b, 0x69, 0x6a}}
	mfMTAudioSamplesPerSecond  = windowsGUID{Data1: 0x5faeeae7, Data2: 0x0290, Data3: 0x4c31, Data4: [8]byte{0x9e, 0x8a, 0xc5, 0x34, 0xf6, 0x8d, 0x9d, 0xba}}
	mfMTAudioBitsPerSample     = windowsGUID{Data1: 0xf2deb57f, Data2: 0x40fa, Data3: 0x4764, Data4: [8]byte{0xaa, 0x33, 0xed, 0x4f, 0x2d, 0x1f, 0xf6, 0x69}}
	mfMTAudioBlockAlignment    = windowsGUID{Data1: 0x322de230, Data2: 0x9eeb, Data3: 0x43bd, Data4: [8]byte{0xab, 0x7a, 0xff, 0x41, 0x22, 0x51, 0x54, 0x1d}}
	mfMTAudioAvgBytesPerSecond = windowsGUID{Data1: 0x1aab75c8, Data2: 0xcfef, Data3: 0x451c, Data4: [8]byte{0xab, 0x95, 0xac, 0x03, 0x4b, 0x8e, 0x17, 0x31}}
	mfMTAACPayloadType         = windowsGUID{Data1: 0xbfbabe79, Data2: 0x7434, Data3: 0x4d1c, Data4: [8]byte{0x94, 0xf0, 0x72, 0xa3, 0xb9, 0xe1, 0x71, 0x88}}
	mfMTUserData               = windowsGUID{Data1: 0xb6bc765f, Data2: 0x4c3b, Data3: 0x40a4, Data4: [8]byte{0xbd, 0x51, 0x25, 0x35, 0xb6, 0x6f, 0xe0, 0x9d}}
	mfMediaTypeAudio           = windowsGUID{Data1: 0x73647561, Data2: 0, Data3: 0x10, Data4: [8]byte{0x80, 0, 0, 0xaa, 0, 0x38, 0x9b, 0x71}}
	mfaudioAAC                 = windowsGUID{Data1: 0x1610, Data2: 0, Data3: 0x10, Data4: [8]byte{0x80, 0, 0, 0xaa, 0, 0x38, 0x9b, 0x71}}
	mfaudioFloat               = windowsGUID{Data1: 3, Data2: 0, Data3: 0x10, Data4: [8]byte{0x80, 0, 0, 0xaa, 0, 0x38, 0x9b, 0x71}}
	mfaudioPCM                 = windowsGUID{Data1: 1, Data2: 0, Data3: 0x10, Data4: [8]byte{0x80, 0, 0, 0xaa, 0, 0x38, 0x9b, 0x71}}
)

// The methods of the interfaces, by their places in the vtables.
const (
	comQueryInterface = 0
	comRelease        = 2

	attrGetItem      = 3
	attrGetItemType  = 4
	attrCompareItem  = 5
	attrCompare      = 6
	attrGetUINT32    = 7
	attrGetUINT64    = 8
	attrGetDouble    = 9
	attrGetGUID      = 10
	attrGetStringLen = 11
	attrGetString    = 12
	attrGetAllocStr  = 13
	attrGetBlobSize  = 14
	attrGetBlob      = 15
	attrGetAllocBlob = 16
	attrGetUnknown   = 17
	attrSetItem      = 18
	attrDeleteItem   = 19
	attrDeleteAll    = 20
	attrSetUINT32    = 21
	attrSetUINT64    = 22
	attrSetDouble    = 23
	attrSetGUID      = 24
	attrSetString    = 25
	attrSetBlob      = 26
	attrSetUnknown   = 27
	attrLockStore    = 28
	attrUnlockStore  = 29
	attrGetCount     = 30
	attrGetItemIndex = 31
	attrCopyAll      = 32

	bufferLock             = 3
	bufferUnlock           = 4
	bufferGetCurrentLength = 5
	bufferSetCurrentLength = 6
	bufferGetMaxLength     = 7

	sampleConvertToContiguousBuffer = 41
	sampleAddBuffer                 = 42
	sampleGetTotalLength            = 45

	transformGetInputStreamInfo     = 6
	transformGetOutputStreamInfo    = 7
	transformGetOutputAvailableType = 14
	transformSetInputType           = 15
	transformSetOutputType          = 16
	transformGetOutputCurrentType   = 18
	transformProcessMessage         = 23
	transformProcessInput           = 24
	transformProcessOutput          = 25
)

var (
	mfplat                   = systemDLL("mfplat.dll")
	ole32                    = systemDLL("ole32.dll")
	procMFStartup            = mfplat.NewProc("MFStartup")
	procMFShutdown           = mfplat.NewProc("MFShutdown")
	procMFCreateMediaType    = mfplat.NewProc("MFCreateMediaType")
	procMFCreateSample       = mfplat.NewProc("MFCreateSample")
	procMFCreateMemoryBuffer = mfplat.NewProc("MFCreateMemoryBuffer")
	procCoInitializeEx       = ole32.NewProc("CoInitializeEx")
	procCoUninitialize       = ole32.NewProc("CoUninitialize")
	procCoCreateInstance     = ole32.NewProc("CoCreateInstance")
)

func failedHR(hr uintptr) bool { return int32(uint32(hr)) < 0 }

// nativePointer converts an address returned by COM into a Go pointer without
// doing pointer arithmetic on the address itself.
func nativePointer(address uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&address))
}

type mtaTask struct {
	fn   func() error
	done chan error
}

var (
	mtaOnce  sync.Once
	mtaReady chan struct{}
	mtaTasks chan mtaTask
	mtaErr   error
)

func ensureMTA() error {
	mtaOnce.Do(func() {
		mtaReady = make(chan struct{})
		mtaTasks = make(chan mtaTask)
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			if hr, _, _ := procCoInitializeEx.Call(0, coinitMultithreaded); failedHR(hr) {
				mtaErr = fmt.Errorf("aac: MTA CoInitializeEx failed (HRESULT %#x)", uint32(hr))
				close(mtaReady)
				return
			}
			close(mtaReady)
			for task := range mtaTasks {
				task.done <- task.fn()
			}
		}()
	})
	<-mtaReady
	return mtaErr
}

func withCOM(fn func() error) error {
	if err := ensureMTA(); err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := procCoInitializeEx.Call(0, coinitMultithreaded)
	if uint32(hr) == rpcEChangedMode {
		task := mtaTask{fn: fn, done: make(chan error, 1)}
		mtaTasks <- task
		return <-task.done
	}
	if failedHR(hr) {
		return fmt.Errorf("aac: CoInitializeEx failed (HRESULT %#x)", uint32(hr))
	}
	if uint32(hr) == 0 || uint32(hr) == 1 {
		defer procCoUninitialize.Call()
	}
	return fn()
}

//go:uintptrescapes
func comMethod(obj uintptr, index uintptr, args ...uintptr) uintptr {
	vtable := *(*uintptr)(nativePointer(obj))
	fn := *(*uintptr)(nativePointer(vtable + index*unsafe.Sizeof(uintptr(0))))
	callArgs := make([]uintptr, 1, len(args)+1)
	callArgs[0] = obj
	callArgs = append(callArgs, args...)
	hr, _, _ := syscall.SyscallN(fn, callArgs...)
	return hr
}

func releaseCOM(obj *uintptr) {
	if *obj != 0 {
		comMethod(*obj, comRelease)
		*obj = 0
	}
}

//go:uintptrescapes
func getGUID(obj uintptr, key, value *windowsGUID) uintptr {
	return comMethod(obj, attrGetGUID, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(value)))
}

//go:uintptrescapes
func getUINT32(obj uintptr, key *windowsGUID, value *uint32) uintptr {
	return comMethod(obj, attrGetUINT32, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(value)))
}

//go:uintptrescapes
func setGUID(obj uintptr, key, value *windowsGUID) uintptr {
	return comMethod(obj, attrSetGUID, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(value)))
}

//go:uintptrescapes
func setUINT32(obj uintptr, key *windowsGUID, value uint32) uintptr {
	return comMethod(obj, attrSetUINT32, uintptr(unsafe.Pointer(key)), uintptr(value))
}

//go:uintptrescapes
func setBlob(obj uintptr, key *windowsGUID, value []byte) uintptr {
	var data uintptr
	if len(value) != 0 {
		data = uintptr(unsafe.Pointer(&value[0]))
	}
	return comMethod(obj, attrSetBlob, uintptr(unsafe.Pointer(key)), data, uintptr(len(value)))
}

func heaacUserData(config aacConfig, asc []byte) []byte {
	_ = config
	header := heaacWaveInfo{payloadType: 0, audioProfileLevelIndication: 0xfe}
	data := unsafe.Slice((*byte)(unsafe.Pointer(&header)), unsafe.Sizeof(header))
	return append(append([]byte(nil), data...), asc...)
}

func createMediaType(config aacConfig, subtype *windowsGUID, asc []byte) (uintptr, error) {
	var mediaType uintptr
	if hr, _, _ := procMFCreateMediaType.Call(uintptr(unsafe.Pointer(&mediaType))); failedHR(hr) {
		return 0, fmt.Errorf("aac: MFCreateMediaType failed (HRESULT %#x)", uint32(hr))
	}
	set := func(key, value *windowsGUID) error {
		if hr := setGUID(mediaType, key, value); failedHR(hr) {
			return fmt.Errorf("aac: setting media type GUID failed (HRESULT %#x)", uint32(hr))
		}
		return nil
	}
	set32 := func(key *windowsGUID, value uint32) error {
		if hr := setUINT32(mediaType, key, value); failedHR(hr) {
			return fmt.Errorf("aac: setting media type attribute failed (HRESULT %#x)", uint32(hr))
		}
		return nil
	}
	if err := set(&mfMTMajorType, &mfMediaTypeAudio); err != nil {
		releaseCOM(&mediaType)
		return 0, err
	}
	if err := set(&mfMTSubtype, subtype); err != nil {
		releaseCOM(&mediaType)
		return 0, err
	}
	if err := set32(&mfMTAudioNumChannels, uint32(config.channels)); err != nil {
		releaseCOM(&mediaType)
		return 0, err
	}
	if err := set32(&mfMTAudioSamplesPerSecond, uint32(config.rate)); err != nil {
		releaseCOM(&mediaType)
		return 0, err
	}
	if subtype == &mfaudioFloat {
		blockAlignment := uint32(config.channels * 4)
		if err := set32(&mfMTAudioBitsPerSample, 32); err != nil {
			releaseCOM(&mediaType)
			return 0, err
		}
		if err := set32(&mfMTAudioBlockAlignment, blockAlignment); err != nil {
			releaseCOM(&mediaType)
			return 0, err
		}
		if err := set32(&mfMTAudioAvgBytesPerSecond, uint32(config.rate)*blockAlignment); err != nil {
			releaseCOM(&mediaType)
			return 0, err
		}
	}
	if subtype == &mfaudioAAC {
		if err := set32(&mfMTAACPayloadType, 0); err != nil {
			releaseCOM(&mediaType)
			return 0, err
		}
	}
	if asc != nil {
		if hr := setBlob(mediaType, &mfMTUserData, heaacUserData(config, asc)); failedHR(hr) {
			releaseCOM(&mediaType)
			return 0, fmt.Errorf("aac: setting AAC user data failed (HRESULT %#x)", uint32(hr))
		}
	}
	return mediaType, nil
}

type mftOutputStreamInfo struct {
	flags   uint32
	cbSize  uint32
	cbAlign uint32
}

type mftOutputDataBuffer struct {
	streamID uint32
	sample   uintptr
	status   uint32
	events   uintptr
}

type codec struct {
	transform   uintptr
	rate        int
	channels    int
	outChannels int
	outFloat    bool
}

func configureOutput(transform uintptr, config aacConfig) (int, bool, error) {
	_ = config
	var floatType, pcmType uintptr
	defer releaseCOM(&floatType)
	defer releaseCOM(&pcmType)
	for index := uint32(0); index < 32; index++ {
		var available uintptr
		hr := comMethod(transform, transformGetOutputAvailableType, 0, uintptr(index), uintptr(unsafe.Pointer(&available)))
		if uint32(hr) == mfENoMoreTypes {
			break
		}
		if failedHR(hr) {
			return 0, false, fmt.Errorf("aac: IMFTransform.GetOutputAvailableType failed (HRESULT %#x)", uint32(hr))
		}
		var subtype windowsGUID
		if failedHR(getGUID(available, &mfMTSubtype, &subtype)) {
			releaseCOM(&available)
			continue
		}
		var bits uint32
		bitsHR := getUINT32(available, &mfMTAudioBitsPerSample, &bits)
		if subtype == mfaudioFloat && (failedHR(bitsHR) || bits == 32) && floatType == 0 {
			floatType = available
			continue
		}
		if subtype == mfaudioPCM && !failedHR(bitsHR) && bits == 16 && pcmType == 0 {
			pcmType = available
			continue
		}
		releaseCOM(&available)
	}

	var output uintptr
	setOutput := func(candidate uintptr) uintptr {
		if candidate == 0 {
			return comMethod(transform, transformSetOutputType, 0, 0, 0)
		}
		return comMethod(transform, transformSetOutputType, 0, candidate, 0)
	}
	var setErr uintptr
	outFloat := false
	for _, candidate := range []struct {
		mediaType uintptr
		isFloat   bool
	}{{floatType, true}, {pcmType, false}} {
		if candidate.mediaType == 0 {
			continue
		}
		setErr = setOutput(candidate.mediaType)
		if !failedHR(setErr) {
			output = candidate.mediaType
			outFloat = candidate.isFloat
			break
		}
	}
	if output == 0 {
		setErr = setOutput(0)
	}
	if failedHR(setErr) {
		return 0, false, fmt.Errorf("aac: IMFTransform.SetOutputType failed (HRESULT %#x)", uint32(setErr))
	}
	var current uintptr
	if hr := comMethod(transform, transformGetOutputCurrentType, 0, uintptr(unsafe.Pointer(&current))); failedHR(hr) {
		return 0, false, fmt.Errorf("aac: IMFTransform.GetOutputCurrentType failed (HRESULT %#x)", uint32(hr))
	}
	defer releaseCOM(&current)
	var subtype windowsGUID
	if hr := getGUID(current, &mfMTSubtype, &subtype); failedHR(hr) {
		return 0, false, fmt.Errorf("aac: output media type has no subtype (HRESULT %#x)", uint32(hr))
	}
	var channels uint32
	if hr := getUINT32(current, &mfMTAudioNumChannels, &channels); failedHR(hr) || channels == 0 {
		return 0, false, fmt.Errorf("aac: output media type has no valid channel count (HRESULT %#x)", uint32(hr))
	}
	var bits uint32
	bitsHR := getUINT32(current, &mfMTAudioBitsPerSample, &bits)
	if failedHR(bitsHR) {
		if subtype == mfaudioFloat {
			bits = 32
		} else if subtype == mfaudioPCM {
			bits = 16
		}
	}
	switch {
	case subtype == mfaudioFloat && bits == 32:
		outFloat = true
	case subtype == mfaudioPCM && bits == 16:
		outFloat = false
	default:
		return 0, false, fmt.Errorf("aac: unsupported output media type")
	}
	return int(channels), outFloat, nil
}

func NewCodec(asc []byte) (mp4.Codec, error) {
	config, err := parseASC(asc)
	if err != nil {
		return nil, err
	}
	var c *codec
	err = withCOM(func() error {
		if hr, _, _ := procMFStartup.Call(mfVersion, 0); failedHR(hr) {
			return fmt.Errorf("aac: MFStartup failed (HRESULT %#x)", uint32(hr))
		}
		mfStarted := true
		defer func() {
			if mfStarted {
				procMFShutdown.Call()
			}
		}()
		var transform uintptr
		if hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidCMSAACDecMFT)), 0, clsctxInprocServer, uintptr(unsafe.Pointer(&iidIMFTransform)), uintptr(unsafe.Pointer(&transform))); failedHR(hr) {
			return fmt.Errorf("aac: CoCreateInstance AAC decoder failed (HRESULT %#x)", uint32(hr))
		}
		input, setupErr := createMediaType(config, &mfaudioAAC, asc)
		if setupErr != nil {
			releaseCOM(&transform)
			return setupErr
		}
		defer releaseCOM(&input)
		if hr := comMethod(transform, transformSetInputType, 0, input, 0); failedHR(hr) {
			releaseCOM(&transform)
			return fmt.Errorf("aac: IMFTransform.SetInputType failed (HRESULT %#x)", uint32(hr))
		}
		outChannels, outFloat, setupErr := configureOutput(transform, config)
		if setupErr != nil {
			releaseCOM(&transform)
			return setupErr
		}
		c = &codec{transform: transform, rate: config.rate, channels: config.channels, outChannels: outChannels, outFloat: outFloat}
		runtime.AddCleanup(c, func(transform uintptr) {
			_ = withCOM(func() error {
				comMethod(transform, comRelease)
				procMFShutdown.Call()
				return nil
			})
		}, transform)
		mfStarted = false
		return nil
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (c *codec) SampleRate() int   { return c.rate }
func (c *codec) Preroll() int      { return 1 }
func (c *codec) PacketFrames() int { return FrameLength }

func (c *codec) Reset() {
	_ = withCOM(func() error {
		comMethod(c.transform, transformProcessMessage, mftMessageCommandFlush, 0)
		return nil
	})
}

func (c *codec) Drain(dst []float32) ([]float32, error) {
	var decoded []float32
	err := withCOM(func() error {
		if hr := comMethod(c.transform, transformProcessMessage, mftMessageCommandDrain, 0); failedHR(hr) {
			return fmt.Errorf("aac: IMFTransform.ProcessMessage drain failed (HRESULT %#x)", uint32(hr))
		}
		return c.drainOutput(&decoded)
	})
	if err != nil {
		return dst, err
	}
	return append(dst, decoded...), nil
}

func createSample(packet []byte) (sample, buffer uintptr, err error) {
	if hr, _, _ := procMFCreateSample.Call(uintptr(unsafe.Pointer(&sample))); failedHR(hr) {
		return 0, 0, fmt.Errorf("aac: MFCreateSample failed (HRESULT %#x)", uint32(hr))
	}
	if hr, _, _ := procMFCreateMemoryBuffer.Call(uintptr(len(packet)), uintptr(unsafe.Pointer(&buffer))); failedHR(hr) {
		releaseCOM(&sample)
		return 0, 0, fmt.Errorf("aac: MFCreateMemoryBuffer failed (HRESULT %#x)", uint32(hr))
	}
	var data uintptr
	var maxLen, currentLen uint32
	if hr := comMethod(buffer, bufferLock, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&maxLen)), uintptr(unsafe.Pointer(&currentLen))); failedHR(hr) {
		releaseCOM(&buffer)
		releaseCOM(&sample)
		return 0, 0, fmt.Errorf("aac: IMFMediaBuffer.Lock failed (HRESULT %#x)", uint32(hr))
	}
	copy(unsafe.Slice((*byte)(nativePointer(data)), len(packet)), packet)
	comMethod(buffer, bufferUnlock)
	if hr := comMethod(buffer, bufferSetCurrentLength, uintptr(len(packet))); failedHR(hr) {
		releaseCOM(&buffer)
		releaseCOM(&sample)
		return 0, 0, fmt.Errorf("aac: IMFMediaBuffer.SetCurrentLength failed (HRESULT %#x)", uint32(hr))
	}
	if hr := comMethod(sample, sampleAddBuffer, buffer); failedHR(hr) {
		releaseCOM(&buffer)
		releaseCOM(&sample)
		return 0, 0, fmt.Errorf("aac: IMFSample.AddBuffer failed (HRESULT %#x)", uint32(hr))
	}
	releaseCOM(&buffer)
	return sample, 0, nil
}

func outputStreamInfo(transform uintptr) (mftOutputStreamInfo, error) {
	var info mftOutputStreamInfo
	if hr := comMethod(transform, transformGetOutputStreamInfo, 0, uintptr(unsafe.Pointer(&info))); failedHR(hr) {
		return info, fmt.Errorf("aac: IMFTransform.GetOutputStreamInfo failed (HRESULT %#x)", uint32(hr))
	}
	return info, nil
}

func appendOutputSample(dst []float32, sample uintptr, channels int, outFloat bool) ([]float32, error) {
	var buffer uintptr
	if hr := comMethod(sample, sampleConvertToContiguousBuffer, uintptr(unsafe.Pointer(&buffer))); failedHR(hr) {
		return dst, fmt.Errorf("aac: IMFSample.ConvertToContiguousBuffer failed (HRESULT %#x)", uint32(hr))
	}
	defer releaseCOM(&buffer)
	var data uintptr
	var maxLen, length uint32
	if hr := comMethod(buffer, bufferLock, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&maxLen)), uintptr(unsafe.Pointer(&length))); failedHR(hr) {
		return dst, fmt.Errorf("aac: IMFMediaBuffer.Lock failed (HRESULT %#x)", uint32(hr))
	}
	bytesPerSample := uint32(2)
	if outFloat {
		bytesPerSample = 4
	}
	if length%bytesPerSample != 0 {
		comMethod(buffer, bufferUnlock)
		return dst, fmt.Errorf("aac: decoder returned unaligned PCM")
	}
	pcm := unsafe.Slice((*byte)(nativePointer(data)), int(length))
	if outFloat {
		dst = appendStereoFloat32(dst, pcm, channels)
	} else {
		dst = appendStereoInt16(dst, pcm, channels)
	}
	comMethod(buffer, bufferUnlock)
	return dst, nil
}

func (c *codec) drainOutput(decoded *[]float32) error {
	for iteration := 0; iteration < 64; iteration++ {
		info, err := outputStreamInfo(c.transform)
		if err != nil {
			return err
		}
		providesSamples := info.flags&(mftOutputStreamProvidesSamples|mftOutputStreamCanProvideSamples) != 0
		var outSample, outBuffer uintptr
		if !providesSamples {
			bytesPerSample := 2
			if c.outFloat {
				bytesPerSample = 4
			}
			expectedBytes := uint32(FrameLength * max(c.outChannels, 2) * bytesPerSample)
			bufferSize := max(info.cbSize, expectedBytes)
			if hr, _, _ := procMFCreateSample.Call(uintptr(unsafe.Pointer(&outSample))); failedHR(hr) {
				return fmt.Errorf("aac: MFCreateSample failed (HRESULT %#x)", uint32(hr))
			}
			if hr, _, _ := procMFCreateMemoryBuffer.Call(uintptr(bufferSize), uintptr(unsafe.Pointer(&outBuffer))); failedHR(hr) {
				releaseCOM(&outSample)
				return fmt.Errorf("aac: MFCreateMemoryBuffer failed (HRESULT %#x)", uint32(hr))
			}
			if hr := comMethod(outSample, sampleAddBuffer, outBuffer); failedHR(hr) {
				releaseCOM(&outBuffer)
				releaseCOM(&outSample)
				return fmt.Errorf("aac: IMFSample.AddBuffer failed (HRESULT %#x)", uint32(hr))
			}
		}
		output := mftOutputDataBuffer{sample: outSample}
		var status uint32
		hr := comMethod(c.transform, transformProcessOutput, 0, 1, uintptr(unsafe.Pointer(&output)), uintptr(unsafe.Pointer(&status)))
		releaseCOM(&outBuffer)
		if output.events != 0 {
			releaseCOM(&output.events)
		}
		resultSample := output.sample
		releaseResult := func() {
			if resultSample != 0 && resultSample != outSample {
				releaseCOM(&resultSample)
			}
			releaseCOM(&outSample)
		}
		if uint32(hr) == mfETransformStreamChange || output.status&mftOutputDataBufferStatusMask == mftOutputDataBufferFormatChange {
			releaseResult()
			outChannels, outFloat, err := configureOutput(c.transform, aacConfig{rate: c.rate, channels: c.channels})
			if err != nil {
				return err
			}
			c.outChannels = outChannels
			c.outFloat = outFloat
			continue
		}
		if uint32(hr) == mfENeedMoreInput {
			releaseResult()
			return nil
		}
		if failedHR(hr) {
			releaseResult()
			return fmt.Errorf("aac: IMFTransform.ProcessOutput failed (HRESULT %#x)", uint32(hr))
		}
		if output.status&mftOutputDataBufferNoSample == mftOutputDataBufferNoSample {
			releaseResult()
			if output.status&mftOutputDataBufferIncomplete == 0 {
				return nil
			}
			continue
		}
		if resultSample != 0 {
			*decoded, err = appendOutputSample(*decoded, resultSample, c.outChannels, c.outFloat)
		}
		releaseResult()
		if err != nil {
			return err
		}
	}
	return fmt.Errorf("aac: IMFTransform.ProcessOutput exceeded iteration limit")
}

func (c *codec) Decode(dst []float32, packet []byte) ([]float32, error) {
	var decoded []float32
	err := withCOM(func() error {
		sample, _, err := createSample(packet)
		if err != nil {
			return err
		}
		defer releaseCOM(&sample)
		for attempt := 0; attempt < 64; attempt++ {
			hr := comMethod(c.transform, transformProcessInput, 0, sample, 0)
			if uint32(hr) != mfENotAccepting {
				if failedHR(hr) {
					return fmt.Errorf("aac: IMFTransform.ProcessInput failed (HRESULT %#x)", uint32(hr))
				}
				return c.drainOutput(&decoded)
			}
			if err := c.drainOutput(&decoded); err != nil {
				return err
			}
		}
		return fmt.Errorf("aac: IMFTransform.ProcessInput remained not accepting")
	})
	if err != nil {
		return dst, err
	}
	return append(dst, decoded...), nil
}

// systemDLL loads a DLL from the system directory only, never from the
// app's directory or the search path, as internal/windows does.
func systemDLL(name string) *syscall.LazyDLL {
	return syscall.NewLazyDLL(systemDirectory() + `\` + name)
}

// systemDirectory returns Windows's system directory, as
// GetSystemDirectoryW tells it.
func systemDirectory() string {
	get := syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemDirectoryW") // a KnownDLL
	buf := make([]uint16, syscall.MAX_PATH)
	n, _, _ := get.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || int(n) > len(buf) {
		return `C:\Windows\System32`
	}
	return syscall.UTF16ToString(buf[:n])
}
