package io.github.miinhho.study

/**
 * Pick once from the language's collection, so the same card and its memory
 * are shared by all folders. A missing folder must never widen the scope.
 * Freeze the cutoff during a session to exclude new arrivals and returning
 * ten-minute lapses, while dropping a card only after the grade is committed.
 */
fun StudyState.dueWords(folderId: String? = null, cutoff: Long = now): List<Word> {
    val members = if (folderId == null) null else folders.find { it.id == folderId }?.wordIds ?: return emptyList()
    return words.filter {
        it.lang == lang && (members == null || it.id in members) &&
            it.collectedAt <= cutoff && (it.memory?.due ?: 0L) <= cutoff
    }.sortedBy { it.memory?.due ?: it.collectedAt }
}
