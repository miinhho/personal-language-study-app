package io.github.miinhho.study.books

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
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
) {
    val (lang, total, recent, folders) = state
    var creating by rememberSaveable(lang) { mutableStateOf(false) }
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 21.dp, end = 21.dp, bottom = 18.dp),
    ) {
        item(key = "summary", contentType = "summary") {
            Row(
                Modifier.fillMaxWidth().padding(top = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    "단어장", Modifier.weight(1f).semantics { heading() },
                    style = MaterialTheme.typography.headlineLarge,
                )
                IconButton(onClick = calendar) {
                    Icon(Icons.Outlined.CalendarMonth, "수집 기록", tint = MaterialTheme.colorScheme.primary)
                }
            }
            BookHeading("최근 저장") {
                TextButton(onClick = { folder(null) }) {
                    Text("전체 표현")
                    Text(" $total")
                    NextArrow()
                }
            }
            if (total == 0) EmptyBook("저장한 표현이 없어요.")
        }
        itemsIndexed(recent, key = { _, word -> "word:${word.id}" }, contentType = { _, _ -> "word" }) { index, item ->
            if (index > 0) HorizontalDivider()
            WordRow(item) { showWord(item.id) }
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
