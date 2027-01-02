package io.github.miinhho.study.arrange

import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress

internal data class Sentence(val index: Int, val line: Line, val pieces: List<String>) {
    // Equal tiles are interchangeable. Only the source order has known punctuation and spacing.
    fun matchesOriginal(picks: List<Int>): Boolean = picks.map(pieces::get) == pieces
}

internal fun Practice.canArrange(progress: Progress?): Boolean = arrangements(progress).any()

internal fun Practice.arrangements(progress: Progress?): Sequence<Sentence> {
    if (progress?.practiceId != id || progress.completedAt == null) return emptySequence()
    return lines.asSequence().mapIndexedNotNull { index, line ->
        val pieces = if (lang == "ja") line.japanesePieces() else line.englishPieces()
        if (pieces.distinct().size < 2) null else Sentence(index, line, pieces)
    }
}

private val englishWord = Regex(
    """(?:\p{L}\.){2,}|""" + // Dotted abbreviations such as "p.m."
        """(?:\p{Sc}(?=\d))?[\p{L}\p{N}][\p{L}\p{M}\p{N}]*""" +
        """(?:(?:['’‑-]|(?<=\d)[.,:](?=\d))[\p{L}\p{M}\p{N}]+)*(?:(?<=\d)%)?""",
)

private fun Line.englishPieces(): List<String> {
    val words = englishWord.findAll(text).toList()
    // A marked phrase can group words, but an annotation inside "don't" must not split it.
    val pieces = mutableListOf<String>()
    var i = 0
    while (i < words.size) {
        val start = words[i].range.first
        val phrase = uses.firstOrNull { it.start == start }
        var end = words[i++].range.last + 1
        if (phrase != null) {
            while (i < words.size && words[i].range.last < phrase.end) end = words[i++].range.last + 1
        }
        pieces += text.substring(start, end)
    }
    return if (pieces.size > 1) pieces else words.map { it.value }
}

private val phraseBreak = Regex(
    """[\s、。！？「」『』!?]+|(?<!\p{Nd})[，．,.]|[，．,.](?!\p{Nd})|""" +
        """(?<=[はをがでにへと])(?=[\p{IsHan}\p{IsKatakana}])""",
)

private fun Line.japanesePieces(): List<String> {
    // Word iterators can split 行こう into 行 and こう. Keep unmarked spans intact
    // except at punctuation or a particle followed by a new kanji or katakana phrase.
    val boundaries = sortedSetOf(0, text.length)
    for (gap in phraseBreak.findAll(text)) {
        boundaries += gap.range.first
        boundaries += gap.range.last + 1
    }
    for (use in uses) {
        boundaries.subSet(use.start, use.end).clear()
        boundaries += use.start
        boundaries += use.end
    }
    for (span in ruby.orEmpty()) boundaries.subSet(span.start + 1, span.end).clear()
    return boundaries.zipWithNext { start, end -> text.substring(start, end) }
        .filter { it.codePoints().anyMatch(Character::isLetterOrDigit) }
}

internal fun Sentence.shuffle(): List<Int> {
    val order = pieces.indices.shuffled().toMutableList()
    if (matchesOriginal(order)) {
        val other = pieces.indexOfFirst { it != pieces.first() }
        java.util.Collections.swap(order, 0, other)
    }
    return order
}
