package io.github.miinhho.study

/**
 * Pick once from the language's collection, so the same card and its memory
 * are shared by all folders. A missing folder must never widen the scope.
 * Freeze the cutoff during a session to exclude new arrivals and returning
 * ten-minute lapses, while dropping a card only after the grade is committed.
 */
fun StudyState.dueWords(folderId: String? = null, cutoff: Long = now): List<Word> {
    return inFolder(words, folderId).filter {
        it.lang == lang && it.collectedAt <= cutoff && (it.memory?.due ?: 0L) <= cutoff
    }
}

internal fun StudyState.inFolder(cards: List<Word>, folderId: String?): List<Word> {
    if (folderId == null) return cards
    val members = folders.find { it.id == folderId }?.wordIds ?: return emptyList()
    return cards.filter { it.id in members }
}
