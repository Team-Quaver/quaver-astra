//go:build darwin && !ios

package audiocapture

import (
	"errors"
	"fmt"
	"io"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// macOS captures microphones via AudioToolbox AudioQueueNewInput with a single
// process-wide AudioQueueInputCallback and property listener (routed by stream
// ID), enumerates devices via CoreAudio HAL, and captures system audio loopback
// on macOS 14.2+ via CoreAudio Process Tap + private aggregate device.
//
// Read() only drains a Go RingBuffer and never touches native handles; Close()
// is the sole owner of AudioQueueStop, AudioQueueDispose, and tap teardown.

type darwinBackend struct{}

func defaultBackend() Backend { return darwinBackend{} }

// CoreAudio / AudioToolbox structs (verified against macOS SDK headers).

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

type audioQueueBuffer struct {
	audioDataBytesCapacity uint32
	audioData              unsafe.Pointer
	audioDataByteSize      uint32
	userData               uintptr
	packetDescCapacity     uint32
	packetDescs            uintptr
	packetDescCount        uint32
}

type audioObjectPropertyAddress struct {
	selector uint32
	scope    uint32
	element  uint32
}

type audioBuffer struct {
	numberChannels uint32
	dataByteSize   uint32
	data           uintptr
}

const (
	// AudioFormat & AudioQueue constants.
	kAudioFormatLinearPCM          = 0x6C70636D // 'lpcm'
	kAudioFormatFlagIsFloat        = 1
	kAudioFormatFlagIsPacked       = 8
	kAudioQueuePropertyIsRunning   = 0x6171726E // 'aqrn'
	kAudioQueuePropertyCurDevice   = 0x61716364 // 'aqcd'
	kAudioObjectSystemObject       = 1
	kAudioObjectPropertyScopeGlob  = 0x676C6F62 // 'glob'
	kAudioObjectPropertyScopeInput = 0x696E7074 // 'inpt'
	kAudioObjectPropertyElemMain   = 0

	// CoreAudio property selectors.
	kAudioHardwarePropertyDevices                      = 0x64657623 // 'dev#'
	kAudioHardwarePropertyDefaultInputDevice           = 0x64496E20 // 'dIn '
	kAudioHardwarePropertyTranslatePIDToProcObj        = 0x69643270 // 'id2p'
	kAudioDevicePropertyDeviceUID                      = 0x75696420 // 'uid '
	kAudioObjectPropertyName                           = 0x6C6E616D // 'lnam'
	kAudioDevicePropertyStreamConfiguration            = 0x736C6179 // 'slay'
	kAudioDevicePropertyNominalSampleRate              = 0x6E737274 // 'nsrt'
	kAudioTapPropertyUID                               = 0x74756964 // 'tuid'
	kCFStringEncodingUTF8                       uint32 = 0x08000100

	// AudioQueue SDK error codes (AudioQueue.h).
	kAudioQueueErrPermissions   = -66676
	kAudioQueueErrInvalidRunSt  = -66678
	kAudioQueueErrInvalidDevice = -66680

	darwinSystemDeviceID = "system"
)

var (
	darwinOnce sync.Once
	darwinErr  error

	// AudioToolbox.
	audioQueueNewInput          func(format *audioStreamBasicDescription, callback uintptr, user uintptr, runLoop, runLoopMode uintptr, flags uint32, out *uintptr) int32
	audioQueueAllocateBuffer    func(q uintptr, size uint32, out **audioQueueBuffer) int32
	audioQueueSetProperty       func(q uintptr, prop uint32, data unsafe.Pointer, size uint32) int32
	audioQueueGetProperty       func(q uintptr, prop uint32, data unsafe.Pointer, size *uint32) int32
	audioQueueAddPropListener   func(q uintptr, prop uint32, proc uintptr, user uintptr) int32
	audioQueueStart             func(q uintptr, at uintptr) int32
	audioQueueStop              func(q uintptr, immediate bool) int32
	audioQueueDispose           func(q uintptr, immediate bool) int32
	audioQueueEnqueueBufferAddr uintptr // C-memory-only call on callback path

	// Process-wide callbacks created once at load time.
	aqInputCB uintptr
	aqPropCB  uintptr

	// CoreAudio HAL.
	audioObjectGetPropertyDataSize   func(obj uint32, addr *audioObjectPropertyAddress, qualSize uint32, qual unsafe.Pointer, outSize *uint32) int32
	audioObjectGetPropertyData       func(obj uint32, addr *audioObjectPropertyAddress, qualSize uint32, qual unsafe.Pointer, ioSize *uint32, out unsafe.Pointer) int32
	audioHardwareCreateAggregateDev  func(desc uintptr, outDeviceID *uint32) int32
	audioHardwareDestroyAggregateDev func(deviceID uint32) int32
	audioHardwareCreateProcessTap    func(desc uintptr, outTapID *uint32) int32
	audioHardwareDestroyProcessTap   func(tapID uint32) int32
	darwinHasProcessTap              bool

	// CoreFoundation & libobjc.
	cfRelease                     func(ref uintptr)
	cfStringCreateWithCString     func(alloc uintptr, cstr *byte, enc uint32) uintptr
	cfStringGetLength             func(s uintptr) int64
	cfStringGetMaxSizeForEncoding func(length int64, enc uint32) int64
	cfStringGetCString            func(s uintptr, buf *byte, bufSize int64, enc uint32) bool
	objcPoolPush                  uintptr
	objcPoolPop                   uintptr

	// Active AudioQueue stream registry keyed by monotonic handle ID.
	aqNextHandle atomic.Uintptr
	aqRegistry   sync.Map // uintptr -> *aqCaptureStream
)

func loadDarwinAudio() error {
	darwinOnce.Do(func() {
		atLib, err := purego.Dlopen("/System/Library/Frameworks/AudioToolbox.framework/AudioToolbox", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			darwinErr = fmt.Errorf("audiocapture: load AudioToolbox: %w", err)
			return
		}
		caLib, err := purego.Dlopen("/System/Library/Frameworks/CoreAudio.framework/CoreAudio", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			darwinErr = fmt.Errorf("audiocapture: load CoreAudio: %w", err)
			return
		}
		cfLib, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			darwinErr = fmt.Errorf("audiocapture: load CoreFoundation: %w", err)
			return
		}
		_, _ = purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		objcLib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			darwinErr = fmt.Errorf("audiocapture: load libobjc: %w", err)
			return
		}

		purego.RegisterLibFunc(&audioQueueNewInput, atLib, "AudioQueueNewInput")
		purego.RegisterLibFunc(&audioQueueAllocateBuffer, atLib, "AudioQueueAllocateBuffer")
		purego.RegisterLibFunc(&audioQueueSetProperty, atLib, "AudioQueueSetProperty")
		purego.RegisterLibFunc(&audioQueueGetProperty, atLib, "AudioQueueGetProperty")
		purego.RegisterLibFunc(&audioQueueAddPropListener, atLib, "AudioQueueAddPropertyListener")
		purego.RegisterLibFunc(&audioQueueStart, atLib, "AudioQueueStart")
		purego.RegisterLibFunc(&audioQueueStop, atLib, "AudioQueueStop")
		purego.RegisterLibFunc(&audioQueueDispose, atLib, "AudioQueueDispose")
		audioQueueEnqueueBufferAddr, err = purego.Dlsym(atLib, "AudioQueueEnqueueBuffer")
		if err != nil {
			darwinErr = fmt.Errorf("audiocapture: dlsym AudioQueueEnqueueBuffer: %w", err)
			return
		}

		purego.RegisterLibFunc(&audioObjectGetPropertyDataSize, caLib, "AudioObjectGetPropertyDataSize")
		purego.RegisterLibFunc(&audioObjectGetPropertyData, caLib, "AudioObjectGetPropertyData")
		purego.RegisterLibFunc(&audioHardwareCreateAggregateDev, caLib, "AudioHardwareCreateAggregateDevice")
		purego.RegisterLibFunc(&audioHardwareDestroyAggregateDev, caLib, "AudioHardwareDestroyAggregateDevice")

		if sym, err := purego.Dlsym(caLib, "AudioHardwareCreateProcessTap"); err == nil && sym != 0 {
			if symD, err := purego.Dlsym(caLib, "AudioHardwareDestroyProcessTap"); err == nil && symD != 0 {
				purego.RegisterFunc(&audioHardwareCreateProcessTap, sym)
				purego.RegisterFunc(&audioHardwareDestroyProcessTap, symD)
				if objc.GetClass("CATapDescription") != 0 {
					darwinHasProcessTap = true
				}
			}
		}

		purego.RegisterLibFunc(&cfRelease, cfLib, "CFRelease")
		purego.RegisterLibFunc(&cfStringCreateWithCString, cfLib, "CFStringCreateWithCString")
		purego.RegisterLibFunc(&cfStringGetLength, cfLib, "CFStringGetLength")
		purego.RegisterLibFunc(&cfStringGetMaxSizeForEncoding, cfLib, "CFStringGetMaximumSizeForEncoding")
		purego.RegisterLibFunc(&cfStringGetCString, cfLib, "CFStringGetCString")

		objcPoolPush, err = purego.Dlsym(objcLib, "objc_autoreleasePoolPush")
		if err != nil {
			darwinErr = fmt.Errorf("audiocapture: dlsym objc_autoreleasePoolPush: %w", err)
			return
		}
		objcPoolPop, err = purego.Dlsym(objcLib, "objc_autoreleasePoolPop")
		if err != nil {
			darwinErr = fmt.Errorf("audiocapture: dlsym objc_autoreleasePoolPop: %w", err)
			return
		}

		// Create each purego callback ONCE for the lifetime of the process.
		aqInputCB = purego.NewCallback(aqInputCallback)
		aqPropCB = purego.NewCallback(aqPropertyCallback)
	})
	return darwinErr
}

