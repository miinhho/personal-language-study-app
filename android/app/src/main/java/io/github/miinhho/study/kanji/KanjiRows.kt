package io.github.miinhho.study.kanji

import androidx.compose.foundation.layout.*
import androidx.compose.material.icons.Icons
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.filled.Bookmark
import androidx.compose.material.icons.outlined.BookmarkBorder
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.layout.boundsInWindow
import androidx.compose.ui.layout.onGloballyPositioned
import io.github.miinhho.study.analytics.KanjiAttribution
import io.github.miinhho.study.analytics.KanjiExposure
import io.github.miinhho.study.analytics.KanjiOrigin
import io.github.miinhho.study.analytics.kanjiExposure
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
    val detail: (String, Source?, KanjiAttribution?) -> Unit,
    val dictionary: KanjiDictionary,
)

private val LocalKanji = staticCompositionLocalOf<Environment?> { null }

@Composable
internal fun KanjiProvider(model: StudyViewModel, detail: (String, Source?, KanjiAttribution?) -> Unit, content: @Composable () -> Unit) {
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
internal fun KanjiRows(source: Source) = KanjiRows(listOf(source), kanjiExposure(KanjiOrigin.Kanji, source))

@Composable
internal fun KanjiRows(sources: List<Source>, exposure: KanjiExposure?) {
    val env = LocalKanji.current ?: return
    val origins = remember(sources) {
        buildMap {
            for (source in sources) for (glyph in source.kanjiGlyphs()) putIfAbsent(glyph, source)
        }
    }
    val glyphs = origins.keys
    if (glyphs.isEmpty()) return
    val rows = remember(env.model, origins) {
        env.model.queries.kanji().map { saved ->
            glyphs.map { glyph -> env.dictionary[glyph] to saved.any { it.lemma == glyph } }
                .filter { (info, collected) -> info.hasAnswer || collected }
        }.flowOn(Dispatchers.IO)
    }
    ScreenState(rows, loading = {}) { items ->
        if (items.isEmpty()) return@ScreenState
        KanjiChoices(items, { glyph ->
            val saved = items.any { (info, collected) -> info.glyph == glyph && collected }
            if (!saved) exposure?.visible()
            env.detail(glyph, origins.getValue(glyph).takeUnless { saved }, exposure?.attribution)
        }, { info ->
            exposure?.visible()
            env.model.saveGlyph(origins.getValue(info.glyph), info, exposure, detail = false)
        }, exposure)
    }
}

internal fun StudyViewModel.saveGlyph(source: Source, info: CharacterInfo, exposure: KanjiExposure?, detail: Boolean) {
    writes.submit { writes.collectKanji(source, info.glyph, info.meaning, exposure, detail) }
}

@Composable
internal fun rememberCharacter(glyph: String) = checkNotNull(LocalKanji.current).dictionary.let { dictionary ->
    remember(dictionary, glyph) {
        kotlinx.coroutines.flow.flow { emit(dictionary[glyph]) }.flowOn(Dispatchers.IO)
    }
}

@Composable
internal fun GlyphBookmark(info: CharacterInfo, saved: Boolean, exposure: KanjiExposure? = null, save: () -> Unit) {
    if (saved) {
        Box(Modifier.size(48.dp), contentAlignment = Alignment.Center) {
            Icon(Icons.Filled.Bookmark, "${info.glyph} 저장됨", tint = MaterialTheme.colorScheme.primary)
        }
    } else if (info.hasAnswer) {
        val visible = if (exposure == null) Modifier else Modifier.onGloballyPositioned {
            if (!it.boundsInWindow().isEmpty) exposure.visible()
        }
        IconButton(save, visible) { Icon(Icons.Outlined.BookmarkBorder, "${info.glyph} 한자 저장") }
    }
}

@Composable
internal fun KanjiChoices(
    items: List<Pair<CharacterInfo, Boolean>>,
    detail: (String) -> Unit,
    save: (CharacterInfo) -> Unit,
    exposure: KanjiExposure? = null,
) {
    if (items.isEmpty()) return
    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Text("한자", fontSize = 16.sp, fontWeight = FontWeight.Bold)
        for (pair in items.chunked(2)) {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                for ((info, saved) in pair) {
                    Row(
                        Modifier.weight(1f).border(1.dp, MaterialTheme.colorScheme.outlineVariant, RoundedCornerShape(14.dp)),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Row(
                            Modifier.weight(1f).heightIn(min = 58.dp)
                                .clickable(onClickLabel = "한자 상세") { detail(info.glyph) }.padding(start = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(info.glyph, style = japaneseText(), fontSize = 26.sp, fontWeight = FontWeight.Bold)
                            Chevron()
                        }
                        GlyphBookmark(info, saved, exposure) { save(info) }
                    }
                }
                if (pair.size == 1) Spacer(Modifier.weight(1f))
            }
        }
    }
}
