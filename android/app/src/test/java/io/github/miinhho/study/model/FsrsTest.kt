package io.github.miinhho.study.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class FsrsTest {
    private val day = 86_400_000L

    @Test
    fun firstReviewUsesRatingSpecificStabilityAndOnlyAgainHasAShortStep() {
        val fresh = Memory("it", direction = "recognition")
        val options = (1..4).map { Fsrs.grade(fresh, it, 1L) }
        assertEquals(listOf(0.212, 1.2931, 2.3065, 8.2956), options.map { it.stability })
        assertEquals(listOf(600_000L, day, 2 * day, 8 * day), options.map { it.due - 1L })
        assertEquals(1.0, options.last().difficulty, 0.0)
        assertEquals(Memory("it"), fresh)
    }

    @Test
    fun matchesReferenceAcrossDelayedFailuresAndSameDayRecalls() {
        // Memory-state vectors from py-fsrs 6.3.0 Scheduler(enable_fuzzing=False).
        // Elapsed days are fixed inputs, independent of the app's 10-minute Again step.
        var memory = Memory("sense", direction = "production")
        var now = 0L
        fun check(days: Int, rating: Int, stability: Double, difficulty: Double, interval: Long) {
            now += days * day
            memory = Fsrs.grade(memory, rating, now)
            assertEquals(stability, memory.stability, 1e-10)
            assertEquals(difficulty, memory.difficulty, 1e-10)
            assertEquals(now, memory.lastReview)
            assertEquals(now + interval, memory.due)
            assertEquals(rating, memory.rating)
            assertEquals("production", memory.direction)
            assertEquals("FSRS-6", memory.algorithm)
            assertEquals("default-v1", memory.parameters)
        }
        check(0, 3, 2.3065, 2.118103970459016, 2 * day)
        check(2, 2, 7.513320366762569, 4.752858488532557, 8 * day)
        check(10, 4, 48.749086079092876, 2.984736681491411, 49 * day)
        check(30, 1, 2.792461119923656, 7.679359020293631, 600_000L)
        check(0, 3, 2.792461119923656, 7.666908030570175, 3 * day)
        check(2, 1, 0.6255833090321937, 9.218356903970646, 600_000L)
        check(0, 4, 1.1662227257511286, 8.942396575142748, day)
    }

    @Test
    fun delayedGoodRecallGrowsStabilityBetweenHardAndEasy() {
        val initial = Fsrs.grade(Memory("ride"), 3, 1L)
        val (hard, good, easy) = (2..4).map { Fsrs.grade(initial, it, initial.due) }
        assertTrue(good.stability > initial.stability)
        assertTrue(hard.stability < good.stability && good.stability < easy.stability)
        assertTrue(hard.due < good.due && good.due < easy.due)
    }

    @Test
    fun repeatedLapsesKeepStabilityPositiveAndBoundDifficulty() {
        var memory = Memory("go")
        repeat(100) {
            memory = Fsrs.grade(memory, 1, memory.due)
            assertTrue(memory.stability >= 0.001)
            assertTrue(memory.difficulty in 1.0..10.0)
        }
        assertEquals(0.001, memory.stability, 0.0)
        assertThrows(IllegalArgumentException::class.java) { Fsrs.grade(memory, 0, memory.due) }
        assertThrows(IllegalArgumentException::class.java) { Fsrs.grade(memory, 5, memory.due) }
    }
}
