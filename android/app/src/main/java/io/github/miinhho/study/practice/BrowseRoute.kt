package io.github.miinhho.study.practice

import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import io.github.miinhho.study.ScreenState

@Composable
internal fun BrowseRoute(
    model: BrowseViewModel,
    category: String?,
    filter: Int,
    back: () -> Unit,
    open: (String) -> Unit,
    bookmark: (String) -> Unit,
    search: () -> Unit,
    arrange: (String) -> Unit,
) {
    var tab by rememberSaveable(category, filter) { mutableIntStateOf(filter) }
    var order by rememberSaveable(tab) { mutableStateOf(PracticeOrder.DEFAULT) }
    val selection by rememberUpdatedState(BrowseSelection(category, tab, order))
    val pages = remember(model) { model.pages(snapshotFlow { selection }) }
    BrowseLayout(category, back, search) {
        ScreenState(pages) { state ->
            BrowseContent(
                state, selection, open, bookmark,
                select = { tab = it }, sort = { order = it }, arrange = arrange,
            )
        }
    }
}
