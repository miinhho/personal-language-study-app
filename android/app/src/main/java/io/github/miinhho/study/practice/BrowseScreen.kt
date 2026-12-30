package io.github.miinhho.study.practice

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Sort
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SecondaryTabRow
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import io.github.miinhho.study.analytics.exposureModifier
import androidx.compose.runtime.key
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.ui.TopBar

@Composable
internal fun BrowseScreen(
    state: BrowseUiState,
    selection: BrowseSelection,
    back: () -> Unit,
    open: (String) -> Unit,
    bookmark: (String) -> Unit,
    search: () -> Unit,
    select: (Int) -> Unit,
    sort: (PracticeOrder) -> Unit,
) {
    BrowseLayout(selection.category, back, search) {
        BrowseContent(state, selection, open, bookmark, select, sort)
    }
}

@Composable
internal fun BrowseLayout(category: String?, back: () -> Unit, search: () -> Unit, content: @Composable () -> Unit) {
    Column {
        TopBar(category ?: "전체 실습", back) {
            IconButton(onClick = search) { Icon(Icons.Default.Search, "검색") }
        }
        content()
    }
}

@Composable
internal fun BrowseContent(
    state: BrowseUiState,
    selection: BrowseSelection,
    open: (String) -> Unit,
    bookmark: (String) -> Unit,
    select: (Int) -> Unit,
    sort: (PracticeOrder) -> Unit,
) {
    BrowseTabs(state.counts, selection.tab, select)
    key(selection.category, selection.tab, selection.order) {
        // Never expose the previous tab's actions under a new selection.
        if (selection == state.selection) {
            BrowseShown(selection, state.entries.size)
            BrowseResults(state, open, bookmark, select, sort)
        } else {
            PendingList("실습을 불러오는 중…")
        }
    }
}

@Composable
private fun BrowseTabs(totals: PracticeCounts, tab: Int, select: (Int) -> Unit) {
    val palette = MaterialTheme.colorScheme
    val counts = listOf(totals.pending, totals.completed, totals.saved)
    SecondaryTabRow(selectedTabIndex = tab, containerColor = palette.background) {
        listOf("할 실습", "완료한 실습", "저장함").forEachIndexed { index, title ->
            Tab(
                selected = tab == index,
                onClick = { select(index) },
                selectedContentColor = palette.primary,
                unselectedContentColor = palette.onSurfaceVariant,
                modifier = Modifier.heightIn(min = 48.dp),
            ) {
                Text(
                    title, Modifier.fillMaxWidth().padding(top = 6.dp),
                    fontSize = 13.sp, lineHeight = 18.sp, textAlign = TextAlign.Center,
                    style = PracticeHeading,
                    fontWeight = if (tab == index) FontWeight.Bold else FontWeight.Medium,
                )
                Text(counts[index].toString(), Modifier.padding(bottom = 6.dp), fontSize = 12.sp, lineHeight = 17.sp)
            }
        }
    }
}

@Composable
private fun BrowseResults(
    state: BrowseUiState,
    open: (String) -> Unit,
    bookmark: (String) -> Unit,
    select: (Int) -> Unit,
    sort: (PracticeOrder) -> Unit,
) {
    val (_, tab, order) = state.selection
    val entries = state.entries
    val palette = MaterialTheme.colorScheme
    LazyColumn(contentPadding = PaddingValues(start = 21.dp, end = 21.dp, bottom = 18.dp)) {
        item(key = "browse:sort", contentType = "sort") {
            Row(
                Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.End,
            ) {
                TextButton(onClick = {
                    val orders = PracticeOrder.entries
                    sort(orders[(order.ordinal + 1) % orders.size])
                }) {
                    val label = when {
                        order != PracticeOrder.DEFAULT -> order.title
                        tab == 1 -> "최근 완료순"
                        tab == 2 -> "최근 저장순"
                        else -> order.title
                    }
                    Icon(Icons.AutoMirrored.Filled.Sort, null, Modifier.size(16.dp), palette.onSurfaceVariant)
                    Text(label, Modifier.padding(start = 5.dp), color = palette.onSurfaceVariant, fontSize = 12.sp)
                }
            }
        }
        if (entries.isEmpty()) {
            item(key = "browse:empty", contentType = "empty") { PracticeEmpty(state.counts, tab, switch = select) }
        }
        itemsIndexed(
            entries,
            key = { _, entry -> "practice:${entry.practice.id}" },
            contentType = { index, _ -> if (state.spotlight != null && index == 0) "spotlight" else "practice" },
        ) { index, entry ->
            entry.section?.let { SectionLabel(it) }
            val practice = entry.practice
            if (state.spotlight != null && index == 0) {
                val offer = remember(practice.id) { PracticeOffer("spotlight", index) }
                Spotlight(
                    practice, state.spotlight,
                    modifier = exposureModifier(offer) { offer.seen() },
                    open = {
                        offer.select(practice.id, !practice.unread)
                        open(practice.id)
                    }, bookmark = { bookmark(practice.id) },
                )
            } else {
                PracticeItem(practice, {
                    PracticeOpening.request(it, "list", !practice.unread)
                    open(it)
                }, bookmark)
            }
        }
    }
}

@Composable
private fun SectionLabel(label: String) {
    Text(
        label, Modifier.padding(top = 22.dp, bottom = 2.dp).semantics { heading() },
        fontWeight = FontWeight.SemiBold, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}
