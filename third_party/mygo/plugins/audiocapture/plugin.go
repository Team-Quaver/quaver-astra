package audiocapture

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

const (
	maxPluginFrameMs     = 200
	minPluginFrameMs     = 5
	maxPluginPreRollMs   = 5_000
	maxPluginMinSpeechMs = 5_000
	maxPluginVADMs       = 3_600_000 // 1 hour
)

// PluginOptions configures the webview [Plugin] created by [New]. Go and native
// UI apps call [Open], [RecordToWAV], and [RecordToSound] directly without
// registering the plugin.
type PluginOptions struct {
	// Directory is where pages may write WAV recordings when CaptureRequest.FileName
	// is set. Defaults to filepath.Join(mygo.App.Path(mygo.PathUserData), "recordings").
	Directory string
	// Allow, when set, is asked before every capture session starts (after
	// resolving opaque device tokens to their actual DeviceKind / SystemAudio)
	// and may reject it.
	Allow func(ctx context.Context, req CaptureRequest) bool
	// MaxSessionsPerPage limits concurrent capture sessions per page (default 4).
	MaxSessionsPerPage int
	// Backend overrides the audio backend used by the plugin (for tests).
	Backend Backend
}

// Plugin is the official webview plugin with default options. Register it with
// mygo.Use(audiocapture.Plugin) when web pages import @mygo-plugins/audiocapture.
var Plugin = New(PluginOptions{})

// New creates a configured mygo.Plugin for @mygo-plugins/audiocapture.
func New(opts PluginOptions) mygo.Plugin {
	if opts.MaxSessionsPerPage == 0 {
		opts.MaxSessionsPerPage = 4
	}
	s := newPluginService(opts)
	return mygo.Plugin{
		Name:    "audiocapture",
		Service: s,
		Setup: func() error {
			if opts.MaxSessionsPerPage < 0 {
				return errors.New("audiocapture: MaxSessionsPerPage must not be negative")
			}
			// On normal quit, prevent default while active sessions stop and
			// finalize WAVs asynchronously (keeping the main loop alive for
			// mobile native replies), then re-trigger App.Quit(). OnQuit aborts
			// any still-pending mobile native calls and waits with a bounded
			// ceiling as the final non-deadlocking fallback.
			mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
				if e.SessionEnding {
					s.requestStopAll()
					return
				}
				if s.beginAsyncQuit() {
					e.PreventDefault()
				}
			})
			mygo.App.OnQuit(s.shutdown)
			return nil
		},
	}
}

func newPluginService(opts PluginOptions) *pluginService {
	return &pluginService{
		opts:        opts,
		sessions:    make(map[string]*pluginSession),
		activeFiles: make(map[string]bool),
		tokenToDev:  make(map[string]Device),
	}
}

// CaptureRequest is sent by @mygo-plugins/audiocapture to start a capture session.
type CaptureRequest struct {
	DeviceID    string      `json:"deviceId,omitzero"`
	SystemAudio bool        `json:"systemAudio,omitzero"`
	SampleRate  int         `json:"sampleRate,omitzero"`
	Channels    int         `json:"channels,omitzero"`
	FrameMs     int         `json:"frameMs,omitzero"`
	Gain        float32     `json:"gain,omitzero"`
	Muted       bool        `json:"muted,omitzero"`
	HighPass    bool        `json:"highPass,omitzero"`
	StreamPCM   bool        `json:"streamPCM,omitzero"`
	FileName    string      `json:"fileName,omitzero"`
	WAVEncoding string      `json:"wavEncoding,omitzero"` // "pcm16", "pcm24", "float32"
	VAD         *VADRequest `json:"vad,omitzero"`
}

// VADRequest configures VAD from JavaScript using millisecond durations.
type VADRequest struct {
	ThresholdDB             float32 `json:"thresholdDB,omitzero"`
	AdaptiveNoiseFloor      bool    `json:"adaptiveNoiseFloor,omitzero"`
	NoiseMarginDB           float32 `json:"noiseMarginDB,omitzero"`
	MinSpeechMs             int     `json:"minSpeechMs,omitzero"`
	MinSilenceMs            int     `json:"minSilenceMs,omitzero"`
	SilenceTimeoutMs        int     `json:"silenceTimeoutMs,omitzero"`
	RequireSpeechForTimeout bool    `json:"requireSpeechForTimeout,omitzero"`
	PreRollMs               int     `json:"preRollMs,omitzero"`
	TrimSilence             bool    `json:"trimSilence,omitzero"`
}

