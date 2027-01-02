package io.github.miinhho.study.grammar

import io.github.miinhho.study.textbook.toggleLesson
import io.github.miinhho.study.textbook.Entry
import io.github.miinhho.study.expression.alternatives
import io.github.miinhho.study.expression.wholeLine
import io.github.miinhho.study.expression.rememberTarget
import io.github.miinhho.study.expression.CollectionAction
import io.github.miinhho.study.expression.OriginalText
import io.github.miinhho.study.expression.ExpressionBackdrop
import io.github.miinhho.study.expression.ExpressionSheet
import io.github.miinhho.study.expression.ExpressionSelection
import io.github.miinhho.study.expression.ExpressionAction
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.filled.Bookmark
import androidx.compose.material.icons.outlined.BookmarkBorder
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.StudyViewModel
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.ui.TopBar
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.launch

@Composable
internal fun GrammarLessonScreen(
    id: String,
    example: Int?,
    model: StudyViewModel,
    back: () -> Unit,
    open: (String) -> Unit,
    showWord: (String) -> Unit,
    pickFolder: (String) -> Unit,
) {
    ReadingState(model) { settings, catalog ->
        val index = catalog.indexOfFirst { it.lesson.id == id }
        if (index < 0) {
            TopBar("단원을 찾을 수 없어요", back)
            return@ReadingState
        }
        key(id) {
            LaunchedEffect(id, example) {
                // A detour from a vocabulary card must not replace the reader's own bookmark.
                if (example == null && settings.grammarLast != id) model.change("ja") { copy(grammarLast = id) }
            }
            var selection by remember { mutableStateOf<ExpressionSelection?>(null) }
            val snackbar = remember { SnackbarHostState() }
            val scope = rememberCoroutineScope()
            val entry = catalog[index]
            Box(Modifier.fillMaxSize()) {
                Reader(
                    entry, catalog.getOrNull(index + 1), example, settings, selection?.source,
                    back, open, { model.change("ja") { toggleLesson(id) } },
                ) { source ->
                    if (selection?.source != source) selection = source?.let(::ExpressionSelection)
                }
                selection?.let { request ->
                    val source = request.source
                    val record = { kind: String, line: Int, item: Source? -> model.writes.log(id, kind, line, item) }
                    val target = request.rememberTarget({ model.queries.word("ja", it) }, record)
                    var saving by remember { mutableStateOf(false) }
                    val practice = entry.lesson.practice
                    BackHandler { selection = null }
                    ExpressionBackdrop { selection = null }
                    ExpressionSheet(
                        lang = "ja", line = source.line, use = source.usage,
                        wholeLine = source == practice.wholeLine(source.line),
                        alternatives = practice.alternatives(source),
                        collectionAction = target.action, saving = saving,
                        modifier = Modifier.align(Alignment.BottomCenter).fillMaxHeight(0.85f).wrapContentHeight(Alignment.Bottom),
                        source = source, utterance = practice.lines[source.line],
                        action = handle@{ action ->
                            if (selection !== request || saving) return@handle
                            if (action is ExpressionAction.Select) {
                                selection = action.source?.let(::ExpressionSelection)
                                return@handle
                            }
                            if (target.action == CollectionAction.Checking) return@handle
                            if (target.action == CollectionAction.Retry) {
                                request.retry()
                                return@handle
                            }
                            snackbar.currentSnackbarData?.dismiss()
                            request.lookup(record)
                            saving = true
                            scope.launch(start = CoroutineStart.UNDISPATCHED) {
                                val word = try {
                                    target.resolve(source, action == ExpressionAction.Save) { model.writes.collect(it) }
                                } catch (e: CancellationException) {
                                    throw e
                                } catch (_: Exception) {
                                    saving = false
                                    snackbar.showSnackbar("저장하지 못했어요. 다시 시도해 주세요.")
                                    return@launch
                                }
                                saving = false
                                if (selection !== request) return@launch
                                selection = null
                                when {
                                    action == ExpressionAction.PickFolder -> pickFolder(word)
                                    target.action == CollectionAction.Open -> showWord(word)
                                    else -> snackbar.showSnackbar("단어장에 저장했어요.")
                                }
                            }
                        },
                    )
                }
                SnackbarHost(snackbar, Modifier.align(Alignment.BottomCenter))
            }
        }
    }
}

@Composable
internal fun Reader(
    entry: Entry,
    next: Entry?,
    example: Int?,
    settings: Settings,
    selection: Source?,
    back: () -> Unit,
    open: (String) -> Unit,
    toggle: () -> Unit,
    select: (Source?) -> Unit,
) {
    val lesson = entry.lesson
    val saved = lesson.id in settings.grammarFavorites
    val colors = MaterialTheme.colorScheme
    val lines = lesson.practice.lines
    val start = example?.takeIf { it in lines.indices }?.plus(1) ?: 0
    val state = rememberLazyListState(initialFirstVisibleItemIndex = start)
    Column(Modifier.fillMaxSize()) {
        TopBar("${entry.chapter}   ${entry.label}", back) {
            IconToggleButton(checked = saved, onCheckedChange = { toggle() }) {
                Icon(
                    if (saved) Icons.Filled.Bookmark else Icons.Outlined.BookmarkBorder,
                    if (saved) "즐겨찾기 해제" else "즐겨찾기 추가",
                    tint = if (saved) colors.primary else colors.onSurface,
                )
            }
        }
        LazyColumn(
            state = state, contentPadding = PaddingValues(20.dp),
            verticalArrangement = Arrangement.spacedBy(18.dp),
        ) {
            item {
                Column(verticalArrangement = Arrangement.spacedBy(16.dp)) {
                    Text(lesson.goal, color = colors.primary, fontSize = 14.sp, fontWeight = FontWeight.Bold)
                    Text(lesson.title, style = japaneseStyle(), fontSize = 24.sp, lineHeight = 32.sp)
                    Text(
                        lesson.form, Modifier.fillMaxWidth().background(colors.primaryContainer, RoundedCornerShape(12.dp))
                            .padding(14.dp), textAlign = TextAlign.Center, fontSize = 16.sp, lineHeight = 25.sp,
                        color = colors.onPrimaryContainer,
                    )
                    Text(lesson.description, fontSize = 16.sp, lineHeight = 27.sp)
                    Text("예문", Modifier.padding(top = 8.dp), fontWeight = FontWeight.Bold, fontSize = 17.sp)
                }
            }
            itemsIndexed(lines) { index, line ->
                Column(
                    Modifier.fillMaxWidth().drawBehind {
                        drawRect(
                            if (index == example) colors.primary else colors.outlineVariant,
                            size = Size(3.dp.toPx(), size.height),
                        )
                    }.padding(start = 16.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    OriginalText(
                        lesson.practice, index, selection?.takeIf { it.line == index }?.usage,
                        settings.furigana, lesson.highlight(index), select,
                    )
                    Text(line.translation, color = colors.onSurfaceVariant, fontSize = 14.sp)
                }
            }
            item {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    TextButton(onClick = back) { Text("돌아가기") }
                    Spacer(Modifier.weight(1f))
                    if (next != null) TextButton(onClick = { open(next.lesson.id) }) {
                        Text(next.lesson.title, style = japaneseStyle())
                        Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, "다음 단원")
                    }
                }
            }
        }
    }
}
