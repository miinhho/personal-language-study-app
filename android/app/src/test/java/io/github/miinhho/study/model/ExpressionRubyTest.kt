package io.github.miinhho.study.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class ExpressionRubyTest {
    private fun Line.at(start: Int, surface: String) =
        rubyFor(Usage(start, start + surface.length, surface, surface, "", ""))

    @Test
    fun alignedReadingsKeepAdjacentWordsAndRepeatedOccurrencesDistinct() {
        val spans = listOf(Ruby(0, 2, "にんき"), Ruby(2, 3, "てん"), Ruby(6, 8, "ひとけ"))
        val line = Line(
            false, "人気店なのに人気がない。", "인기 가게인데 인적이 없네.", emptyList(),
            "にんきてんなのにひとけがない。", ruby = spans,
        )
        line.validateRuby()
        assertEquals(spans.take(2), line.at(0, "人気店"))
        assertEquals(listOf(Ruby(0, 2, "にんき")), line.at(0, "人気"))
        assertEquals(listOf(Ruby(0, 2, "ひとけ")), line.at(6, "人気"))
        assertEquals(emptyList<Ruby>(), line.at(1, "気店"))
        assertEquals(emptyList<Ruby>(), line.at(2, "店なのに人"))
    }

    @Test
    fun alignmentCoversOnlyBasesAndPreservesEveryOtherLiteral() {
        val spans = listOf(Ruby(0, 2, "よし"), Ruby(3, 5, "きゅーあーる"))
        val line = Line(true, "𠮷のQRコード？", "", emptyList(), "よしのきゅーあーるコード？", ruby = spans)
        line.validateRuby()
        for (label in listOf("", "ー", "ヨシ", "よ し", "吉")) {
            assertThrows(IllegalArgumentException::class.java) {
                line.copy(
                    reading = label + line.reading.drop(2),
                    ruby = listOf(spans.first().copy(kana = label), spans.last()),
                ).validateRuby()
            }
        }
        for (end in listOf(0, 1, 3, line.text.length + 1)) {
            assertThrows(IllegalArgumentException::class.java) {
                line.copy(ruby = listOf(spans.first().copy(end = end), spans.last())).validateRuby()
            }
        }
        assertThrows(IllegalArgumentException::class.java) {
            line.copy(reading = line.reading.replace("コード", "こーど")).validateRuby()
        }
        for (base in "駅々〇1２AzＡｚ%％℃¥￥") {
            assertThrows(IllegalArgumentException::class.java) {
                line.copy(text = "$base", reading = "$base", ruby = emptyList()).validateRuby()
            }
        }
    }

    @Test
    fun dictionaryAndPhraseBoundariesCannotSplitARubySpan() {
        val spans = listOf(Ruby(0, 2, "きょう"))
        val day = Usage(1, 2, "日", "日", "day", "날")
        val line = Line(true, "今日も", "오늘도", listOf(day), "きょうも", ruby = spans)
        assertThrows(IllegalArgumentException::class.java) { line.validateRuby() }
        val chunk = Usage(0, 1, "今", "今", "chunk:days:0:0:1", "지금")
        assertThrows(IllegalArgumentException::class.java) {
            line.copy(uses = emptyList(), chunks = listOf(chunk)).validateRuby()
        }
    }

    @Test
    fun wordAndOverlappingPhraseHaveTheirOwnOffsetsAndKeepOkurigana() {
        val line = Line(
            true, "🚆 荷物を預ける？", "", emptyList(), "🚆 にもつをあずける？",
            ruby = listOf(Ruby(3, 5, "にもつ"), Ruby(6, 7, "あず")),
        )
        line.validateRuby()
        assertEquals(listOf(Ruby(0, 1, "あず")), line.at(6, "預ける"))
        assertEquals(listOf(Ruby(0, 2, "にもつ"), Ruby(3, 4, "あず")), line.at(3, "荷物を預ける"))
        assertEquals(emptyList<Ruby>(), line.at(3, "荷"))
        assertEquals(emptyList<Ruby>(), line.at(4, "物を預ける"))
    }

    @Test
    fun sentenceReadingAloneCannotSupplyWordHints() {
        val line = Line(false, "空の色", "", emptyList(), "そらのいろ")
        assertEquals(emptyList<Ruby>(), line.at(0, "空"))
        assertEquals(emptyList<Ruby>(), line.at(0, "空の色"))
        assertEquals(emptyList<Ruby>(), line.copy(reading = "そらののいろ").at(2, "色"))
    }
}
