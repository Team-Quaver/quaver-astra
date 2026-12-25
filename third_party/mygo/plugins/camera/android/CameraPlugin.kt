package dev.mygo

import android.Manifest
import android.content.Context
import android.graphics.BitmapFactory
import android.os.SystemClock
import androidx.camera.core.CameraSelector
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.ImageCapture
import androidx.camera.core.ImageCaptureException
import androidx.camera.core.Preview
import androidx.camera.core.UseCase
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.view.PreviewView
import androidx.core.content.ContextCompat
import androidx.lifecycle.LifecycleOwner
import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.PlanarYUVLuminanceSource
import com.google.zxing.ReaderException
import com.google.zxing.common.HybridBinarizer
import com.google.zxing.multi.qrcode.QRCodeMultiReader
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors

class CameraPlugin : MyGoPlugin {
    private class Cam(val id: Long, val view: PreviewView) {
        val capture = ImageCapture.Builder().build()
        var useCases: Array<UseCase> = emptyArray()
        var bound = false
        var disposed = false
        var error = "the camera is not running"
        // The thread reading QR codes, while the app asks for them.
        var codes: ExecutorService? = null
        // When each code in view was last read: one is told as it comes into view.
        val seen = HashMap<String, Long>()
    }

    private val cams = HashMap<Long, Cam>()

    /**
     * The bounds of an image, as Go's (codes.go): read at most codeSide a side; refused past sideMax or pixelsMax,
     * or past wholeMax in a format decoded whole before it is sampled (as macOS and iOS decode it).
     */
    private val codeSide = 4096
    private val sideMax = 8 * codeSide
    private val pixelsMax = 256L shl 20
    private val wholeMax = 16L shl 20

    /** The thread ReadCodes's images are read on, one at a time: each holds its pixels while ZXing reads it. */
    private val codeReaders: ExecutorService by lazy { Executors.newSingleThreadExecutor { r -> Thread(r, "mygo-camera-codes") } }

    init {
        PluginHost.registerView("camera") { context, id, args ->
            val v = PreviewView(context)
            // A texture, for it to show under the surface that draws over it.
            v.implementationMode = PreviewView.ImplementationMode.COMPATIBLE
            val c = Cam(id, v)
            cams[id] = c
            start(c, args.optBoolean("front"), args.optBoolean("codes"))
            v
        }
    }

    private fun start(c: Cam, front: Boolean, codes: Boolean) {
        PluginHost.requestPermissions(arrayOf(Manifest.permission.CAMERA)) { granted ->
            if (c.disposed) {
                return@requestPermissions
            }
            if (!granted) {
                c.error = "the app may not use the camera"
                return@requestPermissions
            }
            val ctx = PluginHost.context
            val future = ProcessCameraProvider.getInstance(ctx)
            future.addListener({
                if (c.disposed) {
                    return@addListener
                }
                val owner = PluginHost.activity as? LifecycleOwner
                if (owner == null) {
                    c.error = "no window to show the camera in"
                    return@addListener
                }
                val preview = Preview.Builder().build().also { it.surfaceProvider = c.view.surfaceProvider }
                val which = if (front) CameraSelector.DEFAULT_FRONT_CAMERA else CameraSelector.DEFAULT_BACK_CAMERA
                val cases = mutableListOf<UseCase>(preview, c.capture)
                if (codes) cases += codeReader(c)
                c.useCases = cases.toTypedArray()
                runCatching {
                    future.get().bindToLifecycle(owner, which, *c.useCases)
                    c.bound = true
                }.onFailure {
                    c.error = it.toString()
                    android.util.Log.e("mygo", "camera: $it")
                }
            }, ContextCompat.getMainExecutor(ctx))
        }
    }

    /**
     * Reads the QR codes in the camera's frames, from their luminance, as they come: every code in a
     * frame, as iOS's metadata output reads them, not only the first one found.
     */
    private fun codeReader(c: Cam): ImageAnalysis {
        val analysis = ImageAnalysis.Builder().setBackpressureStrategy(ImageAnalysis.STRATEGY_KEEP_ONLY_LATEST).build()
        val reader = QRCodeMultiReader()
        val thread = Executors.newSingleThreadExecutor()
        c.codes = thread
        analysis.setAnalyzer(thread) { image ->
            image.use {
                // The first plane of YUV_420_888 is the luminance, rowStride bytes a row.
                val y = it.planes[0]
                val bytes = ByteArray(y.buffer.remaining()).also { b -> y.buffer.get(b) }
                val rows = (bytes.size + y.rowStride - 1) / y.rowStride
                val source = PlanarYUVLuminanceSource(bytes, y.rowStride, rows, 0, 0, it.width, it.height, false)
                val now = SystemClock.elapsedRealtime()
                // A code unread for a second has left the view.
                c.seen.values.removeAll { now - it > 1000 }
                val results = try {
                    reader.decodeMultiple(BinaryBitmap(HybridBinarizer(source)))
                } catch (e: ReaderException) {
                    emptyArray()
                } finally {
                    reader.reset()
                }
                for (r in results) {
                    val text = r.text ?: continue
                    if (c.seen.put(text, now) == null) {
                        PluginHost.emit("camera", "code", JSONObject().put("id", c.id).put("text", text))
                    }
                }
            }
        }
        return analysis
    }

