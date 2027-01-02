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
            addAll(CollectionOutcome.entries)
            addAll(GradeOutcome.entries)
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

    @Test fun requiresValidContextAndRejectsRetiredEvents() {
        assertEquals(common, safeFields("practice_opened", common + ("source" to "secret")))
        for (field in common.keys) assertNull(safeFields("practice_opened", common - field))
        assertNull(safeFields("practice_opened", common + ("visit_id" to "student")))
        assertNull(safeFields("practice_opened", common + ("lang" to "other")))
        assertNull(safeFields("practice_opened", common + ("schema_version" to 1)))
        for (name in listOf("screen_viewed", "feedback_action", "sync_action", "playback_requested")) {
            assertNull(safeFields(name, common))
        }
    }

    @Test fun acceptsOnlyTheExpectedFieldsForEachStudyAction() {
        val examples = mapOf(
            "practice_opened" to emptyMap(),
            "playback_started" to mapOf("control" to "single"),
            "expression_shown" to mapOf("meaning_kind" to "empty"),
            "meaning_exposed" to emptyMap(),
            "collection_result" to mapOf("result" to "new_example"),
            "review_started" to emptyMap(),
            "grade_result" to mapOf("result" to "saved"),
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
