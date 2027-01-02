package io.github.miinhho.study.practice

import androidx.lifecycle.ViewModel
import io.github.miinhho.study.analytics.SearchScope
import io.github.miinhho.study.search.SearchMetrics
import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.search.searchTerms
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.mapLatest

internal data class PracticeSearchUiState(
    val term: String,
    val matches: List<PracticeMatch>,
    val waiting: Boolean,
    val progress: Map<String, Progress>,
)

internal class PracticeSearchViewModel(
    private val indexes: Flow<PracticeSearchIndex>,
    private val progress: Flow<Map<String, Progress>>,
    lang: String = "en",
) : ViewModel() {
    internal val metrics = SearchMetrics(SearchScope.Practice, lang)

    constructor(lang: String, data: StudyQueries) : this(
        data.practices(lang).map { PracticeSearchIndex(readyPractices(it, lang)) },
        data.progress(lang), lang,
    )

    @OptIn(ExperimentalCoroutinesApi::class)
    fun results(queries: Flow<String>): Flow<PracticeSearchUiState> {
        val matches = combine(indexes, queries.searchTerms()) { index, term -> index to term }
            .mapLatest { (index, term) ->
                PracticeSearchUiState(term, index.search(term), index.waiting, emptyMap())
            }
        // Bookmark changes update visible rows without scanning dialogue text again.
        return combine(matches, progress) { result, records -> result.copy(progress = records) }
    }
}
