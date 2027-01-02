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
            add(LanguageChanged("settings", 175, true))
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

    @Test fun onlyTheLastRequestedLanguageReportsOnceAtCommit() {
        var now = 100L
        val recorded = mutableListOf<StudyEvent>()
        val timing = LanguageSwitch({ now }) { lang ->
            UxContext(lang, Ux.id(), 0) { _, event -> recorded.add(event) }
        }
        timing.start("ja", "kanji")
        now += 20
        timing.start("en", "books")
        timing.ready("ja", true)
        now += 30
        timing.ready("en", true)
        timing.ready("en", true)
        timing.start("ja", "grammar")
        timing.cancel()
        timing.ready("ja", false)
        assertEquals(listOf(LanguageChanged("books", 30, true)), recorded)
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
            "language_switched" to mapOf("target" to "books", "duration_ms" to 56, "result" to "ready"),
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
