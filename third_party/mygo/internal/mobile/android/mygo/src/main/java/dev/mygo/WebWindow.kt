// Windows showing web pages, in Android's WebView.

package dev.mygo

import android.Manifest
import android.app.Activity
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.Canvas
import android.net.Uri
import android.os.Handler
import android.os.Looper
import android.os.Message
import android.view.InputDevice
import android.view.MotionEvent
import android.view.View
import android.view.ViewConfiguration
import android.view.ViewGroup
import android.webkit.JavascriptInterface
import android.webkit.PermissionRequest
import android.webkit.RenderProcessGoneDetail
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import androidx.webkit.ScriptHandler
import androidx.webkit.WebMessageCompat
import androidx.webkit.WebViewCompat
import androidx.webkit.WebViewFeature
import java.io.ByteArrayOutputStream
import java.io.InputStream
import java.util.concurrent.CompletableFuture
import java.util.concurrent.CountDownLatch
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicLong

class WebWindow(context: Context, c: CreateWindowCall) : HostWindow(context, c.id) {
    private val scrollToContainer = c.scrollToContainer && c.parent != 0L
    private val frame: FrameLayout = object : FrameLayout(context) {
        private val slop = ViewConfiguration.get(context).scaledTouchSlop.toFloat()
        private val longPressMs = ViewConfiguration.getLongPressTimeout().toLong()
        private var forwarding = false
        private var rejected = false
        private var downSent = false
        private var downX = 0f
        private var downY = 0f
        private var downTime = 0L

        private fun cancelHolder(e: MotionEvent) {
            if (!downSent) return
            downSent = false
            val cancel = MotionEvent.obtain(e)
            cancel.action = MotionEvent.ACTION_CANCEL
            holder?.forwardTouch(cancel, this)
            cancel.recycle()
        }

        override fun dispatchTouchEvent(e: MotionEvent): Boolean {
            if (!scrollToContainer || holder == null) return super.dispatchTouchEvent(e)
            when (e.actionMasked) {
                MotionEvent.ACTION_DOWN -> {
                    forwarding = false
                    rejected = false
                    downX = e.x
                    downY = e.y
                    downTime = e.eventTime
                    downSent = true
                    holder?.forwardTouch(e, this)
                    return super.dispatchTouchEvent(e)
                }
                MotionEvent.ACTION_POINTER_DOWN -> {
                    cancelHolder(e)
                    forwarding = false
                    rejected = true
                    return super.dispatchTouchEvent(e)
                }
                MotionEvent.ACTION_MOVE -> {
                    if (forwarding) {
                        holder?.forwardTouch(e, this)
                        return true
                    }
                    if (!rejected && downSent) {
                        if (e.eventTime - downTime > longPressMs) {
                            cancelHolder(e)
                            rejected = true
                            return super.dispatchTouchEvent(e)
                        }
                        val adx = kotlin.math.abs(e.x - downX)
                        val ady = kotlin.math.abs(e.y - downY)
                        if (adx >= slop || ady >= slop) {
                            if (adx > ady * 1.15f) {
                                cancelHolder(e)
                                rejected = true
                                return super.dispatchTouchEvent(e)
                            }
                            forwarding = true
                            val cancel = MotionEvent.obtain(e)
                            cancel.action = MotionEvent.ACTION_CANCEL
                            super.dispatchTouchEvent(cancel)
                            cancel.recycle()
                            holder?.forwardTouch(e, this)
                            return true
                        }
                    }
                    return super.dispatchTouchEvent(e)
                }
                MotionEvent.ACTION_UP -> {
                    if (forwarding && downSent) {
                        downSent = false
                        forwarding = false
                        holder?.forwardTouch(e, this)
                        return true
                    }
                    cancelHolder(e)
                    return super.dispatchTouchEvent(e)
                }
                MotionEvent.ACTION_CANCEL -> {
                    cancelHolder(e)
                    forwarding = false
                    rejected = false
                    return super.dispatchTouchEvent(e)
                }
            }
            return super.dispatchTouchEvent(e)
        }
    }
    override val view: View get() = frame
    val web = WebView(context)
    /** Whether the page slows down while it can't be seen: not with ThrottlingOff. */
    val throttles = !c.noBackgroundThrottling
    private val schemes = c.schemes.toSet()
    private var scripts = ArrayList<ScriptHandler>()
    private var defaultUA = ""
    private var suffix = c.userAgentSuffix
    private val ui = Handler(Looper.getMainLooper())
    /** Whether the web view showed a page, which it keeps in a new Activity. */
    var pageShown = false
        private set

