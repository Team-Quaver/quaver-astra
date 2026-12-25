# Audio Capture

The audiocapture plugin records audio from microphones, line-in inputs, and
system/desktop audio loopback with **no cgo** on desktops and browsers, low
latency, and **zero heap allocations** on the core Go DSP primitives
(`RingBuffer`, `Resampler`, `ComputeLevel`, `Float32ToPCM16`, `Float32ToPCM24`,
`VAD`, and `WAVWriter`).

It works directly from Go and native UI apps (no `mygo.Use` required), and also
exports `audiocapture.Plugin` alongside `@mygo-plugins/audiocapture` for webview
pages.

## Quick start

### Record directly to a WAV file

`RecordToWAV` streams samples straight to a temporary file with constant memory
usage (16-bit PCM, 24-bit PCM, or 32-bit float with a standard `fact` chunk),
finalizes the RIFF header cleanly when `ctx` cancels or silence timeout fires,
and atomically replaces `path` only on success:

```go
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()

res, err := audiocapture.RecordToWAV(ctx, "voice.wav", audiocapture.Options{
	Format:   audiocapture.PresetSpeech, // 16 kHz mono (Whisper / STT)
	HighPass: true,                      // remove DC offset & rumble
})
```

### Record directly into an `*audio.Sound`

```go
sound, err := audiocapture.RecordToSound(ctx, audiocapture.Options{
	Format: audiocapture.PresetStudio, // 48 kHz stereo
})
if err == nil {
	sound.Play()
}
```

### Real-time PCM streaming, metering, waveform & VAD

```go
rec, err := audiocapture.Open(audiocapture.Options{
	Format:        audiocapture.PresetSpeech,
	FrameDuration: 20 * time.Millisecond,
	HighPass:      true,
	WaveformBins:  120,
	VAD: &audiocapture.VADOptions{
		AdaptiveNoiseFloor:      true,
		SilenceTimeout:          1500 * time.Millisecond,
		RequireSpeechForTimeout: true,
		PreRoll:                 250 * time.Millisecond,
		TrimSilence:             true,
	},
	OnSpeechStart: func(at time.Duration) { fmt.Println("speech started at", at) },
	OnSpeechEnd:   func(at, dur time.Duration) { fmt.Println("speech ended:", dur) },
})
if err != nil {
	return err
}
defer rec.Close()

if err := rec.Start(); err != nil {
	return err
}

// Stream 16-bit PCM directly into any io.Writer (Whisper, WebSocket, ffmpeg, etc.):
_, err = io.Copy(dst, rec.PCM16Reader(ctx))
```

Inside synchronous callbacks (`OnSamples`, `OnLevel`, `OnSpeechStart`,
`OnSpeechEnd`), call `rec.RequestStop()` rather than `rec.Stop()` so you never
wait on the capture goroutine from within itself.

Poll live levels (lock-free, 0 allocs) and rolling waveform peaks from native UI:

```go
lvl := rec.Level()          // Peak, RMS, PeakDB, RMSDB, Clipped (lock-free, 0 allocs)
peaks := rec.Peaks(scratch) // []audio.Peak snapshot for live waveform drawing
```

## Devices & System Audio Loopback

```go
devices, err := audiocapture.Devices()
mic, err := audiocapture.DefaultDevice()
sys, err := audiocapture.SystemDevice()
```

Set `SystemAudio: true` in `Options` to capture desktop/system output audio:

| Platform | Microphone Backend | System Audio Loopback |
| --- | --- | --- |
| macOS | CoreAudio HAL + AudioToolbox `AudioQueueNewInput` (single process-wide callback) | CoreAudio Process Tap (`macOS 14.2+`), supports `ExcludePIDs` |
| Windows | WASAPI shared mode (single-thread COM worker, `syscall`) | WASAPI `AUDCLNT_STREAMFLAGS_LOOPBACK` on render endpoints |
| Linux | PulseAudio / PipeWire async threaded mainloop (`libpulse.so.0`), fallback to ALSA (`libasound.so.2`) | PulseAudio / PipeWire `@DEFAULT_MONITOR@` |
| Browsers (`js/wasm`) | `getUserMedia` + `AudioWorklet` | `getDisplayMedia` audio track |
| iOS / Android | `AVAudioEngine` / `AudioRecord` (`mygo-plugin.json`) | — |

