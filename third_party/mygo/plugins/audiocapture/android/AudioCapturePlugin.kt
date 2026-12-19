package dev.mygo

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.media.AudioFormat
import android.media.AudioManager
import android.media.AudioRecord
import android.media.MediaRecorder
import android.os.Build
import android.util.Base64
import org.json.JSONArray
import org.json.JSONObject
import java.util.UUID
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean

class AudioCapturePlugin : MyGoPlugin {
    private val control = Executors.newSingleThreadExecutor { r -> Thread(r, "mygo-audiocapture-ctrl") }
    private val stateLock = Any()
    private val running = AtomicBoolean(false)
    @Volatile private var activeId: String? = null
    private var starting = false
    @Volatile private var recorder: AudioRecord? = null
    @Volatile private var worker: Thread? = null

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        when (method) {
            "devices" -> control.execute { listDevices(reply) }
            "start" -> startWithPermission(args, reply)
            "stop" -> control.execute {
                stopLocked(args.optString("id", ""))
                reply.success(null)
            }
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }

    private fun listDevices(reply: PluginReply) {
        val am = PluginHost.context.getSystemService(Context.AUDIO_SERVICE) as AudioManager
        val arr = JSONArray()
        val inputs = am.getDevices(AudioManager.GET_DEVICES_INPUTS)
        inputs.forEachIndexed { idx, info ->
            val name = if (Build.VERSION.SDK_INT >= 28 && !info.productName.isNullOrEmpty()) {
                info.productName.toString()
            } else {
                "Microphone ${idx + 1}"
            }
            val ch = info.channelCounts.maxOrNull() ?: 1
            val rate = info.sampleRates.maxOrNull() ?: 48000
            arr.put(JSONObject()
                .put("id", info.id.toString())
                .put("name", name)
                .put("kind", "microphone")
                .put("channels", ch)
                .put("sampleRate", rate)
                .put("isDefault", idx == 0))
        }
        reply.success(JSONObject().put("devices", arr))
    }

    private fun startWithPermission(args: JSONObject, reply: PluginReply) {
        // Reserve startup slot BEFORE requesting permissions so overlapping
        // start requests fail immediately with Busy.
        synchronized(stateLock) {
            if (starting || activeId != null) {
                reply.failure(PluginFailure("Busy", "an audio capture session is already active"))
                return
            }
            starting = true
        }
        if (PluginHost.context.checkSelfPermission(Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED) {
            control.execute { startLocked(args, reply) }
            return
        }
        PluginHost.requestPermissions(arrayOf(Manifest.permission.RECORD_AUDIO)) { granted ->
            if (!granted) {
                synchronized(stateLock) { starting = false }
                reply.failure(PluginFailure("PermissionDenied", "RECORD_AUDIO permission denied"))
            } else {
                control.execute { startLocked(args, reply) }
            }
        }
    }

    private fun startLocked(args: JSONObject, reply: PluginReply) {
        var rec: AudioRecord? = null
        try {
            val rate = args.optInt("sampleRate", 48000).coerceIn(8000, 48000)
            val channels = if (args.optInt("channels", 1) == 2) 2 else 1
            val frameMs = args.optInt("frameMs", 20).coerceIn(10, 200)
            val chMask = if (channels == 2) AudioFormat.CHANNEL_IN_STEREO else AudioFormat.CHANNEL_IN_MONO
            val minBuf = AudioRecord.getMinBufferSize(rate, chMask, AudioFormat.ENCODING_PCM_16BIT)
            if (minBuf <= 0) {
                reply.failure(PluginFailure("NoDevice", "unsupported AudioRecord format"))
                return
            }
            val chunkBytes = (rate * frameMs / 1000) * channels * 2
            val bufBytes = maxOf(minBuf * 2, chunkBytes * 4)

            val created = AudioRecord(
                MediaRecorder.AudioSource.MIC,
                rate,
                chMask,
                AudioFormat.ENCODING_PCM_16BIT,
                bufBytes,
            )
            rec = created
            if (created.state != AudioRecord.STATE_INITIALIZED) {
                created.release()
                rec = null
                reply.failure(PluginFailure("StartFailed", "AudioRecord failed to initialize"))
                return
            }

            val devId = args.optString("deviceId", "")
            if (devId.isNotEmpty() && Build.VERSION.SDK_INT >= 23) {
                val am = PluginHost.context.getSystemService(Context.AUDIO_SERVICE) as AudioManager
                val target = am.getDevices(AudioManager.GET_DEVICES_INPUTS).firstOrNull { it.id.toString() == devId }
                if (target != null) {
                    created.preferredDevice = target
                }
            }

            val id = args.optString("id", "").ifEmpty { UUID.randomUUID().toString() }
            created.startRecording()
            if (created.recordingState != AudioRecord.RECORDSTATE_RECORDING) {
                created.release()
                rec = null
                reply.failure(PluginFailure("StartFailed", "AudioRecord did not enter RECORDSTATE_RECORDING"))
                return
            }

            synchronized(stateLock) {
                activeId = id
                recorder = created
                running.set(true)
            }
            rec = null // ownership transferred to active session

            val t = Thread({
                val buf = ByteArray(chunkBytes)
                var errMsg: String? = null
                try {
                    while (running.get() && activeId == id) {
                        val read = created.read(buf, 0, buf.size)
                        if (read > 0) {
                            val b64 = Base64.encodeToString(buf, 0, read, Base64.NO_WRAP)
                            PluginHost.emit("audiocapture", "samples", JSONObject()
                                .put("id", id)
                                .put("pcm16", b64))
                        } else if (read < 0) {
                            errMsg = "AudioRecord read error ($read)"
                            break
                        }
                    }
                } catch (e: Throwable) {
                    if (running.get()) {
                        errMsg = e.message ?: "AudioRecord exception"
                    }
                } finally {
                    if (running.get() && activeId == id) {
                        val payload = JSONObject().put("id", id)
                        if (errMsg != null) payload.put("error", errMsg)
                        PluginHost.emit("audiocapture", "ended", payload)
                        control.execute { stopLocked(id) }
                    }
                }
            }, "mygo-audiocapture")
            worker = t
            t.start()

            reply.success(JSONObject()
                .put("id", id)
                .put("sampleRate", rate)
                .put("channels", channels))
        } catch (e: Throwable) {
            try {
                rec?.stop()
            } catch (_: Throwable) {
            }
            try {
                rec?.release()
            } catch (_: Throwable) {
            }
            reply.failure(PluginFailure("StartFailed", e.message ?: "AudioRecord failed to start"))
        } finally {
            synchronized(stateLock) { starting = false }
        }
    }

    private fun stopLocked(id: String) {
        val rec: AudioRecord?
        val t: Thread?
        synchronized(stateLock) {
            if (id.isNotEmpty() && activeId != null && id != activeId) return
            running.set(false)
            activeId = null
            rec = recorder
            recorder = null
            t = worker
            worker = null
        }
        try {
            rec?.stop()
        } catch (_: Throwable) {
        }
        if (t != null && t !== Thread.currentThread()) {
            try {
                t.join()
            } catch (_: InterruptedException) {
                Thread.currentThread().interrupt()
            }
        }
        try {
            rec?.release()
        } catch (_: Throwable) {
        }
    }
}
