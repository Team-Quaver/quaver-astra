/**
 * The audiocapture plugin of MyGo: native microphone and system audio capture,
 * real-time PCM streaming, VU metering, voice activity detection (VAD), and
 * streaming WAV file recording.
 *
 * Register the Go half before `App.Run`:
 *
 * ```go
 * mygo.Use(audiocapture.Plugin) // github.com/egoist/mygo/plugins/audiocapture
 * ```
 *
 * ```ts
 * import { listDevices, startCapture, recordToFile } from "@mygo-plugins/audiocapture";
 *
 * const devices = await listDevices();
 * const session = await startCapture({ sampleRate: 16000, channels: 1, highPass: true });
 * session.onLevel((lvl) => console.log(lvl.rmsDB));
 * for await (const chunk of session) {
 *   // chunk.pcm16 is Int16Array; chunk.float32() converts to Float32Array
 * }
 * ```
 *
 * @module
 */
import { Channel, call } from "mygo-runtime";

/** Whether a device captures from a microphone or system/desktop output loopback. */
export type DeviceKind = "microphone" | "system";

/** An available audio capture device. */
export interface AudioDevice {
  id: string;
  name: string;
  kind: DeviceKind;
  channels: number;
  sampleRate: number;
  isDefault: boolean;
}

/** Linear PCM format of a capture stream. */
export interface AudioFormat {
  sampleRate: number;
  channels: 1 | 2;
}

/** Common format presets. */
export const PRESETS: Record<"speech" | "voice" | "cd" | "studio", AudioFormat> = {
  /** 16 kHz mono: Whisper, speech-to-text, dictation. */
  speech: { sampleRate: 16000, channels: 1 },
  /** 24 kHz mono: realtime voice AI, VoIP. */
  voice: { sampleRate: 24000, channels: 1 },
  /** 44.1 kHz stereo: music and podcasts. */
  cd: { sampleRate: 44100, channels: 2 },
  /** 48 kHz stereo: studio and video. */
  studio: { sampleRate: 48000, channels: 2 },
};

/** Peak and RMS amplitude information for live VU meters. */
export interface AudioLevel {
  peak: number;
  rms: number;
  peakDB: number;
  rmsDB: number;
  clipped: boolean;
}

/** Voice activity detection configuration. */
export interface VADOptions {
  /** Fixed threshold in dBFS (default -40). */
  thresholdDB?: number;
  /** Adaptively track background noise floor during silence. */
  adaptiveNoiseFloor?: boolean;
  /** Margin above adaptive noise floor in dB (default 10). */
  noiseMarginDB?: number;
  /** Minimum speech duration before firing speech-start (default 100 ms). */
  minSpeechMs?: number;
  /** Minimum silence duration before firing speech-end (default 400 ms). */
  minSilenceMs?: number;
  /** Automatically stop recording after this many ms of silence. */
  silenceTimeoutMs?: number;
  /** Only trigger silenceTimeoutMs after at least one speech segment. */
  requireSpeechForTimeout?: boolean;
	/** Milliseconds of audio buffered before speech onset when trimSilence is true (0-5000). */
	preRollMs?: number;
  /** Omit non-speech chunks from output and flush preRoll before speech. */
  trimSilence?: boolean;
}

/** WAV sample encoding for file recordings. */
export type WAVEncoding = "pcm16" | "pcm24" | "float32";

/** Options for {@link startCapture} and {@link recordToFile}. */
export interface CaptureOptions {
  deviceId?: string;
  /** Capture desktop/system output loopback instead of a microphone. */
  systemAudio?: boolean;
  sampleRate?: number;
  channels?: 1 | 2;
  /** Preferred chunk duration in ms (5-200, default 20). */
  frameMs?: number;
  /** Initial linear gain multiplier (default 1.0). */
  gain?: number;
  muted?: boolean;
  /** Enable 80 Hz DC-blocking / rumble high-pass filter. */
  highPass?: boolean;
  /** Stream PCM chunks to JavaScript (default true in startCapture, false in recordToFile). */
  streamPCM?: boolean;
  /** Maximum decoded PCM chunks buffered when iteration lags (default 256; oldest dropped). */
  maxQueueChunks?: number;
  /** Optional plain filename to stream WAV directly to disk in the plugin's Directory. */
  fileName?: string;
  wavEncoding?: WAVEncoding;
  vad?: VADOptions;
  /** Live metering callback (also attachable via session.onLevel). */
  onLevel?: (level: AudioLevel, positionMs: number, speaking: boolean) => void;
  /** Fired when VAD detects speech start (also attachable via session.onSpeechStart). */
  onSpeechStart?: (positionMs: number) => void;
  /** Fired when VAD detects speech end (also attachable via session.onSpeechEnd). */
  onSpeechEnd?: (positionMs: number, durationMs: number) => void;
  /** Stops the capture session when aborted. */
  signal?: AbortSignal;
}

