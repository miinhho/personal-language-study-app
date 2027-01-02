package io.github.miinhho.study.arrange

import io.github.miinhho.study.expression.rangeSource
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Piece
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Ruby
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Study
import io.github.miinhho.study.model.StudyItem
import io.github.miinhho.study.model.StudyLine
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.validate
import java.io.File
import kotlinx.serialization.json.Json
import org.junit.Assert.*
import org.junit.Test

class ArrangementTest {
    private val word = Usage(4, 7, "get", "get", "get", "얻다")
    private val line = Line(true, "You get a break.", "쉬어도 돼.", listOf(word))
    private val prior = Line(false, "Done?", "끝났어?", emptyList())
    private val practice = Practice("rest", "en", "휴식", "업무", "일을 마친다", 1, listOf(prior, line))
    private val source = practice.source(1, word)

    private fun annotated(vararg spans: Piece): Practice {
        val item = StudyItem(word.start, word.end, word.sense, "얻다")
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

    private fun Practice.withPieces(index: Int, vararg tiles: Piece): Practice =
        copy(study = Study(lines.mapIndexed { i, line ->
            StudyLine(
                line.uses.map { StudyItem(it.start, it.end, it.sense, it.meaning) },
                line.chunks.map { StudyItem(it.start, it.end, it.sense) },
                emptyList(),
                if (i == index) tiles.toList() else emptyList(),
            )
        }))

    private fun sample(name: String) =
        Json.decodeFromString<Practice>(File("../../contracts/$name.json").readText())

    @Test fun nestedPhrasesKeepTheSavedExpressionAndTheActualSpeaker() {
        val practice = sample("practice").withPieces(0, Piece(3, 9), Piece(10, 17))
        practice.validate()
        val source = Source(practice.id, 0, practice.lines.first().uses.single())
        val question = requireNotNull(practice.sentence(source))
        assertEquals(listOf("Can we", "make it"), question.pieces)
        assertEquals("🚆 Can we make it?", question.line.text)
        assertNull(question.previous)
        assertFalse(question.line.mine)
        val whole = practice.lines.first().chunks.first()
        assertNull(practice.sentence(practice.source(0, whole)))
        assertNull(practice.sentence(source.copy(line = 1)))
    }

    @Test fun unmarkedTextStaysTogetherAndPunctuationAloneCannotMakeAQuestion() {
        val practice = sample("practice-ja").withPieces(1, Piece(0, 3), Piece(3, 7))
        fun source(i: Int) = Source(practice.id, i, practice.lines[i].uses.single())
        assertNull(practice.sentence(source(0)))
        val question = requireNotNull(practice.sentence(source(1)))
        assertEquals(listOf("急いで", "行こう。"), question.pieces)
        assertEquals(practice.lines.first(), question.previous)
        assertEquals("急いで", question.source.usage.surface)
    }

    @Test fun manualAndChunkSelectionsCannotSplitReadingsOrDictionaryWords() {
        val practice = sample("practice-ja-v2").withPieces(0, Piece(3, 6), Piece(6, 8))
        val chunk = Source(practice.id, 0, practice.lines.first().chunks.single())
        assertEquals(listOf("今送る", "ね。"), practice.sentence(chunk)?.pieces)
        assertNull(practice.sentence(requireNotNull(practice.rangeSource(0, 4, 5))))
        val line = Line(true, "𠮷野に着いた。", "요시노에 도착했어.",
            listOf(Usage(0, 3, "𠮷野", "𠮷野", "place", "요시노")),
            ruby = listOf(Ruby(0, 3, "よしの"), Ruby(4, 5, "つ")))
        val manual = practice.copy(lines = listOf(line)).withPieces(0, Piece(0, 3), Piece(3, 8))
        assertNull(manual.sentence(requireNotNull(manual.rangeSource(0, 0, 2))))
        assertEquals(listOf("𠮷野", "に着いた。"),
            manual.sentence(requireNotNull(manual.rangeSource(0, 0, 3)))?.pieces)
    }

    @Test fun manualRangesDoNotIntroduceNewBoundaries() {
        val practice = sample("practice")
        val middle = requireNotNull(practice.rangeSource(1, 7, 10))
        assertEquals("urr", middle.usage.surface)
        assertNull(practice.sentence(middle))
        val line = Line(true, "We can do it.", "할 수 있어.", listOf(
            Usage(3, 6, "can", "can", "able", "할 수 있다"),
            Usage(7, 12, "do it", "do it", "act", "하다"),
        ))
        val annotated = practice.copy(lines = listOf(line)).withPieces(0, Piece(0, 2), Piece(3, 6), Piece(7, 12))
        val selection = requireNotNull(annotated.rangeSource(0, 3, 12))
        assertTrue(selection.usage.sense.startsWith("manual:"))
        assertEquals(listOf("We", "can do it"), annotated.sentence(selection)?.pieces)
        assertNull(annotated.sentence(requireNotNull(annotated.rangeSource(0, 1, 12))))
        assertNull(annotated.sentence(requireNotNull(annotated.rangeSource(0, 3, 10))))
    }

    @Test fun repeatedPiecesAreInterchangeableButNotAQuestionByThemselves() {
        val first = Usage(0, 2, "go", "go", "move", "가다")
        val second = first.copy(start = 3, end = 5)
        val line = Line(true, "go go now", "지금 가자", listOf(first, second))
        val practice = sample("practice").copy(lines = listOf(line))
            .withPieces(0, Piece(0, 2), Piece(3, 5), Piece(6, 9))
        val source = Source(practice.id, 0, second)
        val question = requireNotNull(practice.sentence(source))
        assertEquals(second, question.source.usage)
        assertTrue(question.matchesOriginal(listOf(1, 0, 2)))
        assertFalse(question.matchesOriginal(question.shuffle()))
        assertNull(practice.copy(lines = listOf(line.copy(text = "go go!")))
            .withPieces(0, Piece(0, 2), Piece(3, 5)).sentence(source))
    }
}
