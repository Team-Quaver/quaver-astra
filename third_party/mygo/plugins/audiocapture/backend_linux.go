//go:build linux && !android && (amd64 || arm64)

package audiocapture

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Linux captures audio through PulseAudio's asynchronous threaded mainloop API
// (libpulse.so.0, which PipeWire serves seamlessly, including @DEFAULT_MONITOR@
// for system audio loopback) so Close() interrupts immediately even on silent
// sources, falling back to ALSA (libasound.so.2) on a single dedicated worker
// goroutine when PulseAudio is unavailable.
//
// DeviceID values are strictly validated against enumerated hardware devices
// before being passed to PulseAudio or ALSA so untrusted callers cannot inject
// ALSA configuration expressions.

type linuxBackend struct{}

func defaultBackend() Backend { return linuxBackend{} }

type paSampleSpec struct {
	format   int32
	rate     uint32
	channels uint8
}

const (
	paChannelsMax  = 32
	paInvalidIndex = ^uint32(0)
)

type paChannelMap struct {
	channels uint8
	mapPos   [paChannelsMax]int32
}

type paCVolume struct {
	channels uint8
	values   [paChannelsMax]uint32
}

// paSourceInfoPrefix matches the leading fields of PulseAudio's struct pa_source_info
// on 64-bit Linux (SysV ABI for amd64/arm64) through monitor_of_sink.
type paSourceInfoPrefix struct {
	name          *byte
	index         uint32
	description   *byte
	sampleSpec    paSampleSpec
	channelMap    paChannelMap
	ownerModule   uint32
	volume        paCVolume
	mute          int32
	monitorOfSink uint32
}

type paBufferAttr struct {
	maxLength, tLength, preBuf, minReq, fragSize uint32
}

const (
	paSampleFloat32LE = 5

	// pa_context_state_t
	paContextReady      = 4
	paContextFailed     = 5
	paContextTerminated = 6

	// pa_stream_state_t
	paStreamReady      = 2
	paStreamFailed     = 3
	paStreamTerminated = 4

	// pa_operation_state_t
	paOperationRunning = 0

	// pa_stream_flags_t (from pulse/def.h)
	paStreamDontMove      = 0x0200
	paStreamAdjustLatency = 0x2000

	// ALSA constants
	sndPcmStreamCapture       = 1
	sndPcmNonblock            = 1
	sndPcmFormatFloatLE       = 14
	sndPcmAccessRWInterleaved = 3
	alsaErrAgain              = -11 // -EAGAIN
	alsaErrPipe               = -32 // -EPIPE (overrun)
	alsaErrNoSys              = -38 // -ENOSYS
	alsaErrStrPipe            = -86 // -ESTRPIPE (suspend)

	linuxDefaultMicID     = "default"
	linuxDefaultMonitorID = "@DEFAULT_MONITOR@"
)

