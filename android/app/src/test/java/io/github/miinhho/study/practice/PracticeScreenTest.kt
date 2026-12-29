package io.github.miinhho.study.practice

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.hasScrollToIndexAction
import androidx.compose.ui.test.hasAnyAncestor
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.StateRestorationTester
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollToIndex
import androidx.compose.ui.test.performScrollToNode
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.StudyState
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
class PracticeScreenTest {
    @get:Rule
    val ui = createComposeRule()

    private val train = Practice(
        "train", "ja", "막차를 놓칠 것 같아", "여행·이동", "역으로 가는 길", 10,
        listOf(
            Line(false, "終電は何時？", "막차는 몇 시야?", listOf(Usage(0, 2, "終電", "終電", "last-train", "막차"))),
            Line(true, "あと十分。", "10분 뒤야.", emptyList()),
        ),
    )

    @Test
    fun firstDownloadAndLastOpenChangeTheHomeAction() {
        var state by mutableStateOf(StudyState("ja"))
        var filter = -1
        var settingsOpened = false
        ui.setContent {
            StudyTheme("ja") {
                PracticeScreen(
                    state,
                    open = { state = state.copy(progress = mapOf(it to Progress(it, firstAt = 100, lastAt = 100))) },
                    browse = { _, tab -> filter = tab },
                    settings = { settingsOpened = true },
                )
            }
        }
        ui.onNodeWithText("아직 받은 실습이 없어요.").assertIsDisplayed()
        ui.onNodeWithText("상황별 실습").assertDoesNotExist()
        ui.onNodeWithText("여행·이동").assertDoesNotExist()
        ui.onNodeWithText("동기화 설정 열기").performClick()
        ui.runOnIdle { assertEquals(true, settingsOpened) }
        ui.runOnIdle { state = state.copy(practices = listOf(train)) }
        ui.onNodeWithText(train.title).performClick()
        ui.onNodeWithText("학습 기록 보기").performClick()
        ui.runOnIdle { assertEquals(1, filter) }
    }

    @Test
    fun customCategoryRemainsBrowsableAfterItsLastPracticeIsSeen() {
        val item = train.copy(category = "동네 모임")
        val state = StudyState(
            "ja", practices = listOf(item, train.copy(id = "other", lang = "en")),
            progress = mapOf(item.id to Progress(item.id, firstAt = 3, lastAt = 3)),
        )
        var opened: String? = null
        ui.setContent {
            StudyTheme("ja") { PracticeScreen(state, {}, {}) { name, _ -> opened = name } }
        }
        ui.onNodeWithText("여행·이동").assertDoesNotExist()
        ui.onNodeWithText("새 실습 0").assertDoesNotExist()
        ui.onNodeWithText("동네 모임").performClick()
        ui.runOnIdle { assertEquals("동네 모임", opened) }
    }

    @Test
    fun lastCategoryAndBothShortcutsRemainReachableInLongCatalog() {
        val items = (1..11).map { train.copy(id = "id$it", category = "분류 $it") }
        val state = StudyState("ja", practices = items)
        val destinations = mutableListOf<Pair<String?, Int>>()
        ui.setContent {
            StudyTheme("ja") {
                PracticeScreen(state, {}, {}) { name, tab -> destinations.add(name to tab) }
            }
        }
        val list = ui.onNode(hasScrollToIndexAction() and !hasAnyAncestor(hasScrollToIndexAction()))
        for (label in listOf("분류 11", "학습 기록", "저장한 실습")) {
            list.performScrollToNode(hasText(label))
            ui.onNodeWithText(label).assertIsDisplayed().performClick()
        }
        ui.runOnIdle {
            assertEquals(listOf("분류 11" to 0, null to 1, null to 2), destinations)
        }
    }

    @Test
    fun blankSearchTracksLanguageAndBookmarkWithoutSelectingALine() {
        val bus = train.copy(id = "bus", lang = "en", lines = listOf(Line(true, "Which bus?", "어떤 버스?", emptyList())))
        var state by mutableStateOf(StudyState("ja", practices = listOf(train, bus)))
        var opened: Pair<String, Int?>? = null
        ui.setContent {
            StudyTheme(state.lang) {
                PracticeSearch(
                    state, " ",
                    open = { id, line -> opened = id to line },
                    bookmark = { state = state.copy(progress = mapOf(it to Progress(it, savedAt = 2))) },
                )
            }
        }
        ui.onNodeWithText(train.lines.first().text).assertIsDisplayed()
        ui.runOnIdle { state = state.copy(lang = "en") }
        ui.onNodeWithText(train.lines.first().text).assertDoesNotExist()
        ui.onNodeWithContentDescription("실습 저장").performClick()
        ui.onNodeWithContentDescription("실습 저장 해제").assertIsDisplayed()
        ui.onNodeWithText("Which bus?").performClick()
        ui.runOnIdle { assertEquals(bus.id to null, opened) }
    }