    init {
        val s = web.settings
        s.javaScriptEnabled = true
        s.domStorageEnabled = true
        s.databaseEnabled = true
        s.useWideViewPort = true
        s.loadWithOverviewMode = true
        s.mediaPlaybackRequiresUserGesture = !c.autoplay
        s.setSupportMultipleWindows(true)
        s.javaScriptCanOpenWindowsAutomatically = true
        s.setSupportZoom(c.pinchZoom)
        s.builtInZoomControls = c.pinchZoom
        s.displayZoomControls = false
        defaultUA = s.userAgentString
        setUserAgent(c.userAgent)
        WebView.setWebContentsDebuggingEnabled(c.inspectable)
        addBridge()
        web.webViewClient = Client()
        web.webChromeClient = Chrome()
        setScripts(c.scripts, c.scriptFlags)
        // Only the app's own pages post bodies to its schemes: other sites keep the browser's own fetch and
        // XMLHttpRequest, which some, as Google's sign-in, refuse to run without.
        val origins = Schemes.origins(schemes)
        if (origins.isNotEmpty() && WebViewFeature.isFeatureSupported(WebViewFeature.DOCUMENT_START_SCRIPT)) {
            WebViewCompat.addDocumentStartJavaScript(web, Schemes.bodyScript, origins)
        }
        // The web view's own background, which the bars around it take,
        // until the app gives one.
        val dark = context.resources.configuration.uiMode and android.content.res.Configuration.UI_MODE_NIGHT_MASK ==
            android.content.res.Configuration.UI_MODE_NIGHT_YES
        fill = if (dark) 0xFF121212.toInt() else android.graphics.Color.WHITE
        frame.addView(web, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT))
        if (scrollToContainer) {
            web.isVerticalScrollBarEnabled = false
            web.overScrollMode = View.OVER_SCROLL_NEVER
            web.setOnGenericMotionListener { v, e ->
                if (e.isFromSource(InputDevice.SOURCE_CLASS_POINTER) && e.actionMasked == MotionEvent.ACTION_SCROLL) {
                    holder?.forwardScroll(e, v) == true
                } else {
                    false
                }
            }
        }
    }

    /** Lays the page out inside the system's bars and above the keyboard. */
    override fun insetsChanged() {
        val c = covered()
        val lp = web.layoutParams as FrameLayout.LayoutParams
        if (lp.leftMargin != c[1] || lp.topMargin != c[0] || lp.rightMargin != c[3] || lp.bottomMargin != maxOf(c[2], c[4])) {
            lp.setMargins(c[1], c[0], c[3], maxOf(c[2], c[4]))
            web.layoutParams = lp
        }
        reportSize()
    }

    override fun setBackground(argb: Int) {
        frame.setBackgroundColor(argb)
        web.setBackgroundColor(argb)
    }

    fun setUserAgent(ua: String) {
        var v = ua.ifEmpty { defaultUA }
        if (suffix.isNotEmpty()) v += " $suffix"
        web.settings.userAgentString = v
    }

    fun setScripts(sources: List<String>, flags: List<String>) {
        for (h in scripts) h.remove()
        scripts = ArrayList()
        if (!WebViewFeature.isFeatureSupported(WebViewFeature.DOCUMENT_START_SCRIPT)) return
        for ((i, src) in sources.withIndex()) {
            val f = flags.getOrElse(i) { "" }
            var js = src
            if (f.contains('e')) js = "document.readyState==='loading'?document.addEventListener('DOMContentLoaded',function(){$js},{once:true}):(function(){$js})();"
            if (!f.contains('a')) js = "if(window===window.top){$js}"
            scripts.add(WebViewCompat.addDocumentStartJavaScript(web, js, setOf("*")))
        }
    }

    /** Whether the page is paused, as the surface holding it hides it. */
    var paused = false
        set(on) {
            if (on == field) return
            field = on
            if (on) web.onPause() else web.onResume()
        }

    /**
     * The page moved to a new Activity, where at times it would stay blank
     * until it was touched: paused and resumed at once, it draws again.
     */
    fun activityChanged() {
        if (paused) return
        web.onPause()
        web.onResume()
    }

    fun load(url: String) {
        web.loadUrl(url)
    }

    fun loadHTML(html: String, base: String) {
        web.loadDataWithBaseURL(base.ifEmpty { null }, html, "text/html", "utf-8", null)
    }

    // The body is compiled as part of the script evaluateJavascript runs, which the page's Content Security
    // Policy does not govern; an AsyncFunction made from a string in the page is eval, which a policy without
    // 'unsafe-eval' refuses. Its function sits at the top level of the script: the code sees the page's globals
    // and none of the names in here. A script that does not compile runs nothing and answers null. Once the body
    // has started the script answers 1 whatever the page made of then and mygoAndroid, so that a compile error,
    // after which Eval runs the code again as statements, is never reported for code that ran.
    fun callAsync(req: Long, body: String) {
        val js = "(function(p,r){try{p.then(function(v){mygoAndroid.postMessage('\\u0000r'+r+'v'+String(v))}," +
            "function(e){mygoAndroid.postMessage('\\u0000r'+r+'e'+String(e&&e.message||e))})}" +
            "catch(e){try{mygoAndroid.postMessage('\\u0000r'+r+'e'+String(e&&e.message||e))}catch(e){}}return 1})" +
            "((async function(){\n$body\n})(),$req)"
        web.evaluateJavascript(js) { v ->
            if (v != "1") Go.send(Event.asyncResult(req, "", "SyntaxError: the script does not compile"))
        }
    }

    fun capture(req: Long) {
        if (web.width == 0 || web.height == 0) {
            Go.send(Event.captured(req, ByteArray(0), "mygo: the page shows nothing"))
            return
        }
        val bmp = Bitmap.createBitmap(web.width, web.height, Bitmap.Config.ARGB_8888)
        web.draw(Canvas(bmp))
        val out = ByteArrayOutputStream()
        bmp.compress(Bitmap.CompressFormat.PNG, 100, out)
        bmp.recycle()
        Go.send(Event.captured(req, out.toByteArray(), ""))
    }

    override fun close() {
        web.stopLoading()
        web.removeJavascriptInterface("mygoAndroid")
        web.destroy()
    }

    private fun reportState() {
        Go.send(Event.pageState(id, web.url ?: "", web.title ?: "", web.progress < 100, web.canGoBack(), web.canGoForward()))
        HostImpl.updateBack()
    }

    /** Whether url is one of the app's schemes, served at https://<scheme>.localhost. */
    private fun appHost(url: Uri): Boolean = Schemes.appHost(url.scheme, url.host, schemes)

    /**
     * window.mygoAndroid, in every page, as the other platforms give the runtime every page. A web message
     * listener tells which frame and origin posted: only the main frame talks to Go, as only it does on Apple's
     * platforms, and only the app's own pages put bodies aside. A web view without one gets a JavaScript
     * interface, which tells neither.
     */
    private fun addBridge() {
        if (!WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_LISTENER)) {
            web.addJavascriptInterface(Bridge(), "mygoAndroid")
            return
        }
        WebViewCompat.addWebMessageListener(web, "mygoAndroid", setOf("*")) { _, m, origin, mainFrame, _ ->
            if (m.type == WebMessageCompat.TYPE_STRING) posted(m.data ?: "", mainFrame, appHost(origin))
        }
    }

    private inner class Bridge {
        @JavascriptInterface
        fun postMessage(text: String) = posted(text, mainFrame = true, app = true)
    }

    private fun posted(text: String, mainFrame: Boolean, app: Boolean) {
        when (val p = Posted.of(text, mainFrame, app)) {
            is Posted.Message -> Go.send(Event.message(id, p.text))
            is Posted.AsyncResult -> Go.send(Event.asyncResult(p.req, p.result, p.error))
            is Posted.Body -> Schemes.putBody(p.id, p.base64)
            null -> {}
        }
    }

    private inner class Client : WebViewClient() {
        override fun shouldOverrideUrlLoading(view: WebView, r: WebResourceRequest): Boolean {
            val url = r.url
            val scheme = url.scheme?.lowercase()
            if (scheme != "http" && scheme != "https" && scheme != "about" && scheme != "data" && scheme != "blob" && scheme != "javascript") {
                // mailto:, tel:, other apps' links.
                try {
                    (HostImpl.activity ?: context).startActivity(Intent(Intent.ACTION_VIEW, url))
                } catch (_: Exception) {
                }
                return true
            }
            if (!r.isForMainFrame) return false
            val reply = Go.ask(Event.willNavigate(id, url.toString(), true, r.hasGesture(), r.isRedirect, false))
            return reply != null && !WillNavigateReply(reply).allow
        }

        // Android's web view starts a page as it commits it: the page's
        // scripts run after, and the core trusts them by the committed URL.
        override fun onPageStarted(view: WebView, url: String, favicon: Bitmap?) {
            Go.send(Event.navigationStarted(id, url))
            Go.send(Event.navigationCommitted(id, url))
            reportState()
        }

        override fun onPageCommitVisible(view: WebView, url: String) {
            pageShown = true
            HostImpl.drew = true
        }

        override fun onPageFinished(view: WebView, url: String) {
            reportState()
            Go.send(Event.loadFinished(id))
        }

        override fun doUpdateVisitedHistory(view: WebView, url: String, isReload: Boolean) = reportState()

        override fun onReceivedError(view: WebView, r: WebResourceRequest, e: WebResourceError) {
            if (r.isForMainFrame) Go.send(Event.loadFailed(id, r.url.toString(), e.errorCode.toLong(), e.description.toString()))
        }

        override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
            Go.send(Event.processGone(id, if (detail.didCrash()) "crashed" else "killed"))
            return true
        }

        override fun shouldInterceptRequest(view: WebView, r: WebResourceRequest): WebResourceResponse? {
            if (!appHost(r.url)) return null
            return Schemes.request(id, r)
        }
    }

    private inner class Chrome : WebChromeClient() {
        override fun onReceivedTitle(view: WebView, title: String?) = reportState()

        // The page's console, in the app's log, as the inspector shows it.
        override fun onConsoleMessage(m: android.webkit.ConsoleMessage): Boolean {
            val level = when (m.messageLevel()) {
                android.webkit.ConsoleMessage.MessageLevel.ERROR -> android.util.Log.ERROR
                android.webkit.ConsoleMessage.MessageLevel.WARNING -> android.util.Log.WARN
                else -> android.util.Log.INFO
            }
            android.util.Log.println(level, "mygo", "console: ${m.message()} (${m.sourceId()}:${m.lineNumber()})")
            return true
        }

        override fun onCreateWindow(view: WebView, dialog: Boolean, gesture: Boolean, msg: Message): Boolean {
            // The page's new window: its URL comes with the first load of a
            // web view made for it, which the app's window then takes.
            val probe = WebView(view.context)
            probe.webViewClient = object : WebViewClient() {
                override fun shouldOverrideUrlLoading(v: WebView, r: WebResourceRequest): Boolean {
                    val url = r.url.toString()
                    val reply = Go.ask(Event.newWindow(id, url, gesture))
                    if (reply == null || !NewWindowReply(reply).handled) {
                        if (gesture) try {
                            (HostImpl.activity ?: context).startActivity(Intent(Intent.ACTION_VIEW, r.url))
                        } catch (_: Exception) {
                        }
                    }
                    v.destroy()
                    return true
                }
            }
            (msg.obj as WebView.WebViewTransport).webView = probe
            msg.sendToTarget()
            return true
        }

        override fun onCloseWindow(window: WebView) {
            Go.send(Event.closedByPage(id))
        }

        override fun onPermissionRequest(request: PermissionRequest) {
            val kinds = request.resources.mapNotNull {
                when (it) {
                    PermissionRequest.RESOURCE_VIDEO_CAPTURE -> "camera"
                    PermissionRequest.RESOURCE_AUDIO_CAPTURE -> "microphone"
                    else -> null
                }
            }
            val reply = Go.ask(Event.permissionRequested(id, kinds, request.origin.toString()))
            if (reply == null || !PermissionRequestedReply(reply).allow) {
                request.deny()
                return
            }
            // The system's permissions too, which the app's manifest declares.
            val need = kinds.map { if (it == "camera") Manifest.permission.CAMERA else Manifest.permission.RECORD_AUDIO }
                .filter { context.checkSelfPermission(it) != PackageManager.PERMISSION_GRANTED }
            val a = HostImpl.activity
            if (need.isEmpty() || a == null) {
                if (need.isEmpty()) request.grant(request.resources) else request.deny()
                return
            }
            pendingPermission = request
            a.requestPermissions(need.toTypedArray(), ASK_MEDIA)
        }

        // navigator.geolocation: the app's handler says, then the system's
        // permission, which the app's manifest declares.
        override fun onGeolocationPermissionsShowPrompt(origin: String, callback: android.webkit.GeolocationPermissions.Callback) {
            val reply = Go.ask(Event.permissionRequested(id, listOf("geolocation"), origin))
            if (reply == null || !PermissionRequestedReply(reply).allow) {
                callback.invoke(origin, false, false)
                return
            }
            PluginHost.requestPermissions(arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION)) {
                callback.invoke(origin, it, false)
            }
        }

        override fun onShowFileChooser(view: WebView, callback: ValueCallback<Array<Uri>>, params: FileChooserParams): Boolean {
            val a = HostImpl.activity ?: return false
            fileCallback?.onReceiveValue(null)
            fileCallback = callback
            return try {
                @Suppress("DEPRECATION")
                a.startActivityForResult(params.createIntent().putExtra(Intent.EXTRA_ALLOW_MULTIPLE, params.mode == FileChooserParams.MODE_OPEN_MULTIPLE), CHOOSE_FILE)
                true
            } catch (e: Exception) {
                fileCallback = null
                false
            }
        }
    }

    companion object {
        private const val CHOOSE_FILE = 0x6d7b
        private const val ASK_MEDIA = 0x6d7c
        private var fileCallback: ValueCallback<Array<Uri>>? = null
        private var pendingPermission: PermissionRequest? = null

        fun activityResult(requestCode: Int, resultCode: Int, data: Intent?) {
            if (requestCode != CHOOSE_FILE) return
            val picked = fileChooserResult(
                resultCode,
                clipUris = {
                    val clip = data?.clipData
                    if (clip == null) emptyList() else List(clip.itemCount) { clip.getItemAt(it).uri }
                },
                parseResult = { WebChromeClient.FileChooserParams.parseResult(resultCode, data) },
            )
            fileCallback?.onReceiveValue(picked)
            fileCallback = null
        }

        fun permissionsResult(requestCode: Int, results: IntArray) {
            if (requestCode != ASK_MEDIA) return
            val r = pendingPermission ?: return
            pendingPermission = null
            if (results.isNotEmpty() && results.all { it == PackageManager.PERMISSION_GRANTED }) r.grant(r.resources) else r.deny()
        }
    }
}

