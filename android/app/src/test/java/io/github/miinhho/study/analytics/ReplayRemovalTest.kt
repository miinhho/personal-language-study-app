package io.github.miinhho.study.analytics

import android.app.Application
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class ReplayRemovalTest {
    @Test fun upgradeDropsOnlyPendingRecordingsAndKeepsAnalyticsConsent() {
        val app = RuntimeEnvironment.getApplication()
        val prefs = app.getSharedPreferences("study_analytics", 0)
        val installation = Ux.id()
        val replay = Ux.id()
        prefs.edit().putString("installation", installation).putString("replay", replay).commit()
        val cache = app.cacheDir.resolve("study-analytics")
        val frame = cache.resolve("replay/$replay/token/frame.event")
        val buffer = cache.resolve("replay/$replay-buffer/token/buffer.event")
        val event = cache.resolve("$installation/token/action.event")
        for (file in listOf(frame, buffer, event)) {
            file.parentFile!!.mkdirs()
            file.writeText("pending")
        }

        repeat(2) { discardLegacyReplay(app.cacheDir, prefs) }

        assertFalse(cache.resolve("replay").exists())
        assertFalse(prefs.contains("replay"))
        assertEquals(installation, prefs.getString("installation", null))
        assertEquals("pending", event.readText())
    }
}