// StreamPart is streamed over mygo.Channel to @mygo-plugins/audiocapture.
type StreamPart struct {
	Type       string  `json:"type"` // "ready", "audio", "level", "speech-start", "speech-end"
	ID         string  `json:"id,omitzero"`
	Format     *Format `json:"format,omitzero"`
	PCM16      string  `json:"pcm16,omitzero"`
	Level      *Level  `json:"level,omitzero"`
	PositionMs int64   `json:"positionMs,omitzero"`
	DurationMs int64   `json:"durationMs,omitzero"`
	Speaking   bool    `json:"speaking,omitzero"`
}

// CaptureOutcome is returned when a streaming capture session ends.
type CaptureOutcome struct {
	FileName         string `json:"fileName,omitzero"`
	Format           Format `json:"format,omitzero"`
	Frames           int64  `json:"frames,omitzero"`
	Bytes            int64  `json:"bytes,omitzero"`
	DurationMs       int64  `json:"durationMs,omitzero"`
	DroppedFrames    uint64 `json:"droppedFrames,omitzero"`
	StoppedBySilence bool   `json:"stoppedBySilence,omitzero"`
	Code             string `json:"code,omitzero"`
	Message          string `json:"message,omitzero"`
}

// ControlRequest mutates an active webview capture session.
type ControlRequest struct {
	ID     string  `json:"id"`
	Action string  `json:"action"` // "pause", "resume", "stop", "mute", "unmute", "gain"
	Gain   float32 `json:"gain,omitzero"`
}

type pluginSession struct {
	id   string
	page any
	ctx  context.Context
	rec  *Recorder
}

type pluginService struct {
	opts PluginOptions

	mu           sync.Mutex
	closing      bool
	quitWaiting  bool
	quitTimedOut bool
	sessions     map[string]*pluginSession
	activeFiles  map[string]bool
	wg           sync.WaitGroup

	// Opaque host-owned device registry so webview pages can never pass
	// arbitrary native device strings (e.g. ALSA plugin expressions).
	devMu      sync.Mutex
	tokenToDev map[string]Device
}

func (s *pluginService) backend() Backend {
	if s.opts.Backend != nil {
		return s.opts.Backend
	}
	return defaultBackend()
}

func opaqueDeviceToken(d Device) string {
	h := sha256.Sum256([]byte(string(d.Kind) + "\x00" + d.ID))
	return "dev-" + hex.EncodeToString(h[:8])
}

func (s *pluginService) refreshDevices() ([]Device, error) {
	realDevs, err := s.backend().Devices()
	if err != nil {
		return nil, err
	}
	pub := make([]Device, len(realDevs))
	m := make(map[string]Device, len(realDevs))
	for i, d := range realDevs {
		tok := opaqueDeviceToken(d)
		m[tok] = d
		d.ID = tok
		pub[i] = d
	}
	s.devMu.Lock()
	s.tokenToDev = m
	s.devMu.Unlock()
	return pub, nil
}

func (s *pluginService) resolveDevice(token string) (Device, bool) {
	s.devMu.Lock()
	d, ok := s.tokenToDev[token]
	s.devMu.Unlock()
	if ok {
		return d, true
	}
	if _, err := s.refreshDevices(); err != nil {
		return Device{}, false
	}
	s.devMu.Lock()
	d, ok = s.tokenToDev[token]
	s.devMu.Unlock()
	return d, ok
}

func (s *pluginService) Devices() ([]Device, error) {
	return s.refreshDevices()
}

