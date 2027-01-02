package io.github.miinhho.study.search

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import io.github.miinhho.study.analytics.SearchResultOpened
import io.github.miinhho.study.analytics.SearchResultsShown
import io.github.miinhho.study.analytics.SearchScope
import io.github.miinhho.study.analytics.Ux
import io.github.miinhho.study.analytics.UxContext
import kotlinx.coroutines.delay

// Results and the first opening share a random ID. Never send the term or the row ID.
internal class SearchMetrics(
    private val scope: SearchScope,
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
        context.emit(SearchResultsShown(scope, empty = count == 0))
    }

    fun open(input: String, count: Int) {
        if (input != term || opened || count == 0) return
        show(input, count)
        current?.emit(SearchResultOpened(scope))
        opened = true
    }
}

// Local filters have no search ViewModel. Keep the same query visit on detail/back and rotation.
private class FilterVisit(scope: SearchScope) : ViewModel() {
    val metrics = SearchMetrics(scope, "ja")
}

@Composable
internal fun filterExposure(scope: SearchScope, query: String, count: Int, noData: Boolean): () -> Unit {
    val metrics = viewModel { FilterVisit(scope) }.metrics
    SideEffect { metrics.change(query) }
    return searchExposure(metrics, query.trim(), count, noData)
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
