package io.github.miinhho.study.review

import io.github.miinhho.study.analytics.Ux
import io.github.miinhho.study.data.StudyRepository.GradeResult
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.currentPhase

internal fun interface ReviewEvents {
    fun emit(name: String, vararg properties: Pair<String, Any?>)
}

// Scoped to the review back-stack entry. Opening a linked example suspends
// the clock but leaves the current turn and its original reveal intact.
internal class ReviewAnalytics(
    private val folder: Boolean,
    private val clock: () -> Long = Ux::now,
    private val id: () -> String = Ux::id,
    private val snapshot: () -> ReviewEvents = {
        val context = Ux.snapshot()
        ReviewEvents { name, properties -> context.emit(name, *properties) }
    },
) {
    private class Turn(val id: String, val word: String, val lastReview: Long?, val shown: Long) {
        var revealed: Long? = null
        var request: Long? = null
        var via: String? = null
        fun matches(memory: Memory) = word == memory.wordId && lastReview == memory.lastReview
    }

    private var events: ReviewEvents? = null
    private var turn: Turn? = null
    private val seen = mutableSetOf<String>()
    private var since: Long? = null
    private var elapsed = 0L
    private var saved = 0
    private var completed = 0
    private var remaining = 0
    private var pending = 0
    private var exit: String? = null
    private var ended = false

    private fun now() = elapsed + (since?.let { clock() - it } ?: 0L)

    fun pause() {
        elapsed = now()
        since = null
    }

    fun show(state: ReviewUiState) {
        if (exit != null) return
        val starting = events == null
        if (since == null) {
            since = clock()
            events = snapshot()
        }
        val card = state as? ReviewUiState.Card
        remaining = card?.let { it.total - it.completed } ?: 0
        if (starting) {
            events?.emit("review_started",
                "scope" to if (folder) "folder" else "all",
                "initial_queue_bucket" to Ux.bucket(remaining),
                "initial_state" to if (card == null) "empty" else "card",
            )
        }
        if (state is ReviewUiState.Complete) {
            completed = state.completed
            finish(if (starting) "initial_empty" else "queue_empty")
            return
        }
        if (card == null) return
        completed = card.completed
        val memory = card.word.memory ?: Memory(card.word.id)
        val active = turn?.takeIf { it.matches(memory) } ?: Turn(id(), memory.wordId, memory.lastReview, now()).also {
            turn = it
            events?.emit("review_card_shown",
                "turn_id" to it.id,
                "phase" to memory.currentPhase.name.lowercase(),
                "seen_in_visit" to !seen.add(memory.wordId),
                "answer_restored" to (card.answer != null),
            )
        }
        if (card.answer != null && active.revealed == null) {
            val shown = now()
            active.revealed = shown
            active.request?.let { request ->
                events?.emit("review_answer_shown", "turn_id" to active.id,
                    "via" to active.via, "think_ms" to (request - active.shown), "render_ms" to (shown - request))
            }
        }
    }

    fun reveal(via: String) {
        val active = turn ?: return
        if (active.request == null && active.revealed == null) {
            active.request = now()
            active.via = via
        }
    }

    fun help(kind: String) {
        val active = turn ?: return
        events?.emit("review_help_used", "turn_id" to active.id, "kind" to kind,
            "side" to if (active.revealed == null) "prompt" else "answer")
    }

    fun pronunciation(): ((String) -> Unit)? {
        val target = events ?: return null
        val active = turn ?: return null
        val attempt = id()
        target.emit("review_help_used", "turn_id" to active.id, "kind" to "pronunciation",
            "side" to if (active.revealed == null) "prompt" else "answer", "attempt_id" to attempt)
        return { result ->
            target.emit("review_pronunciation_ended", "turn_id" to active.id, "attempt_id" to attempt, "result" to result)
        }
    }

    fun grade(memory: Memory): (GradeResult?) -> Unit {
        val target = events ?: return {}
        val active = turn?.takeIf { it.matches(memory) } ?: return {}
        val attempt = id()
        pending++
        target.emit("grade_requested", "turn_id" to active.id, "attempt_id" to attempt,
            "answer_visible_ms" to active.revealed?.let { now() - it })
        return { result ->
            target.emit("grade_result", "turn_id" to active.id, "attempt_id" to attempt,
                "result" to (result?.name?.lowercase() ?: "error"))
            if (result == GradeResult.SAVED) saved++
            pending--
            completeIfReady()
        }
    }

    fun finish(reason: String) {
        if (events == null || exit != null) return
        exit = reason
        completeIfReady()
    }

    // Room can emit an empty queue before the last write callback arrives.
    private fun completeIfReady() {
        val reason = exit ?: return
        if (pending > 0 || ended) return
        ended = true
        events?.emit("review_ended", "reason" to reason, "saved_count" to saved,
            "completed_count" to completed, "remaining_bucket" to Ux.bucket(remaining))
    }
}
