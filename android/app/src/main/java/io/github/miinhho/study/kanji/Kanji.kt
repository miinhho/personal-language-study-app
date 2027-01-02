package io.github.miinhho.study.kanji

import android.content.res.AssetManager
import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.model.rubyFor
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.flowOn

internal fun glyphs(surface: String): Set<String> = buildSet {
    surface.codePoints().forEach {
        if (Character.UnicodeScript.of(it) == Character.UnicodeScript.HAN && Character.isIdeographic(it)) add(String(Character.toChars(it)))
    }
}

// A kana spelling can still refer to a kanji headword. Keep the original text first.
internal fun Usage.kanjiGlyphs() = glyphs(if (surface == lemma) surface else surface + lemma)

internal class KanjiDictionary(private val assets: AssetManager) {
    private fun read(file: String) = assets.open(file).bufferedReader().useLines { rows ->
        rows.associate { it.substringBefore('\t') to it.substringAfter('\t') }
    }
    private val glosses by lazy { read("kanji.tsv") }
    private val readings by lazy { read("kanji-readings.tsv") }

    operator fun get(glyph: String): CharacterInfo {
        val kana = readings[glyph]?.split(' ').orEmpty()
        return CharacterInfo(glyph, glosses[glyph].orEmpty(),
            kana.filter { it.first() in 'ぁ'..'ゖ' }, kana.filter { it.first() in 'ァ'..'ヺ' })
    }
}

internal val Word.savedGloss: String?
    get() = original?.let { contextualGloss(lemma, it.usage, meaning) }
        ?: meaning.takeIf { original == null && "," !in it && " · " !in it }

internal fun otherGlosses(meanings: String, selected: String?): List<String> =
    glossCandidates(meanings).filterNot { it == selected }

internal data class CharacterInfo(
    val glyph: String,
    val meaning: String,
    val kun: List<String>,
    val on: List<String>,
) {
    val shortReading get() = listOfNotNull(kun.firstOrNull(), on.firstOrNull()).joinToString(" · ")
}

internal data class Encounter(val source: Source, val practice: Practice?) {
    val usage get() = source.usage
    val line: Line? get() = practice?.lines?.getOrNull(source.line)?.takeIf {
        usage.start >= 0 && usage.end in usage.start..it.text.length &&
            it.text.substring(usage.start, usage.end) == usage.surface
    }
    // A compound has one reading. Never guess where to split its kana.
    val reading: String = line?.rubyFor(usage)?.takeIf { it.isNotEmpty() }?.let { spans ->
        StringBuilder(usage.surface).apply {
            spans.asReversed().forEach { replace(it.start, it.end, it.kana) }
        }.toString()
    }.orEmpty()
}

internal data class KanjiEntry(val word: Word, val info: CharacterInfo, val examples: List<Encounter>) {
    val gloss = word.savedGloss
    val previewWords = examples.sortedByDescending { it.source == word.original }.distinctBy { it.usage.surface }

    fun matches(query: String) = query in info.glyph || query in word.meaning || query in gloss.orEmpty() ||
        (info.on + info.kun).any { query in it } ||
        examples.any { query in it.usage.surface || query in it.usage.lemma || query in it.usage.meaning || query in it.reading }
}

private data class Occurrence(val practiceId: String, val line: Int, val start: Int, val end: Int)

internal fun relatedWords(
    saved: List<Word>,
    recent: List<Source>,
    practices: List<Practice>,
): Map<String, List<Encounter>> {
    val byId = practices.associateBy { it.id }
    val grouped = saved.associate { it.lemma to linkedMapOf<Occurrence, Encounter>() }
    for (source in recent + saved.flatMap { it.sources }) {
        for (glyph in source.usage.kanjiGlyphs()) {
            val matches = grouped[glyph] ?: continue
            val position = Occurrence(source.practiceId, source.line, source.usage.start, source.usage.end)
            matches.getOrPut(position) { Encounter(source, byId[source.practiceId]) }
        }
    }
    return grouped.mapValues { (_, origins) -> origins.values.toList() }
}

internal fun StudyQueries.entries(dictionary: KanjiDictionary) =
    combine(kanji(), encounters(), sourcePractices("ja")) { saved, events, practices ->
        val recent = events.sortedByDescending { it.at }.mapNotNull { it.source }
        val examples = relatedWords(saved, recent, practices)
        val entries = saved.sortedByDescending { it.collectedAt }.map { word ->
            KanjiEntry(word, dictionary[word.lemma], examples.getValue(word.lemma))
        }
        val starter = if (saved.isEmpty()) firstExample(recent, practices) else null
        Shelf(entries, starter)
    }.flowOn(Dispatchers.IO)

internal data class Shelf(val cards: List<KanjiEntry>, val starter: Encounter?)

private fun firstExample(recent: List<Source>, practices: List<Practice>): Encounter? {
    val source = recent.firstOrNull { it.usage.kanjiGlyphs().isNotEmpty() }
    if (source != null) return Encounter(source, practices.find { it.id == source.practiceId })
    for (practice in practices) {
        for ((index, line) in practice.lines.withIndex()) {
            val usage = line.uses.firstOrNull { it.kanjiGlyphs().isNotEmpty() } ?: continue
            return Encounter(Source(practice.id, index, usage), practice)
        }
    }
    return null
}
