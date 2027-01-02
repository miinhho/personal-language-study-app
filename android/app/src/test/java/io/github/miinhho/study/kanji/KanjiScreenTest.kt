package io.github.miinhho.study.kanji

import android.app.Application
import androidx.compose.material3.Text
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import io.github.miinhho.study.analytics.KanjiEvent
import io.github.miinhho.study.analytics.KanjiExposure
import io.github.miinhho.study.analytics.KanjiOrigin
import io.github.miinhho.study.analytics.StudyEvent
import io.github.miinhho.study.analytics.Ux
import io.github.miinhho.study.analytics.UxContext
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.review.ReviewAnswer
import io.github.miinhho.study.review.ReviewUiState
import io.github.miinhho.study.review.intervals
import io.github.miinhho.study.ui.StudyTheme
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class KanjiScreenTest {
    @get:Rule val ui = createComposeRule()

    @Test fun choosingTheSecondCharacterDoesNotSaveTheFirst() {
        val load = CharacterInfo("荷", "짐 하", listOf("に"), listOf("カ"))
        val goods = CharacterInfo("物", "물건 물", listOf("もの"), listOf("ブツ"))
        val saved = mutableStateOf<CharacterInfo?>(null)
        var opened = ""
        ui.setContent {
            StudyTheme("ja") {
                KanjiChoices(listOf(load, goods).map { it to (saved.value == it) }, { opened = it }, { saved.value = it })
            }
        }
        ui.onNodeWithText("짐 하").assertDoesNotExist()
        ui.onNodeWithText("荷").performClick()
        assertEquals("荷", opened)
        assertEquals(null, saved.value)
        ui.onNodeWithContentDescription("物 한자 저장").performClick()
        ui.onNodeWithContentDescription("物 저장됨").assertExists()
        ui.onNodeWithText("物").performClick()
        assertEquals("物", opened)
        ui.onNodeWithContentDescription("荷 한자 저장").assertExists()
    }

    @Test fun countsOneVisibleChoiceSetOnlyWhenAnUnsavedAnswerExists() {
        val load = CharacterInfo("荷", "짐 하", emptyList(), emptyList())
        val unknown = CharacterInfo("𱍊", "", emptyList(), emptyList())
        val goods = CharacterInfo("物", "", listOf("もの"), emptyList())
        val choices = mutableStateOf(listOf(load to true, unknown to false))
        val events = mutableListOf<StudyEvent>()
        val visit = UxContext("ja", Ux.id(), 0) { _, event -> events.add(event) }
        val exposure = KanjiExposure(visit, KanjiOrigin.Books)
        ui.setContent {
            StudyTheme("ja") { KanjiChoices(choices.value, {}, {}, exposure) }
        }
        ui.runOnIdle {
            assertEquals(emptyList<StudyEvent>(), events)
            choices.value = listOf(load to false, goods to false)
        }
        ui.runOnIdle { choices.value = listOf(load to true, goods to false) }
        ui.runOnIdle { assertEquals(listOf(KanjiEvent.Shown(KanjiOrigin.Books)), events) }
    }

    @Test fun allowsSavingAReadingWithoutInventingAMeaning() {
        val readingOnly = CharacterInfo("㐰", "", emptyList(), emptyList(), listOf("シン"))
        val unknown = CharacterInfo("𱍊", "", emptyList(), emptyList())
        var saved: CharacterInfo? = null
        ui.setContent {
            StudyTheme("ja") {
                KanjiChoices(listOf(readingOnly to false, unknown to false), {}, { saved = it })
            }
        }
        ui.onNodeWithContentDescription("𱍊 한자 저장").assertDoesNotExist()
        ui.onNodeWithContentDescription("㐰 한자 저장").performClick()
        assertEquals(readingOnly, saved)
    }

    @Test fun listShowsTheCharacterGlossIndependentlyOfTheWord() {
        val use = Usage(0, 2, "使う", "使う", "use", "쓰다")
        val source = Source("station", 0, use)
        val info = CharacterInfo("使", "하여금 사", emptyList(), emptyList())
        val word = Word("id", "ja", "使", "kanji:使", info.meaning, 1, "2026-12-20", listOf(source))
        val entry = KanjiEntry(word, info, listOf(Encounter(source, null)))
        ui.setContent {
            StudyTheme("ja") { KanjiList(Shelf(listOf(entry), null), emptySet(), {}, {}, {}) }
        }
        ui.onNodeWithText("使う").assertDoesNotExist()
        ui.onNodeWithText("쓰다").assertDoesNotExist()
        ui.onNodeWithText("복습 완료").assertExists()
        ui.onNodeWithText("하여금 사").assertExists()
    }

    @Test fun meaningAndExamplesAreHiddenUntilExplicitReveal() {
        val word = Word("id", "ja", "荷", "kanji:荷", "짐 하", 0, "2026-12-20", emptyList())
        val answer = mutableStateOf<ReviewAnswer?>(null)
        ui.setContent {
            StudyTheme("ja") {
                val info = CharacterInfo("荷", "연 하, 연꽃 하", listOf("に", "になう"), listOf("カ"), listOf("はす"))
                KanjiQuestion(ReviewUiState.Card(word, 0, 1, emptyList(), answer.value), info, {}, {
                    answer.value = ReviewAnswer(null, null, intervals(word, word.collectedAt))
                }, {}) {
                    Text("荷物")
                }
            }
        }
        ui.onNodeWithText("荷").assertExists()
        ui.onNodeWithText("짐 하").assertDoesNotExist()
        ui.onNodeWithText("荷物").assertDoesNotExist()
        ui.onNodeWithText("연 하, 연꽃 하").assertDoesNotExist()
        ui.onNodeWithText("カ").assertDoesNotExist()
        ui.onNodeWithText("정답 보기").performClick()
        ui.onNodeWithText("짐 하").assertDoesNotExist()
        ui.onNodeWithText("荷物").assertExists()
        ui.onNodeWithText("연 하, 연꽃 하").assertExists()
        ui.onNodeWithText("に、になう").assertExists()
        ui.onNodeWithText("はす").assertExists()
        ui.onNodeWithText("カ").assertExists()
        ui.onNodeWithText("정답 보기").assertDoesNotExist()
        ui.onNode(hasText("다시") and hasText("1분")).assertIsDisplayed()
        ui.onNode(hasText("어려움") and hasText("6분")).assertIsDisplayed()
        ui.onNode(hasText("좋음") and hasText("10분")).assertIsDisplayed()
        ui.onNode(hasText("쉬움") and hasText("8일")).assertIsDisplayed()
    }
}
