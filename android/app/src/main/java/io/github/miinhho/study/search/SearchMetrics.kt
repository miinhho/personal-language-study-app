package io.github.miinhho.study.search

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import io.github.miinhho.study.analytics.Ux
import kotlinx.coroutines.delay

internal fun rankBucket(index: Int) = when (index) {
    0 -> "1"
    1, 2 -> "2-3"
    else -> "4+"
}

// Owned by the search destination's ViewModel. Returning from a result
// continues the same query, even when Compose had disposed the list.
internal class SearchMetrics(private val scope: String) {
    private var term = ""
    private var start = 0L
    private var exposure: SearchExposure? = null

    fun change(input: String) {
        val next = input.trim()
        if (term == next) return
        exposure?.end(if (next.isEmpty()) "clear" else "edit")
        exposure = null
        term = next
        start = Ux.now()
    }

    fun leave() = exposure?.end("back")

    fun show(input: String, count: Int, noData: Boolean, rendered: Long): SearchExposure? {
        if (term.isEmpty() || term != input) return null
        exposure?.let { return it }
        val context = Ux.snapshot()
        if (context.screen != (if (scope == "books") "book_search" else "practice_search")) return null
        val id = Ux.id()
        val state = when {
            noData -> "no_data"
            count == 0 -> "zero"
            else -> "results"
        }
        context.emit(
            "search_results_shown", "scope" to scope, "query_id" to id,
            "state" to state, "count_bucket" to Ux.bucket(count),
            "render_ms" to (rendered - start).coerceAtLeast(0),
        )
        return SearchExposure(id) { event, props -> context.emit(event, *props) }.also { exposure = it }
    }
}

internal class SearchExposure(
    private val id: String,
    private val emit: (String, Array<out Pair<String, Any?>>) -> Unit,
) {
    private var ended = false

    fun open(kind: String, index: Int) {
        emit("search_result_opened", arrayOf(
            "query_id" to id, "kind" to kind, "rank_bucket" to rankBucket(index), "follow_up" to ended,
        ))
        end("open")
    }

    fun end(reason: String) {
        if (ended) return
        ended = true
        emit("search_ended", arrayOf("query_id" to id, "reason" to reason))
    }
}

// Never send a query, hash, row ID, or matching text. Ignore intermediate
// input and count an immediate tap even if it precedes the dwell threshold.
@Composable
internal fun searchExposure(
    metrics: SearchMetrics?,
    term: String,
    count: Int,
    noData: Boolean,
): (String, Int) -> Unit {
    if (metrics == null || term.isEmpty()) return { _, _ -> }
    val rendered = remember(metrics, term) { Ux.now() }
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    LaunchedEffect(metrics, term, lifecycle, count, noData) {
        lifecycle.repeatOnLifecycle(Lifecycle.State.RESUMED) {
            delay(500)
            metrics.show(term, count, noData, rendered)
        }
    }
    return { kind, index -> metrics.show(term, count, noData, rendered)?.open(kind, index) }
}