func validateCaptureRequest(req CaptureRequest) error {
	if req.FrameMs != 0 && (req.FrameMs < minPluginFrameMs || req.FrameMs > maxPluginFrameMs) {
		return fmt.Errorf("frameMs must be between %d and %d", minPluginFrameMs, maxPluginFrameMs)
	}
	if req.WAVEncoding != "" && req.WAVEncoding != "pcm16" && req.WAVEncoding != "pcm24" && req.WAVEncoding != "float32" {
		return fmt.Errorf("unsupported wavEncoding %q", req.WAVEncoding)
	}
	if req.VAD != nil {
		v := req.VAD
		if v.PreRollMs < 0 || v.PreRollMs > maxPluginPreRollMs {
			return fmt.Errorf("preRollMs must be between 0 and %d", maxPluginPreRollMs)
		}
		if v.MinSpeechMs < 0 || v.MinSpeechMs > maxPluginMinSpeechMs {
			return fmt.Errorf("minSpeechMs must be between 0 and %d", maxPluginMinSpeechMs)
		}
		if v.MinSilenceMs < 0 || v.MinSilenceMs > maxPluginVADMs ||
			v.SilenceTimeoutMs < 0 || v.SilenceTimeoutMs > maxPluginVADMs {
			return fmt.Errorf("VAD silence durations must be between 0 and %d ms", maxPluginVADMs)
		}
	}
	return nil
}

func (s *pluginService) Start(ctx context.Context, req CaptureRequest, ch *mygo.Channel[StreamPart]) (CaptureOutcome, error) {
	return s.startStream(ctx, mygo.CallerPage(ctx), req, ch.Send), nil
}

