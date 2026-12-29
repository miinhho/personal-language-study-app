package io.github.miinhho.study.practice

import androidx.lifecycle.ViewModel
import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.model.Progress
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.transformLatest
import kotlinx.coroutines.yield

internal data class PracticeSearchUiState(
    val term: String,
    val matches: List<PracticeMatch>?,
    val waiting: Boolean,
    val progress: Map<String, Progress>,
)

internal class PracticeSearchViewModel(
    private val indexes: Flow<PracticeSearchIndex>,
    private val progress: Flow<Map<String, Progress>>,
) : ViewModel() {
    constructor(lang: String, data: StudyQueries) : this(
        data.practices(lang).map { PracticeSearchIndex(readyPractices(it, lang)) },
        data.progress(lang),
    )

    @OptIn(ExperimentalCoroutinesApi::class)
    fun results(queries: Flow<String>): Flow<PracticeSearchUiState> {
        val terms = queries.map { it.trim() }.distinctUntilChanged()
        val matches = combine(indexes, terms) { index, term -> index to term }
            .transformLatest { (index, term) ->
                if (term.isBlank() || index.waiting) {
                    emit(PracticeSearchUiState(term, index.all, index.waiting, emptyMap()))
                } else {
                    emit(PracticeSearchUiState(term, null, false, emptyMap()))
                    // Allow a newer query to cancel before starting the full scan.
                    yield()
                    emit(PracticeSearchUiState(term, index.search(term), false, emptyMap()))
                }
            }
        // Bookmark changes update visible rows without scanning dialogue text again.
        return combine(matches, progress) { result, records -> result.copy(progress = records) }
    }
}
