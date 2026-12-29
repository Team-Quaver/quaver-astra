// The calls Go makes of the host (HostCalls), on the UI thread.

package dev.mygo

import android.Manifest
import android.app.Activity
import android.app.AlertDialog
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.UiModeManager
import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.MutableContextWrapper
import android.content.pm.ActivityInfo
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.graphics.BitmapFactory
import android.graphics.Color
import android.hardware.input.InputManager
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.Uri
import android.os.BatteryManager
import android.os.Build
import android.os.PowerManager
import android.provider.DocumentsContract
import android.provider.OpenableColumns
import android.provider.Settings
import android.system.Os
import android.text.format.DateFormat
import android.util.Log
import android.view.HapticFeedbackConstants
import android.view.View
import android.view.ViewConfiguration
import android.view.accessibility.AccessibilityManager
import android.webkit.MimeTypeMap
import android.widget.FrameLayout
import android.widget.TextView
import androidx.core.content.FileProvider
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsControllerCompat
import androidx.core.view.WindowInsetsCompat
import java.io.File
import java.io.IOException
import java.util.Calendar
import java.util.Locale

object HostImpl : HostCalls {
    /** The Activity showing the app, null while none does. */
    var activity: Activity? = null
        private set
    lateinit var app: Context
        private set

    /** The context of the views, which follows the Activity. */
    private lateinit var context: MutableContextWrapper
    lateinit var root: FrameLayout
        private set
    val windows = HashMap<Long, HostWindow>()
    private var started = false
    /** Whether Android made the Activity again after ending the process. */
    var restoring = false

    // What covers the screen's edges, in pixels: the system's bars and
    // the cutout, and the keyboard.
    var bars = androidx.core.graphics.Insets.NONE
        private set
    var ime = androidx.core.graphics.Insets.NONE
        private set

    private const val ASK_NOTIFICATIONS = 0x6d7a
    private var pendingNotes = ArrayList<NotifyCall>()

