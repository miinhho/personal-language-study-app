package io.github.miinhho.study.model

// An example is useful for production only when the learner owns the line.
// Keep the original source link separate and prefer a recently opened dialogue.
internal fun learnerExample(
    lang: String,
    practices: List<Practice>,
    progress: Map<String, Progress>,
    word: Word,
    linked: Collection<Source>,
): Source? {
    if (word.lang != lang) return null
    val linkedLines = linked.mapTo(mutableSetOf()) { it.practiceId to it.line }
    fun matches(usage: Usage) = usage.lemma == word.lemma && usage.sense == word.sense
    var best: Source? = null
    var latest = Long.MIN_VALUE
    for (practice in practices) {
        if (practice.lang != lang) continue
        val opened = progress[practice.id] ?: continue
        val first = opened.firstAt ?: continue
        val at = opened.lastAt ?: first
        if (at < latest || (at == latest && best != null && practice.id >= best.practiceId)) continue
        for ((index, line) in practice.lines.withIndex()) {
            if (!line.mine || (practice.id to index) in linkedLines) continue
            // A contextual card may have collected occurrences whose range IDs
            // differ from the first one. Use only explicitly linked examples.
            best = if (word.isManual || word.sense.startsWith("chunk:")) {
                word.sources.firstOrNull { it.practiceId == practice.id && it.line == index } ?: continue
            } else {
                Source(practice.id, index, line.uses.firstOrNull(::matches) ?: continue)
            }
            latest = at
            break
        }
    }
    return best
}
