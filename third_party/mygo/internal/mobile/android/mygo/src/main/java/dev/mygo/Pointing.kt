// The pointing devices of the phone, as Theme tells them.

package dev.mygo

import android.view.InputDevice

/** What points on the device: a touch screen, and a mouse, a touchpad, a trackball or a pen. */
internal data class Pointing(val touchscreen: Boolean, val mouse: Boolean) {
    companion object {
        private val FINE = intArrayOf(
            InputDevice.SOURCE_MOUSE, InputDevice.SOURCE_TOUCHPAD, InputDevice.SOURCE_TRACKBALL, InputDevice.SOURCE_STYLUS,
        )

        /** The devices connected now. */
        fun now() = of(InputDevice.getDeviceIds().toList().mapNotNull { InputDevice.getDevice(it) }.filter { !it.isVirtual }.map { it.sources })

        /**
         * What devices with these sources (InputDevice.getSources) make up. A
         * source holds the bits of its class, which others share: all of its
         * bits must be there.
         */
        fun of(devices: List<Int>) = Pointing(
            touchscreen = devices.any { it.has(InputDevice.SOURCE_TOUCHSCREEN) },
            mouse = devices.any { d -> FINE.any { d.has(it) } },
        )

        private fun Int.has(source: Int) = this and source == source
    }
}
