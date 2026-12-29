package io.github.miinhho.study.practice

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.miinhho.study.tabState
import io.github.miinhho.study.data.StudyQueries
import java.time.Instant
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
)

internal data class PracticeCounts(val waiting: Boolean, val fresh: Int, val seen: Int, val saved: Int) {
    val total get() = fresh + seen
}

internal data class PracticeUiState(
    val highlights: List<PracticeCard>,
    val categoryRows: List<List<Pair<String, Int>>>,
    val counts: PracticeCounts,
)

internal class PracticeViewModel(lang: String, data: StudyQueries, clock: Flow<Long>) : ViewModel() {
    val state = data.catalogs(lang, clock).map { it.home() }.distinctUntilChanged().tabState(viewModelScope)
}

internal fun StudyQueries.catalogs(lang: String, clock: Flow<Long>): Flow<PracticeCatalog> {
    val ready = practices(lang).map { readyPractices(it, lang) }
    val day = clock.map { Instant.ofEpochMilli(it).atZone(ZoneId.systemDefault()).let { it.toLocalDate() to it.zone } }
        .distinctUntilChanged()
    return combine(ready, progress(lang), day) { items, records, (date, zone) ->
        PracticeCatalog(items, records, date, zone)
    }
}
