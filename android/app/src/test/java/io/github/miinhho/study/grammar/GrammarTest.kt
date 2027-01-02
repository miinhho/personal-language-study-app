package io.github.miinhho.study.grammar

import io.github.miinhho.study.textbook.toggleLesson
import io.github.miinhho.study.textbook.grammarLessonId
import io.github.miinhho.study.textbook.grammarPractice
import io.github.miinhho.study.textbook.lessons
import io.github.miinhho.study.textbook.Lesson
import io.github.miinhho.study.textbook.Chapter
import io.github.miinhho.study.textbook.Textbook
import io.github.miinhho.study.expression.tapSource
import io.github.miinhho.study.model.Settings
import java.security.MessageDigest
import kotlinx.serialization.json.Json
import org.junit.Assert.*
import org.junit.Test

class GrammarTest {
    @Test
    fun everyPublishedIdStillResolvesToItsOriginalSourcePayload() {
        // Append new editions here. Existing IDs are stored in Room and in PC backups.
        val published = mapOf(
            "grammar_topic_v1" to "93d6f0311eb50f543fff12cdd147127f27d9a1e9685527d8b4e998e30fd8c179",
            "grammar_question_v1" to "576d4725eec2979c633f4adc80d83e35da9d282e91d1927cf7627d228106fbba",
            "grammar_link_v1" to "6fd71df75c5b40a97f32c178f679414a381f42fa2f4b11cd4b3ce9d19df4cd59",
            "grammar_exist_v1" to "225ec30f785fe4fdf9114ed1d054eac77818d303474c97938d2cb1ba521d5783",
            "grammar_adjective_v1" to "9d4d7b33ea066819eda2b3534a36241d35d4a2b42719b6e36513fa00f24adc78",
            "grammar_adjectiveneg_v1" to "582a2c9460f970386ae0f4cec8e2562c63432dff06113ed9eee72c51ca5a78a1",
            "grammar_groups_v1" to "915064652f62aba4dd06c30cef1865b7a9a923069f3de3a379644de9e8282bf0",
            "grammar_masu_v1" to "172c1fb01a7764c2c4510e882bf791de49349a9e7cc646ec713192bc32cbc7e1",
            "grammar_place_v1" to "3ed192faef2f3e3a859fd1e26c1a7e266f6ed152452343971947b7ca00cbfda2",
            "grammar_politepast_v1" to "75bc2f8b37586708c4fe03d74a8cd68e714796a8ad0352e32e92275a7fee9e61",
            "grammar_te_v1" to "35885c2492c94279cabe209cb8d2242b6330a1326e56cde6262a123d0b3fa739",
            "grammar_ta_v1" to "1a53e118e90ee86e43dac4e1144a909d1993d1b05e5215bd32c45ff198b63448",
            "grammar_nai_v1" to "d789d8b457cec63ca8f979792c1f99e3abb17c028b3bd3ba40154ff55e8e01cb",
            "grammar_wish_v1" to "996035ada3e34b87c53c3b1caa4180b4782f2e2ca2094f71741e069675f7ea8f",
            "grammar_request_v1" to "7e80868ebcdc754a20a00f06e140987ed0840493201c7a67a9a645855275e5f0",
            "grammar_permission_v1" to "34c1b1baf4a7e89f8f4b673fa94cd4427866a1f07b75d5fc3faaee19c2336601",
            "grammar_ongoing_v1" to "c75f8bc3fb38874b97b2e424af4d34e229a2fbd6d7cc89f34501c0e67e724303",
            "grammar_duty_v1" to "bd459a306a6129a58154823a309b0ef6bc0476f715a448fe79487aff69014589",
            "grammar_before_v1" to "b59aae5c4151ebbb06cd18e45513c1da4c0156d11a81b8e7bac7ade39ba9395d",
            "grammar_experience_v1" to "41afece47f823ec6a0b472a7ba204d2efea0b0c0529872a8d7babc71c9fe43c4",
            "grammar_while_v1" to "06aa26b3249b4e19c6db0fbdcc6fd44ff3826a7422b1fa0ee186ca88e7b39887",
            "grammar_plan_v1" to "33a484a0f5467ad18bd45f359bfa568f8f56b2415986fbe2977d39d9d878f008",
            "grammar_modify_v1" to "aebb18d6c239c9d705d7f9dbeef8ae43ea22f41bf36f71ac92257da18cfb5552",
            "grammar_reason_v1" to "ecd7ed3cf11f76f88966a8b2fa6d951bb1dbb1757801941af146348d20b606f7",
            "grammar_condition_v1" to "b72da9a6be13f3e371618320879d6effef9ae940446aaa7afe09070ae2761c5f",
            "grammar_thought_v1" to "0737c20c7f581e53ea6d33ead40d14b3b14d8cc01d51125d7590f4753243cdff",
        )
        for ((id, expected) in published) {
            val source = requireNotNull(grammarPractice(id)) { "Missing published grammar source $id" }
            val payload = Json.encodeToString(source).toByteArray()
            val actual = MessageDigest.getInstance("SHA-256").digest(payload).joinToString("") { "%02x".format(it) }
            assertEquals("Changed published grammar source $id", expected, actual)
        }
    }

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
