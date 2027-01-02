package io.github.miinhho.study.books

import androidx.lifecycle.ViewModel
import io.github.miinhho.study.analytics.SearchScope
import io.github.miinhho.study.search.SearchMetrics
import io.github.miinhho.study.data.SearchEntry
import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.data.WordLabel
import io.github.miinhho.study.data.FolderSummary
import io.github.miinhho.study.search.searchTerms
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.flatMapLatest
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.mapLatest

internal class BookSearchUiState(
    val lang: String,
    val query: String = "",
    val collectionEmpty: Boolean = true,
    val folders: List<IndexedValue<FolderSummary>> = emptyList(),
    val words: List<WordLabel> = emptyList(),
)

internal class BookSearchViewModel(
    private val lang: String,
    private val labels: Flow<List<WordLabel>>,
    private val entries: Flow<List<SearchEntry>>,
    private val folders: Flow<List<FolderSummary>>,
) : ViewModel() {
    internal val metrics = SearchMetrics(SearchScope.Books, lang)

    constructor(lang: String, data: StudyQueries) : this(
        lang, data.wordLabels(lang), data.searchEntries(lang), data.folderSummaries(lang),
    )

    // Change the Room subscription only at the blank/nonblank boundary.
    // Changing the term within search mode reuses the source index.
    @OptIn(ExperimentalCoroutinesApi::class)
    fun results(query: Flow<String>): Flow<BookSearchUiState> =
        query.map { it.isNotBlank() }.distinctUntilChanged().flatMapLatest { searching ->
            if (!searching) {
                combine(folders, labels) { items, rows ->
                    BookSearchUiState(
                        lang, collectionEmpty = items.isEmpty() && rows.isEmpty(),
                        folders = items.withIndex().toList(), words = rows,
                    )
                }
            } else {
                val index = combine(folders, entries, ::BookSearchIndex)
                val terms = query.searchTerms().filter { it.isNotEmpty() }
                combine(index, terms) { entries, text -> entries to text }
                    .mapLatest { (entries, text) -> entries.search(lang, text, currentCoroutineContext()) }
            }
        }
}
