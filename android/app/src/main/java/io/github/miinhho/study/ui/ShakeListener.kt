package io.github.miinhho.study.ui

import android.hardware.Sensor
import android.hardware.SensorEvent
import android.hardware.SensorEventListener
import android.hardware.SensorManager
import androidx.compose.runtime.Composable
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.compose.LifecycleResumeEffect

@Composable
internal fun ShakeListener(open: () -> Unit) {
    val sensors = LocalContext.current.getSystemService(SensorManager::class.java) ?: return
    LifecycleResumeEffect(sensors, open) {
        val detector = ShakeDetector()
        val listener = object : SensorEventListener {
            override fun onSensorChanged(event: SensorEvent) {
                val (x, y, z) = event.values
                val gravity = SensorManager.GRAVITY_EARTH
                val gSquared = (x * x + y * y + z * z) / (gravity * gravity)
                if (detector.sample(event.timestamp / 1_000_000, gSquared)) open()
            }

            override fun onAccuracyChanged(sensor: Sensor?, accuracy: Int) = Unit
        }
        sensors.getDefaultSensor(Sensor.TYPE_ACCELEROMETER)?.let {
            sensors.registerListener(listener, it, SensorManager.SENSOR_DELAY_GAME)
        }
        onPauseOrDispose { sensors.unregisterListener(listener) }
    }
}

// Require distinct peaks with a return toward gravity between them.
internal class ShakeDetector {
    private var armed = true
    private var peaks = 0
    private var first = 0L
    private var next = 0L

    fun sample(ms: Long, gSquared: Float): Boolean {
        if (gSquared < 1.5f * 1.5f) armed = true
        if (!armed || gSquared < 2.4f * 2.4f || ms < next) return false
        armed = false
        if (peaks == 0 || ms - first > 750) {
            first = ms
            peaks = 0
        }
        if (++peaks < 3) {
            next = ms + 80
            return false
        }
        peaks = 0
        next = ms + 2_000
        return true
    }
}