func (s *pluginService) startStream(ctx context.Context, page any, req CaptureRequest, send func(StreamPart) error) CaptureOutcome {
	if err := validateCaptureRequest(req); err != nil {
		return CaptureOutcome{Code: "invalid-option", Message: err.Error()}
	}

	// Resolve opaque device ID to actual hardware device and its true Kind
	// BEFORE running Allow so an Allow hook checking SystemAudio cannot be bypassed.
	var realDeviceID string
	resolvedSystem := req.SystemAudio
	if req.DeviceID != "" {
		dev, ok := s.resolveDevice(req.DeviceID)
		if !ok {
			return CaptureOutcome{Code: "device-not-found", Message: "unknown audio capture device"}
		}
		realDeviceID = dev.ID
		resolvedSystem = dev.Kind == KindSystem
	}

	authReq := req
	authReq.SystemAudio = resolvedSystem
	if s.opts.Allow != nil && !s.opts.Allow(ctx, authReq) {
		return CaptureOutcome{Code: "denied", Message: "audio capture denied"}
	}

	if req.FileName != "" && !validFileName(req.FileName) {
		return CaptureOutcome{Code: "invalid-file", Message: "fileName must be a plain filename without path separators"}
	}
	// Apply full Unicode case-folding + NFC so APFS/NTFS equivalent spellings
	// (including Greek σ/ς, German ß/ss, NFC/NFD, and ASCII case) share one
	// reservation key and cannot overwrite each other.
	fileKey := normalizeFileKey(req.FileName)

	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		return CaptureOutcome{Code: "io", Message: "application is shutting down"}
	}
	pageCount := 0
	for _, sess := range s.sessions {
		if sess.page == page {
			pageCount++
		}
	}
	if s.opts.MaxSessionsPerPage > 0 && pageCount >= s.opts.MaxSessionsPerPage {
		s.mu.Unlock()
		return CaptureOutcome{Code: "limit", Message: "too many active audio capture sessions"}
	}
	if fileKey != "" && s.activeFiles[fileKey] {
		s.mu.Unlock()
		return CaptureOutcome{Code: "io", Message: "fileName is already being recorded by another session"}
	}
	id := randomSessionID()
	sess := &pluginSession{id: id, page: page, ctx: ctx}
	s.sessions[id] = sess
	if fileKey != "" {
		s.activeFiles[fileKey] = true
	}
	s.wg.Add(1)
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.sessions, id)
		if fileKey != "" {
			delete(s.activeFiles, fileKey)
		}
		s.mu.Unlock()
		s.wg.Done()
	}()

	var vadOpts *VADOptions
	if req.VAD != nil {
		vadOpts = &VADOptions{
			ThresholdDB:             req.VAD.ThresholdDB,
			AdaptiveNoiseFloor:      req.VAD.AdaptiveNoiseFloor,
			NoiseMarginDB:           req.VAD.NoiseMarginDB,
			MinSpeech:               time.Duration(req.VAD.MinSpeechMs) * time.Millisecond,
			MinSilence:              time.Duration(req.VAD.MinSilenceMs) * time.Millisecond,
			SilenceTimeout:          time.Duration(req.VAD.SilenceTimeoutMs) * time.Millisecond,
			RequireSpeechForTimeout: req.VAD.RequireSpeechForTimeout,
			PreRoll:                 time.Duration(req.VAD.PreRollMs) * time.Millisecond,
			TrimSilence:             req.VAD.TrimSilence,
		}
	}

	// Queue VAD events onto a buffered channel so the capture goroutine never
	// blocks on IPC backpressure and no event can overtake the initial "ready".
	vadEvents := make(chan StreamPart, 64)
	pushVAD := func(p StreamPart) {
		select {
		case vadEvents <- p:
		default:
		}
	}

	opts := Options{
		DeviceID:      realDeviceID,
		SystemAudio:   resolvedSystem,
		Format:        Format{SampleRate: req.SampleRate, Channels: req.Channels},
		FrameDuration: time.Duration(req.FrameMs) * time.Millisecond,
		Gain:          req.Gain,
		Muted:         req.Muted,
		HighPass:      req.HighPass,
		VAD:           vadOpts,
		Backend:       s.backend(),
		OnSpeechStart: func(at time.Duration) {
			pushVAD(StreamPart{Type: "speech-start", PositionMs: at.Milliseconds(), Speaking: true})
		},
		OnSpeechEnd: func(at, dur time.Duration) {
			pushVAD(StreamPart{Type: "speech-end", PositionMs: at.Milliseconds(), DurationMs: dur.Milliseconds()})
		},
	}

	rec, err := Open(opts)
	if err != nil {
		return CaptureOutcome{Code: classifyError(err), Message: err.Error()}
	}
	defer rec.Close()

	// Prepare sandboxed WAV temp file inside an opened os.Root BEFORE starting
	// hardware, so an existing file at req.FileName is never truncated or removed
	// if hardware startup fails, and symlinks inside Directory cannot be followed.
	var (
		rootDir    *os.Root
		wavFile    *os.File
		wavWriter  *WAVWriter
		tmpName    string
		tmpCreated bool
		commitWAV  bool
	)
	if req.FileName != "" {
		dir := s.opts.Directory
		if dir == "" {
			base, err := mygo.App.Path(mygo.PathUserData)
			if err != nil {
				return CaptureOutcome{Code: "io", Message: err.Error()}
			}
			dir = filepath.Join(base, "recordings")
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return CaptureOutcome{Code: "io", Message: err.Error()}
		}
		r, err := os.OpenRoot(dir)
		if err != nil {
			return CaptureOutcome{Code: "io", Message: err.Error()}
		}
		rootDir = r
		defer func() {
			if wavFile != nil {
				_ = wavFile.Close()
			}
			if tmpCreated && !commitWAV {
				_ = rootDir.Remove(tmpName)
			}
			_ = rootDir.Close()
		}()

		// Reject replacing a symlink or directory at req.FileName.
		if info, lerr := rootDir.Lstat(req.FileName); lerr == nil {
			if !info.Mode().IsRegular() {
				return CaptureOutcome{Code: "invalid-file", Message: "target fileName is not a regular file"}
			}
		}
		tmpName = ".tmp-" + id + ".wav"
		f, err := rootDir.OpenFile(tmpName, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
		if err != nil {
			return CaptureOutcome{Code: "io", Message: err.Error()}
		}
		tmpCreated = true
		wavFile = f

		enc := WAVPCM16
		switch req.WAVEncoding {
		case "pcm24":
			enc = WAVPCM24
		case "float32":
			enc = WAVFloat32
		}
		ww, err := NewWAVWriter(wavFile, rec.Format(), enc)
		if err != nil {
			return CaptureOutcome{Code: "io", Message: err.Error()}
		}
		wavWriter = ww
	}

	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		return CaptureOutcome{Code: "io", Message: "application is shutting down"}
	}
	if err := ctx.Err(); err != nil {
		s.mu.Unlock()
		return CaptureOutcome{Code: classifyError(err), Message: err.Error()}
	}
	sess.rec = rec
	s.mu.Unlock()

	stopWatch := make(chan struct{})
	defer close(stopWatch)
	go func() {
		select {
		case <-ctx.Done():
			rec.closeAsync()
		case <-stopWatch:
		}
	}()
	// Re-check ctx synchronously before Start() so an already-canceled context
	// cannot race ahead of the watcher goroutine and open hardware.
	if err := ctx.Err(); err != nil {
		rec.closeAsync()
		return CaptureOutcome{Code: classifyError(err), Message: err.Error()}
	}

	if err := rec.Start(); err != nil {
		return CaptureOutcome{Code: classifyError(err), Message: err.Error()}
	}

	// Send "ready" strictly first before draining any audio or VAD events.
	f := rec.Format()
	ipcClosed := false
	if err := send(StreamPart{Type: "ready", ID: id, Format: &f}); err != nil {
		ipcClosed = true
		rec.RequestStop()
	}

	// Size read buffers strictly from the normalized/clamped FrameDuration.
	chunkSamples := max(256, f.FramesForDuration(rec.FrameDuration())*f.Channels)
	fBuf := make([]float32, chunkSamples)
	var pcmBuf []byte
	if req.StreamPCM {
		pcmBuf = make([]byte, chunkSamples*2)
	}

	drainVAD := func() {
		for {
			select {
			case vp := <-vadEvents:
				if !ipcClosed {
					if err := send(vp); err != nil {
						ipcClosed = true
						rec.RequestStop()
					}
				}
			default:
				return
			}
		}
	}

	var (
		totalFrames int64
		streamErr   error
	)
	for {
		drainVAD()
		n, rerr := rec.ReadFloat32(context.Background(), fBuf)
		drainVAD()
		if n > 0 {
			samples := fBuf[:n]
			chunkStartFrames := totalFrames
			totalFrames += int64(n / f.Channels)
			if wavWriter != nil {
				if werr := wavWriter.WriteFloat32(samples); werr != nil {
					streamErr = werr
					rec.RequestStop()
					break
				}
			}
			if !ipcClosed {
				lvl := ComputeLevel(samples)
				part := StreamPart{
					Level:      &lvl,
					PositionMs: f.DurationForFrames(chunkStartFrames).Milliseconds(),
					Speaking:   rec.Speaking(),
				}
				if req.StreamPCM {
					part.Type = "audio"
					bLen := Float32ToPCM16(pcmBuf, samples)
					part.PCM16 = base64.StdEncoding.EncodeToString(pcmBuf[:bLen])
				} else {
					part.Type = "level"
				}
				if serr := send(part); serr != nil {
					// Stop recording on IPC close, but keep draining buffered
					// samples into wavWriter until EOF so tail frames are kept.
					ipcClosed = true
					rec.RequestStop()
				}
			}
		}
		if rerr != nil {
			if !errors.Is(rerr, io.EOF) {
				streamErr = rerr
			}
			break
		}
	}
	drainVAD()

	var totalBytes int64
	if wavWriter != nil {
		if cerr := wavWriter.Close(); cerr != nil && streamErr == nil {
			streamErr = cerr
		}
		totalBytes = wavWriter.BytesWritten()
	}
	if wavFile != nil {
		cerr := wavFile.Close()
		wavFile = nil
		if cerr != nil && streamErr == nil {
			streamErr = cerr
		}
		if streamErr == nil {
			// Verify target is still not a symlink and commit atomically INSIDE
			// the opened os.Root (renameat) so Directory path rebinding cannot escape.
			if info, lerr := rootDir.Lstat(req.FileName); lerr == nil && !info.Mode().IsRegular() {
				streamErr = errors.New("audiocapture: target fileName is not a regular file")
			} else if rerr := rootDir.Rename(tmpName, req.FileName); rerr != nil {
				streamErr = rerr
			} else {
				commitWAV = true
			}
		}
	}

	out := CaptureOutcome{
		FileName:         req.FileName,
		Format:           f,
		Frames:           totalFrames,
		Bytes:            totalBytes,
		DurationMs:       f.DurationForFrames(totalFrames).Milliseconds(),
		DroppedFrames:    rec.DroppedFrames(),
		StoppedBySilence: rec.StoppedBySilence(),
	}
	if streamErr != nil {
		out.Code = classifyError(streamErr)
		out.Message = streamErr.Error()
	}
	return out
}

