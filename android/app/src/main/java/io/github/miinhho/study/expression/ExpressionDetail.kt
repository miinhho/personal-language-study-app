package io.github.miinhho.study.expression

import io.github.miinhho.study.ui.ExpressionHeading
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
import androidx.compose.ui.text.intl.Locale
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.kanji.KanjiRows
import io.github.miinhho.study.audio.rememberPronunciationSpeech
import io.github.miinhho.study.ui.TopBar
import io.github.miinhho.study.ui.WordExample
import io.github.miinhho.study.ui.contextLabel
import io.github.miinhho.study.ui.lemmaRuby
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
    footer: @Composable () -> Unit,
) {
    val first = sources.firstOrNull()
    val ruby = first?.let { examples[it]?.lemmaRuby(it.usage) }.orEmpty()
    val speech = rememberPronunciationSpeech(lang)
    Column(Modifier.fillMaxSize()) {
        TopBar("표현 상세", close)
        LazyColumn(
            Modifier.weight(1f).padding(horizontal = 22.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            contentPadding = PaddingValues(vertical = 12.dp),
        ) {
            item {
                ExpressionHeading(lang, lemma, ruby, true, speech, 1f)
                if (!meaning.isNullOrBlank()) {
                    Text(meaning, fontSize = 20.sp, fontWeight = FontWeight.SemiBold)
                }
                Spacer(Modifier.height(16.dp))
                if (lang == "ja" && first != null) KanjiRows(first)
            }
            itemsIndexed(sources + listOfNotNull(other)) { index, source ->
                if (index == 0 || source == other) {
                    Text(
                        if (source == other) "다른 예문" else "만난 문장",
                        Modifier.fillMaxWidth().padding(vertical = 12.dp),
                        style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold,
                    )
                }
                val use = source.usage
                use.contextLabel(meaning)?.let { label ->
                    Text(
                        label, Modifier.fillMaxWidth().padding(bottom = 8.dp),
                        style = LocalTextStyle.current.copy(localeList = LocaleList(Locale(lang))),
                    )
                }
                examples[source]?.let { line ->
                    WordExample(lang, line, use)
                    if (open != null) {
                        TextButton(onClick = { open(source.practiceId, source.line) }) {
                            Text(if (source == other) "내 대사 보기" else source.openLabel)
                            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, null, Modifier.size(16.dp))
                        }
                    }
                }
            }
        }
        Box(Modifier.fillMaxWidth().padding(horizontal = 22.dp, vertical = 12.dp)) { footer() }
    }
}
