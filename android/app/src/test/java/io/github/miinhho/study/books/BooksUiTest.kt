package io.github.miinhho.study

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertIsOff
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.hasScrollToIndexAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollToNode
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
