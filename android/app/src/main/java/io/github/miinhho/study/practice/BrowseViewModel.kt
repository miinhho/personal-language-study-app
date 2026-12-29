package io.github.miinhho.study.practice

import androidx.lifecycle.ViewModel
import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.model.Event
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.flatMapLatest
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.flow.map

internal data class BrowseSelection(
    val category: String?,
    val tab: Int,
    val order: PracticeOrder = PracticeOrder.DEFAULT,
)

internal data class SpotlightExample(val text: String, val keyword: String?, val related: Boolean)

internal data class BrowseEntry(val practice: PracticeListItem, val section: String?)

internal data class BrowseUiState(
    val selection: BrowseSelection,
    val counts: PracticeCounts,
    val entries: List<BrowseEntry>,
    val spotlight: SpotlightExample?,
)

internal class BrowseViewModel(lang: String, data: StudyQueries, clock: Flow<Long>) : ViewModel() {
    private val catalogs = data.catalogs(lang, clock)
    private val history = data.events(lang)

    fun pages(selection: Flow<BrowseSelection>): Flow<BrowseUiState> =
        browsePages(catalogs, selection, history)
}

// Reading event dates is only necessary for the chronological history tab.
@OptIn(ExperimentalCoroutinesApi::class)
internal fun browsePages(
    catalogs: Flow<PracticeCatalog>,
    selection: Flow<BrowseSelection>,
    history: Flow<List<Event>>,
): Flow<BrowseUiState> {
    val selected = selection.distinctUntilChanged().flatMapLatest { choice ->
        if (choice.tab == 1 && choice.order == PracticeOrder.DEFAULT) {
            history.map { choice to it }
        } else {
            flowOf(choice to emptyList<Event>())
        }
    }
    return combine(catalogs, selected) { catalog, (choice, events) -> catalog.display(choice, events) }
}
