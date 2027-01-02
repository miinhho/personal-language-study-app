package io.github.miinhho.study.books

import io.github.miinhho.study.ui.WordRow
import io.github.miinhho.study.ui.label

import android.app.Application
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.height
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.state.ToggleableState
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertIsOff
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.hasScrollToIndexAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.StateRestorationTester
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollToIndex
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.unit.dp
import androidx.room.Room
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.data.SearchEntry
import io.github.miinhho.study.data.SearchExample
import io.github.miinhho.study.data.SearchLine
import io.github.miinhho.study.data.FolderRow
import io.github.miinhho.study.data.FolderSummary
import io.github.miinhho.study.data.MembershipRow
import io.github.miinhho.study.data.MemoryRow
import io.github.miinhho.study.data.StudyDatabase
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.data.WordRow
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Folder
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.ReviewPhase
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.StudyItem
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.ui.StudyTheme
import java.time.LocalDate
import java.time.ZoneId
import java.util.concurrent.atomic.AtomicInteger
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.flow.onStart
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class BooksUiTest {
    @get:Rule
    val ui = createComposeRule()

    private fun awaitResult(label: String) {
        ui.waitUntil(5_000) { ui.onAllNodesWithText(label).fetchSemanticsNodes().isNotEmpty() }
        ui.onNodeWithText(label).assertIsDisplayed()
    }

    private data class SearchData(
        val lang: String,
        val words: List<Word> = emptyList(),
        val folders: List<FolderSummary> = emptyList(),
        val practices: List<Practice> = emptyList(),
    )

    @Composable
    private fun SearchFixture(
        data: SearchData,
        term: String,
        folder: (String?) -> Unit,
        word: (String) -> Unit,
    ) {
        val state by rememberUpdatedState(data)
        val model = remember(data.lang) {
            BookSearchViewModel(
                data.lang,
                snapshotFlow { state.words.map { it.label() } },
                snapshotFlow {
                    state.words.map { word ->
                        SearchEntry(word.label(), word.sources.map { source ->
                            val practice = state.practices.find { it.id == source.practiceId }
                            val line = practice?.lines?.getOrNull(source.line)
                            SearchExample(source.usage, line?.let { SearchLine(it.text, it.translation) })
                        })
                    }
                },
                snapshotFlow { state.folders },
            )
        }
        BookSearchRoute(model, term, folder, word)
    }

    @Test fun listPairsReadingAndMeaningWithTheDisplayedFormOnly() {
        val usage = Usage(0, 3, "拭けば", "拭く", "wipe", "닦으면")
        val item = StudyItem(0, 3, "wipe", reading = "ふけば", lemmaReading = "ふく")
        val original = Source("kitchen", 0, usage, item)
        var source by mutableStateOf(original)
        ui.setContent {
            StudyTheme("ja") {
                val entry = word.copy(lemma = source.usage.lemma, sources = listOf(source))
                io.github.miinhho.study.ui.WordRow(entry.label()) {}
            }
        }
        ui.onNodeWithText("拭けば").assertExists()
        ui.onNodeWithText("ふけば").assertExists()
        ui.onNodeWithText("닦으면").assertExists()
        ui.runOnIdle { source = original.copy(study = item.copy(baseMeaning = "닦다")) }
        ui.onNodeWithText("拭く").assertExists()
        ui.onNodeWithText("ふく").assertExists()
        ui.onNodeWithText("닦다").assertExists()
        ui.onNodeWithText("닦으면").assertDoesNotExist()
        ui.runOnIdle {
            source = original.copy(usage = usage.copy(sense = "manual:selection", meaning = "테이블을 닦으면 돼?"), study = null)
        }
        ui.onNodeWithText("拭けば").assertExists()
        ui.onNodeWithText("테이블을 닦으면 돼?", substring = true).assertDoesNotExist()
    }

    private val word = Word("w", "ja", "向かう", "towards", "향하다", 1, "2026-12-20", emptyList())

    @Test
    fun folderReviewTracksTimeAndMembershipWithoutReopeningTheFolder() {
        val db = Room.inMemoryDatabaseBuilder(RuntimeEnvironment.getApplication(), StudyDatabase::class.java).build()
        var showing by mutableStateOf(true)
        val now = MutableStateFlow(0L)
        val folder = FolderRow("f", "ja", "여행")
        var reviewed: String? = null
        try {
            val dao = db.study()
            runBlocking {
                with(word) { dao.insert(WordRow(id, lang, lemma, sense, meaning, collectedAt, day)) }
                dao.create(folder)
                dao.insert(MembershipRow(folder.id, word.id))
            }
            val vm = FolderViewModel("ja", StudyRepository(db).queries, now, folder.id)
            ui.setContent {
                if (showing) StudyTheme("ja") {
                    FolderRoute(vm, folder.id, {}, {}, { reviewed = it?.id }, { _, _ -> }, {}, {})
                }
            }
            awaitResult(word.lemma)
            awaitResult("복습 완료")
            now.value = word.collectedAt
            awaitResult("복습 1개")
            val scheduled = Memory(
                word.id, stability = 1.0, difficulty = 5.0, lastReview = now.value,
                due = now.value + 86_400_000L, rating = 3, phase = ReviewPhase.REVIEW,
            )
            runBlocking { dao.save(MemoryRow(scheduled)) }
            awaitResult("복습 완료")
            now.value = scheduled.due - 600_000L
            val missed = scheduled.copy(
                lastReview = now.value, rating = 1, phase = ReviewPhase.RELEARNING,
            )
            runBlocking { dao.save(MemoryRow(missed)) }
            awaitResult("복습 1개")
            ui.onNodeWithText("복습 1개").performClick()
            ui.runOnIdle { assertEquals(folder.id, reviewed) }
            runBlocking { dao.remove(folder.id, word.id) }
            awaitResult("아직 저장한 표현이 없어요.")
            ui.onNodeWithText("복습 1개").assertDoesNotExist()
            ui.onNodeWithText(word.lemma).assertDoesNotExist()
        } finally {
            ui.runOnIdle { showing = false }
            ui.waitForIdle()
            db.close()
        }
    }

    @Test
    fun unmatchedQueryShowsCollectionHintOnlyWhileThereIsNothingToSearch() {
        var state by mutableStateOf(SearchData("ja"))
        ui.setContent { StudyTheme("ja") { SearchFixture(state, "乗る", {}, {}) } }
        awaitResult("저장한 표현이 없어요.")
        ui.onNodeWithText("검색 결과가 없어요.").assertDoesNotExist()
        ui.runOnIdle { state = state.copy(words = listOf(word)) }
        awaitResult("검색 결과가 없어요.")
        ui.onNodeWithText("저장한 표현이 없어요.").assertDoesNotExist()
    }

    @Test
    fun searchingALaterFormShowsItsOwnGlossAndOpensTheSharedCollection() {
        val first = Usage(2, 6, "乗りたい", "乗る", "ride", "타고 싶다", baseMeaning = "타다")
        val later = Usage(2, 5, "乗った", "乗る", "ride", "탔다")
        val practice = Practice(
            "trip", "ja", "드라이브", "교통", "차를 타다", 1,
            listOf(
                Line(true, "車に乗りたい。", "차를 타고 싶어.", listOf(first)),
                Line(false, "車に乗った。", "차에 탔어.", listOf(later)),
            ),
        )
        val entry = word.copy(
            lemma = first.lemma, sense = first.sense, meaning = first.meaning,
            sources = listOf(Source("trip", 0, first), Source("trip", 1, later)),
        )
        val state = SearchData("ja", practices = listOf(practice), words = listOf(entry))
        var query by mutableStateOf("乗る")
        var selected by mutableStateOf<String?>(null)
        ui.setContent {
            StudyTheme("ja") {
                if (selected == null) SearchFixture(state, query, {}, { selected = it })
                else WordContent(
                    wordDetails(entry, listOf(practice), emptyMap()), entry, {}, {}, { _, _ -> }, { _, _ -> }, { _, _ -> },
                )
            }
        }
        awaitResult("乗る")
        ui.onNodeWithText("乗りたい · 타고 싶다").assertIsDisplayed()
        ui.runOnIdle { query = "타다" }
        awaitResult("타다")
        for (term in listOf("乗った", "탔다", "탔어")) {
            ui.runOnIdle { query = term }
            awaitResult("乗った · 탔다")
            ui.onNodeWithText("乗る").assertIsDisplayed()
            ui.onNodeWithText("乗りたい · 타고 싶다").assertDoesNotExist()
        }
        ui.onNodeWithText("乗った · 탔다").performClick()
        ui.runOnIdle { assertEquals(entry.id, selected) }
        ui.onNodeWithContentDescription("단어장 분류").assertIsDisplayed()
        ui.onNodeWithText("乗る").assertIsDisplayed()
        ui.onNodeWithText("타다").assertIsDisplayed()
        ui.onNodeWithText("乗りたい · 타고 싶다").assertDoesNotExist()
        ui.onNodeWithText("차를 타고 싶어.").assertIsDisplayed()
        ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("차에 탔어."))
        ui.onNodeWithText("차에 탔어.").assertIsDisplayed()
        ui.onNodeWithText("乗った · 탔다").assertDoesNotExist()
    }

    @Test
    fun pickerKeepsFoldersAndDoneReachableForLongManualSelections() {
        val longWord = word.copy(lemma = "すぐに駅に向かいます。".repeat(40))
        val state = WordSheetUiState(longWord, listOf(Folder("a", "일상")))
        var selected = ""
        ui.setContent {
            StudyTheme("ja") {
                Box(Modifier.height(240.dp)) {
                    WordContent(
                        state, longWord, {}, close = {}, open = { _, _ -> },
                        toggle = { folder, _ -> selected = folder }, create = { _, _ -> },
                    )
                }
            }
        }
        ui.onNodeWithText("완료").assertIsDisplayed()
        ui.onNode(hasScrollToIndexAction()).performScrollToIndex(1)
        ui.onNodeWithText("일상").assertIsDisplayed().performClick()
        ui.runOnIdle { assertEquals("a", selected) }
    }

    @Test
    fun changingSearchStartsAtFirstResultEvenIfTheOldTopWordStillMatches() {
        var query by mutableStateOf("")
        val state = SearchData("ja", words = List(60) { word.copy(id = "w$it", lemma = "向かう $it") })
        ui.setContent {
            StudyTheme("ja") { SearchFixture(state, query, {}, {}) }
        }
        awaitResult("向かう 0")
        ui.onNode(hasScrollToIndexAction()).performScrollToIndex(30)
        ui.onNodeWithText("向かう 30").assertIsDisplayed()
        ui.runOnIdle { query = "向かう" }
        awaitResult("向かう 0")
    }

    @Test
    fun updatingResultsPreservesScrollButReplacingTheQueryDropsEarlierMatches() {
        val words = List(60) { word.copy(id = "w$it", lemma = "向かう $it") }
        var state by mutableStateOf(SearchData("ja", words = words))
        var query by mutableStateOf("向かう")
        ui.setContent { StudyTheme("ja") { SearchFixture(state, query, {}, {}) } }
        awaitResult("向かう 0")
        ui.onNode(hasScrollToIndexAction()).performScrollToIndex(30)
        ui.onNodeWithText("向かう 30").assertIsDisplayed()
        ui.runOnIdle {
            state = state.copy(words = words.mapIndexed { i, item ->
                if (i == 30) item.copy(lemma = "駅へ向かう") else item
            })
        }
        awaitResult("駅へ向かう")
        ui.runOnIdle { query = "向かう 1" }
        ui.onNodeWithText("駅へ向かう").assertDoesNotExist()
        ui.runOnIdle { query = "向かう 2" }
        awaitResult("向かう 2")
        ui.onNodeWithText("向かう 1").assertDoesNotExist()
    }

    @Test
    fun todayFollowsMidnightButAnExplicitPastDayStaysSelected() {
        val start = LocalDate.parse("2026-12-31")
        fun at(days: Long) = start.plusDays(days).atStartOfDay(ZoneId.systemDefault()).toInstant().toEpochMilli()
        val history = BookHistory(emptyList(), emptyList(), emptyList())
        var now by mutableStateOf(at(0))
        ui.setContent {
            StudyTheme("ja") { CalendarScreen(CalendarUiState("ja", localDay(now), history), {}, {}, { _, _ -> }) }
        }
        ui.onNodeWithText("2026년 12월").assertIsDisplayed()
        ui.runOnIdle { now = at(1) }
        ui.onNodeWithText("2027년 1월").assertIsDisplayed()
        ui.onNodeWithContentDescription("이전 달").performClick()
        ui.runOnIdle { now = at(2) }
        ui.onNodeWithText("2026년 12월").assertIsDisplayed()
        ui.onNodeWithText("오늘").performClick()
        ui.onNodeWithText("2027년 1월").assertIsDisplayed()
    }

    @Test
    fun wordDetailPickerReflectsChangesToEachMembershipIndependently() {
        val folders = MutableStateFlow(listOf(Folder("a", "일상", setOf("w")), Folder("b", "여행")))
        val detailReads = AtomicInteger()
        val practices = MutableStateFlow(emptyList<Practice>())
        val progress = MutableStateFlow(emptyMap<String, Progress>())
        val model = WordSheetViewModel(
            flowOf(word),
            folders,
            practices.onStart { detailReads.incrementAndGet() },
            progress,
        )
        val changes = mutableListOf<Pair<String, String>>()
        val restore = StateRestorationTester(ui)
        restore.setContent {
            StudyTheme("ja") {
                var picker by rememberSaveable { mutableStateOf(false) }
                val state = remember { model.state(snapshotFlow { picker }) }
                ScreenState(state) { item ->
                    WordContent(
                        item, word, { picker = true }, close = {}, open = { _, _ -> },
                        toggle = { id, entry ->
                            changes.add(id to entry)
                            folders.value = folders.value.map {
                                if (it.id != id) it
                                else if (entry in it.wordIds) it.copy(wordIds = it.wordIds - entry)
                                else it.copy(wordIds = it.wordIds + entry)
                            }
                        },
                        create = { _, _ -> },
                    )
                }
            }
        }
        awaitResult(word.lemma)
        assertEquals(0, folders.subscriptionCount.value)
        assertEquals(1, practices.subscriptionCount.value)
        assertEquals(1, progress.subscriptionCount.value)
        ui.onNodeWithContentDescription("단어장 분류").performClick()
        awaitResult("전체 표현에 저장됨")
        awaitResult("여행")
        assertEquals(0, practices.subscriptionCount.value)
        assertEquals(0, progress.subscriptionCount.value)
        assertEquals(1, folders.subscriptionCount.value)
        ui.onNodeWithText("여행").assertIsOff().performClick()
        restore.emulateSavedInstanceStateRestore()
        awaitResult("여행")
        ui.onNodeWithText("여행").assertIsOn()
        assertEquals(1, detailReads.get())
        ui.onNodeWithText("일상").assertIsOn().performClick()
        ui.waitUntil(5_000) {
            ui.onNodeWithText("일상").fetchSemanticsNode().config[SemanticsProperties.ToggleableState] == ToggleableState.Off
        }
        ui.onNodeWithText("여행").assertIsOn()
        ui.runOnIdle { assertEquals(listOf("b" to "w", "a" to "w"), changes) }
    }

    @Test
    fun calendarDisablesTomorrowAndOpensReviewsOnAnOtherwiseEmptyDay() {
        val today = LocalDate.parse("2026-12-25")
        val now = today.atStartOfDay(ZoneId.systemDefault()).toInstant().toEpochMilli()
        val history = BookHistory(
            words = listOf(word.label()), practices = emptyList(),
            events = listOf(Event("e", "ja", "grade", now - 1L, "2026-12-24", wordId = word.id)),
        )
        var selected = ""
        ui.setContent {
            StudyTheme("ja") { CalendarScreen(CalendarUiState("ja", today, history), {}, { selected = it }, { _, _ -> }) }
        }
        ui.onNodeWithContentDescription("2026년 12월 26일", substring = true).assertIsNotEnabled()
        ui.onNodeWithContentDescription("수집 0개, 학습 기록 있음", substring = true).performClick()
        ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("向かう"))
        ui.onNodeWithText("向かう").performClick()
        ui.runOnIdle { assertEquals(word.id, selected) }
    }
}
