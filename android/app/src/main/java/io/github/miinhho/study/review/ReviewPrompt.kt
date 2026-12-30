package io.github.miinhho.study.review

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.chat.Speech
import io.github.miinhho.study.model.isManual
import io.github.miinhho.study.ui.BaseForm
import io.github.miinhho.study.ui.WordExample

@Composable
internal fun ReviewPrompt(
    card: ReviewUiState.Card,
    reveal: () -> Unit,
    open: (String, Int) -> Unit,
    speech: Speech,
    modifier: Modifier,
    analytics: ReviewAnalytics? = null,
) {
    val colors = MaterialTheme.colorScheme
    val word = card.word
    val answer = card.answer
    val flip = if (answer != null) Modifier else Modifier.clickable(
        role = Role.Button, onClickLabel = "정답 보기", onClick = reveal,
    )
    Column(
        modifier.fillMaxWidth().then(flip).verticalScroll(rememberScrollState())
            .padding(vertical = 20.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        val source = word.original
        ReviewExpression(word.lang, source?.usage?.surface ?: word.lemma, card.ruby, answer != null, speech, card.speed, analytics)
        if (answer != null) {
            val line = answer.line
            val learnerExample = answer.learnerExample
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
                    TextButton(onClick = { analytics?.help("original"); open(source.practiceId, source.line) }) {
                        Text("원문 보기", fontSize = 13.sp)
                        Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, null, Modifier.size(18.dp))
                    }
                }
                if (learnerExample != null) {
                    TextButton(onClick = { analytics?.help("learner_example"); open(learnerExample.practiceId, learnerExample.line) }) {
                        Text("내 대사 보기", fontSize = 13.sp)
                        Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, null, Modifier.size(18.dp))
                    }
                }
            }
        }
    }
}
