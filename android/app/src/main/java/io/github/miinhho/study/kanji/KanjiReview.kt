package io.github.miinhho.study.kanji

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.runtime.key
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.viewmodel.compose.viewModel
import io.github.miinhho.study.analytics.VisitStart
import io.github.miinhho.study.analytics.studyVisit
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.StudyViewModel
import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.review.Grades
import io.github.miinhho.study.review.ReviewButton
import io.github.miinhho.study.review.ReviewExamples
import io.github.miinhho.study.review.ReviewSession
import io.github.miinhho.study.review.ReviewUiState
import io.github.miinhho.study.studyClock
import io.github.miinhho.study.ui.TopBar
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.flowOf

private class KanjiReviewModel(
    data: StudyQueries,
    glyph: String?,
    settings: Flow<Settings>,
    saved: SavedStateHandle,
) : ViewModel() {
    val session = ReviewSession(saved)
    private val schedule = data.kanjiSchedule()
    val state = session.observe(
        summaries = if (glyph == null) schedule else combine(schedule, data.kanji()) { queue, cards ->
            val id = cards.find { it.lemma == glyph }?.id
            queue.filter { it.id == id }
        },
        wordById = { data.wordById("ja", it) },
        practiceById = { null },
        examples = flowOf(ReviewExamples(emptyList(), emptyMap())),
        clock = studyClock,
        settings = settings,
    )
}

@Composable
internal fun KanjiReview(
    model: StudyViewModel,
    active: Boolean,
    glyph: String?,
    back: () -> Unit,
    detail: (String) -> Unit,
    openSource: (Source) -> Unit,
) {
    val vm = viewModel {
        KanjiReviewModel(model.queries, glyph, model.settingsFor("ja"), createSavedStateHandle())
    }
    ScreenState(vm.state) { state ->
        val visit = studyVisit("ja", VisitStart.Review, active && state is ReviewUiState.Card)
        when (state) {
            is ReviewUiState.Complete -> Column(
                Modifier.fillMaxSize().padding(20.dp), horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Box(Modifier.weight(1f), contentAlignment = Alignment.Center) {
                    Text(if (state.completed == 0) "지금 복습할 한자가 없어요" else "한자 ${state.completed}개 복습 완료",
                        fontWeight = FontWeight.Bold, fontSize = 21.sp)
                }
                ReviewButton("마치기", back)
            }
            is ReviewUiState.Card -> {
                val memory = state.word.memory ?: Memory(state.word.id)
                key(memory.wordId, memory.lastReview) {
                    ScreenState(rememberCharacter(state.word.lemma)) { info ->
                        KanjiQuestion(state, info, back, { vm.session.reveal(memory) }, { model.writes.grade(memory, it, visit) }) {
                            ScreenState(rememberShelf(model), loading = {}) { shelf ->
                                val entry = shelf.cards.find { it.word.id == state.word.id }
                                for (example in entry?.previewWords.orEmpty().take(2)) {
                                    Box(Modifier.clickable(enabled = example.line != null) { openSource(example.source) }) {
                                        WordHeading(example, state.word.lemma)
                                    }
                                    HorizontalDivider()
                                }
                            }
                            TextButton({ detail(state.word.lemma) }) {
                                Text("한자 상세")
                                Chevron()
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
internal fun KanjiQuestion(
    card: ReviewUiState.Card,
    info: CharacterInfo,
    back: () -> Unit,
    reveal: () -> Unit,
    grade: (Int) -> Unit,
    examples: @Composable () -> Unit,
) {
    Column(Modifier.fillMaxSize()) {
        TopBar("한자 복습", back) {
            Text("${card.completed + 1} / ${card.total}", Modifier.padding(end = 12.dp), fontSize = 14.sp)
        }
        val answer = card.answer
        Column(Modifier.fillMaxSize().padding(horizontal = 20.dp, vertical = 16.dp)) {
            BoxWithConstraints(Modifier.weight(1f).fillMaxWidth()) {
                val topSpace = if (answer == null) maxHeight * 0.2f else 0.dp
                Column(
                    Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(top = topSpace),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    Text(card.word.lemma, style = japaneseText(), fontSize = 64.sp, lineHeight = 82.sp, fontWeight = FontWeight.Bold)
                    if (answer != null) {
                        CharacterAnswer(info)
                        examples()
                    }
                }
            }
            if (answer == null) ReviewButton("정답 보기", reveal) else Grades(answer.intervals, grade)
        }
    }
}
