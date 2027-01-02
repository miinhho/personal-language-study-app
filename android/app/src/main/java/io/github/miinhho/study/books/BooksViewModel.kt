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
    val due: Int,
)

internal fun localDay(now: Long): LocalDate =
    Instant.ofEpochMilli(now).atZone(ZoneId.systemDefault()).toLocalDate()

internal class BooksViewModel(lang: String, data: StudyQueries, clock: Flow<Long>) : ViewModel() {
    val state = booksState(lang, data.wordLabels(lang), data.folderSummaries(lang), data.wordDue(lang, null, clock))
        .tabState(viewModelScope)
}

internal fun booksState(
    lang: String,
    labels: Flow<List<WordLabel>>,
    folders: Flow<List<FolderSummary>>,
    due: Flow<Int>,
): Flow<BooksUiState> = combine(labels, folders, due) { rows, items, count ->
    BooksUiState(lang, rows.size, rows.take(4), items, count)
}.distinctUntilChanged()

internal fun StudyQueries.wordDue(lang: String, folderId: String?, clock: Flow<Long>) =
    wordSummaries(lang, folderId).combine(clock) { cards, now ->
        cards.count { it.canStudy(now) }
    }.distinctUntilChanged()
