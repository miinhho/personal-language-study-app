package io.github.miinhho.study.chat

import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import java.text.BreakIterator
import java.util.Locale

internal fun Practice.tapSource(line: Int, offset: Int): Source? {
    val item = lines[line]
    if (offset !in item.text.indices) return null
    item.uses.firstOrNull { offset in it.start until it.end }?.let { return Source(id, line, it) }
    val iterator = BreakIterator.getWordInstance(Locale.forLanguageTag(lang))
    iterator.setText(item.text)
    val end = iterator.following(offset)
    if (end == BreakIterator.DONE) return null
    val start = iterator.previous()
    if (start < 0 || !item.text.substring(start, end).codePoints().anyMatch(Character::isLetterOrDigit)) return null
    return rangeSource(line, start, end)
}

internal fun Practice.rangeSource(line: Int, start: Int, end: Int): Source? {
    val item = lines[line]
    if (start < 0 || start >= end || end > item.text.length ||
        item.text[start].isLowSurrogate() || item.text[end - 1].isHighSurrogate()
    ) return null
    val form = item.text.substring(start, end)
    if (form.isBlank()) return null
    val use = item.uses.firstOrNull { it.start == start && it.end == end }
        ?: Usage(start, end, form, form, "manual:$id:$line:$start:$end", item.translation)
    return Source(id, line, use)
}
