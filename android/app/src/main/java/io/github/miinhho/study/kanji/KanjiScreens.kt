package io.github.miinhho.study.kanji

import io.github.miinhho.study.analytics.SearchScope
import io.github.miinhho.study.search.filterExposure
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.text.SpanStyle
import io.github.miinhho.study.ui.studyFont
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.R
import io.github.miinhho.study.StudyViewModel
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.analytics.KanjiAttribution
import io.github.miinhho.study.analytics.kanjiDetailExposure
import io.github.miinhho.study.ui.WordRow
import io.github.miinhho.study.ui.forLanguage
import androidx.compose.ui.text.style.TextAlign
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.review.ReviewButton
import io.github.miinhho.study.studyClock
import io.github.miinhho.study.ui.TopBar
import io.github.miinhho.study.ui.ReviewBanner
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.flow.distinctUntilChanged

@Composable
internal fun rememberScheduled(model: StudyViewModel) = rememberShelf(model).let { shelf ->
    remember(shelf) {
        val due = combine(model.queries.kanjiSchedule(), studyClock) { words, now ->
            words.filter { it.canStudy(now) }.map { it.id }.toSet()
        }.distinctUntilChanged()
        combine(shelf, due) { library, ids -> library to ids }
    }
}

@Composable
internal fun KanjiHome(shelf: Shelf, due: Set<String>, detail: (String) -> Unit, review: (String?) -> Unit) {
    KanjiList(shelf, due, detail, review) { KanjiRows(it) }
}

