package io.github.miinhho.study.books

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.outlined.CalendarMonth
import androidx.compose.material.icons.outlined.Layers
import androidx.compose.material.icons.outlined.Schedule
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalInspectionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.intl.Locale
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.model.Folder
import io.github.miinhho.study.model.StudyState
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.model.dueCount
import io.github.miinhho.study.model.isManual
import io.github.miinhho.study.ui.BaseForm
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

internal fun StudyState.today(): LocalDate =
    Instant.ofEpochMilli(now).atZone(ZoneId.systemDefault()).toLocalDate()

@Composable
fun BooksScreen(
    state: StudyState,
    folder: (String?) -> Unit,
    calendar: () -> Unit,
    review: (String?) -> Unit,
    create: (String, String?) -> Unit,
) {
    val counts = remember(state.words) { collectionCounts(state.words) }
    val due = remember(state.words, state.lang, state.now) { state.dueCount() }
    BooksContent(state.lang, state.today(), state.words.size, due, counts, state.folders, folder, calendar, review, create)
}

@Composable
private fun BooksContent(
    lang: String,
    today: LocalDate,
    total: Int,
    due: Int,
    counts: Map<String, Int>,
    folders: List<Folder>,
    folder: (String?) -> Unit,
    calendar: () -> Unit,
    review: (String?) -> Unit,
    create: (String, String?) -> Unit,
) {
    var creating by rememberSaveable(lang) { mutableStateOf(false) }
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 21.dp, end = 21.dp, bottom = 18.dp),
    ) {
        item(key = "summary", contentType = "summary") {
            Row(
                Modifier.fillMaxWidth().padding(top = 4.dp, bottom = 18.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    "단어장", Modifier.weight(1f).semantics { heading() },
                    style = MaterialTheme.typography.headlineLarge,
                )
                ReviewClock(due) { review(null) }
            }
            Surface(
                onClick = { folder(null) },
                shape = RoundedCornerShape(18.dp),
                color = MaterialTheme.colorScheme.surfaceContainer,
            ) {
                Row(
                    Modifier.fillMaxWidth().padding(16.dp),
                    horizontalArrangement = Arrangement.spacedBy(14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(Icons.Outlined.Layers, null, tint = MaterialTheme.colorScheme.primary)
                    Text("전체 표현", Modifier.weight(1f), fontWeight = FontWeight.Bold, fontSize = 16.sp)
                    Text(
                        total.toString(), color = MaterialTheme.colorScheme.primary,
                        fontWeight = FontWeight.SemiBold, fontSize = 14.sp,
                    )
                    NextArrow()
                }
            }
        }
        item(key = "recent", contentType = "recent") {
            BookHeading("최근 수집") {
                IconButton(onClick = calendar) {
                    Icon(Icons.Outlined.CalendarMonth, "수집 기록", tint = MaterialTheme.colorScheme.primary)
                }
            }
            RecentHeatmap(lang, today, counts, calendar)
        }
        item(key = "folders", contentType = "heading") {
            BookHeading("내 단어장") {
                IconButton(onClick = { creating = true }) {
                    Icon(Icons.Default.Add, "새 단어장", tint = MaterialTheme.colorScheme.primary)
                }
            }
        }
        itemsIndexed(folders, key = { _, item -> item.id }, contentType = { _, _ -> "folder" }) { index, item ->
            if (index > 0) HorizontalDivider()
            FolderRow(lang, item, index) { folder(item.id) }
        }
    }
    if (creating) {
        NewFolderDialog(folders, dismiss = { creating = false }) {
            create(it, null)
            creating = false
        }
    }
}

@Composable
private fun BookHeading(title: String, action: @Composable () -> Unit) {
    Row(
        Modifier.padding(top = 15.dp, bottom = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            title, Modifier.weight(1f).semantics { heading() },
            style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold,
        )
        action()
    }
}

