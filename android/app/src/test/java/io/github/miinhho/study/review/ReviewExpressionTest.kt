package io.github.miinhho.study.review

import io.github.miinhho.study.ui.ExpressionHeading
import android.app.Application
import androidx.compose.foundation.layout.Column
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import io.github.miinhho.study.audio.Speech
import io.github.miinhho.study.model.Ruby
import io.github.miinhho.study.ui.StudyTheme
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class ReviewExpressionTest {
    @get:Rule val ui = createComposeRule()

    @Test fun packagedDictionaryPreservesAllGlossesAndSeparatesJapaneseReadings() {
        val assets = org.robolectric.RuntimeEnvironment.getApplication().assets
        val dictionary = io.github.miinhho.study.kanji.KanjiDictionary(assets)
        assertEquals(listOf("に", "になう"), dictionary["荷"].kun)
        assertEquals(listOf("カ"), dictionary["荷"].on)
        assertEquals(listOf("シン"), dictionary["㐰"].other)
        assertTrue(dictionary["㐰"].kun.isEmpty())
        assertEquals(dictionary["㐰"].other, dictionary["㐱"].other)
        assertEquals(listOf("キチ", "キツ", "よい"), dictionary["𠮷"].other)
        assertTrue("メートル" in dictionary["米"].kun)
        assertTrue("メートル" !in dictionary["米"].on)
        assertTrue("グラム" in dictionary["瓦"].kun)
        assertEquals(listOf("ショク", "シキ"), dictionary["拭"].on)
        assertTrue(dictionary["𱍊"].other.isEmpty())
        assertTrue(dictionary["𱍊"].kun.isEmpty())
        assertTrue(dictionary["𱍊"].on.isEmpty())
        assertTrue(dictionary["𱍊"].meaning.isEmpty())
        assertTrue("일어날 발" in dictionary["発"].meaning)
        assertTrue("재주 예" in dictionary["芸"].meaning)
        assertEquals("辨 분별할 변 · 辯 말잘할 변 · 瓣 외씨 판, 실과씨 판, 꽃잎 판 · 고깔 변", dictionary["弁"].meaning)
        assertTrue("겉 표" in dictionary["表"].meaning)
    }

    private class Voice : Speech {
        val requests = mutableListOf<Pair<String, Float>>()
        var stops = 0
        lateinit var fail: () -> Unit

        override fun speak(
            text: String, speed: Float, started: () -> Unit, range: (Int) -> Unit,
            done: () -> Unit, interrupted: () -> Unit, error: () -> Unit,
        ) {
            requests.add(text to speed)
            fail = error
        }

        override fun stop() { stops++ }
        override fun close() = Unit
    }

    @Test
    fun playsContextReadingWithoutShowingHintAndStopsWhenPromptLeaves() {
        val voice = Voice()
        var visible by mutableStateOf(true)
        ui.setContent {
            StudyTheme("ja") {
                if (visible) Column {
                    ExpressionHeading("ja", "今日から", listOf(Ruby(0, 2, "きょう")), false, voice, 0.8f)
                }
            }
        }
        ui.onNodeWithContentDescription("발음 듣기").performClick()
        ui.onNodeWithContentDescription("きょうから").assertDoesNotExist()
        ui.onNodeWithContentDescription("발음 정지").assertExists()
        ui.runOnIdle {
            assertEquals(listOf("きょうから" to 0.8f), voice.requests)
            visible = false
        }
        ui.runOnIdle { assertEquals(1, voice.stops) }
    }

    @Test
    fun englishPlaybackCanRetryAfterAnEngineError() {
        val voice = Voice()
        ui.setContent {
            StudyTheme("en") { Column { ExpressionHeading("en", "made it", emptyList(), true, voice, 1f) } }
        }
        ui.onNodeWithContentDescription("발음 듣기").performClick()
        ui.runOnIdle { voice.fail() }
        ui.onNodeWithText("기기의 오프라인 음성을 확인해 주세요.").assertExists()
        ui.onNodeWithContentDescription("발음 듣기").performClick()
        ui.onNodeWithContentDescription("발음 정지").performClick()
        ui.runOnIdle {
            assertEquals(listOf("made it" to 1f, "made it" to 1f), voice.requests)
            assertEquals(1, voice.stops)
        }
    }

    @Test
    fun unalignedCompoundPartPlaysOnlySelectedTextWithoutInventingAHint() {
        val voice = Voice()
        ui.setContent {
            StudyTheme("ja") { Column { ExpressionHeading("ja", "発表", emptyList(), false, voice, 1f) } }
        }
        ui.onNodeWithText("읽는 법").assertDoesNotExist()
        ui.onNodeWithContentDescription("발음 듣기").performClick()
        ui.runOnIdle { assertEquals(listOf("発表" to 1f), voice.requests) }
    }
}