// aqInputCallback is the single process-wide AudioQueueInputCallback.
// It copies filled C buffer samples into the stream's lock-free RingBuffer
// and re-enqueues the exact returned buffer pointer.
func aqInputCallback(userData, aq uintptr, buf *audioQueueBuffer, _ uintptr, _ uint32, _ uintptr) {
	v, ok := aqRegistry.Load(userData)
	if !ok {
		return
	}
	d := v.(*aqCaptureStream)
	if d.stopping.Load() || buf == nil {
		return
	}
	if nSamples := int(buf.audioDataByteSize) / 4; nSamples > 0 && buf.audioData != nil {
		src := unsafe.Slice((*float32)(buf.audioData), nSamples)
		d.ring.WriteAligned(src, d.format.Channels)
		select {
		case d.readyCh <- struct{}{}:
		default:
		}
	}
	if !d.stopping.Load() {
		// buf is C memory owned by AudioQueue; SyscallN allocates nothing.
		st, _, _ := purego.SyscallN(audioQueueEnqueueBufferAddr, aq, uintptr(unsafe.Pointer(buf)), 0, 0)
		if int32(st) != 0 && !d.stopping.Load() {
			d.fail(darwinOSStatusError("AudioQueueEnqueueBuffer", int32(st)))
		}
	}
}

