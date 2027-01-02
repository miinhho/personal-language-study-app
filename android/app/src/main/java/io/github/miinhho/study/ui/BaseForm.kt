package io.github.miinhho.study.ui

import io.github.miinhho.study.textbook.grammarLessonId
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word

internal val Word.lemmaMeaning: String?
    get() = sources.firstNotNullOfOrNull { it.baseMeaning }

internal val Source.baseMeaning: String?
    get() = if (usage.sense.startsWith("manual:")) null
    else study?.baseMeaning?.ifBlank { null } ?: usage.baseMeaning

internal val Source.lemmaReading: String?
    get() = study?.lemmaReading?.ifBlank { null }

internal fun Usage.contextLabel(base: String?): String? = when {
    sense.startsWith("manual:") || meaning.isBlank() || meaning == base -> null
    surface == lemma -> meaning
    else -> "$surface · $meaning"
}

internal val Source.openLabel: String
    get() = if (grammarLessonId(practiceId) == null) "원문 보기" else "교재 보기"