func (s *pluginService) Control(ctx context.Context, req ControlRequest) error {
	return s.controlForPage(mygo.CallerPage(ctx), req)
}

func (s *pluginService) controlForPage(page any, req ControlRequest) error {
	s.mu.Lock()
	sess := s.sessions[req.ID]
	var rec *Recorder
	if sess != nil && sess.page == page && sess.ctx.Err() == nil {
		rec = sess.rec
	}
	s.mu.Unlock()
	if rec == nil {
		return fmt.Errorf("audiocapture: unknown session %q", req.ID)
	}
	switch req.Action {
	case "pause":
		return rec.Pause()
	case "resume":
		return rec.Resume()
	case "stop":
		rec.RequestStop()
		return nil
	case "mute":
		rec.SetMuted(true)
		return nil
	case "unmute":
		rec.SetMuted(false)
		return nil
	case "gain":
		rec.SetGain(req.Gain)
		return nil
	default:
		return fmt.Errorf("audiocapture: unknown control action %q", req.Action)
	}
}

func (s *pluginService) requestStopAll() []*Recorder {
	s.mu.Lock()
	list := make([]*Recorder, 0, len(s.sessions))
	for _, sess := range s.sessions {
		if sess.rec != nil {
			// Close all published recorders BEFORE setting s.closing so no
			// previously published recorder can enter Start() after shutdown begins.
			sess.rec.closeAsync()
			list = append(list, sess.rec)
		}
	}
	abortPendingMobileStarts()
	s.closing = true
	s.mu.Unlock()
	return list
}

