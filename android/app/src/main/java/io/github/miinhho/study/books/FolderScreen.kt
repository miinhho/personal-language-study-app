package io.github.miinhho.study.books

import io.github.miinhho.study.ui.WordRow

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import io.github.miinhho.study.ui.ReviewDoneLabel
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.SwapVert
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.ui.TopBar
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.model.Folder

@Composable
internal fun FolderRoute(
    model: FolderViewModel,
    folderId: String?,
    back: () -> Unit,
    word: (String) -> Unit,
    review: (Folder?) -> Unit,
    toggle: (String, String) -> Unit,
    delete: (String) -> Unit,
    search: () -> Unit,
) {
    var byName by rememberSaveable(folderId) { mutableStateOf(false) }
    var choose by rememberSaveable(folderId) { mutableStateOf(false) }
    val rows = remember(model) { model.rows(snapshotFlow { byName }, snapshotFlow { choose }) }
    ScreenState(rows) { state ->
        FolderScreen(state, folderId, back, word, review, toggle, delete, search, { byName = !byName }, { choose = it })
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun FolderScreen(
    state: FolderUiState,
    folderId: String?,
    back: () -> Unit,
    word: (String) -> Unit,
    review: (Folder?) -> Unit,
    toggle: (String, String) -> Unit,
    delete: (String) -> Unit,
    search: () -> Unit,
    sort: () -> Unit,
    choosing: (Boolean) -> Unit,
) {
    var confirm by rememberSaveable(folderId) { mutableStateOf(false) }
    val folder = state.folder
    if (folderId != null && folder == null) {
        TopBar("단어장", back)
        return
    }
    val words = state.rows
    Column(Modifier.fillMaxSize()) {
        TopBar(folder?.name ?: "전체 표현", back) {
            IconButton(onClick = search) { Icon(Icons.Default.Search, "검색") }
        }
        LazyColumn(contentPadding = PaddingValues(horizontal = 21.dp, vertical = 10.dp)) {
            item(key = "actions", contentType = "actions") {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    BookAction(Icons.Default.SwapVert, if (state.byName) "이름순" else "최신순", sort)
                    Spacer(Modifier.weight(1f))
                    if (state.due > 0) {
                        FilledTonalButton(
                            onClick = { review(folder) },
                            colors = ButtonDefaults.filledTonalButtonColors(
                                containerColor = MaterialTheme.colorScheme.primaryContainer,
                                contentColor = MaterialTheme.colorScheme.primary,
                            ),
                            contentPadding = PaddingValues(horizontal = 14.dp, vertical = 8.dp),
                        ) {
                            Text("복습 ${state.due}개", fontWeight = FontWeight.Bold)
                            Icon(Icons.AutoMirrored.Filled.ArrowForward, null, Modifier.padding(start = 6.dp).size(18.dp))
                        }
                    } else if (words.isNotEmpty()) ReviewDoneLabel()
                }
                if (folder != null) {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                        AddBookAction("표현 추가") { choosing(true) }
                        Spacer(Modifier.weight(1f))
                        IconButton(onClick = { confirm = true }) {
                            Icon(Icons.Outlined.Delete, "단어장 삭제", tint = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                }
            }
            itemsIndexed(words, key = { _, item -> item.id }, contentType = { _, _ -> "word" }) { index, item ->
                if (index > 0) HorizontalDivider()
                WordRow(item) { word(item.id) }
            }
            if (words.isEmpty()) item(key = "empty", contentType = "empty") { EmptyBook("아직 저장한 표현이 없어요.") }
        }
    }
    if (folder == null) return
    state.choices?.let { choices ->
        ModalBottomSheet(
            onDismissRequest = { choosing(false) },
            sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
            containerColor = MaterialTheme.colorScheme.surface,
        ) {
            Column(Modifier.fillMaxWidth().padding(horizontal = 22.dp)) {
                Text("표현 추가", fontSize = 20.sp, fontWeight = FontWeight.Bold)
                LazyColumn(Modifier.weight(1f, fill = false)) {
                    itemsIndexed(choices, key = { _, item -> item.id }, contentType = { _, _ -> "selection" }) { index, item ->
                        if (index > 0) HorizontalDivider()
                        WordRow(item, item.id in folder.wordIds) { toggle(folder.id, item.id) }
                    }
                    if (choices.isEmpty()) item(key = "empty", contentType = "empty") {
                        EmptyBook("대화에서 표현을 먼저 담아 보세요.")
                    }
                }
                FinishSelection { choosing(false) }
            }
        }
    }
    if (confirm) {
        AlertDialog(
            onDismissRequest = { confirm = false },
            title = { Text("단어장을 삭제할까요?") },
            text = { Text("‘${folder.name}’에 담긴 표현과 복습 기록은 전체 표현에 남아요.") },
            dismissButton = { TextButton(onClick = { confirm = false }) { Text("취소") } },
            confirmButton = {
                TextButton(onClick = {
                    confirm = false
                    delete(folder.id)
                    back()
                }) {
                    Text("삭제", color = MaterialTheme.colorScheme.error)
                }
            },
        )
    }
}
