package io.github.miinhho.study.model

import kotlin.math.exp
import kotlin.math.pow
import kotlin.math.round
import kotlinx.serialization.Serializable

@Serializable
data class Memory(
    val wordId: String,
    val direction: String = "recognition",
    val stability: Double = 0.0,
    val difficulty: Double = 0.0,
    val lastReview: Long? = null,
    val due: Long = 0L,
    val rating: Int = 0,
    val algorithm: String = Fsrs.ALGORITHM,
    val parameters: String = Fsrs.PARAMETERS,
)

/**
 * FSRS-6 with default weights, 90% retention, no fuzz or auxiliary signals.
 * https://github.com/open-spaced-repetition/awesome-fsrs/wiki/The-Algorithm
 * Stability is measured in days. Timestamps are Unix milliseconds.
 */
object Fsrs {
    const val ALGORITHM = "FSRS-6"
    const val PARAMETERS = "default-v1"
    private const val DAY = 86_400_000L
    private const val AGAIN = 1
    private const val HARD = 2
    private const val GOOD = 3
    private const val EASY = 4

    private val w = doubleArrayOf(
        0.212, 1.2931, 2.3065, 8.2956, 6.4133, 0.8334, 3.0194, 0.001, 1.8722,
        0.1666, 0.796, 1.4835, 0.0614, 0.2629, 1.6483, 0.6014, 1.8729, 0.5425,
        0.0912, 0.0658, 0.1542,
    )
    private val factor = 0.9.pow(-1.0 / w[20]) - 1

    fun grade(memory: Memory, rating: Int, now: Long): Memory {
        require(rating in AGAIN..EASY)
        val stability: Double
        val difficulty: Double
        if (memory.lastReview == null) {
            stability = w[rating - 1]
            difficulty = initialDifficulty(rating)
        } else {
            val previous = memory.difficulty
            require(previous in 1.0..10.0 && memory.stability > 0 && memory.stability.isFinite())
            val elapsedDays = (now - memory.lastReview).coerceAtLeast(0L) / DAY
            stability = nextStability(memory.stability, previous, elapsedDays, rating).coerceAtLeast(0.001)
            val damped = previous + w[6] * (GOOD - rating) * (10 - previous) / 9
            difficulty = w[7] * initialDifficulty(EASY) + (1 - w[7]) * damped
        }

        // At 90% retention the next interval equals stability. Use a single
        // ten-minute relearning step on failure, including the first attempt.
        val interval = if (rating == AGAIN) 600_000L else round(stability).toLong().coerceIn(1, 36_500) * DAY
        return memory.copy(
            stability = stability,
            difficulty = difficulty.coerceIn(1.0, 10.0),
            lastReview = now,
            due = Math.addExact(now, interval),
            rating = rating,
            algorithm = ALGORITHM,
            parameters = PARAMETERS,
        )
    }

    private fun initialDifficulty(rating: Int) = w[4] - exp(w[5] * (rating - 1)) + 1

    private fun nextStability(s: Double, d: Double, days: Long, rating: Int): Double {
        if (days == 0L) {
            val change = exp(w[17] * (rating - GOOD + w[18])) * s.pow(-w[19])
            return s * if (rating == AGAIN) change else change.coerceAtLeast(1.0)
        }
        val retrievability = (1 + factor * days / s).pow(-w[20])
        if (rating == AGAIN) {
            val lapse = w[11] * d.pow(-w[12]) * ((s + 1).pow(w[13]) - 1) * exp(w[14] * (1 - retrievability))
            return minOf(lapse, s / exp(w[17] * w[18]))
        }
        val multiplier = when (rating) {
            HARD -> w[15]
            EASY -> w[16]
            else -> 1.0
        }
        val gain = exp(w[8]) * (11 - d) * s.pow(-w[9]) * (exp(w[10] * (1 - retrievability)) - 1)
        return s * (1 + multiplier * gain)
    }
}
