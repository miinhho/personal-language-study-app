package io.github.miinhho.study.audio

import android.content.Context
import android.os.Handler
import android.os.Looper
import android.speech.tts.TextToSpeech
import android.speech.tts.UtteranceProgressListener
import io.github.miinhho.study.Incident
import io.github.miinhho.study.diagnostics
import java.util.Locale

internal class AndroidSpeech(private val context: Context, private val lang: String) : Speech {
    private val main = Handler(Looper.getMainLooper())
    private var engine: TextToSpeech? = null
    private var ready = false
    private var pending: (() -> Unit)? = null
    private var generation = 0L

    override fun speak(
        text: String,
        speed: Float,
        started: () -> Unit,
        range: (Int) -> Unit,
        done: () -> Unit,
        interrupted: () -> Unit,
        error: () -> Unit,
    ) {
        val request = ++generation
        val id = request.toString()
        fun synthesisFailed() {
            diagnostics.report(Incident.SPEECH)
            error()
        }
        val play = {
            val tts = engine
            if (tts != null && ready) {
                tts.setOnUtteranceProgressListener(object : UtteranceProgressListener() {
                    // Some engines deliver the previous utterance's completion even after stop().
                    private fun dispatch(utterance: String?, terminal: Boolean = false, action: () -> Unit) {
                        if (utterance == id) main.post {
                            if (request != generation) return@post
                            if (terminal) generation++
                            action()
                        }
                    }
                    override fun onStart(utteranceId: String?) = dispatch(utteranceId, action = started)
                    override fun onRangeStart(utteranceId: String?, start: Int, end: Int, frame: Int) =
                        dispatch(utteranceId) { range(start) }
                    override fun onDone(utteranceId: String?) = dispatch(utteranceId, true, done)
                    override fun onStop(utteranceId: String?, wasInterrupted: Boolean) =
                        dispatch(utteranceId, true, interrupted)
                    @Deprecated("Implements the legacy Android TTS callback")
                    override fun onError(utteranceId: String?) = dispatch(utteranceId, true, ::synthesisFailed)
                    override fun onError(utteranceId: String?, errorCode: Int) =
                        dispatch(utteranceId, true) {
                            when (errorCode) {
                                TextToSpeech.ERROR_NETWORK, TextToSpeech.ERROR_NETWORK_TIMEOUT,
                                TextToSpeech.ERROR_NOT_INSTALLED_YET -> error()
                                else -> synthesisFailed()
                            }
                        }
                })
                if (tts.setSpeechRate(speed) == TextToSpeech.ERROR ||
                    tts.speak(text, TextToSpeech.QUEUE_FLUSH, null, id) == TextToSpeech.ERROR
                ) synthesisFailed()
            } else {
                error()
            }
        }
        if (ready) {
            play()
            return
        }
        pending = play
        if (engine == null) {
            engine = TextToSpeech(context) { status ->
                main.post {
                    val tts = engine ?: return@post
                    if (status == TextToSpeech.SUCCESS) {
                        val preferred = if (lang == "ja") Locale.JAPAN else Locale.US
                        val voice = tts.voices.orEmpty()
                            .filter {
                                it.locale.language == lang && !it.isNetworkConnectionRequired &&
                                    TextToSpeech.Engine.KEY_FEATURE_NOT_INSTALLED !in it.features.orEmpty()
                            }
                            .maxByOrNull { (if (it.locale == preferred) 1000 else 0) + it.quality }
                        ready = voice != null && tts.setVoice(voice) == TextToSpeech.SUCCESS
                    }
                    if (!ready) {
                        tts.shutdown()
                        engine = null
                    }
                    val next = pending
                    pending = null
                    next?.invoke()
                }
            }
        }
    }

    override fun stop() {
        generation++
        pending = null
        if (ready) engine?.stop()
    }

    override fun close() {
        stop()
        engine?.shutdown()
        engine = null
        ready = false
    }
}
