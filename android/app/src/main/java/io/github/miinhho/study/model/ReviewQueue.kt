package io.github.miinhho.study.model

// A fresh Room memory uses zero for "due immediately". It became
// reviewable at collection, so it mustn't jump ahead of overdue cards.
internal val Word.reviewAt: Long get() = maxOf(collectedAt, memory?.due ?: collectedAt)

/**
 * Pick once from the language's collection, so the same card and its memory
 * are shared by all folders. A missing folder must never widen the scope.
 * Freeze the cutoff during a session to exclude new arrivals and returning
 * ten-minute lapses, while dropping a card only after the grade is committed.
 */
fun StudyState.dueWords(folderId: String? = null, cutoff: Long = now): List<Word> =
    dueCards(folderId, cutoff).toList()

internal fun StudyState.dueCount(folderId: String? = null): Int = dueCards(folderId, now).count()

private fun StudyState.dueCards(folderId: String?, cutoff: Long): Sequence<Word> =
    folderCards(words, folderId).filter { it.lang == lang && it.reviewAt <= cutoff }

internal fun StudyState.inFolder(cards: List<Word>, folderId: String?): List<Word> =
    if (folderId == null) cards else folderCards(cards, folderId).toList()

private fun StudyState.folderCards(cards: List<Word>, folderId: String?): Sequence<Word> {
    if (folderId == null) return cards.asSequence()
    val members = folders.find { it.id == folderId }?.wordIds ?: return emptySequence()
    return cards.asSequence().filter { it.id in members }
}
