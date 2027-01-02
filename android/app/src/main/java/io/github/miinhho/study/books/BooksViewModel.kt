package io.github.miinhho.study.books

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.miinhho.study.tabState
import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.data.WordLabel
import io.github.miinhho.study.data.FolderSummary
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged

internal data class BooksUiState(
    val lang: String,
    val total: Int,
    val recent: List<WordLabel>,
    val folders: List<FolderSummary>,
)

internal fun localDay(now: Long): LocalDate =
    Instant.ofEpochMilli(now).atZone(ZoneId.systemDefault()).toLocalDate()

internal class BooksViewModel(lang: String, data: StudyQueries) : ViewModel() {
    val state = booksState(lang, data.wordLabels(lang), data.folderSummaries(lang)).tabState(viewModelScope)
}

internal fun booksState(
    lang: String,
    labels: Flow<List<WordLabel>>,
    folders: Flow<List<FolderSummary>>,
): Flow<BooksUiState> = combine(labels, folders) { rows, items ->
    BooksUiState(lang, rows.size, rows.take(4), items)
}.distinctUntilChanged()
