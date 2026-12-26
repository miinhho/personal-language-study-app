package io.github.miinhho.study.model

// An example is useful for production only when the learner owns the line.
// Keep the original source link separate and prefer a recently opened dialogue.
internal fun StudyState.learnerExample(word: Word, linked: Collection<Source>): Source? {
    if (word.lang != lang) return null
    val linkedLines = linked.mapTo(mutableSetOf()) { it.practiceId to it.line }
    return practices.asSequence()
        .filter { it.lang == word.lang && progress[it.id]?.firstAt != null }
        .sortedWith(
            compareByDescending<Practice> { progress[it.id]?.lastAt ?: progress[it.id]?.firstAt }
                .thenBy { it.id },
        )
        .mapNotNull { practice ->
            practice.lines.withIndex().firstNotNullOfOrNull { (index, line) ->
                if (!line.mine || (practice.id to index) in linkedLines) null else line.expressions.firstOrNull { it.lemma == word.lemma && it.sense == word.sense }
                    ?.let { Source(practice.id, index, it) }
            }
        }
        .firstOrNull()
}
