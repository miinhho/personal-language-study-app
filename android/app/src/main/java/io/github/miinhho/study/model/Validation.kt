package io.github.miinhho.study.model

private val documentId = Regex("(?!__.*__$)[A-Za-z0-9_-]{1,128}")

fun Practice.validate() {
    require(id.matches(documentId) && lang in listOf("en", "ja"))
    require(title.isNotBlank() && category.isNotBlank() && situation.isNotBlank() && createdAt > 0)
    require(tags.none(String::isBlank) && tags.size == tags.toSet().size)
    require(lines.any { it.mine } && lines.any { !it.mine } && lines.any { it.uses.isNotEmpty() })
    lines.forEachIndexed { index, line ->
        require(line.text.isNotBlank() && line.translation.isNotBlank())
        var cursor = 0
        for (use in line.uses) {
            require(use.start >= cursor && use.end > use.start && use.end <= line.text.length)
            require(!line.text[use.start].isLowSurrogate() && !line.text[use.end - 1].isHighSurrogate())
            require(line.text.substring(use.start, use.end) == use.surface)
            require(listOf(use.surface, use.lemma, use.sense, use.meaning).none(String::isBlank))
            require(!use.sense.startsWith("chunk:"))
            cursor = use.end
        }
        require(line.chunks.size <= 2)
        cursor = 0
        for (chunk in line.chunks) {
            require(chunk.start >= cursor && chunk.end > chunk.start && chunk.end <= line.text.length)
            require(!line.text[chunk.start].isLowSurrogate() && !line.text[chunk.end - 1].isHighSurrogate())
            require(line.text.substring(chunk.start, chunk.end) == chunk.surface && chunk.surface.isNotBlank())
            require(chunk.lemma == chunk.surface && chunk.meaning.isNotBlank())
            require(chunk.sense == "chunk:$id:$index:${chunk.start}:${chunk.end}")
            require(line.uses.none { it.start == chunk.start && it.end == chunk.end })
            cursor = chunk.end
        }
    }
}
