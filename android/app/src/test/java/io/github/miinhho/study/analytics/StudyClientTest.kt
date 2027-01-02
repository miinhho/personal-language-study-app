package io.github.miinhho.study.analytics

import com.posthog.PostHogEvent
import java.io.IOException
import org.junit.Assert.*
import org.junit.Rule
import org.junit.rules.TemporaryFolder
import org.junit.Test

class StudyClientTest {
    @get:Rule val cache = TemporaryFolder()

    @Test fun delayedQueueWriteCannotRecreateRevokedDataOrDeleteTheNewQueue() {
        val directory = cache.newFolder(Ux.id())
        var active = true
        val guard = QueueWriteGuard(directory) { active }
        val file = directory.resolve("token/item.event")
        file.parentFile!!.mkdirs()
        guard.encrypt(file.outputStream()).use { it.write(42) }
        assertEquals(42, guard.decrypt(file.inputStream()).use { it.read() })

        active = false
        clearAnalyticsDirectory(directory)
        val current = cache.newFolder(Ux.id()).resolve("item.event")
        current.writeText("pending")
        // First SDK write starts after revocation, opening a file before the stream hook.
        file.parentFile!!.mkdirs()
        val stream = file.outputStream()
        assertThrows(IOException::class.java) { guard.encrypt(stream) }
        assertThrows(IOException::class.java) { stream.write(42) }
        assertFalse(directory.exists())
        assertEquals("pending", current.readText())
    }

    @Test fun SDKEnrichmentAndUnapprovedEventsCannotBypassTheFilter() {
        val view = UxContext("ja", Ux.id(), 1) { _, _ -> }
        val fields = eventProperties(view, mapOf("start_ms" to 149L, "control" to "single",
            "attempt_id" to Ux.id(), "signal" to "start", "step" to 2, "start" to "private text"))
            .toMutableMap()
        fields["\$device_id"] = "not-the-installation"
        fields["\$set"] = mapOf("email" to "ignored")
        val anonymous = Ux.id()
        fields["\$session_id"] = Ux.id()
        val event = PostHogEvent("playback_started", "not-the-installation", fields)
        val result = requireNotNull(filterEvent(event, anonymous))
        assertEquals(anonymous, result.distinctId)
        val props = requireNotNull(result.properties)
        assertNotEquals(props["visit_id"], filterEvent(event, Ux.id())?.properties?.get("visit_id"))
        assertEquals(props["visit_id"], filterEvent(event, anonymous)?.properties?.get("visit_id"))
        assertFalse("\$session_id" in props)
        assertFalse("start_ms" in props || "attempt_id" in props)
        assertFalse("start" in props || "\$device_id" in props || "\$set" in props)
        assertEquals(false, props["\$process_person_profile"])
        assertEquals(true, props["\$geoip_disable"])
        assertNull(filterEvent(event.copy(event = "\$snapshot"), anonymous))
        assertNull(filterEvent(event.copy(event = "Application Opened"), anonymous))
    }
}
