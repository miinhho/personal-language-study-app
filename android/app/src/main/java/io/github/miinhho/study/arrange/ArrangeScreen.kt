package io.github.miinhho.study.arrange

import io.github.miinhho.study.ui.forLanguage
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.viewmodel.compose.viewModel
import io.github.miinhho.study.analytics.SentenceChecked
import io.github.miinhho.study.analytics.UxContext
import io.github.miinhho.study.analytics.VisitStart
import io.github.miinhho.study.review.reviewVisit
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.StudyViewModel
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.review.Grades
import io.github.miinhho.study.review.ReviewComplete
import io.github.miinhho.study.review.ReviewUiState
import io.github.miinhho.study.studyClock
import io.github.miinhho.study.ui.TopBar

@Composable
internal fun SentenceReview(
    lang: String,
    model: StudyViewModel,
    active: Boolean,
    back: () -> Unit,
    openSource: (String, Int) -> Unit,
    showWord: (String) -> Unit,
) {
    val vm = viewModel {
        SentenceReviewModel(lang, model.queries, studyClock, model.settingsFor(lang), createSavedStateHandle())
    }
    ScreenState(vm.state) { (review, sentence) ->
        val visit = reviewVisit(lang, VisitStart.Sentence, active, review)
        when (review) {
            is ReviewUiState.Complete -> ReviewComplete(review.completed, review.reduceMotion, back)
            is ReviewUiState.Card -> {
                val memory = review.word.memory ?: Memory(review.word.id)
                val question = requireNotNull(sentence)
                key(memory.wordId, memory.lastReview, question.source) {
                    SentenceQuestion(
                        lang, question, review.completed + 1, review.total, review.answer?.intervals,
                        back, { vm.session.reveal(memory) }, { model.writes.grade(memory, it, visit) },
                        { openSource(question.source.practiceId, question.source.line) }, { showWord(memory.wordId) }, visit,
                    )
                }
            }
        }
    }
}

@Composable
internal fun SentenceQuestion(
    lang: String,
    sentence: Sentence,
    position: Int,
    total: Int,
    intervals: List<String>?,
    back: () -> Unit,
    reveal: () -> Unit,
    grade: (Int) -> Unit,
    original: () -> Unit,
    detail: () -> Unit,
    visit: UxContext? = null,
) {
    val colors = MaterialTheme.colorScheme
    val script = MaterialTheme.typography.bodyLarge.forLanguage(lang)
    val pieces = sentence.pieces
    val order = rememberSaveable { sentence.shuffle() }
    var reset by rememberSaveable { mutableStateOf(false) }
    var checked by rememberSaveable { mutableStateOf(false) }
    var picks by rememberSaveable { mutableStateOf(emptyList<Int>()) }
    val scroll = rememberScrollState()
    LaunchedEffect(intervals != null) { scroll.scrollTo(0) }
    val use = sentence.source.usage
    Column(Modifier.fillMaxSize()) {
        TopBar("문장 복습", back) {
            Text("$position / $total", Modifier.padding(end = 16.dp), style = MaterialTheme.typography.labelLarge)
        }
        Column(
            Modifier.weight(1f).verticalScroll(scroll).padding(18.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Text(sentence.title, style = MaterialTheme.typography.bodySmall, color = colors.onSurfaceVariant)
            sentence.previous?.let { prior ->
                ContextBubble(prior.mine) {
                    Text(prior.text, style = script, fontWeight = FontWeight.Medium)
                    Text(prior.translation, Modifier.padding(top = 4.dp), style = MaterialTheme.typography.bodySmall)
                }
            }
            ContextBubble(sentence.line.mine) {
                Text(sentence.line.translation, fontSize = 17.sp, fontWeight = FontWeight.Bold)
            }
            Spacer(Modifier.height(1.dp))
            if (intervals == null) {
                Tiles(lang, pieces, order, picks, reset = {
                    reset = true
                    picks = emptyList()
                }) { picks = it }
            } else {
                Surface(onClick = original, color = colors.surfaceContainer, shape = RoundedCornerShape(16.dp)) {
                    Column(Modifier.fillMaxWidth().padding(16.dp)) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text("원문", Modifier.weight(1f), style = MaterialTheme.typography.labelMedium)
                            Arrow()
                        }
                        Text(
                            buildAnnotatedString {
                                append(sentence.line.text)
                                addStyle(SpanStyle(colors.primary, fontWeight = FontWeight.Bold), use.start, use.end)
                            },
                            Modifier.padding(vertical = 12.dp), style = script, fontSize = 18.sp,
                        )
                    }
                }
                if (picks.size == pieces.size && !sentence.matchesOriginal(picks)) {
                    Text("내가 놓은 순서", style = MaterialTheme.typography.labelMedium, color = colors.onSurfaceVariant)
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        for (id in picks) Text(pieces[id], style = script)
                    }
                }
            }
        }
        Column(Modifier.padding(horizontal = 18.dp).padding(bottom = 14.dp)) {
            if (intervals == null) {
                Button(
                    onClick = {
                        if (!checked) {
                            checked = true
                            visit?.emit(SentenceChecked(sentence.matchesOriginal(picks), reset))
                        }
                        reveal()
                    },
                    enabled = picks.size == pieces.size,
                    modifier = Modifier.fillMaxWidth().heightIn(min = 50.dp), shape = RoundedCornerShape(14.dp),
                ) { Text("정답 확인", fontWeight = FontWeight.Bold) }
            } else {
                Row(
                    Modifier.fillMaxWidth().clickable(role = Role.Button, onClick = detail).heightIn(min = 58.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        buildAnnotatedString {
                            append(use.surface)
                            addStyle(SpanStyle(fontWeight = FontWeight.Bold), 0, length)
                            if (!use.sense.startsWith("manual:")) append("　" + use.meaning)
                        },
                        Modifier.weight(1f), style = script, maxLines = 2, overflow = TextOverflow.Ellipsis,
                    )
                    Arrow()
                }
                Grades(intervals, grade)
            }
        }
    }
}

