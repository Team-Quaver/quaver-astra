package audiocapture

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPluginServiceOpaqueDevicesAndAllowKindResolution(t *testing.T) {
	dir := t.TempDir()
	var sawOpenReq StreamRequest
	fb := NewFakeBackend([]Device{
		{ID: "real-mic-uid", Name: "Mic", Kind: KindMicrophone, Channels: 1, SampleRate: 16000, IsDefault: true},
		{ID: "real-sys-uid", Name: "System", Kind: KindSystem, Channels: 2, SampleRate: 48000, IsDefault: true},
	}, func(req StreamRequest) (Stream, error) {
		sawOpenReq = req
		return &sliceStream{format: PresetSpeech, data: make([]float32, 320)}, nil
	})

	var sawAllowSystemAudio bool
	svc := newPluginService(PluginOptions{
		Directory:          dir,
		MaxSessionsPerPage: 2,
		Backend:            fb,
		Allow: func(_ context.Context, req CaptureRequest) bool {
			sawAllowSystemAudio = req.SystemAudio
			// Deny system audio even if caller claims SystemAudio: false.
			return !req.SystemAudio
		},
	})

	devs, err := svc.Devices()
	if err != nil || len(devs) != 2 {
		t.Fatalf("Devices() = %+v, %v", devs, err)
	}
	if !strings.HasPrefix(devs[0].ID, "dev-") || devs[0].ID == "real-mic-uid" {
		t.Fatalf("expected opaque device token, got %q", devs[0].ID)
	}

	page := new(int)

	// 1. Arbitrary ALSA expression / unknown device ID must be rejected BEFORE native Open.
	out := svc.startStream(context.Background(), page, CaptureRequest{
		DeviceID: "alsa:file:'|id'",
	}, func(StreamPart) error { return nil })
	if out.Code != "device-not-found" {
		t.Fatalf("injected DeviceID code = %q, want device-not-found", out.Code)
	}

	// 2. Selecting system device token with SystemAudio=false must resolve to SystemAudio=true
	// BEFORE Allow runs, so Allow denies it.
	out = svc.startStream(context.Background(), page, CaptureRequest{
		DeviceID:    devs[1].ID,
		SystemAudio: false,
	}, func(StreamPart) error { return nil })
	if out.Code != "denied" || !sawAllowSystemAudio {
		t.Fatalf("system token bypass check failed: code=%q sawAllowSystemAudio=%v", out.Code, sawAllowSystemAudio)
	}

	// 3. Selecting valid microphone token maps back to real native ID.
	out = svc.startStream(context.Background(), page, CaptureRequest{
		DeviceID:   devs[0].ID,
		SampleRate: 16000,
		Channels:   1,
	}, func(StreamPart) error { return nil })
	if out.Code != "" || sawOpenReq.DeviceID != "real-mic-uid" {
		t.Fatalf("valid mic token failed: code=%q sawOpenReq=%+v", out.Code, sawOpenReq)
	}
}

func TestPluginServiceBoundsAndNonDestructiveFileSave(t *testing.T) {
	dir := t.TempDir()
	existingPath := filepath.Join(dir, "keep.wav")
	sentinel := []byte("DO-NOT-TRUNCATE")
	if err := os.WriteFile(existingPath, sentinel, 0o600); err != nil {
		t.Fatal(err)
	}

	failFB := NewFakeBackend(nil, func(StreamRequest) (Stream, error) {
		return nil, ErrNoDevice
	})
	svc := newPluginService(PluginOptions{Directory: dir, Backend: failFB})
	page := new(int)

	// Unbounded frameMs, preRollMs, and minSpeechMs must be rejected.
	if out := svc.startStream(context.Background(), page, CaptureRequest{FrameMs: 99999999}, func(StreamPart) error { return nil }); out.Code != "invalid-option" {
		t.Fatalf("huge frameMs code = %q, want invalid-option", out.Code)
	}
	if out := svc.startStream(context.Background(), page, CaptureRequest{VAD: &VADRequest{PreRollMs: 99999999}}, func(StreamPart) error { return nil }); out.Code != "invalid-option" {
		t.Fatalf("huge preRollMs code = %q, want invalid-option", out.Code)
	}
	if out := svc.startStream(context.Background(), page, CaptureRequest{VAD: &VADRequest{MinSpeechMs: 3600000}}, func(StreamPart) error { return nil }); out.Code != "invalid-option" {
		t.Fatalf("1-hour minSpeechMs code = %q, want invalid-option", out.Code)
	}
	if out := svc.startStream(context.Background(), page, CaptureRequest{FileName: "../escape.wav"}, func(StreamPart) error { return nil }); out.Code != "invalid-file" {
		t.Fatalf("traversal filename code = %q, want invalid-file", out.Code)
	}

	// Failed capture start must NOT truncate or remove existing keep.wav.
	out := svc.startStream(context.Background(), page, CaptureRequest{FileName: "keep.wav"}, func(StreamPart) error { return nil })
	if out.Code != "no-device" {
		t.Fatalf("expected no-device, got %q", out.Code)
	}
	got, err := os.ReadFile(existingPath)
	if err != nil || !bytes.Equal(got, sentinel) {
		t.Fatalf("existing file damaged on failed plugin start: %q, %v", got, err)
	}
}