@Composable
internal fun KanjiList(
    shelf: Shelf,
    due: Set<String>,
    detail: (String) -> Unit,
    review: (String?) -> Unit,
    rows: @Composable (Source) -> Unit,
) {
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(start = 21.dp, end = 21.dp, bottom = 8.dp)) {
        item {
            if (shelf.cards.isEmpty()) {
                Box(Modifier.fillMaxWidth().padding(vertical = 48.dp), contentAlignment = Alignment.Center) {
                    Text("아직 저장한 한자가 없어요.", color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                shelf.starter?.let { starter ->
                    Text("첫 한자 고르기", Modifier.padding(top = 24.dp, bottom = 12.dp), fontWeight = FontWeight.Bold)
                    Column(Modifier.background(MaterialTheme.colorScheme.surfaceVariant, RoundedCornerShape(16.dp))
                        .padding(horizontal = 16.dp, vertical = 6.dp)) {
                        WordHeading(starter)
                        rows(starter.source)
                    }
                }
            } else {
                ReviewBanner("한자 복습", due.size, { review(null) }) {
                    Icon(painterResource(R.drawable.ic_kanji), null)
                }
                Row(Modifier.padding(top = 24.dp, bottom = 10.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text("저장한 한자", fontSize = 17.sp, fontWeight = FontWeight.Bold)
                    Text(shelf.cards.size.toString(), Modifier.padding(start = 8.dp),
                        color = MaterialTheme.colorScheme.onSurfaceVariant, fontSize = 14.sp)
                }
            }
        }
        characters(shelf.cards, detail)
    }
}

@Composable
internal fun KanjiSearch(model: StudyViewModel, back: () -> Unit, detail: (String) -> Unit) {
    var query by rememberSaveable { mutableStateOf("") }
    val focus = remember { FocusRequester() }
    Column {
        TopBar("한자 검색", back)
        OutlinedTextField(
            query, { query = it }, Modifier.fillMaxWidth().padding(horizontal = 20.dp).focusRequester(focus),
            placeholder = { Text("한자, 훈음, 읽기, 단어") }, singleLine = true,
            trailingIcon = {
                if (query.isNotEmpty()) IconButton({ query = "" }) { Icon(Icons.Default.Close, "지우기") }
            },
            shape = RoundedCornerShape(14.dp),
        )
        LaunchedEffect(Unit) { focus.requestFocus() }
        ScreenState(rememberShelf(model)) { shelf ->
            val found = remember(query, shelf) { shelf.cards.filter { it.matches(query.trim()) } }
            val opened = filterExposure(SearchScope.Kanji, query, found.size, shelf.cards.isEmpty())
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(20.dp)) {
                if (found.isEmpty()) item {
                    Text(if (shelf.cards.isEmpty()) "저장한 한자가 없어요" else "검색 결과가 없어요")
                }
                characters(found) {
                    opened()
                    detail(it)
                }
            }
        }
    }
}

private fun LazyListScope.characters(cards: List<KanjiEntry>, detail: (String) -> Unit) {
    items(cards, key = { it.word.id }) { entry ->
        val colors = MaterialTheme.colorScheme
        Row(Modifier.fillMaxWidth().clickable { detail(entry.word.lemma) }.padding(vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(14.dp)) {
            Box(Modifier.size(52.dp).background(colors.surfaceVariant, RoundedCornerShape(14.dp)),
                contentAlignment = Alignment.Center) {
                Text(entry.word.lemma, style = japaneseText(), fontSize = 29.sp, color = colors.onSurface)
            }
            Column(Modifier.weight(1f)) {
                if (entry.info.meaning.isNotBlank()) {
                    Text(entry.info.meaning, fontSize = 16.sp, fontWeight = FontWeight.Bold)
                }
                val readings = (entry.info.kun + entry.info.on + entry.info.other).joinToString("、")
                if (readings.isNotEmpty()) {
                    Text(readings, style = japaneseText(), fontSize = 14.sp, color = colors.onSurfaceVariant)
                }
            }
            Chevron()
        }
        HorizontalDivider()
    }
}

@Composable
internal fun KanjiDetail(
    model: StudyViewModel,
    glyph: String,
    back: () -> Unit,
    review: (String?) -> Unit,
    openSource: (Source) -> Unit,
    showWord: (String) -> Unit,
    source: Source?,
    attribution: KanjiAttribution?,
    reviewing: Boolean,
    active: Boolean,
) {
    ScreenState(rememberCharacter(glyph)) { info ->
        ScreenState(rememberScheduled(model)) { (shelf, due) ->
            val entry = shelf.cards.find { it.word.lemma == glyph }
            val exposure = kanjiDetailExposure(
                attribution, reviewing, source != null && entry == null && info.hasAnswer, active,
            )
            Column(Modifier.fillMaxSize()) {
                TopBar("", back) {
                    if (entry != null || source != null) {
                        GlyphBookmark(info, entry != null) {
                            source?.let { model.saveGlyph(it, info, exposure, detail = true) }
                        }
                    }
                }
                val words = remember(model, glyph, entry) {
                    model.queries.words("ja").map { characterWords(glyph, entry, it) }.flowOn(Dispatchers.Default)
                }
                ScreenState(words) { (related, others) ->
                    LazyColumn(
                        Modifier.weight(1f).padding(horizontal = 21.dp),
                        contentPadding = PaddingValues(vertical = 16.dp),
                    ) {
                        item {
                            Text(glyph, Modifier.fillMaxWidth(), style = japaneseText(), textAlign = TextAlign.Center,
                                fontWeight = FontWeight.Bold, fontSize = 64.sp, lineHeight = 82.sp)
                            CharacterAnswer(info)
                        }
                        if (related.isNotEmpty()) {
                            item { SectionTitle("저장한 단어") }
                            items(related, key = { it.id }) { word ->
                                WordRow(word) { showWord(word.id) }
                                HorizontalDivider()
                            }
                        }
                        if (others.isNotEmpty()) {
                            item { SectionTitle("관련 표현") }
                            items(others) { example ->
                                Box(Modifier.clickable(enabled = example.line != null) { openSource(example.source) }) {
                                    WordHeading(example, glyph)
                                }
                                HorizontalDivider()
                            }
                        }
                    }
                }
                if (entry != null && entry.word.id in due) Box(Modifier.padding(horizontal = 20.dp, vertical = 12.dp)) {
                    ReviewButton("이 한자 복습") { review(glyph) }
                }
            }
        }
    }
}

@Composable
private fun SectionTitle(title: String) {
    Text(title, Modifier.padding(top = 24.dp, bottom = 8.dp), fontWeight = FontWeight.Bold)
}

@Composable
internal fun CharacterAnswer(info: CharacterInfo) {
    if (info.meaning.isNotBlank()) {
        Text(info.meaning, Modifier.fillMaxWidth().padding(top = 10.dp, bottom = 20.dp),
            textAlign = TextAlign.Center, fontSize = 20.sp, lineHeight = 30.sp, fontWeight = FontWeight.Bold)
    }
    if (info.kun.isEmpty() && info.on.isEmpty() && info.other.isEmpty()) return
    HorizontalDivider()
    Column(Modifier.padding(vertical = 16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        for ((label, values) in listOf("훈독" to info.kun, "음독" to info.on, "기타 읽기" to info.other)) {
            if (values.isNotEmpty()) Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.Top) {
                Text(label, Modifier.padding(end = 24.dp), fontSize = 14.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Text(values.joinToString("、"), style = japaneseText(), fontSize = 16.sp)
            }
        }
    }
    HorizontalDivider()
}

@Composable
private fun Usage.savedWord(glyph: String?, primary: Color = MaterialTheme.colorScheme.primary) = buildAnnotatedString {
    val word = if (glyph != null && glyph !in surface && glyph in lemma) "$surface（$lemma）" else surface
    append(word)
    addStyle(SpanStyle(localeList = LocaleList("ja"), fontFamily = studyFont("ja")), 0, word.length)
    if (glyph != null) {
        val offset = word.indexOf(glyph)
        if (offset >= 0) addStyle(SpanStyle(color = primary), offset, offset + glyph.length)
    }
}

@Composable
internal fun WordHeading(example: Encounter, glyph: String? = null) {
    Row(Modifier.fillMaxWidth().padding(vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            val usage = example.usage
            val label = usage.savedWord(glyph)
            val title = if (usage.sense.startsWith("manual:")) label else label + AnnotatedString("　" + usage.meaning)
            Text(title, fontWeight = FontWeight.SemiBold)
            if (example.reading.isNotEmpty()) Text(example.reading, style = japaneseText(),
                color = MaterialTheme.colorScheme.onSurfaceVariant, fontSize = 14.sp)
        }
        if (glyph != null && example.line != null) Chevron()
    }
}

@Composable
internal fun Chevron() {
    Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, null,
        Modifier.size(18.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
}

@Composable
internal fun japaneseText() = LocalTextStyle.current.forLanguage("ja")
