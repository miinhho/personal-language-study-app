package io.github.miinhho.study.review

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.key
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.chat.Speech
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.ReviewPhase
import io.github.miinhho.study.model.currentPhase
import io.github.miinhho.study.ui.TopBar

@Composable
internal fun ReviewScreen(
    state: ReviewUiState,
    reveal: (Memory) -> Unit,
    back: () -> Unit,
    books: () -> Unit,
    open: (String, Int) -> Unit,
    grade: (Memory, Int) -> Unit,
) {
    when (state) {
        is ReviewUiState.Complete -> ReviewComplete(state.completed, state.reduceMotion, books)
        is ReviewUiState.Card -> {
            val speech = rememberReviewSpeech(state.word.lang)
            val memory = state.word.memory ?: Memory(state.word.id)
            key(memory.wordId, memory.lastReview) {
                ReviewCard(state, back, { reveal(memory) }, open, { grade(memory, it) }, speech)
            }
        }
    }
}

@Composable
internal fun ReviewCard(
    card: ReviewUiState.Card,
    back: () -> Unit,
    reveal: () -> Unit,
    open: (String, Int) -> Unit,
    grade: (Int) -> Unit,
    speech: Speech = rememberReviewSpeech(card.word.lang),
) {
    val completed = card.completed
    val total = card.total
    val colors = MaterialTheme.colorScheme
    Column(Modifier.fillMaxSize().background(colors.background)) {
        val title = when (card.word.memory?.currentPhase) {
            ReviewPhase.LEARNING_1 -> "학습 1단계"
            ReviewPhase.LEARNING_2 -> "학습 2단계"
            ReviewPhase.RELEARNING -> "재학습"
            else -> "복습"
        }
        TopBar(title, back) {
            Text(
                "남은 ${total - completed}개", Modifier.padding(end = 12.dp),
                fontSize = 14.sp, fontWeight = FontWeight.Medium, color = colors.primary,
            )
        }
        Column(
            Modifier.fillMaxSize().padding(horizontal = 22.dp).padding(top = 12.dp, bottom = 16.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            LinearProgressIndicator(
                progress = { completed.toFloat() / total },
                modifier = Modifier.fillMaxWidth().height(4.dp).clip(RoundedCornerShape(4.dp)),
                trackColor = colors.outlineVariant,
                strokeCap = StrokeCap.Butt,
                gapSize = 0.dp,
                drawStopIndicator = {},
            )
            val answer = card.answer
            ReviewPrompt(card, reveal, open, speech, Modifier.weight(1f))
            if (answer == null) {
                if (card.ahead) {
                    Text(
                        "예정 시각보다 조금 일찍 복습해요.",
                        Modifier.padding(bottom = 12.dp),
                        style = MaterialTheme.typography.bodySmall,
                        color = colors.onSurfaceVariant,
                    )
                }
                ReviewButton("정답 보기", reveal)
            } else {
                Grades(answer.intervals, grade)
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
