package io.github.miinhho.study.practice

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.miinhho.study.tabState
import io.github.miinhho.study.arrange.sentenceReviewCount
import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import java.lang.ref.WeakReference
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map

internal data class PracticeCard(
    val id: String,
    val title: String,
    val category: String,
    val scene: CoverScene,
    val resume: Boolean = false,
)

internal data class PracticeCounts(val waiting: Boolean, val pending: Int, val completed: Int, val saved: Int) {
    val total get() = pending + completed
}

internal data class PracticeUiState(
    val highlights: List<PracticeCard>,
    val categoryRows: List<List<Pair<String, Int>>>,
    val counts: PracticeCounts,
    val sentenceDue: Int? = null,
)

internal class PracticeViewModel(lang: String, data: StudyQueries, clock: Flow<Long>) : ViewModel() {
    private val home = HomeRecommendations(lang)
    val state = combine(data.practices(lang), data.progress(lang), clock.days(), home::resolve)
        .combine(data.sentenceReviewCount(lang, clock)) { state, due -> state.copy(sentenceDue = due) }
        .tabState(viewModelScope)
}

// Keep the small rendered result, without retaining the source dialogues when the app stops.
internal class HomeRecommendations(private val lang: String) {
    private var previous: Snapshot? = null
    private class Snapshot(
        val items: WeakReference<List<Practice>>,
        val progress: WeakReference<Map<String, Progress>>,
        val day: Pair<LocalDate, ZoneId>,
        val state: PracticeUiState,
    )

    fun resolve(items: List<Practice>, progress: Map<String, Progress>, day: Pair<LocalDate, ZoneId>): PracticeUiState {
        val last = previous
        if (last != null && last.items.get() === items && last.day == day) {
            val records = last.progress.get()
            if (records === progress) return last.state
            // Position changes alone don't affect recommendations. Reopening sets the resume priority.
            if (records != null && records.size == progress.size && records.all { (id, old) ->
                    val current = progress[id]
                    current != null && old.completedAt == current.completedAt &&
                        old.firstAt == current.firstAt && old.lastAt == current.lastAt &&
                        (old.savedAt == null) == (current.savedAt == null)
                }) {
                previous = Snapshot(last.items, WeakReference(progress), day, last.state)
                return last.state
            }
        }
        val state = PracticeCatalog(readyPractices(items, lang), progress, day.first, day.second).home()
        previous = Snapshot(WeakReference(items), WeakReference(progress), day, state)
        return state
    }
}

private fun Flow<Long>.days() = map {
    Instant.ofEpochMilli(it).atZone(ZoneId.systemDefault()).let { now -> now.toLocalDate() to now.zone }
}.distinctUntilChanged()

internal fun StudyQueries.catalogs(lang: String, clock: Flow<Long>): Flow<PracticeCatalog> =
    combine(practices(lang), progress(lang), clock.days()) { items, records, (date, zone) ->
        PracticeCatalog(readyPractices(items, lang), records, date, zone)
    }
