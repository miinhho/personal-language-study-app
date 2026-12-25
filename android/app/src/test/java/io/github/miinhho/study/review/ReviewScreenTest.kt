package io.github.miinhho.study

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class ReviewScreenTest {
    @get:Rule
    val ui = createComposeRule()

    @Test
    fun revealAndSourceLeaveMemoryAloneAndCompletionWaitsForPersistence() {
        val usage = Usage(0, 3, "急いで", "急ぐ", "hurry", "서두르다")
        val line = Line(true, "急いで駅に向かってるよ。", "서둘러 역으로 가고 있어.", listOf(usage))
        val practice = Practice("p", "ja", "약속", "일상", "이동", 1L, listOf(line))
        val word = Word(
            "w", "ja", usage.lemma, usage.sense, usage.meaning, 1L, "2026-12-25",
            listOf(Source(practice.id, 0, usage)),
        )
        var state by mutableStateOf(
            StudyState(
                "ja", practices = listOf(practice), words = listOf(word),
                settings = Settings(reduceMotion = true), now = 100L,
            ),
        )
        val actions = mutableListOf<String>()
        ui.setContent {
            StudyTheme("ja") {
                ReviewScreen(
                    state = state, folderId = null, back = {}, books = { actions.add("books") },
                    open = { id, index -> actions.add("open $id $index") },
                    grade = { id, rating -> actions.add("grade $id $rating") },
                )
            }
        }

        ui.onNodeWithText(word.lemma).assertExists()
        ui.onNodeWithText(word.meaning).assertDoesNotExist()
        ui.onNodeWithText("좋음").assertDoesNotExist()
        ui.onNodeWithText("정답 보기").performClick()
        ui.onNodeWithText(word.meaning).assertExists()
        ui.onNodeWithText(line.text).assertExists()
        ui.onNodeWithText(line.translation).assertExists()
        ui.onNodeWithText("원문 보기").performClick()
        ui.runOnIdle { assertEquals(listOf("open p 0"), actions) }

        ui.onNodeWithText("10분").assertExists()
        ui.onNodeWithText("다시").performClick()
        ui.onNodeWithText("복습 완료").assertDoesNotExist()
        ui.runOnIdle {
            assertEquals(listOf("open p 0", "grade w 1"), actions)
            val updated = word.copy(memory = Fsrs.grade(Memory(word.id), 1, state.now))
            state = state.copy(words = listOf(updated))
        }
        ui.onNodeWithText("복습 완료").assertExists()
        ui.onNodeWithText("1개 표현").assertExists()
        ui.onNodeWithText("단어장으로").performClick()
        ui.runOnIdle { assertEquals("books", actions.last()) }
    }
}
