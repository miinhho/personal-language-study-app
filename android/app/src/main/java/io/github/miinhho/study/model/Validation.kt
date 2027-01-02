package io.github.miinhho.study.model

private val documentId = Regex("(?!__.*__$)[A-Za-z0-9_-]{1,128}")

internal val Practice.payloadVersion: Long get() = if (lines.any { it.ruby != null }) 2L else 1L

fun Practice.validate() {
    require(id.matches(documentId) && lang in listOf("en", "ja"))
    require(title.isNotBlank() && category.isNotBlank() && situation.isNotBlank() && createdAt > 0)
    require(tags.none(String::isBlank) && tags.size == tags.toSet().size)
    require(lines.any { it.mine } && lines.any { !it.mine } && lines.any { it.uses.isNotEmpty() })
    val aligned = payloadVersion == 2L
    require(!aligned || lang == "ja")
    require(study == null || study.lines.size == lines.size)
    lines.forEachIndexed { index, line ->
        require(line.text.isNotBlank() && line.translation.isNotBlank())
        var cursor = 0
        for (use in line.uses) {
            require(use.start >= cursor && use.end > use.start && use.end <= line.text.length)
            require(!line.text[use.start].isLowSurrogate() && !line.text[use.end - 1].isHighSurrogate())
            require(line.text.substring(use.start, use.end) == use.surface)
            require(listOf(use.surface, use.lemma, use.sense, use.meaning).none(String::isBlank))
            require(!use.sense.startsWith("chunk:") && !use.sense.startsWith("manual:"))
            require(use.baseMeaning == null || use.baseMeaning.codePoints().anyMatch {
                Character.UnicodeScript.of(it) == Character.UnicodeScript.HANGUL
            })
            cursor = use.end
        }
        require(line.chunks.size <= 8)
        var previous: Usage? = null
        val ranges = line.uses.map { it.start to it.end }.toMutableSet()
        for (chunk in line.chunks) {
            require(chunk.start >= 0 && chunk.end > chunk.start && chunk.end <= line.text.length)
            previous?.let { require(chunk.start > it.start || (chunk.start == it.start && chunk.end < it.end)) }
            require(!line.text[chunk.start].isLowSurrogate() && !line.text[chunk.end - 1].isHighSurrogate())
            require(line.text.substring(chunk.start, chunk.end) == chunk.surface && chunk.surface.isNotBlank())
            require(chunk.baseMeaning == null && chunk.lemma == chunk.surface && chunk.meaning.codePoints().anyMatch {
                Character.UnicodeScript.of(it) == Character.UnicodeScript.HANGUL
            })
            require(chunk.sense == "chunk:$id:$index:${chunk.start}:${chunk.end}")
            require(ranges.add(chunk.start to chunk.end))
            previous = chunk
        }
        if (aligned) line.validateRuby()
        study?.lines?.get(index)?.validate(line, lang)
    }
}