    /** Reads the QR codes in an image's file, one image at a time off the UI thread. */
    private fun readCodes(args: JSONObject, reply: PluginReply) {
        val path = args.optString("path")
        codeReaders.execute {
            try {
                reply.success(JSONObject().put("codes", codesIn(path)))
            } catch (e: BadImage) {
                reply.failure(PluginFailure("BadImage", e.message ?: ""))
            } catch (e: Throwable) {
                // An answer for any failure, OutOfMemoryError too: Go waits for one.
                reply.failure(PluginFailure("Failed", e.toString()))
            }
        }
    }

    private class BadImage(message: String) : Exception(message)

    /** The texts of the QR codes in an image's file, dark on light, else light on dark. */
    private fun codesIn(path: String): JSONArray {
        val source = luminance(path)
        // With no character set hint, ZXing guesses a code that names none (ECI) as Vision does: UTF-8 where its
        // bytes are, else Shift_JIS or ISO-8859-1; a hint would force one (UTF-8 makes Latin-1 bytes U+FFFD).
        val hints = mapOf(DecodeHintType.TRY_HARDER to true)
        val reader = QRCodeMultiReader()
        var results = emptyArray<com.google.zxing.Result>()
        for (s in arrayOf(source, source.invert())) {
            results = try {
                reader.decodeMultiple(BinaryBitmap(HybridBinarizer(s)), hints)
            } catch (e: ReaderException) {
                emptyArray()
            } finally {
                reader.reset()
            }
            if (results.isNotEmpty()) break
        }
        val codes = JSONArray()
        // A text with U+FFFD is of bytes the guessed character set doesn't read: left out, as Vision leaves it.
        for (r in results) r.text?.takeIf { '\uFFFD' !in it }?.let { codes.put(it) }
        return codes
    }

    /**
     * The luminance of an image's file, decoded at most codeSide pixels a side, halved as BitmapFactory
     * samples, as Go's codeSide has it: a photo's 48 megapixels, or a small file that claims 20,000 pixels a
     * side, is never decoded whole; one past sideMax or pixelsMax is refused. Read a strip of rows at a time,
     * it costs a byte a pixel beside the bitmap.
     */
    /**
     * Whether a format is decoded smaller, as ImageIO does on macOS and iOS: JPEG, HEIF and a PNG but an
     * interlaced one (its IHDR's last byte, the file's 29th, says so). Another is refused past wholeMax on every
     * platform alike.
     */
    private fun decodedSmaller(path: String, mime: String?): Boolean = when (mime) {
        "image/jpeg", "image/heif", "image/heic" -> true
        "image/png" -> File(path).inputStream().use { val b = ByteArray(29); it.read(b) == 29 && b[28].toInt() == 0 }
        else -> false
    }

    private fun luminance(path: String): PlanarYUVLuminanceSource {
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeFile(path, bounds)
        if (bounds.outWidth <= 0 || bounds.outHeight <= 0) throw BadImage("not an image Android reads")
        // Past the bounds every row would still be inflated: refused, as on macOS and iOS.
        val pixels = bounds.outWidth.toLong() * bounds.outHeight
        if (maxOf(bounds.outWidth, bounds.outHeight) > sideMax || pixels > pixelsMax ||
            pixels > wholeMax && !decodedSmaller(path, bounds.outMimeType)) {
            throw BadImage("too large to read")
        }
        var sample = 1
        while (maxOf(bounds.outWidth, bounds.outHeight) / sample > codeSide) sample *= 2
        val bitmap = BitmapFactory.decodeFile(path, BitmapFactory.Options().apply { inSampleSize = sample })
            ?: throw BadImage("not an image Android reads")
        val w = bitmap.width
        val h = bitmap.height
        val lum = ByteArray(w * h)
        val rows = 64
        val strip = IntArray(w * rows)
        for (y in 0 until h step rows) {
            val n = minOf(rows, h - y)
            bitmap.getPixels(strip, 0, w, 0, y, w, n)
            for (i in 0 until w * n) {
                val p = strip[i]
                // ZXing's RGBLuminanceSource: (r + 2g + b) / 4.
                lum[y * w + i] = (((p shr 16 and 0xff) + (p shr 7 and 0x1fe) + (p and 0xff)) shr 2).toByte()
            }
        }
        bitmap.recycle()
        return PlanarYUVLuminanceSource(lum, w, h, 0, 0, w, h, false)
    }

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        if (method == "readCodes") {
            readCodes(args, reply)
            return
        }
        val id = args.optLong("id")
        val c = cams[id]
        if (c == null) {
            reply.failure(PluginFailure("NoView"))
            return
        }
        when (method) {
            "takePhoto" -> {
                if (!c.bound) {
                    reply.failure(PluginFailure("NoCamera", c.error))
                    return
                }
                val ctx = PluginHost.context
                val f = File(ctx.cacheDir, "${System.nanoTime()}.jpg")
                c.capture.takePicture(ImageCapture.OutputFileOptions.Builder(f).build(), ContextCompat.getMainExecutor(ctx),
                    object : ImageCapture.OnImageSavedCallback {
                        override fun onImageSaved(r: ImageCapture.OutputFileResults) = reply.success(JSONObject().put("path", f.absolutePath))
                        override fun onError(e: ImageCaptureException) = reply.failure(PluginFailure("Failed", e.toString()))
                    })
            }
            "dispose" -> {
                c.disposed = true
                c.bound = false
                cams.remove(id)
                if (c.useCases.isNotEmpty()) {
                    runCatching { ProcessCameraProvider.getInstance(PluginHost.context).get().unbind(*c.useCases) }
                }
                c.codes?.shutdown()
                reply.success(null)
            }
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }
}