var (
	pulseOnce sync.Once
	pulseErr  error

	paMainloopNew      func() uintptr
	paMainloopGetAPI   func(m uintptr) uintptr
	paMainloopStart    func(m uintptr) int32
	paMainloopStop     func(m uintptr)
	paMainloopFree     func(m uintptr)
	paMainloopLock     func(m uintptr)
	paMainloopUnlock   func(m uintptr)
	paMainloopWait     func(m uintptr)
	paMainloopSignal   func(m uintptr, waitForAccept int32)
	paContextNew       func(api uintptr, name *byte) uintptr
	paContextSetState  func(c uintptr, cb uintptr, userdata uintptr)
	paContextConnect   func(c uintptr, server *byte, flags int32, api uintptr) int32
	paContextGetState  func(c uintptr) int32
	paContextErrno     func(c uintptr) int32
	paContextDisconn   func(c uintptr)
	paContextUnref     func(c uintptr)
	paContextGetSrc    func(c uintptr, name *byte, cb uintptr, userdata uintptr) uintptr
	paOpGetState       func(op uintptr) int32
	paOpCancel         func(op uintptr)
	paOpUnref          func(op uintptr)
	paStreamNew        func(c uintptr, name *byte, ss *paSampleSpec, chmap unsafe.Pointer) uintptr
	paStreamSetState   func(s uintptr, cb uintptr, userdata uintptr)
	paStreamSetReadCB  func(s uintptr, cb uintptr, userdata uintptr)
	paStreamConnRecord func(s uintptr, dev *byte, attr *paBufferAttr, flags int32) int32
	paStreamGetState   func(s uintptr) int32
	paStreamGetDevName func(s uintptr) *byte
	paStreamSetMovedCB func(s uintptr, cb uintptr, userdata uintptr)
	paStreamPeek       func(s uintptr, data *unsafe.Pointer, nbytes *uintptr) int32
	paStreamDrop       func(s uintptr) int32
	paStreamDisconn    func(s uintptr) int32
	paStreamUnref      func(s uintptr)
	paStrerror         func(err int32) string

	// Process-wide PulseAudio callbacks created once at startup.
	paCtxStateCB    uintptr
	paStreamStateCB uintptr
	paStreamReadCB  uintptr
	paStreamMovedCB uintptr
	paSourceInfoCB  uintptr

	paNextHandle atomic.Uintptr
	paRegistry   sync.Map // uintptr -> *pulseCaptureStream

	errSourceKindMismatch = errors.New("audiocapture: resolved PulseAudio source kind does not match request")

	alsaOnce sync.Once
	alsaErr  error

	sndPcmOpen         func(pcm *uintptr, name *byte, stream int32, mode int32) int32
	sndPcmSetParams    func(pcm uintptr, format, access int32, channels, rate uint32, softResample int32, latency uint32) int32
	sndPcmPrepare      func(pcm uintptr) int32
	sndPcmStart        func(pcm uintptr) int32
	sndPcmResume       func(pcm uintptr) int32
	sndPcmWait         func(pcm uintptr, timeoutMs int32) int32
	sndPcmReadi        func(pcm uintptr, buf *float32, frames uint64) int64
	sndPcmDrop         func(pcm uintptr) int32
	sndPcmClose        func(pcm uintptr) int32
	sndStrerror        func(err int32) string
	sndDeviceNameHint  func(card int32, iface *byte, hints *uintptr) int32
	sndDeviceNameGetH  func(hint unsafe.Pointer, id *byte) *byte
	sndDeviceNameFreeH func(hints uintptr) int32
	libcFree           func(ptr unsafe.Pointer)
)

func loadPulse() error {
	pulseOnce.Do(func() {
		lib, err := purego.Dlopen("libpulse.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			pulseErr = err
			return
		}
		purego.RegisterLibFunc(&paMainloopNew, lib, "pa_threaded_mainloop_new")
		purego.RegisterLibFunc(&paMainloopGetAPI, lib, "pa_threaded_mainloop_get_api")
		purego.RegisterLibFunc(&paMainloopStart, lib, "pa_threaded_mainloop_start")
		purego.RegisterLibFunc(&paMainloopStop, lib, "pa_threaded_mainloop_stop")
		purego.RegisterLibFunc(&paMainloopFree, lib, "pa_threaded_mainloop_free")
		purego.RegisterLibFunc(&paMainloopLock, lib, "pa_threaded_mainloop_lock")
		purego.RegisterLibFunc(&paMainloopUnlock, lib, "pa_threaded_mainloop_unlock")
		purego.RegisterLibFunc(&paMainloopWait, lib, "pa_threaded_mainloop_wait")
		purego.RegisterLibFunc(&paMainloopSignal, lib, "pa_threaded_mainloop_signal")
		purego.RegisterLibFunc(&paContextNew, lib, "pa_context_new")
		purego.RegisterLibFunc(&paContextSetState, lib, "pa_context_set_state_callback")
		purego.RegisterLibFunc(&paContextConnect, lib, "pa_context_connect")
		purego.RegisterLibFunc(&paContextGetState, lib, "pa_context_get_state")
		purego.RegisterLibFunc(&paContextErrno, lib, "pa_context_errno")
		purego.RegisterLibFunc(&paContextDisconn, lib, "pa_context_disconnect")
		purego.RegisterLibFunc(&paContextUnref, lib, "pa_context_unref")
		purego.RegisterLibFunc(&paContextGetSrc, lib, "pa_context_get_source_info_by_name")
		purego.RegisterLibFunc(&paOpGetState, lib, "pa_operation_get_state")
		purego.RegisterLibFunc(&paOpCancel, lib, "pa_operation_cancel")
		purego.RegisterLibFunc(&paOpUnref, lib, "pa_operation_unref")
		purego.RegisterLibFunc(&paStreamNew, lib, "pa_stream_new")
		purego.RegisterLibFunc(&paStreamSetState, lib, "pa_stream_set_state_callback")
		purego.RegisterLibFunc(&paStreamSetReadCB, lib, "pa_stream_set_read_callback")
		purego.RegisterLibFunc(&paStreamConnRecord, lib, "pa_stream_connect_record")
		purego.RegisterLibFunc(&paStreamGetState, lib, "pa_stream_get_state")
		purego.RegisterLibFunc(&paStreamGetDevName, lib, "pa_stream_get_device_name")
		purego.RegisterLibFunc(&paStreamSetMovedCB, lib, "pa_stream_set_moved_callback")
		purego.RegisterLibFunc(&paStreamPeek, lib, "pa_stream_peek")
		purego.RegisterLibFunc(&paStreamDrop, lib, "pa_stream_drop")
		purego.RegisterLibFunc(&paStreamDisconn, lib, "pa_stream_disconnect")
		purego.RegisterLibFunc(&paStreamUnref, lib, "pa_stream_unref")
		purego.RegisterLibFunc(&paStrerror, lib, "pa_strerror")

		paCtxStateCB = purego.NewCallback(onPAContextState)
		paStreamStateCB = purego.NewCallback(onPAStreamState)
		paStreamReadCB = purego.NewCallback(onPAStreamRead)
		paStreamMovedCB = purego.NewCallback(onPAStreamMoved)
		paSourceInfoCB = purego.NewCallback(onPASourceInfo)
	})
	return pulseErr
}

