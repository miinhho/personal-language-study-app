package io.github.miinhho.study.data

import io.github.miinhho.study.textbook.grammarPractice
import io.github.miinhho.study.model.Kanji
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.expressions
import io.github.miinhho.study.model.validate
import kotlinx.serialization.json.Json

internal fun grammarSource(id: String) = if (id.startsWith("grammar_")) grammarPractice(id) else null

internal suspend fun StudyDao.sourcePractice(id: String): Practice {
    val lesson = grammarSource(id)
    if (lesson != null) {
        receivePractice(lesson, grammar = true)
        return lesson
    }
    return Json.decodeFromString<Practice>(requireNotNull(practice(id)))
}

// A character has its own schedule. Its source always remains the complete
// selected word, including its original sense and UTF-16 selection.
internal fun Source.card(lang: String, kanji: Kanji?) = if (kanji == null) usage else with(kanji) {
    require(lang == "ja" && glyph.codePointCount(0, glyph.length) == 1)
    require(Character.UnicodeScript.of(glyph.codePointAt(0)) == Character.UnicodeScript.HAN)
    require(glyph in usage.surface || glyph in usage.lemma)
    require(meaning.isEmpty() || meaning.isNotBlank())
    usage.copy(lemma = glyph, sense = "kanji:$glyph", meaning = meaning)
}

internal suspend fun StudyDao.receivePractice(practice: Practice, grammar: Boolean = false) {
    require(grammar == (grammarSource(practice.id) != null))
    practice.validate()
    val core = practice.copy(study = null)
    val payload = this.practice(practice.id)
    if (payload != null) {
        require(Json.decodeFromString<Practice>(payload) == core) { "Reused practice ID" }
    } else {
        insert(PracticeRow(core.id, core.lang, core.createdAt, Json.encodeToString(core), grammar))
    }
    // Bundled lessons also supply metadata for cards saved before this upgrade.
    if (!grammar && practice.study != null) {
        val row = StudyRow(practice.id, Json.encodeToString(practice.study))
        if (insert(row) == -1L) require(study(practice.id) == row.payload) { "Conflicting study data" }
    }
}

internal fun Practice.checkSource(source: Source) {
    require(source.practiceId == id && source.line in lines.indices)
    val line = lines[source.line]
    val usage = source.usage
    if (usage in line.expressions) return
    with(usage) {
        require(sense == "manual:$id:${source.line}:$start:$end")
        require(start >= 0 && start < end && end <= line.text.length)
        require(surface.isNotBlank() && line.text.substring(start, end) == surface)
        require(lemma == surface && meaning == line.translation && baseMeaning == null)
        require(!surface.first().isLowSurrogate() && !surface.last().isHighSurrogate())
    }
}
