package io.github.miinhho.study.arrange

import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Ruby
import io.github.miinhho.study.model.Usage
import org.junit.Assert.*
import org.junit.Test

class ArrangementTest {
    private val completed = Progress("p", completedAt = 10)
    private val practice = Practice("p", "en", "기차", "여행", "역", 1, listOf(
        Line(false, "Hey!", "저기!", emptyList()),
        Line(true, "🚆 We’ll make it by 3:15, won't we?", "세 시 십오 분까지 갈 수 있겠지?", listOf(
            Usage(9, 16, "make it", "make it", "arrive", "도착하다"),
        )),
    ))

    @Test
    fun completionOfThisPracticeIsRequired() {
        assertFalse(practice.canArrange(null))
        assertFalse(practice.canArrange(Progress("p", savedAt = 10)))
        assertFalse(practice.canArrange(Progress("other", completedAt = 10)))
        assertTrue(practice.canArrange(completed))
    }

    @Test
    fun contractionsTimeAndMarkedExpressionsRemainIntact() {
        val question = practice.arrangements(completed).single()
        assertEquals(1, question.index)
        assertEquals(listOf("We’ll", "make it", "by", "3:15", "won't", "we"), question.pieces)
        assertEquals(practice.lines[1], question.line)
    }

    @Test
    fun pricesPercentagesAndAbbreviationsKeepMeaningfulPunctuation() {
        val line = Line(true, "It's 50% off, just $3.50 until 3 p.m.", "오후 세 시까지 반값이에요.", emptyList())
        val question = practice.copy(lines = listOf(line)).arrangements(completed).single()
        assertEquals(listOf("It's", "50%", "off", "just", "$3.50", "until", "3", "p.m."), question.pieces)
    }

    @Test
    fun japaneseNumbersAreNotSplitAtDecimalOrThousandsSeparators() {
        val lines = listOf(
            Line(true, "今日は1,500円です。", "오늘은 천오백 엔이에요.", listOf(Usage(0, 2, "今日", "今日", "today", "오늘"))),
            Line(false, "あと1.5キロです。", "1.5km 남았어요.", listOf(Usage(0, 2, "あと", "あと", "left", "남은"))),
            Line(true, "はい、１，５００円です。", "네, 천오백 엔이에요.", emptyList()),
        )
        val questions = practice.copy(lang = "ja", lines = lines).arrangements(completed).toList()
        assertEquals(listOf("今日", "は1,500円です"), questions[0].pieces)
        assertEquals(listOf("あと", "1.5キロです"), questions[1].pieces)
        assertEquals(listOf("はい", "１，５００円です"), questions[2].pieces)
    }

    @Test
    fun unmarkedJapaneseVerbsStayWithTheirEndings() {
        val lines = listOf(
            Line(true, "急いで行こう。", "서둘러 가자.", listOf(Usage(0, 3, "急いで", "急ぐ", "hurry", "서두르다"))),
            Line(false, "ご飯を食べました。", "밥을 먹었어요.", emptyList()),
            Line(true, "ここで飲みたいです。", "여기서 마시고 싶어요.", emptyList()),
        )
        val questions = practice.copy(lang = "ja", lines = lines).arrangements(completed).toList()
        assertEquals(listOf("急いで", "行こう"), questions[0].pieces)
        assertEquals(listOf("ご飯を", "食べました"), questions[1].pieces)
        assertEquals(listOf("ここで", "飲みたいです"), questions[2].pieces)
    }

    @Test
    fun japaneseKeepsInflectionsAndSourceOffsetsAroundRuby() {
        val line = Line(true, "食器はもう洗ったよ。", "그릇은 벌써 씻었어.", listOf(
            Usage(0, 2, "食器", "食器", "dish", "그릇"),
            Usage(3, 5, "もう", "もう", "already", "벌써"),
            Usage(5, 8, "洗った", "洗う", "wash", "씻다"),
        ), ruby = listOf(Ruby(0, 2, "しょっき"), Ruby(5, 6, "あら")))
        val question = practice.copy(lang = "ja", lines = listOf(line)).arrangements(completed).single()
        assertEquals(listOf("食器", "は", "もう", "洗った", "よ"), question.pieces)
        assertEquals(line, question.line)
    }

    @Test
    fun matchingUsesVisibleOrderEvenWhenDuplicateTilesTradePlaces() {
        val line = Line(true, "行こう、もう行こう！", "가자, 이제 가자!", emptyList())
        val question = Sentence(0, line, listOf("行こう", "もう", "行こう"))
        assertTrue(question.matchesOriginal(listOf(2, 1, 0)))
        assertFalse(question.matchesOriginal(listOf(1, 2, 0)))
    }

    @Test
    fun duplicateTilesKeepDistinctIdsAndNeverStartInOriginalOrder() {
        val echo = Line(true, "go, go!", "가!", emptyList())
        val line = Line(true, "go go now", "지금 가!", emptyList())
        val question = practice.copy(lines = listOf(echo, line)).arrangements(completed).single()
        val order = question.shuffle()
        assertEquals(listOf(0, 1, 2), order.sorted())
        assertNotEquals(question.pieces, order.map(question.pieces::get))
    }
}
