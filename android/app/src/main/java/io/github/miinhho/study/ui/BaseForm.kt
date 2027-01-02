package io.github.miinhho.study.ui

import io.github.miinhho.study.textbook.grammarLessonId
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Ruby
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.model.rubyFor

internal val Word.lemmaMeaning: String?
    get() = sources.firstNotNullOfOrNull { it.baseMeaning }

internal val Source.baseMeaning: String?
    get() = if (usage.sense.startsWith("manual:")) null
    else study?.baseMeaning?.ifBlank { null } ?: usage.baseMeaning

internal fun Source.lemmaReading(line: Line?): String? {
    val supplied = study?.lemmaReading?.ifBlank { null }
    if (supplied != null) return supplied
    val ruby = line?.lemmaRuby(usage).orEmpty()
    return if (ruby.isEmpty()) null else GroupWrap(usage.lemma, ruby).pronunciation()
}

// Even when the spelling matches the headword, a translation can be specific to the sentence.
internal fun Usage.contextLabel(base: String?): String? = when {
    sense.startsWith("manual:") || (surface == lemma && meaning == base) -> null
    meaning.isBlank() -> surface
    surface == lemma -> "문맥 뜻 · $meaning"
    else -> "$surface · $meaning"
}

// Identical kanji can change reading between forms, e.g. 来て and 来る.
internal fun Line.lemmaRuby(use: Usage): List<Ruby> =
    if (use.lemma == use.surface) rubyFor(use) else emptyList()

internal val Source.openLabel: String
    get() = if (grammarLessonId(practiceId) == null) "원문 보기" else "교재 보기"
