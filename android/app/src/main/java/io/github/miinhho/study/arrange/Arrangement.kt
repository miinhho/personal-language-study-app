package io.github.miinhho.study.arrange

import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.data.checkSource
import io.github.miinhho.study.textbook.grammarLessonId
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.expressions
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

private fun Usage.overlaps(other: Usage) = start < other.end && other.start < end

// Keep the chosen occurrence intact. Other annotations can overlap each other,
// so prefer whole phrases outside it, then the remaining dictionary entries.
internal fun Practice.sentence(source: Source): Sentence? {
    try {
        checkSource(source)
    } catch (_: IllegalArgumentException) {
        return null
    }
    val line = lines[source.line]
    val target = source.usage
    // Native selection can end in the middle of an unmarked word. It is a
    // valid saved card, but not evidence for splitting a sentence there.
    if (target.sense.startsWith("manual:")) {
        val spans = line.expressions
        if (target.start != 0 && spans.none { it.start == target.start }) return null
        if (target.end != line.text.length && spans.none { it.end == target.end }) return null
    }
    fun cutsSpan(use: Usage): Boolean = line.ruby.orEmpty().any {
        use.start > it.start && use.start < it.end || use.end > it.start && use.end < it.end
    } || line.uses.any {
        use.overlaps(it) && (use.start > it.start || use.end < it.end)
    }
    if (cutsSpan(target) || !target.surface.codePoints().anyMatch(Character::isLetterOrDigit)) return null
    val selected = mutableListOf(target)
    for (chunk in line.chunks.sortedByDescending { it.end - it.start }) {
        if (selected.none { it.overlaps(chunk) } && !cutsSpan(chunk)) selected.add(chunk)
    }
    val anchors = selected + line.uses.filter { word -> selected.none { it.overlaps(word) } }
    val pieces = buildList<String> {
        fun appendRange(start: Int, end: Int) {
            val text = line.text.substring(start, end).trim()
            if (text.codePoints().anyMatch(Character::isLetterOrDigit)) add(text)
        }
        var cursor = 0
        for (use in anchors.sortedBy { it.start }) {
            appendRange(cursor, use.start)
            appendRange(use.start, use.end)
            cursor = use.end
        }
        appendRange(cursor, line.text.length)
    }
    if (pieces.distinct().size < 2) return null
    val previous = if (grammarLessonId(id) == null) lines.getOrNull(source.line - 1) else null
    return Sentence(source, title, previous, line, pieces)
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
