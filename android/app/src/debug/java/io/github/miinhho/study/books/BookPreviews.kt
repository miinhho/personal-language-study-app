package io.github.miinhho.study.books

import io.github.miinhho.study.ui.label

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.data.FolderSummary
import io.github.miinhho.study.model.Folder
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.StudyItem
import io.github.miinhho.study.model.Ruby
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.ui.HomeFrame
import io.github.miinhho.study.ui.StudyTheme
import java.time.LocalDate
import java.time.ZoneId

private data class BookSample(
    val lang: String = "en",
    val practices: List<Practice> = emptyList(),
    val progress: Map<String, Progress> = emptyMap(),
    val words: List<Word> = emptyList(),
    val folders: List<Folder> = emptyList(),
    val events: List<Event> = emptyList(),
    val now: Long = 0,
) {
    fun due(words: List<Word>) = words.count { (it.memory?.due ?: it.collectedAt) <= now }
}

private fun bookSample(lang: String = "ja"): BookSample {
    val today = LocalDate.of(2026, 12, 25)
    val time = today.atTime(12, 0).atZone(ZoneId.systemDefault()).toInstant().toEpochMilli()
    val ja = lang == "ja"
    val use = if (ja) Usage(4, 7, "急いで", "急ぐ", "hurry", "서둘러", baseMeaning = "서두르다")
    else Usage(7, 14, "make it", "make it", "arrive", "제시간에 도착하다")
    val line = if (ja) Line(false, "もう少し急いで！", "조금 더 서둘러!", listOf(use), "もうすこしいそいで！",
        ruby = listOf(Ruby(2, 3, "すこ"), Ruby(4, 5, "いそ")))
    else Line(false, "Can we make it?", "제시간에 도착할 수 있을까?", listOf(use))
    val practice = Practice("train", lang, "막차를 놓칠 것 같아", "여행·이동", "역으로 가는 길", time, listOf(line))
    val examples = if (ja) listOf(
        "向かう" to "향하다", "終電" to "막차", "駅" to "역", "電車" to "전철",
        "乗り換える" to "갈아타다", "改札口" to "개찰구", "間に合う" to "시간에 맞추다",
    ) else listOf(
        "head to" to "향하다", "last train" to "막차", "station" to "역", "train" to "기차",
        "transfer" to "갈아타다", "ticket gate" to "개찰구", "on time" to "제시간에",
    )
    val study = if (ja) StudyItem(4, 7, use.sense, "서두르다", "いそいで", "いそぐ", listOf("急"))
        else StudyItem(7, 14, use.sense, "제시간에 도착하다")
    val words = buildList {
        add(Word("first", lang, use.lemma, use.sense, use.meaning, time, today.toString(), listOf(Source("train", 0, use, study))))
        repeat(120) { i ->
            val n = (i * 19 + i * i) % 5
            repeat(n) { j ->
                val (lemma, meaning) = examples[(size - 1) % examples.size]
                val id = "w$i-$j"
                add(
                    Word(
                        id, lang, lemma, id, meaning, time - (i + 1L) * 86_400_000L,
                        today.minusDays(i + 1L).toString(),
                        listOf(Source(id, 0, Usage(0, lemma.length, lemma, lemma, id, meaning, baseMeaning = meaning))),
                        Memory(id, due = if (i < 4) time else time + 100_000L),
                    ),
                )
            }
        }
    }
    val folders = listOf(
        Folder("transport", "여행할 때", words.take(8).map { it.id }.toSet()),
        Folder("work", "회사에서 자주 쓰는 말", words.takeLast(12).map { it.id }.toSet()),
        Folder("daily", "일상 대화", words.take(23).map { it.id }.toSet()),
    )
    val events = listOf(
        Event("1", lang, "open", time, today.toString(), practiceId = practice.id),
        Event("2", lang, "grade", time, today.minusDays(1).toString(), wordId = words.last().id),
    )
    return BookSample(lang, listOf(practice), words = words, folders = folders, events = events, now = time)
}

