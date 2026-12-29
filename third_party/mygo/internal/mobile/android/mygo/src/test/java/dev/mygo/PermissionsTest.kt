package dev.mygo

import android.Manifest
import org.junit.Assert.assertEquals
import org.junit.Test

class PermissionsTest {
    private val exact = Manifest.permission.ACCESS_FINE_LOCATION
    private val rough = Manifest.permission.ACCESS_COARSE_LOCATION
    private val camera = Manifest.permission.CAMERA

    private fun has(asked: List<String>, vararg given: String) = PluginHost.hasAll(asked.toTypedArray()) { it in given }

    /** Since Android 12 the user may let the app know only roughly where the device is. */
    @Test fun aRoughPlaceWillDo() {
        assertEquals(true, has(listOf(exact, rough), rough))
        assertEquals(true, has(listOf(exact, rough), exact, rough))
        assertEquals(false, has(listOf(exact, rough)))
        assertEquals(false, has(listOf(exact), rough))
        assertEquals(false, has(listOf(exact, rough, camera), rough))
    }

    @Test fun othersAreAllNeeded() {
        assertEquals(true, has(listOf(camera), camera))
        assertEquals(false, has(listOf(camera, Manifest.permission.RECORD_AUDIO), camera))
    }
}
