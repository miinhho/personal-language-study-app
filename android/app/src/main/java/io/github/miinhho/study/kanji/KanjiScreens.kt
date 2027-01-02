package io.github.miinhho.study.kanji

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.KeyboardArrowUp
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.StudyViewModel
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.review.ReviewButton
import io.github.miinhho.study.studyClock
import io.github.miinhho.study.ui.TopBar
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged

@Composable
private fun rememberScheduled(model: StudyViewModel) = rememberShelf(model).let { shelf ->
    remember(shelf) {
        val due = combine(model.queries.kanjiSchedule(), studyClock) { words, now ->
            words.filter { it.canStudy(now) }.map { it.id }.toSet()
        }.distinctUntilChanged()
        combine(shelf, due) { library, ids -> library to ids }
    }
}

@Composable
internal fun KanjiHome(model: StudyViewModel, detail: (String) -> Unit, review: (String?) -> Unit) {
    ScreenState(rememberScheduled(model)) { (shelf, due) ->
        KanjiList(shelf, due, detail, review) { KanjiRows(it) }
    }
}

@Composable
internal fun KanjiList(
    shelf: Shelf,
    due: Set<String>,
    detail: (String) -> Unit,
    review: (String?) -> Unit,
    rows: @Composable (Source) -> Unit,
) {
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(horizontal = 20.dp, vertical = 8.dp)) {
        item {
            Text("한자장", fontWeight = FontWeight.Bold, fontSize = 27.sp)
            Spacer(Modifier.height(20.dp))
            if (shelf.cards.isEmpty()) {
                Text("저장한 한자가 없어요", color = MaterialTheme.colorScheme.onSurfaceVariant)
                shelf.starter?.let { starter ->
                    Text("첫 한자 고르기", Modifier.padding(top = 24.dp, bottom = 12.dp), fontWeight = FontWeight.Bold)
                    Column(Modifier.background(MaterialTheme.colorScheme.surfaceVariant, RoundedCornerShape(16.dp))
                        .padding(horizontal = 16.dp, vertical = 6.dp)) {
                        WordHeading(starter)
                        rows(starter.source)
                    }
                }
            } else {
                if (due.isNotEmpty()) ReviewButton("한자 복습　${due.size}") { review(null) }
                else Text("오늘의 한자 복습 완료", color = MaterialTheme.colorScheme.onSurfaceVariant)
                Text("내 한자　${shelf.cards.size}", Modifier.padding(top = 24.dp, bottom = 10.dp),
                    fontWeight = FontWeight.Bold)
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
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(20.dp)) {
                if (found.isEmpty()) item {
                    Text(if (shelf.cards.isEmpty()) "저장한 한자가 없어요" else "검색 결과가 없어요")
                }
                characters(found, detail)
            }
        }
    }
}

