package io.github.miinhho.study.practice

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Sort
import androidx.compose.material.icons.filled.Bookmark
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.BookmarkBorder
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalInspectionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.intl.Locale
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.StudyState
import io.github.miinhho.study.ui.TopBar
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext

@Composable
fun BrowseScreen(
    state: StudyState,
    category: String?,
    filter: Int,
    back: () -> Unit,
    open: (String) -> Unit,
    bookmark: (String) -> Unit,
    search: () -> Unit,
) {
    val catalog = rememberCatalog(state, category)
    var tab by rememberSaveable(state.lang, category, filter) { mutableIntStateOf(filter) }
    var order by rememberSaveable(tab) { mutableStateOf(PracticeOrder.DEFAULT) }
    val events = if (tab == 1 && order == PracticeOrder.DEFAULT) state.events else emptyList()
    Column {
        TopBar(category ?: "전체 실습", back) {
            IconButton(onClick = search) { Icon(Icons.Default.Search, "검색") }
        }
        BrowseTabs(catalog, tab) { tab = it }
        key(state.lang, category, tab, order) {
            BrowseResults(catalog, tab, order, events, state.progress, open, bookmark, select = { tab = it }, sort = { order = it })
        }
    }
}

@Composable
private fun BrowseTabs(catalog: PracticeCatalog, tab: Int, select: (Int) -> Unit) {
    val palette = MaterialTheme.colorScheme
    Row(
        Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).selectableGroup().padding(horizontal = 12.dp),
    ) {
        val counts = listOf(catalog.fresh.size, catalog.seen.size, catalog.saved.size)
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
    catalog: PracticeCatalog,
    tab: Int,
    order: PracticeOrder,
    events: List<Event>,
    progress: Map<String, Progress>,
    open: (String) -> Unit,
    bookmark: (String) -> Unit,
    select: (Int) -> Unit,
    sort: (PracticeOrder) -> Unit,
) {
    val scroll = rememberLazyListState()
    val page = if (LocalInspectionMode.current) {
        remember(catalog, tab, order, events) { catalog.browse(tab, order, events) }
    } else {
        val result by produceState<BrowsePage?>(null, catalog, tab, order, events) {
            value = withContext(Dispatchers.Default) { catalog.browse(tab, order, events) }
        }
        result
    }
    if (page == null) {
        PendingList("실습을 불러오는 중…")
        return
    }
    val entries = page.entries
    val history = page.history
    val recommended = page.spotlight != null
    val today = catalog.date
    val palette = MaterialTheme.colorScheme
    LazyColumn(state = scroll, contentPadding = PaddingValues(start = 21.dp, end = 21.dp, bottom = 18.dp)) {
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
            item(key = "browse:empty", contentType = "empty") { PracticeEmpty(catalog, tab, switch = select) }
        }
        itemsIndexed(
            entries,
            key = { _, practice -> practice.id },
            contentType = { index, _ -> if (recommended && index == 0) "spotlight" else "practice" },
        ) { index, practice ->
            if (history != null) {
                val day = history.lastDay(practice)
                if (index == 0 || day != history.lastDay(entries[index - 1])) {
                    SectionLabel(
                        when (day) {
                            today.toString() -> "오늘"
                            today.minusDays(1).toString() -> "어제"
                            else -> day
                        },
                    )
                }
            }
            if (recommended && index == 1) SectionLabel("다른 새 실습")
            if (page.spotlight != null && index == 0) {
                Spotlight(
                    practice, page.spotlight,
                    progress[practice.id]?.savedAt != null,
                    open = { open(practice.id) }, bookmark = { bookmark(practice.id) },
                )
            } else {
                PracticeItem(practice, progress[practice.id], open, bookmark)
            }
        }
    }
}

@Composable
fun PracticeSearch(state: StudyState, query: String, open: (String, Int?) -> Unit, bookmark: (String) -> Unit) {
    val index = remember(state.practices, state.lang) {
        PracticeSearchIndex(readyPractices(state.practices, state.lang))
    }
    val term = query.trim()
    key(term) {
        val results = if (term.isEmpty() || index.waiting) index.all else key(index) {
            val matches by produceState<List<PracticeMatch>?>(null, index, term) {
                value = withContext(Dispatchers.Default) { index.search(term) }
            }
            matches
        }
        SearchResults(results, index.waiting, state.progress, open, bookmark)
    }
}