func onPAContextState(ctx, userdata uintptr) {
	v, ok := paRegistry.Load(userdata)
	if !ok {
		return
	}
	p := v.(*pulseCaptureStream)
	st := paContextGetState(ctx)
	if st == paContextFailed || st == paContextTerminated {
		if !p.stopping.Load() {
			p.fail(fmt.Errorf("audiocapture: PulseAudio context ended: %s", paStrerror(paContextErrno(ctx))))
		}
	}
	paMainloopSignal(p.ml, 0)
}

func onPAStreamState(stream, userdata uintptr) {
	v, ok := paRegistry.Load(userdata)
	if !ok {
		return
	}
	p := v.(*pulseCaptureStream)
	st := paStreamGetState(stream)
	if st == paStreamFailed || st == paStreamTerminated {
		if !p.stopping.Load() {
			p.fail(fmt.Errorf("audiocapture: PulseAudio stream ended: %s", paStrerror(paContextErrno(p.ctx))))
		}
	}
	paMainloopSignal(p.ml, 0)
}

func onPAStreamRead(stream, _ uintptr, userdata uintptr) {
	v, ok := paRegistry.Load(userdata)
	if !ok {
		return
	}
	p := v.(*pulseCaptureStream)
	if p.stopping.Load() {
		return
	}
	if !p.verified.Load() {
		// Discard any audio arriving before source-kind authorization completes
		// so unauthorized samples can never reach p.ring.
		for {
			var data unsafe.Pointer
			var nbytes uintptr
			if paStreamPeek(stream, &data, &nbytes) < 0 || nbytes == 0 {
				return
			}
			paStreamDrop(stream)
		}
	}
	for {
		var data unsafe.Pointer
		var nbytes uintptr
		if paStreamPeek(stream, &data, &nbytes) < 0 {
			p.fail(fmt.Errorf("audiocapture: PulseAudio peek failed: %s", paStrerror(paContextErrno(p.ctx))))
			return
		}
		if nbytes == 0 {
			return
		}
		if data != nil {
			nSamples := int(nbytes) / 4
			if nSamples > 0 {
				p.ring.WriteAligned(unsafe.Slice((*float32)(data), nSamples), p.format.Channels)
			}
		} else if nSamples := int(nbytes) / 4; nSamples > 0 {
			// Hole in stream: emit silence aligned to whole frames.
			ch := p.format.Channels
			rem := nSamples - nSamples%ch
			for rem > 0 {
				n := min(rem, len(p.zeroBuf))
				n -= n % ch
				if n == 0 {
					break
				}
				p.ring.WriteAligned(p.zeroBuf[:n], ch)
				rem -= n
			}
		}
		paStreamDrop(stream)
		select {
		case p.readyCh <- struct{}{}:
		default:
		}
	}
}

func onPAStreamMoved(stream, userdata uintptr) {
	v, ok := paRegistry.Load(userdata)
	if !ok {
		return
	}
	p := v.(*pulseCaptureStream)
	if p.stopping.Load() {
		return
	}
	// PA_STREAM_DONT_MOVE pins the stream to its authorized source; if the
	// server forcibly moves it anyway, fail closed immediately rather than
	// delivering audio from an unverified source.
	p.stopping.Store(true)
	p.fail(fmt.Errorf("%w: PulseAudio stream moved from authorized source to %q", errSourceKindMismatch, goCString(paStreamGetDevName(stream))))
	paMainloopSignal(p.ml, 0)
}

