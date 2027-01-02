package io.github.miinhho.study.practice

import android.app.Application
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotDisplayed
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.assertIsOff
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.hasScrollToIndexAction
import androidx.compose.ui.test.hasAnyAncestor
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.StateRestorationTester
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performScrollToIndex
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipeLeft
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.Density
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.ui.StudyTheme
import java.time.LocalDate
import java.time.ZoneId
import kotlinx.coroutines.flow.flowOf
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private data class PracticeFixture(
    val lang: String,
    val practices: List<Practice> = emptyList(),
    val progress: Map<String, Progress> = emptyMap(),
) {
    private val ready = readyPractices(practices, lang)
    val catalog = PracticeCatalog(ready, progress, LocalDate.ofEpochDay(0), ZoneId.of("UTC"))
    val search = PracticeSearchViewModel(flowOf(PracticeSearchIndex(ready)), flowOf(progress))
}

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
    fun firstDownloadAndExplicitCompletionChangeTheHomeAction() {
        var state by mutableStateOf(PracticeFixture("ja"))
        var filter = -1
        var settingsOpened = false
        ui.setContent {
            StudyTheme("ja") {
                PracticeScreen(
                    state.catalog.home(),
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
        ui.onNodeWithText("시작하기").performClick()
        ui.onNodeWithText("이어하기").assertIsDisplayed()
        ui.onNodeWithContentDescription("할 실습 1").assertExists()
        ui.runOnIdle {
            state = state.copy(progress = mapOf(train.id to state.progress.getValue(train.id).copy(completedAt = 200)))
        }
        ui.onNodeWithText("이어하기").assertDoesNotExist()
        ui.onNodeWithText("완료한 실습 보기").assertDoesNotExist()
        ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("완료한 실습"))
        ui.onNodeWithText("완료한 실습").performClick()
        ui.runOnIdle { assertEquals(1, filter) }
    }

    @Test
    fun homeLinksToTheLastCompletedDialogueAndSkipsAnUnsplittableOne() {
        val older = train.copy(id = "old")
        var fixture by mutableStateOf(
            PracticeFixture(
                "ja", listOf(older, train),
                mapOf(older.id to Progress(older.id, completedAt = 100), train.id to Progress(train.id, completedAt = 200)),
            ),
        )
        var arranged: String? = null
        ui.setContent {
            StudyTheme("ja") {
                PracticeScreen(fixture.catalog.home(), {}, {}, arrange = { arranged = it }) { _, _ -> }
            }
        }
        ui.onNodeWithText("문장 배열로 연습").performScrollTo().performClick()
        ui.runOnIdle {
            assertEquals(train.id, arranged)
            fixture = fixture.copy(practices = listOf(older, train.copy(lines = listOf(Line(true, "一", "하나", emptyList())))))
        }
        ui.onNodeWithText("문장 배열로 연습").assertDoesNotExist()
    }

    @Test
    @Config(qualifiers = "w380dp-h780dp-mdpi")
    fun carouselAndUnpairedCategoryAlignWithTheFullRow() {
        val items = listOf(
            train,
            train.copy(id = "bus", title = "버스 환승", category = "교통"),
            train.copy(id = "home", title = "아침 준비", category = "일상"),
        )
        val home = PracticeFixture("ja", practices = items).catalog.home()
        ui.setContent { StudyTheme("ja") { PracticeScreen(home, {}, {}) { _, _ -> } } }

        val pager = hasScrollToIndexAction() and hasAnyAncestor(hasScrollToIndexAction())
        fun category(name: String) = ui.onNode(hasText(name) and !hasAnyAncestor(pager))
            .fetchSemanticsNode().boundsInRoot
        val (left, right) = home.categoryRows.first()
        val start = category(left.first).left
        val end = category(right.first).right
        val single = category(home.categoryRows.last().single().first)
        assertEquals(start, single.left)
        assertEquals(end, single.right)

        val cards = home.highlights
        val first = ui.onNodeWithText(cards.first().title).fetchSemanticsNode().boundsInRoot
        assertEquals(start, first.left)
        repeat(cards.lastIndex) {
            ui.onNode(pager).performTouchInput { swipeLeft(startX = width * .8f, endX = width * .2f) }
        }
        val last = ui.onNodeWithText(cards.last().title).fetchSemanticsNode().boundsInRoot
        assertEquals(end, last.right)
        assertEquals(first.width, last.width)
        ui.onNodeWithText(cards[cards.lastIndex - 1].title).assertIsDisplayed()
        ui.onNodeWithText(cards.first().title).assertIsNotDisplayed()
    }

    @Test
    @Config(qualifiers = "w320dp-h720dp-mdpi")
    @GraphicsMode(GraphicsMode.Mode.NATIVE)
    fun savedShortcutShowsAllTabsAndCountsAtLargeFontScale() {
        val selection = BrowseSelection(null, 2)
        val page = BrowseUiState(selection, PracticeCounts(false, 12, 345, 128), emptyList(), null)
        ui.setContent {
            CompositionLocalProvider(LocalDensity provides Density(1f, fontScale = 2f)) {
                StudyTheme("en") { BrowseScreen(page, selection, {}, {}, {}, {}, {}, {}) }
            }
        }
        ui.onNodeWithText("저장함").assertIsSelected()
        for (text in listOf("할 실습", "12", "완료한 실습", "345", "저장함", "128")) {
            val layouts = mutableListOf<TextLayoutResult>()
            val node = ui.onNodeWithText(text, useUnmergedTree = true).assertIsDisplayed()
            node.performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(layouts) }
            val visible = node.fetchSemanticsNode().boundsInRoot
            val layout = layouts.single()
            assertTrue(text, layout.lineCount <= if (text == "완료한 실습") 2 else 1)
            assertTrue(text, layout.getLineBottom(layout.lineCount - 1) <= visible.height)
            for (line in 0 until layout.lineCount) {
                val width = layout.getLineRight(line) - layout.getLineLeft(line)
                assertTrue("$text line $line width $width in $visible", width <= visible.width)
            }
        }
    }

    @Test
    fun newRecommendationCentersTheCardThatMovedFromFirstToMiddle() {
        val items = listOf(
            train.copy(id = "new", title = "새 실습"),
            train,
            train.copy(id = "later", title = "다음 실습"),
        )
        val cards = items.map { PracticeCard(it.id, it.title, it.category, it.coverScene()) }
        var picks by mutableStateOf(cards.drop(1))
        ui.setContent { StudyTheme("ja") { PracticeCarousel(picks) {} } }
        ui.onNodeWithText(train.title).assertIsDisplayed()
        ui.runOnIdle { picks = cards }
        val current = ui.onNodeWithText(train.title).fetchSemanticsNode().boundsInRoot
        val viewport = ui.onRoot().fetchSemanticsNode().boundsInRoot
        assertEquals(viewport.center.x, current.center.x, 1f)
    }

    @Test
    fun carouselRestoresScrolledPageUntilADifferentPracticeIsResumed() {
        val cards = List(4) { PracticeCard("p$it", "실습 $it", train.category, train.coverScene(), resume = it == 0) }
        // The home is off screen when the open event changes the next snapshot.
        var picks = cards
        val restore = StateRestorationTester(ui)
        restore.setContent { StudyTheme("ja") { PracticeCarousel(picks) {} } }
        val pager = ui.onNode(hasScrollToIndexAction())
        pager.performScrollToIndex(2)
        restore.emulateSavedInstanceStateRestore()
        ui.onNodeWithText("실습 2").assertIsDisplayed()
        ui.onNodeWithText("실습 0").assertIsNotDisplayed()
        picks = listOf(cards[2].copy(resume = true), cards[1], cards[3], cards[0])
        restore.emulateSavedInstanceStateRestore()
        ui.onNodeWithText("실습 2").assertIsDisplayed()
        ui.onNodeWithText("실습 3").assertIsNotDisplayed()
    }

    @Test
    fun returningAfterCompletionRestoresByIdAndDropsTheRemovedPage() {
        val cards = List(4) { PracticeCard("p$it", "실습 $it", train.category, train.coverScene()) }
        var picks = cards
        var opened: String? = null
        val restore = StateRestorationTester(ui)
        restore.setContent { StudyTheme("ja") { PracticeCarousel(picks) { opened = it } } }
        ui.onNode(hasScrollToIndexAction()).performScrollToIndex(2)

        // Another practice disappeared while home was off screen. The selected ID still exists.
        picks = listOf(cards[2], cards[1], cards[3])
        restore.emulateSavedInstanceStateRestore()
        ui.onNodeWithText("실습 2").assertIsDisplayed().performClick()
        ui.runOnIdle { assertEquals("p2", opened) }

        ui.onNode(hasScrollToIndexAction()).performScrollToIndex(2)
        picks = listOf(cards[1])
        restore.emulateSavedInstanceStateRestore()
        ui.onNodeWithText("실습 3").assertDoesNotExist()
        ui.onNodeWithText("실습 1").assertIsDisplayed().performClick()
        ui.runOnIdle { assertEquals("p1", opened) }
    }

    @Test
    fun shrinkingToOneCardDuringADragLeavesOnlyTheRemainingAction() {
        val cards = List(3) { PracticeCard("p$it", "실습 $it", train.category, train.coverScene()) }
        var picks by mutableStateOf(cards)
        var opened: String? = null
        ui.setContent { StudyTheme("ja") { PracticeCarousel(picks) { opened = it } } }
        val pager = ui.onNode(hasScrollToIndexAction())
        pager.performScrollToIndex(1)
        pager.performTouchInput {
            down(Offset(width * .8f, center.y))
            moveTo(Offset(width * .4f, center.y))
        }
        ui.runOnIdle { picks = cards.take(1) }
        ui.onRoot().performTouchInput { up() }
        ui.onNodeWithText("실습 1").assertDoesNotExist()
        ui.onNodeWithText("실습 2").assertDoesNotExist()
        ui.onNodeWithText("실습 0").assertIsDisplayed().performClick()
        ui.runOnIdle { assertEquals("p0", opened) }
    }

    @Test
    fun customCategoryRemainsBrowsableAfterItsLastPracticeIsCompleted() {
        val item = train.copy(category = "동네 모임")
        val state = PracticeFixture(
            "ja", practices = listOf(item, train.copy(id = "other", lang = "en")),
            progress = mapOf(item.id to Progress(item.id, firstAt = 3, lastAt = 3, completedAt = 4)),
        )
        var opened: String? = null
        ui.setContent {
            StudyTheme("ja") { PracticeScreen(state.catalog.home(), {}, {}) { name, _ -> opened = name } }
        }
        ui.onNodeWithText("여행·이동").assertDoesNotExist()
        ui.onNodeWithContentDescription("할 실습 0").assertDoesNotExist()
        ui.onNodeWithText("동네 모임").performClick()
        ui.runOnIdle { assertEquals("동네 모임", opened) }
    }

    @Test
    fun lastCategoryAndBothShortcutsRemainReachableInLongCatalog() {
        val items = (1..11).map { train.copy(id = "id$it", category = "분류 $it") }
        val state = PracticeFixture("ja", practices = items)
        val destinations = mutableListOf<Pair<String?, Int>>()
        ui.setContent {
            StudyTheme("ja") {
                PracticeScreen(state.catalog.home(), {}, {}) { name, tab -> destinations.add(name to tab) }
            }
        }
        val list = ui.onNode(hasScrollToIndexAction() and !hasAnyAncestor(hasScrollToIndexAction()))
        for (label in listOf("분류 11", "완료한 실습", "저장한 실습")) {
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
        var state by mutableStateOf(PracticeFixture("ja", practices = listOf(train, bus)))
        var opened: Pair<String, Int?>? = null
        ui.setContent {
            StudyTheme(state.lang) {
                PracticeSearchRoute(
                    state.search, " ",
                    open = { id, line -> opened = id to line },
                    bookmark = { state = state.copy(progress = mapOf(it to Progress(it, savedAt = 2))) },
                )
            }
        }
        ui.waitUntil(5_000) { ui.onAllNodesWithText(train.lines.first().text).fetchSemanticsNodes().isNotEmpty() }
        ui.onNodeWithText(train.lines.first().text).assertIsDisplayed()
        ui.runOnIdle { state = state.copy(lang = "en") }
        ui.waitUntil(5_000) { ui.onAllNodesWithText("Which bus?").fetchSemanticsNodes().isNotEmpty() }
        ui.onNodeWithText(train.lines.first().text).assertDoesNotExist()
        ui.onNodeWithContentDescription("실습 저장").assertIsOff().performClick()
        ui.waitUntil(5_000) { ui.onAllNodesWithText("Which bus?").fetchSemanticsNodes().isNotEmpty() }
        ui.onNodeWithContentDescription("실습 저장").assertIsDisplayed().assertIsOn()
        ui.onNodeWithContentDescription("학습 완료").assertDoesNotExist()
        ui.runOnIdle {
            state = state.copy(progress = mapOf(bus.id to Progress(bus.id, firstAt = 3, savedAt = 2, completedAt = 4)))
        }
        ui.waitUntil(5_000) { ui.onAllNodesWithContentDescription("학습 완료").fetchSemanticsNodes().isNotEmpty() }
        ui.onNodeWithContentDescription("학습 완료").assertIsDisplayed()
        ui.onNodeWithContentDescription("실습 저장").assertIsOn()
        ui.onNodeWithText("Which bus?").performClick()
        ui.runOnIdle { assertEquals(bus.id to null, opened) }
    }

    @Test
    fun translatedQueryShowsMatchingJapaneseLineAndOpensItsDialogue() {
        var opened: Pair<String, Int?>? = null
        val state = PracticeFixture("ja", practices = listOf(train))
        ui.setContent {
            StudyTheme("ja") {
                PracticeSearchRoute(
                    state.search, "10분",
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
        val state = PracticeFixture("ja", practices = listOf(train))
        var query by mutableStateOf("10분")
        var opened: Pair<String, Int?>? = null
        ui.setContent {
            StudyTheme("ja") {
                PracticeSearchRoute(state.search, query, open = { id, line -> opened = id to line }, bookmark = {})
            }
        }
        ui.waitUntil(10_000) { ui.onAllNodesWithText("あと十分。").fetchSemanticsNodes().isNotEmpty() }
        ui.runOnIdle { query = "no match" }
        ui.waitUntil(10_000) { ui.onAllNodesWithText("검색 결과가 없어요.").fetchSemanticsNodes().isNotEmpty() }
        ui.onNodeWithText("あと十分。").assertDoesNotExist()
        ui.runOnIdle { query = "10분" }
        ui.runOnIdle { query = "" }
        ui.waitUntil(5_000) { ui.onAllNodesWithText(train.lines.first().text).fetchSemanticsNodes().isNotEmpty() }
        ui.onNodeWithText(train.lines.first().text).performClick()
        ui.runOnIdle { assertEquals(train.id to null, opened) }
    }

    @Test
    fun changedInputHidesEarlierRowsBeforeNewResultsAreDelivered() {
        val old = PracticeSearchUiState("10분", listOf(PracticeMatch(train, train.lines[1], 1)), false, emptyMap())
        var query by mutableStateOf("10분")
        ui.setContent { StudyTheme("ja") { PracticeSearch(old, query, { _, _ -> }, {}) } }
        ui.onNodeWithText("あと十分。").assertIsDisplayed()
        ui.runOnIdle { query = "다른 검색어" }
        ui.onNodeWithText("あと十分。").assertDoesNotExist()
        ui.onNodeWithText("검색 중…").assertIsDisplayed()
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
        var state by mutableStateOf(PracticeFixture("ja", practices = listOf(train)))
        val opened = mutableListOf<String>()
        var selection by mutableStateOf(BrowseSelection(null, 0))
        ui.setContent {
            StudyTheme("ja") {
                BrowseScreen(
                    state.catalog.display(selection, emptyList()), selection,
                    back = {}, open = { opened.add(it) },
                    bookmark = { state = state.copy(progress = mapOf(it to Progress(it, savedAt = 12))) },
                    search = {}, select = { selection = BrowseSelection(null, it) },
                    sort = { selection = selection.copy(order = it) },
                )
            }
        }
        ui.waitUntil(10_000) { ui.onAllNodesWithText(train.title).fetchSemanticsNodes().isNotEmpty() }
        ui.onNodeWithContentDescription("실습 저장").assertIsOff().performClick()
        ui.onNodeWithContentDescription("실습 저장").assertIsDisplayed().assertIsOn()
        ui.onNodeWithText("저장함").performClick()
        ui.waitUntil(10_000) { ui.onAllNodesWithText(train.title).fetchSemanticsNodes().isNotEmpty() }
        ui.onNodeWithText(train.title).assertIsDisplayed()
        ui.runOnIdle { assertEquals(emptyList<String>(), opened) }
        ui.onNodeWithText("할 실습").performClick()
        ui.waitUntil(10_000) { ui.onAllNodesWithText(train.title).fetchSemanticsNodes().isNotEmpty() }
        ui.onNodeWithText(train.title).performClick()
        ui.runOnIdle { assertEquals(listOf(train.id), opened) }
    }
}
