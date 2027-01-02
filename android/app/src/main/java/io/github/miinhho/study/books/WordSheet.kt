package io.github.miinhho.study.books

import io.github.miinhho.study.analytics.KanjiOrigin
import io.github.miinhho.study.analytics.kanjiExposure
import io.github.miinhho.study.expression.ExpressionDetail
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import io.github.miinhho.study.ui.forLanguage
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Layers
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.ScreenState
import kotlinx.coroutines.flow.Flow
import io.github.miinhho.study.data.FolderSummary
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.ui.lemmaMeaning

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun WordSheet(
    details: Flow<WordSheetUiState>,
    wordId: String,
    pick: () -> Unit,
    close: () -> Unit,
    open: (String, Int) -> Unit,
    toggle: (String, String) -> Unit,
    create: (String, String?) -> Unit,
    reviewing: Boolean = false,
) {
    ScreenState(
        details,
        loading = {
            Box(Modifier.fillMaxWidth().height(120.dp), contentAlignment = Alignment.Center) {
                TextButton(onClick = close) { Text("닫기") }
            }
        },
        onFailure = {
            Column(Modifier.padding(24.dp)) {
                Text("표현을 불러오지 못했어요. 잠시 후 다시 시도해 주세요.")
                TextButton(onClick = close) { Text("닫기") }
            }
        },
    ) { state ->
        val word = state.word
        if (word == null || word.id != wordId) {
            LaunchedEffect(wordId) { close() }
        } else if (state.folders != null) {
            ModalBottomSheet(
                onDismissRequest = close,
                sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
                containerColor = MaterialTheme.colorScheme.surface,
            ) {
                WordContent(state, word, pick, close, open, toggle, create)
            }
        } else {
            WordContent(state, word, pick, close, open, toggle, create, reviewing)
        }
    }
}

@Composable
internal fun WordContent(
    state: WordSheetUiState,
    word: Word,
    pick: () -> Unit,
    close: () -> Unit,
    open: (String, Int) -> Unit,
    toggle: (String, String) -> Unit,
    create: (String, String?) -> Unit,
    reviewing: Boolean = false,
) {
    val choices = if (word.lang == "ja") kanjiExposure(KanjiOrigin.Books, word.id) else null
    if (state.folders == null) {
        ExpressionDetail(
            word.lang, word.lemma, word.lemmaMeaning,
            word.sources, state.examples, close, state.learnerExample, open, choices,
            action = {
                if (!reviewing) IconButton(pick) { Icon(Icons.Outlined.Layers, "단어장 분류") }
            },
            footer = if (!reviewing) null else {
                { OutlinedButton(onClick = close, modifier = Modifier.fillMaxWidth().heightIn(min = 50.dp)) {
                    Text("평가로 돌아가기")
                } }
            },
        )
        return
    }
    var creating by rememberSaveable(word.id) { mutableStateOf(false) }
    Column(Modifier.fillMaxWidth().padding(horizontal = 22.dp)) {
        val original = LocalTextStyle.current.forLanguage(word.lang)
        Text("단어장 선택", fontSize = 20.sp, fontWeight = FontWeight.Bold)
        LazyColumn(Modifier.weight(1f, fill = false)) {
            item(key = "lemma", contentType = "lemma") {
                Text(
                    word.lemma, Modifier.padding(top = 8.dp), style = original,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Text("전체 표현에 저장됨", style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(vertical = 8.dp))
            }
            itemsIndexed(
                state.folders, key = { _, item -> item.id }, contentType = { _, _ -> "folder" },
            ) { index, folder ->
                if (index > 0) HorizontalDivider()
                val summary = FolderSummary(folder.id, folder.name, folder.wordIds.size)
                FolderRow(word.lang, summary, index, word.id in folder.wordIds) {
                    toggle(folder.id, word.id)
                }
            }
            item(key = "create", contentType = "action") { AddBookAction("새 단어장") { creating = true } }
        }
        FinishSelection(close)
    }
    if (creating) {
        NewFolderDialog(state.folders.map { it.name }, dismiss = { creating = false }) {
            create(it, word.id)
            creating = false
        }
    }
}
