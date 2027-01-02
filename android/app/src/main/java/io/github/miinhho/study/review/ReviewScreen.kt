package io.github.miinhho.study.review

import io.github.miinhho.study.audio.rememberPronunciationSpeech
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
import io.github.miinhho.study.audio.Speech
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.ui.TopBar

@Composable
internal fun ReviewScreen(
    state: ReviewUiState,
    reveal: (Memory) -> Unit,
    back: () -> Unit,
    open: (String, Int) -> Unit,
    grade: (Memory, Int) -> Unit,
    showWord: (String) -> Unit = {},
    folderName: String? = null,
) {
    when (state) {
        is ReviewUiState.Complete -> ReviewComplete(state.completed, state.reduceMotion, back)
        is ReviewUiState.Card -> {
            val speech = rememberPronunciationSpeech(state.word.lang)
            val memory = state.word.memory ?: Memory(state.word.id)
            key(memory.wordId, memory.lastReview) {
                ReviewCard(state, back, { reveal(memory) }, open, { grade(memory, it) }, speech, showWord, folderName)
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
    speech: Speech = rememberPronunciationSpeech(card.word.lang),
    showWord: (String) -> Unit = {},
    folderName: String? = null,
) {
    val completed = card.completed
    val total = card.total
    val colors = MaterialTheme.colorScheme
    Column(Modifier.fillMaxSize().background(colors.background)) {
        TopBar(if (folderName == null) "단어 복습" else "$folderName 복습", back)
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
            ReviewPrompt(card, open, speech, Modifier.weight(1f), showWord)
            if (answer == null) {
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
