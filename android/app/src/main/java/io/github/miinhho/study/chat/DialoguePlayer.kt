package io.github.miinhho.study.chat

import io.github.miinhho.study.analytics.PlaybackControl
import io.github.miinhho.study.model.Line
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow

// Repeat temporarily overrides the range. Turning it off returns to the
// listener's original choice instead of always advancing to the next line.
internal enum class PlaybackRange { Dialogue, SingleLine }

internal data class Playback(
    val line: Int = 0,
    val offset: Int = 0,
    val playing: Boolean = false,
    val repeating: Boolean = false,
    val range: PlaybackRange = PlaybackRange.Dialogue,
    val finished: Set<Int> = emptySet(),
) {
    fun canReplay(lines: List<Line>) = !playing && offset == lines[line].text.length &&
        (line == lines.lastIndex || finished.size == lines.size)
}

internal interface Speech {
    fun speak(
        text: String,
        speed: Float,
        started: () -> Unit,
        range: (Int) -> Unit,
        done: () -> Unit,
        interrupted: () -> Unit,
        error: () -> Unit,
    )
    fun stop()
    fun close()
}

// TTS has no pause API. Restart at the last UTF-16 word boundary supplied by the engine.
internal class DialoguePlayer(
    private val lines: List<Line>,
    initialLine: Int,
    offset: Int,
    private val speech: Speech,
    private val position: (Int, Int, Set<Int>) -> Unit,
    private val heard: (Int, Boolean) -> Unit,
    private val unavailable: () -> Unit,
    finished: Set<Int> = emptySet(),
    private val onManualStart: (PlaybackControl) -> Unit = {},
) {
    private val initial = initialLine.coerceIn(lines.indices)
    private val initialOffset = lines[initial].text.safeOffset(offset)
    private val playback = MutableStateFlow(
        Playback(initial, initialOffset, finished = if (initialOffset == lines[initial].text.length) finished + initial else finished),
    )
    val state = playback.asStateFlow()
    private var current: Playback
        get() = playback.value
        set(value) { playback.value = value }
    private var beforeReplay: Playback? = null
    private var pendingStart: (() -> Unit)? = null

    fun play(speed: Float) {
        if (current.playing) return
        if (current.canReplay(lines)) select(0, restart = true)
        else if (current.offset == lines[current.line].text.length) select(current.line + 1)
        if (!current.repeating) current = current.copy(range = PlaybackRange.Dialogue)
        speak(speed, control = if (current.repeating) PlaybackControl.RepeatStart else PlaybackControl.Dialogue)
    }

    fun seek(line: Int, speed: Float) {
        if (line !in lines.indices) return
        val play = current.playing
        select(line, current.range)
        if (play) speak(speed, control = PlaybackControl.SeekPlay)
    }

    fun playLine(line: Int, speed: Float) {
        if (line !in lines.indices) return
        if (current.playing && current.line == line && current.range == PlaybackRange.SingleLine) return
        select(line, PlaybackRange.SingleLine)
        speak(speed, control = PlaybackControl.Single)
    }

    private fun select(line: Int, range: PlaybackRange = PlaybackRange.Dialogue, restart: Boolean = false) {
        speech.stop()
        beforeReplay = if (restart) current else null
        current = Playback(line, range = range, finished = current.finished)
        if (!restart) position(line, 0, current.finished)
    }

    fun repeatLine(line: Int, speed: Float) {
        if (line !in lines.indices) return
        if (current.line != line) select(line, PlaybackRange.SingleLine)
        current = current.copy(repeating = !current.repeating)
        if (current.repeating && !current.playing) {
            if (current.offset != 0) position(line, 0, current.finished)
            current = current.copy(offset = 0, range = PlaybackRange.SingleLine)
            speak(speed, control = PlaybackControl.RepeatStart)
        }
    }

    fun changeSpeed(speed: Float) {
        if (current.playing) {
            speech.stop()
            startSpeech(speed)
        }
    }

    fun pause() {
        if (!current.playing) return
        speech.stop()
        pendingStart = null
        current = beforeReplay ?: current.copy(playing = false)
        beforeReplay = null
        position(current.line, current.offset, current.finished)
    }

    fun close() {
        pause()
        speech.close()
    }

    private fun speak(speed: Float, repeat: Boolean = false, control: PlaybackControl? = null) {
        val line = current.line
        pendingStart = {
            heard(line, repeat)
            if (control != null) onManualStart(control)
        }
        current = current.copy(playing = true)
        startSpeech(speed)
    }

    // Changing speed restarts TTS, but only its first successful start
    // counts toward this play or repeat, even while the engine is loading.
    // Some engines report the first range or completion before onStart.
    private fun markHeard() {
        val notify = pendingStart ?: return
        pendingStart = null
        // Keep the previous listening round intact if speech never starts.
        if (beforeReplay != null) {
            beforeReplay = null
            current = current.copy(finished = emptySet())
            position(current.line, 0, current.finished)
        }
        notify()
    }

    private fun startSpeech(speed: Float) {
        val (line, offset) = current
        val text = lines[line].text
        speech.speak(
            text.substring(offset),
            speed,
            started = ::markHeard,
            range = { start ->
                markHeard()
                current = current.copy(offset = text.safeOffset(offset + start))
            },
            interrupted = ::pause,
            done = {
                markHeard()
                val firstFinish = line !in current.finished
                if (firstFinish) current = current.copy(finished = current.finished + line)
                when {
                    current.repeating -> {
                        if (firstFinish) position(line, 0, current.finished)
                        current = current.copy(offset = 0)
                        speak(speed, repeat = true)
                    }
                    current.range == PlaybackRange.Dialogue && line < lines.lastIndex -> {
                        select(line + 1, current.range)
                        speak(speed)
                    }
                    else -> {
                        current = current.copy(offset = text.length, playing = false)
                        position(line, text.length, current.finished)
                    }
                }
            },
            error = {
                pause()
                unavailable()
            },
        )
    }
}

private fun String.safeOffset(index: Int): Int {
    val bounded = index.coerceIn(0, length)
    return if (bounded > 0 && getOrNull(bounded)?.isLowSurrogate() == true) bounded - 1 else bounded
}
