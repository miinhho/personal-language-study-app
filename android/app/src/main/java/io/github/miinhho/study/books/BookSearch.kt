package io.github.miinhho.study.books

import io.github.miinhho.study.ui.WordRow

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.search.SearchMetrics
import io.github.miinhho.study.search.searchExposure

@Composable
internal fun BookSearchRoute(
    model: BookSearchViewModel,
    query: String,
    folder: (String?) -> Unit,
    word: (String) -> Unit,
) {
    SideEffect { model.metrics.change(query) }
    val term by rememberUpdatedState(query.trim())
    val results = remember(model) { model.results(snapshotFlow { term }) }
    ScreenState(results) { state -> BookSearch(state, term, folder, word, model.metrics) }
}

@Composable
internal fun BookSearch(
    state: BookSearchUiState,
    query: String,
    folder: (String?) -> Unit,
    word: (String) -> Unit,
    metrics: SearchMetrics? = null,
) {
    val scroll = key(state.lang, query) { rememberLazyListState() }
    if (state.query != query) {
        EmptyBook("검색 중…")
        return
    }
    val selected = searchExposure(metrics, query, state.folders.size + state.words.size, state.collectionEmpty)
    if (state.collectionEmpty) {
        EmptyBook("저장한 표현이 없어요.")
        return
    }
    LazyColumn(
        state = scroll,
        modifier = Modifier.fillMaxWidth(),
        contentPadding = PaddingValues(horizontal = 21.dp),
    ) {
        itemsIndexed(
            state.folders,
            key = { _, item -> "folder:${item.value.id}" },
            contentType = { _, _ -> "folder" },
        ) { row, (index, item) ->
            if (row > 0) HorizontalDivider()
            FolderRow(state.lang, item, index) { selected(); folder(item.id) }
        }
        itemsIndexed(
            state.words,
            key = { _, item -> "word:${item.id}" },
            contentType = { _, _ -> "word" },
        ) { index, match ->
            if (index > 0 || state.folders.isNotEmpty()) HorizontalDivider()
            WordRow(match, showContext = true) { selected(); word(match.id) }
        }
        if (state.folders.isEmpty() && state.words.isEmpty()) item(key = "empty", contentType = "empty") {
            EmptyBook("검색 결과가 없어요.")
        }
    }
}
