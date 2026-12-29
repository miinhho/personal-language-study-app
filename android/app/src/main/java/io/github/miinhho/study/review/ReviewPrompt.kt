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
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.ui.WordExample
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.model.isManual
import io.github.miinhho.study.ui.BaseForm

@Composable
internal fun ReviewPrompt(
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