// beginAsyncQuit closes all published recorders, marks the service closing,
// cancels any pending mobile startup calls (e.g. awaiting OS permission prompts),
// and if sessions are still finalizing, waits off the main thread (with a
// bounded ceiling) before calling App.Quit so the event loop stays free for stop replies.
func (s *pluginService) beginAsyncQuit() bool {
	s.mu.Lock()
	for _, sess := range s.sessions {
		if sess.rec != nil {
			sess.rec.closeAsync()
		}
	}
	abortPendingMobileStarts()
	s.closing = true
	if s.quitTimedOut {
		s.mu.Unlock()
		return false
	}
	active := len(s.sessions) > 0
	alreadyWaiting := s.quitWaiting
	if active && !alreadyWaiting {
		s.quitWaiting = true
	}
	s.mu.Unlock()
	if !active {
		return false
	}
	if !alreadyWaiting {
		go func() {
			done := make(chan struct{})
			go func() {
				s.wg.Wait()
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				s.mu.Lock()
				s.quitTimedOut = true
				s.mu.Unlock()
			}
			mygo.App.Quit()
		}()
	}
	return true
}

func (s *pluginService) shutdown() {
	s.requestStopAll()
	// Abort any pending mobile NativePlugin.Call contexts because OnQuit runs
	// after the main loop has already stopped and can no longer deliver replies.
	abortPendingNativeCalls()
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
}

func normalizeFileKey(name string) string {
	if name == "" {
		return ""
	}
	return norm.NFC.String(cases.Fold().String(norm.NFC.String(name)))
}

func validFileName(name string) bool {
	if name == "" || name == "." || name == ".." || len(name) > 255 {
		return false
	}
	if !utf8.ValidString(name) {
		return false
	}
	if strings.ContainsAny(name, `/\:`+"\x00") {
		return false
	}
	return filepath.Base(name) == name
}

func randomSessionID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func classifyError(err error) string {
	switch {
	case errors.Is(err, ErrPermissionDenied):
		return "permission-denied"
	case errors.Is(err, ErrNoDevice):
		return "no-device"
	case errors.Is(err, ErrDeviceNotFound):
		return "device-not-found"
	case errors.Is(err, errors.ErrUnsupported):
		return "unsupported"
	default:
		return "io"
	}
}
