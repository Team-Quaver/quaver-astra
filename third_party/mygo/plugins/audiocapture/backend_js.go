//go:build js && wasm

package audiocapture

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"syscall/js"
	"unsafe"
)

// Browsers capture audio via MediaDevices (getUserMedia / getDisplayMedia) and
// an AudioWorkletProcessor that streams interleaved Float32Array chunks to Go
// without blocking the main browser thread. Track "ended" events and AudioContext
// resume failures are propagated so Read() never hangs when capture stops.

type jsBackend struct{}

func defaultBackend() Backend { return jsBackend{} }

const captureWorklet = `
class MyGoCapture extends AudioWorkletProcessor {
	constructor(options) {
		super();
		const opts = (options && options.processorOptions) || {};
		this.channels = opts.channels || 1;
		this.chunkFrames = opts.chunkFrames || 512;
		this.buf = new Float32Array(this.chunkFrames * this.channels);
		this.pos = 0;
	}
	process(inputs) {
		const input = inputs[0];
		if (!input || input.length === 0) return true;
		const frames = input[0].length;
		const ch0 = input[0];
		const ch1 = input.length > 1 ? input[1] : ch0;
		for (let i = 0; i < frames; i++) {
			if (this.channels === 1) {
				this.buf[this.pos++] = input.length > 1 ? 0.5 * (ch0[i] + ch1[i]) : ch0[i];
			} else {
				this.buf[this.pos++] = ch0[i];
				this.buf[this.pos++] = ch1[i];
			}
			if (this.pos >= this.buf.length) {
				const out = this.buf;
				this.port.postMessage(out, [out.buffer]);
				this.buf = new Float32Array(this.chunkFrames * this.channels);
				this.pos = 0;
			}
		}
		return true;
	}
}
registerProcessor("mygo-capture", MyGoCapture);
`

func awaitPromise(p js.Value) (js.Value, error) {
	type res struct {
		v   js.Value
		err error
	}
	ch := make(chan res, 1)
	var ok, fail js.Func
	ok = js.FuncOf(func(_ js.Value, args []js.Value) any {
		var v js.Value
		if len(args) > 0 {
			v = args[0]
		}
		ch <- res{v: v}
		return nil
	})
	fail = js.FuncOf(func(_ js.Value, args []js.Value) any {
		msg := "unknown error"
		name := ""
		if len(args) > 0 && !args[0].IsUndefined() && !args[0].IsNull() {
			msg = js.Global().Get("String").Invoke(args[0]).String()
			if n := args[0].Get("name"); n.Type() == js.TypeString {
				name = n.String()
			}
		}
		var err error
		if name == "NotAllowedError" || name == "PermissionDeniedError" {
			err = fmt.Errorf("%w: %s", ErrPermissionDenied, msg)
		} else if name == "NotFoundError" || name == "DevicesNotFoundError" {
			err = fmt.Errorf("%w: %s", ErrNoDevice, msg)
		} else {
			err = fmt.Errorf("audiocapture: %s", msg)
		}
		ch <- res{err: err}
		return nil
	})
	p.Call("then", ok, fail)
	r := <-ch
	ok.Release()
	fail.Release()
	return r.v, r.err
}

func (jsBackend) Devices() ([]Device, error) {
	md := js.Global().Get("navigator").Get("mediaDevices")
	if !md.Truthy() {
		return nil, errors.New("audiocapture: browser has no navigator.mediaDevices")
	}
	list, err := awaitPromise(md.Call("enumerateDevices"))
	if err != nil {
		return nil, err
	}
	n := list.Length()
	devs := make([]Device, 0, n)
	for i := range n {
		item := list.Index(i)
		if item.Get("kind").String() != "audioinput" {
			continue
		}
		id := item.Get("deviceId").String()
		name := item.Get("label").String()
		if name == "" {
			if id == "default" {
				name = "Default Microphone"
			} else {
				name = fmt.Sprintf("Microphone %d", len(devs)+1)
			}
		}
		devs = append(devs, Device{
			ID:        id,
			Name:      name,
			Kind:      KindMicrophone,
			IsDefault: id == "default" || len(devs) == 0,
		})
	}
	return devs, nil
}

