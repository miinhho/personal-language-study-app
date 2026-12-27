package io.github.miinhho.study.review

import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.StudyState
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
        val state = StudyState("en", practices, progress)
        assertEquals(Source("recent", 1, usage), state.learnerExample(word, word.sources))
        assertEquals(Source("recent", 1, usage), state.copy(practices = practices.reversed()).learnerExample(word, word.sources))
        assertNull(state.learnerExample(word.copy(sense = "manual:original:0:0:4"), word.sources))
        assertNull(state.copy(lang = "ja").learnerExample(word, word.sources))
    }

    @Test
    fun originalAndPartnerOnlyExamplesDoNotOfferDuplicateLink() {
        val state = StudyState(
            "en", listOf(practice("original"), practice("partner", listOf(line.copy(mine = false)))),
            mapOf("original" to Progress("original", firstAt = 1L), "partner" to Progress("partner", firstAt = 2L)),
        )
        assertNull(state.learnerExample(word, word.sources))
    }

    @Test
    fun onlyVisibleLinkedLinesAreExcludedEvenInTheSamePractice() {
        val state = StudyState(
            "en", listOf(practice("original", listOf(line.copy(mine = false), line, line))),
            mapOf("original" to Progress("original", firstAt = 1L)),
        )
        assertEquals(Source("original", 1, usage), state.learnerExample(word, word.sources))
        val additional = Source("original", 1, usage)
        assertEquals(additional, state.learnerExample(word, listOf(original)))
        assertEquals(Source("original", 2, usage), state.learnerExample(word, listOf(original, additional)))
    }
}
