package io.github.miinhho.study.analytics

import com.posthog.PostHogEvent
import org.junit.Assert.*
import org.junit.Test

class StudyClientTest {
    @Test fun SDKEnrichmentAndUnapprovedEventsCannotBypassTheFilter() {
        val view = UxContext("chat", "ja", Ux.id(), 1, 0, 1)
        val fields = eventProperties(view, arrayOf("start_ms" to 149L, "control" to "single",
            "attempt_id" to Ux.id(), "signal" to "start", "step" to 2, "start" to "private text"))
            .toMutableMap()
        fields["\$device_id"] = "not-the-installation"
        fields["\$set"] = mapOf("email" to "ignored")
        val anonymous = Ux.id()
        val event = PostHogEvent("playback_started", "not-the-installation", fields)
        val result = requireNotNull(filterEvent(event, anonymous))
        assertEquals(anonymous, result.distinctId)
        val props = requireNotNull(result.properties)
        assertNotEquals(props["visit_id"], filterEvent(event, Ux.id())?.properties?.get("visit_id"))
        assertEquals(props["visit_id"], filterEvent(event, anonymous)?.properties?.get("visit_id"))
        assertEquals(100L, props["start_ms"])
        assertFalse("start" in props || "\$device_id" in props || "\$set" in props)
        assertEquals(false, props["\$process_person_profile"])
        assertEquals(true, props["\$geoip_disable"])
        assertNull(filterEvent(event.copy(event = "\$snapshot"), anonymous))
        assertNull(filterEvent(event.copy(event = "Application Opened"), anonymous))
    }

    @Test fun replayLinksOnlyConsentedMobileFramesToStudyEvents() {
        val installation = Ux.id()
        val session = Ux.id()
        val frame = PostHogEvent("\$snapshot", "device", mutableMapOf(
            "\$session_id" to session, "\$window_id" to session, "\$snapshot_source" to "mobile",
            "\$snapshot_data" to listOf(mapOf("type" to 2)), "\$device_id" to "private",
        ))
        assertNull(filterEvent(frame, installation))
        val captured = requireNotNull(filterEvent(frame, installation, replay = true))
        assertEquals(installation, captured.distinctId)
        val props = requireNotNull(captured.properties)
        assertEquals(session, props["\$session_id"])
        assertEquals(session, props["\$window_id"])
        assertFalse("\$device_id" in props)
        assertNull(filterEvent(frame.copy(properties = (props - "\$snapshot_data").toMutableMap()), installation, true))
        assertNull(filterEvent(frame.copy(properties = (props + ("\$window_id" to Ux.id())).toMutableMap()), installation, true))

        val view = UxContext("chat", "ja", Ux.id(), 1, 0, 1)
        val event = PostHogEvent("screen_viewed", "device",
            (eventProperties(view, arrayOf("entry" to "forward")) + ("\$session_id" to session)).toMutableMap())
        assertNull(filterEvent(event, installation)?.properties?.get("\$session_id"))
        assertEquals(session, filterEvent(event, installation, true)?.properties?.get("\$session_id"))
    }

    @Test fun recordingConsentOnlyAddsTheProjectConfigAndSnapshotRoutes() {
        val host = "https://us.i.posthog.com"
        val config = "https://us-assets.i.posthog.com/array/test/config"
        for (replay in listOf(false, true)) {
            fun permits(method: String, url: String) = allowedRequest(method, url, host, "test", replay)
            assertTrue(permits("POST", "$host/i/v1/analytics/events"))
            assertEquals(replay, permits("GET", config))
            assertEquals(replay, permits("POST", "$host/s/"))
            assertFalse(permits("POST", config))
            assertFalse(permits("GET", config.replace("test", "other")))
            assertFalse(permits("POST", "$host/i/v1/logs"))
            assertFalse(permits("POST", "$host/flags/"))
            assertFalse(permits("POST", "https://other.test/s/"))
        }
    }
}
