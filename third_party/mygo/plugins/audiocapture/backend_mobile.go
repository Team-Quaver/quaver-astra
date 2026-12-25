//go:build ios || android

package audiocapture

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
)

// Phones capture audio through the plugin's native code (AVAudioEngine on iOS,
// AudioRecord on Android), reached via mygo.Native("audiocapture").
//
// Each session allocates a Go-side session ID before registering listeners so
// samples and terminal "ended" events are strictly isolated per session.

const mobilePluginID = "audiocapture"

type mobileCallEntry struct {
	method string
	cancel context.CancelFunc
}

var (
	mobileCallsMu       sync.Mutex
	mobileStartsAborted bool
	mobileAborted       bool
	mobileCalls         = make(map[uint64]mobileCallEntry)
	mobileCallSeq       uint64
)

func callMobileNative(parent context.Context, method string, args, reply any) error {
	mobileCallsMu.Lock()
	if mobileAborted || (method == "start" && mobileStartsAborted) {
		mobileCallsMu.Unlock()
		return context.Canceled
	}
	ctx, cancel := context.WithCancel(parent)
	mobileCallSeq++
	seq := mobileCallSeq
	mobileCalls[seq] = mobileCallEntry{method: method, cancel: cancel}
	mobileCallsMu.Unlock()
	defer func() {
		mobileCallsMu.Lock()
		delete(mobileCalls, seq)
		mobileCallsMu.Unlock()
		cancel()
	}()
	return mygo.Native(mobilePluginID).Call(ctx, method, args, reply)
}

// abortPendingMobileStarts cancels in-flight "start" calls (such as a pending
// OS permission prompt) and rejects new "start" calls once app quit begins,
// while leaving "stop" calls free to flush active recordings while the main
// loop is still running.
func abortPendingMobileStarts() {
	mobileCallsMu.Lock()
	mobileStartsAborted = true
	var cancels []context.CancelFunc
	for _, entry := range mobileCalls {
		if entry.method == "start" {
			cancels = append(cancels, entry.cancel)
		}
	}
	mobileCallsMu.Unlock()
	for _, c := range cancels {
		c()
	}
}

func abortPendingNativeCalls() {
	mobileCallsMu.Lock()
	mobileAborted = true
	cancels := make([]context.CancelFunc, 0, len(mobileCalls))
	for _, entry := range mobileCalls {
		cancels = append(cancels, entry.cancel)
	}
	mobileCallsMu.Unlock()
	for _, c := range cancels {
		c()
	}
}

type mobileBackend struct{}

func defaultBackend() Backend { return mobileBackend{} }

func mapNativeError(err error) error {
	if n, ok := errors.AsType[*mygo.NativeError](err); ok {
		switch n.Code {
		case "PermissionDenied":
			return ErrPermissionDenied
		case "NoDevice":
			return ErrNoDevice
		case "Busy":
			return ErrAlreadyStarted
		case "Unsupported":
			return errors.ErrUnsupported
		}
	}
	return err
}

func newMobileSessionID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (mobileBackend) Devices() ([]Device, error) {
	var r struct {
		Devices []Device `json:"devices"`
	}
	if err := callMobileNative(context.Background(), "devices", nil, &r); err != nil {
		return nil, mapNativeError(err)
	}
	return r.Devices, nil
}

type mobileCaptureStream struct {
	id        string
	format    Format
	channels  atomic.Int32
	offSample func()
	offEnded  func()
	ring      *RingBuffer
	readyCh   chan struct{}
	closedCh  chan struct{}
	stopping  atomic.Bool
	once      sync.Once

	errMu     sync.Mutex
	streamErr error
	errCh     chan struct{}
	errOnce   sync.Once
}

func (s *mobileCaptureStream) fail(err error) {
	s.errOnce.Do(func() {
		s.errMu.Lock()
		s.streamErr = err
		s.errMu.Unlock()
		close(s.errCh)
	})
}

