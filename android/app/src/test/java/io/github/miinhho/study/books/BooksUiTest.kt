package io.github.miinhho.study.books

import android.app.Application
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.height
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertIsOff
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.hasScrollToIndexAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollToIndex
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.unit.dp
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Folder
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.StudyState
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.ui.StudyTheme
import java.time.LocalDate
import java.time.ZoneId
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class BooksUiTest {
    @get:Rule
    val ui = createComposeRule()

    private val word = Word("w", "ja", "向かう", "towards", "향하다", 1, "2026-12-20", emptyList())

    @Test
    fun searchingALaterFormShowsItsOwnGlossAndOpensTheSharedCollection() {
        val first = Usage(2, 6, "乗りたい", "乗る", "ride", "타고 싶다")
        val later = Usage(2, 5, "乗った", "乗る", "ride", "탔다")
        val practice = Practice(
            "trip", "ja", "드라이브", "교통", "차를 타다", 1,
            listOf(
                Line(true, "車に乗りたい。", "차를 타고 싶어.", listOf(first)),
                Line(false, "車に乗った。", "차에 탔어.", listOf(later)),
            ),
        )
        val entry = word.copy(
            lemma = first.lemma, sense = first.sense, meaning = first.meaning,
            sources = listOf(Source("trip", 0, first), Source("trip", 1, later)),
        )
        val state = StudyState("ja", practices = listOf(practice), words = listOf(entry))
        var query by mutableStateOf("乗る")
        var selected by mutableStateOf<String?>(null)
        ui.setContent {
            StudyTheme("ja") {
                if (selected == null) BookSearch(state, query, {}, { selected = it })
                else WordContent(state, entry, false, {}, { _, _ -> }, { _, _ -> }, { _, _ -> })
            }
        }
        ui.onNodeWithText("乗りたい").assertIsDisplayed()
        ui.onNodeWithText("타고 싶다").assertIsDisplayed()
        ui.onNodeWithText("기본형 · 乗る").assertIsDisplayed()
        for (term in listOf("乗った", "탔다", "탔어")) {
            ui.runOnIdle { query = term }
            ui.onNodeWithText("乗った").assertIsDisplayed()
            ui.onNodeWithText("탔다").assertIsDisplayed()
            ui.onNodeWithText("타고 싶다").assertDoesNotExist()
        }
        ui.onNodeWithText("乗った").performClick()
        ui.runOnIdle { assertEquals(entry.id, selected) }
        ui.onNodeWithText("乗りたい").assertIsDisplayed()
        ui.onNodeWithText("타고 싶다").assertIsDisplayed()
        ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("乗った · 탔다"))
        ui.onNodeWithText("乗った · 탔다").assertIsDisplayed()
    }

    @Test
    fun pickerKeepsFoldersAndDoneReachableForLongManualSelections() {
        val longWord = word.copy(lemma = "すぐに駅に向かいます。".repeat(40))
        val state = StudyState("ja", words = listOf(longWord), folders = listOf(Folder("a", "일상")))
        var selected = ""
        ui.setContent {
            StudyTheme("ja") {
                Box(Modifier.height(240.dp)) {
                    WordContent(
                        state, longWord, true, close = {}, open = { _, _ -> },
                        toggle = { folder, _ -> selected = folder }, create = { _, _ -> },
                    )
                }
            }
        }
        ui.onNodeWithText("완료").assertIsDisplayed()
        ui.onNode(hasScrollToIndexAction()).performScrollToIndex(1)
        ui.onNodeWithText("일상").assertIsDisplayed().performClick()
        ui.runOnIdle { assertEquals("a", selected) }
    }

    @Test
    fun changingSearchStartsAtFirstResultEvenIfTheOldTopWordStillMatches() {
        var query by mutableStateOf("")
        val state = StudyState("ja", words = List(60) { word.copy(id = "w$it", lemma = "向かう $it") })
        ui.setContent {
            StudyTheme("ja") { BookSearch(state, query, {}, {}) }
        }
        ui.onNode(hasScrollToIndexAction()).performScrollToIndex(30)
        ui.onNodeWithText("向かう 30").assertIsDisplayed()
        ui.runOnIdle { query = "向かう" }
        ui.onNodeWithText("向かう 0").assertIsDisplayed()
    }

    @Test
    fun todayFollowsMidnightButAnExplicitPastDayStaysSelected() {
        val start = LocalDate.parse("2026-12-31")
        fun at(days: Long) = start.plusDays(days).atStartOfDay(ZoneId.systemDefault()).toInstant().toEpochMilli()
        var now by mutableStateOf(at(0))
        ui.setContent {
            StudyTheme("ja") { CalendarScreen(StudyState("ja", now = now), {}, {}, { _, _ -> }) }
        }
        ui.onNodeWithText("2026년 12월").assertIsDisplayed()
        ui.runOnIdle { now = at(1) }
        ui.onNodeWithText("2027년 1월").assertIsDisplayed()
        ui.onNodeWithContentDescription("이전 달").performClick()
        ui.runOnIdle { now = at(2) }
        ui.onNodeWithText("2026년 12월").assertIsDisplayed()
        ui.onNodeWithText("오늘").performClick()
        ui.onNodeWithText("2027년 1월").assertIsDisplayed()
    }

    @Test
    fun wordDetailPickerReflectsChangesToEachMembershipIndependently() {
        var state by mutableStateOf(
            StudyState("ja", words = listOf(word), folders = listOf(Folder("a", "일상", setOf("w")), Folder("b", "여행"))),
        )
        val changes = mutableListOf<Pair<String, String>>()
        ui.setContent {
            StudyTheme("ja") {
                WordContent(
                    state, word, false, close = {}, open = { _, _ -> },
                    toggle = { id, entry ->
                        changes.add(id to entry)
                        state = state.copy(folders = state.folders.map {
                            if (it.id != id) it
                            else if (entry in it.wordIds) it.copy(wordIds = it.wordIds - entry)
                            else it.copy(wordIds = it.wordIds + entry)
                        })
                    },
                    create = { _, _ -> },
                )
            }
        }
        ui.onNodeWithText("단어장에 추가").performClick()
        ui.onNodeWithText("여행").assertIsOff().performClick()
        ui.onNodeWithText("일상").assertIsOn().performClick()
        ui.onNodeWithText("일상").assertIsOff()
        ui.onNodeWithText("여행").assertIsOn()
        ui.runOnIdle { assertEquals(listOf("b" to "w", "a" to "w"), changes) }
    }

    @Test
    fun calendarDisablesTomorrowAndOpensReviewsOnAnOtherwiseEmptyDay() {
        val today = LocalDate.parse("2026-12-25")
        val now = today.atStartOfDay(ZoneId.systemDefault()).toInstant().toEpochMilli()
        val state = StudyState(
            "ja", words = listOf(word), now = now,
            events = listOf(Event("e", "ja", "grade", now - 1L, "2026-12-24", wordId = word.id)),
        )
        var selected = ""
        ui.setContent {
            StudyTheme("ja") { CalendarScreen(state, {}, { selected = it }, { _, _ -> }) }
        }
        ui.onNodeWithContentDescription("2026년 12월 26일", substring = true).assertIsNotEnabled()
        ui.onNodeWithContentDescription("수집 0개, 학습 기록 있음", substring = true).performClick()
        ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("向かう"))
        ui.onNodeWithText("向かう").performClick()
        ui.runOnIdle { assertEquals(word.id, selected) }
    }
}