/** Error codes returned by {@link AudioCaptureError}. */
export type AudioCaptureErrorCode =
  | "denied"
  | "limit"
  | "permission-denied"
  | "no-device"
  | "device-not-found"
  | "invalid-file"
  | "invalid-option"
  | "unsupported"
  | "io";

/** Structured error thrown when starting or running a capture session fails. */
export class AudioCaptureError extends Error {
  constructor(
    readonly code: AudioCaptureErrorCode,
    message: string,
  ) {
    super(message);
    this.name = "AudioCaptureError";
  }
}

/** A decoded PCM chunk yielded by iterating a {@link CaptureSession}. */
export interface AudioChunk {
  /** Signed 16-bit PCM samples (interleaved). */
  readonly pcm16: Int16Array;
  /** Converts pcm16 to normalized float32 samples in [-1, 1]. */
  float32(): Float32Array;
  readonly level: AudioLevel;
  readonly positionMs: number;
  readonly speaking: boolean;
}

/** Summary returned when a {@link CaptureSession} finishes. */
export interface CaptureResult {
  fileName?: string;
  format: AudioFormat;
  frames: number;
  bytes: number;
  durationMs: number;
  droppedFrames: number;
  stoppedBySilence: boolean;
}

/** Active native audio capture session. */
export interface CaptureSession extends AsyncIterable<AudioChunk> {
  readonly id: string;
  readonly format: AudioFormat;
  /** Number of decoded PCM chunks dropped on the JS side due to maxQueueChunks overflow. */
  readonly droppedChunks: number;
  /** Resolves with the final CaptureResult once capture ends, or rejects on error. */
  readonly closed: Promise<CaptureResult>;
  pause(): Promise<void>;
  resume(): Promise<void>;
  stop(): Promise<CaptureResult>;
  setMuted(muted: boolean): Promise<void>;
  setGain(gain: number): Promise<void>;
  onLevel(cb: (level: AudioLevel, positionMs: number, speaking: boolean) => void): () => void;
  onSpeechStart(cb: (positionMs: number) => void): () => void;
  onSpeechEnd(cb: (positionMs: number, durationMs: number) => void): () => void;
}

interface StreamPart {
  type: "ready" | "audio" | "level" | "speech-start" | "speech-end";
  id?: string;
  format?: AudioFormat;
  pcm16?: string;
  level?: AudioLevel;
  positionMs?: number;
  durationMs?: number;
  speaking?: boolean;
}

interface Outcome {
  fileName?: string;
  format?: AudioFormat;
  frames?: number;
  bytes?: number;
  durationMs?: number;
  droppedFrames?: number;
  stoppedBySilence?: boolean;
  code?: string;
  message?: string;
}

const errorCodes: readonly string[] = [
  "denied",
  "limit",
  "permission-denied",
  "no-device",
  "device-not-found",
  "invalid-file",
  "invalid-option",
  "unsupported",
  "io",
];

function decodeBase64PCM16(b64: string): Int16Array {
  const bin = atob(b64);
  const bytes = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
  return new Int16Array(bytes.buffer, bytes.byteOffset, Math.floor(bytes.byteLength / 2));
}

/** Converts signed 16-bit PCM samples into normalized float32 in [-1, 1]. */
export function pcm16ToFloat32(src: Int16Array): Float32Array {
  const out = new Float32Array(src.length);
  for (let i = 0; i < src.length; i++) out[i] = src[i]! / 32768;
  return out;
}

/** Converts normalized float32 samples in [-1, 1] into clamped signed 16-bit PCM. */
export function float32ToPCM16(src: Float32Array): Int16Array {
  const out = new Int16Array(src.length);
  for (let i = 0; i < src.length; i++) {
    const v = src[i]!;
    if (Number.isNaN(v)) {
      out[i] = 0;
    } else if (v >= 1) {
      out[i] = 32767;
    } else if (v <= -1) {
      out[i] = -32768;
    } else {
      const rounded = Math.round(v * 32768);
      out[i] = rounded > 32767 ? 32767 : rounded < -32768 ? -32768 : rounded;
    }
  }
  return out;
}

