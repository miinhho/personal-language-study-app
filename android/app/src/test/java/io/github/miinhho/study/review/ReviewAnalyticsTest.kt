package io.github.miinhho.study.review

import io.github.miinhho.study.data.StudyRepository.GradeResult
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.ReviewPhase
import io.github.miinhho.study.model.Word
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Test

class ReviewAnalyticsTest {
    private var time = 0L
    private var token = 0
    private val records = mutableListOf<Pair<String, Map<String, Any?>>>()
    private val analytics = ReviewAnalytics(
        folder = true, clock = { time }, id = { "id-${token++}" },
        snapshot = { ReviewEvents { name, fields -> records.add(name to fields.toMap()) } },
    )
    private val memory = Memory("private-id")
    private val prompt = ReviewUiState.Card(
        Word(memory.wordId, "ja", "private-lemma", "private-sense", "private-meaning",
            1L, "private-day", emptyList(), memory),
        0, 1, emptyList(),
    )
    private val answer = prompt.copy(answer = ReviewAnswer(null, null, emptyList()))

    private fun events(name: String) = records.filter { it.first == name }.map { it.second }

    @Test fun aLinkedExampleAndRecompositionKeepTheSameTurnAndStopTheClock() {
        analytics.show(prompt)
        analytics.show(prompt.copy(speed = 0.8f))
        time = 900
        analytics.reveal("card")
        analytics.reveal("button")
        time = 1100
        analytics.show(answer)
        time = 1200
        analytics.help("original")
        analytics.pause()
        time = 10_000
        analytics.show(answer)
        time = 10_500
        analytics.grade(memory)(GradeResult.SAVED)
        val shown = events("review_answer_shown").single()
        assertEquals("card", shown["via"])
        assertEquals(900L, shown["think_ms"])
        assertEquals(200L, shown["render_ms"])
        val grade = events("grade_requested").single()
        assertEquals(600L, grade["answer_visible_ms"])
        assertEquals(events("review_card_shown").single()["turn_id"], grade["turn_id"])
        assertEquals(events("review_help_used").single()["turn_id"], grade["turn_id"])
        assertFalse(records.toString().contains("private-"))
    }

    @Test fun aRestoredAnswerIsNotAnotherRevealAndTheFinalWriteMayReturnAfterTheQueueEmpties() {
        analytics.show(answer)
        assertEquals(true, events("review_card_shown").single()["answer_restored"])
        assertEquals(0, events("review_answer_shown").size)
        val first = analytics.grade(memory)
        val second = analytics.grade(memory)
        analytics.show(ReviewUiState.Complete(1, false))
        second(GradeResult.STALE)
        assertEquals(0, events("review_ended").size)
        first(GradeResult.SAVED)
        analytics.finish("unknown")
        assertEquals(listOf("stale", "saved"), events("grade_result").map { it["result"] })
        assertEquals(events("grade_requested").map { it["attempt_id"] }.reversed(),
            events("grade_result").map { it["attempt_id"] })
        val summary = events("review_ended").single()
        assertEquals("queue_empty", summary["reason"])
        assertEquals(1, summary["saved_count"])
        assertEquals(1, summary["completed_count"])
    }

    @Test fun repeatedLearningStepsAndRejectedGradesDoNotCountAsCompleted() {
        analytics.show(answer)
        analytics.grade(memory)(GradeResult.SAVED)
        val next = memory.copy(lastReview = 20L, phase = ReviewPhase.LEARNING_1)
        analytics.show(answer.copy(word = prompt.word.copy(memory = next)))
        analytics.grade(next)(GradeResult.NOT_DUE)
        analytics.grade(next)(null)
        analytics.finish("back")
        assertEquals(listOf(false, true), events("review_card_shown").map { it["seen_in_visit"] })
        assertEquals(listOf("saved", "not_due", "error"), events("grade_result").map { it["result"] })
        assertEquals(0, events("review_ended").single()["completed_count"])
        assertEquals(1, events("review_ended").single()["saved_count"])
    }

    @Test fun aCancelledBackPreviewOnlyPausesAndCommittedBackSurvivesViewModelCleanup() {
        analytics.show(answer)
        analytics.pause()
        analytics.show(answer)
        assertEquals(0, events("review_ended").size)
        val result = analytics.grade(memory)
        analytics.finish("back")
        analytics.finish("unknown")
        result(GradeResult.SAVED)
        val summary = events("review_ended").single()
        assertEquals("back", summary["reason"])
        assertEquals(1, summary["saved_count"])
    }

    @Test fun anEmptyStartNeverCountsAsFinishingReview() {
        analytics.show(ReviewUiState.Complete(0, true))
        analytics.show(ReviewUiState.Complete(0, false))
        assertEquals("empty", events("review_started").single()["initial_state"])
        assertEquals("initial_empty", events("review_ended").single()["reason"])
    }
}
