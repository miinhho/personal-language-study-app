package io.github.miinhho.study.model

import org.junit.Assert.assertEquals
import org.junit.Test

class ExpressionRubyTest {
    private fun Line.at(start: Int, surface: String) =
        rubyFor(Usage(start, start + surface.length, surface, surface, "", ""))

    @Test
    fun repeatedSpellingUsesTheSelectedOccurrence() {
        val line = Line(false, "人気の店も人気がない。", "", emptyList(), "にんきのみせもひとけがない。")
        assertEquals(listOf(Ruby(0, 2, "にんき")), line.at(0, "人気"))
        assertEquals(listOf(Ruby(0, 2, "ひとけ")), line.at(5, "人気"))
        assertEquals(emptyList<Ruby>(), line.at(3, "人気"))
    }

    @Test
    fun wordAndOverlappingPhraseHaveTheirOwnOffsetsAndKeepOkurigana() {
        val line = Line(true, "🚆 荷物を預ける？", "", emptyList(), "ニモツをアズける？")
        assertEquals(listOf(Ruby(0, 1, "あず")), line.at(6, "預ける"))
        assertEquals(listOf(Ruby(0, 2, "にもつ"), Ruby(3, 4, "あず")), line.at(3, "荷物を預ける"))
        assertEquals(emptyList<Ruby>(), line.at(3, "荷"))
        assertEquals(emptyList<Ruby>(), line.at(4, "物を預ける"))
    }

    @Test
    fun phoneticParticlesDoNotStealSoundsFromTheNextWord() {
        val line = Line(true, "駅は初めてです。", "", emptyList(), "えきわはじめてです。")
        assertEquals(emptyList<Ruby>(), line.at(0, "駅"))
        assertEquals(emptyList<Ruby>(), line.at(2, "初めて"))
        val clear = Line(true, "本は半額です。", "", emptyList(), "ほんわはんがくです。")
        assertEquals(listOf(Ruby(0, 1, "ほん")), clear.at(0, "本"))
        val written = Line(true, "方法を教えて", "", emptyList(), "ほうほうをおしえて")
        assertEquals(listOf(Ruby(0, 1, "おし")), written.at(3, "教えて"))
        val phonetic = Line(true, "本を買う", "", emptyList(), "ほんおかう")
        assertEquals(listOf(Ruby(0, 1, "か")), phonetic.at(2, "買う"))
    }

    @Test
    fun abbreviationsAndUnitsDoNotDonateTheirReadingToAdjacentNumbersOrKanji() {
        val line = Line(true, "JRの駅で待つ。", "", emptyList(), "じぇいあーるのえきでまつ。")
        assertEquals(listOf(Ruby(0, 1, "ま")), line.at(5, "待つ"))
        assertEquals(emptyList<Ruby>(), Line(true, "20℃です。", "", emptyList(), "にじゅうどです。").at(0, "20"))
        assertEquals(emptyList<Ruby>(), Line(true, "10％です。", "", emptyList(), "じゅっぱーせんとです。").at(0, "10"))
    }

    @Test
    fun missingReadingOrUncertainBoundaryDoesNotProduceAHint() {
        val line = Line(false, "空の色", "", emptyList())
        assertEquals(emptyList<Ruby>(), line.at(0, "空"))
        assertEquals(emptyList<Ruby>(), line.copy(reading = "そらののいろ").at(2, "色"))
        assertEquals(emptyList<Ruby>(), line.copy(reading = "そらのいろ").at(1, "の"))
    }
}
