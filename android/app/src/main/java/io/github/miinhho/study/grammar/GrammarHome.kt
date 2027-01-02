package io.github.miinhho.study.grammar

import io.github.miinhho.study.analytics.GrammarResumed
import io.github.miinhho.study.analytics.SearchScope
import io.github.miinhho.study.analytics.Ux
import io.github.miinhho.study.search.filterExposure
import io.github.miinhho.study.ui.forLanguage
import io.github.miinhho.study.textbook.lessons
import io.github.miinhho.study.textbook.Entry
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.StudyViewModel
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.ui.TopBar
import kotlinx.coroutines.flow.map

@Composable
internal fun rememberReading(model: StudyViewModel) =
    remember(model) { model.settingsFor("ja").map { it to lessons } }

@Composable
internal fun ReadingState(model: StudyViewModel, content: @Composable (Settings, List<Entry>) -> Unit) {
    ScreenState(rememberReading(model)) { (settings, catalog) -> content(settings, catalog) }
}

@Composable
internal fun Contents(settings: Settings, catalog: List<Entry>, open: (String) -> Unit) {
    val recent = catalog.find { it.lesson.id == settings.grammarLast }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(start = 21.dp, end = 21.dp, bottom = 8.dp)) {
        // Keep the first chapter anchored when the bookmark arrives after the list.
        catalog.groupBy { it.chapter }.entries.forEachIndexed { index, (chapter, members) ->
            item(key = chapter) {
                if (index == 0 && recent != null) ResumeLesson(recent, open)
                Text(chapter, Modifier.padding(top = 22.dp, bottom = 8.dp), fontSize = 17.sp, fontWeight = FontWeight.Bold)
            }
            items(members, key = { it.lesson.id }) { entry -> LessonRow(entry, open) }
        }
    }
}

@Composable
private fun ResumeLesson(recent: Entry, open: (String) -> Unit) {
    Surface(
        onClick = {
            Ux.visit("ja", Ux.id())?.emit(GrammarResumed)
            open(recent.lesson.id)
        }, shape = RoundedCornerShape(16.dp),
        color = MaterialTheme.colorScheme.primaryContainer,
    ) {
        Row(Modifier.fillMaxWidth().padding(16.dp), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text("이어 읽기", fontSize = 13.sp, fontWeight = FontWeight.Bold, color = MaterialTheme.colorScheme.primary)
                Text(recent.lesson.title, style = japaneseStyle(), fontSize = 18.sp, fontWeight = FontWeight.Bold)
            }
            Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, null, tint = MaterialTheme.colorScheme.primary)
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
        ReadingState(model) { _, catalog ->
            val results = remember(catalog, query) { catalog.filter { it.matches(query) } }
            val opened = filterExposure(SearchScope.Grammar, query, results.size, catalog.isEmpty())
            key(query) {
                LazyColumn(contentPadding = PaddingValues(horizontal = 20.dp, vertical = 12.dp)) {
                    if (results.isEmpty()) item { EmptyMessage("검색 결과가 없어요.") }
                    items(results, key = { it.lesson.id }) { entry ->
                        LessonRow(entry, {
                            opened()
                            open(it)
                        }, showChapter = true)
                    }
                }
            }
        }
    }
}

@Composable
internal fun japaneseStyle() = LocalTextStyle.current.forLanguage("ja")

@Composable
private fun EmptyMessage(message: String) {
    Box(Modifier.fillMaxWidth().padding(vertical = 50.dp), contentAlignment = Alignment.Center) {
        Text(message, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun LessonRow(entry: Entry, open: (String) -> Unit, showChapter: Boolean = false) {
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
        Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, null, tint = colors.onSurfaceVariant)
    }
    HorizontalDivider(color = colors.outlineVariant)
}
