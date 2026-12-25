package dev.mygo

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder

// KeepRunningService is Power.KeepRunning's: a short foreground service,
// which keeps the app's process running about 3 minutes once it goes to the
// background, its notification saying why. Android ends it at its timeout,
// and the app's last release stops it before.
class KeepRunningService : Service() {
    companion object {
        const val REASON = "dev.mygo.keepRunning.reason"
        private const val CHANNEL = "mygo.keepRunning"
        private const val ID = 0x6d79676f // "mygo"
    }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val nm = getSystemService(NotificationManager::class.java)
        val name = applicationInfo.loadLabel(packageManager).toString()
        if (nm.getNotificationChannel(CHANNEL) == null) {
            nm.createNotificationChannel(NotificationChannel(CHANNEL, name, NotificationManager.IMPORTANCE_LOW))
        }
        // A tap brings the app back.
        val open = Intent(this, MyGoActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP)
        val n = Notification.Builder(this, CHANNEL)
            .setSmallIcon(applicationInfo.icon)
            .setContentTitle(name)
            .setContentText(intent?.getStringExtra(REASON).orEmpty())
            .setContentIntent(PendingIntent.getActivity(this, ID, open, PendingIntent.FLAG_IMMUTABLE))
            .setOngoing(true)
            .build()
        try {
            if (Build.VERSION.SDK_INT >= 34) {
                startForeground(ID, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_SHORT_SERVICE)
            } else {
                startForeground(ID, n)
            }
        } catch (e: Exception) {
            // Started where Android allows no foreground service.
            android.util.Log.w("mygo", "Power.KeepRunning: ${e.message}")
            stopSelf()
        }
        return START_NOT_STICKY
    }

    // A short service that outlives its time must stop, or Android ends
    // the app.
    override fun onTimeout(startId: Int) {
        stopSelf()
    }
}
