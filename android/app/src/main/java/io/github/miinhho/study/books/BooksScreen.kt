package io.github.miinhho.study.books

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import io.github.miinhho.study.ui.ReviewBanner
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Folder
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.sp
import androidx.compose.material.icons.outlined.CalendarMonth
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp

@Composable
internal fun BooksScreen(
    state: BooksUiState,
    folder: (String?) -> Unit,
    calendar: () -> Unit,
    showWord: (String) -> Unit,
    create: (String, String?) -> Unit,
    review: () -> Unit,
    practice: () -> Unit,
) {
    val (lang, total, recent, folders) = state
    var creating by rememberSaveable(lang) { mutableStateOf(false) }
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 21.dp, end = 21.dp, bottom = 18.dp),
    ) {
        item(key = "summary") {
            if (total > 0) ReviewBanner("단어 복습", state.due, review) {
                Icon(Icons.AutoMirrored.Outlined.MenuBook, null)
            }
            BookHeading("내 단어장") {
                IconButton(onClick = { creating = true }) {
                    Icon(Icons.Default.Add, "새 단어장", tint = MaterialTheme.colorScheme.primary)
                }
            }
            Surface(onClick = { folder(null) }) {
                Row(Modifier.fillMaxWidth().padding(vertical = 12.dp), verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    Icon(Icons.AutoMirrored.Outlined.MenuBook, null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
                    Text("전체 표현", Modifier.weight(1f), fontWeight = FontWeight.SemiBold)
                    Text("$total", color = MaterialTheme.colorScheme.onSurfaceVariant)
                    NextArrow()
                }
            }
        }
        itemsIndexed(folders.chunked(2), key = { _, pair -> "folders:" + pair.first().id }) { _, pair ->
            Row(Modifier.fillMaxWidth().padding(top = 10.dp), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                pair.forEachIndexed { column, item ->
                    val tint = if (column == 0) Color(0xFF956443) else Color(0xFF477B68)
                    Surface(onClick = { folder(item.id) }, modifier = Modifier.weight(1f),
                        color = tint.copy(alpha = .10f), contentColor = MaterialTheme.colorScheme.onSurface, shape = RoundedCornerShape(14.dp)) {
                        Column(Modifier.padding(horizontal = 14.dp, vertical = 12.dp)) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Icon(Icons.Default.Folder, null, tint = tint, modifier = Modifier.size(22.dp))
                                Spacer(Modifier.weight(1f))
                                Text(item.count.toString(), color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                            Text(item.name, Modifier.padding(top = 8.dp), fontWeight = FontWeight.SemiBold, fontSize = 14.sp)
                        }
                    }
                }
                if (pair.size == 1) Spacer(Modifier.weight(1f))
            }
        }
        item(key = "recent") {
            BookHeading("최근 저장") {
                IconButton(onClick = calendar) {
                    Icon(Icons.Outlined.CalendarMonth, "수집 기록", tint = MaterialTheme.colorScheme.primary)
                }
            }
            if (total == 0) {
                Column(Modifier.fillMaxWidth().padding(top = 40.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    Text("아직 저장한 표현이 없어요.", color = MaterialTheme.colorScheme.onSurfaceVariant)
                    TextButton(onClick = practice) { Text("실습 둘러보기") }
                }
            }
        }
        itemsIndexed(recent, key = { _, word -> "word:" + word.id }, contentType = { _, _ -> "word" }) { index, item ->
            if (index > 0) HorizontalDivider()
            WordRow(item) { showWord(item.id) }
        }
    }
    if (creating) {
        NewFolderDialog(folders.map { it.name }, dismiss = { creating = false }) {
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
