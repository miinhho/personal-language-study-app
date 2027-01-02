package io.github.miinhho.study.arrange

import android.app.Application
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.requiredWidth
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.getUnclippedBoundsInRoot
import androidx.compose.ui.test.junit4.StateRestorationTester
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.unit.dp
import io.github.miinhho.study.model.Line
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

    @Test
    fun pickingAndUndoingLongAnswersDoesNotMoveRemainingTiles() {
        val pieces = listOf("international", "transportation", "reservations", "information", "tomorrow", "morning", "please")
        val line = Line(true, pieces.joinToString(" "), "내일 아침 교통편을 예약해 주세요.", emptyList())
        ui.setContent {
            Box(Modifier.requiredWidth(320.dp)) {
                StudyTheme("en") { ArrangeScreen("en", "예약", listOf(Sentence(0, line, pieces)), {}, {}) }
            }
        }
        val remaining = ui.onNodeWithText("please")
        val top = remaining.getUnclippedBoundsInRoot().top
        for (word in pieces.dropLast(1) + "morning") {
            ui.onNodeWithText(word).performSemanticsAction(SemanticsActions.OnClick)
            assertEquals(top, remaining.getUnclippedBoundsInRoot().top)
        }
    }

    @Test
    fun sourceOrderShowsOneCompleteAnswerIncludingEmojiSpacingAndPunctuation() {
        val line = Line(true, "🚆  Wait,  please!", "기다려 주세요!", emptyList())
        val question = Sentence(0, line, listOf("Wait", "please"))
        ui.setContent {
            StudyTheme("en") { ArrangeScreen("en", "기차", listOf(question), {}, {}) }
        }
        ui.onNodeWithText("Wait").performClick()
        ui.onNodeWithText("please").performClick()
        ui.onNodeWithText("원문과 비교").performClick()
        ui.onNodeWithText("원문과 같은 순서").assertIsDisplayed()
        ui.onNodeWithText(line.text).assertIsDisplayed()
        ui.onNodeWithText("Wait").assertDoesNotExist()
        ui.onNodeWithText("please").assertDoesNotExist()
    }

    @Test
    fun anotherWordOrderCanBeComparedRestoredAndRetriedWithoutLosingSourceIndex() {
        val original = "I already ate."
        val questions = listOf(
            Sentence(2, Line(true, original, "난 이미 먹었어.", emptyList()), listOf("I", "already", "ate")),
            Sentence(4, Line(false, "Me too!", "나도!", emptyList()), listOf("Me", "too")),
        )
        var opened = -1
        var finished = false
        val restoration = StateRestorationTester(ui)
        restoration.setContent {
            StudyTheme("en") { ArrangeScreen("en", "점심", questions, { finished = true }, { opened = it }) }
        }
        fun tap(text: String) { ui.onNodeWithText(text).performClick() }
        tap("I")
        tap("ate")
        tap("ate")
        tap("already")
        ui.onNodeWithText("원문과 비교").assertDoesNotExist()
        tap("다시 놓기")
        tap("I")
        tap("ate")
        tap("already")
        tap("원문과 비교")
        restoration.emulateSavedInstanceStateRestore()
        ui.onNodeWithText("대화 속 원문").assertIsDisplayed()
        ui.onNodeWithText("ate").assertIsDisplayed()
        ui.onNodeWithText(original).performScrollTo().assertIsDisplayed()
        ui.onNodeWithText("대화에서 보기").performScrollTo().performClick()
        ui.runOnIdle { assertEquals(2, opened) }
        tap("다시 연습")
        ui.onNodeWithText(original).assertDoesNotExist()
        tap("I")
        tap("already")
        tap("ate")
        tap("원문과 비교")
        tap("다음 문장")
        tap("Me")
        tap("too")
        tap("원문과 비교")
        tap("마치기")
        ui.runOnIdle { assertEquals(true, finished) }
    }
}