type jsCaptureStream struct {
	format   Format
	ctx      js.Value
	stream   js.Value
	node     js.Value
	srcNode  js.Value
	tracks   []js.Value
	onMsg    js.Func
	onEnded  js.Func
	ring     *RingBuffer
	readyCh  chan struct{}
	closedCh chan struct{}
	once     sync.Once

	errMu     sync.Mutex
	streamErr error
	errCh     chan struct{}
	errOnce   sync.Once
	stopping  atomic.Bool
}

func (s *jsCaptureStream) fail(err error) {
	s.errOnce.Do(func() {
		s.errMu.Lock()
		s.streamErr = err
		s.errMu.Unlock()
		close(s.errCh)
	})
}

func (jsBackend) Open(req StreamRequest) (outStream Stream, retErr error) {
	md := js.Global().Get("navigator").Get("mediaDevices")
	if !md.Truthy() {
		return nil, errors.New("audiocapture: browser has no navigator.mediaDevices")
	}
	acClass := js.Global().Get("AudioContext")
	if !acClass.Truthy() {
		return nil, errors.New("audiocapture: browser has no AudioContext")
	}

	var mediaPromise js.Value
	if req.SystemAudio || req.DeviceID == "system" {
		mediaPromise = md.Call("getDisplayMedia", map[string]any{"audio": true, "video": true})
	} else {
		audioConstraints := map[string]any{
			"channelCount":     req.Format.Channels,
			"sampleRate":       req.Format.SampleRate,
			"echoCancellation": false,
			"noiseSuppression": false,
			"autoGainControl":  false,
		}
		if req.DeviceID != "" && req.DeviceID != "default" {
			audioConstraints["deviceId"] = map[string]any{"exact": req.DeviceID}
		}
		mediaPromise = md.Call("getUserMedia", map[string]any{"audio": audioConstraints})
	}

	mediaStream, err := awaitPromise(mediaPromise)
	if err != nil {
		return nil, err
	}

	var ctx js.Value
	ok := false
	defer func() {
		if !ok {
			if mediaStream.Truthy() {
				tracks := mediaStream.Call("getTracks")
				for i := range tracks.Length() {
					tracks.Index(i).Call("stop")
				}
			}
			if ctx.Truthy() {
				ctx.Call("close")
			}
		}
	}()

	// For getDisplayMedia, stop any unwanted video tracks immediately.
	if req.SystemAudio || req.DeviceID == "system" {
		vTracks := mediaStream.Call("getVideoTracks")
		for i := range vTracks.Length() {
			vTracks.Index(i).Call("stop")
		}
		if mediaStream.Call("getAudioTracks").Length() == 0 {
			return nil, fmt.Errorf("%w: no audio track shared", ErrNoDevice)
		}
	}

	ctx = acClass.New(map[string]any{"sampleRate": req.Format.SampleRate, "latencyHint": "interactive"})
	if !ctx.Get("audioWorklet").Truthy() {
		return nil, errors.New("audiocapture: browser has no AudioWorklet")
	}

	blob := js.Global().Get("Blob").New([]any{captureWorklet}, map[string]any{"type": "text/javascript"})
	url := js.Global().Get("URL").Call("createObjectURL", blob)
	_, err = awaitPromise(ctx.Get("audioWorklet").Call("addModule", url))
	js.Global().Get("URL").Call("revokeObjectURL", url)
	if err != nil {
		return nil, err
	}

	actualRate := ctx.Get("sampleRate").Int()
	if actualRate <= 0 {
		actualRate = req.Format.SampleRate
	}
	actualFmt := Format{SampleRate: actualRate, Channels: req.Format.Channels}
	chunkFrames := max(128, actualFmt.FramesForDuration(req.FrameDuration))

	node := js.Global().Get("AudioWorkletNode").New(ctx, "mygo-capture", map[string]any{
		"numberOfInputs":   1,
		"numberOfOutputs":  0,
		"channelCount":     actualFmt.Channels,
		"processorOptions": map[string]any{"channels": actualFmt.Channels, "chunkFrames": chunkFrames},
	})
	srcNode := ctx.Call("createMediaStreamSource", mediaStream)
	srcNode.Call("connect", node)

	if strings.EqualFold(ctx.Get("state").String(), "suspended") {
		if _, err := awaitPromise(ctx.Call("resume")); err != nil {
			srcNode.Call("disconnect")
			node.Call("disconnect")
			return nil, err
		}
	}

	s := &jsCaptureStream{
		format:   actualFmt,
		ctx:      ctx,
		stream:   mediaStream,
		node:     node,
		srcNode:  srcNode,
		ring:     NewRingBuffer(max(actualFmt.SampleRate*actualFmt.Channels, chunkFrames*actualFmt.Channels*8)),
		readyCh:  make(chan struct{}, 1),
		closedCh: make(chan struct{}),
		errCh:    make(chan struct{}),
	}

	// Reusable scratch buffer for JS->Go copy inside onMsg.
	var copyScratch []float32
	s.onMsg = js.FuncOf(func(_ js.Value, args []js.Value) any {
		if s.stopping.Load() || len(args) == 0 {
			return nil
		}
		arr := args[0].Get("data")
		n := arr.Length()
		if n <= 0 {
			return nil
		}
		if cap(copyScratch) < n {
			copyScratch = make([]float32, n)
		}
		buf := copyScratch[:n]
		dstBytes := unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), n*4)
		srcBytes := js.Global().Get("Uint8Array").New(arr.Get("buffer"), arr.Get("byteOffset"), arr.Get("byteLength"))
		js.CopyBytesToGo(dstBytes, srcBytes)
		s.ring.WriteAligned(buf, s.format.Channels)
		select {
		case s.readyCh <- struct{}{}:
		default:
		}
		return nil
	})
	node.Get("port").Set("onmessage", s.onMsg)

	// Listen for MediaStreamTrack "ended" (permission revoked / screen-share stopped).
	s.onEnded = js.FuncOf(func(_ js.Value, _ []js.Value) any {
		if !s.stopping.Load() {
			s.fail(fmt.Errorf("%w: media track ended", ErrNoDevice))
		}
		return nil
	})
	audioTracks := mediaStream.Call("getAudioTracks")
	if audioTracks.Length() == 0 {
		s.Close()
		return nil, fmt.Errorf("%w: no live audio track", ErrNoDevice)
	}
	for i := range audioTracks.Length() {
		tr := audioTracks.Index(i)
		tr.Call("addEventListener", "ended", s.onEnded)
		s.tracks = append(s.tracks, tr)
		if tr.Get("readyState").String() != "live" {
			s.Close()
			return nil, fmt.Errorf("%w: media track ended during setup", ErrNoDevice)
		}
	}

	ok = true
	return s, nil
}

func (s *jsCaptureStream) Format() Format { return s.format }

func (s *jsCaptureStream) Read(dst []float32) (int, error) {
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

func (s *jsCaptureStream) Close() error {
	s.once.Do(func() {
		s.stopping.Store(true)
		close(s.closedCh)
		for _, tr := range s.tracks {
			tr.Call("removeEventListener", "ended", s.onEnded)
		}
		s.node.Get("port").Set("onmessage", js.Null())
		s.srcNode.Call("disconnect")
		s.node.Call("disconnect")
		tracks := s.stream.Call("getTracks")
		for i := range tracks.Length() {
			tracks.Index(i).Call("stop")
		}
		s.ctx.Call("close")
		s.onMsg.Release()
		s.onEnded.Release()
	})
	return nil
}
