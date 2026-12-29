package io.github.miinhho.study.model

import java.text.Normalizer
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

internal fun Line.displayRuby(): List<Ruby> = ruby ?: rubySpans(text, reading)

// A manual selection can cut through a compound. Never show a partial hint.
internal fun Line.rubyFor(usage: Usage): List<Ruby> {
    val (start, end, surface) = usage
    if (start < 0 || end <= start || end > text.length || text.substring(start, end) != surface) return emptyList()
    val spans = displayRuby().filter { it.start < end && it.end > start }
    if (spans.any { it.start < start || it.end > end }) return emptyList()
    if (ruby == null && spans.size != bases.findAll(surface).count()) return emptyList()
    return spans.map { it.copy(start = it.start - start, end = it.end - start) }
}

// Only legacy practices need to infer boundaries from the sentence reading.
private val bases = Regex("[\\p{IsHan}々〇0-9０-９]+")
private val kana = Regex("[ぁ-ゖァ-ヺーゝゞヽヾ]+")
// An abbreviation takes up sound in the line even though we don't annotate it.
private val slots = Regex("${bases.pattern}|[\\p{IsLatin}]+")
// Only ignore unspoken marks. Symbols such as ％ and ℃ may have a reading of their own.
private val decoration = Regex("[、。！？!?.,…「」『』（）()\\s　\\x{1F300}-\\x{1FAFF}\\uFE0F\\u200D]")
private val trailingDecoration = Regex("${decoration.pattern}+$")

private fun String.normalizeKana(): String = buildString {
    for (c in Normalizer.normalize(this@normalizeKana, Normalizer.Form.NFKC)) {
        append(if (c in 'ァ'..'ヶ') c - 0x60 else c)
    }
}

// A sentence reading gives no reliable per-character split for compounds.
// Pin the literal kana between groups from both ends. If multiple placements
// are possible, neither neighbouring group can claim those sounds.
internal fun rubySpans(text: String, reading: String): List<Ruby> {
    if (reading.isBlank()) return emptyList()
    val groups = slots.findAll(text).toList()
    if (groups.isEmpty()) return emptyList()
    // A reading can omit punctuation and emoji. Keep shared interior stops as anchors.
    val original = text.replace(trailingDecoration, "")
    val sound = reading.replace(trailingDecoration, "")
    val marks = decoration.findAll(original).map { it.value }.filter { it in sound }.toSet()
    fun literal(s: String) = decoration.replace(s) { if (it.value in marks) it.value else "" }.normalizeKana()
    val labels = literal(sound)
    // The producer accepts phonetic particles. An explicitly written を is a
    // boundary in its own right, even beside a word beginning with お.
    val phoneticWo = original.count { it == 'を' } > labels.count { it == 'を' }
    fun String.sounds() = (if (phoneticWo) replace('を', 'お') else this)
        .replace('は', 'わ').replace('へ', 'え').replace('ぢ', 'じ').replace('づ', 'ず')
    val spoken = labels.sounds()
    val anchors = (0..groups.size).map { i ->
        val start = if (i == 0) 0 else groups[i - 1].range.last + 1
        literal(original.substring(start, groups.getOrNull(i)?.range?.first ?: original.length)).sounds()
    }
    if (!spoken.startsWith(anchors.first()) || !spoken.endsWith(anchors.last())) return emptyList()

    val first = IntArray(anchors.size)
    val last = IntArray(anchors.size)
    val tail = spoken.length - anchors.last().length
    // Small kana, a length mark or a syllabic nasal cannot begin a kanji reading.
    fun canStart(index: Int) = index in spoken.indices && spoken[index] !in "ぁぃぅぇぉっゃゅょゎーん"
    if (!canStart(anchors.first().length)) return emptyList()
    first[groups.size] = tail
    last[groups.size] = tail
    for (i in 1 until groups.size) {
        val min = first[i - 1] + anchors[i - 1].length + 1
        val anchor = anchors[i]
        first[i] = (min until tail - anchor.length).firstOrNull {
            spoken.startsWith(anchor, it) && canStart(it + anchor.length)
        } ?: return emptyList()
    }
    for (i in groups.lastIndex downTo 1) {
        val max = last[i + 1] - anchors[i].length - 1
        last[i] = (max downTo first[i]).firstOrNull {
            spoken.startsWith(anchors[i], it) && canStart(it + anchors[i].length)
        } ?: return emptyList()
    }
    return groups.mapIndexedNotNull { i, group ->
        if (!bases.matches(group.value)) return@mapIndexedNotNull null
        if (first[i] != last[i] || first[i + 1] != last[i + 1]) return@mapIndexedNotNull null
        val start = first[i] + anchors[i].length
        val end = first[i + 1]
        if (start >= end) return@mapIndexedNotNull null
        val label = labels.substring(start, end)
        if (!kana.matches(label)) return@mapIndexedNotNull null
        Ruby(group.range.first, group.range.last + 1, label)
    }
}
