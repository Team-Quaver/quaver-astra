package dev.mygo

import android.view.InputDevice
import org.junit.Assert.assertEquals
import org.junit.Test

class PointingTest {
    @Test
    fun devices() {
        val keys = InputDevice.SOURCE_KEYBOARD
        val finger = InputDevice.SOURCE_TOUCHSCREEN
        assertEquals(Pointing(touchscreen = false, mouse = false), Pointing.of(listOf()))
        assertEquals(Pointing(touchscreen = false, mouse = false), Pointing.of(listOf(keys, InputDevice.SOURCE_DPAD, InputDevice.SOURCE_JOYSTICK)))
        // A touch screen shares its class's bit with a mouse.
        assertEquals(Pointing(touchscreen = true, mouse = false), Pointing.of(listOf(keys, finger)))
        assertEquals(Pointing(touchscreen = false, mouse = true), Pointing.of(listOf(InputDevice.SOURCE_MOUSE)))
        for (s in listOf(InputDevice.SOURCE_MOUSE, InputDevice.SOURCE_TOUCHPAD, InputDevice.SOURCE_TRACKBALL)) {
            assertEquals(Pointing(touchscreen = true, mouse = true), Pointing.of(listOf(finger, keys or s)))
        }
        // A pen's screen is one device with the fingers'.
        assertEquals(Pointing(touchscreen = true, mouse = true), Pointing.of(listOf(finger or InputDevice.SOURCE_STYLUS)))
    }
}
