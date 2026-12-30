package io.github.miinhho.study.model

import kotlin.math.roundToLong
import kotlinx.serialization.Serializable

// A fresh Room memory uses zero for "due immediately". It became
// reviewable at collection, so it mustn't jump ahead of overdue cards.
internal fun reviewAt(collectedAt: Long, due: Long?): Long = maxOf(collectedAt, due ?: collectedAt)
internal val Word.reviewAt: Long get() = reviewAt(collectedAt, memory?.due)

@Serializable
enum class ReviewPhase {
    NEW, LEARNING_1, LEARNING_2, RELEARNING, REVIEW;

    val isShortTerm: Boolean get() = this == LEARNING_1 || this == LEARNING_2 || this == RELEARNING
}

// Old schedules only used a short delay after Again. Preserve the recorded deadline.
fun reviewPhase(phase: ReviewPhase?, lastReview: Long?, rating: Int): ReviewPhase = phase ?: when {
    lastReview == null -> ReviewPhase.NEW
    rating == 1 -> ReviewPhase.RELEARNING
    else -> ReviewPhase.REVIEW
}

val Memory.currentPhase: ReviewPhase get() = reviewPhase(phase, lastReview, rating)

val Memory.hasConsistentPhase: Boolean
    get() = when (phase) {
        null -> true
        ReviewPhase.NEW -> lastReview == null && rating == 0
        ReviewPhase.LEARNING_1, ReviewPhase.RELEARNING -> lastReview != null && rating in 1..2
        ReviewPhase.LEARNING_2 -> lastReview != null && rating in 2..3
        ReviewPhase.REVIEW -> lastReview != null && rating in 2..4
    }

object ReviewScheduler {
    private const val MINUTE = 60_000L
    private const val DAY = 86_400_000L
    private const val MAX_DAYS = 36_500L
    private const val AGAIN = 1
    private const val HARD = 2
    private const val GOOD = 3

    fun canStudy(phase: ReviewPhase, due: Long, now: Long): Boolean =
        due <= now || (phase.isShortTerm && due - now in 1L..20 * MINUTE)

    fun grade(memory: Memory, rating: Int, now: Long): Memory {
        val state = Fsrs.next(memory, rating, now)
        val step = learningStep(memory.currentPhase, rating)
        val delay = if (step != null) {
            step.minutes * MINUTE
        } else {
            reviewDays(memory, rating, now, state.stability) * DAY
        }
        return memory.copy(
            stability = state.stability,
            difficulty = state.difficulty,
            lastReview = now,
            due = Math.addExact(now, delay),
            rating = rating,
            algorithm = Fsrs.ALGORITHM,
            parameters = Fsrs.PARAMETERS,
            phase = step?.phase ?: ReviewPhase.REVIEW,
        )
    }

    private data class Step(val phase: ReviewPhase, val minutes: Int)

    private fun learningStep(phase: ReviewPhase, rating: Int): Step? = when (phase) {
        ReviewPhase.NEW, ReviewPhase.LEARNING_1 -> when (rating) {
            AGAIN -> Step(ReviewPhase.LEARNING_1, 1)
            HARD -> Step(ReviewPhase.LEARNING_1, 6)
            GOOD -> Step(ReviewPhase.LEARNING_2, 10)
            else -> null
        }
        ReviewPhase.LEARNING_2 -> when (rating) {
            AGAIN -> Step(ReviewPhase.LEARNING_1, 1)
            HARD -> Step(ReviewPhase.LEARNING_2, 10)
            else -> null
        }
        ReviewPhase.REVIEW -> if (rating == AGAIN) Step(ReviewPhase.RELEARNING, 10) else null
        ReviewPhase.RELEARNING -> when (rating) {
            AGAIN -> Step(ReviewPhase.RELEARNING, 10)
            HARD -> Step(ReviewPhase.RELEARNING, 15)
            else -> null
        }
    }

    // At 90% retention the interval in days equals stability. Keep the long-term
    // choices ordered when rounding would otherwise offer identical intervals.
    private fun reviewDays(memory: Memory, rating: Int, now: Long, stability: Double): Long {
        var days = 0L
        for (score in HARD..rating) {
            if (score != rating && learningStep(memory.currentPhase, score) != null) continue
            val value = if (score == rating) stability else Fsrs.next(memory, score, now).stability
            days = maxOf(days + 1, value.roundToLong()).coerceAtMost(MAX_DAYS)
        }
        return days
    }
}