@Composable
private fun BookHome(state: BookSample) {
    val home = BooksUiState(
        state.lang, state.words.size, state.words.take(4).map { it.label() },
        state.folders.map { FolderSummary(it.id, it.name, it.wordIds.size) },
        due = state.due(state.words),
    )
    HomeFrame(state.lang, io.github.miinhho.study.ui.StudyTab.BOOKS) { BooksScreen(home, {}, {}, {}, { _, _ -> }, {}, {}) }
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun BooksJapanesePreview() {
    StudyTheme("ja") { BookHome(bookSample()) }
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun CalendarEnglishPreview() {
    val sample = bookSample("en")
    val history = BookHistory(sample.words.map { it.label() }, sample.practices, sample.events)
    StudyTheme("en") { CalendarScreen(CalendarUiState("en", localDay(sample.now), history), {}, {}, { _, _ -> }) }
}

@Preview(widthDp = 320, heightDp = 615, fontScale = 1.3f)
@Composable
fun BooksEmptyPreview() {
    StudyTheme("en") { BookHome(BookSample()) }
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun FolderPreview() = FolderPreviewContent(bookSample(), all = false)

@Preview(widthDp = 320, heightDp = 615, fontScale = 1.3f)
@Composable
fun AllWordsPreview() = FolderPreviewContent(bookSample("en"), all = true)

@Composable
private fun FolderPreviewContent(sample: BookSample, all: Boolean) {
    StudyTheme(sample.lang) {
        val folder = if (all) null else sample.folders.first()
        val words = sample.words.filter { folder == null || it.id in folder.wordIds }
        FolderScreen(
            state = FolderUiState(folder, words.map { it.label() }, due = sample.due(words)),
            folderId = folder?.id,
            back = {},
            word = {},
            review = {},
            toggle = { _, _ -> },
            delete = {},
            search = {},
            sort = {},
            choosing = {},
        )
    }
}

@Composable
private fun BookSheetPreview(state: BookSample, picker: Boolean) {
    StudyTheme(state.lang) {
        val word = state.words.first()
        if (!picker) {
            val detail = wordDetails(word, state.practices, state.progress)
            Surface(Modifier.fillMaxSize()) {
                WordContent(detail, word, {}, {}, { _, _ -> }, { _, _ -> }, { _, _ -> })
            }
            return@StudyTheme
        }
        Box(Modifier.fillMaxSize()) {
            BookHome(state)
            Box(Modifier.fillMaxSize().background(Color(0x4518212C)))
            Surface(
                Modifier.align(Alignment.BottomCenter),
                shape = RoundedCornerShape(topStart = 26.dp, topEnd = 26.dp),
                color = MaterialTheme.colorScheme.surface,
            ) {
                Column(Modifier.padding(top = 24.dp)) {
                    val sheet = WordSheetUiState(word, state.folders)
                    WordContent(sheet, word, {}, {}, { _, _ -> }, { _, _ -> }, { _, _ -> })
                }
            }
        }
    }
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun FolderPickerPreview() {
    BookSheetPreview(bookSample(), true)
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun WordDetailPreview() {
    val sample = bookSample("en")
    val usage = sample.words.first().sources.first().usage.copy(start = 6, end = 13)
    val other = sample.practices.first().copy(
        id = "lunch",
        title = "점심 약속",
        lines = listOf(Line(true, "I can make it by noon.", "정오까지 갈 수 있어.", listOf(usage))),
    )
    BookSheetPreview(
        sample.copy(
            practices = sample.practices + other,
            progress = mapOf(other.id to Progress(other.id, firstAt = sample.now, lastAt = sample.now)),
        ),
        false,
    )
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun WordJapaneseDetailPreview() {
    BookSheetPreview(bookSample(), false)
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun WordContextOnlyPreview() {
    val sample = bookSample()
    val word = sample.words.first()
    val source = word.sources.first()
    val raw = source.copy(usage = source.usage.copy(baseMeaning = null), study = source.study?.copy(baseMeaning = ""))
    BookSheetPreview(sample.copy(words = listOf(word.copy(sources = listOf(raw)))), false)
}

@Preview(widthDp = 320, heightDp = 615, fontScale = 1.3f)
@Composable
fun ManualSelectionPreview() {
    val sample = bookSample()
    val translation = sample.practices.first().lines.first().translation
    val use = Usage(4, 6, "急い", "急い", "manual:train:0:4:6", translation)
    val word = sample.words.first().copy(lemma = use.lemma, sense = use.sense, meaning = translation,
        sources = listOf(Source("train", 0, use)))
    BookSheetPreview(sample.copy(words = listOf(word)), false)
}
