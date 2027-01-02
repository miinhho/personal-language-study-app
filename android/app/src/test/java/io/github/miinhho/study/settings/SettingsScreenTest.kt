package io.github.miinhho.study.settings

import android.app.Application
import androidx.compose.foundation.layout.Column
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.platform.UriHandler
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.StateRestorationTester
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.unit.Density
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.sync.SyncPhase
import io.github.miinhho.study.sync.SyncState
import io.github.miinhho.study.ui.StudyTheme
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.receiveAsFlow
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

    private var state by mutableStateOf(SettingsUiState(
        english = GenerationPlan(unread = 5),
        japanese = GenerationPlan(unread = 17),
    ))

    @Test
    fun analyticsRequiresAnExplicitActionAndCanBeDisabledAgain() {
        val changes = mutableListOf<Boolean>()
        var granted by mutableStateOf(false)
        var saving by mutableStateOf(false)
        ui.setContent {
            StudyTheme("ja") {
                Column {
                    AnalyticsOption(granted, saving) {
                        changes.add(it)
                        saving = true
                    }
                }
            }
        }
        ui.onNodeWithText("외부 통신 응답 시간을 PostHog로 보내요", substring = true).assertIsDisplayed()
        ui.onNodeWithText("전송 대기", substring = true).assertDoesNotExist()
        ui.onNodeWithText("자세히 보기").performClick()
        ui.onNodeWithText("전송 대기", substring = true).assertIsDisplayed()
        val details = ui.onNodeWithText("접기")
        val toggle = ui.onNodeWithText("사용 분석 허용")
        val top = details.getUnclippedBoundsInRoot().top
        toggle.assertIsOff().performClick()
        toggle.assertIsDisplayed().assertIsNotEnabled()
        assertEquals(top, details.getUnclippedBoundsInRoot().top)
        ui.runOnIdle { granted = true; saving = false }
        toggle.assertIsOn().assertIsEnabled()
        ui.onNodeWithText("화면 녹화 허용").assertDoesNotExist()
        assertEquals(top, details.getUnclippedBoundsInRoot().top)
        toggle.performClick()
        ui.runOnIdle { granted = false; saving = false }
        details.performClick()
        toggle.assertIsOff()
        ui.runOnIdle { assertEquals(listOf(true, false), changes) }
    }

    @Test
    fun backRemainsAvailableAcrossLoadingContentAndReadFailure() {
        val updates = Channel<SettingsUiState>(Channel.UNLIMITED)
        val states = updates.receiveAsFlow()
        var backCount = 0
        ui.setContent {
            StudyTheme("en") {
                SettingsRoute(states, { backCount++ }, "en") {
                    SettingsContent(it, SyncState(SyncPhase.SYNCED), {}, { _, _ -> }, {}, {}, false, {})
                }
            }
        }
        val back = ui.onNodeWithContentDescription("뒤로")
        val buttonId = back.assertIsDisplayed().fetchSemanticsNode().id
        back.performClick()
        updates.trySend(SettingsUiState()).getOrThrow()
        ui.waitUntil(5_000) { ui.onAllNodesWithText("시스템").fetchSemanticsNodes().isNotEmpty() }
        assertEquals(buttonId, back.fetchSemanticsNode().id)
        back.performClick()
        updates.close(IllegalStateException("read failed"))
        ui.waitUntil(5_000) {
            ui.onAllNodesWithText("저장된 학습 기록을 열지 못했어요", substring = true).fetchSemanticsNodes().isNotEmpty()
        }
        assertEquals(buttonId, back.fetchSemanticsNode().id)
        back.assertIsDisplayed().performClick()
        ui.runOnIdle { assertEquals(3, backCount) }
    }

    @Test
    fun languageSwitchUsesOneSnapshotAndKeepsTheListMounted() {
        val updates = Channel<SettingsUiState>(Channel.UNLIMITED)
        val states = updates.receiveAsFlow()
        var editing by mutableStateOf("en")
        val changes = mutableListOf<String>()
        ui.setContent {
            StudyTheme("en") {
                SettingsRoute(states, {}, editing) { selected ->
                    SettingsContent(
                        selected, SyncState(SyncPhase.SYNCED), { changes.add(selected.lang) },
                        { _, _ -> }, {}, {}, false, { editing = it },
                    )
                }
            }
        }
        // No new read after the first emission, including when switching back to EN.
        updates.trySend(state.copy(japaneseSettings = Settings(translation = false))).getOrThrow()
        ui.waitUntil(5_000) { ui.onAllNodesWithText("JA").fetchSemanticsNodes().isNotEmpty() }
        val theme = ui.onNodeWithText("다크").fetchSemanticsNode().id
        val selector = ui.onNodeWithText("JA")
        val anchor = selector.getUnclippedBoundsInRoot().top
        selector.performClick()
        ui.onNodeWithText("한국어 번역").assertIsOff()
        ui.onNodeWithText("후리가나").performClick()
        ui.onNodeWithText("EN").performClick()
        ui.onNodeWithText("후리가나").assertDoesNotExist()
        ui.onNodeWithText("한국어 번역").assertIsOn().performClick()
        assertEquals(listOf("ja", "en"), changes)
        assertEquals(theme, ui.onNodeWithText("다크").fetchSemanticsNode().id)
        assertEquals(anchor, selector.getUnclippedBoundsInRoot().top)
    }

    @Test
    fun signInAndSyncHaveDistinctActions() {
        var phase by mutableStateOf(SyncPhase.SIGN_IN)
        ui.setContent {
            StudyTheme("en") {
                SyncOptions(SyncState(phase)) { phase = SyncPhase.SIGNING_IN }
            }
        }
        ui.onNodeWithText("동기화").assertDoesNotExist()
        ui.onNodeWithText("Google 로그인").performClick()
        ui.onNodeWithText("Google 로그인").assertIsNotEnabled()
        ui.runOnIdle { phase = SyncPhase.SYNCING }
        ui.onNodeWithText("Google 로그인").assertDoesNotExist()
        ui.onNodeWithText("동기화 중").assertIsDisplayed()
        ui.onNodeWithText("동기화").assertIsNotEnabled()
        ui.runOnIdle { phase = SyncPhase.SYNCED }
        ui.onNodeWithText("동기화 완료").assertIsDisplayed()
        ui.onNodeWithText("동기화").assertIsEnabled()
    }

    @Test
    fun restoreNeedsConfirmationAndStaysCancellableWhileOffline() {
        val modes = MutableStateFlow(RestoreMode.AVAILABLE)
        var phase by mutableStateOf(SyncPhase.SIGN_IN)
        var requests = 0
        var cancellations = 0
        var syncs = 0
        ui.setContent {
            CompositionLocalProvider(LocalDensity provides Density(LocalDensity.current.density, fontScale = 1.3f)) {
                StudyTheme("en") {
                    val status = SyncState(phase)
                    SettingsScreen(state, status, {}, {}, { _, _ -> }, { syncs++ }, openSync = true) {
                        RestoreRoute(modes, status, {
                            requests++
                            modes.value = RestoreMode.REQUESTED
                        }, { cancellations++ })
                    }
                }
            }
        }
        fun awaitLabel(label: String) = ui.waitUntil(5_000) {
            ui.onAllNodesWithText(label, substring = true).fetchSemanticsNodes().isNotEmpty()
        }
        val restore = ui.onNodeWithText("PC에서 복원")
        restore.assertDoesNotExist()
        ui.runOnIdle { phase = SyncPhase.DENIED }
        awaitLabel("PC에서 복원")
        restore.assertIsNotEnabled()
        ui.runOnIdle { phase = SyncPhase.SYNCED }
        restore.performScrollTo().performClick()
        ui.onNodeWithText("취소").performClick()
        ui.runOnIdle { assertEquals(0, requests) }
        restore.performClick()
        ui.onNodeWithText("복원 요청").assertIsDisplayed().performClick()
        awaitLabel("복원 요청 취소")
        ui.runOnIdle { phase = SyncPhase.RESTORE_INCOMPLETE }
        awaitLabel("이전 기기에서 먼저 동기화")
        ui.onNodeWithText("동기화").performScrollTo().performClick()
        ui.runOnIdle {
            assertEquals(1, syncs)
            assertEquals(1, requests)
            phase = SyncPhase.RESTORE_APPLYING
        }
        ui.onNodeWithText("동기화").assertIsNotEnabled()
        ui.onNodeWithText("복원 요청 취소").performScrollTo().assertIsNotEnabled()
        ui.runOnIdle {
            assertEquals(0, cancellations)
            phase = SyncPhase.RETRY
        }
        ui.onNodeWithText("복원 요청 취소").performScrollTo().performClick()
        ui.runOnIdle {
            assertEquals(1, cancellations)
            modes.value = RestoreMode.IN_USE
            phase = SyncPhase.SYNCED
        }
        ui.waitUntil(5_000) { ui.onAllNodesWithText("복원 요청 취소").fetchSemanticsNodes().isEmpty() }
        restore.assertDoesNotExist()
        ui.onNodeWithText("PC 학습 기록을 복원했어요.").assertDoesNotExist()
        ui.runOnIdle { modes.value = RestoreMode.FINISHED }
        awaitLabel("PC 학습 기록을 복원했어요.")
        ui.onNodeWithText("복원 요청 취소").assertDoesNotExist()
    }

    private fun showSettings() {
        ui.setContent {
            CompositionLocalProvider(LocalDensity provides Density(LocalDensity.current.density, fontScale = 1.3f)) {
                StudyTheme(state.lang) {
                    SettingsScreen(state, SyncState(SyncPhase.SYNCED), {}, {}, { lang, updated ->
                        state = when (lang) {
                            "en" -> state.copy(english = state.english.copy(config = updated))
                            "ja" -> state.copy(japanese = state.japanese.copy(config = updated))
                            else -> error(lang)
                        }
                    }, {}, language = { state = state.copy(lang = it) })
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
                    SettingsScreen(state, SyncState(SyncPhase.DISABLED), {}, {}, { _, _ -> }, {}, openSync = true)
                }
            }
        }
        ui.onNodeWithText("동기화 설정 없음").assertIsDisplayed()
        ui.onNodeWithText("동기화").assertIsDisplayed().assertIsNotEnabled()
        ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("어휘 자료 출처"))
        ui.onNodeWithText("어휘 자료 출처").performScrollTo().performClick()
        ui.onNodeWithText("JMdict").performScrollTo().performClick()
        ui.onNodeWithText("https://www.edrdg.org/jmdict/j_jmdict.html").performScrollTo().assertIsDisplayed()
        ui.onNodeWithContentDescription("뒤로").performClick()
        ui.onNodeWithText("어휘 자료 출처").assertIsDisplayed()
    }

    @Test
    fun appInfoOpensBundledLicenseText() {
        showSettings()
        ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("오픈소스 라이선스"))
        ui.onNodeWithText("오픈소스 라이선스").performScrollTo().performClick()
        ui.waitUntil(5_000) { ui.onAllNodes(hasScrollToIndexAction()).fetchSemanticsNodes().isNotEmpty() }
        ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("androidx.activity:activity"))
        ui.onNodeWithText("androidx.activity:activity").performScrollTo().performClick()
        ui.onNodeWithText("Apache License 2.0").assertExists()
        ui.onNodeWithText("TERMS AND CONDITIONS", substring = true).assertExists()
    }

    @Test
    fun japanesePlaybackAndDisplayOptionsPreserveEachOther() {
        state = SettingsUiState(lang = "ja")
        ui.setContent {
            StudyTheme(state.lang) {
                SettingsScreen(state, SyncState(SyncPhase.SYNCED), {}, { update ->
                    state = state.copy(japaneseSettings = update(state.settings))
                }, { _, _ -> }, {})
            }
        }
        val list = ui.onNode(hasScrollToIndexAction())
        list.performScrollToNode(hasText("후리가나"))
        ui.onNodeWithText("후리가나").performScrollTo().performClick().assertIsOff()
        list.performScrollToNode(hasText("재생 속도"))
        ui.onNodeWithText("재생 속도").performScrollTo().performClick()
        ui.onNodeWithText("1.2×").assertIsDisplayed()
        list.performScrollToNode(hasText("후리가나"))
        ui.onNodeWithText("후리가나").performScrollTo().assertIsOff()
    }

    @Test
    fun bothLanguagesCanBeEditedIndependentlyWithoutChangingTodaysUnreadCounts() {
        showSettings()
        val theme = ui.onNodeWithText("다크").assertIsDisplayed().fetchSemanticsNode()
        val language = ui.onNodeWithText("JA").assertIsDisplayed().fetchSemanticsNode()
        check(theme.boundsInRoot.bottom <= language.boundsInRoot.top)
        ui.onNodeWithText("JA").performClick()
        ui.onNodeWithContentDescription("일본어 새 실습 설정").performClick()
        ui.onNodeWithContentDescription("하루 목표").performTextReplacement("0")
        ui.onNodeWithContentDescription("안 읽은 실습 한도").performScrollTo().assertIsDisplayed().performTextReplacement("100")
        ui.onNodeWithText("저장").performClick()
        ui.onNodeWithText("일시정지").assertExists()
        ui.onNodeWithText("안 읽은 실습 17 / 100편").assertExists()
        ui.onNodeWithText("EN").performClick()
        ui.onNodeWithContentDescription("영어 새 실습 설정").performScrollTo().performClick()
        ui.onNodeWithContentDescription("하루 목표").performTextReplacement("10")
        ui.onNodeWithContentDescription("안 읽은 실습 한도").performTextReplacement("1")
        ui.onNodeWithText("저장").performClick()
        ui.onNodeWithText("안 읽은 실습 5 / 1편").assertExists()
        ui.runOnIdle {
            assertEquals(GenerationSettings(10, 1), state.english.config)
            assertEquals(GenerationSettings(0, 100), state.japanese.config)
        }
    }

    @Test
    fun unreadUpdatesAndScreenRestorationPreserveTheOpenDraft() {
        state = state.copy(lang = "ja")
        val restore = StateRestorationTester(ui)
        val saves = mutableListOf<Pair<String, GenerationSettings>>()
        restore.setContent {
            StudyTheme(state.lang) {
                SettingsScreen(state, SyncState(SyncPhase.SYNCED), {}, {}, { lang, config -> saves.add(lang to config) }, {})
            }
        }
        ui.onNodeWithContentDescription("일본어 새 실습 설정").performClick()
        ui.onNodeWithContentDescription("하루 목표").performTextReplacement("7")
        ui.runOnIdle { state = state.copy(japanese = state.japanese.copy(unread = 18)) }
        restore.emulateSavedInstanceStateRestore()
        ui.onNodeWithContentDescription("하루 목표").assertTextContains("7")
        ui.onNodeWithText("저장").performClick()
        ui.onNodeWithText("안 읽은 실습 18 / 21편").assertExists()
        ui.runOnIdle { assertEquals(listOf("ja" to GenerationSettings(daily = 7)), saves) }
    }

    @Test
    fun restoredGenerationPlanClosesAnOutdatedEditorWithoutResendingDefaults() {
        showSettings()
        ui.onNodeWithContentDescription("영어 새 실습 설정").performScrollTo().performClick()
        ui.onNodeWithContentDescription("하루 목표").performTextReplacement("9")
        ui.runOnIdle { state = state.copy(english = GenerationPlan(GenerationSettings(5, 8))) }
        ui.onNodeWithContentDescription("하루 목표").assertDoesNotExist()
        ui.onNodeWithText("5편").performScrollTo().performClick()
        ui.onNodeWithContentDescription("하루 목표").assertTextContains("5")
        ui.onNodeWithContentDescription("안 읽은 실습 한도").assertTextContains("8")
        ui.onNodeWithText("저장").assertIsEnabled()
    }

    @Test
    fun invalidValuesCannotBeSavedAndCancelDiscardsDraft() {
        showSettings()
        ui.onNodeWithContentDescription("영어 새 실습 설정").performScrollTo().performClick()
        val daily = ui.onNodeWithContentDescription("하루 목표")
        val limit = ui.onNodeWithContentDescription("안 읽은 실습 한도")
        val save = ui.onNodeWithText("저장")
        for (value in listOf("", "-1", "11")) {
            daily.performTextReplacement(value)
            save.assertIsNotEnabled()
        }
        daily.performTextReplacement("9")
        ui.onNodeWithContentDescription("하루 목표 늘리기").performClick().assertIsNotEnabled()
        daily.assertTextContains("10")
        for (value in listOf("0", "101")) {
            limit.performTextReplacement(value)
            save.assertIsNotEnabled()
        }
        limit.performTextReplacement("2")
        ui.onNodeWithContentDescription("안 읽은 실습 한도 줄이기").performClick().assertIsNotEnabled()
        limit.assertTextContains("1")
        save.assertIsEnabled()
        ui.onNodeWithContentDescription("닫기").performClick()
        ui.onNodeWithContentDescription("영어 새 실습 설정").performClick()
        daily.assertTextContains("3")
        limit.assertTextContains("21")
        ui.runOnIdle { assertEquals(GenerationSettings(), state.english.config) }
    }
}
