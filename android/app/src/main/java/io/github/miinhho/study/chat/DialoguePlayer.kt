package io.github.miinhho.study.chat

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
)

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
    private val position: (Int, Int) -> Unit,
    private val heard: (Int, Boolean) -> Unit,
    private val unavailable: () -> Unit,
) {
    private val initial = initialLine.coerceIn(lines.indices)
    private val playback = MutableStateFlow(Playback(initial, lines[initial].text.safeOffset(offset)))
    val state = playback.asStateFlow()
    private var current: Playback
        get() = playback.value
        set(value) { playback.value = value }
    private var pendingStart: (() -> Unit)? = null

    fun play(speed: Float) {
        if (current.playing) return
        if (current.offset == lines[current.line].text.length) select(0)
        if (!current.repeating) current = current.copy(range = PlaybackRange.Dialogue)
        speak(speed)
    }

    fun seek(line: Int, speed: Float) {
        if (line !in lines.indices) return
        val play = current.playing
        select(line, current.range)
        if (play) speak(speed)
    }

    fun playLine(line: Int, speed: Float) {
        if (line !in lines.indices) return
        if (current.playing && current.line == line && current.range == PlaybackRange.SingleLine) return
        select(line, PlaybackRange.SingleLine)
        speak(speed)
    }

    private fun select(line: Int, range: PlaybackRange = PlaybackRange.Dialogue) {
        speech.stop()
        current = Playback(line, range = range)
        position(line, 0)
    }

    fun repeatLine(line: Int, speed: Float) {
        if (line !in lines.indices) return
        if (current.line != line) select(line, PlaybackRange.SingleLine)
        current = current.copy(repeating = !current.repeating)
        if (current.repeating && !current.playing) {
            if (current.offset != 0) position(line, 0)
            current = current.copy(offset = 0, range = PlaybackRange.SingleLine)
            speak(speed)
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
        current = current.copy(playing = false)
        position(current.line, current.offset)
    }

    fun close() {
        pause()
        speech.close()
    }

    private fun speak(speed: Float, repeat: Boolean = false) {
        val line = current.line
        pendingStart = { heard(line, repeat) }
        current = current.copy(playing = true)
        startSpeech(speed)
    }

    // Changing speed restarts TTS, but only its first successful start
    // counts toward this play or repeat, even while the engine is loading.
    private fun startSpeech(speed: Float) {
        val (line, offset) = current
        val text = lines[line].text
        speech.speak(
            text.substring(offset),
            speed,
            started = {
                pendingStart?.invoke()
                pendingStart = null
            },
            range = { start -> current = current.copy(offset = text.safeOffset(offset + start)) },
            interrupted = ::pause,
            done = {
                when {
                    current.repeating -> {
                        current = current.copy(offset = 0)
                        speak(speed, repeat = true)
                    }
                    current.range == PlaybackRange.SingleLine -> {
                        current = Playback(line)
                        position(line, 0)
                    }
                    line < lines.lastIndex -> seek(line + 1, speed)
                    else -> {
                        current = current.copy(offset = text.length, playing = false)
                        position(line, text.length)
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