func (mobileBackend) Open(req StreamRequest) (Stream, error) {
	if req.SystemAudio {
		return nil, errors.ErrUnsupported
	}
	p := mygo.Native(mobilePluginID)
	id := newMobileSessionID()
	s := &mobileCaptureStream{
		id:       id,
		format:   req.Format,
		ring:     NewRingBuffer(max(req.Format.SampleRate*req.Format.Channels, 4096)),
		readyCh:  make(chan struct{}, 1),
		closedCh: make(chan struct{}),
		errCh:    make(chan struct{}),
	}
	s.channels.Store(int32(req.Format.Channels))

	var decodeScratch []float32
	s.offSample = p.On("samples", func(data []byte) {
		if s.stopping.Load() {
			return
		}
		var ev struct {
			ID    string `json:"id"`
			PCM16 string `json:"pcm16"`
		}
		if json.Unmarshal(data, &ev) != nil || ev.ID != id || ev.PCM16 == "" {
			return
		}
		raw, err := base64.StdEncoding.DecodeString(ev.PCM16)
		if err != nil || len(raw) < 2 {
			return
		}
		n := len(raw) / 2
		if cap(decodeScratch) < n {
			decodeScratch = make([]float32, n)
		}
		floats := decodeScratch[:n]
		PCM16ToFloat32(floats, raw)
		ch := max(int(s.channels.Load()), 1)
		s.ring.WriteAligned(floats, ch)
		select {
		case s.readyCh <- struct{}{}:
		default:
		}
	})

	s.offEnded = p.On("ended", func(data []byte) {
		var ev struct {
			ID      string `json:"id"`
			Error   string `json:"error"`
			Preempt bool   `json:"preempted"`
		}
		if json.Unmarshal(data, &ev) != nil || ev.ID != id {
			return
		}
		if ev.Error != "" {
			s.fail(fmt.Errorf("audiocapture: %s", ev.Error))
		} else {
			s.fail(io.EOF)
		}
	})

	var res struct {
		SampleRate int `json:"sampleRate"`
		Channels   int `json:"channels"`
	}
	args := map[string]any{
		"id":         id,
		"deviceId":   req.DeviceID,
		"builtInMic": req.BuiltInMic,
		"sampleRate": req.Format.SampleRate,
		"channels":   req.Format.Channels,
		"frameMs":    int(req.FrameDuration.Milliseconds()),
	}
	if err := callMobileNative(context.Background(), "start", args, &res); err != nil {
		s.offSample()
		s.offEnded()
		if errors.Is(err, context.Canceled) {
			// Best-effort cleanup in case native startup completed just as we
			// aborted during shutdown.
			go func() {
				stopCtx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				_ = callMobileNative(stopCtx, "stop", map[string]any{"id": id}, nil)
			}()
		}
		return nil, mapNativeError(err)
	}
	if res.SampleRate > 0 {
		s.format.SampleRate = res.SampleRate
	}
	if res.Channels == 1 || res.Channels == 2 {
		s.format.Channels = res.Channels
		s.channels.Store(int32(res.Channels))
	}
	return s, nil
}

func (s *mobileCaptureStream) Format() Format { return s.format }

func (s *mobileCaptureStream) Read(dst []float32) (int, error) {
	ch := s.format.Channels
	dst = dst[:len(dst)/ch*ch]
	if len(dst) == 0 {
		return 0, nil
	}
	for {
		if n := s.ring.Read(dst); n > 0 {
			return n, nil
		}
		select {
		case <-s.closedCh:
			if n := s.ring.Read(dst); n > 0 {
				return n, nil
			}
			return 0, io.EOF
		case <-s.errCh:
			if n := s.ring.Read(dst); n > 0 {
				return n, nil
			}
			s.errMu.Lock()
			err := s.streamErr
			s.errMu.Unlock()
			return 0, err
		case <-s.readyCh:
		}
	}
}

func (s *mobileCaptureStream) Close() error {
	s.once.Do(func() {
		// Acknowledge native shutdown FIRST while offSample is still active so
		// final tail samples flushed before native stop/worker join reach RingBuffer.
		// Bound the call so a stopped event loop can never deadlock teardown.
		stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = callMobileNative(stopCtx, "stop", map[string]any{"id": s.id}, nil)
		cancel()
		s.stopping.Store(true)
		if s.offSample != nil {
			s.offSample()
		}
		if s.offEnded != nil {
			s.offEnded()
		}
		close(s.closedCh)
	})
	return nil
}
