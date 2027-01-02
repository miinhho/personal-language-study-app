package io.github.miinhho.study.ui

import io.github.miinhho.study.grammar.grammarLessonId
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Ruby
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.model.rubyFor

internal val Usage.lemmaMeaning: String?
    get() = if (sense.startsWith("manual:")) null
    else baseMeaning?.takeIf { it.isNotBlank() } ?: meaning.takeIf { lemma == surface && it.isNotBlank() }

internal val Word.lemmaMeaning: String?
    get() {
        if (sense.startsWith("manual:")) return null
        val explicit = sources.firstNotNullOfOrNull { it.usage.baseMeaning?.takeIf(String::isNotBlank) }
        return explicit ?: original?.usage?.lemmaMeaning ?: meaning.takeIf { original == null }
    }

internal val Usage.contextLabel: String
    get() = if (meaning.isBlank()) surface else "$surface · $meaning"

// Identical kanji can change reading between forms, e.g. 来て and 来る.
internal fun Line.lemmaRuby(use: Usage): List<Ruby> =
    if (use.lemma == use.surface) rubyFor(use) else emptyList()

internal val Source.openLabel: String
    get() = if (grammarLessonId(practiceId) == null) "원문 보기" else "교재 보기"
