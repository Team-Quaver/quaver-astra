// Package audiocapture captures audio from microphones, line-in inputs, and
// system/desktop audio (loopback) with no cgo on desktops and browsers, low
// latency, and zero heap allocations on the core Go DSP primitives (RingBuffer,
// Resampler, ComputeLevel, Float32ToPCM16, Float32ToPCM24, VAD, and WAVWriter).
//
// It works in Go and native UI apps directly (no mygo.Use needed), and also
// exports [Plugin] and [New] for webview pages using @mygo-plugins/audiocapture.
//
// # Quick start
//
// Record 5 seconds of speech directly to a WAV file (16 kHz mono, Whisper-ready):
//
//	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
//	defer cancel()
//	res, err := audiocapture.RecordToWAV(ctx, "voice.wav", audiocapture.Options{
//		Format: audiocapture.PresetSpeech,
//	})
//
// Record directly into an [audio.Sound] and play it back:
//
//	sound, err := audiocapture.RecordToSound(ctx, audiocapture.Options{
//		Format: audiocapture.PresetStudio,
//	})
//	sound.Play()
//
// Stream real-time PCM with live metering and Voice Activity Detection:
//
//	rec, err := audiocapture.Open(audiocapture.Options{
//		Format:       audiocapture.PresetSpeech,
//		HighPass:     true,
//		WaveformBins: 120,
//		VAD: &audiocapture.VADOptions{
//			SilenceTimeout: 1500 * time.Millisecond,
//			PreRoll:        300 * time.Millisecond,
//		},
//		OnSamples: func(samples []float32, info audiocapture.FrameInfo) {
//			// Zero-allocation callback; copy samples if retained.
//		},
//	})
//	defer rec.Close()
//	rec.Start()
//
// # Platform backends
//
//   - macOS: CoreAudio HAL device enumeration + AudioToolbox AudioQueueNewInput
//     (zero Go code on CoreAudio's real-time thread), plus CoreAudio Process Tap
//     on macOS 14.2+ for system audio loopback.
//   - Windows: WASAPI shared-mode event-driven capture (eCapture for microphones,
//     eRender + AUDCLNT_STREAMFLAGS_LOOPBACK for system audio).
//   - Linux: PulseAudio / PipeWire (including monitor sources for system audio),
//     falling back to ALSA.
//   - Browsers (js/wasm): MediaDevices getUserMedia + AudioWorklet.
//   - iOS & Android: AVAudioEngine / AudioRecord via mygo.Native("audiocapture").
//
// Every exported function and [Recorder] method is safe to call from any
// goroutine.
package audiocapture

import (
	"errors"
	"fmt"
	"time"
)

// Sentinel errors returned by audiocapture functions and methods.
var (
	// ErrNoDevice is returned when the system has no matching audio input device.
	ErrNoDevice = errors.New("audiocapture: no audio input device available")
	// ErrDeviceNotFound is returned when a requested DeviceID does not exist.
	ErrDeviceNotFound = errors.New("audiocapture: audio device not found")
	// ErrPermissionDenied is returned when microphone or system audio capture
	// permission is denied by the OS or user.
	ErrPermissionDenied = errors.New("audiocapture: audio capture permission denied")
	// ErrClosed is returned when operating on a closed Recorder or Stream.
	ErrClosed = errors.New("audiocapture: recorder is closed")
	// ErrAlreadyStarted is returned when Start is called on an active Recorder.
	ErrAlreadyStarted = errors.New("audiocapture: recorder is already started")
	// ErrNotRecording is returned when Pause or Resume is called in an invalid state.
	ErrNotRecording = errors.New("audiocapture: recorder is not recording")
)

// DeviceKind distinguishes microphone/line inputs from system audio loopback.
type DeviceKind string

const (
	// KindMicrophone represents a physical or virtual audio input (microphone,
	// line-in, USB interface, aggregate device).
	KindMicrophone DeviceKind = "microphone"
	// KindSystem represents system/desktop output loopback capture.
	KindSystem DeviceKind = "system"
)

