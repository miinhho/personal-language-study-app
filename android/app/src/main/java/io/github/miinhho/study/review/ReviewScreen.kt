package io.github.miinhho.study.review

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.books.WordExample
import io.github.miinhho.study.model.Fsrs
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.StudyState
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.model.dueWords
import io.github.miinhho.study.model.inFolder
import io.github.miinhho.study.model.isManual
import io.github.miinhho.study.model.learnerExample
import io.github.miinhho.study.model.reviewAt
import io.github.miinhho.study.ui.BaseForm
import io.github.miinhho.study.ui.TopBar

@Composable
fun ReviewScreen(
    state: StudyState,
    folderId: String?,
    back: () -> Unit,
    books: () -> Unit,
    open: (String, Int) -> Unit,
    grade: (String, Int) -> Unit,
) {
    val cutoff = rememberSaveable(state.lang, folderId) { state.now }
    // Opening the original conversation can change folder membership. Count
    // cards leaving the due set, never cards merely removed from a folder.
    val due = remember(state.words, state.lang, cutoff) { state.dueWords(cutoff = cutoff) }
    val initiallyDue = rememberSaveable(state.lang, folderId) { due.size }
    val completed = (initiallyDue - due.size).coerceAtLeast(0)
    val queue = remember(due, folderId, state.folders) { state.inFolder(due, folderId) }
    val word = remember(queue) { queue.minByOrNull { it.reviewAt } }
    var revealedId by rememberSaveable(state.lang, folderId) { mutableStateOf<String?>(null) }
    if (word == null) {
        ReviewComplete(completed, state.settings.reduceMotion, books)
    } else {
        key(word.id) {
            ReviewCard(
                state, word, completed, completed + queue.size, revealedId == word.id,
                back, { revealedId = word.id }, open, { grade(word.id, it) },
            )
        }
    }
}

@Composable
internal fun ReviewCard(
    state: StudyState,
    word: Word,
    completed: Int,
    total: Int,
    revealed: Boolean,
    back: () -> Unit,
    reveal: () -> Unit,
    open: (String, Int) -> Unit,
    grade: (Int) -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    Column(Modifier.fillMaxSize().background(colors.background)) {
        TopBar("복습", back) {
            Text(
                "${completed + 1} / $total", Modifier.padding(end = 12.dp),
                fontSize = 14.sp, fontWeight = FontWeight.Medium, color = colors.primary,
            )
        }
        Column(
            Modifier.fillMaxSize().padding(horizontal = 22.dp).padding(top = 12.dp, bottom = 16.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Box(Modifier.fillMaxWidth().height(4.dp).clip(RoundedCornerShape(4.dp)).background(colors.outlineVariant)) {
                Box(Modifier.fillMaxWidth(completed.toFloat() / total).height(4.dp).background(colors.primary))
            }
            val source = word.original
            val line = if (revealed && source != null) remember(state.practices, source.practiceId, source.line) {
                state.practices.find { it.id == source.practiceId }?.lines?.getOrNull(source.line)
            } else null
            val learnerExample = if (revealed) remember(state.lang, state.practices, state.progress, word) {
                state.learnerExample(word, listOfNotNull(source))
            } else null
            ReviewPrompt(word, revealed, line, learnerExample, reveal, open, Modifier.weight(1f))
            if (revealed) {
                BoxWithConstraints(Modifier.fillMaxWidth()) {
                    val narrow = maxWidth < 248.dp * LocalDensity.current.fontScale
                    Grades(word.memory ?: Memory(word.id), state.now, if (narrow) 2 else 4, grade)
                }
            } else {
                ReviewButton("정답 보기", reveal)
            }
        }
    }
}

@Composable
private fun ReviewPrompt(
    word: Word,
    revealed: Boolean,
    line: Line?,
    learnerExample: Source?,
    reveal: () -> Unit,
    open: (String, Int) -> Unit,
    modifier: Modifier,
) {
    val colors = MaterialTheme.colorScheme
    val flip = if (revealed) Modifier else Modifier.clickable(
        role = Role.Button, onClickLabel = "정답 보기", onClick = reveal,
    )
    Column(
        modifier.fillMaxWidth().then(flip).verticalScroll(rememberScrollState())
            .padding(vertical = 20.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        val source = word.original
        Text(
            source?.usage?.surface ?: word.lemma,
            style = TextStyle(
                localeList = LocaleList(word.lang),
                fontSize = 34.sp,
                lineHeight = 51.sp,
                fontWeight = FontWeight.Bold,
                textAlign = TextAlign.Center,
            ),
        )
        if (revealed) {
            if (!word.isManual) {
                val showBase = source != null && source.usage.surface != word.lemma
                Text(
                    source?.usage?.meaning ?: word.meaning, Modifier.padding(top = if (showBase) 8.dp else 16.dp),
                    color = colors.primary, fontSize = 20.sp, lineHeight = 30.sp,
                    textAlign = TextAlign.Center, fontWeight = FontWeight.SemiBold,
                )
                BaseForm(word.lang, source?.usage)
                Spacer(Modifier.height(20.dp))
            }
            if (source != null && line != null) {
                WordExample(word.lang, line, source.usage)
            }
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally)) {
                if (source != null && line != null) {
                    TextButton(onClick = { open(source.practiceId, source.line) }) {
                        Text("원문 보기", fontSize = 13.sp)
                        Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, null, Modifier.size(18.dp))
                    }
                }
                if (learnerExample != null) {
                    TextButton(onClick = { open(learnerExample.practiceId, learnerExample.line) }) {
                        Text("내 대사 보기", fontSize = 13.sp)
                        Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, null, Modifier.size(18.dp))
                    }
                }
            }
        }
    }
}

private val ratings = listOf("다시", "어려움", "좋음", "쉬움")

@Composable
private fun Grades(memory: Memory, now: Long, columns: Int, grade: (Int) -> Unit) {
    val colors = MaterialTheme.colorScheme
    FlowRow(
        Modifier.fillMaxWidth().padding(bottom = 5.dp),
        maxItemsInEachRow = columns,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        ratings.forEachIndexed { index, label ->
            val rating = index + 1
            val duration = remember(memory, rating, now) {
                val interval = Fsrs.grade(memory, rating, now).due - now
                if (interval < 86_400_000L) "${interval / 60_000}분" else "${interval / 86_400_000}일"
            }
            val good = rating == 3
            Surface(
                onClick = { grade(rating) },
                modifier = Modifier.weight(1f).semantics { role = Role.Button },
                shape = RoundedCornerShape(14.dp),
                color = if (good) colors.primaryContainer else colors.background,
                contentColor = if (good) colors.primary else colors.onBackground,
                border = if (good) null else BorderStroke(1.dp, colors.outlineVariant),
            ) {
                Column(
                    Modifier.padding(vertical = if (columns == 2) 8.dp else 14.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Text(
                        label, fontSize = 14.sp, lineHeight = 20.sp, textAlign = TextAlign.Center,
                        fontWeight = FontWeight.Bold,
                    )
                    Text(
                        duration, color = if (good) colors.primary else colors.onSurfaceVariant,
                        fontSize = 12.sp, lineHeight = 16.sp, textAlign = TextAlign.Center,
                    )
                }
            }
        }
    }
}

@Composable
internal fun ReviewButton(label: String, action: () -> Unit) {
    Button(
        onClick = action,
        modifier = Modifier.fillMaxWidth().heightIn(min = 49.dp),
        shape = RoundedCornerShape(16.dp),
    ) {
        Text(label, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
    }
}
