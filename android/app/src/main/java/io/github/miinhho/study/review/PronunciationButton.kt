package io.github.miinhho.study.review

import androidx.compose.foundation.layout.Column
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.VolumeUp
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import io.github.miinhho.study.chat.AndroidSpeech
import io.github.miinhho.study.chat.Speech

@Composable
internal fun rememberReviewSpeech(lang: String): Speech {
    val context = LocalContext.current.applicationContext
    val speech = remember(context, lang) { AndroidSpeech(context, lang) }
    DisposableEffect(speech) {
        onDispose { speech.close() }
    }
    return speech
}

@Composable
internal fun PronunciationButton(speech: Speech, text: String, speed: Float, analytics: ReviewAnalytics? = null) {
    var playing by remember(speech, text) { mutableStateOf(false) }
    var failed by remember(speech, text) { mutableStateOf(false) }
    var result by remember(speech, text) { mutableStateOf<((String) -> Unit)?>(null) }
    fun finish(reason: String) {
        result?.invoke(reason)
        result = null
        playing = false
    }
    fun stop() {
        if (playing) speech.stop()
        finish("stopped")
    }
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    DisposableEffect(lifecycle, speech, text) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_PAUSE) stop()
        }
        lifecycle.addObserver(observer)
        onDispose {
            lifecycle.removeObserver(observer)
            stop()
        }
    }
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        IconButton(onClick = {
            if (playing) {
                stop()
            } else {
                failed = false
                playing = true
                result = analytics?.pronunciation()
                speech.speak(
                    text, speed, started = {}, range = {},
                    done = { finish("done") },
                    interrupted = { finish("stopped") },
                    error = { finish("error"); failed = true },
                )
            }
        }) {
            if (playing) Icon(Icons.Filled.Pause, "발음 정지")
            else Icon(Icons.AutoMirrored.Filled.VolumeUp, "발음 듣기")
        }
        if (failed) {
            Text("기기의 오프라인 음성을 확인해 주세요.", color = MaterialTheme.colorScheme.error,
                style = MaterialTheme.typography.bodySmall)
        }
    }
}
