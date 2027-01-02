package io.github.miinhho.study.model

import kotlinx.serialization.Serializable

// UTF-16 offsets always refer to the untouched dialogue, including punctuation.
@Serializable
data class Ruby(val start: Int, val end: Int, val kana: String)

private val alignedBases = Regex("[\\p{IsHan}々〇0-9０-９A-Za-zＡ-Ｚａ-ｚ%％℃¥￥]+")
private val alignedKana = Regex("ー*[ぁ-ゖ][ぁ-ゖー]*")
private val kanaSound = Regex("[\\p{IsHiragana}\\p{IsKatakana}]")

internal fun String.hasRubyBase() = alignedBases.containsMatchIn(this)

internal fun Line.validateRuby() {
    val spans = requireNotNull(ruby)
    val boundaries = expressions.flatMap { listOf(it.start, it.end) }.toSet()
    val expected = buildString {
        var cursor = 0
        fun literal(end: Int) {
            val gap = text.substring(cursor, end)
            require(!gap.hasRubyBase())
            append(gap)
        }
        for (span in spans) {
            require(span.start >= cursor && span.end > span.start && span.end <= text.length)
            require(alignedBases.matches(text.substring(span.start, span.end)))
            require(alignedKana.matches(span.kana))
            require((span.start + 1 until span.end).none { it in boundaries })
            literal(span.start)
            append(span.kana)
            cursor = span.end
        }
        literal(text.length)
    }
    require(reading == expected && kanaSound.containsMatchIn(reading))
}

// A manual selection can cut through a compound. Never show a partial hint.
internal fun Line.rubyFor(usage: Usage): List<Ruby> {
    val (start, end, surface) = usage
    if (start < 0 || end <= start || end > text.length || text.substring(start, end) != surface) return emptyList()
    val spans = ruby.orEmpty().filter { it.start < end && it.end > start }
    if (spans.any { it.start < start || it.end > end }) return emptyList()
    return spans.map { it.copy(start = it.start - start, end = it.end - start) }
}
