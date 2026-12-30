package io.github.miinhho.study.analytics

import java.util.UUID
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class AllowedTest {
    private fun id() = UUID.randomUUID().toString()

    private val common = mapOf<String, Any>(
        "product" to "study_android", "schema_version" to 1, "build_number" to 1009,
        "app_version" to "0.1.9", "screen" to "chat", "lang" to "ja",
        "visit_id" to id(), "view_no" to 1, "event_id" to id(), "environment" to "production",
    )

    @Test
    fun everyCommonFieldIsRequiredAndMustMatchItsTypeAndVocabulary() {
        val event = "screen_viewed"
        val fields = common + mapOf("from" to "practice_home", "entry" to "forward")
        assertEquals(fields, safeFields(event, fields))
        for (key in common.keys) {
            assertNull(key, safeFields(event, fields - key))
            assertNull(key, safeFields(event, fields + (key to "private input")))
        }
        assertNull(safeFields(event, fields + ("app_version" to "0.1.9-private")))
        assertNull(safeFields(event, fields + ("schema_version" to 2)))
        assertNull(safeFields(event, fields + ("view_no" to 1.0)))
        assertNull(safeFields(event, fields + ("build_number" to 0)))
        assertNull(safeFields(event, fields + ("visit_id" to id().replace("-", ""))))
        assertNull(safeFields("unknown_event", fields))
        assertNull(safeFields("\$screen", fields))
    }

    @Test
    fun removesSdkAndFreeFormDataEvenWhenMixedWithValidEventProperties() {
        val fields = common + mapOf(
            "attempt_id" to id(), "selection_id" to id(), "step" to 2, "result" to "new_example",
        )
        val extras = mapOf(
            "\$ip" to "192.0.2.1", "\$set" to mapOf("email" to "private"), "\$device_id" to id(),
            "practice_id" to id(), "word_id" to id(), "text" to "private", "meaning" to "private",
            "selection" to listOf("private"), "action" to "save", "query_id" to id(),
        )
        assertEquals(fields, safeFields("collection_result", fields + extras))
        assertEquals(common, safeFields("source_link_action", fields + extras))
    }

    @Test
    fun onlyEventSpecificEnumsBooleansAndBoundedNumbersAreAllowed() {
        val fields = common + mapOf(
            "attempt_id" to id(), "control" to "single", "accepted" to true,
            "speed" to 1.2f, "previous" to "paused", "step" to 1,
        )
        assertEquals(fields, safeFields("playback_requested", fields))
        val unsafe = common + mapOf(
            "accepted" to "true", "control" to "private", "attempt_id" to "word-id", "speed" to Double.NaN,
            "step" to -1, "previous" to mapOf("key" to "value"),
        )
        assertEquals(common, safeFields("playback_requested", unsafe))
        assertEquals(common, safeFields("collection_result", common + ("result" to "saved")))
        assertEquals(common, safeFields("playback_started", common + ("start_ms" to 600_001L)))
        val upper = common + ("start_ms" to 600_000L)
        assertEquals(upper, safeFields("playback_started", upper))
    }
}
