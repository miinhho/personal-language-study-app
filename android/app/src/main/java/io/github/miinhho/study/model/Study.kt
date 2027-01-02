package io.github.miinhho.study.model

import kotlinx.serialization.Serializable

@Serializable
data class Study(val lines: List<StudyLine>) {
    fun item(index: Int, usage: Usage): StudyItem? {
        val line = lines.getOrNull(index) ?: return null
        if (usage.sense.startsWith("manual:")) {
            val glyphs = line.glyphs.filter {
                it.start >= usage.start && it.start + it.glyph.length <= usage.end
            }.map { it.glyph }.distinct()
            if (glyphs.isEmpty()) return null
            return StudyItem(usage.start, usage.end, usage.sense, glyphs = glyphs)
        }
        val items = if (usage.sense.startsWith("chunk:")) line.chunks else line.uses
        return items.singleOrNull { it.start == usage.start && it.end == usage.end && it.sense == usage.sense }
    }
}

@Serializable
data class StudyLine(
    val uses: List<StudyItem>,
    val chunks: List<StudyItem>,
    val glyphs: List<Glyph>,
    val pieces: List<Piece> = emptyList(),
)

@Serializable
data class Glyph(val start: Int, val glyph: String)

@Serializable
data class StudyItem(
    val start: Int,
    val end: Int,
    val sense: String,
    val baseMeaning: String = "",
    val reading: String = "",
    val lemmaReading: String = "",
    val glyphs: List<String> = emptyList(),
)

@Serializable
data class Piece(val start: Int, val end: Int)

internal fun StudyLine.validate(line: Line, lang: String) {
    require(lang == "ja" || glyphs.isEmpty())
    val text = line.text
    fun span(start: Int, end: Int) {
        require(start >= 0 && end > start && end <= text.length)
        require(!text[start].isLowSurrogate() && !text[end - 1].isHighSurrogate())
    }
    var cursor = 0
    for ((start, glyph) in glyphs) {
        require(start >= cursor && glyph.codePointCount(0, glyph.length) == 1)
        cursor = start + glyph.length
        span(start, cursor)
        require(text.startsWith(glyph, start))
    }

    fun match(items: List<StudyItem>, usages: List<Usage>) {
        require(items.size == usages.size)
        for ((index, item) in items.withIndex()) {
            val use = usages[index]
            require(item.start == use.start && item.end == use.end && item.sense == use.sense)
            require(lang == "ja" || (item.reading.isEmpty() && item.lemmaReading.isEmpty() && item.glyphs.isEmpty()))
            require(use.baseMeaning == null || use.baseMeaning == item.baseMeaning)
            if (use.sense.startsWith("chunk:")) {
                require(item.baseMeaning.isEmpty() && item.lemmaReading == item.reading)
            } else {
                require(item.baseMeaning.codePoints().anyMatch { Character.UnicodeScript.of(it) == Character.UnicodeScript.HANGUL })
            }
            require(item.glyphs.distinct() == item.glyphs)
            for (glyph in item.glyphs) {
                require(glyph.codePointCount(0, glyph.length) == 1 && (glyph in use.surface || glyph in use.lemma))
            }
        }
    }
    match(uses, line.uses)
    match(chunks, line.chunks)

    if (pieces.isEmpty()) return
    var previous = 0
    val values = mutableSetOf<String>()
    for ((start, end) in pieces) {
        span(start, end)
        require(start >= previous && text.substring(previous, start).codePoints().noneMatch(Character::isLetterOrDigit))
        val value = text.substring(start, end)
        require(value.codePoints().anyMatch(Character::isLetterOrDigit))
        values.add(value)
        previous = end
    }
    require(values.size > 1 && text.substring(previous).codePoints().noneMatch(Character::isLetterOrDigit))
    fun covered(start: Int, end: Int) = pieces.any { it.start <= start && it.end >= end }
    require(line.uses.all { covered(it.start, it.end) })
    if (lang == "ja") require(line.chunks.all { covered(it.start, it.end) })
    require(line.ruby.orEmpty().all { covered(it.start, it.end) })
}
