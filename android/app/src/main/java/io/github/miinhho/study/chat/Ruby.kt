package io.github.miinhho.study.chat

// UTF-16 offsets always refer to the untouched dialogue, including punctuation.
internal data class Ruby(val start: Int, val end: Int, val kana: String)

private val bases = Regex("[\\p{IsHan}々〇0-9０-９]+")
private val kana = Regex("[ぁ-ゖァ-ヺーゝゞヽヾ]+")
private val punctuation = Regex("[\\p{P}\\s　]")
private val trailingPunctuation = Regex("[\\p{P}\\s　]+$")

private fun String.normalizeKana(): String = buildString {
    for (c in this@normalizeKana) append(if (c in 'ァ'..'ヶ') c - 0x60 else c)
}

// A sentence reading gives no reliable per-character split for compounds.
// Pin the literal kana between groups from both ends. If multiple placements
// are possible, neither neighbouring group can claim those sounds.
internal fun rubySpans(text: String, reading: String): List<Ruby> {
    if (reading.isBlank()) return emptyList()
    val groups = bases.findAll(text).toList()
    if (groups.isEmpty()) return emptyList()
    // The recorded reading may omit only the final stop in a multi-sentence turn.
    val original = text.replace(trailingPunctuation, "")
    val sound = reading.replace(trailingPunctuation, "")
    val marks = punctuation.findAll(original).map { it.value }.filter { it in sound }.toSet()
    fun literal(s: String) = punctuation.replace(s) { if (it.value in marks) it.value else "" }
    val kanaText = literal(sound)
    val spoken = kanaText.normalizeKana()
    val anchors = (0..groups.size).map { i ->
        val start = if (i == 0) 0 else groups[i - 1].range.last + 1
        literal(original.substring(start, groups.getOrNull(i)?.range?.first ?: original.length)).normalizeKana()
    }
    if (!spoken.startsWith(anchors.first()) || !spoken.endsWith(anchors.last())) return emptyList()

    val first = IntArray(anchors.size)
    val last = IntArray(anchors.size)
    val tail = spoken.length - anchors.last().length
    first[groups.size] = tail
    last[groups.size] = tail
    for (i in 1 until groups.size) {
        val min = first[i - 1] + anchors[i - 1].length + 1
        first[i] = spoken.indexOf(anchors[i], min)
        if (first[i] < min) return emptyList()
    }
    for (i in groups.lastIndex downTo 1) {
        val max = last[i + 1] - anchors[i].length - 1
        last[i] = spoken.lastIndexOf(anchors[i], max)
        if (last[i] < first[i]) return emptyList()
    }
    return groups.mapIndexedNotNull { i, group ->
        if (first[i] != last[i] || first[i + 1] != last[i + 1]) return@mapIndexedNotNull null
        val start = first[i] + anchors[i].length
        val end = first[i + 1]
        if (start >= end) return@mapIndexedNotNull null
        val label = kanaText.substring(start, end)
        if (!kana.matches(label)) return@mapIndexedNotNull null
        Ruby(group.range.first, group.range.last + 1, label)
    }
}