@Composable
private fun ColumnScope.ContextBubble(mine: Boolean, content: @Composable ColumnScope.() -> Unit) {
    val colors = MaterialTheme.colorScheme
    Surface(
        modifier = Modifier.align(if (mine) Alignment.End else Alignment.Start),
        color = if (mine) colors.primaryContainer else colors.surfaceContainer,
        shape = RoundedCornerShape(if (mine) 16.dp else 4.dp, if (mine) 4.dp else 16.dp, 16.dp, 16.dp),
    ) {
        Column(Modifier.padding(14.dp), content = content)
    }
}

@Composable
private fun Arrow() {
    Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, null, Modifier.size(18.dp),
        tint = MaterialTheme.colorScheme.onSurfaceVariant)
}

@Composable
private fun Tiles(
    lang: String,
    pieces: List<String>,
    order: List<Int>,
    picks: List<Int>,
    reset: () -> Unit,
    change: (List<Int>) -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    val spacing = Arrangement.spacedBy(8.dp)
    val scroll = rememberScrollState()
    var previousCount by remember { mutableIntStateOf(picks.size) }
    LaunchedEffect(picks.size) {
        if (picks.size > previousCount) scroll.scrollTo(Int.MAX_VALUE)
        previousCount = picks.size
    }
    FlowRow(
        Modifier.fillMaxWidth().height(124.dp).clip(RoundedCornerShape(16.dp))
            .background(colors.surfaceContainerLow).border(1.dp, colors.outlineVariant, RoundedCornerShape(16.dp))
            .verticalScroll(scroll).padding(10.dp),
        horizontalArrangement = spacing, verticalArrangement = spacing,
    ) {
        for (id in picks) Piece(lang, pieces[id], selected = true) { change(picks - id) }
    }
    FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = spacing, verticalArrangement = spacing) {
        for (id in order) Piece(lang, pieces[id], hidden = id in picks) {
            if (id !in picks) change(picks + id)
        }
    }
    if (picks.isNotEmpty()) TextButton(onClick = reset) { Text("다시 놓기") }
}

@Composable
private fun Piece(
    lang: String,
    label: String,
    selected: Boolean = false,
    hidden: Boolean = false,
    action: () -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    val shape = RoundedCornerShape(12.dp)
    val tile = when {
        hidden -> Modifier.background(colors.surfaceContainer).clearAndSetSemantics {}
        selected -> Modifier.background(colors.primaryContainer)
        else -> Modifier.border(1.dp, colors.outlineVariant, shape)
    }
    Box(
        Modifier.clip(shape).then(tile)
            .then(if (hidden) Modifier else Modifier.clickable(role = Role.Button, onClick = action))
            .heightIn(min = 48.dp).padding(horizontal = 12.dp, vertical = 8.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            label, if (hidden) Modifier.alpha(0f) else Modifier,
            color = if (selected) colors.onPrimaryContainer else colors.onSurface,
            style = MaterialTheme.typography.bodyLarge.forLanguage(lang),
        )
    }
}
