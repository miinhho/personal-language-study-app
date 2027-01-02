package io.github.miinhho.study.review

import io.github.miinhho.study.textbook.lessons
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.ReviewScheduler
import io.github.miinhho.study.ui.openLabel
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.model.learnerExample
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ReviewExamplesTest {
    private val usage = Usage(0, 4, "wait", "wait", "pause", "기다리다")
    private val line = Line(true, "Wait here.", "여기서 기다려.", listOf(usage))
    private fun practice(id: String, lines: List<Line> = listOf(line)) =
        Practice(id, "en", "기다리기", "일상", "기다린다", 1L, lines)
    private val original = Source("original", 0, usage)
    private val word = Word("w", "en", "wait", "pause", "기다리다", 1L, "1970-01-01", listOf(original))

    @Test
    fun goodShowsScheduledMinutesThenDays() {
        val now = 100L
        val first = ReviewScheduler.grade(Memory(word.id), 3, now)
        assertEquals(now + 600_000L, first.due)
        assertEquals("10분", intervals(word, now)[2])
        val next = ReviewScheduler.grade(first, 3, now + 1)
        val days = (next.due - now - 1) / 86_400_000L
        assertEquals("${days}일", intervals(word.copy(memory = first), now + 1)[2])
    }

    @Test
    fun relearningShowsBothShortIntervals() {
        val review = ReviewScheduler.grade(Memory(word.id), 4, 100L)
        val forgotten = ReviewScheduler.grade(review, 1, review.due)
        assertEquals(listOf("10분", "15분"), intervals(word.copy(memory = forgotten), review.due).take(2))
    }

    @Test
    fun sourceLabelTracksTheDestinationEvenIfALessonIsUnavailable() {
        val lesson = original.copy(practiceId = lessons.first().lesson.id)
        assertEquals("교재 보기", lesson.openLabel)
        assertEquals("원문 보기", original.openLabel)
        assertEquals("원문 보기", original.copy(practiceId = "grammar_missing_v1").openLabel)
    }

    @Test
    fun findsMostRecentlyOpenedDifferentLearnerLineWithExactSense() {
        val practices = listOf(
            practice("original"), practice("old"),
            practice("recent", listOf(line.copy(mine = false), line)),
            practice("sameTime"), practice("unopened"), practice("partner", listOf(line.copy(mine = false))),
            practice("otherSense", listOf(line.copy(uses = listOf(usage.copy(sense = "expect"))))),
            practice("otherLang").copy(lang = "ja"),
        )
        val progress = practices.filter { it.id != "unopened" }.associate {
            it.id to Progress(it.id, firstAt = 1L, lastAt = when (it.id) {
                "old" -> 2L
                "recent", "sameTime" -> 3L
                else -> 10L
            })
        }
        assertEquals(Source("recent", 1, usage), learnerExample("en", practices, progress, word, word.sources))
        assertEquals(Source("recent", 1, usage), learnerExample("en", practices.reversed(), progress, word, word.sources))
        assertNull(learnerExample("en", practices, progress, word.copy(sense = "manual:original:0:0:4"), word.sources))
        assertNull(learnerExample("ja", practices, progress, word, word.sources))
    }

    @Test
    fun originalAndPartnerOnlyExamplesDoNotOfferDuplicateLink() {
        val practices = listOf(practice("original"), practice("partner", listOf(line.copy(mine = false))))
        val progress = mapOf("original" to Progress("original", firstAt = 1L), "partner" to Progress("partner", firstAt = 2L))
        assertNull(learnerExample("en", practices, progress, word, word.sources))
    }

    @Test
    fun onlyVisibleLinkedLinesAreExcludedEvenInTheSamePractice() {
        val practices = listOf(practice("original", listOf(line.copy(mine = false), line, line)))
        val progress = mapOf("original" to Progress("original", firstAt = 1L))
        assertEquals(Source("original", 1, usage), learnerExample("en", practices, progress, word, word.sources))
        val additional = Source("original", 1, usage)
        assertEquals(additional, learnerExample("en", practices, progress, word, listOf(original)))
        assertEquals(Source("original", 2, usage), learnerExample("en", practices, progress, word, listOf(original, additional)))
    }
}
