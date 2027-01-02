package io.github.miinhho.study.books

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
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
import kotlinx.coroutines.flow.Flow
import io.github.miinhho.study.data.FolderSummary
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.kanji.KanjiRows
import io.github.miinhho.study.review.ReviewExpression
import io.github.miinhho.study.review.rememberReviewSpeech
import io.github.miinhho.study.ui.TopBar
import io.github.miinhho.study.ui.WordExample
import io.github.miinhho.study.ui.lemmaMeaning
import io.github.miinhho.study.ui.contextLabel
import io.github.miinhho.study.ui.lemmaRuby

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
    if (state.folders == null) {
        ExpressionDetail(
            word.lang, word.lemma, word.sources.firstNotNullOfOrNull { it.usage.lemmaMeaning }
                ?: word.meaning.takeIf { word.original == null && !word.sense.startsWith("manual:") },
            word.sources, state.examples, close, state.learnerExample, open,
        ) {
            OutlinedButton(onClick = if (reviewing) close else pick, modifier = Modifier.fillMaxWidth().heightIn(min = 50.dp)) {
                Text(if (reviewing) "평가로 돌아가기" else "저장됨 · 단어장 분류")
            }
        }
        return
    }
    var creating by rememberSaveable(word.id) { mutableStateOf(false) }
    Column(Modifier.fillMaxWidth().padding(horizontal = 22.dp)) {
        val original = LocalTextStyle.current.copy(localeList = LocaleList(Locale(word.lang)))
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

@Composable
internal fun ExpressionDetail(
    lang: String,
    lemma: String,
    meaning: String?,
    sources: List<Source>,
    examples: Map<Source, Line>,
    close: () -> Unit,
    other: Source? = null,
    open: ((String, Int) -> Unit)? = null,
    footer: @Composable () -> Unit,
) {
    val first = sources.firstOrNull()
    val ruby = first?.let { examples[it]?.lemmaRuby(it.usage) }.orEmpty()
    val speech = rememberReviewSpeech(lang)
    Column(Modifier.fillMaxSize()) {
        TopBar("표현 상세", close)
        LazyColumn(
            Modifier.weight(1f).padding(horizontal = 22.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            contentPadding = PaddingValues(vertical = 12.dp),
        ) {
            item {
                ReviewExpression(lang, lemma, ruby, true, speech, 1f)
                if (!meaning.isNullOrBlank()) {
                    Text(meaning, fontSize = 20.sp, fontWeight = FontWeight.SemiBold)
                }
                Spacer(Modifier.height(16.dp))
                if (lang == "ja" && first != null) KanjiRows(first)
            }
            itemsIndexed(sources + listOfNotNull(other)) { index, source ->
                if (index == 0 || source == other) {
                    Text(
                        if (source == other) "다른 예문" else "만난 문장",
                        Modifier.fillMaxWidth().padding(vertical = 12.dp),
                        style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold,
                    )
                }
                val use = source.usage
                if (!use.sense.startsWith("manual:") && (use.surface != lemma || use.meaning != meaning)) {
                    Text(
                        use.contextLabel, Modifier.fillMaxWidth().padding(bottom = 8.dp),
                        style = LocalTextStyle.current.copy(localeList = LocaleList(Locale(lang))),
                    )
                }
                examples[source]?.let { line ->
                    WordExample(lang, line, use)
                    if (open != null) {
                        TextButton(onClick = { open(source.practiceId, source.line) }) {
                            Text(when {
                                source == other -> "내 대사 보기"
                                source.practiceId.startsWith("grammar_") -> "교재 보기"
                                else -> "원래 대화 보기"
                            })
                            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, null, Modifier.size(16.dp))
                        }
                    }
                }
            }
        }
        Box(Modifier.fillMaxWidth().padding(horizontal = 22.dp, vertical = 12.dp)) { footer() }
    }
}
