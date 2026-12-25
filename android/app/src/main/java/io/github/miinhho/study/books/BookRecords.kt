package io.github.miinhho.study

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

internal data class DayRecords(
    val collected: List<Word>,
    val opened: List<Practice>,
    val graded: List<Word>,
) {
    val empty get() = collected.isEmpty() && opened.isEmpty() && graded.isEmpty()
}

internal fun StudyState.records(day: String): DayRecords {
    val entries = events.filter { it.day == day }.sortedByDescending { it.at }
    val practicesById = practices.associateBy { it.id }
    val wordsById = words.associateBy { it.id }
    return DayRecords(
        words.filter { it.day == day }.sortedByDescending { it.collectedAt },
        entries.filter { it.kind == "open" }.mapNotNull { practicesById[it.practiceId] },
        entries.filter { it.kind == "grade" }.mapNotNull { wordsById[it.wordId] },
    )
}

internal fun StudyState.folderWords(folder: Folder?, byName: Boolean): List<Word> {
    val items = if (folder == null) words else words.filter { it.id in folder.wordIds }
    if (!byName) return items.sortedByDescending { it.collectedAt }
    val collator = Collator.getInstance(Locale.forLanguageTag(lang))
    return items.sortedWith { a, b -> collator.compare(a.lemma, b.lemma) }
}

internal fun StudyState.searchWords(query: String): List<Word> {
    val lines = practices.associate { it.id to it.lines }
    return words.filter { word ->
        word.lemma.contains(query, ignoreCase = true) ||
            word.meaning.contains(query, ignoreCase = true) ||
            word.sources.any { source ->
                val line = lines[source.practiceId]?.getOrNull(source.line)
                line != null && (line.text.contains(query, ignoreCase = true) ||
                    line.translation.contains(query, ignoreCase = true))
            }
    }
}
