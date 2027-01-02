package io.github.miinhho.study.arrange

import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.data.checkSource
import io.github.miinhho.study.textbook.grammarLessonId
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.flowOn

internal data class Sentence(
    val source: Source,
    val title: String,
    val previous: Line?,
    val line: Line,
    val pieces: List<String>,
) {
    fun matchesOriginal(picks: List<Int>) = picks.map(pieces::get) == pieces

    fun shuffle(): List<Int> {
        val order = pieces.indices.shuffled().toMutableList()
        if (matchesOriginal(order)) {
            java.util.Collections.swap(order, 0, pieces.indexOfFirst { it != pieces.first() })
        }
        return order
    }
}

internal fun Practice.sentence(source: Source): Sentence? {
    try {
        checkSource(source)
    } catch (_: IllegalArgumentException) {
        return null
    }
    val line = lines[source.line]
    val spans = study?.lines?.get(source.line)?.pieces ?: return null
    val target = source.usage
    val first = spans.indexOfFirst { it.end > target.start }
    val last = spans.indexOfLast { it.start < target.end }
    if (first < 0 || last < first) return null
    // Only the producer can introduce a boundary. Manual selections must
    // coincide with complete tiles, even when the user saved part of a ruby span.
    if (target.sense.startsWith("manual:") &&
        (target.start != spans[first].start || target.end != spans[last].end)
    ) return null
    val pieces = buildList {
        for ((index, span) in spans.withIndex()) {
            if (index == first) add(line.text.substring(span.start, spans[last].end))
            else if (index !in first..last) add(line.text.substring(span.start, span.end))
        }
    }
    if (pieces.distinct().size < 2) return null
    val previous = if (grammarLessonId(id) == null) lines.getOrNull(source.line - 1) else null
    return Sentence(source.copy(study = studyFor(source)), title, previous, line, pieces)
}

internal fun StudyQueries.sentenceDeck(lang: String): Flow<Map<String, Sentence>> =
    combine(savedSources(lang), sourcePractices(lang)) { rows, practices ->
        val byId = practices.associateBy { it.id }
        val deck = mutableMapOf<String, Sentence>()
        for (row in rows) {
            if (row.wordId in deck) continue
            val sentence = byId[row.practiceId]?.sentence(row.source()) ?: continue
            deck[row.wordId] = sentence
        }
        deck
    }.distinctUntilChanged().flowOn(Dispatchers.Default)

internal fun StudyQueries.sentenceReviewCount(lang: String, clock: Flow<Long>): Flow<Int?> =
    combine(sentenceDeck(lang), wordSummaries(lang), clock) { deck, words, now ->
        if (deck.isEmpty()) null else words.count { it.id in deck && it.canStudy(now) }
    }.distinctUntilChanged().flowOn(Dispatchers.Default)
