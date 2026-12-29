package io.github.miinhho.study.ui

import android.app.Application
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.platform.UriHandler
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.unit.Density
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.StudyState
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "w320dp-h640dp")
class SettingsScreenTest {
    @get:Rule
    val ui = createComposeRule()

    private var state by mutableStateOf(StudyState(unreadCounts = mapOf("en" to 5, "ja" to 17)))

    private fun showSettings() {
        ui.setContent {
            CompositionLocalProvider(LocalDensity provides Density(LocalDensity.current.density, fontScale = 1.3f)) {
                StudyTheme(state.lang) {
                    SettingsScreen(state, "동기화 완료", {}, {}, { lang, updated ->
                        state = state.copy(generationSettings = state.generationSettings + (lang to updated))
                    }, {})
                }
            }
        }
    }

    @Test
    fun unconfiguredSyncIsDisabledAndAnUnhandledLicenseLinkShowsItsAddress() {
        val unavailable = object : UriHandler {
            override fun openUri(uri: String) = throw IllegalArgumentException(uri)
        }
        ui.setContent {
            CompositionLocalProvider(LocalUriHandler provides unavailable) {
                StudyTheme("en") {
                    SettingsScreen(state, "동기화 설정 없음", {}, {}, { _, _ -> }, {}, canConnect = false, openSync = true)
                }
            }
        }
        ui.onNodeWithText("동기화 설정 없음").assertIsDisplayed()
        ui.onNodeWithText("동기화").assertIsDisplayed().assertIsNotEnabled()
        ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("JMdict"))
        ui.onNodeWithText("JMdict").performScrollTo().performClick()
        ui.onNodeWithText("https://www.edrdg.org/jmdict/j_jmdict.html").performScrollTo().assertIsDisplayed()
    }

    @Test
    fun japanesePlaybackAndDisplayOptionsPreserveEachOther() {
        state = StudyState(lang = "ja")
        ui.setContent {
            StudyTheme(state.lang) {
                SettingsScreen(state, "동기화 완료", {}, { update ->
                    state = state.copy(settings = update(state.settings))
                }, { _, _ -> }, {})
            }
        }
        ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("후리가나"))
        ui.onNodeWithText("후리가나").performScrollTo().performClick().assertIsOff()
        ui.onNodeWithText("재생 속도").performScrollTo().performClick()
        ui.onNodeWithText("1.2×").assertIsDisplayed()
        ui.onNodeWithText("후리가나").performScrollTo().assertIsOff()
    }

    @Test
    fun bothLanguagesCanBeEditedIndependentlyWithoutChangingTodaysUnreadCounts() {
        showSettings()
        ui.onNodeWithText("일본어 · 하루 목표 3편").performScrollTo().performClick()
        ui.onNodeWithText("하루 생성 목표").performTextReplacement("0")
        ui.onNodeWithText("새 실습 한도").performScrollTo().assertIsDisplayed().performTextReplacement("100")
        ui.onNodeWithText("저장").performClick()
        ui.onNodeWithText("일본어 · 생성 일시정지").assertExists()
        ui.onNodeWithText("이 기기의 새 실습 17편 · 한도 100편").assertExists()
        ui.onNodeWithText("영어 · 하루 목표 3편").performScrollTo().performClick()
        ui.onNodeWithText("하루 생성 목표").performTextReplacement("10")
        ui.onNodeWithText("새 실습 한도").performTextReplacement("1")
        ui.onNodeWithText("저장").performClick()
        ui.onNodeWithText("이 기기의 새 실습 5편 · 한도 1편").assertExists()
        ui.runOnIdle {
            assertEquals(GenerationSettings(10, 1), state.generation("en"))
            assertEquals(GenerationSettings(0, 100), state.generation("ja"))
        }
    }

    @Test
    fun invalidValuesCannotBeSavedAndCancelDiscardsDraft() {
        showSettings()
        ui.onNodeWithText("영어 · 하루 목표 3편").performScrollTo().performClick()
        val daily = ui.onNodeWithText("하루 생성 목표")
        val limit = ui.onNodeWithText("새 실습 한도")
        val save = ui.onNodeWithText("저장")
        for (value in listOf("", "-1", "11")) {
            daily.performTextReplacement(value)
            save.assertIsNotEnabled()
        }
        daily.performTextReplacement("5")
        for (value in listOf("0", "101")) {
            limit.performTextReplacement(value)
            save.assertIsNotEnabled()
        }
        limit.performTextReplacement("8")
        save.assertIsEnabled()
        ui.onNodeWithText("취소").performClick()
        ui.onNodeWithText("영어 · 하루 목표 3편").performClick()
        daily.assertTextContains("3")
        limit.assertTextContains("21")
        ui.runOnIdle { assertEquals(emptyMap<String, GenerationSettings>(), state.generationSettings) }
    }
}
