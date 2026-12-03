package dev.mygo

import android.Manifest
import android.content.Context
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
import com.google.zxing.PlanarYUVLuminanceSource
import com.google.zxing.ReaderException
import com.google.zxing.common.HybridBinarizer
import com.google.zxing.multi.qrcode.QRCodeMultiReader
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

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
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
