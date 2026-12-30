package io.github.miinhho.study.practice

import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.search.SearchMetrics
import io.github.miinhho.study.search.searchExposure
import kotlinx.coroutines.delay

@Composable
internal fun PracticeSearchRoute(
    model: PracticeSearchViewModel,
    query: String,
    open: (String, Int?) -> Unit,
    bookmark: (String) -> Unit,
) {
    SideEffect { model.metrics.change(query) }
    val input by rememberUpdatedState(query)
    val results = remember(model) { model.results(snapshotFlow { input }) }
    ScreenState(results) { state -> PracticeSearch(state, query, open, bookmark, model.metrics) }
}

@Composable
internal fun PracticeSearch(
    state: PracticeSearchUiState,
    query: String,
    open: (String, Int?) -> Unit,
    bookmark: (String) -> Unit,
    metrics: SearchMetrics? = null,
) {
    val term = query.trim()
    // The text field can have a new value before the matching flow emission arrives.
    val matches = if (term == state.term) state.matches else null
    SearchResults(matches, state.waiting, state.progress, open, bookmark, term, metrics)
}

@Composable
internal fun SearchResults(
    results: List<PracticeMatch>?,
    waiting: Boolean,
    progress: Map<String, Progress>,
    open: (String, Int?) -> Unit,
    bookmark: (String) -> Unit,
    term: String = "",
    metrics: SearchMetrics? = null,
) {
    val scroll = key(term) { rememberLazyListState() }
    if (results == null) {
        Text("검색 중…", Modifier.padding(horizontal = 21.dp, vertical = 12.dp), color = MaterialTheme.colorScheme.onSurfaceVariant)
        return
    }
    val selected = searchExposure(metrics, term, results.size, waiting)
    LazyColumn(state = scroll, contentPadding = PaddingValues(horizontal = 21.dp, vertical = 12.dp)) {
        if (results.isEmpty()) {
            item(key = "search:empty", contentType = "empty") {
                if (waiting) WaitingForPractices()
                else Text("검색 결과가 없어요.", color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        } else {
            itemsIndexed(results, key = { _, row -> row.practice.id }, contentType = { _, _ -> "practice" }) { index, match ->
                PracticeItem(
                    match.practice.listItem(progress[match.practice.id], match.line.text),
                    {
                        selected(if (match.lineIndex == null) "practice" else "line", index)
                        PracticeOpening.request(it, "search", progress[it]?.firstAt != null)
                        open(it, match.lineIndex)
                    }, bookmark,
                )
            }
        }
    }
}

// Keep the restored scroll position unmeasured until the real rows are available.
@Composable
internal fun PendingList(label: String) {
    val show by produceState(false) {
        delay(180)
        value = true
    }
    if (show) Text(label, Modifier.padding(horizontal = 21.dp, vertical = 12.dp), color = MaterialTheme.colorScheme.onSurfaceVariant)
}
