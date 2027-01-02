package io.github.miinhho.study.kanji

import androidx.compose.foundation.layout.*
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.StudyViewModel
import io.github.miinhho.study.model.Source
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.flow.map

private class Environment(
    val model: StudyViewModel,
    val detail: (String) -> Unit,
    val dictionary: KanjiDictionary,
)

private val LocalKanji = staticCompositionLocalOf<Environment?> { null }

@Composable
internal fun KanjiProvider(model: StudyViewModel, detail: (String) -> Unit, content: @Composable () -> Unit) {
    val assets = LocalContext.current.assets
    val dictionary = remember(assets) { KanjiDictionary(assets) }
    val env = remember(model, detail, dictionary) { Environment(model, detail, dictionary) }
    CompositionLocalProvider(LocalKanji provides env, content = content)
}

@Composable
internal fun rememberShelf(model: StudyViewModel) = checkNotNull(LocalKanji.current).dictionary.let {
    remember(it, model) { model.queries.entries(it) }
}

@Composable
internal fun KanjiRows(source: Source) {
    val env = LocalKanji.current ?: return
    val glyphs = remember(source) { source.usage.kanjiGlyphs() }
    if (glyphs.isEmpty()) return
    val rows = remember(env.model, source) {
        env.model.queries.kanji().map { saved ->
            glyphs.map { glyph -> env.dictionary[glyph] to saved.any { it.lemma == glyph } }
        }.flowOn(Dispatchers.IO)
    }
    ScreenState(rows, loading = {}) { items ->
        KanjiChoices(items, env.detail, source = source) { info ->
            val writes = env.model.writes
            writes.submit {
                writes.collectKanji(source, info.glyph, info.meaning.ifBlank {
                    info.shortReading.ifBlank { "훈음 미등록" }
                })
            }
        }
    }
}

@Composable
internal fun KanjiChoices(
    items: List<Pair<CharacterInfo, Boolean>>,
    detail: (String) -> Unit,
    source: Source,
    save: (CharacterInfo) -> Unit,
) {
    Column {
        items.forEach { (info, saved) ->
            HorizontalDivider()
            Row(
                Modifier.fillMaxWidth().padding(vertical = 7.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(info.glyph, Modifier.padding(end = 14.dp), style = japaneseText(), fontSize = 26.sp)
                Column(Modifier.weight(1f)) {
                    val gloss = contextualGloss(info.glyph, source.usage, info.meaning)
                    if (!gloss.isNullOrBlank()) Text(gloss, fontSize = 15.sp)
                    if (info.shortReading.isNotBlank()) {
                        Text(info.shortReading, fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
                if (saved) {
                    FilledTonalButton({ detail(info.glyph) }) {
                        Icon(Icons.Default.Check, null, Modifier.size(16.dp))
                        Text(" 저장됨")
                    }
                } else {
                    TextButton({ save(info) }) {
                        Icon(Icons.Default.Add, null, Modifier.size(16.dp))
                        Text(" 한자 저장")
                    }
                }
            }
        }
    }
}
