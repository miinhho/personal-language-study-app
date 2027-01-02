package io.github.miinhho.study.kanji

import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Ruby
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.StudyItem
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class KanjiTest {
    private val original = Source("station", 1, Usage(0, 2, "荷物", "荷物", "bag", "짐"),
        StudyItem(0, 2, "bag", glyphs = listOf("荷", "物")))
    private val saved = Word("id", "ja", "荷", "kanji:荷", "짐 하", 1, "2026-12-20", listOf(original))

    @Test fun aLaterLookupAddsContextToOnlyTheCollectedCharacter() {
        val packing = Source("trip", 0, Usage(2, 5, "荷造り", "荷造り", "pack", "짐 싸기"),
            StudyItem(2, 5, "pack", reading = "にづくり", glyphs = listOf("荷")))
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
        val entry = KanjiEntry(saved, CharacterInfo("荷", "연 하", listOf("に"), listOf("カ"), listOf("はす")), examples)
        assertTrue(entry.matches("はす"))
        assertTrue(entry.matches("にづくり"))
        assertTrue(entry.matches("荷造"))
        assertTrue(entry.matches("カ"))
        assertFalse(entry.matches("飲"))
    }

    @Test fun repeatedLookupCollapsesOnlyAtTheSamePositionAndPreviewsShowOneWord() {
        val otherPractice = original.copy(practiceId = "hotel")
        val otherLine = original.copy(line = 0)
        val otherOffset = original.copy(usage = original.usage.copy(start = 3, end = 5))
        val repeated = otherPractice.copy(usage = original.usage.copy(sense = "luggage"))
        val recent = listOf(otherPractice, repeated, otherLine, otherOffset)
        val examples = relatedWords(listOf(saved), recent, emptyList()).getValue("荷")
        assertEquals(listOf(otherPractice, otherLine, otherOffset, original), examples.map { it.source })
        val entry = KanjiEntry(saved, CharacterInfo("荷", "짐 하", listOf("に"), listOf("カ")), examples)
        assertEquals(original, entry.previewWords.single().source)
    }

    @Test fun laterSentenceLookupDoesNotReplaceTheSavedWordAtTheSameOffsets() {
        val manual = original.copy(usage = original.usage.copy(sense = "manual:station:1:0:2", meaning = "짐이에요."))
        val examples = relatedWords(listOf(saved), listOf(manual), emptyList()).getValue("荷")
        assertEquals(original, examples.single().source)
    }

    @Test fun kanaSpellingLinksToItsKanjiHeadwordWithoutChangingTheSource() {
        val kana = Source("lesson", 0, Usage(2, 4, "とき", "時", "time", "때"),
            StudyItem(2, 4, "time", glyphs = listOf("時")))
        val line = Line(false, "そのとき", "그때", listOf(kana.usage))
        val practice = Practice("lesson", "ja", "", "", "", 0, listOf(line))
        val time = Word("time", "ja", "時", "kanji:時", "때 시", 1, "2026-12-20", listOf(kana))
        assertEquals(listOf("時"), kana.kanjiGlyphs())
        val example = relatedWords(listOf(time), listOf(kana), listOf(practice)).getValue("時").single()
        assertEquals(kana, example.source)
        assertEquals(line, example.line)
        assertEquals("とき", example.usage.surface)
    }

    @Test fun irregularReadingBelongsToTheWholeWord() {
        val usage = Usage(0, 2, "今日", "今日", "today", "오늘")
        val line = Line(false, "今日", "오늘", listOf(usage), ruby = listOf(Ruby(0, 2, "きょう")))
        val practice = Practice("date", "ja", "", "", "", 0, listOf(line))
        val source = Source("date", 0, usage)
        assertEquals("", Encounter(source, practice).reading)
        val annotated = source.copy(study = StudyItem(0, 2, "today", reading = "きょう"))
        assertEquals("きょう", Encounter(annotated, practice).reading)
    }

    @Test fun aPartialSelectionNeverInheritsTheReadingOfTheCompound() {
        val line = Line(false, "荷物", "짐", listOf(original.usage), ruby = listOf(Ruby(0, 2, "にもつ")))
        val practice = Practice("station", "ja", "", "", "", 0, listOf(line))
        val partial = original.copy(line = 0, usage = original.usage.copy(surface = "荷", end = 1))
        assertEquals("", Encounter(partial, practice).reading)
    }

    @Test fun aLaterSavedFormLinksTheWordOnceAndRetainsOtherEncounters() {
        val old = original.copy(practiceId = "legacy", study = null)
        val word = saved.copy(id = "word", lemma = "荷物", sense = "bag", meaning = "짐",
            sources = listOf(old, original, original.copy(line = 3)))
        val packing = Source("hotel", 0, Usage(0, 3, "荷造り", "荷造り", "pack", "짐 싸기"))
        val entry = KanjiEntry(saved, CharacterInfo("荷", "연 하", emptyList(), emptyList()),
            listOf(Encounter(original, null), Encounter(packing, null)))
        val legacyEntry = entry.copy(word = saved.copy(sources = listOf(original.copy(study = null))))
        val words = characterWords("荷", legacyEntry, listOf(word))
        assertEquals("word", words.saved.single().id)
        assertEquals(original.study, words.saved.single().study)
        assertEquals("hotel", words.encountered.single().source.practiceId)
        assertEquals("word", characterWords("荷", null, listOf(word)).saved.single().id)
        val legacyWord = word.copy(sources = listOf(original.copy(study = null)))
        assertEquals("word", characterWords("荷", entry, listOf(legacyWord)).saved.single().id)
        assertTrue(characterWords("席", null, listOf(word)).saved.isEmpty())
    }

    @Test fun missingStudyDataDoesNotInventLinksFromSpelling() {
        val other = original.copy(practiceId = "hotel", study = null)
        val old = saved.copy(sources = listOf(original.copy(study = null)))
        assertEquals(old.sources, relatedWords(listOf(old), listOf(other), emptyList()).getValue("荷").map { it.source })
    }
}
