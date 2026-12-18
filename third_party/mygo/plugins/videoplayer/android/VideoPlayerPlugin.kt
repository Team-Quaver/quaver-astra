package dev.mygo

import android.content.Context
import android.graphics.SurfaceTexture
import android.media.MediaPlayer
import android.media.PlaybackParams
import android.net.Uri
import android.os.Handler
import android.os.Looper
import android.view.Surface
import android.view.TextureView
import org.json.JSONObject

private class PlayerView(context: Context, val id: Long, args: JSONObject) : TextureView(context), TextureView.SurfaceTextureListener {
    val player = MediaPlayer()
    var ready = false
    var ended = false
    var error = ""
    private var preparing = false
    // What was asked of it, which waits until it is ready.
    private var playing = args.optBoolean("autoPlay")
    private var rate = 1f
    private var playerRate = 1f
    private var seekTo = -1L
    private val ticks = Handler(Looper.getMainLooper())
    private val tick = object : Runnable {
        override fun run() {
            if (ready && player.isPlaying) send()
            ticks.postDelayed(this, 250)
        }
    }

    init {
        surfaceTextureListener = this
        player.isLooping = args.optBoolean("loop")
        if (args.optBoolean("muted")) player.setVolume(0f, 0f)
        val source = args.optString("source")
        try {
            if (source.contains("://")) player.setDataSource(context, Uri.parse(source)) else player.setDataSource(source)
        } catch (e: Exception) {
            error = e.toString()
        }
        player.setOnPreparedListener {
            ready = true
            if (seekTo >= 0) it.seekTo(seekTo, MediaPlayer.SEEK_CLOSEST)
            // A rate it cannot play at fails here with no call to answer.
            runCatching { update() }
            send()
        }
        player.setOnCompletionListener {
            ended = true
            playing = false
            send()
        }
        player.setOnSeekCompleteListener { send() }
        player.setOnVideoSizeChangedListener { _, _, _ ->
            fit()
            send()
        }
        addOnLayoutChangeListener { _, _, _, _, _, _, _, _, _ -> fit() }
        player.setOnErrorListener { _, what, extra ->
            // Asking a failed player how long its video is fails again, here.
            ready = false
            error = "MediaPlayer error $what/$extra"
            send()
            true
        }
        ticks.post(tick)
    }

    /** Shows the video whole in the view, keeping its shape: a texture fills the view. */
    private fun fit() {
        val vw = player.videoWidth.toFloat()
        val vh = player.videoHeight.toFloat()
        if (vw <= 0 || vh <= 0 || width == 0 || height == 0) return
        val k = minOf(width / vw, height / vh)
        val sx = vw * k / width
        val sy = vh * k / height
        val m = android.graphics.Matrix()
        m.setScale(sx, sy, width / 2f, height / 2f)
        setTransform(m)
    }

    fun play(on: Boolean) {
        playing = on
        if (on) ended = false
        update()
    }

    fun rate(r: Float) {
        rate = r
        update()
    }

    fun seek(ms: Long) {
        ended = false
        if (ready) player.seekTo(ms, MediaPlayer.SEEK_CLOSEST) else seekTo = ms
    }

    /** Has the player do what was asked of it, once it can. */
    private fun update() {
        if (!ready) return
        if (!playing || rate == 0f) {
            if (player.isPlaying) player.pause()
            return
        }
        if (!player.isPlaying) player.start()
        // Setting the rate of a player that stands still would start it.
        if (rate != playerRate) {
            player.playbackParams = PlaybackParams().setSpeed(rate)
            playerRate = rate
        }
    }

    fun send() {
        PluginHost.emit("videoplayer", "state", JSONObject().put("id", id).put("ready", ready).put("ended", ended)
            .put("playing", ready && player.isPlaying)
            .put("positionMs", if (ready) player.currentPosition else 0).put("durationMs", if (ready) player.duration else 0)
            .put("width", player.videoWidth).put("height", player.videoHeight).put("error", error))
    }

    fun dispose() {
        ticks.removeCallbacks(tick)
        player.release()
    }

    override fun onSurfaceTextureAvailable(t: SurfaceTexture, w: Int, h: Int) {
        player.setSurface(Surface(t))
        if (error.isEmpty() && !preparing) {
            preparing = true
            runCatching { player.prepareAsync() }.onFailure { error = it.toString() }
        }
        // A source it could not open failed before the app could hear of it.
        if (error.isNotEmpty()) send()
    }

    override fun onSurfaceTextureSizeChanged(t: SurfaceTexture, w: Int, h: Int) {}
    override fun onSurfaceTextureDestroyed(t: SurfaceTexture) = true
    override fun onSurfaceTextureUpdated(t: SurfaceTexture) {}
}

class VideoPlayerPlugin : MyGoPlugin {
    private val views = HashMap<Long, PlayerView>()

    init {
        PluginHost.registerView("videoplayer") { context, id, args ->
            PlayerView(context, id, args).also { views[id] = it }
        }
    }

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        val v = views[args.optLong("id")]
        if (v == null) {
            reply.failure(PluginFailure("NoView"))
            return
        }
        when (method) {
            "play" -> {
                v.play(true)
                v.send()
            }
            "pause" -> {
                v.play(false)
                v.send()
            }
            "seek" -> v.seek(args.optLong("ms"))
            "volume" -> v.player.setVolume(args.optDouble("volume", 1.0).toFloat(), args.optDouble("volume", 1.0).toFloat())
            "rate" -> v.rate(args.optDouble("rate", 1.0).toFloat())
            "dispose" -> {
                v.dispose()
                views.remove(args.optLong("id"))
            }
            else -> {
                reply.failure(PluginFailure("NoMethod", method))
                return
            }
        }
        reply.success(null)
    }
}