On iOS, `BuiltInMic: true` records from the device's own microphone even
with a Bluetooth headset connected: the session leaves out Bluetooth
hands-free (HFP), so what the app plays keeps its quality while it records.
`Start` fails with `ErrNoDevice` when the built-in microphone can't be used.
Other platforms ignore it.

On macOS, requesting microphone access requires `NSMicrophoneUsageDescription`
in `macos.infoPlist` (`mygo.config.ts`), and CoreAudio Process Tap requires
`NSAudioCaptureUsageDescription`. On iOS, `mygo-plugin.json` supplies a default
`NSMicrophoneUsageDescription` that apps can override via `ios.infoPlist` in
`mygo.config.ts`, and on Android it declares `RECORD_AUDIO` and requests runtime
permission automatically. Combine with [PermissionFlow](permissionflow.md) on
desktops to check and guide users through permissions.

## Format presets & DSP pipeline

| Preset | Format | Best for |
| --- | --- | --- |
| `PresetSpeech` | 16 kHz, Mono | Whisper, STT, dictation, voice commands |
| `PresetVoice` | 24 kHz, Mono | Realtime Voice AI, VoIP, WebRTC |
| `PresetCD` | 44.1 kHz, Stereo | Music, podcasts |
| `PresetStudio` | 48 kHz, Stereo | Broadcast, video, high-fidelity capture |

The capture pipeline automatically handles:
- **Anti-aliased resampling & channel conversion**: precomputed Kaiser-windowed
  sinc FIR filter (`Resampler`) with >45 dB stopband attenuation, 0 allocs/op on
  warm chunks, and `Flush()` at EOF to preserve exact frame counts.
- **Lock-free SPSC `RingBuffer`**: isolates capture from disk/network jitter
  (`0 allocs/op`).
- **Click-free gain & mute**: `rec.SetGain(v)` and `rec.SetMuted(true)` smoothly ramp over 5 ms.
- **DC-blocking / rumble high-pass filter**: optional 80 Hz 1st-order filter (`HighPass: true`).
- **Voice Activity Detection (`VAD`)**: fixed or adaptive stationary noise floor,
  pre-roll + onset confirmation buffering so first syllables are never clipped,
  silence trimming, and auto-stop.

## Testing without hardware

Pass `NewToneBackend`, `NewSliceBackend`, or `NewFakeBackend` in `Options.Backend`
to test recording, VAD, resampling, and WAV output deterministically without a
physical microphone.

## WebView usage (`@mygo-plugins/audiocapture`)

Register the plugin before `App.Run`:

```go
mygo.Use(audiocapture.New(audiocapture.PluginOptions{
	Directory: recordingsDir,
}))
```

The WebView bridge exposes opaque host-mapped device tokens (never forwarding
raw page strings to native audio drivers), resolves each device's true
`SystemAudio` kind before invoking `Allow`, sandboxes WAV output to `Directory`
via `os.OpenRoot`, and finalizes active WAV files gracefully before quit via
`OnBeforeQuit` (without blocking the main thread) with an `OnQuit` fallback.

Install and import in your frontend:

```sh
bun add @mygo-plugins/audiocapture
```

```ts
import { listDevices, startCapture, recordToFile, PRESETS } from "@mygo-plugins/audiocapture";

const devices = await listDevices();

// Stream live PCM16 + VU meter levels:
const session = await startCapture({
  ...PRESETS.speech,
  highPass: true,
  vad: { adaptiveNoiseFloor: true, silenceTimeoutMs: 1500 },
  onLevel: (lvl) => updateMeter(lvl.rmsDB),
});
for await (const chunk of session) {
  ws.send(chunk.pcm16.buffer);
}

// Or record straight to WAV on disk without streaming PCM over IPC:
const rec = await recordToFile("meeting.wav", { ...PRESETS.studio, systemAudio: true });
// ...later:
const summary = await rec.stop();
```

See [examples/audio-capture](../../examples/audio-capture) for a complete native
UI recorder with device picking, live VU meter, waveform canvas, VAD badge,
and instant playback.