func onPASourceInfo(_ uintptr, info *paSourceInfoPrefix, eol int32, userdata uintptr) {
	v, ok := paRegistry.Load(userdata)
	if !ok {
		return
	}
	p := v.(*pulseCaptureStream)
	if eol != 0 {
		p.sourceInfoDone = true
		paMainloopSignal(p.ml, 0)
		return
	}
	if info != nil {
		p.sourceInfoFound = true
		p.sourceMonitorOfSink = info.monitorOfSink
	}
}

func checkPulseSourceMonitor(actualDev string, monitorOfSink uint32, found bool, wantSystem bool) error {
	if actualDev == "" || !found {
		return fmt.Errorf("%w: unable to verify PulseAudio source metadata for %q", errSourceKindMismatch, actualDev)
	}
	isMonitor := monitorOfSink != paInvalidIndex
	if !wantSystem && isMonitor {
		return fmt.Errorf("%w: PulseAudio source %q is a monitor of sink %d, not a microphone", errSourceKindMismatch, actualDev, monitorOfSink)
	}
	if wantSystem && !isMonitor {
		return fmt.Errorf("%w: PulseAudio source %q is not a monitor source", errSourceKindMismatch, actualDev)
	}
	return nil
}

func loadALSA() error {
	alsaOnce.Do(func() {
		lib, err := purego.Dlopen("libasound.so.2", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			alsaErr = err
			return
		}
		purego.RegisterLibFunc(&sndPcmOpen, lib, "snd_pcm_open")
		purego.RegisterLibFunc(&sndPcmSetParams, lib, "snd_pcm_set_params")
		purego.RegisterLibFunc(&sndPcmPrepare, lib, "snd_pcm_prepare")
		purego.RegisterLibFunc(&sndPcmStart, lib, "snd_pcm_start")
		purego.RegisterLibFunc(&sndPcmResume, lib, "snd_pcm_resume")
		purego.RegisterLibFunc(&sndPcmWait, lib, "snd_pcm_wait")
		purego.RegisterLibFunc(&sndPcmReadi, lib, "snd_pcm_readi")
		purego.RegisterLibFunc(&sndPcmDrop, lib, "snd_pcm_drop")
		purego.RegisterLibFunc(&sndPcmClose, lib, "snd_pcm_close")
		purego.RegisterLibFunc(&sndStrerror, lib, "snd_strerror")
		if sym, err := purego.Dlsym(lib, "snd_device_name_hint"); err == nil && sym != 0 {
			purego.RegisterFunc(&sndDeviceNameHint, sym)
			purego.RegisterLibFunc(&sndDeviceNameGetH, lib, "snd_device_name_get_hint")
			purego.RegisterLibFunc(&sndDeviceNameFreeH, lib, "snd_device_name_free_hint")
			purego.RegisterLibFunc(&libcFree, purego.RTLD_DEFAULT, "free")
		}
	})
	return alsaErr
}

func cstr(s string) *byte {
	b := append([]byte(s), 0)
	return &b[0]
}

func goCString(p *byte) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

func appName() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Base(exe)
	}
	return "mygo"
}

