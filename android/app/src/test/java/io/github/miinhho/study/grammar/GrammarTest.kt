package io.github.miinhho.study.grammar

import io.github.miinhho.study.chat.tapSource
import io.github.miinhho.study.model.Settings
import kotlinx.serialization.json.Json
import org.junit.Assert.*
import org.junit.Test

class GrammarTest {
    @Test
    fun bundledCourseCanBeSearchedAndReadWithoutDialogues() {
        val item = lessons.single { it.matches("〜てもいいですか") }
        assertTrue(item.matches("허락"))
        assertTrue(item.matches("창문"))
        assertTrue(item.matches("しゃしん"))
        assertEquals("〜てください", lessons[lessons.indexOf(item) - 1].lesson.title)
        assertEquals("〜ています", lessons[lessons.indexOf(item) + 1].lesson.title)
        val id = item.lesson.id
        val state = Settings(grammarLast = id).toggleLesson(id)
        val reopened = Json.decodeFromString<Settings>(Json.encodeToString(state))
        assertEquals(id, reopened.grammarLast)
        assertEquals(setOf(id), reopened.grammarFavorites)
        assertTrue(reopened.toggleLesson(id).grammarFavorites.isEmpty())
        assertNull(grammarLessonId("unrelated"))
        assertNull(grammarLessonId("grammar_permission_v2"))
    }

    @Test
    fun publishedExamplesPreserveTheirSourceRanges() {
        for (entry in lessons) {
            val lesson = entry.lesson
            val practice = requireNotNull(grammarPractice(lesson.id))
            assertEquals(lesson.id, grammarLessonId(practice.id))
            practice.lines.forEachIndexed { i, line ->
                assertEquals(lesson.emphasis[i], line.text.substring(lesson.highlight(i)))
                line.uses.forEach { usage ->
                    val source = requireNotNull(practice.tapSource(i, usage.start))
                    assertEquals(usage, source.usage)
                    assertEquals(practice.id, source.practiceId)
                    assertEquals(i, source.line)
                }
            }
        }
    }

    @Test
    fun duplicateIdsAndBrokenHighlightsAreRejected() {
        val lesson = lessons.first().lesson
        fun validate(vararg content: Lesson) {
            Textbook(listOf(Chapter("소개", content.toList()))).checked()
        }
        validate(lesson)
        assertThrows(IllegalArgumentException::class.java) { validate(lesson, lesson) }
        assertThrows(IllegalArgumentException::class.java) {
            validate(lesson.copy(emphasis = listOf("不存在", lesson.emphasis.last())))
        }
    }
}
