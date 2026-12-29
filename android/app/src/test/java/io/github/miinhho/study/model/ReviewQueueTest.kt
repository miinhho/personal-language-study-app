package io.github.miinhho.study.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class ReviewQueueTest {
    private val shared = Word("a", "en", "go", "move", "가다", 1, "1970-01-01", emptyList())
    private val initial = StudyState(
        words = listOf(shared, shared.copy(id = "b"), shared.copy(id = "c", lang = "ja")),
        folders = listOf(Folder("1", "Travel", setOf("a")), Folder("2", "Work", setOf("a"))),
        now = 2L,
    )

    @Test
    fun sharedWordAppearsOnceAndOneGradeUpdatesBothFolders() {
        assertEquals(2, initial.dueCount())
        assertEquals(1, initial.dueCount("1"))
        assertEquals(0, initial.dueCount("deleted"))
        assertEquals(listOf("a", "b"), initial.dueWords().map { it.id })
        assertEquals(listOf(shared), initial.dueWords("1"))
        assertEquals(listOf(shared), initial.dueWords("2"))
        assertTrue(initial.dueWords("deleted").isEmpty())
        val again = Fsrs.grade(Memory("a"), 1, initial.now)
        val graded = initial.copy(
            words = listOf(shared.copy(memory = again), shared.copy(id = "new", collectedAt = 3L)),
            now = again.due - 1,
        )
        assertEquals(0, graded.dueCount("1"))
        assertTrue(graded.dueWords("1").isEmpty())
        assertTrue(graded.dueWords("2").isEmpty())
        val later = graded.copy(now = again.due)
        assertTrue(later.dueWords(cutoff = initial.now).isEmpty())
        assertEquals(setOf("new", "a"), later.dueWords().map { it.id }.toSet())
    }
}