/**
 * Resolves the URIs picked for a web page's <input type="file">.
 * WebChromeClient.FileChooserParams.parseResult reads only Intent.data,
 * dropping results a picker returns in clipData (multiple files, or even a
 * single file from pickers such as Samsung's My Files).
 */
internal inline fun <reified T> fileChooserResult(
    resultCode: Int,
    clipUris: () -> List<T?>,
    parseResult: () -> Array<T>?,
): Array<T>? {
    if (resultCode == Activity.RESULT_OK) {
        val picked = clipUris().filterNotNull()
        if (picked.isNotEmpty()) return picked.toTypedArray()
    }
    return parseResult()
}

/**
 * What a page posts to mygoAndroid: the runtime's messages, and after a NUL the host's own, an Eval's result
 * ("\u0000r<req>v<value>" or "\u0000r<req>e<error>") and a request's body ("\u0000b<id>:<base64>"). [of] drops
 * what the frame that posted may not say.
 */
internal sealed class Posted {
    class Message(val text: String) : Posted()
    class AsyncResult(val req: Long, val result: String, val error: String) : Posted()
    class Body(val id: String, val base64: String) : Posted()

    companion object {
        /** Parses text, which a page's main frame or another frame posted, from one of the app's origins or not. */
        fun of(text: String, mainFrame: Boolean, app: Boolean): Posted? {
            if (!text.startsWith('\u0000')) return if (mainFrame) Message(text) else null
            if (text.startsWith("\u0000r")) {
                // Evaluated in the main frame, which alone answers.
                if (!mainFrame) return null
                val k = text.indexOfAny(charArrayOf('v', 'e'), 2)
                val req = if (k < 0) null else text.substring(2, k).toLongOrNull()
                if (req == null) return null
                val v = text.substring(k + 1)
                // Only the callback of evaluateJavascript, which the page cannot call, says that a script does not
                // compile: an error the page reports never starts with SyntaxError, which has Eval run the code again.
                return if (text[k] == 'v') AsyncResult(req, v, "")
                else AsyncResult(req, "", if (v.startsWith("SyntaxError")) "Uncaught $v" else v)
            }
            if (text.startsWith("\u0000b") && app) {
                val k = text.indexOf(':', 2)
                if (k > 2) return Body(text.substring(2, k), text.substring(k + 1))
            }
            return null
        }
    }
}

