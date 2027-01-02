package io.github.miinhho.study.arrange

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.StateRestorationTester
import androidx.compose.ui.test.junit4.v2.createComposeRule
import io.github.miinhho.study.analytics.SentenceChecked
import io.github.miinhho.study.analytics.StudyEvent
import io.github.miinhho.study.analytics.UxContext
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.ui.StudyTheme
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class ArrangeScreenTest {
    @get:Rule val ui = createComposeRule()

    private val sent = mutableListOf<StudyEvent>()
    private fun visit(lang: String) = UxContext(lang, "test", 0) { _, event -> sent.add(event) }

    @Test fun restoreAndCompareAChangedOrderBeforeGradingTheSavedExpression() {
        val word = Usage(2, 9, "already", "already", "earlier", "이미")
        val line = Line(true, "I already ate.", "이미 먹었어.", listOf(word))
        val prior = Line(false, "Lunch?", "점심은?", emptyList())
        val question = Sentence(Source("lunch", 2, word), "점심", prior, line, listOf("I", "already", "ate."))
        val grades = mutableListOf<Int>()
        var answer by mutableStateOf(false)
        var opened = false
        var detail = false
        val restore = StateRestorationTester(ui)
        restore.setContent {
            StudyTheme("en") {
                SentenceQuestion("en", question, 1, 2, if (answer) listOf("1분", "6분", "10분", "4일") else null,
                    {}, { answer = true }, { grades.add(it) }, { opened = true }, { detail = true }, visit("en"))
            }
        }
        fun tapInDialogue(text: String) = ui.onNodeWithText(text).performScrollTo().assertIsDisplayed().performClick()
        ui.onNodeWithText(prior.text).assertExists()
        ui.onNodeWithText(line.text).assertDoesNotExist()
        ui.onNodeWithText("정답 확인").assertIsNotEnabled()
        tapInDialogue("I")
        tapInDialogue("ate.")
        ui.onNodeWithText("다시 놓기").assertExists()
        tapInDialogue("ate.")
        tapInDialogue("다시 놓기")
        tapInDialogue("I")
        tapInDialogue("ate.")
        restore.emulateSavedInstanceStateRestore()
        tapInDialogue("already")
        ui.onNodeWithText("정답 확인").assertIsDisplayed().performClick()
        ui.onNodeWithText(line.text).assertExists()
        ui.onNodeWithText("내가 놓은 순서").assertExists()
        tapInDialogue("원문")
        ui.onNodeWithText("already　이미").assertIsDisplayed().performClick()
        ui.runOnIdle {
            assertEquals(true, opened && detail)
            assertEquals(emptyList<Int>(), grades)
            assertEquals(listOf(SentenceChecked(matched = false, reset = true)), sent)
        }
        ui.onNodeWithText("좋음").assertIsDisplayed().performClick()
        ui.runOnIdle { assertEquals(listOf(3), grades) }
    }

    @Test fun repeatedJapaneseTilesRemainIndividuallySelectable() {
        val use = Usage(0, 1, "今", "今", "now", "지금")
        val line = Line(false, "今、今行く。", "지금, 지금 갈게.", listOf(use))
        val question = Sentence(Source("now", 0, use), "출발", null, line, listOf("今", "今", "行く"))
        var answer by mutableStateOf(false)
        ui.setContent {
            StudyTheme("ja") {
                SentenceQuestion("ja", question, 1, 1, if (answer) listOf("1분", "6분", "10분", "4일") else null,
                    {}, { answer = true }, {}, {}, {}, visit("ja"))
            }
        }
        ui.onAllNodesWithText("今").assertCountEquals(2)
        ui.onAllNodesWithText("今")[1].performClick()
        ui.onAllNodesWithText("今")[1].performClick()
        ui.onNodeWithText("行く").performClick()
        ui.onNodeWithText("정답 확인").assertIsEnabled().performClick()
        ui.runOnIdle { assertEquals(listOf(SentenceChecked(matched = true, reset = false)), sent) }
        ui.onNodeWithText("내가 놓은 순서").assertDoesNotExist()
        ui.onNodeWithText(line.text).assertExists()
    }
}
