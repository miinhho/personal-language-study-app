package io.github.miinhho.study.arrange

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.ui.TopBar
import io.github.miinhho.study.ui.WordExample
import kotlinx.coroutines.flow.combine

@Composable
internal fun ArrangeRoute(
    lang: String,
    id: String,
    data: StudyQueries,
    back: () -> Unit,
    original: (Int) -> Unit,
) {
    val source = remember(data, lang, id) {
        combine(data.practice(lang, id), data.progressForPractice(lang, id)) { practice, progress ->
            practice?.title.orEmpty() to practice?.arrangements(progress)?.toList().orEmpty()
        }
    }
    ScreenState(source) { (title, sentences) ->
        ArrangeScreen(lang, title, sentences, back, original)
    }
}

@Composable
internal fun ArrangeScreen(
    lang: String,
    title: String,
    sentences: List<Sentence>,
    back: () -> Unit,
    original: (Int) -> Unit,
) {
    var position by rememberSaveable { mutableIntStateOf(0) }
    val current = position.coerceAtMost(sentences.lastIndex)
    Column(Modifier.fillMaxSize()) {
        TopBar("문장 배열", back) {
            if (sentences.isNotEmpty()) {
                Text("${current + 1} / ${sentences.size}", Modifier.padding(end = 12.dp), style = MaterialTheme.typography.labelLarge)
            }
        }
        if (sentences.isEmpty()) {
            Text("배열할 문장이 없어요.", Modifier.padding(21.dp))
            return@Column
        }
        val sentence = sentences[current]
        key(sentence.index, sentence.pieces) {
            Exercise(
                lang, title, sentence, current == sentences.lastIndex,
                original = { original(sentence.index) },
                advance = { if (current == sentences.lastIndex) back() else position = current + 1 },
            )
        }
    }
}

@Composable
private fun ColumnScope.Exercise(
    lang: String,
    title: String,
    sentence: Sentence,
    last: Boolean,
    original: () -> Unit,
    advance: () -> Unit,
) {
    val pieces = sentence.pieces
    val order = rememberSaveable { sentence.shuffle() }
    var picks by rememberSaveable { mutableStateOf(emptyList<Int>()) }
    var comparing by rememberSaveable { mutableStateOf(false) }
    val spacing = Arrangement.spacedBy(8.dp)
    val scroll = rememberScrollState()
    LaunchedEffect(comparing) { scroll.scrollTo(0) }
    val answerScroll = rememberScrollState()
    var previousCount by remember { mutableIntStateOf(picks.size) }
    LaunchedEffect(picks.size) {
        if (picks.size > previousCount) answerScroll.scrollTo(Int.MAX_VALUE)
        previousCount = picks.size
    }
    Column(Modifier.weight(1f).verticalScroll(scroll).padding(21.dp)) {
        Text(title, style = MaterialTheme.typography.titleSmall)
        Text(
            sentence.line.translation, Modifier.padding(top = 12.dp, bottom = 22.dp),
            fontWeight = FontWeight.Bold, fontSize = 21.sp, lineHeight = 30.sp,
        )
        val sameOrder = comparing && sentence.matchesOriginal(picks)
        if (!sameOrder) {
            // Reserve a stable answer area so the next tile never moves under a finger.
            val answerArea = if (comparing) Modifier else {
                Modifier.height(if (pieces.size > 6) 160.dp else 104.dp).verticalScroll(answerScroll)
            }
            FlowRow(
                Modifier.fillMaxWidth().then(answerArea),
                horizontalArrangement = spacing, verticalArrangement = spacing,
            ) {
                for (id in picks) {
                    Piece(lang, pieces[id], selected = true, action = if (comparing) null else {
                        { picks = picks - id }
                    })
                }
            }
            HorizontalDivider(Modifier.padding(top = 6.dp, bottom = 22.dp))
        }
        if (comparing) {
            // Different word orders may be valid. Keep the learner's sequence visible alongside the source.
            Text(
                if (sameOrder) "원문과 같은 순서" else "대화 속 원문",
                Modifier.padding(bottom = 10.dp), style = MaterialTheme.typography.titleSmall,
            )
            WordExample(lang, sentence.line)
            TextButton(onClick = original) { Text("대화에서 보기") }
        } else {
            FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = spacing, verticalArrangement = spacing) {
                for (id in order) {
                    Piece(lang, pieces[id], hidden = id in picks) {
                        if (id !in picks) picks = picks + id
                    }
                }
            }
            if (picks.isNotEmpty()) {
                TextButton(onClick = { picks = emptyList() }, modifier = Modifier.padding(top = 12.dp)) {
                    Text("다시 놓기")
                }
            }
        }
    }
    if (picks.size == pieces.size) {
        Row(Modifier.fillMaxWidth().padding(horizontal = 21.dp, vertical = 12.dp), horizontalArrangement = spacing) {
            if (comparing) {
                OutlinedButton(onClick = { picks = emptyList(); comparing = false }, modifier = Modifier.weight(1f)) {
                    Text("다시 연습")
                }
                Button(onClick = advance, modifier = Modifier.weight(1f)) { Text(if (last) "마치기" else "다음 문장") }
            } else {
                Button(onClick = { comparing = true }, modifier = Modifier.weight(1f)) { Text("원문과 비교") }
            }
        }
    }
}

@Composable
private fun Piece(
    lang: String,
    label: String,
    selected: Boolean = false,
    hidden: Boolean = false,
    action: (() -> Unit)?,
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
            .then(if (hidden || action == null) Modifier else Modifier.clickable(role = Role.Button, onClick = action))
            .heightIn(min = 48.dp).padding(horizontal = 12.dp, vertical = 8.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            label, if (hidden) Modifier.alpha(0f) else Modifier,
            color = if (selected) colors.onPrimaryContainer else colors.onSurface,
            style = MaterialTheme.typography.bodyLarge.copy(localeList = LocaleList(lang)),
        )
    }
}
