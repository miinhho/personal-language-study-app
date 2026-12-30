package io.github.miinhho.study.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ReviewSchedulerTest {
    private val minute = 60_000L
    private val day = 86_400_000L
    private val fresh = Memory("word")

    @Test
    fun learningRequiresTwoGoodAnswersAndAgainRestartsTheSteps() {
        val first = fresh.answer(1, ReviewPhase.LEARNING_1, minute)
        first.answer(1, ReviewPhase.LEARNING_1, minute)
        fresh.answer(2, ReviewPhase.LEARNING_1, 6 * minute)
        val hard = first.answer(2, ReviewPhase.LEARNING_1, 6 * minute)
        val second = hard.answer(3, ReviewPhase.LEARNING_2, 10 * minute)
        second.answer(1, ReviewPhase.LEARNING_1, minute)
        second.answer(2, ReviewPhase.LEARNING_2, 10 * minute)
        second.answer(3, ReviewPhase.REVIEW, day)
        second.answer(4, ReviewPhase.REVIEW, 2 * day)
        fresh.answer(3, ReviewPhase.LEARNING_2, 10 * minute).answer(3, ReviewPhase.REVIEW, 2 * day)
        fresh.answer(4, ReviewPhase.REVIEW, 8 * day)
    }

    @Test
    fun forgettingAMatureCardStartsOneRelearningStep() {
        val mature = fresh.answer(4, ReviewPhase.REVIEW, 8 * day)
        val forgotten = mature.answer(1, ReviewPhase.RELEARNING, 10 * minute)
        val missed = forgotten.answer(1, ReviewPhase.RELEARNING, 10 * minute)
        val hard = missed.answer(2, ReviewPhase.RELEARNING, 15 * minute)
        hard.answer(3, ReviewPhase.REVIEW, day)
        hard.answer(4, ReviewPhase.REVIEW, 2 * day)
    }

    @Test
    fun learnAheadOnlyAppliesToPendingSteps() {
        val now = day
        for (phase in ReviewPhase.entries) {
            assertTrue(ReviewScheduler.canStudy(phase, now, now))
            assertFalse(ReviewScheduler.canStudy(phase, now + 20 * minute + 1, now))
        }
        assertTrue(ReviewScheduler.canStudy(ReviewPhase.RELEARNING, now + 20 * minute, now))
        assertTrue(ReviewScheduler.canStudy(ReviewPhase.LEARNING_1, now + minute, now))
        assertTrue(ReviewScheduler.canStudy(ReviewPhase.LEARNING_2, now + 10 * minute, now))
        assertFalse(ReviewScheduler.canStudy(ReviewPhase.NEW, now + 1, now))
        assertFalse(ReviewScheduler.canStudy(ReviewPhase.REVIEW, now + 1, now))
    }

    @Test
    fun oldSchedulesRetainLongIntervalsExceptAfterAgain() {
        val old = fresh.copy(lastReview = 1L, stability = 0.212, difficulty = 6.4133, rating = 1, due = 600_001L)
        assertEquals(ReviewPhase.NEW, fresh.currentPhase)
        assertEquals(ReviewPhase.RELEARNING, old.currentPhase)
        old.answer(3, ReviewPhase.REVIEW, day)
        assertEquals(ReviewPhase.REVIEW, old.copy(rating = 2, due = day).currentPhase)
        assertFalse(old.copy(phase = ReviewPhase.REVIEW).hasConsistentPhase)
        assertFalse(fresh.copy(phase = ReviewPhase.LEARNING_1).hasConsistentPhase)
    }

    private fun Memory.answer(score: Int, expected: ReviewPhase, interval: Long): Memory =
        ReviewScheduler.grade(this, score, due).also {
            assertEquals(expected, it.phase)
            assertEquals(due + interval, it.due)
            assertTrue(it.hasConsistentPhase)
        }
}
