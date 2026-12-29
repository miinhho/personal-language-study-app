package io.github.miinhho.study.review

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import io.github.miinhho.study.chat.rangeSource
import io.github.miinhho.study.model.Folder
import io.github.miinhho.study.model.Fsrs
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.StudyState
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.ui.StudyTheme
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
    fun learnerExampleOpensExactLineWithoutGrading() {
        val usage = Usage(0, 4, "Wait", "wait", "pause", "기다리다")
        val line = Line(true, "Wait here.", "여기서 기다려.", listOf(usage))
        val original = Practice("original", "en", "원문", "일상", "기다리기", 1L, listOf(line.copy(mine = false)))
        val other = original.copy(id = "other", lines = listOf(line.copy(mine = false), line))
        val word = Word("w", "en", "wait", "pause", "기다리다", 1L, "1970-01-01", listOf(Source("original", 0, usage)))
        var state by mutableStateOf(
            StudyState("en", listOf(original, other), words = listOf(word), now = 100L),
        )
        val actions = mutableListOf<String>()
        ui.setContent {
            StudyTheme("en") {
                ReviewScreen(state, null, {}, {}, { id, index -> actions.add("open $id $index") }, { _, _ -> actions.add("grade") })
            }
        }
        ui.onNodeWithText("내 대사 보기").assertDoesNotExist()
        ui.onNodeWithText("정답 보기").performClick()
        ui.onNodeWithText("내 대사 보기").assertDoesNotExist()
        ui.runOnIdle { state = state.copy(progress = mapOf("other" to Progress("other", firstAt = 2L))) }
        ui.onNodeWithText("내 대사 보기").performScrollTo().performClick()
        ui.runOnIdle { assertEquals(listOf("open other 1"), actions) }
    }

    @Test
    fun newCollectionDoesNotDisplaceAnOverdueReviewAndFolderChangesDoNotCountAsGrades() {
        val memory = Fsrs.grade(Memory("old"), 1, 1L)
        val overdue = Word("old", "en", "wait", "pause", "기다리다", 1L, "1970-01-01", emptyList(), memory)
        val fresh = Word("new", "en", "leave", "go", "떠나다", memory.due + 1, "1970-01-01", emptyList(), Memory("new"))
        val folder = Folder("f", "Travel", setOf("new", "old"))
        var state by mutableStateOf(
            StudyState(words = listOf(fresh, overdue), folders = listOf(folder), now = fresh.collectedAt),
        )
        var scope by mutableStateOf<String?>(null)
        ui.setContent {
            StudyTheme("en") {
                ReviewScreen(state, scope, {}, {}, { _, _ -> }, { _, _ -> })
            }
        }
        ui.onNodeWithText("wait").assertExists()
        ui.onNodeWithText("정답 보기").performClick()
        ui.onNodeWithText("기다리다").assertExists()
        ui.runOnIdle { scope = folder.id }
        ui.onNodeWithText("기다리다").assertDoesNotExist()
        ui.runOnIdle { state = state.copy(folders = listOf(folder.copy(wordIds = setOf("new")))) }
        ui.onNodeWithText("leave").assertExists()
        ui.onNodeWithText("1 / 1").assertExists()
        ui.runOnIdle { state = state.copy(folders = emptyList()) }
        ui.onNodeWithText("지금 복습할 표현이 없어요.").assertExists()
        ui.onNodeWithText("복습 완료").assertDoesNotExist()
    }

    @Test
    fun manualRangeRevealsOnlyTheLabeledSentenceTranslation() {
        val line = Line(false, "Which platform?", "몇 번 승강장이야?", emptyList())
        val practice = Practice("p", "en", "승강장", "여행", "역", 1L, listOf(line))
        val source = requireNotNull(practice.rangeSource(0, 6, 14))
        val word = Word("w", "en", "platform", source.usage.sense, line.translation, 1L, "1970-01-01", listOf(source))
        val state = StudyState(practices = listOf(practice), words = listOf(word))
        ui.setContent {
            StudyTheme("en") { ReviewScreen(state, null, {}, {}, { _, _ -> }, { _, _ -> }) }
        }
        ui.onNodeWithText("정답 보기").performClick()
        ui.onNodeWithText("문장 뜻 · ${line.translation}").assertExists()
        ui.onNodeWithText(line.translation).assertDoesNotExist()
        ui.onNodeWithText(line.text).assertExists()
    }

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

        ui.onNodeWithText(usage.surface).assertExists()
        ui.onNodeWithText("기본형 · 急ぐ").assertDoesNotExist()
        ui.onNodeWithText(word.meaning).assertDoesNotExist()
        ui.onNodeWithText("좋음").assertDoesNotExist()
        ui.onNodeWithText("정답 보기").performClick()
        ui.onNodeWithText(word.meaning).assertExists()
        ui.onNodeWithText("기본형 · 急ぐ").assertExists()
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
