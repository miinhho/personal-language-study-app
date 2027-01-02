package io.github.miinhho.study.kanji

import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Ruby
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class KanjiTest {
    private val original = Source("station", 1, Usage(0, 2, "荷物", "荷物", "bag", "짐"))
    private val saved = Word("id", "ja", "荷", "kanji:荷", "짐 하", 1, "2026-12-20", listOf(original))

    @Test fun aLaterLookupAddsContextToOnlyTheCollectedCharacter() {
        val packing = Source("trip", 0, Usage(2, 5, "荷造り", "荷造り", "pack", "짐 싸기"))
        val line = Line(false, "もう荷造りは終わった？", "벌써 짐 다 쌌어?", listOf(packing.usage),
            ruby = listOf(Ruby(2, 4, "にづく"), Ruby(6, 7, "お")))
        val practice = Practice("trip", "ja", "여행 전날", "", "", 0, listOf(line))
        val words = relatedWords(listOf(saved), listOf(packing, packing, original), listOf(practice))
        assertEquals(setOf("荷"), words.keys)
        val examples = words.getValue("荷")
        assertEquals(listOf(packing, original), examples.map { it.source })
        assertEquals("にづくり", examples.first().reading)
        assertEquals(line, examples.first().line)
        assertEquals("", examples.last().reading)
        val entry = KanjiEntry(saved, CharacterInfo("荷", "짐 하", listOf("に"), listOf("カ")), examples)
        assertTrue(entry.matches("にづくり"))
        assertTrue(entry.matches("荷造"))
        assertTrue(entry.matches("カ"))
        assertFalse(entry.matches("飲"))
    }

    @Test fun irregularReadingBelongsToTheWholeWord() {
        val usage = Usage(0, 2, "今日", "今日", "today", "오늘")
        val line = Line(false, "今日", "오늘", listOf(usage), ruby = listOf(Ruby(0, 2, "きょう")))
        val practice = Practice("date", "ja", "", "", "", 0, listOf(line))
        assertEquals("きょう", Encounter(Source("date", 0, usage), practice).reading)
    }

    @Test fun aPartialSelectionNeverInheritsTheReadingOfTheCompound() {
        val line = Line(false, "荷物", "짐", listOf(original.usage), ruby = listOf(Ruby(0, 2, "にもつ")))
        val practice = Practice("station", "ja", "", "", "", 0, listOf(line))
        val partial = original.copy(line = 0, usage = original.usage.copy(surface = "荷", end = 1))
        assertEquals("", Encounter(partial, practice).reading)
    }

    @Test fun uniqueGlyphsKeepOrderAcrossSurrogatePairsAndSkipIterationMarks() {
        assertEquals(listOf("𠮷", "荷", "物"), glyphs("𠮷・荷物々・𠮷かな").toList())
    }
}