    @Test
    fun translatedQueryShowsMatchingJapaneseLineAndOpensItsDialogue() {
        var opened: Pair<String, Int?>? = null
        ui.setContent {
            StudyTheme("ja") {
                PracticeSearch(
                    StudyState("ja", practices = listOf(train)), "10분",
                    open = { id, line -> opened = id to line }, bookmark = {},
                )
            }
        }
        ui.waitUntil(10_000) { ui.onAllNodesWithText("あと十分。").fetchSemanticsNodes().isNotEmpty() }
        ui.onNodeWithText("あと十分。").performClick()
        ui.runOnIdle { assertEquals(train.id to 1, opened) }
    }

    @Test
    fun replacingAndClearingSearchCannotReuseAnEarlierLineMatch() {
        val state = StudyState("ja", practices = listOf(train))
        var query by mutableStateOf("10분")
        var opened: Pair<String, Int?>? = null
        ui.setContent {
            StudyTheme("ja") {
                PracticeSearch(state, query, open = { id, line -> opened = id to line }, bookmark = {})
            }
        }
        ui.waitUntil(10_000) { ui.onAllNodesWithText("あと十分。").fetchSemanticsNodes().isNotEmpty() }
        ui.runOnIdle { query = "no match" }
        ui.waitUntil(10_000) { ui.onAllNodesWithText("검색 결과가 없어요.").fetchSemanticsNodes().isNotEmpty() }
        ui.onNodeWithText("あと十分。").assertDoesNotExist()
        ui.runOnIdle { query = "10분" }
        ui.runOnIdle { query = "" }
        ui.onNodeWithText(train.lines.first().text).performClick()
        ui.runOnIdle { assertEquals(train.id to null, opened) }
    }

    @Test
    fun restoredSearchKeepsItsPositionWhileResultsArePending() {
        val restore = StateRestorationTester(ui)
        val items = (0..60).map {
            PracticeMatch(train.copy(id = "id$it", title = "실습 $it"), train.lines[1], 1)
        }
        var matches by mutableStateOf<List<PracticeMatch>?>(items)
        restore.setContent {
            StudyTheme("ja") { SearchResults(matches, false, emptyMap(), { _, _ -> }, {}) }
        }
        ui.onNode(hasScrollToIndexAction()).performScrollToIndex(35)
        ui.onNodeWithText("실습 35").assertIsDisplayed()
        ui.runOnIdle { matches = null }
        restore.emulateSavedInstanceStateRestore()
        ui.mainClock.advanceTimeBy(500)
        ui.onNodeWithText("검색 중…").assertIsDisplayed()
        ui.runOnIdle { matches = items }
        ui.onNodeWithText("실습 35").assertIsDisplayed()
        ui.onNodeWithText("실습 0").assertDoesNotExist()
    }

    @Test
    fun savingFromSpotlightDoesNotOpenThePractice() {
        var state by mutableStateOf(StudyState("ja", practices = listOf(train)))
        val opened = mutableListOf<String>()
        ui.setContent {
            StudyTheme("ja") {
                BrowseScreen(
                    state, null, 0, back = {}, open = { opened.add(it) },
                    bookmark = { state = state.copy(progress = mapOf(it to Progress(it, savedAt = 12))) },
                    search = {},
                )
            }
        }
        ui.waitUntil(10_000) { ui.onAllNodesWithText(train.title).fetchSemanticsNodes().isNotEmpty() }
        ui.onNodeWithContentDescription("실습 저장").performClick()
        ui.onNodeWithContentDescription("실습 저장 해제").assertIsDisplayed()
        ui.onNodeWithText("저장함").performClick()
        ui.waitUntil(10_000) { ui.onAllNodesWithText(train.title).fetchSemanticsNodes().isNotEmpty() }
        ui.onNodeWithText(train.title).assertIsDisplayed()
        ui.runOnIdle { assertEquals(emptyList<String>(), opened) }
        ui.onNodeWithText("새 실습").performClick()
        ui.waitUntil(10_000) { ui.onAllNodesWithText(train.title).fetchSemanticsNodes().isNotEmpty() }
        ui.onNodeWithText(train.title).performClick()
        ui.runOnIdle { assertEquals(listOf(train.id), opened) }
    }
}
