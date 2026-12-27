package io.github.miinhho.study.chat

import io.github.miinhho.study.model.Line
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow

internal data class Playback(
    val line: Int = 0,
    val offset: Int = 0,
    val playing: Boolean = false,
    val repeating: Boolean = false,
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

    fun toggle(speed: Float) {
        if (current.playing) {
            pause()
        } else {
            if (current.offset == lines[current.line].text.length) select(0, speed, play = false)
            speak(speed)
        }
    }

    fun select(line: Int, speed: Float, play: Boolean = current.playing) {
        if (line !in lines.indices) return
        speech.stop()
        current = Playback(line)
        position(line, 0)
        if (play) speak(speed)
    }

    fun repeatLine(line: Int, speed: Float) {
        if (line !in lines.indices) return
        if (current.line != line) select(line, speed, play = false)
        current = current.copy(repeating = !current.repeating)
        if (current.repeating && !current.playing) {
            if (current.offset != 0) position(line, 0)
            current = current.copy(offset = 0)
            speak(speed)
        }
    }

    fun changeSpeed(speed: Float) {
        if (current.playing) {
            speech.stop()
            speak(speed)
        }
    }

    fun pause() {
        if (!current.playing) return
        speech.stop()
        current = current.copy(playing = false)
        position(current.line, current.offset)
    }

    fun close() {
        pause()
        speech.close()
    }

    private fun speak(speed: Float, repeat: Boolean = false) {
        val (line, offset) = current
        val text = lines[line].text
        current = current.copy(playing = true)
        speech.speak(
            text.substring(offset),
            speed,
            started = { heard(line, repeat) },
            range = { start -> current = current.copy(offset = text.safeOffset(offset + start)) },
            interrupted = ::pause,
            done = {
                when {
                    current.repeating -> {
                        current = current.copy(offset = 0)
                        speak(speed, repeat = true)
                    }
                    line < lines.lastIndex -> select(line + 1, speed)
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