/**
 * The app's schemes: Android's web view loads none of its own, so they
 * are served at https://<scheme>.localhost, whose requests go to Go
 * (shouldInterceptRequest, on a thread of the web view's), which answers
 * with SchemeRespond, SchemeData and SchemeFinish. Android gives no body
 * of a request: fetch and XMLHttpRequest put theirs aside (bodyScript).
 */
object Schemes {
    private val next = AtomicLong()
    private val pending = java.util.concurrent.ConcurrentHashMap<Long, Pending>()
    private val bodies = java.util.concurrent.ConcurrentHashMap<String, CompletableFuture<String>>()
    private const val BODY_HEADER = "X-MyGo-Body"

    /** Whether scheme://host is a page of the app's schemes, served at https://<scheme>.localhost and its hosts. */
    fun appHost(scheme: String?, host: String?, schemes: Set<String>): Boolean {
        if (scheme != "https" || host == null || !host.endsWith(".localhost")) return false
        val rest = host.removeSuffix(".localhost")
        return schemes.any { rest == it || rest.endsWith(".$it") }
    }

    /** The origin rules of the app's pages, of the schemes that name hosts, as androidx.webkit takes them. */
    fun origins(schemes: Set<String>): Set<String> =
        schemes.filter { Regex("[a-z0-9]([a-z0-9-]*[a-z0-9])?(\\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*").matches(it) }
            .flatMapTo(HashSet()) { listOf("https://$it.localhost", "https://*.$it.localhost") }

