package io.github.miinhho.study.kanji

import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.books.label
import io.github.miinhho.study.data.WordLabel
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Word
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.flowOn

internal fun Source.kanjiGlyphs() = study?.glyphs.orEmpty()

internal data class CharacterInfo(
    val glyph: String,
    val meaning: String,
    val kun: List<String>,
    val on: List<String>,
    val other: List<String> = emptyList(),
) {
    val shortReading get() = listOfNotNull(kun.firstOrNull(), on.firstOrNull(), other.firstOrNull()).joinToString(" · ")
}

internal data class Encounter(val source: Source, val practice: Practice?) {
    val usage get() = source.usage
    val line: Line? get() = practice?.lines?.getOrNull(source.line)?.takeIf {
        usage.start >= 0 && usage.end in usage.start..it.text.length &&
            it.text.substring(usage.start, usage.end) == usage.surface
    }
    val reading get() = source.study?.reading.orEmpty()
}

internal data class KanjiEntry(val word: Word, val info: CharacterInfo, val examples: List<Encounter>) {
    val previewWords = examples.sortedByDescending { it.source.identity == word.original?.identity }.distinctBy { it.usage.surface }

    fun matches(query: String) = query in info.glyph || query in info.meaning ||
        (info.on + info.kun + info.other).any { query in it } ||
        examples.any { query in it.usage.surface || query in it.usage.lemma || query in it.usage.meaning || query in it.reading }
}

internal data class CharacterWords(val saved: List<WordLabel>, val encountered: List<Encounter>)

internal fun characterWords(glyph: String, entry: KanjiEntry?, words: List<Word>): CharacterWords {
    val linked = entry?.word?.sources.orEmpty().mapTo(mutableSetOf()) { it.identity }
    val savedSources = mutableSetOf<Source>()
    val labels = words.mapNotNull { word ->
        val source = word.sources.firstOrNull { glyph in it.kanjiGlyphs() || it.identity in linked } ?: return@mapNotNull null
        word.sources.mapTo(savedSources) { it.identity }
        word.label(source)
    }
    return CharacterWords(labels, entry?.previewWords.orEmpty().filterNot { it.source.identity in savedSources })
}

private data class Occurrence(val practiceId: String, val line: Int, val start: Int, val end: Int)

internal fun relatedWords(
    saved: List<Word>,
    recent: List<Source>,
    practices: List<Practice>,
): Map<String, List<Encounter>> {
    val byId = practices.associateBy { it.id }
    val originals = saved.associate { it.lemma to it.original?.identity }
    val grouped = saved.associate { it.lemma to linkedMapOf<Occurrence, Encounter>() }
    val linked = saved.flatMap { word -> word.sources.map { it.identity to word.lemma } }.groupBy({ it.first }, { it.second })
    for (source in recent + saved.flatMap { it.sources }) {
        // A saved character explicitly links its own source, including older records.
        for (glyph in source.kanjiGlyphs() + linked[source.identity].orEmpty()) {
            val matches = grouped[glyph] ?: continue
            val position = Occurrence(source.practiceId, source.line, source.usage.start, source.usage.end)
            if (position !in matches || source.identity == originals[glyph]) {
                matches[position] = Encounter(source, byId[source.practiceId])
            }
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
    val source = recent.firstOrNull { it.kanjiGlyphs().isNotEmpty() }
    if (source != null) return Encounter(source, practices.find { it.id == source.practiceId })
    for (practice in practices) {
        for ((index, line) in practice.lines.withIndex()) {
            for (usage in line.uses) {
                val candidate = practice.source(index, usage)
                if (candidate.kanjiGlyphs().isNotEmpty()) return Encounter(candidate, practice)
            }
        }
    }
    return null
}
