package dev.mygo

import android.content.Intent
import android.content.res.Configuration
import android.os.Bundle
import androidx.activity.BackEventCompat
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.core.view.WindowCompat

/**
 * The app's one Activity. Go and the app's windows live in the process,
 * not the Activity: an Activity Android makes again takes them over.
 */
class MyGoActivity : ComponentActivity() {
    private var lastConfig: Configuration? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        DevLibrary.find(this)
        HostImpl.applyNightMode(this)
        super.onCreate(savedInstanceState)
        WindowCompat.setDecorFitsSystemWindows(window, false)
        lastConfig = Configuration(resources.configuration)
        HostImpl.restoring = HostImpl.restoring || savedInstanceState != null
        HostImpl.attach(this)
        HostImpl.applyBars()
        HostImpl.activityCreated()
        holdSplash()
        val back = object : OnBackPressedCallback(false) {
            override fun handleOnBackPressed() {
                // Back the app does not take leaves it running, as the
                // system's launcher does with apps it goes back from.
                if (!HostImpl.back()) moveTaskToBack(true)
            }

            // Predictive back: the page follows the gesture.
            private fun gesture(phase: String, progress: Double) {
                (HostImpl.front() as? SurfaceWindow)?.let { Go.send(Event.backGesture(it.id, phase, progress)) }
            }
            override fun handleOnBackStarted(e: BackEventCompat) = gesture("started", 0.0)
            override fun handleOnBackProgressed(e: BackEventCompat) = gesture("progress", e.progress.toDouble())
            override fun handleOnBackCancelled() = gesture("cancelled", 0.0)
        }
        onBackPressedDispatcher.addCallback(this, back)
        HostImpl.backCallback = back
        // The windows an Activity takes over are shown once its decor is attached.
        window.decorView.post { HostImpl.updateBack() }
        HostImpl.startGo(this, intent)
        openIntent(intent, openURL = savedInstanceState == null)
    }

    /**
     * The system's splash stays until the window first draws: holding that back
     * until the app has drawn leaves no moment of an empty surface, black on a
     * cold start, and on each Activity after it in a process kept alive, whose
     * surfaces Go draws on anew (HostImpl.activityCreated). The surface's own
     * draw waits for Go's frame on it too (SurfaceWindow's
     * surfaceRedrawNeededAsync). What shows no first frame goes on after a while.
     */
    private fun holdSplash() {
        val content = findViewById<android.view.View>(android.R.id.content)
        val until = android.os.SystemClock.uptimeMillis() + SurfaceWindow.FIRST_FRAME_WAIT_MS
        content.viewTreeObserver.addOnPreDrawListener(object : android.view.ViewTreeObserver.OnPreDrawListener {
            override fun onPreDraw(): Boolean {
                if (!HostImpl.drew && android.os.SystemClock.uptimeMillis() < until) return false
                content.viewTreeObserver.removeOnPreDrawListener(this)
                return true
            }
        })
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        openIntent(intent, openURL = true)
    }

    private fun openIntent(intent: Intent?, openURL: Boolean) {
        intent ?: return
        PluginHost.onIntent?.invoke(intent)
        // A notification tapped, or its foreground action: once, as the
        // Activity is made again with the same Intent after Android ends
        // the process. Android leaves a notification whose action was
        // tapped: it goes, as on other systems.
        intent.getStringExtra("mygo.notification")?.let { id ->
            val action = intent.getStringExtra("mygo.notification.action")
            intent.removeExtra("mygo.notification")
            intent.removeExtra("mygo.notification.action")
            if (action != null) {
                HostImpl.cancelNotification(this, id)
                Go.send(Event.notificationAction(0, id, action))
            } else {
                Go.send(Event.notificationClicked(id))
            }
        }
        if (openURL) HostImpl.openIntent(intent)
    }

    override fun onResume() {
        super.onResume()
        Go.ask(Event.background(false))
        Go.send(Event.active(true))
    }

    override fun onPause() {
        Go.send(Event.active(false))
        super.onPause()
    }

    override fun onStop() {
        Go.ask(Event.background(true))
        super.onStop()
    }

    /** The app chose another night mode, below Android 12. */
    fun nightModeChanged() {
        if (HostImpl.applyNightMode(this)) onConfigurationChanged(Configuration(resources.configuration))
    }

    override fun onConfigurationChanged(config: Configuration) {
        // The system's change brings the system's night mode back.
        val c = if (HostImpl.applyNightMode(this)) Configuration(resources.configuration) else config
        super.onConfigurationChanged(c)
        val old = lastConfig
        lastConfig = Configuration(c)
        if (old == null) return
        val diff = old.diff(c)
        if (diff and (ActivityInfoChanges.UI_MODE or ActivityInfoChanges.FONT_SCALE) != 0) {
            HostImpl.applyBars()
            Navigation.themeChanged()
            Go.send(Event.themeChanged())
        }
        if (diff and ActivityInfoChanges.LOCALE != 0) Go.send(Event.localeChanged())
    }

    override fun onLowMemory() {
        super.onLowMemory()
        Text.trim()
        Go.send(Event.memoryWarning())
    }

    override fun onTrimMemory(level: Int) {
        super.onTrimMemory(level)
        // Running low (Android 13 and earlier), or in the background LRU list
        // (Android 14+ stopped delivering TRIM_MEMORY_MODERATE and above,
        // leaving TRIM_MEMORY_BACKGROUND as the background trim signal).
        @Suppress("DEPRECATION")
        val low = level == TRIM_MEMORY_RUNNING_LOW || level == TRIM_MEMORY_RUNNING_CRITICAL || level >= TRIM_MEMORY_BACKGROUND
        if (low || level >= TRIM_MEMORY_UI_HIDDEN) Text.trim()
        if (low) Go.send(Event.memoryWarning())
    }

    override fun onDestroy() {
        HostImpl.detach(this)
        super.onDestroy()
    }

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        HostImpl.activityResult(requestCode, resultCode, data)
    }

    override fun onRequestPermissionsResult(requestCode: Int, permissions: Array<String>, results: IntArray) {
        super.onRequestPermissionsResult(requestCode, permissions, results)
        HostImpl.permissionsResult(requestCode, results)
    }
}

/** ActivityInfo's configuration change bits, as Configuration.diff gives them. */
private object ActivityInfoChanges {
    const val LOCALE = android.content.pm.ActivityInfo.CONFIG_LOCALE
    const val UI_MODE = android.content.pm.ActivityInfo.CONFIG_UI_MODE
    const val FONT_SCALE = android.content.pm.ActivityInfo.CONFIG_FONT_SCALE
}
