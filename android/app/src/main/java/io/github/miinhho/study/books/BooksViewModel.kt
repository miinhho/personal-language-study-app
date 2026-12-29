package io.github.miinhho.study.books

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.miinhho.study.tabState
import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.data.WordSummary
import io.github.miinhho.study.data.FolderSummary
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.flatMapLatest
import kotlinx.coroutines.flow.map

internal data class BooksUiState(
    val lang: String,
    val today: LocalDate,
    val total: Int,
    val due: Int,
    val counts: Map<String, Int>,
    val folders: List<FolderSummary>,
)

internal fun localDay(now: Long): LocalDate =
    Instant.ofEpochMilli(now).atZone(ZoneId.systemDefault()).toLocalDate()

internal class BooksViewModel(lang: String, data: StudyQueries, clock: Flow<Long>) : ViewModel() {
    val state = booksState(lang, data.wordSummaries(lang), data.folderSummaries(lang), clock).tabState(viewModelScope)
}

// Re-enter the clock when a collection changes so new cards count immediately,
// even between ticks. The heatmap depends only on first collection dates.
@OptIn(ExperimentalCoroutinesApi::class)
internal fun booksState(
    lang: String,
    summaries: Flow<List<WordSummary>>,
    folders: Flow<List<FolderSummary>>,
    clock: Flow<Long>,
): Flow<BooksUiState> = summaries.flatMapLatest { rows ->
    val counts = rows.groupingBy { it.day }.eachCount()
    clock.map { now ->
        BooksUiState(lang, localDay(now), rows.size, rows.count { it.reviewAt <= now }, counts, emptyList())
    }.distinctUntilChanged()
}.combine(folders) { state, items -> state.copy(folders = items) }
