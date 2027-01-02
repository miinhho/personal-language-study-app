package io.github.miinhho.study.books

import io.github.miinhho.study.data.WordLabel
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.ui.lemmaMeaning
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

internal fun Word.label(usage: Usage? = original?.usage) =
    WordLabel(id, lang, lemma, sense, meaning, day, collectedAt, usage, lemmaMeaning, study = sources.find { it.usage == usage }?.study)

internal data class ReviewEntry(val eventId: String, val word: WordLabel)

internal data class DayRecords(
    val collected: List<WordLabel>,
    val opened: List<Practice>,
    val graded: List<ReviewEntry>,
) {
    val empty get() = collected.isEmpty() && opened.isEmpty() && graded.isEmpty()
}

// Index the language-scoped snapshot once. A day change only visits that day's records.
internal class BookHistory(words: List<WordLabel>, practices: List<Practice>, events: List<Event>) {
    val counts = words.groupingBy { it.day }.eachCount()
    val studyDays: Set<String>
    private val records: Map<String, DayRecords>

    init {
        val practicesById = practices.associateBy { it.id }
        val wordsById = words.associateBy { it.id }
        val collected = words.sortedByDescending { it.collectedAt }.groupBy { it.day }
        val activity = events.filter {
            (it.kind == "open" && it.practiceId in practicesById) ||
                (it.kind == "grade" && it.wordId in wordsById)
        }.sortedByDescending { it.at }.groupBy { it.day }
        studyDays = activity.keys
        records = (studyDays + collected.keys).associateWith { day ->
            val entries = activity[day].orEmpty()
            DayRecords(
                collected[day].orEmpty(),
                entries.asSequence().filter { it.kind == "open" }
                    .distinctBy { it.practiceId }
                    .mapNotNull { practicesById[it.practiceId] }.toList(),
                entries.filter { it.kind == "grade" }.mapNotNull { event ->
                    wordsById[event.wordId]?.let { ReviewEntry(event.id, it) }
                },
            )
        }
    }

    fun records(day: String): DayRecords = records[day] ?: DayRecords(emptyList(), emptyList(), emptyList())
}

internal fun List<WordLabel>.sortedByLemma(lang: String): List<WordLabel> {
    val collator = Collator.getInstance(Locale.forLanguageTag(lang))
    return sortedWith { a, b -> collator.compare(a.lemma, b.lemma) }
}