    /** The body a page puts aside under id, which a web message listener can bring after the request it is for. */
    fun bodyOf(id: String): CompletableFuture<String> = bodies.computeIfAbsent(id) { CompletableFuture() }

    fun putBody(id: String, base64: String) {
        if (bodies.size > 64) bodies.values.removeIf { it.isDone } // bodies of requests that never came
        bodyOf(id).complete(base64)
    }

    /**
     * Puts the bodies of fetch's and XMLHttpRequest's requests to the app's
     * schemes (https URLs of the hosts under localhost) aside through putBody, and has the
     * requests name them in a header, which request takes them back by.
     */
    val bodyScript = """
(() => {
  if (!window.mygoAndroid || window.__mygoBodies) return;
  window.__mygoBodies = true;
  const app = (u) => { try { const x = new URL(u, location.href); return x.protocol === 'https:' && x.hostname.endsWith('.localhost'); } catch (e) { return false; } };
  const put = (buf) => {
    const b = new Uint8Array(buf);
    let s = '';
    for (let i = 0; i < b.length; i += 0x8000) s += String.fromCharCode.apply(null, b.subarray(i, i + 0x8000));
    const id = Date.now().toString(36) + Math.random().toString(36).slice(2);
    window.mygoAndroid.postMessage('\u0000b' + id + ':' + btoa(s));
    return id;
  };
  const fetch0 = window.fetch;
  window.fetch = async function (input, init) {
    const req = new Request(input, init);
    if (!app(req.url) || req.method === 'GET' || req.method === 'HEAD' || req.body === null) return fetch0.call(this, input, init);
    const headers = new Headers(req.headers);
    headers.set('$BODY_HEADER', put(await req.arrayBuffer()));
    return fetch0.call(this, req.url, { method: req.method, headers, credentials: req.credentials, cache: req.cache,
      redirect: req.redirect, referrer: req.referrer, signal: req.signal, mode: req.mode });
  };
  const open0 = XMLHttpRequest.prototype.open, send0 = XMLHttpRequest.prototype.send;
  XMLHttpRequest.prototype.open = function (method, url, async) {
    this.__mygo = { method: String(method).toUpperCase(), url: String(url), async: async !== false };
    return open0.apply(this, arguments);
  };
  XMLHttpRequest.prototype.send = function (body) {
    const m = this.__mygo;
    if (!m || !m.async || body == null || m.method === 'GET' || m.method === 'HEAD' || !app(m.url)) return send0.call(this, body);
    const r = new Response(body), type = r.headers.get('content-type');
    r.arrayBuffer().then((buf) => {
      if (type) try { this.setRequestHeader('Content-Type', type); } catch (e) {}
      this.setRequestHeader('$BODY_HEADER', put(buf));
      send0.call(this);
    });
  };
})();
"""