function safeInvoke<T extends unknown[]>(cb: (...args: T) => void, ...args: T): void {
  try {
    cb(...args);
  } catch (err) {
    queueMicrotask(() => {
      throw err;
    });
  }
}

/** Lists available native audio capture devices (microphones and system loopback). */
export async function listDevices(): Promise<AudioDevice[]> {
  return (await call<AudioDevice[]>("plugin:audiocapture.Devices")) ?? [];
}

/**
 * Starts a native audio capture session, streaming PCM chunks (when `streamPCM`
 * is true, the default) and live metering / VAD events, optionally saving a WAV
 * file simultaneously via `fileName`.
 */
export async function startCapture(options: CaptureOptions = {}): Promise<CaptureSession> {
  if (options.signal?.aborted) throw options.signal.reason;
  const streamPCM = options.streamPCM ?? true;
  const rawMax = options.maxQueueChunks;
  const maxQueue =
    typeof rawMax === "number" && Number.isFinite(rawMax) && rawMax >= 1 ? Math.floor(rawMax) : 256;
  const parts = new Channel<StreamPart>();
  const iter = parts[Symbol.asyncIterator]();

  const levelListeners = new Set<(l: AudioLevel, posMs: number, speaking: boolean) => void>();
  const speechStartListeners = new Set<(posMs: number) => void>();
  const speechEndListeners = new Set<(posMs: number, durMs: number) => void>();
  if (options.onLevel) levelListeners.add(options.onLevel);
  if (options.onSpeechStart) speechStartListeners.add(options.onSpeechStart);
  if (options.onSpeechEnd) speechEndListeners.add(options.onSpeechEnd);

  const req = {
    deviceId: options.deviceId ?? "",
    systemAudio: options.systemAudio ?? false,
    sampleRate: options.sampleRate ?? 0,
    channels: options.channels ?? 0,
    frameMs: options.frameMs ?? 0,
    gain: options.gain ?? 0,
    muted: options.muted ?? false,
    highPass: options.highPass ?? false,
    streamPCM,
    fileName: options.fileName ?? "",
    wavEncoding: options.wavEncoding ?? "",
    vad: options.vad,
  };

  let finished = false;
  let sessionId = "";
  let format: AudioFormat = { sampleRate: req.sampleRate || 48000, channels: req.channels === 2 ? 2 : 1 };

  const abort = () => {
    if (!finished) parts.close();
  };
  options.signal?.addEventListener("abort", abort, { once: true });

  const done = call<Outcome>("plugin:audiocapture.Start", req, parts).then(
    (out) => {
      finished = true;
      options.signal?.removeEventListener("abort", abort);
      if (out?.code) {
        const code = (errorCodes.includes(out.code) ? out.code : "io") as AudioCaptureErrorCode;
        throw new AudioCaptureError(code, out.message ?? code);
      }
      return {
        fileName: out?.fileName,
        format: out?.format ?? format,
        frames: out?.frames ?? 0,
        bytes: out?.bytes ?? 0,
        durationMs: out?.durationMs ?? 0,
        droppedFrames: out?.droppedFrames ?? 0,
        stoppedBySilence: out?.stoppedBySilence ?? false,
      };
    },
    (err) => {
      finished = true;
      options.signal?.removeEventListener("abort", abort);
      throw err;
    },
  );
  // Avoid unhandled rejections before callers await closed/stop.
  done.catch(() => {});

  // Wait for the initial "ready" part, racing against `done` so local call
  // failures (e.g., request serialization errors) reject immediately instead
  // of leaving iter.next() pending forever.
  const firstOrDone = await Promise.race([
    iter.next().then((r) => ({ kind: "part" as const, r })),
    done.then(
      () => ({ kind: "ended" as const }),
      (err) => ({ kind: "rejected" as const, err }),
    ),
  ]);
  if (firstOrDone.kind === "rejected") {
    parts.close();
    throw firstOrDone.err;
  }
  if (firstOrDone.kind === "ended" || firstOrDone.r.done || firstOrDone.r.value.type !== "ready") {
    parts.close();
    await done;
    throw new AudioCaptureError("io", "audio capture ended before starting");
  }
  const first = firstOrDone.r;
  sessionId = first.value.id ?? "";
  if (first.value.format) format = first.value.format;

  // Dispatch non-audio events safely and buffer PCM chunks in a bounded queue
  // with FIFO multi-waiter support.
  const queue: AudioChunk[] = [];
  const waiters: Array<(res: IteratorResult<AudioChunk>) => void> = [];
  let droppedChunks = 0;
  let pumpDone = false;

  const pushChunk = (chunk: AudioChunk) => {
    if (waiters.length > 0) {
      const resolve = waiters.shift()!;
      resolve({ value: chunk, done: false });
      return;
    }
    if (!streamPCM) return;
    if (queue.length >= maxQueue) {
      queue.shift();
      droppedChunks++;
    }
    queue.push(chunk);
  };

  // Defer starting the pump to a microtask so synchronous listener registration
  // immediately after `await startCapture()` never misses early events.
  let resolvePump!: () => void;
  const pumpFinished = new Promise<void>((resolve) => {
    resolvePump = resolve;
  });

  queueMicrotask(() => {
    void (async () => {
      try {
        while (true) {
          const next = await iter.next();
          if (next.done) break;
          const p = next.value;
          const pos = p.positionMs ?? 0;
          const speaking = p.speaking ?? false;
          if (p.type === "speech-start") {
            for (const cb of speechStartListeners) safeInvoke(cb, pos);
            continue;
          }
          if (p.type === "speech-end") {
            for (const cb of speechEndListeners) safeInvoke(cb, pos, p.durationMs ?? 0);
            continue;
          }
          if (p.level) {
            for (const cb of levelListeners) safeInvoke(cb, p.level, pos, speaking);
          }
          if (p.type === "audio" && p.pcm16) {
            try {
              const pcm16 = decodeBase64PCM16(p.pcm16);
              const lvl = p.level ?? { peak: 0, rms: 0, peakDB: -100, rmsDB: -100, clipped: false };
              pushChunk({
                pcm16,
                float32: () => pcm16ToFloat32(pcm16),
                level: lvl,
                positionMs: pos,
                speaking,
              });
            } catch {
              // Ignore malformed chunk rather than stranding the native session.
            }
          }
        }
      } finally {
        pumpDone = true;
        while (waiters.length > 0) {
          waiters.shift()!({ value: undefined, done: true });
        }
        resolvePump();
      }
    })();
  });

  // Ensure closed settles only after both the Go call and JS event pump finish
  // so listeners and queue state are complete when callers await closed/stop.
  const settled = done.then(
    async (res) => {
      await pumpFinished;
      return res;
    },
    async (err) => {
      await pumpFinished;
      throw err;
    },
  );
  settled.catch(() => {});

  const control = (action: string, gain = 0) =>
    call<void>("plugin:audiocapture.Control", { id: sessionId, action, gain });

  return {
    get id() {
      return sessionId;
    },
    get format() {
      return format;
    },
    get droppedChunks() {
      return droppedChunks;
    },
    closed: settled,
    pause: () => control("pause"),
    resume: () => control("resume"),
    setMuted: (muted: boolean) => control(muted ? "mute" : "unmute"),
    setGain: (gain: number) => control("gain", gain),
    async stop(): Promise<CaptureResult> {
      if (!finished) {
        // Request graceful stop via Control so Go flushes buffered tail frames
        // and finalizes WAV files; only abort the channel if Control fails.
        try {
          await control("stop");
        } catch {
          parts.close();
        }
      }
      return settled;
    },
    onLevel(cb) {
      levelListeners.add(cb);
      return () => levelListeners.delete(cb);
    },
    onSpeechStart(cb) {
      speechStartListeners.add(cb);
      return () => speechStartListeners.delete(cb);
    },
    onSpeechEnd(cb) {
      speechEndListeners.add(cb);
      return () => speechEndListeners.delete(cb);
    },
    [Symbol.asyncIterator](): AsyncIterator<AudioChunk> {
      return {
        async next(): Promise<IteratorResult<AudioChunk>> {
          if (queue.length > 0) return { value: queue.shift()!, done: false };
          if (pumpDone) {
            await done;
            return { value: undefined, done: true };
          }
          const res = await new Promise<IteratorResult<AudioChunk>>((resolve) => {
            waiters.push(resolve);
          });
          if (res.done) await done;
          return res;
        },
        async return(): Promise<IteratorResult<AudioChunk>> {
          if (!finished) {
            try {
              await control("stop");
            } catch {
              parts.close();
            }
          }
          await done.catch(() => {});
          return { value: undefined, done: true };
        },
      };
    },
  };
}

/**
 * Convenience helper that streams audio directly to a WAV file in the plugin's
 * recordings directory without sending PCM chunks over IPC (while still
 * delivering live metering and VAD events).
 */
export function recordToFile(
  fileName: string,
  options: Omit<CaptureOptions, "fileName"> = {},
): Promise<CaptureSession> {
  return startCapture({ ...options, fileName, streamPCM: options.streamPCM ?? false });
}
