package io.github.miinhho.study

import android.app.Application
import androidx.compose.material3.Button
import androidx.compose.material3.Text
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.click
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasScrollToIndexAction
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isSelected
import androidx.compose.ui.test.junit4.StateRestorationTester
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performScrollToNode
import io.github.miinhho.study.chat.chooseExpression
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTouchInput
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import androidx.navigation3.runtime.NavKey
import androidx.room.Room
import androidx.room.RoomDatabase
import androidx.room.withTransaction
import io.github.miinhho.study.data.StudyDatabase
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Piece
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Study
import io.github.miinhho.study.model.StudyItem
import io.github.miinhho.study.model.StudyLine
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.ThemeMode
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.navigation.Chat
import io.github.miinhho.study.navigation.SentenceSession
import io.github.miinhho.study.navigation.Home
import io.github.miinhho.study.navigation.Glyph
import io.github.miinhho.study.navigation.GlyphReview
import io.github.miinhho.study.navigation.Lesson
import io.github.miinhho.study.navigation.Review
import io.github.miinhho.study.navigation.WordDetail
import io.github.miinhho.study.navigation.Search
import io.github.miinhho.study.navigation.StudyNavigator
import io.github.miinhho.study.ui.StudyTab
import io.github.miinhho.study.ui.StudyTheme
import java.io.File
import java.util.concurrent.ConcurrentLinkedQueue
import java.util.concurrent.Executor
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.launchIn
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class NavigationTest {
    @get:Rule val ui = createComposeRule()

    private fun awaitText(label: String) {
        ui.waitUntil(10_000) { ui.onAllNodesWithText(label).fetchSemanticsNodes().isNotEmpty() }
    }

    private fun awaitDescription(label: String) {
        ui.waitUntil(10_000) { ui.onAllNodesWithContentDescription(label).fetchSemanticsNodes().isNotEmpty() }
    }

    private class Library(val context: Application, val db: StudyDatabase) {
        val repo = StudyRepository(db)
        val model = StudyViewModel(context, repo)
    }

    private fun withLibrary(queryCallback: RoomDatabase.QueryCallback? = null, test: Library.() -> Unit) {
        val context = RuntimeEnvironment.getApplication()
        val builder = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java)
        if (queryCallback != null) builder.setQueryCallback(queryCallback, Executor { it.run() })
        val library = Library(context, builder.build())
        try {
            library.test()
        } finally {
            library.model.viewModelScope.cancel()
            library.db.close()
        }
    }

    private fun start(model: StudyViewModel, lang: String = "en") {
        ui.setContent { StudyTheme(lang) { StudyApp(lang, false, model) {} } }
        awaitText("전체 보기")
    }

    @Test
    fun incompatibleDatabaseShowsPreservationGuidanceInsteadOfAnEmptyLibrary() {
        val context = RuntimeEnvironment.getApplication()
        val name = "incompatible-${java.util.UUID.randomUUID()}.db"
        fun open() = Room.databaseBuilder(context, StudyDatabase::class.java, name).build()
        val previous = open()
        runBlocking { StudyRepository(previous).changeGeneration("ja") { copy(daily = 0) } }
        previous.openHelper.writableDatabase.version += 1
        previous.close()
        val db = open()
        val model = StudyViewModel(context, StudyRepository(db))
        try {
            ui.setContent { StudyRoot(model) {} }
            val warning = "앱이나 데이터를 삭제하지 말고"
            ui.waitUntil(10_000) { ui.onAllNodesWithText(warning, substring = true).fetchSemanticsNodes().isNotEmpty() }
            ui.onNodeWithText(warning, substring = true).assertIsDisplayed()
            ui.onNodeWithText("전체 보기").assertDoesNotExist()
        } finally {
            model.viewModelScope.cancel()
            db.close()
            context.deleteDatabase(name)
        }
    }

    @Test
    fun completionReturnsOnlyAfterCommitAndOnlyFromTheOriginalVisit() = withLibrary {
        val practice = Json.decodeFromString<Practice>(File("../../contracts/practice-ja.json").readText())
        val chat = Chat(practice.id, null)
        val search = Search(false)
        val stack = mutableListOf<NavKey>(Home, search, chat)
        runBlocking {
            val nav = StudyNavigator(stack, StudyWrites(repo, this) {})
            repo.receive(practice)
            // No opening record yet. A rejected transaction leaves the user in chat.
            nav.setCompleted(chat, true)
            assertEquals(chat, stack.last())
            repo.open(practice.id)
            val pending = launch(start = CoroutineStart.UNDISPATCHED) { nav.setCompleted(chat, true) }
            assertEquals(chat, stack.last())
            nav.back()
            val reopened = chat.copy()
            nav.go(reopened)
            pending.join()
            assertTrue(db.study().progress(practice.id)?.completedAt != null)
            assertEquals(reopened, stack.last())

            nav.setCompleted(reopened, false)
            assertEquals(reopened, stack.last())
            assertEquals(null, db.study().progress(practice.id)?.completedAt)
            nav.setCompleted(reopened, true)
            assertTrue(db.study().progress(practice.id)?.completedAt != null)
            assertEquals(listOf(Home, search), stack)
        }
    }

    @Test
    fun practiceSearchOpensTheMatchingLine() = withLibrary {
        val practice = Json.decodeFromString<Practice>(File("../../contracts/practice-ja.json").readText())
        runBlocking { repo.receive(practice) }
        start(model, "ja")
        ui.onNodeWithContentDescription("검색").performClick()
        ui.onNode(hasSetTextAction()).performTextInput("急ぐ")
        ui.waitUntil(5_000) {
            ui.onAllNodesWithText(practice.lines[1].text, substring = true).fetchSemanticsNodes().isNotEmpty()
        }
        ui.onNodeWithText(practice.title).performClick()
        awaitDescription("전체 2문장 중 2번째 문장")
        ui.onNodeWithText(practice.lines[1].text).assertExists()
    }

    @Test
    fun clearingBookSearchRestoresTheCollection() = withLibrary {
        runBlocking { repo.createFolder("en", "첫인사") }
        start(model)
        ui.onNodeWithText("단어장").performClick()
        awaitText("전체 표현")
        ui.onNodeWithContentDescription("검색").performClick()
        awaitText("첫인사")
        ui.onNode(hasSetTextAction()).performTextInput("기차")
        awaitText("검색 결과가 없어요.")
        ui.onNodeWithContentDescription("검색어 지우기").performClick()
        ui.onNodeWithContentDescription("검색어 지우기").assertDoesNotExist()
        awaitText("첫인사")
    }

    @Test
    fun restoringSearchAndRepeatingBackDoesNotPopTheUnderlyingBrowser() = withLibrary {
        val restore = StateRestorationTester(ui)
        restore.setContent { StudyTheme("en") { StudyApp("en", false, model) {} } }
        awaitText("전체 보기")
        ui.onNodeWithText("전체 보기").performClick()
        awaitText("할 실습")
        ui.onNodeWithContentDescription("검색").performClick()
        ui.onNode(hasSetTextAction()).performTextInput("hello")
        restore.emulateSavedInstanceStateRestore()
        ui.onNodeWithText("hello").assertExists()
        val back = requireNotNull(
            ui.onNodeWithContentDescription("뒤로").fetchSemanticsNode().config[SemanticsActions.OnClick].action,
        )
        ui.runOnIdle { back(); back() }
        awaitText("할 실습")
        ui.onNodeWithContentDescription("뒤로").performClick()
        awaitText("전체 보기")
    }

    @Test
    fun practiceRoundTrips() {
        val reads = ConcurrentLinkedQueue<String>()
        val tables = Regex("(?i)\\b(practices|progress|generation_settings|words|events|folders)\\b")
        val callback = RoomDatabase.QueryCallback { query, _ ->
            val sql = query.trim().replace(Regex("\\s+"), " ")
            if (sql.startsWith("SELECT", true) && tables.containsMatchIn(sql)) reads.add(sql)
        }
        withLibrary(callback) {
            val lines = listOf(
                Line(false, "Wait here.", "여기서 기다려.", listOf(Usage(0, 4, "Wait", "wait", "pause", "기다리다"))),
                Line(true, "OK.", "응.", emptyList()),
            )
            runBlocking {
                repeat(12) { i ->
                    repo.receive(Practice("trip$i", "en", "외출 $i", "일상", "역 앞", i.toLong() + 1, lines))
                }
            }
            reads.clear()
            NavigationTrace().use { trace ->
                fun checkpoint(step: String, expected: Int) {
                    ui.waitForIdle()
                    val calls = trace.drain()
                    println("$step SQL=${reads.size} compose=$calls")
                    if (step == "typed") {
                        assertTrue(calls.toString(), "SearchField" in calls)
                        assertTrue(calls.toString(), "SearchScreen" !in calls && "TopBar" !in calls)
                    }
                    assertEquals("$step $reads", expected, reads.size)
                    reads.clear()
                }
                start(model, "en")
                awaitText("외출 11")
                checkpoint("home", 6) // Includes the separate study material query.
                repeat(2) { round ->
                    ui.onNodeWithContentDescription("설정").performClick()
                    awaitDescription("영어 새 실습 설정")
                    checkpoint("settings", if (round == 0) 2 else 0)
                    ui.onNodeWithContentDescription("뒤로").performClick()
                    awaitText("외출 11")
                    checkpoint("home from settings", 0)
                    ui.onNodeWithText("전체 보기").performClick()
                    awaitText("할 실습")
                    checkpoint("browse", 0)
                    ui.onNodeWithContentDescription("뒤로").performClick()
                    awaitText("외출 11")
                    checkpoint("home from browse", 0)
                    ui.onNodeWithContentDescription("검색").performClick()
                    awaitText("Wait here.")
                    checkpoint("search", 0)
                    val input = ui.onNode(hasSetTextAction())
                    input.performTextInput("외")
                    input.performTextInput("출 ")
                    input.performTextInput("11")
                    ui.waitUntil(10_000) { ui.onAllNodesWithText("Wait here.").fetchSemanticsNodes().size == 1 }
                    checkpoint("typed", 0)
                    ui.onNodeWithContentDescription("뒤로").performClick()
                    awaitText("외출 11")
                    checkpoint("home from search", 0)
                }
                // A hidden home should invalidate without executing its query. The
                // settings count confirms Room has delivered the progress change.
                ui.onNodeWithContentDescription("설정").performClick()
                awaitText("안 읽은 실습 12 / 21편")
                ui.waitForIdle()
                runBlocking { repo.open("trip11", null) }
                awaitText("안 읽은 실습 11 / 21편")
                assertTrue(reads.toString(), reads.none { it.contains("FROM progress p JOIN") })
                ui.onNodeWithContentDescription("뒤로").performClick()
                awaitText("이어하기")
                ui.onNodeWithText("외출 11").assertIsDisplayed()
                ui.onAllNodes(hasScrollToIndexAction())[0].performScrollToNode(hasContentDescription("할 실습 12"))
                ui.onNodeWithContentDescription("할 실습 12").assertIsDisplayed()
                assertEquals(reads.toString(), 1, reads.count { it.contains("FROM progress p JOIN") })
            }
        }
    }

    @Test
    fun completionShortcutAlwaysStartsOnCompletedTab() = withLibrary {
        start(model)
        ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("완료한 실습"))
        ui.onNodeWithText("완료한 실습").performScrollTo().performClick()
        awaitText("저장함")
        ui.onNodeWithText("저장함").performClick().assertIsSelected()
        ui.onNodeWithContentDescription("뒤로").performClick()
        awaitText("전체 보기")
        ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("완료한 실습"))
        ui.onNodeWithText("완료한 실습").performScrollTo().performClick()
        awaitText("할 실습")
        ui.onNodeWithText("완료한 실습").assertIsSelected()
    }

    @Test
    fun settingsOnlyReadsGenerationAndUnreadDataAfterLeavingBooks() {
        val reads = ConcurrentLinkedQueue<String>()
        val tables = Regex("""(?i)\b(?:from|join)\s+[`"]?([a-z_]+)""")
        val callback = RoomDatabase.QueryCallback { sql, _ ->
            tables.findAll(sql).forEach { reads.add(it.groupValues[1].lowercase()) }
        }
        withLibrary(callback) {
            start(model)
            assertTrue(reads.toString(), "practices" in reads)
            val unrelated = setOf("words", "folders", "memberships", "memories", "sources", "events")
            assertTrue(reads.toString(), reads.none { it in setOf("folders", "memberships", "events", "generation_settings") })

            ui.onNodeWithText("단어장").performClick()
            awaitText("전체 표현")
            assertTrue(reads.toString(), "words" in reads && "folders" in reads)
            reads.clear()
            ui.onNodeWithContentDescription("설정").performClick()
            awaitDescription("영어 새 실습 설정")
            ui.waitForIdle()
            assertTrue(reads.toString(), "generation_settings" in reads && "practices" in reads)
            assertTrue(reads.toString(), reads.none { it in unrelated })

            // Invalidate both the previous screen and the active screen, then wait for
            // the visible setting to update before checking for leaked subscriptions.
            reads.clear()
            runBlocking {
                repo.createFolder("en", "출퇴근")
                repo.changeGeneration("en") { copy(daily = 4) }
            }
            awaitText("4편")
            assertTrue(reads.toString(), reads.none { it in unrelated })
            ui.onNodeWithContentDescription("뒤로").performClick()
            awaitText("전체 표현")
            ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("출퇴근"))
            ui.onNodeWithText("출퇴근").assertIsDisplayed()
        }
    }

    @Test
    fun resendingDefaultsFromSettingsEnqueuesOnlyTheChosenLanguage() = withLibrary {
        start(model)
        ui.onNodeWithContentDescription("설정").performClick()
        awaitDescription("영어 새 실습 설정")
        ui.onNodeWithText("JA").performClick()
        awaitDescription("일본어 새 실습 설정")
        ui.onNodeWithText("후리가나").performClick()
        ui.onNodeWithContentDescription("일본어 새 실습 설정").performClick()
        ui.onNodeWithText("저장").assertIsDisplayed().performClick()
        ui.waitUntil(10_000) { runBlocking { repo.pending().isNotEmpty() } }
        val event = runBlocking { repo.pending().single() }
        assertEquals("generation", event.kind)
        assertEquals("ja", event.lang)
        assertEquals(GenerationSettings(3, 21), event.generation)
        assertTrue(runBlocking { !model.settingsFor("ja").first().furigana })
        assertTrue(runBlocking { model.settingsFor("en").first().furigana })
        ui.onNodeWithContentDescription("뒤로").performClick()
        awaitText("전체 보기")
        ui.onNodeWithText("EN").assertIsSelected()
    }

    @Test
    fun returningToTheOriginalPreservesTheReviewAndItsDetail() = withLibrary {
        val dialogue = Json.decodeFromString<Practice>(File("../../contracts/practice-ja.json").readText())
        val lesson = io.github.miinhho.study.textbook.lessons.first().lesson
        runBlocking {
            repo.receive(dialogue)
            val writes = StudyWrites(repo, this) {}
            for (source in listOf(Chat(dialogue.id, 0), Lesson(lesson.id, 0))) {
                val id = if (source is Chat) dialogue.id else lesson.id
                for (path in listOf(
                    listOf(Glyph("間"), GlyphReview("間")),
                    listOf(Glyph("間"), GlyphReview("間"), Glyph("間", reviewing = true)),
                    listOf(Review(null), WordDetail("word", reviewing = true)),
                    listOf(SentenceSession, WordDetail("word", reviewing = true)),
                )) {
                    val original = listOf<NavKey>(Home, source) + path
                    val stack = original.toMutableList()
                    val nav = StudyNavigator(stack, writes)
                    nav.openSource(id, 0)
                    assertEquals(if (source is Chat) Chat(id, 0, 1) else Lesson(id, 0, 1), stack.last())
                    nav.back()
                    assertEquals(original, stack)
                }
            }
        }
    }

    @Test
    fun reopeningTheSameWordFromTheSourceKeepsTheKanjiReview() = withLibrary {
        val lesson = io.github.miinhho.study.textbook.lessons.first().lesson
        val word = WordDetail("word", reviewing = false)
        val original = listOf<NavKey>(Home, word, Glyph("間"), GlyphReview("間"))
        val stack = original.toMutableList()
        runBlocking {
            val nav = StudyNavigator(stack, StudyWrites(repo, this) {})
            nav.openSource(lesson.id, 0)
            nav.openWord(word.id)
            val reopened = stack.last() as WordDetail
            assertEquals(word.copy(visit = 1), reopened)
            nav.leave(reopened)
            assertEquals(Lesson(lesson.id, 0), stack.last())
            nav.back()
            assertEquals(original, stack)
        }
    }

    @Test
    fun openingTheReviewedGlyphAgainFromTheOriginalKeepsTheAnswer() = withLibrary {
        val review = GlyphReview("間")
        val original = listOf<NavKey>(Home, Glyph("間"), review)
        val stack = original.toMutableList()
        runBlocking {
            val nav = StudyNavigator(stack, StudyWrites(repo, this) {})
            nav.go(Chat("ja-train", 0))
            nav.openGlyph("間")
            val detail = stack.last() as Glyph
            assertTrue(detail.reviewing)
            nav.reviewGlyph(detail, "間")
            assertEquals(original, stack)
        }
    }

    @Test
    fun sentenceReviewStartsFromASavedExpressionWithoutCompletingTheDialogue() = withLibrary {
        val core = Json.decodeFromString<Practice>(File("../../contracts/practice.json").readText())
        val practice = core.copy(
            lines = core.lines.map { it.copy(chunks = emptyList()) },
            study = Study(listOf(
                StudyLine(listOf(StudyItem(10, 17, "en:arrive", "시간에 맞추다")), emptyList(), emptyList(),
                    listOf(Piece(3, 9), Piece(10, 17))),
                StudyLine(emptyList(), emptyList(), emptyList()),
            )),
        )
        runBlocking {
            repo.receive(practice)
            repo.collect(Source(practice.id, 0, practice.lines.first().uses.single()))
        }
        start(model)
        ui.onNodeWithText("복습").assertDoesNotExist()
        ui.onNodeWithText("한자장").assertDoesNotExist()
        ui.onNodeWithText("문법").assertDoesNotExist()
        ui.onNode(hasText("문장 복습") and hasText("1개")).performScrollTo().performClick()
        awaitText(practice.lines.first().translation)
        ui.onNodeWithText("Can we").performClick()
        ui.onNodeWithText("make it").performClick()
        ui.onNodeWithText("정답 확인").performClick()
        awaitText("쉬움")
        ui.onNodeWithText("쉬움").performClick()
        awaitText("복습 완료")
        ui.onNodeWithText("마치기").performClick()
        awaitText("문장 복습 완료")
        ui.onNodeWithText("단어장").performClick()
        awaitText("복습 완료")
        ui.onNodeWithText("단어 복습").assertDoesNotExist()
    }

    @Test
    fun kanjiAndWordFromOneExampleHaveSeparateReviewCounts() = withLibrary {
        val practice = Json.decodeFromString<Practice>(File("../../contracts/practice-ja.json").readText())
        val source = Source(practice.id, 0, practice.lines.first().uses.first())
        runBlocking {
            repo.receive(practice)
            repo.collect(source)
            repo.collectKanji(source, "間", "사이 간")
        }
        start(model, "ja")
        ui.onNodeWithText("단어장").performClick()
        awaitText("단어 복습")
        ui.onNode(hasText("단어 복습") and hasText("1개")).assertExists()
        ui.onNodeWithText("한자장").performClick()
        awaitText("한자 복습")
        ui.onNode(hasText("한자 복습") and hasText("1개")).performClick()
        awaitText("정답 보기")
        ui.onNodeWithText("시간에 맞추다", substring = true).assertDoesNotExist()
        ui.onNodeWithText("정답 보기").performClick()
        awaitText("間に合う　시간에 맞추다")
        awaitText("음독")
        ui.onNodeWithText("사이 간", substring = true).assertExists()
        ui.onNodeWithText("한자 상세").performScrollTo().performClick()
        awaitText("이 한자 복습")
        awaitText("틈 간, 사이 간")
        ui.onNodeWithText("이 한자 복습").performClick()
        awaitText("다시")
        ui.onNodeWithText("정답 보기").assertDoesNotExist()
    }

    @Test
    fun grammarNeighborsCrossChaptersAndBackReturnsToTheBookmarkedContents() = withLibrary {
        val catalog = io.github.miinhho.study.textbook.lessons
        val (before, after) = catalog.zipWithNext().first { (a, b) -> a.chapter != b.chapter }
        start(model, "ja")
        ui.onNodeWithText("문법").performClick()
        awaitText(catalog.first().lesson.title)
        ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText(after.lesson.title))
        ui.onNodeWithText(after.lesson.title).performScrollTo().performClick()
        fun follow(direction: String, title: String) {
            val link = hasContentDescription(direction) and hasText(title)
            ui.onNode(hasScrollToIndexAction()).performScrollToNode(link)
            ui.onNode(link).performScrollTo().performClick()
        }
        awaitText(after.lesson.form)
        follow("이전 단원", before.lesson.goal)
        awaitText(before.lesson.form)
        follow("다음 단원", after.lesson.goal)
        awaitText(after.lesson.form)
        ui.onNodeWithContentDescription("뒤로").performClick()
        awaitText("문법")
        awaitText(after.lesson.title)
        ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("이어 읽기"))
        ui.onNode(hasText("이어 읽기") and hasText(after.lesson.title)).performClick()
        awaitText(after.lesson.form)
    }

    @Test
    fun firstBookmarkRemainsVisibleWhenItArrivesAfterTheContents() {
        val catalog = io.github.miinhho.study.textbook.lessons
        val settings = mutableStateOf(io.github.miinhho.study.model.Settings())
        ui.setContent { StudyTheme("ja") { io.github.miinhho.study.grammar.Contents(settings.value, catalog) {} } }
        ui.onNodeWithText(catalog.first().lesson.title).assertIsDisplayed()
        ui.runOnIdle { settings.value = settings.value.copy(grammarLast = catalog.first().lesson.id) }
        ui.onNodeWithText("이어 읽기").assertIsDisplayed()
    }

    @Test
    fun pendingLanguageKeepsLastBodyVisibleButInertUntilContentOrReadFailure() {
        val language = mutableStateOf("en")
        val result = mutableStateOf<Result<String>?>(Result.success("English"))
        val opened = mutableListOf<String>()
        ui.setContent {
            HomeBody(language.value, StudyTab.BOOKS, result.value, reduceMotion = false) { key, title ->
                Button({ opened.add(key) }) { Text(title) }
            }
        }
        ui.onNodeWithText("English").assertIsDisplayed()
        ui.runOnIdle {
            language.value = "ja"
            result.value = null
        }
        ui.onNodeWithText("English").assertDoesNotExist()
        ui.onNodeWithText("English", useUnmergedTree = true).assertIsDisplayed().performTouchInput { click() }
        ui.runOnIdle {
            assertTrue(opened.isEmpty())
            result.value = Result.success("Japanese")
        }
        ui.onNodeWithText("Japanese").performClick()
        ui.runOnIdle {
            assertEquals(listOf("ja:BOOKS"), opened)
            language.value = "en"
            result.value = null
        }
        ui.onNodeWithText("Japanese", useUnmergedTree = true).assertIsDisplayed()
        ui.runOnIdle { result.value = Result.failure(IllegalStateException()) }
        ui.onNodeWithText("Japanese", useUnmergedTree = true).assertDoesNotExist()
        ui.onNodeWithText("학습 기록을 열지 못했어요", substring = true).assertIsDisplayed()
    }

    @Test
    fun rapidSecondTapSupersedesFirstEvenBeforePreferencesHaveEmitted() = withLibrary {
        ui.setContent { StudyRoot(model) {} }
        awaitText("전체 보기")
        val initial = checkNotNull(model.state.value).lang
        fun tap(lang: String) = requireNotNull(
            ui.onNodeWithText(lang.uppercase()).fetchSemanticsNode().config[SemanticsActions.OnClick].action,
        )
        val other = tap(if (initial == "en") "ja" else "en")
        val original = tap(initial)
        ui.runOnIdle { other(); original() }
        ui.runOnIdle { assertEquals(initial, model.requestedLanguage) }
        ui.onNodeWithText(initial.uppercase()).assertIsSelected()
        ui.onNodeWithText("전체 보기").assertIsDisplayed()
    }

    @Test
    fun japaneseOnlyTabSurvivesAnEnglishVisitUntilAnExplicitTabChange() = withLibrary {
        ui.setContent {
            val state by model.state.collectAsStateWithLifecycle()
            state?.let { StudyTheme(it.lang) { StudyApp(it.lang, true, model) {} } }
        }
        awaitText("전체 보기")
        ui.onNodeWithText("EN").performClick()
        ui.waitUntil(10_000) { ui.onAllNodesWithText("문법").fetchSemanticsNodes().isEmpty() }
        ui.onNodeWithText("단어장").performClick()
        awaitText("실습 둘러보기")
        ui.onNodeWithText("JA").performClick()
        awaitText("문법")
        ui.onNode(hasText("단어장") and isSelected()).assertExists()
        ui.onNodeWithText("문법").performClick()
        val title = io.github.miinhho.study.textbook.lessons.first().lesson.title
        awaitText(title)
        ui.onNodeWithText("즐겨찾기").assertDoesNotExist()
        ui.onNodeWithText(title).performClick()
        awaitDescription("뒤로")
        ui.onNodeWithContentDescription("뒤로").performClick()
        awaitText("이어 읽기")
        ui.onNodeWithText("EN").performClick()
        awaitText("실습 둘러보기")
        ui.onNodeWithText("JA").performClick()
        awaitText("이어 읽기")
        ui.onNode(hasText("문법") and isSelected()).assertExists()
        ui.onNodeWithText("EN").performClick()
        awaitText("실습 둘러보기")
        ui.onNodeWithText("실습 둘러보기").performClick()
        awaitText("전체 보기")
        ui.onNodeWithText("JA").performClick()
        awaitText("문법")
        ui.onNode(hasText("실습") and isSelected()).assertExists()
    }

    @Test
    fun folderReviewIsScopedAndTheAllWordsActionIncludesOtherCards() = withLibrary {
        val practice = Json.decodeFromString<Practice>(File("../../contracts/practice.json").readText())
        runBlocking {
            repo.receive(practice)
            val line = practice.lines.first()
            val saved = repo.collect(Source(practice.id, 0, line.uses.single()))
            repo.createFolder("en", "기차 여행", saved)
            repo.collect(Source(practice.id, 0, line.chunks.first()))
        }
        start(model)
        ui.onNodeWithText("단어장").performClick()
        awaitText("기차 여행")
        ui.onNode(hasText("단어 복습") and hasText("2개")).assertExists()
        ui.onNodeWithText("기차 여행").performClick()
        awaitText("복습 1개")
        ui.onNodeWithText("복습 1개").performClick()
        awaitText("정답 보기")
        ui.onNodeWithText("make it").assertExists()
        ui.onNodeWithText("기차 여행 복습").assertExists()
        ui.onNodeWithContentDescription("뒤로").performClick()
        awaitText("복습 1개")
        ui.onNodeWithContentDescription("뒤로").performClick()
        awaitText("전체 표현")
        ui.onNodeWithText("전체 표현").performClick()
        awaitText("복습 2개")
        ui.onNodeWithText("복습 2개").performClick()
        awaitText("정답 보기")
    }

    @Test
    fun hardRatingFromReviewReachesTheCollectedWord() = withLibrary {
        val practice = Json.decodeFromString<Practice>(File("../../contracts/practice.json").readText())
        val wordId = runBlocking {
            repo.receive(practice)
            repo.collect(Source(practice.id, 0, practice.lines.first().uses.single()))
        }
        start(model)
        ui.onNodeWithText("단어장").performClick()
        awaitText("단어 복습")
        ui.onNode(hasText("단어 복습") and hasText("1개")).performClick()
        awaitText("정답 보기")
        ui.onNodeWithText("정답 보기").performClick()
        awaitText("어려움")
        ui.onNodeWithText("어려움").performClick()
        ui.waitUntil(10_000) { runBlocking { db.study().memory(wordId)?.rating == 2 } }
    }

    @Test
    fun sourceLinkRestoresTheCursorUntilExplicitlyOpenedAgain() = withLibrary {
        val use = Usage(0, 4, "Wait", "wait", "pause", "기다리다")
        val line = Line(false, "Wait here.", "여기서 기다려.", listOf(use))
        val practice = Practice("p", "en", "약속", "일상", "역 앞", 1, listOf(line, Line(true, "OK.", "알았어.", emptyList())))
        fun storedLine() = runBlocking { db.withTransaction { db.study().progress(practice.id)?.line } }
        runBlocking {
            repo.receive(practice)
            repo.collect(Source(practice.id, 0, use))
            repo.open(practice.id, 1)
        }
        start(model)
        ui.onNodeWithText("단어장").performClick()
        awaitText("단어 복습")
        ui.onNode(hasText("단어 복습") and hasText("1개")).performClick()
        awaitText("정답 보기")
        ui.onNodeWithText("정답 보기").performClick()
        awaitText("원문 보기")
        ui.onNodeWithText("원문 보기").performScrollTo().performClick()
        awaitDescription("전체 2문장 중 1번째 문장")
        ui.waitUntil(10_000) { storedLine() == 0 }
        ui.onNodeWithContentDescription("다음 문장").performClick()
        ui.onNodeWithContentDescription("학습 설정").performClick()
        awaitDescription("영어 새 실습 설정")
        ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("시스템"))
        ui.onNodeWithContentDescription("뒤로").performClick()
        awaitDescription("전체 2문장 중 2번째 문장")
        ui.waitUntil(10_000) { storedLine() == 1 }
        ui.onNodeWithContentDescription("재생").assertExists()
        ui.onNodeWithText(line.text).chooseExpression(0, 4)
        awaitText("저장됨 · 단어장 분류")
        ui.onNodeWithText(use.lemma).performClick()
        awaitText("원문 보기")
        ui.onNodeWithText("원문 보기").performScrollTo().performClick()
        awaitDescription("전체 2문장 중 1번째 문장")
        ui.waitUntil(10_000) { storedLine() == 0 }
        ui.onNodeWithContentDescription("뒤로").performClick()
        awaitText("다시")
        ui.onNodeWithText("좋음").assertExists()
    }

    @Test
    fun recoveredLanguageLeavesTheFallbackDialogueAndShowsItsOwnHome() = withLibrary {
        val english = Json.decodeFromString<Practice>(File("../../contracts/practice.json").readText())
        runBlocking { repo.receive(english) }
        val lang = mutableStateOf("en")
        ui.setContent { StudyTheme(lang.value) { StudyApp(lang.value, false, model) {} } }
        awaitText("전체 보기")
        ui.onNodeWithContentDescription("검색").performClick()
        awaitText(english.title)
        ui.onNodeWithText(english.title).performClick()
        awaitDescription("다음 문장")
        ui.onNodeWithText(english.lines.first().text).assertExists()

        ui.runOnIdle { lang.value = "ja" }
        awaitText("전체 보기")
        ui.onNodeWithText("JA").assertIsSelected()
    }

    @Test
    fun themeAppliesToBothLanguagesAfterRestart() = withLibrary {
        ui.setContent { StudyRoot(model) {} }
        awaitText("전체 보기")
        ui.onNodeWithText("EN").performClick()
        ui.waitUntil(10_000) {
            ui.onAllNodes(hasText("EN") and isSelected()).fetchSemanticsNodes().isNotEmpty()
        }
        ui.onNodeWithContentDescription("설정").performClick()
        awaitDescription("영어 새 실습 설정")
        ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("시스템"))
        ui.onNodeWithText("시스템").assertIsSelected()
        ui.onNodeWithText("다크").performClick()
        ui.waitUntil(10_000) { ui.runOnIdle { model.state.value?.theme == ThemeMode.DARK } }
        ui.waitUntil(10_000) {
            ui.onAllNodes(hasText("다크") and isSelected()).fetchSemanticsNodes().isNotEmpty()
        }
        ui.onNodeWithContentDescription("뒤로").performClick()
        awaitText("전체 보기")
        ui.onNodeWithText("JA").performClick()
        ui.waitUntil(10_000) { ui.runOnIdle { model.state.value?.lang == "ja" } }
        val restored = StudyViewModel(context, repo)
        try {
            val observation = restored.state.launchIn(restored.viewModelScope)
            ui.waitUntil(10_000) { ui.runOnIdle { restored.state.value != null } }
            val state = checkNotNull(restored.state.value)
            observation.cancel()
            assertEquals("ja", state.lang)
            assertEquals(ThemeMode.DARK, state.theme)
        } finally {
            restored.viewModelScope.cancel()
        }
    }

    @Test
    fun languageSwitchKeepsTabAndOpensOnlyTheChosenPractice() = withLibrary {
        val p = Json.decodeFromString<Practice>(File("../../contracts/practice-ja.json").readText())
        runBlocking { repo.receive(p) }
        ui.setContent {
            val state by model.state.collectAsStateWithLifecycle()
            state?.let { StudyTheme(it.lang) { StudyApp(it.lang, it.reduceMotion, model) {} } }
        }
        awaitText("전체 보기")
        val japaneseBefore = runBlocking { model.settingsFor("ja").first() }
        ui.runOnIdle {
            model.change("en") { copy(translation = false) }
            model.change("en") { copy(speed = nextSpeed()) }
        }
        ui.waitUntil(10_000) {
            ui.runOnIdle { runBlocking { model.settingsFor("en").first() } == Settings(translation = false, speed = 1.2f) }
        }
        ui.onNodeWithText("단어장").performClick()
        awaitText("전체 표현")
        ui.onNodeWithText("JA").performClick()
        ui.waitUntil(10_000) { ui.runOnIdle { model.state.value?.lang == "ja" } }
        awaitText("전체 표현")
        ui.onNodeWithText("JA").assertIsSelected()
        assertEquals(japaneseBefore, runBlocking { model.settingsFor("ja").first() })
        ui.onNodeWithText("실습").performClick()
        awaitText("전체 보기")
        ui.onNodeWithContentDescription("검색").performClick()
        awaitText(p.title)
        ui.onNodeWithText(p.title).performClick()
        awaitDescription("다음 문장")
        ui.onNodeWithText("🚆 間に合う？").assertExists()
        ui.waitUntil(10_000) { runBlocking { repo.queries.progress("ja").first()[p.id]?.firstAt != null } }
        ui.onNodeWithContentDescription("뒤로").performClick()
        awaitText("검색")
    }
}
