package io.github.miinhho.study.arrange

import io.github.miinhho.study.expression.rangeSource
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Piece
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Study
import io.github.miinhho.study.model.StudyItem
import io.github.miinhho.study.model.StudyLine
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.validate
import org.junit.Assert.*
import org.junit.Test

class ArrangementTest {
    private val word = Usage(4, 7, "get", "get", "get", "얻다")
    private val line = Line(true, "You get a break.", "쉬어도 돼.", listOf(word))
    private val prior = Line(false, "Done?", "끝났어?", emptyList())
    private val practice = Practice("rest", "en", "휴식", "업무", "일을 마친다", 1, listOf(prior, line))
    private val source = practice.source(1, word)

    private fun annotated(vararg spans: Piece): Practice {
        val item = StudyItem(word.start, word.end, word.sense)
        return practice.copy(study = Study(listOf(
            StudyLine(emptyList(), emptyList(), emptyList()),
            StudyLine(listOf(item), emptyList(), emptyList(), spans.toList()),
        )))
    }

    @Test fun usesOnlyDeliveredBoundariesIncludingLargerGroups() {
        assertNull(practice.sentence(source))
        assertNull(annotated().sentence(source))
        val updated = annotated(Piece(0, 7), Piece(8, 15))
        updated.validate()
        val question = requireNotNull(updated.sentence(source))
        assertEquals(listOf("You get", "a break"), question.pieces)
        assertEquals(prior, question.previous)
        assertEquals(line, question.line)
        assertEquals(question.pieces, updated.sentence(requireNotNull(updated.rangeSource(1, 0, 7)))?.pieces)
        assertNull(updated.sentence(requireNotNull(updated.rangeSource(1, 4, 9))))
        assertNull(updated.sentence(source.copy(line = 0)))
    }

    @Test fun invalidOrIncompleteSpansCannotCreateAQuestion() {
        for (spans in listOf(
            listOf(Piece(0, 6), Piece(6, 15)),
            listOf(Piece(0, 7), Piece(6, 15)),
            listOf(Piece(0, 7), Piece(10, 15)),
            listOf(Piece(0, 7), Piece(8, 17)),
        )) {
            assertThrows(IllegalArgumentException::class.java) { annotated(*spans.toTypedArray()).validate() }
        }
    }

    @Test fun repeatedPiecesRemainInterchangeable() {
        val question = Sentence(source, "반복", null, line, listOf("go", "go", "now"))
        assertTrue(question.matchesOriginal(listOf(1, 0, 2)))
        assertFalse(question.matchesOriginal(question.shuffle()))
    }
}