// aqPropertyCallback detects unexpected device loss / AudioQueue invalidation.
func aqPropertyCallback(userData, aq uintptr, propID uint32) {
	if propID != kAudioQueuePropertyIsRunning {
		return
	}
	v, ok := aqRegistry.Load(userData)
	if !ok {
		return
	}
	d := v.(*aqCaptureStream)
	if d.stopping.Load() {
		return
	}
	var running uint32
	size := uint32(unsafe.Sizeof(running))
	if st := audioQueueGetProperty(aq, kAudioQueuePropertyIsRunning, unsafe.Pointer(&running), &size); st == 0 && running == 0 {
		d.fail(fmt.Errorf("%w: audio queue stopped unexpectedly", ErrNoDevice))
	}
}

func cfStringToGo(ref uintptr) string {
	if ref == 0 {
		return ""
	}
	n := cfStringGetLength(ref)
	if n <= 0 {
		return ""
	}
	maxLen := cfStringGetMaxSizeForEncoding(n, kCFStringEncodingUTF8) + 1
	buf := make([]byte, maxLen)
	if !cfStringGetCString(ref, &buf[0], maxLen, kCFStringEncodingUTF8) {
		return ""
	}
	for i, b := range buf {
		if b == 0 {
			return string(buf[:i])
		}
	}
	return string(buf)
}