func (linuxBackend) Devices() ([]Device, error) {
	var devs []Device
	hasPulse := loadPulse() == nil
	if hasPulse {
		devs = append(devs,
			Device{
				ID:         linuxDefaultMicID,
				Name:       "Default Microphone",
				Kind:       KindMicrophone,
				Channels:   2,
				SampleRate: 48000,
				IsDefault:  true,
			},
			Device{
				ID:         linuxDefaultMonitorID,
				Name:       "System Audio (Monitor)",
				Kind:       KindSystem,
				Channels:   2,
				SampleRate: 48000,
				IsDefault:  true,
			},
		)
	}
	if loadALSA() == nil && sndDeviceNameHint != nil {
		var hints uintptr
		if sndDeviceNameHint(-1, cstr("pcm"), &hints) == 0 && hints != 0 {
			defer sndDeviceNameFreeH(hints)
			for i := 0; ; i++ {
				slot := *(*unsafe.Pointer)(unsafe.Add(*(*unsafe.Pointer)(unsafe.Pointer(&hints)), i*int(unsafe.Sizeof(uintptr(0)))))
				if slot == nil {
					break
				}
				ioid := sndDeviceNameGetH(slot, cstr("IOID"))
				if ioid != nil {
					ioStr := goCString(ioid)
					libcFree(unsafe.Pointer(ioid))
					if ioStr == "Output" {
						continue
					}
				}
				namePtr := sndDeviceNameGetH(slot, cstr("NAME"))
				if namePtr == nil {
					continue
				}
				id := goCString(namePtr)
				libcFree(unsafe.Pointer(namePtr))
				if id == "" || id == "null" || (hasPulse && id == "default") {
					continue
				}
				desc := id
				if descPtr := sndDeviceNameGetH(slot, cstr("DESC")); descPtr != nil {
					if d := strings.ReplaceAll(goCString(descPtr), "\n", " - "); d != "" {
						desc = d
					}
					libcFree(unsafe.Pointer(descPtr))
				}
				devs = append(devs, Device{
					ID:         "alsa:" + id,
					Name:       desc,
					Kind:       KindMicrophone,
					Channels:   2,
					SampleRate: 48000,
					IsDefault:  !hasPulse && id == "default",
				})
			}
		}
	}
	if len(devs) == 0 {
		return nil, ErrNoDevice
	}
	return devs, nil
}

