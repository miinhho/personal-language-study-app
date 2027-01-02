package io.github.miinhho.study.books

import io.github.miinhho.study.ui.label

import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.ui.lemmaReading
import io.github.miinhho.study.model.StudyItem
import io.github.miinhho.study.ui.lemmaMeaning
import java.time.DayOfWeek
import java.time.LocalDate
import java.time.YearMonth
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class BookRecordsTest {
    private val original = Usage(7, 14, "make it", "make it", "arrive", "제시간에 도착하다")
    private val conversation = Practice(
        "train", "en", "막차 시간", "여행·이동", "역으로 가는 길", 1L,
        listOf(
            Line(false, "Can we make it?", "우리 제시간에 갈 수 있을까?", listOf(original)),
            Line(true, "We can make it if we run.", "뛰면 갈 수 있어.", listOf(original)),
        ),
    )
    private val word = Word(
        "entry", "en", original.lemma, original.sense, original.meaning, 100L, "2028-02-29",
        listOf(Source("train", 0, original), Source("train", 1, original)),
    )
    private val practices = listOf(conversation)
    private val words = listOf(word)
    private val events = listOf(
        Event("a", "en", "collect", 100L, "2028-02-29", wordId = word.id),
        Event("b", "en", "collect", 200L, "2028-03-01", wordId = word.id),
        Event("c", "en", "grade", 300L, "2028-03-01", wordId = word.id),
        Event("d", "en", "grade", 400L, "2028-03-01", wordId = word.id),
        Event("e", "en", "open", 500L, "2028-03-01", practiceId = conversation.id),
        Event("f", "en", "lookup", 600L, "2028-03-02", practiceId = conversation.id),
        Event("g", "en", "completion", 700L, "2028-03-02", practiceId = conversation.id),
    )

    @Test
    fun firstSavedDaySurvivesNewSourcesAndRepeatedGrades() {
        val history = BookHistory(words.map { it.label() }, practices, events)
        assertEquals(mapOf(word.day to 1), history.counts)
        assertEquals(setOf("2028-03-01"), history.studyDays)
        assertEquals(listOf(word.label()), history.records(word.day).collected)
        val next = history.records("2028-03-01")
        assertTrue(next.collected.isEmpty())
        assertEquals(listOf(ReviewEntry("d", word.label()), ReviewEntry("c", word.label())), next.graded)
        assertEquals(listOf(conversation), next.opened)
        assertTrue(history.records("2028-03-02").empty)
    }

    @Test
    fun kanjiReviewDoesNotCreateAnEmptyActivityDayInTheWordCalendar() {
        val day = "2028-03-02"
        val grade = Event("k", "ja", "grade", 100L, day, wordId = "kanji")
        val history = BookHistory(emptyList(), emptyList(), listOf(grade))
        assertTrue(history.counts.isEmpty())
        assertTrue(history.studyDays.isEmpty())
        assertTrue(history.records(day).empty)
    }

    @Test
    fun inflectedReadingCannotStandInForTheDictionaryReading() {
        val usage = Usage(0, 2, "来て", "来る", "come", "와")
        val item = StudyItem(0, 2, usage.sense, "오다", reading = "きて")
        val source = Source("station", 0, usage, item)
        assertEquals(null, source.lemmaReading)
        assertEquals("くる", source.copy(study = item.copy(lemmaReading = "くる")).lemmaReading)
    }

    @Test
    fun explicitBaseMeaningFromANewerSourceWinsOverTheOriginalContext() {
        val old = Usage(0, 4, "read", "read", "read", "읽었다")
        val new = old.copy(meaning = "읽는다", baseMeaning = "읽다")
        val saved = word.copy(lemma = old.lemma, sources = listOf(Source("a", 0, old), Source("b", 0, new)))
        assertEquals("읽다", saved.lemmaMeaning)
        assertEquals("읽다", saved.label().baseMeaning)
        assertEquals("읽었다", saved.original?.usage?.meaning)
    }

    @Test
    fun reopenedPracticesCountOncePerDayOrderedByLastVisitEvenWhenTitlesMatch() {
        val other = conversation.copy(id = "bus")
        val visits = listOf(
            Event("b", "en", "open", 200L, "2028-02-29", practiceId = other.id),
            Event("a", "en", "open", 100L, "2028-02-29", practiceId = conversation.id),
            Event("c", "en", "open", 300L, "2028-02-29", practiceId = conversation.id),
            Event("d", "en", "open", 400L, "2028-03-01", practiceId = conversation.id),
        )
        val history = BookHistory(emptyList(), listOf(other, conversation), visits)
        assertEquals(listOf(conversation, other), history.records("2028-02-29").opened)
        assertEquals(listOf(conversation), history.records("2028-03-01").opened)
    }

    @Test
    fun recentWeeksCrossTheYearAndStayMondayAligned() {
        val today = LocalDate.parse("2027-01-01")
        val weeks = recentWeeks(today)
        assertEquals(18, weeks.size)
        assertEquals(126, weeks.flatten().distinct().size)
        assertTrue(weeks.all { it.first().dayOfWeek == DayOfWeek.MONDAY })
        assertEquals(today, weeks.last()[4])
        assertEquals(today.plusDays(2), weeks.last().last())
    }

    @Test
    fun monthGridPadsLeapAndSixWeekMonthsWithoutAdjacentDates() {
        val leap = monthRows(YearMonth.of(2028, 2))
        assertEquals(null, leap.first()[0])
        assertEquals(LocalDate.of(2028, 2, 29), leap.last()[1])
        assertEquals(29, leap.flatten().filterNotNull().size)
        val six = monthRows(YearMonth.of(2027, 8))
        assertEquals(6, six.size)
        assertEquals(LocalDate.of(2027, 8, 1), six.first()[6])
        assertEquals(null, six.last()[2])
    }
}