// Device describes an available audio capture source.
type Device struct {
	// ID is the stable platform identifier passed in Options.DeviceID.
	ID string `json:"id"`
	// Name is the human-readable device name shown in UI pickers.
	Name string `json:"name"`
	// Kind is KindMicrophone or KindSystem.
	Kind DeviceKind `json:"kind"`
	// Channels is the device's native input channel count (0 if unknown).
	Channels int `json:"channels"`
	// SampleRate is the device's native nominal sample rate in Hz (0 if unknown).
	SampleRate int `json:"sampleRate"`
	// IsDefault reports whether this is the system default device of its kind.
	IsDefault bool `json:"isDefault"`
}

// Format describes a linear PCM audio stream format.
type Format struct {
	// SampleRate is frames per second (e.g. 16000, 24000, 44100, 48000).
	// Zero defaults to 48000.
	SampleRate int `json:"sampleRate"`
	// Channels is samples per frame: 1 (mono) or 2 (stereo). Zero defaults to 1.
	Channels int `json:"channels"`
}

// Common capture presets covering typical application needs.
var (
	// PresetSpeech is 16 kHz mono: ideal for Whisper, speech-to-text, and voice commands.
	PresetSpeech = Format{SampleRate: 16000, Channels: 1}
	// PresetVoice is 24 kHz mono: ideal for realtime voice AI, dictation, and VoIP.
	PresetVoice = Format{SampleRate: 24000, Channels: 1}
	// PresetCD is 44.1 kHz stereo: standard music and podcast recording.
	PresetCD = Format{SampleRate: 44100, Channels: 2}
	// PresetStudio is 48 kHz stereo: broadcast, video, and high-fidelity capture.
	PresetStudio = Format{SampleRate: 48000, Channels: 2}
)

// normalize returns a validated Format with defaults applied.
func (f Format) normalize() (Format, error) {
	if f.SampleRate == 0 {
		f.SampleRate = 48000
	}
	if f.Channels == 0 {
		f.Channels = 1
	}
	if f.SampleRate < 8000 || f.SampleRate > 192000 {
		return Format{}, fmt.Errorf("audiocapture: sample rate %d out of range [8000, 192000]", f.SampleRate)
	}
	if f.Channels != 1 && f.Channels != 2 {
		return Format{}, fmt.Errorf("audiocapture: channels must be 1 or 2, got %d", f.Channels)
	}
	return f, nil
}

// FramesForDuration converts a duration to an integer frame count (at least 1
// when d > 0).
func (f Format) FramesForDuration(d time.Duration) int {
	if d <= 0 || f.SampleRate <= 0 {
		return 0
	}
	n := max(int((int64(d)*int64(f.SampleRate)+int64(time.Second)/2)/int64(time.Second)), 1)
	return n
}

// DurationForFrames converts a frame count to a time.Duration.
func (f Format) DurationForFrames(frames int64) time.Duration {
	if frames <= 0 || f.SampleRate <= 0 {
		return 0
	}
	return time.Duration(frames * int64(time.Second) / int64(f.SampleRate))
}

// State is the lifecycle state of a [Recorder].
type State int

const (
	// StateIdle means the recorder is open and ready for Start (or was stopped).
	StateIdle State = iota
	// StateRecording means audio is actively being captured.
	StateRecording
	// StatePaused means capture is paused; no samples are emitted and Duration does not advance.
	StatePaused
	// StateClosed means the recorder has been permanently closed.
	StateClosed
)

func (s State) String() string {
	switch s {
	case StateIdle:
		return "idle"
	case StateRecording:
		return "recording"
	case StatePaused:
		return "paused"
	case StateClosed:
		return "closed"
	default:
		return "unknown"
	}
}

