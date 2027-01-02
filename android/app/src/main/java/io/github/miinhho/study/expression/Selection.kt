package io.github.miinhho.study.expression

import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.expressions

private val shortestFirst = compareBy<Usage> { it.end - it.start }.thenBy { it.start }

// An explicit sentence selection always keeps its translation, even when
// a dictionary entry or a shorter chunk spans the same words.
internal fun Practice.wholeLine(index: Int): Source =
    source(index, manualUsage(index, 0, lines[index].text.length))

private fun Practice.manualUsage(line: Int, start: Int, end: Int): Usage {
    val item = lines[line]
    val form = item.text.substring(start, end)
    return Usage(start, end, form, form, "manual:$id:$line:$start:$end", item.translation)
}

internal fun Practice.tapSource(line: Int, offset: Int): Source? {
    val item = lines[line]
    if (offset !in item.text.indices) return null
    item.uses.firstOrNull { offset in it.start until it.end }
        ?.let { return source(line, it) }
    val chunk = item.chunks.filter { offset in it.start until it.end }.minWithOrNull(shortestFirst)
    return chunk?.let { source(line, it) }
}

internal fun Practice.rangeSource(line: Int, start: Int, end: Int): Source? {
    val item = lines[line]
    if (start < 0 || start >= end || end > item.text.length ||
        item.text[start].isLowSurrogate() || item.text[end - 1].isHighSurrogate()
    ) return null
    val form = item.text.substring(start, end)
    if (form.isBlank()) return null
    val use = item.expressions.firstOrNull { it.start == start && it.end == end }
        ?: manualUsage(line, start, end)
    return source(line, use)
}

internal fun Practice.alternatives(source: Source): List<Source> =
    lines[source.line].expressions.filter {
        it != source.usage && it.start < source.usage.end && source.usage.start < it.end
    }.sortedWith(shortestFirst).map { this.source(source.line, it) }
