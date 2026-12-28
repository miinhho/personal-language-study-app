package io.github.miinhho.study.chat

import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.expressions
import java.text.BreakIterator
import java.util.Locale

private val shortestFirst = compareBy<Usage> { it.end - it.start }.thenBy { it.start }

// An explicit sentence selection always keeps its translation, even when
// a dictionary entry or a shorter chunk spans the same words.
internal fun Practice.wholeLine(index: Int): Source =
    Source(id, index, manualUsage(index, 0, lines[index].text.length))

private fun Practice.manualUsage(line: Int, start: Int, end: Int): Usage {
    val item = lines[line]
    val form = item.text.substring(start, end)
    return Usage(start, end, form, form, "manual:$id:$line:$start:$end", item.translation)
}

internal fun Practice.tapSource(line: Int, offset: Int): Source? {
    val item = lines[line]
    if (offset !in item.text.indices) return null
    item.uses.firstOrNull { offset in it.start until it.end }
        ?.let { return Source(id, line, it) }
    val locale = Locale.forLanguageTag(lang)
    val chunk = item.chunks.filter { offset in it.start until it.end }.minWithOrNull(shortestFirst)
    if (chunk != null && !chunk.coversSentence(item.text, offset, locale)) return Source(id, line, chunk)

    val iterator = BreakIterator.getWordInstance(locale)
    iterator.setText(item.text)
    val end = iterator.following(offset)
    if (end == BreakIterator.DONE) return null
    val start = iterator.previous()
    if (start < 0 || !item.text.substring(start, end).codePoints().anyMatch(Character::isLetterOrDigit)) return null
    return rangeSource(line, start, end)
}

// Older dialogues sometimes have only one card for an entire sentence.
// Leave that card in the alternatives while the tap selects the word.
private fun Usage.coversSentence(text: String, offset: Int, locale: Locale): Boolean {
    val sentences = BreakIterator.getSentenceInstance(locale)
    sentences.setText(text)
    val right = sentences.following(offset)
    val left = sentences.previous()
    return (start <= left || text.substring(left, start).isBlank()) &&
        (end >= right || text.substring(end, right).withoutTerminator().isEmpty())
}

internal fun Practice.rangeSource(line: Int, start: Int, end: Int): Source? {
    val item = lines[line]
    if (start < 0 || start >= end || end > item.text.length ||
        item.text[start].isLowSurrogate() || item.text[end - 1].isHighSurrogate()
    ) return null
    val form = item.text.substring(start, end)
    if (form.isBlank()) return null
    val core = form.withoutTerminator()
    val use = item.expressions.firstOrNull { it.start == start && it.end == end }
        ?: item.expressions.singleOrNull {
            it.start == start && core.isNotEmpty() && it.surface.withoutTerminator() == core
        }
        ?: manualUsage(line, start, end)
    return Source(id, line, use)
}

// Selection handles may include the sentence ending. Keep the card's original
// UTF-16 span for storage. Never strip internal punctuation or quote marks.
private fun String.withoutTerminator() = trimEnd { it.isWhitespace() || it in ".?!。？！" }

internal fun Practice.alternatives(source: Source): List<Source> =
    lines[source.line].expressions.filter {
        it != source.usage && it.start < source.usage.end && source.usage.start < it.end
    }.sortedWith(shortestFirst).map { Source(id, source.line, it) }