func goStringToCF(s string) uintptr {
	b := append([]byte(s), 0)
	ref := cfStringCreateWithCString(0, &b[0], kCFStringEncodingUTF8)
	runtime.KeepAlive(b)
	return ref
}

func darwinDefaultInputDeviceID() uint32 {
	addr := audioObjectPropertyAddress{
		selector: kAudioHardwarePropertyDefaultInputDevice,
		scope:    kAudioObjectPropertyScopeGlob,
		element:  kAudioObjectPropertyElemMain,
	}
	var devID uint32
	size := uint32(unsafe.Sizeof(devID))
	if st := audioObjectGetPropertyData(kAudioObjectSystemObject, &addr, 0, nil, &size, unsafe.Pointer(&devID)); st != 0 {
		return 0
	}
	return devID
}

func darwinDeviceInputChannels(devID uint32) int {
	addr := audioObjectPropertyAddress{
		selector: kAudioDevicePropertyStreamConfiguration,
		scope:    kAudioObjectPropertyScopeInput,
		element:  kAudioObjectPropertyElemMain,
	}
	var size uint32
	if st := audioObjectGetPropertyDataSize(devID, &addr, 0, nil, &size); st != 0 || size < 8 {
		return 0
	}
	raw := make([]byte, size)
	if st := audioObjectGetPropertyData(devID, &addr, 0, nil, &size, unsafe.Pointer(&raw[0])); st != 0 {
		return 0
	}
	numBufs := *(*uint32)(unsafe.Pointer(&raw[0]))
	const bufOffset = 8
	bufSize := int(unsafe.Sizeof(audioBuffer{}))
	total := 0
	for i := range int(numBufs) {
		off := bufOffset + i*bufSize
		if off+bufSize > len(raw) {
			break
		}
		ab := (*audioBuffer)(unsafe.Pointer(&raw[off]))
		total += int(ab.numberChannels)
	}
	runtime.KeepAlive(raw)
	return total
}

func darwinDeviceStringProp(devID uint32, selector uint32) string {
	addr := audioObjectPropertyAddress{
		selector: selector,
		scope:    kAudioObjectPropertyScopeGlob,
		element:  kAudioObjectPropertyElemMain,
	}
	var ref uintptr
	size := uint32(unsafe.Sizeof(ref))
	if st := audioObjectGetPropertyData(devID, &addr, 0, nil, &size, unsafe.Pointer(&ref)); st != 0 || ref == 0 {
		return ""
	}
	defer cfRelease(ref)
	return cfStringToGo(ref)
}

func darwinDeviceSampleRate(devID uint32) int {
	addr := audioObjectPropertyAddress{
		selector: kAudioDevicePropertyNominalSampleRate,
		scope:    kAudioObjectPropertyScopeGlob,
		element:  kAudioObjectPropertyElemMain,
	}
	var rate float64
	size := uint32(unsafe.Sizeof(rate))
	if st := audioObjectGetPropertyData(devID, &addr, 0, nil, &size, unsafe.Pointer(&rate)); st != 0 {
		return 0
	}
	return int(math.Round(rate))
}

func (darwinBackend) Devices() ([]Device, error) {
	if err := loadDarwinAudio(); err != nil {
		return nil, err
	}
	addr := audioObjectPropertyAddress{
		selector: kAudioHardwarePropertyDevices,
		scope:    kAudioObjectPropertyScopeGlob,
		element:  kAudioObjectPropertyElemMain,
	}
	var size uint32
	if st := audioObjectGetPropertyDataSize(kAudioObjectSystemObject, &addr, 0, nil, &size); st != 0 {
		return nil, fmt.Errorf("audiocapture: CoreAudio device list size failed (OSStatus %d)", st)
	}
	count := int(size) / 4
	ids := make([]uint32, count)
	if count > 0 {
		if st := audioObjectGetPropertyData(kAudioObjectSystemObject, &addr, 0, nil, &size, unsafe.Pointer(&ids[0])); st != 0 {
			return nil, fmt.Errorf("audiocapture: CoreAudio device list failed (OSStatus %d)", st)
		}
	}
	defID := darwinDefaultInputDeviceID()
	devs := make([]Device, 0, count+1)
	for _, id := range ids {
		ch := darwinDeviceInputChannels(id)
		if ch <= 0 {
			continue
		}
		uid := darwinDeviceStringProp(id, kAudioDevicePropertyDeviceUID)
		if uid == "" {
			continue
		}
		name := darwinDeviceStringProp(id, kAudioObjectPropertyName)
		if name == "" {
			name = uid
		}
		devs = append(devs, Device{
			ID:         uid,
			Name:       name,
			Kind:       KindMicrophone,
			Channels:   ch,
			SampleRate: darwinDeviceSampleRate(id),
			IsDefault:  id == defID,
		})
	}
	if darwinHasProcessTap {
		devs = append(devs, Device{
			ID:         darwinSystemDeviceID,
			Name:       "System Audio",
			Kind:       KindSystem,
			Channels:   2,
			SampleRate: 48000,
			IsDefault:  true,
		})
	}
	return devs, nil
}

