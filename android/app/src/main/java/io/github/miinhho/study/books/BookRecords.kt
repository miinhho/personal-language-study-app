package io.github.miinhho.study.books

import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Folder
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.StudyState
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import java.text.Collator
import java.time.LocalDate
import java.time.YearMonth
import java.util.Locale

internal fun recentWeeks(today: LocalDate): List<List<LocalDate>> {
    val monday = today.minusDays(today.dayOfWeek.value - 1L).minusWeeks(17)
    return List(18) { column ->
        List(7) { row -> monday.plusDays(column * 7L + row) }
    }
}

internal fun monthRows(month: YearMonth): List<List<LocalDate?>> {
    val first = month.atDay(1)
    val offset = first.dayOfWeek.value - 1
    val rows = (offset + month.lengthOfMonth() + 6) / 7
    return List(rows) { week ->
        List(7) { weekday ->
            val date = 7 * week + weekday + 1 - offset
            if (month.isValidDay(date)) month.atDay(date) else null
        }
    }
}

// Words carry their first local collection date. A later encounter can add a
// source or emit another event without increasing that day's collection count.
internal fun collectionCounts(words: List<Word>) = words.groupingBy { it.day }.eachCount()

internal data class HistoryEntry<T>(val eventId: String, val item: T)

internal data class DayRecords(
    val collected: List<Word>,
    val opened: List<HistoryEntry<Practice>>,
    val graded: List<HistoryEntry<Word>>,
) {
    val empty get() = collected.isEmpty() && opened.isEmpty() && graded.isEmpty()
}

// Index the language-scoped snapshot once. A day change only visits that day's records.
internal class BookHistory(words: List<Word>, practices: List<Practice>, events: List<Event>) {
    private val practicesById = practices.associateBy { it.id }
    private val wordsById = words.associateBy { it.id }
    private val collected = words.groupBy { it.day }
    private val activity = events.asSequence().filter { it.kind == "open" || it.kind == "grade" }.groupBy { it.day }
    val counts = collected.mapValues { it.value.size }
    val studyDays = activity.keys

    fun records(day: String): DayRecords {
        val entries = activity[day].orEmpty().sortedByDescending { it.at }
        return DayRecords(
            collected[day].orEmpty().sortedByDescending { it.collectedAt },
            entries.filter { it.kind == "open" }.mapNotNull { event ->
                practicesById[event.practiceId]?.let { HistoryEntry(event.id, it) }
            },
            entries.filter { it.kind == "grade" }.mapNotNull { event ->
                wordsById[event.wordId]?.let { HistoryEntry(event.id, it) }
            },
        )
    }
}

internal fun StudyState.folderWords(folder: Folder?, byName: Boolean): List<Word> {
    val items = if (folder == null) words else words.filter { it.id in folder.wordIds }
    if (!byName) return items.sortedByDescending { it.collectedAt }
    val collator = Collator.getInstance(Locale.forLanguageTag(lang))
    return items.sortedWith { a, b -> collator.compare(a.lemma, b.lemma) }
}

internal class BookSearchIndex(
    private val folders: List<Folder>,
    private val words: List<Word>,
    practices: List<Practice>,
) {
    private val practicesById by lazy { practices.associateBy { it.id } }

    fun search(term: String): BookMatches = BookMatches(
        folders.withIndex().filter { it.value.name.contains(term, ignoreCase = true) },
        if (words.isEmpty()) emptyList() else words.searchWords(term, practicesById),
    )
}

internal class BookMatches(val folders: List<IndexedValue<Folder>>, val words: List<WordMatch>)

internal data class WordMatch(val word: Word, val usage: Usage?)

internal fun List<Word>.searchWords(query: String, practices: Map<String, Practice>): List<WordMatch> {
    fun String.matchesQuery() = contains(query, ignoreCase = true)
    return mapNotNull { word ->
        if (query.isEmpty() || word.lemma.matchesQuery() || word.meaning.matchesQuery()) {
            return@mapNotNull WordMatch(word, word.original?.usage)
        }
        val match = word.sources.firstOrNull {
            it.usage.surface.matchesQuery() || it.usage.meaning.matchesQuery()
        } ?: word.sources.firstOrNull { source ->
            val line = practices[source.practiceId]?.lines?.getOrNull(source.line)
            line != null && (line.text.matchesQuery() || line.translation.matchesQuery())
        }
        match?.let { WordMatch(word, it.usage) }
    }
}