private fun LazyListScope.characters(cards: List<KanjiEntry>, detail: (String) -> Unit) {
    items(cards, key = { it.word.id }) { entry ->
        val colors = MaterialTheme.colorScheme
        Row(Modifier.fillMaxWidth().clickable { detail(entry.word.lemma) }.padding(vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(14.dp)) {
            Box(Modifier.size(56.dp).background(colors.primaryContainer, RoundedCornerShape(14.dp)),
                contentAlignment = Alignment.Center) {
                Text(entry.word.lemma, style = japaneseText(), fontSize = 29.sp, color = colors.onPrimaryContainer)
            }
            Column(Modifier.weight(1f)) {
                Text(entry.gloss ?: entry.word.original?.usage?.meaning.orEmpty(), fontWeight = FontWeight.Bold,
                    maxLines = 2, overflow = TextOverflow.Ellipsis)
                Text(entry.previewWords.joinToString("　", limit = 4) { it.usage.surface },
                    style = japaneseText(), fontSize = 14.sp, color = colors.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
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
) {
    Column(Modifier.fillMaxSize()) {
        TopBar("한자", back) {
            Icon(Icons.Default.Check, null, Modifier.size(16.dp), tint = MaterialTheme.colorScheme.primary)
            Text(" 저장됨", Modifier.padding(end = 14.dp), color = MaterialTheme.colorScheme.primary, fontSize = 14.sp)
        }
        ScreenState(rememberScheduled(model)) { (shelf, due) ->
            val entry = shelf.cards.find { it.word.lemma == glyph } ?: return@ScreenState
            LazyColumn(Modifier.weight(1f).padding(horizontal = 20.dp),
                contentPadding = PaddingValues(bottom = 16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                item {
                    Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                        Text(glyph, style = japaneseText(), fontSize = 56.sp)
                        entry.gloss?.let { Text(it, fontWeight = FontWeight.Bold, fontSize = 21.sp) }
                        val readings = listOf("훈독" to entry.info.kun, "음독" to entry.info.on)
                        for ((label, values) in readings) {
                            if (values.isNotEmpty()) Text("$label　${values.joinToString(" · ")}",
                                Modifier.padding(top = 6.dp), color = MaterialTheme.colorScheme.onSurfaceVariant,
                                fontSize = 14.sp)
                        }
                    }
                    val others = otherGlosses(entry.info.meaning, entry.gloss)
                    if (others.isNotEmpty()) {
                        var expanded by rememberSaveable(glyph) { mutableStateOf(false) }
                        TextButton({ expanded = !expanded }, Modifier.fillMaxWidth()) {
                            Text(if (entry.gloss == null) "한자 훈음" else "다른 훈음")
                            Icon(if (expanded) Icons.Default.KeyboardArrowUp else Icons.Default.KeyboardArrowDown,
                                if (expanded) "접기" else "펼치기")
                        }
                        if (expanded) {
                            Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                                others.forEach { Text(it, Modifier.padding(vertical = 4.dp)) }
                            }
                        }
                    }
                    Text("만난 단어", Modifier.padding(top = 22.dp), fontWeight = FontWeight.Bold)
                }
                items(entry.examples) { example ->
                    Surface(shape = RoundedCornerShape(16.dp), color = MaterialTheme.colorScheme.surfaceVariant) {
                        Column(Modifier.fillMaxWidth().clickable(enabled = example.line != null) {
                            openSource(example.source)
                        }.padding(horizontal = 16.dp)) {
                            WordHeading(example, glyph)
                            example.line?.let { line ->
                                HorizontalDivider()
                                val highlight = MaterialTheme.colorScheme.primary
                                Text(buildAnnotatedString {
                                    append(line.text)
                                    addStyle(SpanStyle(highlight, fontWeight = FontWeight.Bold),
                                        example.usage.start, example.usage.end)
                                }, Modifier.padding(top = 10.dp), style = japaneseText())
                                Text(line.translation, Modifier.padding(vertical = 6.dp), fontSize = 14.sp,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant)
                                Text(example.practice?.title.orEmpty(), Modifier.padding(bottom = 12.dp),
                                    fontSize = 14.sp, fontWeight = FontWeight.Bold, color = highlight)
                            }
                        }
                    }
                }
            }
            if (entry.word.id in due) Box(Modifier.padding(horizontal = 20.dp, vertical = 12.dp)) {
                ReviewButton("이 한자 복습") { review(glyph) }
            }
        }
    }
}

@Composable
internal fun WordHeading(example: Encounter, glyph: String? = null) {
    val primary = MaterialTheme.colorScheme.primary
    Row(Modifier.fillMaxWidth().padding(vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            Text(buildAnnotatedString {
                val usage = example.usage
                val word = if (glyph != null && glyph !in usage.surface && glyph in usage.lemma) {
                    "${usage.surface}（${usage.lemma}）"
                } else usage.surface
                append(word)
                addStyle(SpanStyle(localeList = LocaleList("ja")), 0, word.length)
                if (glyph != null) {
                    val offset = word.indexOf(glyph)
                    if (offset >= 0) addStyle(SpanStyle(color = primary), offset, offset + glyph.length)
                }
                append("　${example.usage.meaning}")
            }, fontWeight = FontWeight.SemiBold)
            if (example.reading.isNotEmpty()) Text(example.reading,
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
internal fun japaneseText() = LocalTextStyle.current.copy(localeList = LocaleList("ja"))