    /** Readies what outlives Activities, from the first thing to start the process. */
    private fun prepare(c: Context) {
        if (::app.isInitialized) return
        run {
            app = c.applicationContext
            context = MutableContextWrapper(c)
            root = FrameLayout(context)
            ViewCompat.setOnApplyWindowInsetsListener(root) { _, insets ->
                bars = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout())
                ime = insets.getInsets(WindowInsetsCompat.Type.ime())
                Navigation.insetsChanged()
                insets
            }
            root.addOnLayoutChangeListener { _, l, t, r, b, ol, ot, or, ob ->
                if (r - l != or - ol || b - t != ob - ot) for (w in windows.values) w.reportSize()
            }
        }
    }

    fun attach(a: Activity) {
        activity = a
        prepare(a)
        context.baseContext = a
        (root.parent as? android.view.ViewGroup)?.removeView(root)
        root.setBackgroundColor(themeColor(android.R.attr.colorBackground))
        a.setContentView(root)
        ViewCompat.requestApplyInsets(root)
        Navigation.attachActivity(a)
        for (w in windows.values) (w as? WebWindow)?.activityChanged()
    }

    fun detach(a: Activity) {
        if (activity === a) {
            Navigation.detachActivity()
            // Unanswered, a message box would keep the app waiting for ever.
            for (d in boxes.toList()) d.cancel()
            activity = null
        }
    }

    /** Starts Go with no window to show, for what runs in the background. */
    fun startHeadless(c: Context) {
        if (started) return
        DevLibrary.find(c)
        prepare(c)
        startGo(c, null)
    }

    /** Starts Go once per process, with the environment a launch passes (mygo dev). */
    fun startGo(a: Context, intent: Intent?) {
        if (started) return
        started = true
        // The system keeps the night mode an app set from Android 12 on,
        // past its process and a reboot, but Go starts following the
        // system, as below 12 and elsewhere: Run applies what the app
        // sets before it.
        if (Build.VERSION.SDK_INT >= 31) {
            (app.getSystemService(Context.UI_MODE_SERVICE) as UiModeManager).setApplicationNightMode(UiModeManager.MODE_NIGHT_AUTO)
        }
        // The settings Theme reads that are no configuration: the long
        // press's delay and the animations' scale.
        val settings = object : android.database.ContentObserver(android.os.Handler(android.os.Looper.getMainLooper())) {
            override fun onChange(selfChange: Boolean) { Go.send(Event.themeChanged()) }
        }
        app.contentResolver.registerContentObserver(Settings.Secure.getUriFor("long_press_timeout"), false, settings)
        app.contentResolver.registerContentObserver(Settings.Global.getUriFor(Settings.Global.ANIMATOR_DURATION_SCALE), false, settings)
        // The pointing devices it reads: a mouse comes and goes with no
        // change of configuration.
        var pointing = Pointing.now()
        (app.getSystemService(Context.INPUT_SERVICE) as InputManager).registerInputDeviceListener(object : InputManager.InputDeviceListener {
            override fun onInputDeviceAdded(id: Int) = changed()
            override fun onInputDeviceRemoved(id: Int) = changed()
            override fun onInputDeviceChanged(id: Int) = changed()

            private fun changed() {
                val p = Pointing.now()
                if (p == pointing) return
                pointing = p
                Go.send(Event.themeChanged())
            }
        }, android.os.Handler(android.os.Looper.getMainLooper()))
        val files = a.filesDir.absolutePath
        val cache = a.cacheDir.absolutePath
        // Android sets none of these, which os.UserHomeDir, UserConfigDir,
        // UserCacheDir and TempDir read.
        app.registerReceiver(object : android.content.BroadcastReceiver() {
            override fun onReceive(c: Context, i: Intent) {
                // As the system's zone changes, the default of Java keeps the old one.
                java.util.TimeZone.setDefault(null)
                Go.send(Event.timeZoneChanged(java.util.TimeZone.getDefault().id))
            }
        }, android.content.IntentFilter(Intent.ACTION_TIMEZONE_CHANGED))
        Os.setenv("HOME", files, true)
        Os.setenv("XDG_CONFIG_HOME", files, true)
        Os.setenv("XDG_CACHE_HOME", cache, true)
        Os.setenv("TMPDIR", cache, true)
        // Only mygo dev's, in a debug build: the Activity is exported, and any
        // app could otherwise set a proxy for this one's traffic.
        val debuggable = a.applicationInfo.flags and android.content.pm.ApplicationInfo.FLAG_DEBUGGABLE != 0
        if (debuggable) {
            intent?.getStringExtra("mygo.env")?.split('\n')?.forEach { line ->
                val i = line.indexOf('=')
                if (i > 0) Os.setenv(line.substring(0, i), line.substring(i + 1), true)
            }
        }
        registerPlugins()
        // The first launch of a version copies the app's resources, which may
        // be many: off the UI thread, which Android watches. Events sent
        // meanwhile wait for the backend.
        val ctx = a.applicationContext
        Thread {
            val dir = Resources.extract(ctx)
            // Not by a view's post: with no Activity, the root is in no window
            // and would hold it until one comes.
            android.os.Handler(android.os.Looper.getMainLooper()).post {
                Os.setenv("MYGO_RESOURCES", dir, true)
                MyGoNative.start(ctx)
            }
        }.start()
    }

    fun themeColor(attr: Int): Int {
        val a = (activity ?: context).obtainStyledAttributes(intArrayOf(attr))
        val c = a.getColor(0, Color.WHITE)
        a.recycle()
        return c
    }

    val density get() = app.resources.displayMetrics.density

    /** The window in front: the visible window highest on screen. */
    fun front(): HostWindow? {
        Navigation.topSheetWindow()?.let { return it }
        return windows.values.filter { it.view.isShown }.maxByOrNull { w ->
            var depth = 0
            var v: View? = w.view
            while (v != null && v !== root) {
                val parent = v.parent as? android.view.ViewGroup ?: break
                depth = depth * 64 + parent.indexOfChild(v)
                v = parent
            }
            depth
        }
    }

    /** Hears the system's back, while something in the app takes it. */
    var backCallback: androidx.activity.OnBackPressedCallback? = null

    /** The system's back goes to the app, or leaves it, as predictive back shows beforehand. */
    fun updateBack() {
        val f = front()
        backCallback?.isEnabled = Navigation.canPop() || (f as? SurfaceWindow)?.backAvailable == true || (f as? WebWindow)?.web?.canGoBack() == true
    }

    /** Android's back: the window in front's page goes back, or the app takes it. */
    fun back(): Boolean {
        if (Navigation.back()) return true
        val w = front() ?: return false
        val r = Go.ask(Event.backPressed(w.id)) ?: return false
        return BackPressedReply(r).handled
    }

    override fun timeZone(): TimeZoneReply {
        val r = TimeZoneReply()
        r.id = java.util.TimeZone.getDefault().id
        return r
    }

    /**
     * Whether the app has something on screen in the Activity, which the
     * splash waits for (MyGoActivity.holdSplash).
     */
    @Volatile var drew = false

    /**
     * A new Activity shows the app's windows, and waits anew for something
     * on screen (drew), as for none yet: a surface Go draws on is made anew
     * with it, empty until Go's first frame on it, while a web view keeps
     * the page it showed. The Activity is not attached yet: what shows is
     * what is visible under the root.
     */
    fun activityCreated() {
        val shown = windows.values.filter { w ->
            generateSequence(w.view) { it.parent as? View }.takeWhile { it !== root }.all { it.visibility == View.VISIBLE }
        }
        drew = shown.isNotEmpty() && shown.all { it is WebWindow && it.pageShown }
    }

    /** Opens a launch or share intent, copying provider-backed files first. */
    fun openIntent(intent: Intent) {
        when (intent.action) {
            Intent.ACTION_VIEW -> {
                val uri = intent.data ?: return
                when (uri.scheme?.lowercase(Locale.ROOT)) {
                    "content", "file" -> openFilesFromUris(listOf(uri))
                    else -> Go.send(Event.openURLs(listOf(uri.toString())))
                }
            }
            Intent.ACTION_SEND -> {
                openSharedText(intent)
                val uri = if (Build.VERSION.SDK_INT >= 33) {
                    intent.getParcelableExtra(Intent.EXTRA_STREAM, Uri::class.java)
                } else {
                    @Suppress("DEPRECATION")
                    intent.getParcelableExtra<Uri>(Intent.EXTRA_STREAM)
                }
                val uris = if (uri != null) listOf(uri) else clipDataUris(intent)
                if (uris.isNotEmpty()) openFilesFromUris(uris)
            }
            Intent.ACTION_SEND_MULTIPLE -> {
                openSharedText(intent)
                val uris = if (Build.VERSION.SDK_INT >= 33) {
                    intent.getParcelableArrayListExtra(Intent.EXTRA_STREAM, Uri::class.java)
                } else {
                    @Suppress("DEPRECATION")
                    intent.getParcelableArrayListExtra<Uri>(Intent.EXTRA_STREAM)
                }
                val files = uris?.let(::uniqueUris)?.takeIf { it.isNotEmpty() } ?: clipDataUris(intent)
                if (files.isNotEmpty()) openFilesFromUris(files)
            }
        }
    }

    // A caption can accompany files. Send it once, independently of the
    // copies, even if none of the provider's files can be read.
    private fun openSharedText(intent: Intent) {
        // EXTRA_TEXT can be a CharSequence or a list for SEND_MULTIPLE.
        @Suppress("DEPRECATION")
        val share = SharedText(intent.extras?.get(Intent.EXTRA_TEXT), intent.data?.toString())
        intent.clipData?.let { clip ->
            for (i in 0 until clip.itemCount) {
                val item = clip.getItemAt(i)
                share.add(item.text, item.uri?.toString())
            }
        }
        share.send { text, link -> Go.send(Event.openShare(text, link)) }
    }

    private fun clipDataUris(intent: Intent): List<Uri> {
        val clip = intent.clipData ?: return emptyList()
        val uris = ArrayList<Uri>()
        val seen = HashSet<Uri>()
        for (i in 0 until clip.itemCount) {
            val uri = clip.getItemAt(i).uri ?: continue
            if (seen.add(uri)) uris.add(uri)
        }
        return uris
    }

    private fun uniqueUris(uris: List<Uri>): List<Uri> {
        val unique = ArrayList<Uri>(uris.size)
        val seen = HashSet<Uri>()
        for (uri in uris) {
            if (seen.add(uri)) unique.add(uri)
        }
        return unique
    }

    /**
     * Opens files shared with the app or opened with it: provider documents
     * are copied first, as Dialog.Open copies them, since phones give apps
     * no paths of other apps' documents. A share gets a directory of its
     * own, so files keep their names.
     */
    private fun openFilesFromUris(uris: List<Uri>) {
        Thread {
            val dir = File(app.cacheDir, "shared/${System.nanoTime()}")
            val paths = uris.mapNotNull { uri ->
                when (uri.scheme?.lowercase(Locale.ROOT)) {
                    "file" -> uri.path
                    "content" -> try {
                        copyToFile(uri, dir).absolutePath
                    } catch (_: Exception) {
                        null
                    }
                    else -> null
                }
            }
            if (paths.isNotEmpty()) Go.send(Event.openURLs(paths.map { Uri.fromFile(File(it)).toString() }))
        }.start()
    }

    /** Go presented its first frame on a window's surface, as it was made or made anew. */
    override fun firstFrame(c: FirstFrameCall) {
        drew = true
        surface(c.id)?.drawn()
    }

    override fun appInfo(): AppInfoReply {
        val r = AppInfoReply()
        val pm = app.packageManager
        val info = pm.getPackageInfo(app.packageName, 0)
        r.name = app.applicationInfo.loadLabel(pm).toString()
        r.version = info.versionName ?: ""
        r.identifier = app.packageName
        r.filesDir = app.filesDir.absolutePath
        r.cacheDir = app.cacheDir.absolutePath
        r.tempDir = app.cacheDir.absolutePath
        r.documentsDir = (app.getExternalFilesDir(null) ?: app.filesDir).absolutePath
        r.resourcesDir = Resources.dir(app).absolutePath
        val locales = app.resources.configuration.locales
        r.languages = (0 until locales.size()).map { locales[it].toLanguageTag() }
        val format = Locale.getDefault(Locale.Category.FORMAT)
        r.regionLocale = format.toLanguageTag()
        r.firstWeekday = (Calendar.getInstance(format).firstDayOfWeek - 1).toLong()
        r.hourCycle = if (DateFormat.is24HourFormat(app)) 24L else 12L
        r.system = "Android"
        r.systemVersion = Build.VERSION.RELEASE
        r.model = Build.MODEL
        r.restoring = restoring
        r.background = activity == null // the system started it for a task
        return r
    }

    override fun theme(): ThemeReply {
        val r = ThemeReply()
        val c = (activity ?: app).resources.configuration
        r.dark = (if (nightMode != 0) nightMode else c.uiMode and Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES
        val accent = if (Build.VERSION.SDK_INT >= 31) app.getColor(android.R.color.system_accent1_600) else themeColor(android.R.attr.colorAccent)
        r.accent = argbToRGBA(accent)
        r.reduceMotion = Settings.Global.getFloat(app.contentResolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f) == 0f
        if (Build.VERSION.SDK_INT >= 34) {
            r.increaseContrast = (app.getSystemService(Context.UI_MODE_SERVICE) as UiModeManager).contrast > 0.5f
        }
        r.textScale = c.fontScale.toDouble()
        // The thresholds of touch gestures, which the device and the
        // user's settings (the long press's delay, in Accessibility) set.
        val vc = ViewConfiguration.get(activity ?: app)
        val density = (activity ?: app).resources.displayMetrics.density.toDouble()
        r.touchSlop = vc.scaledTouchSlop / density
        r.pagingTouchSlop = vc.scaledPagingTouchSlop / density
        r.longPressTimeout = ViewConfiguration.getLongPressTimeout().toLong()
        r.minimumFling = vc.scaledMinimumFlingVelocity / density
        r.maximumFling = vc.scaledMaximumFlingVelocity / density
        val pointing = Pointing.now()
        r.touchscreen = pointing.touchscreen
        r.mouse = pointing.mouse
        return r
    }

    /**
     * Below Android 12, the night mode the app chose
     * (Configuration.UI_MODE_NIGHT_YES or _NO), or 0 to follow the system's.
     * UiModeManager.setApplicationNightMode does it from Android 12 on.
     */
    var nightMode = 0

    override fun setAppearance(c: SetAppearanceCall) {
        if (Build.VERSION.SDK_INT < 31) {
            nightMode = when (c.source) {
                "dark" -> Configuration.UI_MODE_NIGHT_YES
                "light" -> Configuration.UI_MODE_NIGHT_NO
                else -> 0
            }
            // After the call, as the system's change would come.
            android.os.Handler(android.os.Looper.getMainLooper()).post {
                val a = activity as? MyGoActivity
                if (a != null) a.nightModeChanged() else Go.send(Event.themeChanged())
            }
            return
        }
        val ui = app.getSystemService(Context.UI_MODE_SERVICE) as UiModeManager
        ui.setApplicationNightMode(
            when (c.source) {
                "dark" -> UiModeManager.MODE_NIGHT_YES
                "light" -> UiModeManager.MODE_NIGHT_NO
                else -> UiModeManager.MODE_NIGHT_AUTO
            }
        )
    }

    override fun screen(): ScreenReply {
        val r = ScreenReply()
        val m = app.resources.displayMetrics
        r.width = m.widthPixels / m.density.toDouble()
        r.height = m.heightPixels / m.density.toDouble()
        r.scale = m.density.toDouble()
        return r
    }

    override fun log(c: LogCall) {
        Log.println(if (c.error) Log.ERROR else Log.INFO, "mygo", c.line)
    }

    // Windows.

    override fun createWindow(c: CreateWindowCall): CreateWindowReply {
        val r = CreateWindowReply()
        try {
            val w = when {
                c.surface -> SurfaceWindow(context, c.id)
                c.viewType.isNotEmpty() -> PluginViewWindow(context, c.id, PluginHost.makeView(c.viewType, context, c.id, c.viewArgs)
                    ?: throw IllegalArgumentException("no view ${c.viewType} in this app"))
                else -> WebWindow(context, c)
            }
            if (c.hasBackground) {
                w.fill = rgbaToARGB(c.background)
                w.setBackground(w.fill)
            }
            windows[c.id] = w
            if (c.parent != 0L) surface(c.parent)?.hold(w)
        } catch (e: Throwable) {
            r.error = "mygo: ${e.message ?: e.toString()}"
        }
        return r
    }

    override fun placeViews(c: PlaceViewsCall) { surface(c.id)?.placeViews(c.places) }

    override fun showWindow(c: ShowWindowCall) {
        val w = windows[c.id] ?: return
        Navigation.show(w)
        w.insetsChanged()
        updateBack()
    }

    override fun hideWindow(c: HideWindowCall) {
        val w = windows[c.id] ?: return
        Navigation.hide(w)
        updateBack()
    }

    override fun closeWindow(c: CloseWindowCall) {
        val w = windows.remove(c.id) ?: return
        val holder = w.holder
        if (holder != null) {
            holder.release(w)
            w.close()
            return
        }
        Navigation.hide(w)
        Navigation.forget(w)
        w.close()
    }

    override fun setTitle(c: SetTitleCall) { windows[c.id]?.let { Navigation.setTitle(it, c.title) } }
    override fun createTabs(c: CreateTabsCall) = Navigation.createTabs(c.id, context)
    override fun addTab(c: AddTabCall) { windows[c.window]?.let { Navigation.addTab(c.id, it, c.title, c.icon) } }
    override fun showTabs(c: ShowTabsCall) = Navigation.showTabs(c.id)
    override fun selectTab(c: SelectTabCall) { Navigation.tabs[c.id]?.select(c.index.toInt()) }
    override fun setTabBadge(c: SetTabBadgeCall) = Navigation.setBadge(c.id, c.index.toInt(), c.badge)
    override fun setTabTitle(c: SetTabTitleCall) = Navigation.setTabTitle(c.id, c.index.toInt(), c.title)
    override fun closeTabs(c: CloseTabsCall) = Navigation.closeTabs(c.id)
    override fun pushWindow(c: PushWindowCall) {
        val p = windows[c.parent] ?: return
        val w = windows[c.child] ?: return
        Navigation.push(w, p, c.title, c.animated, c.hideTabs)
        updateBack()
    }
    override fun setStack(c: SetStackCall): SetStackReply {
        windows[c.id]?.let { Navigation.setStack(it, c.titles, c.hideTabs) }
        return SetStackReply()
    }
    override fun stackShown(c: StackShownCall) {}
    override fun setTitleScroll(c: SetTitleScrollCall) {}

    // Android's picture in picture is an activity's, not a player's.
    override fun pictureInPicture(c: PictureInPictureCall) {}
    override fun releasePictureInPicture(c: ReleasePictureInPictureCall) = ReleasePictureInPictureReply()
    override fun togglePictureInPicture(c: TogglePictureInPictureCall) {}
    override fun pictureInPictureRestored(c: PictureInPictureRestoredCall) {}
    override fun popWindow(c: PopWindowCall) {
        windows[c.id]?.let { Navigation.pop(it, c.animated) }
        updateBack()
    }
    override fun presentSheet(c: PresentSheetCall) {
        val w = windows[c.child] ?: return
        Navigation.presentSheet(w, c.detents, c.noGrabber, c.noDismiss, c.cornerRadius)
        updateBack()
    }
    override fun dismissSheet(c: DismissSheetCall) {
        windows[c.id]?.let { Navigation.dismissSheet(it, c.animated) }
        updateBack()
    }
    override fun setSheetDetent(c: SetSheetDetentCall) {
        windows[c.id]?.let { Navigation.setSheetDetent(it, c.index.toInt()) }
    }

    override fun setBackground(c: SetBackgroundCall) {
        val w = windows[c.id] ?: return
        val argb = rgbaToARGB(c.color)
        w.fill = argb
        w.setBackground(argb)
        Navigation.backgroundChanged(w)
    }

    override fun focus(c: FocusCall) {
        windows[c.id]?.view?.requestFocus()
    }

    // Pages.

    private fun web(id: Long) = windows[id] as? WebWindow

    override fun loadURL(c: LoadURLCall) { web(c.id)?.load(c.url) }
    override fun loadHTML(c: LoadHTMLCall) { web(c.id)?.loadHTML(c.html, c.baseURL) }
    override fun reload(c: ReloadCall) {
        val w = web(c.id) ?: return
        if (c.ignoreCache) w.web.clearCache(false)
        w.web.reload()
    }
    override fun stopLoading(c: StopLoadingCall) { web(c.id)?.web?.stopLoading() }
    override fun goBack(c: GoBackCall) { web(c.id)?.web?.goBack() }
    override fun goForward(c: GoForwardCall) { web(c.id)?.web?.goForward() }
    override fun eval(c: EvalCall) { web(c.id)?.web?.evaluateJavascript(c.js, null) }
    override fun callAsync(c: CallAsyncCall) {
        val w = web(c.id)
        if (w == null) {
            Go.send(Event.asyncResult(c.req, "", "mygo: the window is closed"))
            return
        }
        w.callAsync(c.req, c.body)
    }
    override fun setZoom(c: SetZoomCall) { web(c.id)?.web?.settings?.textZoom = (c.factor * 100).toInt() }
    override fun setUserAgent(c: SetUserAgentCall) { web(c.id)?.setUserAgent(c.userAgent) }
    override fun setUserScripts(c: SetUserScriptsCall) { web(c.id)?.setScripts(c.scripts, c.scriptFlags) }
    override fun capturePage(c: CapturePageCall) {
        val w = web(c.id)
        if (w == null) {
            Go.send(Event.captured(c.req, ByteArray(0), "mygo: the window is closed"))
            return
        }
        w.capture(c.req)
    }
    override fun userAgent(c: UserAgentCall): UserAgentReply {
        val r = UserAgentReply()
        r.userAgent = web(c.id)?.web?.settings?.userAgentString ?: ""
        return r
    }

    override fun schemeRespond(c: SchemeRespondCall) = Schemes.respond(c)
    override fun schemeData(c: SchemeDataCall) = Schemes.data(c.req, c.data)
    override fun schemeFinish(c: SchemeFinishCall) = Schemes.finish(c.req, null)
    override fun schemeFail(c: SchemeFailCall) = Schemes.finish(c.req, c.message)

    // Dialogs.

    override fun messageBox(c: MessageBoxCall) {
        val a = activity ?: run {
            Go.send(Event.messageBoxResult(c.req, c.cancelID))
            return
        }
        val title = if (c.title.isEmpty()) c.message else c.title
        var message = if (c.title.isEmpty()) c.detail else c.message
        if (c.title.isNotEmpty() && c.detail.isNotEmpty()) message += "\n\n" + c.detail
        var answered = false
        fun answer(i: Long) {
            if (!answered) {
                answered = true
                Go.send(Event.messageBoxResult(c.req, i))
            }
        }
        val b = AlertDialog.Builder(a).setTitle(title)
        // Android's dialogs take three buttons: the default one positive,
        // the cancel one negative, another neutral; more make a list, led by
        // the message, as a dialog shows either a message or a list.
        val buttons = c.buttons
        val led = buttons.size > 3 && message.isNotEmpty()
        if (message.isNotEmpty() && !led) b.setMessage(message)
        if (buttons.size <= 3) {
            val order = buttons.indices.sortedBy { if (it.toLong() == c.defaultID) 0 else if (it.toLong() == c.cancelID) 2 else 1 }
            order.forEachIndexed { slot, i ->
                val l = { _: android.content.DialogInterface, _: Int -> answer(i.toLong()) }
                when {
                    slot == 0 -> b.setPositiveButton(buttons[i], l)
                    i.toLong() == c.cancelID || slot == 2 -> b.setNegativeButton(buttons[i], l)
                    else -> b.setNeutralButton(buttons[i], l)
                }
            }
        } else {
            b.setItems(buttons.toTypedArray()) { _, i -> answer(if (led) i - 1L else i.toLong()) }
        }
        b.setOnCancelListener { answer(c.cancelID) }
        val d = b.create()
        if (led) d.listView.addHeaderView(messageView(d.context, message), null, false)
        d.setOnDismissListener { boxes.remove(d) }
        boxes.add(d)
        d.show()
    }

    /** The message boxes on screen, which go with their Activity. */
    private val boxes = HashSet<AlertDialog>()

    /** message, as a dialog of c shows one above its buttons. */
    private fun messageView(c: Context, message: String): TextView {
        val attrs = c.obtainStyledAttributes(intArrayOf(android.R.attr.dialogPreferredPadding))
        val side = attrs.getDimensionPixelSize(0, 0)
        attrs.recycle()
        val v = TextView(c)
        v.setTextAppearance(android.R.style.TextAppearance_Material_Subhead)
        v.setPadding(side, 0, side, (8 * density).toInt())
        v.text = message
        return v
    }

    override fun openFiles(c: OpenFilesCall) {
        val a = activity ?: run {
            Go.send(Event.filesResult(c.req, emptyList(), ""))
            return
        }
        val code = nextResultCode()
        picks[code] = PickRequest(c.req, c.directories)
        val intent = if (c.directories) {
            Intent(Intent.ACTION_OPEN_DOCUMENT_TREE)
        } else {
            Intent(Intent.ACTION_OPEN_DOCUMENT).apply {
                addCategory(Intent.CATEGORY_OPENABLE)
                val types = pickTypes(c.extensions, c.mimeTypes) { MimeTypeMap.getSingleton().getMimeTypeFromExtension(it) }
                type = types.singleOrNull() ?: "*/*"
                if (types.size > 1) putExtra(Intent.EXTRA_MIME_TYPES, types.toTypedArray())
                putExtra(Intent.EXTRA_ALLOW_MULTIPLE, c.multiple)
            }
        }
        intent.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        @Suppress("DEPRECATION")
        a.startActivityForResult(intent, code)
    }

    fun activityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        if (PluginHost.activityResult(requestCode, resultCode, data)) return
        saves.remove(requestCode)?.let { (req, from) ->
            val uri = data?.data
            if (resultCode != Activity.RESULT_OK || uri == null) {
                Go.send(Event.filesResult(req, emptyList(), ""))
                return
            }
            Thread {
                try {
                    // Truncated: "w", the default, keeps the rest of a longer file from Android 10 on.
                    app.contentResolver.openOutputStream(uri, "wt")!!.use { out -> File(from).inputStream().use { it.copyTo(out) } }
                    Go.send(Event.filesResult(req, listOf(uri.toString()), ""))
                } catch (e: Exception) {
                    Go.send(Event.filesResult(req, emptyList(), e.toString()))
                }
            }.start()
            return
        }
        val pick = picks.remove(requestCode)
        if (pick != null) {
            if (resultCode != Activity.RESULT_OK || data == null) {
                Go.send(Event.filesResult(pick.req, emptyList(), ""))
                return
            }
            val uris = ArrayList<Uri>()
            data.clipData?.let { clip -> for (i in 0 until clip.itemCount) uris.add(clip.getItemAt(i).uri) }
            if (uris.isEmpty()) data.data?.let { uris.add(it) }
            // Copies the app can read by path: phones give apps no paths
            // of other apps' documents.
            Thread {
                try {
                    val dir = File(app.cacheDir, "picked/${System.nanoTime()}").apply { mkdirs() }
                    val paths = if (pick.directories) {
                        uris.map { copyTree(it, dir).absolutePath }
                    } else {
                        uris.map { copyToFile(it, dir).absolutePath }
                    }
                    Go.send(Event.filesResult(pick.req, paths, ""))
                } catch (e: Exception) {
                    Go.send(Event.filesResult(pick.req, emptyList(), e.toString()))
                }
            }.start()
        } else {
            WebWindow.activityResult(requestCode, resultCode, data)
        }
    }

    fun copyToFile(uri: Uri, dir: File): File {
        val name = safeName(displayName(uri), "file")
        val f = uniqueFile(dir, name)
        val input = app.contentResolver.openInputStream(uri) ?: throw IOException("cannot open $uri")
        input.use { source -> f.outputStream().use { source.copyTo(it) } }
        return f
    }

    fun copyTree(tree: Uri, dir: File): File {
        val rootID = DocumentsContract.getTreeDocumentId(tree)
        val root = uniqueFile(dir, safeName(displayName(DocumentsContract.buildDocumentUriUsingTree(tree, rootID)), "directory"))
        if (!root.mkdirs() && !root.isDirectory) throw IOException("cannot create ${root.absolutePath}")
        copyTree(tree, rootID, root, HashSet())
        return root
    }

    private fun copyTree(tree: Uri, documentID: String, dir: File, visited: MutableSet<String>) {
        if (!visited.add(documentID)) return
        val children = DocumentsContract.buildChildDocumentsUriUsingTree(tree, documentID)
        val columns = arrayOf(
            DocumentsContract.Document.COLUMN_DOCUMENT_ID,
            OpenableColumns.DISPLAY_NAME,
            DocumentsContract.Document.COLUMN_MIME_TYPE,
        )
        val cursor = app.contentResolver.query(children, columns, null, null, null)
            ?: throw IOException("cannot list $children")
        cursor.use {
            val idColumn = it.getColumnIndexOrThrow(DocumentsContract.Document.COLUMN_DOCUMENT_ID)
            val nameColumn = it.getColumnIndexOrThrow(OpenableColumns.DISPLAY_NAME)
            val mimeColumn = it.getColumnIndexOrThrow(DocumentsContract.Document.COLUMN_MIME_TYPE)
            while (it.moveToNext()) {
                val childID = it.getString(idColumn) ?: continue
                val name = it.getString(nameColumn)
                val child = DocumentsContract.buildDocumentUriUsingTree(tree, childID)
                if (it.getString(mimeColumn) == DocumentsContract.Document.MIME_TYPE_DIR) {
                    if (visited.contains(childID)) continue
                    val childDir = uniqueFile(dir, safeName(name, "directory"))
                    if (!childDir.mkdirs() && !childDir.isDirectory) throw IOException("cannot create ${childDir.absolutePath}")
                    copyTree(tree, childID, childDir, visited)
                } else {
                    copyToFile(child, dir)
                }
            }
        }
    }

    private fun displayName(uri: Uri): String? {
        return app.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use {
            if (it.moveToFirst()) it.getString(0) else null
        }
    }

    fun safeName(name: String?, fallback: String = "file"): String {
        val sanitized = name.orEmpty().replace('\u0000', '_').replace('/', '_').replace('\\', '_').trim()
        return if (sanitized.isBlank() || sanitized == "." || sanitized == "..") fallback else sanitized
    }

    private fun uniqueFile(dir: File, name: String): File {
        dir.mkdirs()
        var candidate = File(dir, name)
        var suffix = 2
        while (candidate.exists()) {
            candidate = File(dir, numberedName(name, suffix))
            suffix++
        }
        return candidate
    }

    override fun shareFile(c: ShareFileCall) {
        val a = activity ?: return
        val f = File(c.path)
        val uri = FileProvider.getUriForFile(app, app.packageName + ".mygo.files", f)
        val mime = MimeTypeMap.getSingleton().getMimeTypeFromExtension(f.extension.lowercase()) ?: "*/*"
        val view = Intent(Intent.ACTION_VIEW)
            .setDataAndType(uri, mime)
            .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        view.clipData = ClipData.newRawUri("", uri)
        try {
            a.startActivity(view)
        } catch (_: ActivityNotFoundException) {
            val sendMime = if (mime == "*/*") "application/octet-stream" else mime
            val send = Intent(Intent.ACTION_SEND)
                .setType(sendMime)
                .putExtra(Intent.EXTRA_STREAM, uri)
                .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            a.startActivity(Intent.createChooser(send, null))
        }
    }

    // The system.

    private val clipboard get() = app.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager

    override fun clipboardText(): ClipboardTextReply {
        val r = ClipboardTextReply()
        val clip = clipboard.primaryClip
        if (clip != null && clip.itemCount > 0) {
            r.text = clip.getItemAt(0).coerceToText(app).toString()
            r.ok = true
        }
        return r
    }

    override fun setClipboardText(c: SetClipboardTextCall) {
        clipboard.setPrimaryClip(ClipData.newPlainText(null, c.text))
    }

    override fun openURL(c: OpenURLCall): OpenURLReply {
        val r = OpenURLReply()
        try {
            val i = Intent(Intent.ACTION_VIEW, Uri.parse(c.url)).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            (activity ?: app).startActivity(i)
            r.ok = true
        } catch (e: Exception) {
            r.ok = false
        }
        return r
    }

    override fun secretGet(c: SecretGetCall): SecretGetReply = Secrets.get(app, activity, c)
    override fun secretSet(c: SecretSetCall): SecretSetReply = Secrets.set(app, c)
    override fun secretDelete(c: SecretDeleteCall): SecretDeleteReply = Secrets.delete(app, c)

    override fun newDataStore(c: NewDataStoreCall): NewDataStoreReply = SiteData.newDataStore(c)
    override fun closeDataStore(c: CloseDataStoreCall) {}
    override fun listCookies(c: ListCookiesCall) = SiteData.list(c)
    override fun setCookie(c: SetCookieCall) = SiteData.set(c)
    override fun deleteCookie(c: DeleteCookieCall) = SiteData.delete(c)
    override fun clearSiteData(c: ClearSiteDataCall) = SiteData.clear(c)

    override fun notify(c: NotifyCall) {
        val a = activity
        if (Build.VERSION.SDK_INT >= 33 && app.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
            if (a == null) {
                Go.send(Event.notifyDone(c.req, "mygo: notifications are not allowed"))
                return
            }
            pendingNotes.add(c)
            if (pendingNotes.size == 1) a.requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), ASK_NOTIFICATIONS)
            return
        }
        post(c)
    }

    fun permissionsResult(requestCode: Int, results: IntArray) {
        if (PluginHost.permissionsResult(requestCode)) return
        if (requestCode == ASK_NOTIFICATIONS) {
            val granted = results.isNotEmpty() && results[0] == PackageManager.PERMISSION_GRANTED
            val notes = pendingNotes
            pendingNotes = ArrayList()
            for (c in notes) if (granted) post(c) else Go.send(Event.notifyDone(c.req, "mygo: notifications are not allowed"))
        } else {
            WebWindow.permissionsResult(requestCode, results)
        }
    }

    private fun post(c: NotifyCall) {
        val nm = app.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        // A passive notification (mygo.NotificationPassive, level 1) waits in the
        // shade alone: minimum importance has no status bar icon, sound or pop-up.
        val passive = c.level == 1L
        val channel = when {
            passive -> "mygo.passive"
            c.silent -> "mygo.silent"
            else -> "mygo"
        }
        if (nm.getNotificationChannel(channel) == null) {
            val importance = when {
                passive -> NotificationManager.IMPORTANCE_MIN
                c.silent -> NotificationManager.IMPORTANCE_LOW
                else -> NotificationManager.IMPORTANCE_DEFAULT
            }
            nm.createNotificationChannel(NotificationChannel(channel, appInfo().name, importance))
        }
        val id = c.notificationID.ifEmpty { System.nanoTime().toString() }
        val open = Intent(app, MyGoActivity::class.java).putExtra("mygo.notification", id).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP)
        val pi = PendingIntent.getActivity(app, id.hashCode(), open, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val b = android.app.Notification.Builder(app, channel)
            .setSmallIcon(app.applicationInfo.icon)
            .setContentTitle(c.title)
            .setContentText(c.body)
            // Expanded, it shows the whole text, which is otherwise cut to a line or two.
            .setStyle(android.app.Notification.BigTextStyle().bigText(c.body))
            .setContentIntent(pi)
            .setAutoCancel(true)
        if (c.subtitle.isNotEmpty()) b.setSubText(c.subtitle)
        if (c.group.isNotEmpty()) b.setGroup(c.group)
        // Its actions: a background one tells Go through a receiver, which
        // starts it without the Activity; a foreground one opens the
        // Activity, as a click does. A request code of each (id, action),
        // as the Intents differ only in their extras, which PendingIntent
        // does not compare. Android has no style for a destructive action.
        for ((i, action) in c.actionIDs.withIndex()) {
            val code = (id + "\u0000" + action).hashCode()
            val flags = PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
            val tap = if (c.actionForeground.getOrElse(i) { false }) {
                val intent = Intent(app, MyGoActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP)
                    .putExtra("mygo.notification", id).putExtra("mygo.notification.action", action)
                PendingIntent.getActivity(app, code, intent, flags)
            } else {
                val intent = Intent(app, NotificationActionReceiver::class.java)
                    .putExtra("mygo.notification", id).putExtra("mygo.notification.action", action)
                PendingIntent.getBroadcast(app, code, intent, flags)
            }
            val title = c.actionTitles.getOrElse(i) { action }
            b.addAction(android.app.Notification.Action.Builder(null as android.graphics.drawable.Icon?, title, tap).build())
        }
        nm.notify(id, 0, b.build())
        Go.send(Event.notifyDone(c.req, ""))
    }

    override fun removeNotification(c: RemoveNotificationCall) = cancelNotification(app, c.notificationID)

    /** Removes the notification post showed with id: Android leaves one whose action was tapped. */
    fun cancelNotification(c: Context, id: String) {
        (c.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager).cancel(id, 0)
    }

    override fun removeAllNotifications() {
        (app.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager).cancelAll()
    }

    private var nextActionReq = 1L
    private val actionDone = HashMap<Long, android.content.BroadcastReceiver.PendingResult>()

    /**
     * Keeps a background action's broadcast alive until Go ran its listeners
     * (and any Power.KeepRunning call reached the UI thread ahead of
     * NotificationActionDone), or Android's ~10 s broadcast limit nears.
     */
    fun holdNotificationAction(result: android.content.BroadcastReceiver.PendingResult): Long {
        val req = nextActionReq++
        actionDone[req] = result
        android.os.Handler(android.os.Looper.getMainLooper()).postDelayed({
            actionDone.remove(req)?.finish()
        }, 9_000)
        return req
    }

    override fun notificationActionDone(c: NotificationActionDoneCall) {
        actionDone.remove(c.req)?.finish()
    }

    // keepRunning starts the short foreground service of Power.KeepRunning,
    // which keeps the process running about 3 minutes in the background, or
    // stops it. Android refuses to start one from the background: the hold
    // then does nothing.
    override fun keepRunning(c: KeepRunningCall) {
        val intent = Intent(app, KeepRunningService::class.java)
        if (!c.on) {
            app.stopService(intent)
            return
        }
        try {
            app.startForegroundService(intent.putExtra(KeepRunningService.REASON, c.reason))
        } catch (e: Exception) {
            android.util.Log.w("mygo", "Power.KeepRunning: ${e.message}")
        }
    }

    // On the root, which every Activity takes over: a flag of an Activity's window goes with it.
    override fun keepAwake(c: KeepAwakeCall) {
        root.keepScreenOn = c.on
    }

    // Network and power.

    private val connectivity get() = app.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
    private var watchingNetwork = false

    private fun networkReply(): NetworkStatusReply {
        val r = NetworkStatusReply()
        val caps = connectivity.getNetworkCapabilities(connectivity.activeNetwork)
        r.online = caps?.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) == true
        r.metered = connectivity.isActiveNetworkMetered
        return r
    }

    override fun networkStatus(): NetworkStatusReply = networkReply()

    override fun watchNetwork() {
        if (watchingNetwork) return
        watchingNetwork = true
        val send = {
            val r = networkReply()
            Go.send(Event.networkChanged(r.online, r.metered))
        }
        connectivity.registerDefaultNetworkCallback(object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(n: Network) = send()
            override fun onLost(n: Network) = send()
            override fun onCapabilitiesChanged(n: Network, caps: NetworkCapabilities) = send()
        })
    }

    override fun battery(): BatteryReply {
        val r = BatteryReply()
        val bm = app.getSystemService(Context.BATTERY_SERVICE) as BatteryManager
        r.level = bm.getIntProperty(BatteryManager.BATTERY_PROPERTY_CAPACITY) / 100.0
        r.charging = bm.isCharging
        r.lowPower = (app.getSystemService(Context.POWER_SERVICE) as PowerManager).isPowerSaveMode
        return r
    }

    /**
     * Gives the configuration of a's resources the night mode the app chose,
     * below Android 12, as AppCompat's setDefaultNightMode does there: the
     * Activity takes changes of uiMode itself, so it is not made again.
     * Returns whether the mode changed.
     */
    fun applyNightMode(a: Activity): Boolean {
        if (Build.VERSION.SDK_INT >= 31) return false
        val res = a.resources
        val now = res.configuration
        // The system's own resources keep the system's mode.
        val want = if (nightMode != 0) nightMode else android.content.res.Resources.getSystem().configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK
        if (now.uiMode and Configuration.UI_MODE_NIGHT_MASK == want) return false
        val c = Configuration(now)
        c.uiMode = want or (now.uiMode and Configuration.UI_MODE_NIGHT_MASK.inv())
        @Suppress("DEPRECATION")
        res.updateConfiguration(c, res.displayMetrics)
        // The theme resolved its DayNight parent in the old mode.
        val style = a.packageManager.getActivityInfo(a.componentName, 0).themeResource
        if (style != 0) a.theme.applyStyle(style, true)
        return true
    }

    // The system's bars and the screen.

    private var barStyle = "auto"
    private var barsHidden = false
    private var orientationAsked = ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED

    override fun setSystemBars(c: SetSystemBarsCall) {
        barStyle = c.style
        barsHidden = c.hidden
        applyBars()
    }

    /** Applies what the app asked of the system's bars, to the Activity showing it. */
    fun applyBars() {
        val a = activity ?: return
        val ctl = WindowCompat.getInsetsController(a.window, a.window.decorView)
        val darkMode = a.resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK == Configuration.UI_MODE_NIGHT_YES
        val darkIcons = when (barStyle) {
            "dark" -> true
            "light" -> false
            else -> !darkMode
        }
        ctl.isAppearanceLightStatusBars = darkIcons
        ctl.isAppearanceLightNavigationBars = darkIcons
        ctl.systemBarsBehavior = WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
        if (barsHidden) ctl.hide(WindowInsetsCompat.Type.systemBars()) else ctl.show(WindowInsetsCompat.Type.systemBars())
        a.requestedOrientation = orientationAsked
    }

    override fun setOrientations(c: SetOrientationsCall) {
        val m = c.mask.toInt()
        val portrait = m and 3 != 0
        val landscape = m and 12 != 0
        orientationAsked = when {
            m == 0 -> ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
            portrait && landscape -> ActivityInfo.SCREEN_ORIENTATION_FULL_USER
            m == 1 -> ActivityInfo.SCREEN_ORIENTATION_PORTRAIT
            m == 2 -> ActivityInfo.SCREEN_ORIENTATION_REVERSE_PORTRAIT
            m == 3 -> ActivityInfo.SCREEN_ORIENTATION_SENSOR_PORTRAIT
            m == 4 -> ActivityInfo.SCREEN_ORIENTATION_LANDSCAPE
            m == 8 -> ActivityInfo.SCREEN_ORIENTATION_REVERSE_LANDSCAPE
            landscape -> ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
            else -> ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
        }
        activity?.requestedOrientation = orientationAsked
    }

    override fun share(c: ShareCall) {
        val a = activity ?: run {
            Go.send(Event.shareResult(c.req, "mygo: no window to share from"))
            return
        }
        val text = listOf(c.text, c.url).filter { it.isNotEmpty() }.joinToString("\n")
        val uris = ArrayList(c.paths.map { FileProvider.getUriForFile(app, app.packageName + ".mygo.files", File(it)) })
        val send = when {
            uris.size > 1 -> Intent(Intent.ACTION_SEND_MULTIPLE).setType("*/*").putParcelableArrayListExtra(Intent.EXTRA_STREAM, uris)
            uris.size == 1 -> {
                val mime = MimeTypeMap.getSingleton().getMimeTypeFromExtension(File(c.paths[0]).extension.lowercase()) ?: "application/octet-stream"
                Intent(Intent.ACTION_SEND).setType(mime).putExtra(Intent.EXTRA_STREAM, uris[0])
            }
            else -> Intent(Intent.ACTION_SEND).setType("text/plain")
        }
        if (uris.isNotEmpty()) {
            send.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            send.clipData = ClipData.newRawUri(null, uris[0]).also { d -> uris.drop(1).forEach { d.addItem(ClipData.Item(it)) } }
        }
        if (text.isNotEmpty()) send.putExtra(Intent.EXTRA_TEXT, text)
        try {
            a.startActivity(Intent.createChooser(send, null))
            Go.send(Event.shareResult(c.req, ""))
        } catch (e: Exception) {
            Go.send(Event.shareResult(c.req, e.toString()))
        }
    }

    // What the pickers on screen answer, by their request codes: one tapped
    // twice opens two, each answering its own.
    private data class PickRequest(val req: Long, val directories: Boolean)
    private val picks = HashMap<Int, PickRequest>()
    private val saves = HashMap<Int, Pair<Long, String>>()
    private var lastResultCode = 0

    private fun nextResultCode(): Int {
        lastResultCode = (lastResultCode + 1) and 0xff
        return 0x6e00 + lastResultCode
    }

    override fun saveFile(c: SaveFileCall) {
        val a = activity ?: run {
            Go.send(Event.filesResult(c.req, emptyList(), "mygo: no window to save from"))
            return
        }
        val code = nextResultCode()
        saves[code] = Pair(c.req, c.path)
        val mime = MimeTypeMap.getSingleton().getMimeTypeFromExtension(File(c.name).extension.lowercase()) ?: "application/octet-stream"
        val i = Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType(mime).putExtra(Intent.EXTRA_TITLE, c.name)
        @Suppress("DEPRECATION")
        a.startActivityForResult(i, code)
    }

    override fun clipboardImage(): ClipboardImageReply {
        val r = ClipboardImageReply()
        val clip = clipboard.primaryClip ?: return r
        if (clip.itemCount == 0) return r
        val uri = clip.getItemAt(0).uri ?: return r
        val mime = app.contentResolver.getType(uri) ?: return r
        if (!mime.startsWith("image/")) return r
        try {
            val bmp = app.contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it) } ?: return r
            val out = java.io.ByteArrayOutputStream()
            bmp.compress(android.graphics.Bitmap.CompressFormat.PNG, 100, out)
            r.png = out.toByteArray()
        } catch (_: Exception) {
        }
        return r
    }

    override fun setClipboardImage(c: SetClipboardImageCall) {
        try {
            val dir = File(app.cacheDir, "clipboard").apply { mkdirs() }
            val f = File(dir, "image.png")
            f.writeBytes(c.png)
            val uri = FileProvider.getUriForFile(app, app.packageName + ".mygo.files", f)
            clipboard.setPrimaryClip(ClipData.newUri(app.contentResolver, "image", uri))
        } catch (_: Exception) {
        }
    }

    /** A menu shown by the app, as a context menu, at a point of the window. */
    override fun popupMenu(c: PopupMenuCall) {
        val a = activity
        val host = windows[c.id]?.view?.takeIf { it.isAttachedToWindow } ?: front()?.view
        if (a == null || host == null) {
            Go.send(Event.menuPicked(c.req, 0))
            return
        }
        // Where it shows: a view at the point, in the screen of the window or
        // in the sheet that shows it, gone as the menu goes.
        val anchor = View(a)
        val d = density
        val at = IntArray(2)
        host.getLocationInWindow(at)
        val lp = FrameLayout.LayoutParams(1, 1)
        lp.leftMargin = at[0] + (c.x * d).toInt()
        lp.topMargin = at[1] + (c.y * d).toInt()
        val screen = host.rootView as FrameLayout
        screen.addView(anchor, lp)
        val menu = android.widget.PopupMenu(a, anchor)
        val r = WireReader(c.items)
        var group = 0
        var order = 0
        while (!r.done()) {
            val id = r.int()
            val label = r.string()
            val enabled = r.bool()
            val checked = r.bool()
            if (id == 0L) {
                group++
                continue
            }
            val item = menu.menu.add(group, id.toInt(), order++, label)
            item.isEnabled = enabled
            if (checked) {
                item.isCheckable = true
                item.isChecked = true
            }
        }
        var picked = 0L
        menu.setOnMenuItemClickListener {
            picked = it.itemId.toLong()
            true
        }
        menu.setOnDismissListener {
            screen.removeView(anchor)
            Go.send(Event.menuPicked(c.req, picked))
        }
        anchor.post { menu.show() }
    }

    override fun setBarItems(c: SetBarItemsCall) {
        windows[c.id]?.let { Navigation.setBarItems(it, c) }
    }

    override fun pluginCall(c: PluginCallCall) = PluginHost.call(c)

    // Sound, called on the audio's thread.
    override fun audioOpen(c: AudioOpenCall): AudioOpenReply = Sound.open(c)
    override fun audioWrite(c: AudioWriteCall): AudioWriteReply = Sound.write(c)
    override fun audioClose(): AudioCloseReply {
        Sound.close()
        return AudioCloseReply()
    }

    override fun haptic(c: HapticCall) {
        val v: View = front()?.view ?: root
        val k = when (c.kind) {
            "selection" -> HapticFeedbackConstants.CLOCK_TICK
            "light" -> HapticFeedbackConstants.KEYBOARD_TAP
            "heavy" -> HapticFeedbackConstants.LONG_PRESS
            "medium" -> HapticFeedbackConstants.CONTEXT_CLICK
            "success" -> if (Build.VERSION.SDK_INT >= 30) HapticFeedbackConstants.CONFIRM else HapticFeedbackConstants.VIRTUAL_KEY
            "warning", "error" -> if (Build.VERSION.SDK_INT >= 30) HapticFeedbackConstants.REJECT else HapticFeedbackConstants.LONG_PRESS
            else -> HapticFeedbackConstants.VIRTUAL_KEY
        }
        v.performHapticFeedback(k)
    }

    // Launchers draw a badge from the app's notifications, and Android has no
    // call that sets a count: the badge leaves with the notifications.
    override fun setAppBadge(c: SetAppBadgeCall) {}

    // Native UI.

    private fun surface(id: Long) = windows[id] as? SurfaceWindow

    override fun requestFrame(c: RequestFrameCall) { surface(c.id)?.requestFrame() }
    // Choreographer ticks at the display's rate: the content draws nothing
    // on the refreshes between the frames it asked for.
    override fun setFrameRate(c: SetFrameRateCall) {}
    override fun setTextInput(c: SetTextInputCall) { surface(c.id)?.setTextInput(c) }
    override fun setCursor(c: SetCursorCall) { surface(c.id)?.setCursor(c.cursor) }
    override fun accessibilityChanged(c: AccessibilityChangedCall) { surface(c.id)?.accessibilityChanged(c.focus) }
    override fun announce(c: AnnounceCall) {
        val view = front()?.view ?: root
        // TalkBack reads what a view announces after what it is reading.
        val manager = view.context.getSystemService(Context.ACCESSIBILITY_SERVICE) as? AccessibilityManager
        if (c.interrupt && manager?.isEnabled == true) manager.interrupt()
        view.announceForAccessibility(c.text)
    }
    override fun showMenu(c: ShowMenuCall) { surface(c.id)?.showMenu(c) }
    override fun hideMenu(c: HideMenuCall) { surface(c.id)?.hideMenu() }
    override fun setBackAvailable(c: SetBackAvailableCall) {
        surface(c.id)?.backAvailable = c.on
        updateBack()
    }
    override fun showMagnifier(c: ShowMagnifierCall) { surface(c.id)?.showMagnifier(c) }
    override fun hideMagnifier(c: HideMagnifierCall) { surface(c.id)?.hideMagnifier() }
    override fun textMetrics(c: TextMetricsCall): TextMetricsReply = Text.metrics(c)
    override fun measureText(c: MeasureTextCall): MeasureTextReply = Text.measure(c)
    override fun textAdvances(c: TextAdvancesCall): TextAdvancesReply = Text.advances(c)
    override fun measureTextRun(c: MeasureTextRunCall): MeasureTextRunReply = Text.measureRun(c)
    override fun drawText(c: DrawTextCall): DrawTextReply = Text.draw(c)
    override fun registerFont(c: RegisterFontCall): RegisterFontReply = Text.register(c)
}

/** 0xRRGGBBAA, as Go writes colors, to Android's 0xAARRGGBB. */
fun rgbaToARGB(v: Long): Int = (((v and 0xff) shl 24) or ((v ushr 8) and 0xffffff)).toInt()

fun argbToRGBA(c: Int): Long = ((c.toLong() and 0xffffff) shl 8) or ((c.toLong() ushr 24) and 0xff)
