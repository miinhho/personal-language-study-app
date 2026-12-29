package io.github.miinhho.study.practice

import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Sort
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.key
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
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
    Column {
        TopBar(selection.category ?: "전체 실습", back) {
            IconButton(onClick = search) { Icon(Icons.Default.Search, "검색") }
        }
        BrowseTabs(state.counts, selection.tab, select)
        key(selection.category, selection.tab, selection.order) {
            // Never expose the previous tab's actions under a new selection.
            if (selection == state.selection) {
                BrowseResults(state, open, bookmark, select, sort)
            } else {
                PendingList("실습을 불러오는 중…")
            }
        }
    }
}

@Composable
private fun BrowseTabs(totals: PracticeCounts, tab: Int, select: (Int) -> Unit) {
    val palette = MaterialTheme.colorScheme
    Row(
        Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).selectableGroup().padding(horizontal = 12.dp),
    ) {
        val counts = listOf(totals.fresh, totals.seen, totals.saved)
        listOf("새 실습", "본 실습", "저장함").forEachIndexed { index, title ->
            val active = tab == index
            val accent = if (active) palette.primary else palette.onSurfaceVariant
            Column(
                Modifier.width(IntrinsicSize.Max).selectable(active, role = Role.Tab) { select(index) },
            ) {
                Row(
                    Modifier.padding(horizontal = 10.dp, vertical = 13.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(title, color = accent, fontWeight = if (active) FontWeight.Bold else FontWeight.Medium, fontSize = 13.sp)
                    Text(counts[index].toString(), Modifier.padding(start = 5.dp), color = accent, fontSize = 11.sp)
                }
                if (active) HorizontalDivider(thickness = 2.dp, color = accent)
            }
        }
    }
    HorizontalDivider()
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
                        tab == 1 -> "최근 열람순"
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
                Spotlight(
                    practice, state.spotlight,
                    open = { open(practice.id) }, bookmark = { bookmark(practice.id) },
                )
            } else {
                PracticeItem(practice, open, bookmark)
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