type aqCaptureStream struct {
	handle      uintptr
	format      Format
	q           uintptr
	tapID       uint32
	aggDeviceID uint32

	ring      *RingBuffer
	readyCh   chan struct{}
	closedCh  chan struct{}
	stopping  atomic.Bool
	closeOnce sync.Once

	errMu     sync.Mutex
	streamErr error
	errCh     chan struct{}
	errOnce   sync.Once
}

func (d *aqCaptureStream) fail(err error) {
	d.errOnce.Do(func() {
		d.errMu.Lock()
		d.streamErr = err
		d.errMu.Unlock()
		close(d.errCh)
	})
}

func (darwinBackend) Open(req StreamRequest) (Stream, error) {
	if err := loadDarwinAudio(); err != nil {
		return nil, err
	}
	f := req.Format
	var (
		targetUID   string
		tapID       uint32
		aggDeviceID uint32
	)
	if req.SystemAudio || req.DeviceID == darwinSystemDeviceID {
		uid, tID, aID, err := createDarwinSystemTap(f.Channels, req.ExcludePIDs)
		if err != nil {
			return nil, err
		}
		targetUID = uid
		tapID = tID
		aggDeviceID = aID
	} else if req.DeviceID != "" {
		devs, err := (darwinBackend{}).Devices()
		if err != nil {
			return nil, err
		}
		found := false
		for _, d := range devs {
			if d.ID == req.DeviceID && d.Kind == KindMicrophone {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("%w: %q", ErrDeviceNotFound, req.DeviceID)
		}
		targetUID = req.DeviceID
	}

	framesPerBuf := max(128, f.FramesForDuration(req.FrameDuration))
	const numBufs = 6
	desc := audioStreamBasicDescription{
		sampleRate:       float64(f.SampleRate),
		formatID:         kAudioFormatLinearPCM,
		formatFlags:      kAudioFormatFlagIsFloat | kAudioFormatFlagIsPacked,
		bytesPerPacket:   uint32(f.Channels * 4),
		framesPerPacket:  1,
		bytesPerFrame:    uint32(f.Channels * 4),
		channelsPerFrame: uint32(f.Channels),
		bitsPerChannel:   32,
	}

	handle := aqNextHandle.Add(1)
	d := &aqCaptureStream{
		handle:      handle,
		format:      f,
		tapID:       tapID,
		aggDeviceID: aggDeviceID,
		ring:        NewRingBuffer(max(framesPerBuf*numBufs*f.Channels*2, f.SampleRate*f.Channels)),
		readyCh:     make(chan struct{}, 1),
		closedCh:    make(chan struct{}),
		errCh:       make(chan struct{}),
	}
	aqRegistry.Store(handle, d)

	if st := audioQueueNewInput(&desc, aqInputCB, handle, 0, 0, 0, &d.q); st != 0 {
		d.Close()
		return nil, darwinOSStatusError("AudioQueueNewInput", st)
	}

	if targetUID != "" {
		cfUID := goStringToCF(targetUID)
		st := audioQueueSetProperty(d.q, kAudioQueuePropertyCurDevice, unsafe.Pointer(&cfUID), uint32(unsafe.Sizeof(cfUID)))
		cfRelease(cfUID)
		if st != 0 {
			d.Close()
			return nil, darwinOSStatusError("AudioQueueSetProperty(CurrentDevice)", st)
		}
	}

	if st := audioQueueAddPropListener(d.q, kAudioQueuePropertyIsRunning, aqPropCB, handle); st != 0 {
		d.Close()
		return nil, darwinOSStatusError("AudioQueueAddPropertyListener", st)
	}

	bufBytes := uint32(framesPerBuf * f.Channels * 4)
	for range numBufs {
		var b *audioQueueBuffer
		if st := audioQueueAllocateBuffer(d.q, bufBytes, &b); st != 0 {
			d.Close()
			return nil, darwinOSStatusError("AudioQueueAllocateBuffer", st)
		}
		if st, _, _ := purego.SyscallN(audioQueueEnqueueBufferAddr, d.q, uintptr(unsafe.Pointer(b)), 0, 0); int32(st) != 0 {
			d.Close()
			return nil, darwinOSStatusError("AudioQueueEnqueueBuffer", int32(st))
		}
	}

	if st := audioQueueStart(d.q, 0); st != 0 {
		d.Close()
		return nil, darwinOSStatusError("AudioQueueStart", st)
	}

	return d, nil
}

func darwinOSStatusError(what string, st int32) error {
	switch st {
	case -50: // paramErr
		return fmt.Errorf("audiocapture: %s invalid parameter (OSStatus %d)", what, st)
	case kAudioQueueErrPermissions, 0x21707269: // -66676 or '!pri'
		return fmt.Errorf("%w (%s OSStatus %d)", ErrPermissionDenied, what, st)
	case kAudioQueueErrInvalidDevice: // -66680
		return fmt.Errorf("%w (%s OSStatus %d)", ErrNoDevice, what, st)
	case kAudioQueueErrInvalidRunSt: // -66678
		return fmt.Errorf("audiocapture: %s invalid run state (OSStatus %d)", what, st)
	default:
		return fmt.Errorf("audiocapture: %s failed (OSStatus %d)", what, st)
	}
}

func (d *aqCaptureStream) Format() Format { return d.format }

func (d *aqCaptureStream) Read(dst []float32) (int, error) {
	ch := d.format.Channels
	dst = dst[:len(dst)/ch*ch]
	if len(dst) == 0 {
		return 0, nil
	}
	for {
		if n := d.ring.Read(dst); n > 0 {
			return n, nil
		}
		select {
		case <-d.closedCh:
			if n := d.ring.Read(dst); n > 0 {
				return n, nil
			}
			return 0, io.EOF
		case <-d.errCh:
			if n := d.ring.Read(dst); n > 0 {
				return n, nil
			}
			d.errMu.Lock()
			err := d.streamErr
			d.errMu.Unlock()
			return 0, err
		case <-d.readyCh:
		}
	}
}

func (d *aqCaptureStream) Close() error {
	d.closeOnce.Do(func() {
		d.stopping.Store(true)
		if d.q != 0 {
			// Synchronous stop + dispose FIRST so any in-flight callback
			// finishes writing tail samples before closedCh publishes EOF.
			audioQueueStop(d.q, true)
			audioQueueDispose(d.q, true)
			d.q = 0
		}
		aqRegistry.Delete(d.handle)
		if d.aggDeviceID != 0 {
			audioHardwareDestroyAggregateDev(d.aggDeviceID)
			d.aggDeviceID = 0
		}
		if d.tapID != 0 {
			audioHardwareDestroyProcessTap(d.tapID)
			d.tapID = 0
		}
		close(d.closedCh)
	})
	return nil
}

// createDarwinSystemTap creates a CoreAudio Process Tap + private aggregate
// device on macOS 14.2+ for zero-dependency system audio loopback capture.
func createDarwinSystemTap(channels int, excludePIDs []int) (aggUID string, tapID, aggID uint32, err error) {
	if !darwinHasProcessTap {
		return "", 0, 0, fmt.Errorf("audiocapture: system audio capture requires macOS 14.2 or later: %w", errors.ErrUnsupported)
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool, _, _ := purego.SyscallN(objcPoolPush)
	defer purego.SyscallN(objcPoolPop, pool)

	nsMutableArray := objc.ID(objc.GetClass("NSMutableArray"))
	nsNumber := objc.ID(objc.GetClass("NSNumber"))
	nsString := objc.ID(objc.GetClass("NSString"))
	nsDict := objc.ID(objc.GetClass("NSMutableDictionary"))

	excludeArr := nsMutableArray.Send(objc.RegisterName("array"))
	selNumUint32 := objc.RegisterName("numberWithUnsignedInt:")
	selAddObj := objc.RegisterName("addObject:")

	for _, pid := range excludePIDs {
		p := int32(pid)
		var procObj uint32
		size := uint32(unsafe.Sizeof(procObj))
		addr := audioObjectPropertyAddress{
			selector: kAudioHardwarePropertyTranslatePIDToProcObj,
			scope:    kAudioObjectPropertyScopeGlob,
			element:  kAudioObjectPropertyElemMain,
		}
		if st := audioObjectGetPropertyData(kAudioObjectSystemObject, &addr, uint32(unsafe.Sizeof(p)), unsafe.Pointer(&p), &size, unsafe.Pointer(&procObj)); st == 0 && procObj != 0 {
			num := nsNumber.Send(selNumUint32, procObj)
			excludeArr.Send(selAddObj, num)
		}
	}

	tapDescCls := objc.ID(objc.GetClass("CATapDescription"))
	tapDesc := tapDescCls.Send(objc.RegisterName("alloc"))
	if channels == 1 {
		tapDesc = tapDesc.Send(objc.RegisterName("initMonoGlobalTapButExcludeProcesses:"), excludeArr)
	} else {
		tapDesc = tapDesc.Send(objc.RegisterName("initStereoGlobalTapButExcludeProcesses:"), excludeArr)
	}
	if tapDesc == 0 {
		return "", 0, 0, errors.New("audiocapture: failed to initialize CATapDescription")
	}
	defer tapDesc.Send(objc.RegisterName("release"))

	// Unmuted tap: audio still plays through the speakers while captured.
	tapDesc.Send(objc.RegisterName("setMuteBehavior:"), 0)

	if st := audioHardwareCreateProcessTap(uintptr(tapDesc), &tapID); st != 0 {
		return "", 0, 0, darwinOSStatusError("AudioHardwareCreateProcessTap", st)
	}

	tapUID := darwinDeviceStringProp(tapID, kAudioTapPropertyUID)
	if tapUID == "" {
		audioHardwareDestroyProcessTap(tapID)
		return "", 0, 0, errors.New("audiocapture: failed to read process tap UID")
	}

	nsStr := func(s string) objc.ID {
		b := append([]byte(s), 0)
		id := nsString.Send(objc.RegisterName("stringWithUTF8String:"), &b[0])
		runtime.KeepAlive(b)
		return id
	}
	nsBoolTrue := nsNumber.Send(objc.RegisterName("numberWithBool:"), true)
	selSetObjKey := objc.RegisterName("setObject:forKey:")

	subTap := nsDict.Send(objc.RegisterName("dictionary"))
	subTap.Send(selSetObjKey, nsStr(tapUID), nsStr("uid"))
	subTap.Send(selSetObjKey, nsBoolTrue, nsStr("drift"))

	tapsArr := nsMutableArray.Send(objc.RegisterName("array"))
	tapsArr.Send(selAddObj, subTap)

	aggUID = fmt.Sprintf("dev.mygo.audiocapture.tap.%d.%d", time.Now().UnixNano(), tapID)
	aggDict := nsDict.Send(objc.RegisterName("dictionary"))
	aggDict.Send(selSetObjKey, nsStr(aggUID), nsStr("uid"))
	aggDict.Send(selSetObjKey, nsStr("MyGo Audio Capture Tap"), nsStr("name"))
	aggDict.Send(selSetObjKey, nsBoolTrue, nsStr("private"))
	aggDict.Send(selSetObjKey, nsBoolTrue, nsStr("tapautostart"))
	aggDict.Send(selSetObjKey, tapsArr, nsStr("taps"))

	if st := audioHardwareCreateAggregateDev(uintptr(aggDict), &aggID); st != 0 {
		audioHardwareDestroyProcessTap(tapID)
		return "", 0, 0, darwinOSStatusError("AudioHardwareCreateAggregateDevice", st)
	}
	return aggUID, tapID, aggID, nil
}
