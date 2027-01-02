package io.github.miinhho.study.grammar

import io.github.miinhho.study.textbook.lessons
import io.github.miinhho.study.textbook.Entry
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.filled.Bookmark
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.StudyViewModel
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.ui.TopBar
import kotlinx.coroutines.flow.map

@Composable
internal fun ReadingState(model: StudyViewModel, content: @Composable (Settings, List<Entry>) -> Unit) {
    val flow = remember(model) { model.settingsFor("ja").map { it to lessons } }
    ScreenState(flow) { (settings, catalog) -> content(settings, catalog) }
}

@Composable
internal fun GrammarHome(model: StudyViewModel, open: (String) -> Unit) {
    ReadingState(model) { settings, catalog -> Contents(settings, catalog, open) }
}

@Composable
internal fun Contents(settings: Settings, catalog: List<Entry>, open: (String) -> Unit) {
    var favorites by rememberSaveable { mutableStateOf(false) }
    Column(Modifier.fillMaxSize().padding(horizontal = 20.dp)) {
        Text("문법", style = MaterialTheme.typography.headlineLarge)
        Row(Modifier.padding(vertical = 12.dp), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            listOf("목차", "즐겨찾기").forEachIndexed { index, title ->
                val checked = (index == 1) == favorites
                val colors = MaterialTheme.colorScheme
                Surface(
                    onClick = { favorites = index == 1 }, shape = CircleShape,
                    color = if (checked) colors.primaryContainer else colors.surfaceVariant,
                    contentColor = if (checked) colors.primary else colors.onSurface,
                ) {
                    Text(title, Modifier.padding(horizontal = 16.dp, vertical = 10.dp), fontSize = 14.sp,
                        fontWeight = if (checked) FontWeight.Bold else FontWeight.Normal)
                }
            }
        }
        val all = rememberLazyListState()
        val saved = rememberLazyListState()
        val entries = if (favorites) catalog.filter { it.lesson.id in settings.grammarFavorites } else catalog
        val recent = catalog.find { it.lesson.id == settings.grammarLast }
        LazyColumn(state = if (favorites) saved else all, contentPadding = PaddingValues(bottom = 24.dp)) {
            if (!favorites && recent != null) item(key = "recent") {
                TextButton(onClick = { open(recent.lesson.id) }, modifier = Modifier.fillMaxWidth()) {
                    Text("이어 읽기", fontWeight = FontWeight.Bold)
                    Text(recent.lesson.title, Modifier.weight(1f).padding(start = 12.dp), style = japaneseStyle())
                    Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, null)
                }
            }
            if (entries.isEmpty()) item { EmptyMessage("즐겨찾기에 담은 문법이 없어요.") }
            entries.groupBy { it.chapter }.forEach { (chapter, members) ->
                item(key = chapter) {
                    Text(chapter, Modifier.padding(top = 14.dp, bottom = 8.dp), fontSize = 17.sp, fontWeight = FontWeight.Bold)
                }
                items(members, key = { it.lesson.id }) { entry ->
                    LessonRow(entry, settings, open)
                }
            }
        }
    }
}

@Composable
internal fun GrammarSearchScreen(model: StudyViewModel, back: () -> Unit, open: (String) -> Unit) {
    var query by rememberSaveable { mutableStateOf("") }
    val focus = remember { FocusRequester() }
    Column(Modifier.fillMaxSize()) {
        TopBar("문법 검색", back)
        OutlinedTextField(
            value = query, onValueChange = { query = it }, singleLine = true,
            placeholder = { Text("문형, 뜻, 예문") },
            modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp).focusRequester(focus),
            trailingIcon = {
                if (query.isNotEmpty()) IconButton({ query = "" }) { Icon(Icons.Filled.Close, "검색어 지우기") }
            },
        )
        LaunchedEffect(Unit) { focus.requestFocus() }
        ReadingState(model) { settings, catalog ->
            val results = remember(catalog, query) { catalog.filter { it.matches(query) } }
            key(query) {
                LazyColumn(contentPadding = PaddingValues(horizontal = 20.dp, vertical = 12.dp)) {
                    if (results.isEmpty()) item { EmptyMessage("검색 결과가 없어요.") }
                    items(results, key = { it.lesson.id }) { entry ->
                        LessonRow(entry, settings, open, showChapter = true)
                    }
                }
            }
        }
    }
}

@Composable
internal fun japaneseStyle() = LocalTextStyle.current.copy(localeList = LocaleList("ja"))

@Composable
private fun EmptyMessage(message: String) {
    Box(Modifier.fillMaxWidth().padding(vertical = 50.dp), contentAlignment = Alignment.Center) {
        Text(message, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun LessonRow(entry: Entry, settings: Settings, open: (String) -> Unit, showChapter: Boolean = false) {
    val colors = MaterialTheme.colorScheme
    Row(
        Modifier.fillMaxWidth().clickable { open(entry.lesson.id) }.padding(vertical = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (!showChapter) Text(entry.label, Modifier.widthIn(min = 28.dp), color = colors.onSurfaceVariant, fontSize = 13.sp)
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(5.dp)) {
            if (showChapter) Text(entry.chapter, color = colors.primary, fontSize = 12.sp)
            Text(entry.lesson.title, style = japaneseStyle(), fontWeight = FontWeight.SemiBold, fontSize = 16.sp)
            Text(entry.lesson.goal, color = colors.onSurfaceVariant, fontSize = 14.sp)
        }
        if (entry.lesson.id in settings.grammarFavorites) {
            Icon(Icons.Filled.Bookmark, "즐겨찾기", Modifier.size(18.dp), tint = colors.primary)
        }
        Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, null, tint = colors.onSurfaceVariant)
    }
    HorizontalDivider(color = colors.outlineVariant)
}