func (b linuxBackend) Open(req StreamRequest) (Stream, error) {
	// Validate any explicit DeviceID against enumerated devices so untrusted
	// callers cannot inject arbitrary ALSA plugin configuration expressions.
	if req.DeviceID != "" && req.DeviceID != linuxDefaultMicID && req.DeviceID != linuxDefaultMonitorID && req.DeviceID != "system" {
		devs, err := b.Devices()
		if err != nil {
			return nil, err
		}
		found := false
		for _, d := range devs {
			if d.ID == req.DeviceID {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("%w: %q", ErrDeviceNotFound, req.DeviceID)
		}
	}

	wantSystem := req.SystemAudio || req.DeviceID == "system" || req.DeviceID == linuxDefaultMonitorID
	if strings.HasPrefix(req.DeviceID, "alsa:") {
		return openALSACapture(strings.TrimPrefix(req.DeviceID, "alsa:"), req)
	}
	dev := req.DeviceID
	if wantSystem {
		dev = linuxDefaultMonitorID
	} else if dev == linuxDefaultMicID {
		dev = ""
	}
	s, perr := openPulseCapture(dev, wantSystem, req)
	if perr == nil {
		return s, nil
	}
	// Fail closed on authorization/source-kind mismatch or system audio: never
	// fall back to ALSA "default", which may itself route back through PulseAudio.
	if wantSystem || errors.Is(perr, errSourceKindMismatch) {
		return nil, perr
	}
	s, aerr := openALSACapture("default", req)
	if aerr == nil {
		return s, nil
	}
	return nil, errors.Join(perr, aerr)
}

type pulseCaptureStream struct {
	handle     uintptr
	format     Format
	wantSystem bool
	ml         uintptr
	ctx        uintptr
	stream     uintptr
	ring       *RingBuffer
	zeroBuf    []float32
	readyCh    chan struct{}
	closedCh   chan struct{}
	verified   atomic.Bool
	stopping   atomic.Bool
	closeOnce  sync.Once

	// Protected by PulseAudio's threaded mainloop lock during Open().
	sourceInfoDone      bool
	sourceInfoFound     bool
	sourceMonitorOfSink uint32

	errMu     sync.Mutex
	streamErr error
	errCh     chan struct{}
	errOnce   sync.Once
}

func (p *pulseCaptureStream) fail(err error) {
	p.errOnce.Do(func() {
		p.errMu.Lock()
		p.streamErr = err
		p.errMu.Unlock()
		close(p.errCh)
	})
}

func openPulseCapture(dev string, wantSystem bool, req StreamRequest) (Stream, error) {
	if err := loadPulse(); err != nil {
		return nil, err
	}
	// PulseAudio's threaded mainloop lock is a thread-owned native mutex: pin
	// this goroutine to one OS thread across lock/wait/unlock.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	f := req.Format
	ml := paMainloopNew()
	if ml == 0 {
		return nil, errors.New("audiocapture: pa_threaded_mainloop_new failed")
	}

	handle := paNextHandle.Add(1)
	p := &pulseCaptureStream{
		handle:     handle,
		format:     f,
		wantSystem: wantSystem,
		ml:         ml,
		ring:       NewRingBuffer(max(f.SampleRate*f.Channels, 4096)),
		zeroBuf:    make([]float32, max(512/f.Channels*f.Channels, f.FramesForDuration(req.FrameDuration)*f.Channels)),
		readyCh:    make(chan struct{}, 1),
		closedCh:   make(chan struct{}),
		errCh:      make(chan struct{}),
	}
	paRegistry.Store(handle, p)

	cleanup := func() {
		p.Close()
	}

	api := paMainloopGetAPI(ml)
	p.ctx = paContextNew(api, cstr(appName()))
	if p.ctx == 0 {
		cleanup()
		return nil, errors.New("audiocapture: pa_context_new failed")
	}
	paContextSetState(p.ctx, paCtxStateCB, handle)

	if paMainloopStart(ml) < 0 {
		cleanup()
		return nil, errors.New("audiocapture: pa_threaded_mainloop_start failed")
	}

	paMainloopLock(ml)
	if paContextConnect(p.ctx, nil, 0, 0) < 0 {
		code := paContextErrno(p.ctx)
		paMainloopUnlock(ml)
		cleanup()
		return nil, fmt.Errorf("audiocapture: PulseAudio connect: %s", paStrerror(code))
	}
	for {
		st := paContextGetState(p.ctx)
		if st == paContextReady {
			break
		}
		if st == paContextFailed || st == paContextTerminated {
			code := paContextErrno(p.ctx)
			paMainloopUnlock(ml)
			cleanup()
			return nil, fmt.Errorf("audiocapture: PulseAudio context failed: %s", paStrerror(code))
		}
		paMainloopWait(ml)
	}

	spec := paSampleSpec{
		format:   paSampleFloat32LE,
		rate:     uint32(f.SampleRate),
		channels: uint8(f.Channels),
	}
	p.stream = paStreamNew(p.ctx, cstr("capture"), &spec, nil)
	if p.stream == 0 {
		code := paContextErrno(p.ctx)
		paMainloopUnlock(ml)
		cleanup()
		return nil, fmt.Errorf("audiocapture: pa_stream_new: %s", paStrerror(code))
	}
	paStreamSetState(p.stream, paStreamStateCB, handle)
	paStreamSetReadCB(p.stream, paStreamReadCB, handle)
	paStreamSetMovedCB(p.stream, paStreamMovedCB, handle)

	fragFrames := max(64, f.FramesForDuration(req.FrameDuration))
	attr := paBufferAttr{
		maxLength: ^uint32(0),
		tLength:   ^uint32(0),
		preBuf:    ^uint32(0),
		minReq:    ^uint32(0),
		fragSize:  uint32(fragFrames * f.Channels * 4),
	}
	var devPtr *byte
	if dev != "" {
		devPtr = cstr(dev)
	}
	// PA_STREAM_DONT_MOVE pins the stream to its authorized source for its lifetime.
	if paStreamConnRecord(p.stream, devPtr, &attr, paStreamAdjustLatency|paStreamDontMove) < 0 {
		code := paContextErrno(p.ctx)
		paMainloopUnlock(ml)
		cleanup()
		return nil, fmt.Errorf("audiocapture: pa_stream_connect_record: %s", paStrerror(code))
	}
	for {
		st := paStreamGetState(p.stream)
		if st == paStreamReady {
			break
		}
		if st == paStreamFailed || st == paStreamTerminated {
			code := paContextErrno(p.ctx)
			paMainloopUnlock(ml)
			cleanup()
			return nil, fmt.Errorf("audiocapture: PulseAudio stream failed: %s", paStrerror(code))
		}
		paMainloopWait(ml)
	}
	// Authoritatively verify the resolved source's monitor_of_sink metadata
	// via pa_context_get_source_info_by_name (handles renamed/suffixed monitors)
	// and fail closed if the source moved or metadata cannot be queried.
	actualDev := goCString(paStreamGetDevName(p.stream))
	p.sourceInfoDone = false
	p.sourceInfoFound = false
	p.sourceMonitorOfSink = paInvalidIndex
	if actualDev != "" && !p.stopping.Load() {
		if op := paContextGetSrc(p.ctx, cstr(actualDev), paSourceInfoCB, handle); op != 0 {
			for !p.sourceInfoDone && paOpGetState(op) == paOperationRunning {
				if paContextGetState(p.ctx) != paContextReady || p.stopping.Load() {
					break
				}
				paMainloopWait(ml)
			}
			if paOpGetState(op) == paOperationRunning {
				paOpCancel(op)
			}
			paOpUnref(op)
		}
	}
	var kindErr error
	if p.stopping.Load() {
		kindErr = fmt.Errorf("%w: PulseAudio stream moved during authorization", errSourceKindMismatch)
	} else {
		kindErr = checkPulseSourceMonitor(actualDev, p.sourceMonitorOfSink, p.sourceInfoFound, wantSystem)
	}
	if kindErr == nil {
		p.verified.Store(true)
	} else {
		p.stopping.Store(true)
	}
	paMainloopUnlock(ml)
	if kindErr != nil {
		cleanup()
		return nil, kindErr
	}
	return p, nil
}

func (p *pulseCaptureStream) Format() Format { return p.format }

func (p *pulseCaptureStream) Read(dst []float32) (int, error) {
	ch := p.format.Channels
	dst = dst[:len(dst)/ch*ch]
	if len(dst) == 0 {
		return 0, nil
	}
	for {
		if n := p.ring.Read(dst); n > 0 {
			return n, nil
		}
		select {
		case <-p.closedCh:
			if n := p.ring.Read(dst); n > 0 {
				return n, nil
			}
			return 0, io.EOF
		case <-p.errCh:
			if n := p.ring.Read(dst); n > 0 {
				return n, nil
			}
			p.errMu.Lock()
			err := p.streamErr
			p.errMu.Unlock()
			return 0, err
		case <-p.readyCh:
		}
	}
}

func (p *pulseCaptureStream) Close() error {
	p.closeOnce.Do(func() {
		p.stopping.Store(true)
		if p.ml != 0 {
			// Pin to one OS thread across native mutex lock/unlock, and stop
			// the mainloop FIRST so all in-flight callbacks finish writing
			// tail samples before closedCh publishes EOF.
			runtime.LockOSThread()
			paMainloopLock(p.ml)
			if p.stream != 0 {
				paStreamSetReadCB(p.stream, 0, 0)
				paStreamSetState(p.stream, 0, 0)
				paStreamSetMovedCB(p.stream, 0, 0)
				paStreamDisconn(p.stream)
				paStreamUnref(p.stream)
				p.stream = 0
			}
			if p.ctx != 0 {
				paContextSetState(p.ctx, 0, 0)
				paContextDisconn(p.ctx)
				paContextUnref(p.ctx)
				p.ctx = 0
			}
			paMainloopUnlock(p.ml)
			paMainloopStop(p.ml)
			paMainloopFree(p.ml)
			p.ml = 0
			runtime.UnlockOSThread()
		}
		paRegistry.Delete(p.handle)
		close(p.closedCh)
	})
	return nil
}

// alsaCaptureStream runs all snd_pcm_* operations and snd_pcm_close on a single
// dedicated worker goroutine so Close() never races with Read().
type alsaCaptureStream struct {
	format     Format
	ring       *RingBuffer
	readyCh    chan struct{}
	stopCh     chan struct{}
	workerDone chan struct{}
	stopping   atomic.Bool
	closeOnce  sync.Once

	errMu     sync.Mutex
	streamErr error
}

func openALSACapture(dev string, req StreamRequest) (Stream, error) {
	if err := loadALSA(); err != nil {
		return nil, err
	}
	f := req.Format
	var pcm uintptr
	// Open in SND_PCM_NONBLOCK mode so snd_pcm_readi never blocks Close().
	if e := sndPcmOpen(&pcm, cstr(dev), sndPcmStreamCapture, sndPcmNonblock); e < 0 {
		return nil, fmt.Errorf("audiocapture: ALSA: %s", sndStrerror(e))
	}
	latencyUs := uint32(max(req.FrameDuration.Microseconds()*2, 40000))
	if e := sndPcmSetParams(pcm, sndPcmFormatFloatLE, sndPcmAccessRWInterleaved, uint32(f.Channels), uint32(f.SampleRate), 1, latencyUs); e < 0 {
		sndPcmClose(pcm)
		return nil, fmt.Errorf("audiocapture: ALSA: %s", sndStrerror(e))
	}
	// Explicitly start prepared hardware capture devices before polling snd_pcm_wait.
	if e := sndPcmStart(pcm); e < 0 && e != alsaErrAgain {
		sndPcmClose(pcm)
		return nil, fmt.Errorf("audiocapture: ALSA start: %s", sndStrerror(e))
	}

	a := &alsaCaptureStream{
		format:     f,
		ring:       NewRingBuffer(max(f.SampleRate*f.Channels, 4096)),
		readyCh:    make(chan struct{}, 1),
		stopCh:     make(chan struct{}),
		workerDone: make(chan struct{}),
	}
	go a.worker(pcm, max(64, f.FramesForDuration(req.FrameDuration)))
	return a, nil
}

func (a *alsaCaptureStream) recover(pcm uintptr, code int32) error {
	switch code {
	case alsaErrPipe:
		if e := sndPcmPrepare(pcm); e < 0 {
			return fmt.Errorf("audiocapture: ALSA prepare: %s", sndStrerror(e))
		}
		if e := sndPcmStart(pcm); e < 0 && e != alsaErrAgain {
			return fmt.Errorf("audiocapture: ALSA start: %s", sndStrerror(e))
		}
		return nil
	case alsaErrStrPipe:
		// Bounded, stop-aware resume with explicit backoff because snd_pcm_wait
		// can return -ESTRPIPE immediately without sleeping while suspended.
		var timer *time.Timer
		defer func() {
			if timer != nil {
				timer.Stop()
			}
		}()
		for !a.stopping.Load() {
			e := sndPcmResume(pcm)
			if e == 0 {
				return nil
			}
			if e == alsaErrNoSys {
				if pe := sndPcmPrepare(pcm); pe < 0 {
					return fmt.Errorf("audiocapture: ALSA prepare: %s", sndStrerror(pe))
				}
				if se := sndPcmStart(pcm); se < 0 && se != alsaErrAgain {
					return fmt.Errorf("audiocapture: ALSA start: %s", sndStrerror(se))
				}
				return nil
			}
			if e != alsaErrAgain {
				return fmt.Errorf("audiocapture: ALSA resume: %s", sndStrerror(e))
			}
			if timer == nil {
				timer = time.NewTimer(25 * time.Millisecond)
			} else {
				timer.Reset(25 * time.Millisecond)
			}
			select {
			case <-a.stopCh:
				return nil
			case <-timer.C:
			}
		}
		return nil
	default:
		return fmt.Errorf("audiocapture: ALSA: %s", sndStrerror(code))
	}
}

func (a *alsaCaptureStream) worker(pcm uintptr, chunkFrames int) {
	defer func() {
		sndPcmDrop(pcm)
		sndPcmClose(pcm)
		close(a.workerDone)
	}()

	ch := a.format.Channels
	buf := make([]float32, chunkFrames*ch)
	for !a.stopping.Load() {
		// Poll with 50 ms timeout so Close() finishes promptly even on silent devices.
		w := sndPcmWait(pcm, 50)
		if a.stopping.Load() {
			return
		}
		if w == 0 {
			continue
		}
		if w < 0 {
			if err := a.recover(pcm, w); err != nil {
				a.errMu.Lock()
				a.streamErr = err
				a.errMu.Unlock()
				return
			}
			continue
		}
		n := sndPcmReadi(pcm, &buf[0], uint64(chunkFrames))
		if n == alsaErrAgain {
			continue
		}
		if n < 0 {
			if a.stopping.Load() {
				return
			}
			if err := a.recover(pcm, int32(n)); err != nil {
				a.errMu.Lock()
				a.streamErr = err
				a.errMu.Unlock()
				return
			}
			continue
		}
		if n > 0 {
			a.ring.WriteAligned(buf[:int(n)*ch], ch)
			select {
			case a.readyCh <- struct{}{}:
			default:
			}
		}
	}
}

func (a *alsaCaptureStream) Format() Format { return a.format }

func (a *alsaCaptureStream) Read(dst []float32) (int, error) {
	ch := a.format.Channels
	dst = dst[:len(dst)/ch*ch]
	if len(dst) == 0 {
		return 0, nil
	}
	for {
		if n := a.ring.Read(dst); n > 0 {
			return n, nil
		}
		select {
		case <-a.workerDone:
			if n := a.ring.Read(dst); n > 0 {
				return n, nil
			}
			a.errMu.Lock()
			err := a.streamErr
			a.errMu.Unlock()
			if err != nil {
				return 0, err
			}
			return 0, io.EOF
		case <-a.readyCh:
		}
	}
}

func (a *alsaCaptureStream) Close() error {
	a.closeOnce.Do(func() {
		a.stopping.Store(true)
		close(a.stopCh)
		<-a.workerDone
	})
	return nil
}
