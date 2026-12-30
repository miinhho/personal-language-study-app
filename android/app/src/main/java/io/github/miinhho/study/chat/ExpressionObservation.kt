package io.github.miinhho.study.chat

import io.github.miinhho.study.analytics.Ux
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source

private fun selectionSink(): (String, Array<out Pair<String, Any?>>) -> Unit {
    val visit = Ux.snapshot()
    return { name, props -> visit.emit(name, *props) }
}

// A tap can miss, reopen the same sheet, or replace a visible selection.
// Compare line numbers only within this chat and never send them or the source.
internal class SelectionHistory(
    private val observe: () -> ExpressionObservation = { ExpressionObservation() },
) {
    private var previous: ExpressionObservation? = null
    private var previousLine: Int? = null

    fun close(observation: ExpressionObservation?, reason: String) {
        observation?.close(reason)
    }

    fun select(
        practice: Practice,
        current: ExpressionSelection?,
        source: Source?,
        method: String,
    ): ExpressionSelection? {
        if (source == null && method == "dismiss") {
            close(current?.observation, "dismiss")
            return null
        }
        val same = source != null && current?.source == source
        if (!same) close(current?.observation, if (source == null) "dismiss" else "reselect")
        val event = if (same) current.observation ?: observe() else observe()
        val match = when {
            source == null -> "none"
            source.usage in practice.lines[source.line].uses -> "usage"
            source.usage in practice.lines[source.line].chunks -> "chunk"
            else -> "manual"
        }
        val effect = when {
            same -> "same"
            source == null -> "none"
            else -> "new"
        }
        event.selected(method, match, effect, previous, previousLine == source?.line)
        if (source == null) return null
        if (same) return current
        previous = event
        previousLine = source.line
        return ExpressionSelection(source, event)
    }
}

private val CollectionAction.code get() = when (this) {
    CollectionAction.Checking -> "checking"
    CollectionAction.Save -> "save"
    CollectionAction.AddExample -> "add_example"
    CollectionAction.Open -> "open"
    CollectionAction.Retry -> "retry"
}

internal class ExpressionObservation(
    private val now: () -> Long = { Ux.now() },
    private val send: (String, Array<out Pair<String, Any?>>) -> Unit = selectionSink(),
) {
    private val id = Ux.id()
    private var step = 0
    private val start = now()
    private var shownAt: Long? = null
    private var visible = false
    private var closed = false
    private var visibleSince: Long? = null
    private var foregroundMs = 0L
    private var checkStarted = start
    private var ready = false
    private var pendingAction = CollectionAction.Checking
    private var alternatives = 0

    private fun emit(name: String, vararg properties: Pair<String, Any?>) {
        send(name, arrayOf("selection_id" to id, "step" to ++step, *properties))
    }

    fun selected(method: String, match: String, effect: String, previous: ExpressionObservation?, sameLine: Boolean) {
        val recent = previous?.shownAt?.let { now() - it in 0L..3_000L } == true
        emit(
            "expression_selected", "method" to method, "match" to match, "effect" to effect,
            "prior_selection_id" to previous?.id, "same_line_within_3s" to (sameLine && recent),
        )
    }

    // Layout of the sheet and of the clipped meaning can arrive in either order.
    fun shown(kind: String) {
        if (closed || shownAt != null) return
        val at = now()
        shownAt = at
        visibleSince = at
        emit("expression_shown", "meaning_kind" to kind, "meaning_visible" to visible, "show_ms" to at - start)
        ready(pendingAction, alternatives)
    }

    fun meaningVisible() {
        if (closed || visible) return
        visible = true
        if (shownAt != null) emit("meaning_exposed")
    }

    fun ready(action: CollectionAction, count: Int) {
        if (closed || ready || action == CollectionAction.Checking) return
        if (shownAt == null) {
            pendingAction = action
            alternatives = count
            return
        }
        ready = true
        emit(
            "expression_ready", "action" to action.code, "alternatives_bucket" to Ux.bucket(count),
            "ready_ms" to now() - checkStarted,
        )
    }

    fun action(target: CollectionTarget, picker: Boolean, accepted: Boolean): (String) -> Unit {
        val attempt = Ux.id()
        val collect = target.action == CollectionAction.Save || (!picker && target.action == CollectionAction.AddExample)
        emit(
            "expression_action", "attempt_id" to attempt, "offered_action" to target.action.code,
            "action" to if (picker) "pick_folder" else target.action.code,
            "accepted" to accepted, "requires_collect" to collect,
        )
        if (accepted && target.action == CollectionAction.Retry) {
            ready = false
            checkStarted = now()
        }
        // The write lives in the ViewModel and may complete after the originating sheet closes.
        return { result ->
            if (accepted && collect) emit("collection_result", "attempt_id" to attempt, "result" to result)
        }
    }

    fun pause() {
        visibleSince?.let { foregroundMs += now() - it }
        visibleSince = null
    }

    fun resume() {
        if (shownAt != null && visibleSince == null && !closed) visibleSince = now()
    }

    fun close(reason: String) {
        if (closed) return
        closed = true
        pause()
        emit("expression_closed", "reason" to reason, "visible_ms" to shownAt?.let { foregroundMs })
    }
}