func TestPluginServiceReadyFirstAndTailPreservedOnIPCClose(t *testing.T) {
	dir := t.TempDir()
	// 200 ms tone at 16 kHz mono (3,200 frames).
	fb := NewToneBackend(440, 0.5, PresetSpeech, 3200, false)
	svc := newPluginService(PluginOptions{
		Directory:          dir,
		MaxSessionsPerPage: 4,
		Backend:            fb,
	})

	var parts []StreamPart
	page := new(int)
	out := svc.startStream(context.Background(), page, CaptureRequest{
		SampleRate: 16000,
		Channels:   1,
		FrameMs:    20,
		StreamPCM:  true,
		FileName:   "test.wav",
		VAD: &VADRequest{
			ThresholdDB: -40,
			MinSpeechMs: 20,
		},
	}, func(p StreamPart) error {
		parts = append(parts, p)
		return nil
	})
	if out.Code != "" {
		t.Fatalf("unexpected error code %q: %s", out.Code, out.Message)
	}
	if len(parts) < 2 || parts[0].Type != "ready" {
		t.Fatalf("first part must always be ready, got %+v", parts)
	}
	pcmBytes := 0
	for _, p := range parts[1:] {
		if p.Type == "audio" {
			raw, err := base64.StdEncoding.DecodeString(p.PCM16)
			if err != nil {
				t.Fatalf("invalid base64 pcm16: %v", err)
			}
			pcmBytes += len(raw)
		}
	}
	if pcmBytes != 3200*2 || out.Frames != 3200 {
		t.Fatalf("streamed pcm16 bytes = %d (frames=%d), want %d", pcmBytes, out.Frames, 3200*2)
	}
	stat, err := os.Stat(filepath.Join(dir, "test.wav"))
	if err != nil || stat.Size() != out.Bytes {
		t.Fatalf("wav file stat = %v, %v (want size %d)", stat, err, out.Bytes)
	}

	// Verify IPC send failure stops recording but still writes a valid finalized WAV.
	sent := 0
	out2 := svc.startStream(context.Background(), page, CaptureRequest{
		SampleRate: 16000,
		Channels:   1,
		FrameMs:    20,
		StreamPCM:  true,
		FileName:   "partial.wav",
	}, func(p StreamPart) error {
		sent++
		if sent >= 2 {
			return errors.New("channel closed")
		}
		return nil
	})
	if out2.Code != "" || out2.Bytes <= wavPCMHeaderLen {
		t.Fatalf("expected valid finalized WAV on IPC close, got %+v", out2)
	}
	if len(svc.sessions) != 0 || len(svc.activeFiles) != 0 {
		t.Fatalf("leaked session/file state: sessions=%d files=%d", len(svc.sessions), len(svc.activeFiles))
	}
}

func TestPluginServiceUnicodeCaseFoldReservation(t *testing.T) {
	// Equivalent filenames on APFS/NTFS (Greek σ vs final ς, NFC vs NFD, ß vs SS,
	// ASCII case) must map to the exact same reservation key.
	pairs := [][2]string{
		{"\u03c3.wav", "\u03c2.wav"},        // σ.wav vs ς.wav
		{"\u03a3.wav", "\u03c2.wav"},        // Σ.wav vs ς.wav
		{"cafe\u0301.wav", "caf\u00e9.wav"}, // NFD vs NFC
		{"Memo.wav", "memo.wav"},
		{"stra\u00dfe.wav", "STRASSE.wav"},
	}
	for _, p := range pairs {
		if k1, k2 := normalizeFileKey(p[0]), normalizeFileKey(p[1]); k1 != k2 {
			t.Fatalf("normalizeFileKey(%q)=%q != normalizeFileKey(%q)=%q", p[0], k1, p[1], k2)
		}
	}

	// Verify two concurrent sessions using σ.wav and ς.wav cannot both reserve.
	dir := t.TempDir()
	entered := make(chan struct{})
	bs := &blockingStream{format: PresetSpeech, closed: make(chan struct{})}
	fb := NewFakeBackend(nil, func(StreamRequest) (Stream, error) {
		close(entered)
		return bs, nil
	})
	svc := newPluginService(PluginOptions{
		Directory:          dir,
		MaxSessionsPerPage: 4,
		Backend:            fb,
	})
	page := new(int)
	done1 := make(chan CaptureOutcome, 1)
	go func() {
		done1 <- svc.startStream(context.Background(), page, CaptureRequest{
			SampleRate: 16000,
			Channels:   1,
			FileName:   "\u03c3.wav",
		}, func(StreamPart) error { return nil })
	}()
	<-entered

	out2 := svc.startStream(context.Background(), page, CaptureRequest{
		SampleRate: 16000,
		Channels:   1,
		FileName:   "\u03c2.wav",
	}, func(StreamPart) error { return nil })
	if out2.Code != "io" {
		t.Fatalf("equivalent Unicode filename collision code = %q, want io", out2.Code)
	}
	svc.shutdown()
	<-done1

	// An already-canceled context must never invoke Backend.Open.
	openCalled := false
	fbNoCall := NewFakeBackend(nil, func(StreamRequest) (Stream, error) {
		openCalled = true
		return &sliceStream{format: PresetSpeech}, nil
	})
	svc2 := newPluginService(PluginOptions{Directory: dir, Backend: fbNoCall})
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	outCanceled := svc2.startStream(canceledCtx, page, CaptureRequest{SampleRate: 16000, Channels: 1}, func(StreamPart) error { return nil })
	if outCanceled.Code == "" || openCalled {
		t.Fatalf("canceled context invoked backend or succeeded: code=%q openCalled=%v", outCanceled.Code, openCalled)
	}
}
