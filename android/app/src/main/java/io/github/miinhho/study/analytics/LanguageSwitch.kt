package io.github.miinhho.study.analytics

import android.os.SystemClock
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember

// Tap to committed content, not display frame time. A newer tap supersedes an unfinished switch.
internal class LanguageSwitch(
    private val now: () -> Long = { SystemClock.elapsedRealtime() },
    private val context: (String) -> UxContext? = { Ux.visit(it, Ux.id()) },
) {
    private data class Pending(val visit: UxContext, val target: String, val at: Long)
    private var pending: Pending? = null

    fun start(lang: String, target: String) {
        pending = context(lang)?.let { Pending(it, target, now()) }
    }

    fun cancel() {
        pending = null
    }

    fun ready(lang: String, succeeded: Boolean) {
        val request = pending ?: return
        if (request.visit.lang != lang) return
        pending = null
        val elapsed = now() - request.at
        if (elapsed in 0L..60_000L) {
            request.visit.emit(LanguageChanged(request.target, elapsed.toInt(), succeeded))
        }
    }
}

@Composable
internal fun rememberLanguageSwitch() = remember { LanguageSwitch() }
