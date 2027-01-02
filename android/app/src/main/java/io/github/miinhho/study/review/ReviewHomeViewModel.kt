package io.github.miinhho.study.review

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.data.WordSummary
import io.github.miinhho.study.practice.PracticeSearchIndex
import io.github.miinhho.study.practice.catalogs
import io.github.miinhho.study.search.searchTerms
import io.github.miinhho.study.tabState
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.*

internal data class Exercise(val id: String, val title: String, val excerpt: String)
internal data class ReviewHomeState(val words: Int, val kanji: Int, val exercises: List<Exercise>)

@OptIn(ExperimentalCoroutinesApi::class)
private fun Flow<List<WordSummary>>.due(clock: Flow<Long>) = flatMapLatest { rows ->
    clock.map { now -> rows.count { it.canStudy(now) } }
}.distinctUntilChanged()

internal class ReviewHomeViewModel(lang: String, data: StudyQueries, clock: Flow<Long>) : ViewModel() {
    val state = combine(
        data.wordSummaries(lang).due(clock),
        if (lang == "ja") data.kanjiSchedule().due(clock) else flowOf(0),
        data.catalogs(lang, clock).map { catalog ->
            catalog.arrangeable().map { Exercise(it.id, it.title, it.lines.first().translation) }
        },
        ::ReviewHomeState,
    ).tabState(viewModelScope)
}

@OptIn(ExperimentalCoroutinesApi::class)
internal fun StudyQueries.completedExercises(lang: String, clock: Flow<Long>, query: Flow<String>) =
    catalogs(lang, clock).map { PracticeSearchIndex(it.arrangeable()) }
        .combine(query.searchTerms()) { index, term -> index to term }
        .mapLatest { (index, term) ->
            index.search(term).map { Exercise(it.practice.id, it.practice.title, it.line.translation) }
        }