// Level summarizes the amplitude of a captured audio chunk for VU meters and UI.
type Level struct {
	// Peak is the maximum absolute sample amplitude in [0, +inf) (normally <= 1).
	Peak float32 `json:"peak"`
	// RMS is the root-mean-square amplitude in [0, +inf).
	RMS float32 `json:"rms"`
	// PeakDB is Peak in dBFS (clamped at -100 dBFS for silence).
	PeakDB float32 `json:"peakDB"`
	// RMSDB is RMS in dBFS (clamped at -100 dBFS for silence).
	RMSDB float32 `json:"rmsDB"`
	// Clipped reports whether any sample reached or exceeded full scale (>= 0.999).
	Clipped bool `json:"clipped"`
}

// FrameInfo carries metadata for a chunk delivered to Options.OnSamples.
type FrameInfo struct {
	// Frames is the number of multi-channel frames in the chunk (len(samples) / Channels).
	Frames int
	// Format is the chunk's sample rate and channel count.
	Format Format
	// Position is the cumulative recorded duration at the start of this chunk.
	Position time.Duration
	// Timestamp is the wall-clock time when the chunk was captured.
	Timestamp time.Time
	// Level is the computed Peak/RMS/dBFS level of this chunk.
	Level Level
	// Speaking reports whether VAD currently detects speech (false if VAD is disabled).
	Speaking bool
}

// Result summarizes a completed recording from [RecordToWAV] or similar helpers.
type Result struct {
	// Path is the output file path (when recording to a file).
	Path string `json:"path,omitempty"`
	// Format is the recorded audio format.
	Format Format `json:"format"`
	// Frames is the total number of frames written.
	Frames int64 `json:"frames"`
	// Bytes is the total file size in bytes (for file recordings).
	Bytes int64 `json:"bytes"`
	// Duration is the total recorded duration.
	Duration time.Duration `json:"duration"`
	// DroppedFrames is the number of frames dropped due to buffer overflow.
	DroppedFrames uint64 `json:"droppedFrames"`
	// StoppedBySilence is true when recording stopped due to VADOptions.SilenceTimeout.
	StoppedBySilence bool `json:"stoppedBySilence"`
}

// StreamRequest describes the hardware stream parameters passed to a [Backend].
type StreamRequest struct {
	DeviceID      string
	BuiltInMic    bool
	SystemAudio   bool
	ExcludePIDs   []int
	Format        Format
	FrameDuration time.Duration
}

// Stream is an open low-level audio capture stream returned by a [Backend].
// Implementations deliver interleaved float32 samples in [-1, 1] in Stream.Format().
type Stream interface {
	// Format returns the actual sample rate and channel count produced by Read.
	// If it differs from the requested format, Recorder transparently resamples
	// and converts channels.
	Format() Format
	// Read fills dst with interleaved float32 samples (always a whole number of
	// frames) and returns the number of float32 values written. Read blocks until
	// audio is available or Close is called (at which point it returns io.EOF or
	// an error). Read is called from a single capture goroutine at a time.
	Read(dst []float32) (int, error)
	// Close stops the underlying hardware stream and unblocks any in-flight Read.
	// Close may be called from another goroutine while Read is blocked.
	Close() error
}

// Backend enumerates capture devices and opens low-level [Stream] instances.
// The default backend uses the current platform's native audio API; supply a
// custom Backend in Options.Backend for unit testing or synthetic audio sources.
type Backend interface {
	Devices() ([]Device, error)
	Open(req StreamRequest) (Stream, error)
}

