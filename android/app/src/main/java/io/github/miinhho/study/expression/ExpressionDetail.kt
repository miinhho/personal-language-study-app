package io.github.miinhho.study.expression

import io.github.miinhho.study.audio.PronunciationButton
import io.github.miinhho.study.ui.forLanguage
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.analytics.KanjiExposure
import io.github.miinhho.study.kanji.KanjiRows
import io.github.miinhho.study.audio.rememberPronunciationSpeech
import io.github.miinhho.study.ui.TopBar
import io.github.miinhho.study.ui.WordExample
import io.github.miinhho.study.ui.contextLabel
import io.github.miinhho.study.ui.lemmaReading
import io.github.miinhho.study.ui.openLabel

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
    choices: KanjiExposure? = null,
    action: @Composable () -> Unit = {},
    footer: (@Composable () -> Unit)? = null,
) {
    val first = sources.firstOrNull()
    val reading = first?.lemmaReading
    val speech = rememberPronunciationSpeech(lang)
    Column(Modifier.fillMaxSize()) {
        TopBar("", close, action)
        LazyColumn(
            Modifier.weight(1f).padding(horizontal = 21.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            contentPadding = PaddingValues(vertical = 16.dp),
        ) {
            item {
                val style = LocalTextStyle.current.forLanguage(lang)
                Text(lemma, style = style, textAlign = TextAlign.Center, fontSize = 40.sp,
                    lineHeight = 54.sp, fontWeight = FontWeight.Bold)
                if (!reading.isNullOrBlank() && reading != lemma) {
                    Text(reading, style = style, color = MaterialTheme.colorScheme.onSurfaceVariant,
                        fontSize = 17.sp, textAlign = TextAlign.Center)
                }
                if (!meaning.isNullOrBlank()) {
                    Text(meaning, Modifier.padding(top = 12.dp), fontSize = 22.sp, lineHeight = 30.sp,
                        fontWeight = FontWeight.Bold, textAlign = TextAlign.Center)
                }
                if (first?.usage?.sense?.startsWith("manual:") != true) {
                    PronunciationButton(speech, reading ?: lemma, 1f)
                }
                Spacer(Modifier.height(20.dp))
            }
            itemsIndexed(sources + listOfNotNull(other)) { _, source ->
                val use = source.usage
                val line = examples[source]
                val title = when {
                    source == other -> "다른 예문"
                    use.sense.startsWith("manual:") -> "선택한 부분"
                    else -> "예문"
                }
                Row(Modifier.fillMaxWidth().heightIn(min = 44.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text(title, Modifier.weight(1f), fontWeight = FontWeight.Bold)
                    if (open != null && line != null) {
                        TextButton(onClick = { open(source.practiceId, source.line) }) {
                            Text(if (source == other) "내 대사 보기" else source.openLabel)
                            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, null, Modifier.size(16.dp))
                        }
                    }
                }
                val context = if (meaning.isNullOrBlank()) use.contextLabel(null) else null
                if (line != null) WordExample(lang, line, use, context)
                else if (context != null) Text(context)
                Spacer(Modifier.height(20.dp))
            }
            if (lang == "ja" && first != null) item { KanjiRows(sources, choices) }
        }
        if (footer != null) Box(Modifier.fillMaxWidth().padding(horizontal = 22.dp, vertical = 12.dp)) { footer() }
    }
}
