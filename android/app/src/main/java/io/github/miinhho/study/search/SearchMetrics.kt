package io.github.miinhho.study.search

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import io.github.miinhho.study.analytics.Ux
import io.github.miinhho.study.analytics.UxContext
import kotlinx.coroutines.delay

// Results and the first opening share a random ID. Never send the term or the row ID.
internal class SearchMetrics(
    private val scope: String,
    private val lang: String,
    private val visit: (String, String) -> UxContext? = Ux::visit,
) {
    private var term = ""
    private var current: UxContext? = null
    private var opened = false

    fun change(input: String) {
        if (term == input.trim()) return
        term = input.trim()
        current = null
        opened = false
    }

    fun show(input: String, count: Int) {
        if (input.isEmpty() || term != input || current != null) return
        val context = visit(lang, Ux.id()) ?: return
        current = context
        context.emit("search_results_shown", "scope" to scope, "state" to if (count == 0) "zero" else "results")
    }

    fun open(input: String, count: Int) {
        if (input != term || opened || count == 0) return
        show(input, count)
        current?.emit("search_result_opened", "scope" to scope)
        opened = true
    }
}

@Composable
internal fun searchExposure(metrics: SearchMetrics?, term: String, count: Int, noData: Boolean): () -> Unit {
    if (metrics == null || term.isEmpty() || noData) return {}
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    LaunchedEffect(metrics, term, lifecycle, count) {
        lifecycle.repeatOnLifecycle(Lifecycle.State.RESUMED) {
            delay(500)
            metrics.show(term, count)
        }
    }
    return { metrics.open(term, count) }
}
