package io.github.miinhho.study.analytics

import org.junit.Assert.*
import org.junit.Test

class AllowedTest {
    private val common = eventProperties(UxContext("ja", Ux.id(), 0) { _, _ -> }, emptyMap())

    @Test fun allTypedEventsSurviveTheSdkAllowlist() {
        val events = buildList<StudyEvent> {
            addAll(VisitStart.entries)
            addAll(PlaybackControl.entries)
            addAll(ExpressionShown.entries)
            add(MeaningExposed)
            CollectionOutcome.entries.forEach { add(Collected(it, "practice", "word")) }
            add(Collected(CollectionOutcome.NewExample, "grammar", "chunk"))
            add(CompletionChanged(true))
            add(CompletionChanged(false))
            GradeOutcome.entries.forEach { add(Graded(it, "word", 3)) }
            for (scope in SearchScope.entries) {
                add(SearchResultOpened(scope))
                add(SearchResultsShown(scope, true))
                add(SearchResultsShown(scope, false))
            }
        }
        for (event in events) {
            val (name, fields) = event.payload()
            assertEquals(common + fields, safeFields(name, common + fields))
        }
    }

    @Test fun communicationTimingHasNoLearningContextAndKeepsLongRequests() {
        var now = 100L
        val recorded = mutableListOf<StudyEvent>()
        val context = UxContext("", "", 0) { _, event -> recorded.add(event) }
        for (operation in Operation.entries) {
            val timer = RequestTimer(operation, context) { now }
            now += 75000
            timer.finish(null)
            val (name, fields) = recorded.removeAt(0).payload()
            assertEquals("external_request", name)
            assertEquals(75000L, fields["duration_ms"])
            val expected = common - "lang" - "visit_id" + fields
            assertEquals(expected, safeFields(name, common + fields))
            assertNull(safeFields(name, expected + ("operation" to "secret")))
            assertNull(safeFields(name, expected + ("duration_ms" to -1)))
        }
        fun finish(error: Exception) = RequestTimer(Operation.AUTH, context) { now }.finish(error)
        finish(java.util.concurrent.CancellationException())
        finish(java.net.SocketTimeoutException())
        finish(IllegalStateException("private"))
        assertEquals(listOf("timeout", "error"), recorded.map { it.payload().fields["result"] })
        assertNull(safeFields("language_switched", common + mapOf(
            "target" to "books", "duration_ms" to 56, "result" to "ready",
        )))
    }

    @Test fun requiresValidContextAndRejectsRetiredEvents() {
        assertEquals(common, safeFields("meaning_exposed", common + ("source" to "secret")))
        for (field in common.keys) assertNull(safeFields("meaning_exposed", common - field))
        assertNull(safeFields("meaning_exposed", common + ("visit_id" to "student")))
        assertNull(safeFields("meaning_exposed", common + ("lang" to "other")))
        assertNull(safeFields("meaning_exposed", common + ("schema_version" to 1)))
        for (name in listOf("screen_viewed", "feedback_action", "sync_action", "playback_requested")) {
            assertNull(safeFields(name, common))
        }
    }

    @Test fun acceptsOnlyTheExpectedFieldsForEachStudyAction() {
        val examples = mapOf(
            "practice_opened" to mapOf("entry" to "completed"),
            "playback_started" to mapOf("control" to "single"),
            "expression_shown" to mapOf("meaning_kind" to "empty"),
            "meaning_exposed" to emptyMap(),
            "collection_result" to mapOf("result" to "new_example", "origin" to "practice", "item_type" to "manual"),
            "review_started" to mapOf("review_type" to "sentence"),
            "grade_result" to mapOf("result" to "saved", "review_type" to "kanji", "rating" to 2),
            "search_results_shown" to mapOf("scope" to "books", "state" to "zero"),
            "search_result_opened" to mapOf("scope" to "practice"),
        )
        for ((event, fields) in examples) {
            val expected = common + fields
            assertEquals(expected, safeFields(event, expected + ("term" to "secret")))
            for (field in fields.keys) {
                assertNull(safeFields(event, expected - field))
                assertNull(safeFields(event, expected + (field to "secret")))
            }
        }
        assertNull(safeFields("grade_result", common + ("result" to "new_word")))
    }
}