    private class Pending {
        val responded = CountDownLatch(1)
        var status = 200
        var header = HashMap<String, String>()
        val body = BodyStream()
    }

    fun request(window: Long, r: WebResourceRequest): WebResourceResponse {
        val req = next.incrementAndGet()
        val p = Pending()
        pending[req] = p
        val header = ArrayList<String>()
        var body: ByteArray? = null
        for ((k, v) in r.requestHeaders) {
            if (k.equals(BODY_HEADER, true)) {
                body = try {
                    android.util.Base64.decode(bodyOf(v).get(60, TimeUnit.SECONDS), android.util.Base64.NO_WRAP)
                } catch (_: Exception) {
                    null
                } finally {
                    bodies.remove(v)
                }
                continue
            }
            header.add(k)
            header.add(v)
        }
        Go.send(Event.schemeRequest(window, req, r.method, r.url.toString(), header, body ?: ByteArray(0), body != null))
        if (!p.responded.await(60, TimeUnit.SECONDS)) {
            pending.remove(req)
            Go.send(Event.schemeCancel(req))
            return WebResourceResponse("text/plain", "utf-8", 504, "Gateway Timeout", emptyMap(), "".byteInputStream())
        }
        val type = p.header.entries.firstOrNull { it.key.equals("Content-Type", true) }?.value ?: "application/octet-stream"
        val mime = type.substringBefore(';').trim()
        val charset = Regex("charset=([^;]+)", RegexOption.IGNORE_CASE).find(type)?.groupValues?.get(1)?.trim()
        // A WebResourceResponse takes no redirect.
        val status = if (p.status in 300..399) 200 else p.status
        // The web view answers a Range itself, skipping the body to the range's first byte: a partial body
        // Go gave (206, as http.ServeContent's) already starts there, so those bytes are skipped for free.
        if (status == 206) {
            val range = p.header.entries.firstOrNull { it.key.equals("Content-Range", true) }?.value
            Regex("""^\s*bytes\s+(\d+)-""", RegexOption.IGNORE_CASE).find(range ?: "")?.let {
                p.body.before = it.groupValues[1].toLongOrNull() ?: 0
            }
        }
        return WebResourceResponse(mime, charset, status, reason(status), p.header, p.body)
    }

