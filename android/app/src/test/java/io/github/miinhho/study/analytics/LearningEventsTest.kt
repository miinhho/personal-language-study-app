package io.github.miinhho.study.analytics

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class LearningEventsTest {
    private val context = eventProperties(UxContext("ja", Ux.id(), 0) { _, _ -> }, emptyMap())

    @Test fun completionUsesTheSameTypeAsTheOpening() {
        for (start in listOf(VisitStart.Review, VisitStart.Kanji, VisitStart.Sentence)) {
            val completed = ReviewCompleted(start).payload()
            assertEquals("review_completed", completed.name)
            assertEquals(start.payload().fields, completed.fields)
            checkPayload(completed)
        }
    }

    @Test fun originalMatchAndResetAreIndependentOfTheSelfGrade() {
        val checked = SentenceChecked(matched = false, reset = true).payload()
        assertEquals(mapOf("result" to "different", "reset" to "yes"), checked.fields)
        checkPayload(checked)
        checkPayload(SentenceChecked(matched = true, reset = false).payload())
    }

    @Test fun aSourceJumpDoesNotLookLikeReadingFromTheBeginning() {
        for (example in listOf(false, true)) {
            val opened = if (example) VisitStart.GrammarExample else VisitStart.Grammar
            val end = GrammarEndReached(example).payload()
            assertEquals(opened.payload().fields, end.fields)
            checkPayload(end)
        }
        checkPayload(GrammarResumed.payload())
        checkPayload(GrammarNavigated(forward = true).payload())
        checkPayload(GrammarNavigated(forward = false).payload())
    }

    private fun checkPayload(payload: Payload) {
        val expected = context + payload.fields
        assertEquals(expected, safeFields(payload.name, expected + ("text" to "private")))
        for (field in payload.fields.keys) {
            assertNull(safeFields(payload.name, expected + (field to "private")))
        }
    }
}
