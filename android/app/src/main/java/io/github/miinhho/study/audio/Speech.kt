package io.github.miinhho.study.audio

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