    private fun reason(status: Int) = when (status) {
        200 -> "OK"; 204 -> "No Content"; 206 -> "Partial Content"; 304 -> "Not Modified"
        400 -> "Bad Request"; 403 -> "Forbidden"; 404 -> "Not Found"; 500 -> "Internal Server Error"
        else -> "Status $status"
    }

    fun respond(c: SchemeRespondCall) {
        val p = pending[c.req] ?: return
        p.status = c.status.toInt()
        var i = 0
        while (i + 1 < c.header.size) {
            val k = c.header[i]
            p.header[k] = p.header[k]?.let { it + ", " + c.header[i + 1] } ?: c.header[i + 1]
            i += 2
        }
        p.responded.countDown()
    }

    fun data(req: Long, data: ByteArray) {
        pending[req]?.body?.queue?.put(data)
    }

    fun finish(req: Long, error: String?) {
        val p = pending.remove(req) ?: return
        if (p.responded.count > 0) {
            p.status = 500
            p.responded.countDown()
        }
        p.body.queue.put(ByteArray(0))
    }

    /** The body of a response, as Go writes it; an empty piece ends it. */
    private class BodyStream : InputStream() {
        val queue = LinkedBlockingQueue<ByteArray>()
        private var cur = ByteArray(0)
        private var at = 0
        private var done = false

        /** The bytes of the resource before the body (a partial one's), which skip passes without reading. */
        @Volatile
        var before = 0L

        override fun skip(n: Long): Long {
            if (n <= 0) return 0
            if (before > 0) {
                val k = minOf(n, before)
                before -= k
                return k
            }
            return super.skip(n)
        }

        private fun fill(): Boolean {
            while (at >= cur.size) {
                if (done) return false
                cur = queue.take()
                at = 0
                if (cur.isEmpty()) {
                    done = true
                    return false
                }
            }
            return true
        }

        override fun read(): Int = if (fill()) cur[at++].toInt() and 0xff else -1

        override fun read(b: ByteArray, off: Int, len: Int): Int {
            if (len == 0) return 0
            if (!fill()) return -1
            val n = minOf(len, cur.size - at)
            System.arraycopy(cur, at, b, off, n)
            at += n
            return n
        }
    }
}
