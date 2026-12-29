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
import io.github.miinhho.study.ui.TopBar

@Composable
internal fun BrowseRoute(
    model: BrowseViewModel,
    category: String?,
    filter: Int,
    back: () -> Unit,
    open: (String) -> Unit,
    bookmark: (String) -> Unit,
    search: () -> Unit,
) {
    var tab by rememberSaveable(category, filter) { mutableIntStateOf(filter) }
    var order by rememberSaveable(tab) { mutableStateOf(PracticeOrder.DEFAULT) }
    val selection by rememberUpdatedState(BrowseSelection(category, tab, order))
    val pages = remember(model) { model.pages(snapshotFlow { selection }) }
    ScreenState(pages, loading = { TopBar(category ?: "전체 실습", back) }) { state ->
        BrowseScreen(
            state, selection, back, open, bookmark, search,
            select = { tab = it }, sort = { order = it },
        )
    }
}