@Composable
internal fun SearchResults(
    results: List<PracticeMatch>?,
    waiting: Boolean,
    progress: Map<String, Progress>,
    open: (String, Int?) -> Unit,
    bookmark: (String) -> Unit,
) {
    val scroll = rememberLazyListState()
    if (results == null) {
        PendingList("검색 중…")
        return
    }
    LazyColumn(state = scroll, contentPadding = PaddingValues(horizontal = 21.dp, vertical = 12.dp)) {
        if (results.isEmpty()) {
            item(key = "search:empty", contentType = "empty") {
                if (waiting) WaitingForPractices()
                else Text("검색 결과가 없어요.", color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        } else {
            items(results, key = { it.practice.id }, contentType = { "practice" }) { match ->
                PracticeItem(
                    match.practice, progress[match.practice.id],
                    { open(it, match.lineIndex) }, bookmark, match.line.text,
                )
            }
        }
    }
}

// Keep the restored scroll position unmeasured until the real rows are available.
@Composable
private fun PendingList(label: String) {
    val show by produceState(false) {
        delay(180)
        value = true
    }
    if (show) Text(label, Modifier.padding(horizontal = 21.dp, vertical = 12.dp), color = MaterialTheme.colorScheme.onSurfaceVariant)
}

@Composable
private fun SectionLabel(label: String) {
    Text(
        label, Modifier.padding(top = 22.dp, bottom = 2.dp).semantics { heading() },
        fontWeight = FontWeight.SemiBold, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

@Composable
private fun BookmarkAction(saved: Boolean, bookmark: () -> Unit) {
    IconButton(onClick = bookmark) {
        Icon(
            if (saved) Icons.Filled.Bookmark else Icons.Outlined.BookmarkBorder,
            if (saved) "실습 저장 해제" else "실습 저장",
            Modifier.size(20.dp),
            if (saved) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
private fun PracticeItem(
    practice: Practice,
    progress: Progress?,
    open: (String) -> Unit,
    bookmark: (String) -> Unit,
    excerpt: String = practice.lines.first().text,
) {
    val palette = MaterialTheme.colorScheme
    Row(
        Modifier.fillMaxWidth().clickable(role = Role.Button) { open(practice.id) }.padding(vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (progress?.firstAt == null) {
            Spacer(Modifier.size(6.dp).background(palette.primary, CircleShape).semantics { contentDescription = "새 실습" })
        } else {
            Spacer(Modifier.width(6.dp))
        }
        Column(Modifier.weight(1f).padding(start = 10.dp)) {
            Text(practice.title, fontSize = 15.sp, lineHeight = 22.sp, fontWeight = FontWeight.SemiBold)
            Text(
                excerpt, Modifier.padding(top = 5.dp),
                fontSize = 12.sp, lineHeight = 20.sp, color = palette.onSurfaceVariant,
                style = TextStyle(localeList = LocaleList(Locale(practice.lang))),
                maxLines = 1, overflow = TextOverflow.Ellipsis,
            )
        }
        BookmarkAction(progress?.savedAt != null) { bookmark(practice.id) }
    }
    HorizontalDivider()
}

@Composable
private fun Spotlight(practice: Practice, suggestion: Suggestion, saved: Boolean, open: () -> Unit, bookmark: () -> Unit) {
    val palette = MaterialTheme.colorScheme
    val language = TextStyle(localeList = LocaleList(Locale(practice.lang)))
    Surface(
        onClick = open,
        shape = RoundedCornerShape(19.dp),
        color = palette.surfaceContainer,
    ) {
        Column(Modifier.padding(start = 18.dp, end = 6.dp, bottom = 18.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(
                    Icons.Outlined.AutoAwesome,
                    null, Modifier.size(16.dp), palette.primary,
                )
                Text(
                    if (suggestion.related) "관심 있는 주제의 대화" else "가장 최근에 만든 새 실습",
                    Modifier.weight(1f).padding(start = 6.dp), color = palette.primary,
                    fontSize = 11.sp, fontWeight = FontWeight.SemiBold,
                )
                BookmarkAction(saved, bookmark)
            }
            Column(Modifier.padding(end = 12.dp)) {
                Text(practice.title, fontSize = 20.sp, lineHeight = 28.sp, fontWeight = FontWeight.Bold)
                Text(suggestion.example.text, Modifier.padding(top = 7.dp), style = language, fontSize = 14.sp, lineHeight = 22.sp)
                Row(Modifier.fillMaxWidth().padding(top = 16.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        suggestion.exampleKeyword.orEmpty(),
                        Modifier.weight(1f), color = palette.onSurfaceVariant, fontSize = 12.sp, style = language,
                    )
                    StartArrow(palette.primary)
                }
            }
        }
    }
}