// Options configures a [Recorder]. All fields are optional; zero Options records
// mono 48 kHz audio from the system default microphone with 20 ms chunks.
type Options struct {
	// DeviceID selects a specific device from Devices(). When empty, uses the
	// default microphone (or default system audio when SystemAudio is true).
	DeviceID string
	// BuiltInMic records from the device's own microphone on iOS, never a
	// Bluetooth headset's: it doesn't route the session through Bluetooth
	// hands-free (HFP), which drops what plays to narrowband call
	// quality while recording. It overrides DeviceID, and Start fails with
	// ErrNoDevice when the built-in microphone can't be used. Other
	// platforms ignore it.
	BuiltInMic bool
	// SystemAudio captures desktop/system output audio (loopback) instead of a
	// microphone. Supported natively on macOS 14.2+ (CoreAudio Process Tap),
	// Windows (WASAPI loopback), and Linux (PulseAudio/PipeWire monitor).
	SystemAudio bool
	// ExcludePIDs excludes specific process IDs when capturing SystemAudio on
	// macOS 14.2+ (for example []int{os.Getpid()} to avoid capturing your own
	// app's playback). Ignored on platforms that do not support per-process
	// exclusion.
	ExcludePIDs []int

	// Format is the desired output sample rate and channel count.
	// Zero fields default to 48000 Hz, 1 channel (mono).
	Format Format
	// FrameDuration is the preferred chunk duration delivered to OnSamples and
	// internal processing. Defaults to 20 ms; clamped to [5 ms, 200 ms].
	FrameDuration time.Duration
	// BufferDuration is the capacity of the lock-free SPSC ring buffer backing
	// ReadFloat32 / ReadPCM16 / PCM16Reader. Defaults to 2 seconds.
	BufferDuration time.Duration

	// Gain is the initial linear gain multiplier (1.0 when <= 0; use Muted for
	// silence).
	Gain float32
	// Muted starts the recorder muted (smooth 5 ms ramp on mute/unmute).
	Muted bool
	// HighPass enables a lightweight 1st-order 80 Hz high-pass / DC-blocking
	// filter to remove microphone DC offset and low-frequency rumble.
	HighPass bool

	// VAD enables voice activity detection, pre-roll buffering, speech callbacks,
	// and optional silence auto-stop.
	VAD *VADOptions

	// WaveformBins enables a live rolling waveform peak buffer holding the most
	// recent N audio.Peak buckets, readable via Recorder.Peaks. Zero disables it.
	WaveformBins int

	// OnSamples is called synchronously on the capture processing goroutine for
	// every captured chunk (in the requested Format). To avoid GC pressure, the
	// samples slice is reused after OnSamples returns: copy it if you retain it.
	// Avoid slow I/O inside OnSamples; prefer ReadFloat32 / ReadPCM16 / WAVWriter
	// for disk or network I/O.
	OnSamples func(samples []float32, info FrameInfo)
	// OnLevel is called for each chunk with its computed Level.
	OnLevel func(Level)
	// OnSpeechStart fires when VAD transitions from silence to speech.
	OnSpeechStart func(at time.Duration)
	// OnSpeechEnd fires when VAD transitions from speech to silence.
	OnSpeechEnd func(at time.Duration, speechDuration time.Duration)
	// OnSilenceTimeout fires when VAD detects silence lasting VADOptions.SilenceTimeout
	// (after at least one speech segment, or from start if RequireSpeech is false).
	// The recorder stops automatically right after this callback returns.
	OnSilenceTimeout func(at time.Duration)
	// OnError is called if the capture stream fails unexpectedly while recording.
	OnError func(error)

	// Backend overrides the platform audio backend (useful for tests or custom
	// sources). Nil uses the system backend.
	Backend Backend
}

// Devices lists all available audio capture devices on the current system,
// including microphones and (where supported) system audio loopback sources.
func Devices() ([]Device, error) {
	return defaultBackend().Devices()
}

// DefaultDevice returns the system's default microphone input device.
func DefaultDevice() (Device, error) {
	devs, err := Devices()
	if err != nil {
		return Device{}, err
	}
	for _, d := range devs {
		if d.Kind == KindMicrophone && d.IsDefault {
			return d, nil
		}
	}
	for _, d := range devs {
		if d.Kind == KindMicrophone {
			return d, nil
		}
	}
	return Device{}, ErrNoDevice
}

// SystemDevice returns the system audio loopback device, if the platform
// supports system audio capture.
func SystemDevice() (Device, error) {
	devs, err := Devices()
	if err != nil {
		return Device{}, err
	}
	for _, d := range devs {
		if d.Kind == KindSystem && d.IsDefault {
			return d, nil
		}
	}
	for _, d := range devs {
		if d.Kind == KindSystem {
			return d, nil
		}
	}
	return Device{}, errors.ErrUnsupported
}
