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

    @Test fun packagedMeaningsResolveJapaneseFormsInReadingOrder() {
        val assets = org.robolectric.RuntimeEnvironment.getApplication().assets
        val dictionary = io.github.miinhho.study.kanji.KanjiDictionary(assets)
        val entries = io.github.miinhho.study.kanji.glyphs("発表する・再発・芸・弁").associateWith { dictionary[it].meaning }
        assertTrue("に" in dictionary["荷"].kun)
        assertTrue("カ" in dictionary["荷"].on)
        assertEquals(listOf("シン"), dictionary["㐰"].on)
        assertEquals(dictionary["㐰"].on, dictionary["㐱"].on)
        assertTrue(dictionary["𱍊"].shortReading.isEmpty())
        assertTrue(dictionary["𱍊"].meaning.isEmpty())
        assertEquals(listOf("発", "表", "再", "芸", "弁"), entries.keys.toList())
        assertTrue(entries.getValue("発").orEmpty().contains("일어날 발"))
        assertTrue(entries.getValue("芸").orEmpty().contains("재주 예"))
        assertTrue(entries.getValue("弁").orEmpty().contains("분별할 변"))
        assertTrue(entries.getValue("弁").orEmpty().contains("말잘할 변"))
        assertTrue(entries.getValue("表").orEmpty().contains("겉 표"))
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
