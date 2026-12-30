package io.github.miinhho.study.chat

import io.github.miinhho.study.analytics.Ux

internal fun interface PlaybackSink {
    fun emit(name: String, vararg properties: Pair<String, Any?>)
}

// The existing Room write and the next rendered frame can arrive in either order.
// The check belongs to one completed line, never to the next playback cursor.
internal class ProgressCheck(
    val line: Int,
    private val report: (room: String, indicator: String) -> Unit,
) {
    private var room: String? = null
    private var indicator: String? = null

    fun stored(result: String) {
        if (room != null) return
        room = result
        indicator?.let { report(result, it) }
    }

    fun displayed(result: String) {
        if (indicator != null) return
        indicator = result
        room?.let { report(it, result) }
    }
}

internal class PlaybackMetrics(
    private val lineCount: Int,
    private val now: () -> Long = Ux::now,
    private val snapshot: () -> PlaybackSink = {
        val context = Ux.snapshot()
        PlaybackSink { name, properties -> context.emit(name, *properties) }
    },
    private val segment: Int = 1,
    private val afterDraw: (() -> Unit) -> Unit,
) {
    private class Attempt(
        val line: Int,
        val control: String,
        val at: Long,
        val sink: PlaybackSink,
    ) {
        val id = Ux.id()
        var started = false

        fun send(name: String, step: Int, vararg fields: Pair<String, Any?>) =
            sink.emit(name, "control" to control, "step" to step, "attempt_id" to id, *fields)
    }

    private var attempt: Attempt? = null
    private var previous: Attempt? = null
    private var summary: PlaybackSink? = null
    private var manual = 0
    private var advances = 0
    private var loops = 0
    private val completed = mutableSetOf<Int>()
    var speedChanges = 0
    var seeks = 0
    private var interruptions = 0
    private var autoErrors = 0
    private var pending: ProgressCheck? = null
    private var indicator = "not_observed"

    fun request(control: String, line: Int, speed: Float, state: Playback, loading: Boolean, accepted: Boolean = true) {
        val request = Attempt(line, control, now(), snapshot())
        if (summary == null) summary = request.sink
        val retry = previous?.let { it.line == line && !it.started && request.at - it.at in 0..2000L } == true
        val status = when {
            loading -> "loading"
            state.playing -> "playing"
            state.line in state.finished -> "ended"
            state.offset > 0 -> "paused"
            else -> "idle"
        }
        if (accepted) {
            // A new round can clear finished lines before the pending draw timeout.
            flush()
            if (state.playing) interrupted("replaced")
            previous = request
            attempt = request
        }
        request.send("playback_requested", 1, "accepted" to accepted, "previous" to status,
            "already_finished" to (line in state.finished), "speed" to speed, "same_line_retry" to retry)
    }

    fun started(signal: String, state: Playback, repeat: Boolean) {
        val request = attempt
        if (request == null) {
            if (repeat) loops++ else advances++
            return
        }
        manual++
        request.started = true
        request.send("playback_started", 2, "signal" to signal, "start_ms" to (now() - request.at),
            "range_mode" to if (state.range == PlaybackRange.Dialogue) "dialogue" else "single",
            "loop_enabled" to state.repeating)
    }

    fun interrupted(reason: String) {
        interruptions++
        if (attempt == null && reason == "tts_error") autoErrors++
        end(reason, false)
    }

    private fun end(reason: String, first: Boolean): Attempt? {
        val request = attempt ?: return null
        attempt = null
        request.send("playback_ended", 3, "reason" to reason, "started" to request.started,
            "first_finish" to first, "elapsed_ms" to (now() - request.at))
        return request
    }

    fun finished(line: Int, first: Boolean, state: Playback): ProgressCheck? {
        completed.add(line)
        val request = end("done", first)
        // Normal automatic loops have neither a new completion nor a position write.
        if (request == null && !first) return null
        val hasLine = line in state.finished
        val sink = summary ?: return null
        val check = ProgressCheck(line) { room, shown ->
            if (request != null || !hasLine || room == "missing" || room == "error" || shown == "partial") {
                val target = request ?: Attempt(line, "auto", now(), sink)
                target.send("progress_checked", 4, "expected_new" to first, "player_has_line" to hasLine,
                    "room_result" to room, "indicator" to shown)
            }
        }
        flush()
        pending = check
        // The canvas only samples its actual fill. Never call analytics inside draw.
        afterDraw { if (pending === check) flush() }
        return check
    }

    fun drawn(line: Int, fill: Float) {
        if (pending?.line == line) indicator = if (fill == 1f) "full" else "partial"
    }

    fun flush() {
        pending?.displayed(indicator)
        pending = null
        indicator = "not_observed"
    }

    fun close() {
        flush()
        summary?.emit("playback_session_summary", "segment_no" to segment, "manual_starts" to manual,
            "auto_advances" to advances, "loop_cycles" to loops, "unique_finished" to completed.size,
            "total_lines" to lineCount, "speed_changes" to speedChanges, "seeks" to seeks,
            "interruptions" to interruptions, "auto_errors" to autoErrors)
        summary = null
    }
}
