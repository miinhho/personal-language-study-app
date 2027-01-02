package io.github.miinhho.study.review

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material.icons.outlined.Layers
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

@Composable
internal fun ReviewHomeScreen(
    state: ReviewHomeState,
    words: () -> Unit,
    kanji: () -> Unit,
    arrange: (String) -> Unit,
    practice: () -> Unit,
) {
    LazyColumn(contentPadding = PaddingValues(bottom = 28.dp)) {
        item("header") {
            Text("복습", Modifier.padding(horizontal = 21.dp).semantics { heading() },
                style = MaterialTheme.typography.headlineLarge)
        }
        if (state.words + state.kanji > 0) {
            item("due") { Section("오늘의 복습") }
            if (state.words > 0) item("words") {
                ReviewRow("단어·표현", words, count = state.words) {
                    Icon(Icons.AutoMirrored.Outlined.MenuBook, null)
                }
            }
            if (state.kanji > 0) item("kanji") {
                ReviewRow("한자", kanji, count = state.kanji) {
                    Text("字", fontSize = 21.sp, fontWeight = FontWeight.Bold)
                }
            }
        } else item("done") {
            Text("오늘의 복습 완료", Modifier.padding(start = 21.dp, top = 22.dp),
                color = MaterialTheme.colorScheme.primary, fontWeight = FontWeight.SemiBold)
        }
        item("arrange") { Section("문장 배열") }
        if (state.exercises.isEmpty()) item("empty") {
            Column(Modifier.fillMaxWidth().padding(top = 26.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                Text("배열할 문장이 없어요", color = MaterialTheme.colorScheme.onSurfaceVariant)
                TextButton(onClick = practice) { Text("실습으로") }
            }
        }
        exercises(state.exercises, arrange)
    }
}

@Composable
private fun Section(label: String) {
    Text(label, Modifier.padding(horizontal = 21.dp).padding(top = 26.dp, bottom = 8.dp).semantics { heading() },
        fontWeight = FontWeight.Bold, fontSize = 17.sp)
}

@Composable
internal fun ExerciseResults(rows: List<Exercise>, arrange: (String) -> Unit) {
    LazyColumn {
        if (rows.isEmpty()) item { Text("검색 결과가 없어요", Modifier.padding(21.dp)) }
        exercises(rows, arrange)
    }
}

private fun LazyListScope.exercises(rows: List<Exercise>, arrange: (String) -> Unit) {
    items(rows, key = { "exercise:${it.id}" }) {
        ReviewRow(it.title, { arrange(it.id) }, excerpt = it.excerpt) {
            Icon(Icons.Outlined.Layers, null)
        }
    }
}

@Composable
private fun ReviewRow(
    title: String,
    open: () -> Unit,
    count: Int? = null,
    excerpt: String? = null,
    icon: @Composable () -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    Row(
        Modifier.fillMaxWidth().clickable(onClick = open).padding(horizontal = 21.dp, vertical = 14.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(42.dp).background(colors.primaryContainer, MaterialTheme.shapes.medium),
            contentAlignment = Alignment.Center) {
            CompositionLocalProvider(LocalContentColor provides colors.onPrimaryContainer, content = icon)
        }
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
            Text(title, fontSize = 16.sp, fontWeight = FontWeight.SemiBold)
            if (!excerpt.isNullOrBlank()) Text(excerpt, style = MaterialTheme.typography.bodyMedium,
                color = colors.onSurfaceVariant, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
        if (count != null) Text(count.toString(), color = colors.primary, fontWeight = FontWeight.Bold)
        Icon(Icons.Default.ChevronRight, null, Modifier.size(20.dp), tint = colors.onSurfaceVariant)
    }
    HorizontalDivider(Modifier.padding(horizontal = 21.dp), color = colors.outlineVariant)
}
