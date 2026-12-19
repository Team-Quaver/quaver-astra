package dev.mygo

import android.content.Context
import android.hardware.Sensor
import android.hardware.SensorEvent
import android.hardware.SensorEventListener
import android.hardware.SensorManager
import org.json.JSONObject

class SensorsPlugin : MyGoPlugin {
    private val manager get() = PluginHost.context.getSystemService(Context.SENSOR_SERVICE) as SensorManager
    private val listeners = HashMap<String, SensorEventListener>()
    // The intervals of the calls of Watch that go on, by sensor, which share its listener.
    private val watches = HashMap<String, HashMap<Long, Int>>()

    private fun type(name: String) = when (name) {
        "accelerometer" -> Sensor.TYPE_ACCELEROMETER
        "gyroscope" -> Sensor.TYPE_GYROSCOPE
        "magnetometer" -> Sensor.TYPE_MAGNETIC_FIELD
        else -> -1
    }

    /** Listens to a sensor as often as the watch of the shortest interval asks, and no more once none is left. */
    private fun listen(name: String, s: Sensor?) {
        listeners.remove(name)?.let { manager.unregisterListener(it) }
        val every = watches[name]?.values?.minOrNull() ?: return
        val l = object : SensorEventListener {
            override fun onAccuracyChanged(s: Sensor?, a: Int) {}
            override fun onSensorChanged(e: SensorEvent) {
                PluginHost.emit("sensors", name, JSONObject().put("X", e.values[0].toDouble()).put("Y", e.values[1].toDouble())
                    .put("Z", e.values[2].toDouble()).put("T", System.currentTimeMillis()))
            }
        }
        listeners[name] = l
        manager.registerListener(l, s, every * 1000)
    }

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        val name = args.optString("sensor")
        val s = manager.getDefaultSensor(type(name))
        when (method) {
            "start" -> {
                if (s == null) {
                    reply.failure(PluginFailure("NoSensor", name))
                    return
                }
                watches.getOrPut(name) { HashMap() }[args.optLong("watch")] = args.optInt("intervalMs", 100)
                listen(name, s)
                reply.success(null)
            }
            "stop" -> {
                if (watches[name]?.remove(args.optLong("watch")) != null) listen(name, s)
                reply.success(null)
            }
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }
}