@Composable
internal fun ReviewClock(due: Int, start: () -> Unit) {
    val colors = MaterialTheme.colorScheme
    Surface(
        onClick = start,
        shape = RoundedCornerShape(15.dp),
        color = if (due == 0) colors.primaryContainer else colors.primary,
        contentColor = if (due == 0) colors.primary else colors.onPrimary,
        modifier = Modifier.semantics {
            contentDescription = if (due == 0) "복습 완료" else "복습 ${due}개"
        },
    ) {
        Row(
            Modifier.heightIn(min = 44.dp).padding(horizontal = 15.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            if (due == 0) {
                Icon(Icons.Default.Check, null, Modifier.size(20.dp))
            } else {
                Icon(Icons.Outlined.Schedule, null, Modifier.size(20.dp))
                Text(due.toString(), fontSize = 15.sp, fontWeight = FontWeight.Bold)
            }
        }
    }
}

@Composable
private fun NextArrow() {
    Icon(
        Icons.AutoMirrored.Filled.KeyboardArrowRight, null,
        Modifier.size(18.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

private val enFolders = listOf(Color(0xFF6C96C9), Color(0xFF7DB0A5), Color(0xFFD6AA75), Color(0xFFA5AAB7))
private val jaFolders = listOf(Color(0xFFD38262), Color(0xFF8E9F87), Color(0xFFD5A576), Color(0xFFA9A4A0))

@Composable
private fun FolderIcon(lang: String, index: Int) {
    val palette = if (lang == "ja") jaFolders else enFolders
    val color = palette[index % palette.size]
    Canvas(Modifier.size(42.dp, 37.dp)) {
        val radius = CornerRadius(4.dp.toPx())
        drawRoundRect(color, Offset(0f, 3.dp.toPx()), Size(19.dp.toPx(), 14.dp.toPx()), radius)
        drawRoundRect(color, Offset(0f, 8.dp.toPx()), Size(size.width, 26.dp.toPx()), radius)
        drawRoundRect(
            Color.White.copy(alpha = .8f), Offset(5.dp.toPx(), 10.dp.toPx()),
            Size(32.dp.toPx(), 20.dp.toPx()), radius,
        )
        drawRect(color, Offset(0f, 16.dp.toPx()), Size(size.width, 15.dp.toPx()))
        drawRoundRect(
            Color.White.copy(alpha = .18f), Offset(0f, 16.dp.toPx()),
            Size(size.width, 18.dp.toPx()), radius,
        )
    }
}

@Composable
internal fun FolderRow(
    lang: String,
    folder: Folder,
    index: Int,
    checked: Boolean? = null,
    click: () -> Unit,
) {
    BookRow(checked, click, leading = { FolderIcon(lang, index) }) {
        Text(folder.name, Modifier.weight(1f), fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
        if (checked == null) {
            Text(folder.wordIds.size.toString(), fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

@Composable
internal fun WordRow(word: Word, checked: Boolean? = null, usage: Usage? = word.original?.usage, click: () -> Unit) {
    BookRow(checked, click) {
        Column(Modifier.weight(1f)) {
            Text(
                usage?.surface ?: word.lemma, fontSize = if (checked == null) 18.sp else 15.sp,
                fontWeight = FontWeight.SemiBold,
                style = LocalTextStyle.current.copy(localeList = LocaleList(Locale(word.lang))),
            )
            val meaning = usage?.meaning ?: word.meaning
            if (meaning.isNotBlank()) {
                Text(
                    if (word.isManual) "문장 뜻 · $meaning" else meaning,
                    Modifier.padding(top = 4.dp), fontSize = 14.sp,
                    lineHeight = 21.sp, color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            BaseForm(word.lang, usage)
        }
    }
}

@Composable
private fun BookRow(
    checked: Boolean?,
    click: () -> Unit,
    leading: @Composable () -> Unit = {},
    content: @Composable RowScope.() -> Unit,
) {
    val action = if (checked == null) Modifier.clickable(onClick = click)
    else Modifier.toggleable(value = checked, role = Role.Checkbox, onValueChange = { click() })
    Row(
        Modifier.fillMaxWidth().then(action).padding(vertical = 13.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(13.dp),
    ) {
        leading()
        content()
        if (checked == null) NextArrow()
        else Icon(
            if (checked) Icons.Default.Check else Icons.Default.Add, null,
            tint = MaterialTheme.colorScheme.primary,
        )
    }
}

@Composable
fun BookSearch(state: StudyState, query: String, folder: (String?) -> Unit, word: (String) -> Unit) {
    if (state.words.isEmpty() && state.folders.isEmpty()) {
        EmptyBook("대화에서 담은 표현이 여기에 표시돼요.")
        return
    }
    val lang = state.lang
    val text = query.trim()
    val words = state.words
    val folders = state.folders
    val scroll = key(lang, text) { rememberLazyListState() }
    // Keep the scroll state while a refreshed collection is being searched.
    // A different query or snapshot must never show the previous result.
    val matches = if (text.isEmpty()) null else {
        val index = remember(folders, words, state.practices) { BookSearchIndex(folders, words, state.practices) }
        val result = key(lang, text, index) {
            if (LocalInspectionMode.current) remember { index.search(text) } else {
                val found by produceState<BookMatches?>(null, index, text) {
                    value = withContext(Dispatchers.Default) { index.search(text) }
                }
                found
            }
        }
        if (result == null) {
            EmptyBook("검색 중…")
            return
        }
        result
    }
    val folderCount = matches?.folders?.size ?: folders.size
    val wordCount = matches?.words?.size ?: words.size
    LazyColumn(
        state = scroll,
        modifier = Modifier.fillMaxWidth(),
        contentPadding = PaddingValues(horizontal = 21.dp),
    ) {
        items(
            count = folderCount,
            key = { "folder:${(matches?.folders?.get(it)?.value ?: folders[it]).id}" },
            contentType = { "folder" },
        ) { row ->
            if (row > 0) HorizontalDivider()
            val match = matches?.folders?.get(row)
            val item = match?.value ?: folders[row]
            FolderRow(lang, item, match?.index ?: row) { folder(item.id) }
        }
        items(
            count = wordCount,
            key = { "word:${(matches?.words?.get(it)?.word ?: words[it]).id}" },
            contentType = { "word" },
        ) { index ->
            if (index > 0 || folderCount > 0) HorizontalDivider()
            val match = matches?.words?.get(index)
            val entry = match?.word ?: words[index]
            WordRow(entry, usage = match?.usage ?: entry.original?.usage) { word(entry.id) }
        }
        if (folderCount == 0 && wordCount == 0) item(key = "empty", contentType = "empty") {
            EmptyBook("검색 결과가 없어요.")
        }
    }
}

@Composable
internal fun EmptyBook(text: String) {
    Box(Modifier.fillMaxWidth().padding(vertical = 56.dp), contentAlignment = Alignment.Center) {
        Text(text, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}
