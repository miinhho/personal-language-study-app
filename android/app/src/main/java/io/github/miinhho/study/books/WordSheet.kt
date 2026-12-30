package io.github.miinhho.study.books

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.intl.Locale
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.analytics.Ux
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.first
import io.github.miinhho.study.data.FolderSummary
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.model.isManual
import io.github.miinhho.study.ui.BaseForm
import io.github.miinhho.study.ui.CollectButton
import io.github.miinhho.study.ui.WordExample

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
    origin: String = "unknown",
) {
    val sheet = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    var displayed by rememberSaveable(wordId) { mutableStateOf<String?>(null) }
    ModalBottomSheet(
        onDismissRequest = close,
        sheetState = sheet,
        containerColor = MaterialTheme.colorScheme.surface,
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
            } else {
                val mode = if (state.folders == null) "detail" else "picker"
                LaunchedEffect(wordId, mode) {
                    if (displayed == mode) return@LaunchedEffect
                    snapshotFlow { sheet.isVisible }.first { it }
                    val from = if (displayed == "detail") "detail" else origin
                    Ux.emit("word_surface_viewed", "surface" to mode, "origin" to from)
                    displayed = mode
                }
                WordContent(state, word, pick, close, open, toggle, create)
            }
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
) {
    var creating by rememberSaveable(word.id) { mutableStateOf(false) }
    Column(Modifier.fillMaxWidth().padding(horizontal = 22.dp)) {
        val original = LocalTextStyle.current.copy(localeList = LocaleList(Locale(word.lang)))
        val use = word.original?.usage
        val surface = use?.surface ?: word.lemma
        if (state.folders != null) {
            Text("단어장 선택", fontSize = 20.sp, fontWeight = FontWeight.Bold)
            LazyColumn(Modifier.weight(1f, fill = false)) {
                item(key = "lemma", contentType = "lemma") {
                    Text(
                        surface, Modifier.padding(top = 8.dp), style = original,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    BaseForm(word.lang, use)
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
        } else {
            val learnerExample = state.learnerExample
            LazyColumn(Modifier.weight(1f, fill = false)) {
                item(key = "detail", contentType = "detail") {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(
                            surface, Modifier.weight(1f), style = original,
                            fontSize = 22.sp, lineHeight = 30.sp, fontWeight = FontWeight.Bold,
                        )
                        IconButton(onClick = close) { Icon(Icons.Default.Close, "닫기") }
                    }
                    val meaning = use?.meaning ?: word.meaning
                    if (!word.isManual && meaning.isNotBlank()) Text(meaning, fontSize = 17.sp)
                    BaseForm(word.lang, use)
                    Spacer(Modifier.height(16.dp))
                }
                itemsIndexed(
                    word.sources,
                    key = { _, it -> "${it.practiceId}:${it.line}:${it.usage.start}:${it.usage.end}" },
                    contentType = { _, _ -> "example" },
                ) { index, source ->
                    if (index > 0 && !word.isManual) {
                        Text(
                            "${source.usage.surface} · ${source.usage.meaning}", Modifier.padding(bottom = 8.dp),
                            style = original, fontWeight = FontWeight.Medium,
                        )
                    }
                    val line = state.examples[source]
                    if (line != null) {
                        WordExample(word.lang, line, source.usage)
                        TextButton(
                            onClick = {
                                Ux.emit("source_followed", "origin" to "word", "target" to "original")
                                close()
                                open(source.practiceId, source.line)
                            },
                            contentPadding = PaddingValues(0.dp),
                        ) {
                            Text("원래 대화 보기")
                            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, null, Modifier.size(16.dp))
                        }
                    }
                }
                if (learnerExample != null) {
                    item(key = "learnerExample", contentType = "action") {
                        TextButton(
                            onClick = {
                                Ux.emit("source_followed", "origin" to "word", "target" to "example")
                                close()
                                open(learnerExample.practiceId, learnerExample.line)
                            },
                            contentPadding = PaddingValues(0.dp),
                        ) {
                            Text("내 대사 보기")
                            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, null, Modifier.size(16.dp))
                        }
                    }
                }
            }
            CollectButton(Modifier.padding(vertical = 12.dp), pick = pick)
        }
    }
    if (creating && state.folders != null) {
        NewFolderDialog(state.folders.map { it.name }, dismiss = { creating = false }) {
            create(it, word.id)
            creating = false
        }
    }
}
