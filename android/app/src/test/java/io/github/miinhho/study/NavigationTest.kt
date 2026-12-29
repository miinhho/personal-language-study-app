package io.github.miinhho.study

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.hasScrollToIndexAction
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTextInput
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import androidx.room.Room
import androidx.room.withTransaction
import io.github.miinhho.study.data.StudyDatabase
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.model.Folder
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.StudyState
import io.github.miinhho.study.model.ThemeMode
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.ui.SearchScreen
import io.github.miinhho.study.ui.SettingsScreen
import io.github.miinhho.study.ui.StudyTheme
import java.io.File
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.launchIn
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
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

    @Test
    fun incompatibleDatabaseShowsPreservationGuidanceInsteadOfAnEmptyLibrary() {
        val context = RuntimeEnvironment.getApplication()
        val name = "incompatible-${java.util.UUID.randomUUID()}.db"
        fun open() = Room.databaseBuilder(context, StudyDatabase::class.java, name).build()
        val previous = open()
        runBlocking { StudyRepository(previous).changeGeneration("ja") { copy(daily = 0) } }
        previous.openHelper.writableDatabase.version = 3
        previous.close()
        val db = open()
        val model = StudyViewModel(context, StudyRepository(db))
        try {
            ui.setContent { StudyRoot(model) {} }
            val warning = "앱이나 데이터를 삭제하지 말고"
            ui.waitUntil(10_000) { ui.onAllNodesWithText(warning, substring = true).fetchSemanticsNodes().isNotEmpty() }
            ui.onNodeWithText(warning, substring = true).assertIsDisplayed()
            ui.onNodeWithText("전체 탐색").assertDoesNotExist()
        } finally {
            model.viewModelScope.cancel()
            db.close()
            context.deleteDatabase(name)
        }
    }

    @Test
    fun practiceSearchOpensTheMatchingLine() {
        val context = RuntimeEnvironment.getApplication()
        val db = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        val repo = StudyRepository(db)
        val model = StudyViewModel(context, repo)
        val practice = Json.decodeFromString<Practice>(File("../../contracts/practice-ja.json").readText())
        try {
            val state = runBlocking {
                repo.receive(practice)
                repo.observe("ja").first()
            }
            ui.setContent { StudyTheme("ja") { StudyApp(rememberUpdatedState(state), model) {} } }
            ui.onNodeWithContentDescription("검색").performClick()
            ui.onNode(hasSetTextAction()).performTextInput("急ぐ")
            ui.waitUntil(5_000) {
                ui.onAllNodesWithText(practice.lines[1].text, substring = true).fetchSemanticsNodes().isNotEmpty()
            }
            ui.onNodeWithText(practice.title).performClick()
            ui.onNodeWithContentDescription("전체 2문장 중 2번째 문장").assertExists()
            ui.onNodeWithText(practice.lines[1].text).assertExists()
        } finally {
            model.viewModelScope.cancel()
            db.close()
        }
    }

    @Test
    fun clearingBookSearchRestoresTheCollection() {
        val state = StudyState(folders = listOf(Folder("greetings", "첫인사")))
        ui.setContent { StudyTheme("en") { SearchScreen(state, true, {}, { _, _ -> }, {}, {}, {}) } }
        ui.onNodeWithText("첫인사").assertExists()
        ui.onNode(hasSetTextAction()).performTextInput("기차")
        ui.waitUntil(5_000) { ui.onAllNodesWithText("검색 결과가 없어요.").fetchSemanticsNodes().isNotEmpty() }
        ui.onNodeWithContentDescription("검색어 지우기").performClick()
        ui.onNodeWithContentDescription("검색어 지우기").assertDoesNotExist()
        ui.onNodeWithText("첫인사").assertExists()
    }

    @Test
    fun restoringSearchAndRepeatingBackDoesNotPopTheUnderlyingBrowser() {
        val context = RuntimeEnvironment.getApplication()
        val db = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        val model = StudyViewModel(context, StudyRepository(db))
        val restore = androidx.compose.ui.test.junit4.StateRestorationTester(ui)
        try {
            val state = StudyState()
            restore.setContent { StudyTheme("en") { StudyApp(rememberUpdatedState(state), model) {} } }
            ui.onNodeWithText("전체 탐색").performClick()
            ui.onNodeWithContentDescription("검색").performClick()
            ui.onNode(hasSetTextAction()).performTextInput("hello")
            restore.emulateSavedInstanceStateRestore()
            ui.onNodeWithText("hello").assertExists()
            val back = requireNotNull(
                ui.onNodeWithContentDescription("뒤로").fetchSemanticsNode().config[SemanticsActions.OnClick].action,
            )
            ui.runOnIdle { back(); back() }
            ui.onNodeWithText("본 실습").assertExists()
            ui.onNodeWithContentDescription("뒤로").performClick()
            ui.onNodeWithText("전체 탐색").assertExists()
        } finally {
            model.viewModelScope.cancel()
            db.close()
        }
    }

    @Test
    fun historyShortcutAlwaysStartsOnSeenTab() {
        val context = RuntimeEnvironment.getApplication()
        val db = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        val model = StudyViewModel(context, StudyRepository(db))
        try {
            ui.setContent { StudyTheme("en") { StudyApp(rememberUpdatedState(StudyState()), model) {} } }
            ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("학습 기록"))
            ui.onNodeWithText("학습 기록").performScrollTo().performClick()
            ui.onNodeWithText("저장함").performClick().assertIsSelected()
            ui.onNodeWithContentDescription("뒤로").performClick()
            ui.onNodeWithText("학습 기록").performScrollTo().performClick()
            ui.onNodeWithText("본 실습").assertIsSelected()
        } finally {
            model.viewModelScope.cancel()
            db.close()
        }
    }

    @Test
    fun setupUidAppearsOnlyAfterIdentification() {
        val uid = mutableStateOf<String?>(null)
        ui.setContent {
            StudyTheme("en") {
                SettingsScreen(StudyState(), "로그인", {}, {}, { _, _ -> }, { uid.value = "local-test-owner" }, uid.value)
            }
        }
        ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("동기화"))
        ui.onNodeWithText("local-test-owner").assertDoesNotExist()
        ui.onNodeWithText("동기화").performScrollTo().performClick()
        ui.onNodeWithText("local-test-owner").performScrollTo().assertIsDisplayed()
    }

    @Test
    fun resendingDefaultsFromSettingsEnqueuesOnlyTheChosenLanguage() {
        val context = RuntimeEnvironment.getApplication()
        val db = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        val repo = StudyRepository(db)
        val model = StudyViewModel(context, repo)
        try {
            ui.setContent { StudyTheme("en") { StudyApp(rememberUpdatedState(StudyState()), model) {} } }
            ui.onNodeWithContentDescription("설정").performClick()
            ui.onNodeWithText("일본어 · 하루 목표 3편").performScrollTo().performClick()
            ui.onNodeWithText("다시 보내기").assertIsDisplayed().performClick()
            ui.waitForIdle()
            val event = runBlocking { db.withTransaction { repo.pending().single() } }
            assertEquals("generation", event.kind)
            assertEquals("ja", event.lang)
            assertEquals(GenerationSettings(3, 21), event.generation)
        } finally {
            model.viewModelScope.cancel()
            db.close()
        }
    }

    @Test
    fun hardRatingFromReviewReachesTheCollectedWord() {
        val context = RuntimeEnvironment.getApplication()
        val db = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        val repo = StudyRepository(db)
        val model = StudyViewModel(context, repo)
        try {
            val practice = Json.decodeFromString<Practice>(File("../../contracts/practice.json").readText())
            val state = runBlocking {
                repo.receive(practice)
                repo.collect(Source(practice.id, 0, practice.lines.first().uses.single()))
                repo.observe("en").first()
            }
            ui.setContent { StudyTheme("en") { StudyApp(rememberUpdatedState(state), model) {} } }
            ui.onNodeWithText("단어장").performClick()
            ui.onNodeWithContentDescription("복습 1개").performClick()
            ui.onNodeWithText("정답 보기").performClick()
            ui.onNodeWithText("어려움").performClick()
            ui.waitForIdle()
            val saved = runBlocking { db.withTransaction { db.study().memory(state.words.single().id) } }
            assertEquals(2, saved?.rating)
        } finally {
            model.viewModelScope.cancel()
            db.close()
        }
    }

    @Test
    fun sourceLinkRestoresTheCursorUntilExplicitlyOpenedAgain() {
        val context = RuntimeEnvironment.getApplication()
        val db = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        val repo = StudyRepository(db)
        val model = StudyViewModel(context, repo)
        val use = Usage(0, 4, "Wait", "wait", "pause", "기다리다")
        val line = Line(false, "Wait here.", "여기서 기다려.", listOf(use))
        val practice = Practice("p", "en", "약속", "일상", "역 앞", 1, listOf(line, Line(true, "OK.", "알았어.", emptyList())))
        fun storedLine() = runBlocking { db.withTransaction { db.study().progress(practice.id)?.line } }
        try {
            val state = runBlocking {
                repo.receive(practice)
                repo.collect(Source(practice.id, 0, use))
                repo.open(practice.id, 1)
                repo.observe("en").first()
            }
            ui.setContent { StudyTheme(state.lang) { StudyApp(rememberUpdatedState(state), model) {} } }
            ui.onNodeWithText("단어장").performClick()
            ui.onNodeWithContentDescription("복습 1개").performClick()
            ui.onNodeWithText("정답 보기").performClick()
            ui.onNodeWithText("원문 보기").performScrollTo().performClick()
            ui.onNodeWithContentDescription("전체 2문장 중 1번째 문장").assertExists()
            assertEquals(0, storedLine())
            ui.onNodeWithContentDescription("다음 문장").performClick()
            ui.onNodeWithContentDescription("학습 설정").performClick()
            ui.onNodeWithContentDescription("뒤로").performClick()
            ui.onNodeWithContentDescription("전체 2문장 중 2번째 문장").assertExists()
            assertEquals(1, storedLine())
            ui.onNodeWithContentDescription("재생").assertExists()
            ui.onNodeWithText(line.text).performSemanticsAction(SemanticsActions.SetSelection) { it(0, 4, true) }
            ui.onNodeWithText("저장한 표현 보기").performClick()
            ui.onNodeWithText("원래 대화 보기").performScrollTo().performClick()
            ui.onNodeWithContentDescription("전체 2문장 중 1번째 문장").assertExists()
            assertEquals(0, storedLine())
            ui.onNodeWithContentDescription("뒤로").performClick()
            ui.onNodeWithText("원문 보기").assertExists()
        } finally {
            model.viewModelScope.cancel()
            db.close()
        }
    }

    @Test
    fun recoveredLanguageLeavesTheFallbackDialogueAndShowsItsOwnHome() {
        val context = RuntimeEnvironment.getApplication()
        val db = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        val repo = StudyRepository(db)
        val model = StudyViewModel(context, repo)
        val english = Json.decodeFromString<Practice>(File("../../contracts/practice.json").readText())
        try {
            runBlocking { repo.receive(english) }
            val state = mutableStateOf(StudyState(lang = "en", practices = listOf(english)))
            ui.setContent { StudyTheme(state.value.lang) { StudyApp(rememberUpdatedState(state.value), model) {} } }
            ui.onNodeWithContentDescription("검색").performClick()
            ui.onNodeWithText(english.title).performClick()
            ui.onNodeWithText(english.lines.first().text).assertExists()

            ui.runOnIdle { state.value = StudyState(lang = "ja") }
            ui.onNodeWithText("JA").assertIsSelected()
            ui.onNodeWithText("전체 탐색").assertExists()
        } finally {
            model.viewModelScope.cancel()
            db.close()
        }
    }

    @Test
    fun themeAppliesToBothLanguagesAfterRestart() {
        val context = RuntimeEnvironment.getApplication()
        val db = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        val repo = StudyRepository(db)
        val model = StudyViewModel(context, repo)
        try {
            ui.setContent { StudyRoot(model) {} }
            ui.waitUntil(10_000) { ui.runOnIdle { model.state.value != null } }
            ui.onNodeWithContentDescription("설정").performClick()
            ui.onNodeWithText("시스템").assertIsSelected()
            ui.onNodeWithText("다크").performClick()
            ui.waitUntil(10_000) { ui.runOnIdle { model.state.value?.theme == ThemeMode.DARK } }
            ui.onNodeWithText("다크").assertIsSelected()
            ui.onNodeWithContentDescription("뒤로").performClick()
            ui.onNodeWithText("JA").performClick()
            ui.waitUntil(10_000) { ui.runOnIdle { model.state.value?.lang == "ja" } }
            val restored = StudyViewModel(context, repo)
            try {
                val observation = restored.state.launchIn(restored.viewModelScope)
                ui.waitUntil(10_000) { ui.runOnIdle { restored.state.value != null } }
                val state = checkNotNull(restored.state.value)
                observation.cancel()
                org.junit.Assert.assertEquals("ja", state.lang)
                org.junit.Assert.assertEquals(ThemeMode.DARK, state.theme)
            } finally {
                restored.viewModelScope.cancel()
            }
        } finally {
            model.viewModelScope.cancel()
            db.close()
        }
    }

    @Test
    fun languageSwitchKeepsTabAndOpensOnlyTheChosenPractice() {
        val context = RuntimeEnvironment.getApplication()
        val db = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        val repo = StudyRepository(db)
        val model = StudyViewModel(context, repo)
        val p = Json.decodeFromString<Practice>(File("../../contracts/practice-ja.json").readText())
        runBlocking { repo.receive(p) }
        ui.setContent {
            val state by model.state.collectAsStateWithLifecycle()
            state?.let { StudyTheme(it.lang) { StudyApp(rememberUpdatedState(it), model) {} } }
        }
        ui.waitUntil(10_000) { ui.onAllNodesWithText("전체 탐색").fetchSemanticsNodes().isNotEmpty() }
        ui.runOnIdle {
            model.change("en") { copy(translation = false) }
            model.change("en") { copy(speed = nextSpeed()) }
        }
        ui.waitUntil(10_000) {
            ui.runOnIdle { model.state.value?.settings == Settings(translation = false, speed = 1.2f) }
        }
        ui.onNodeWithText("단어장").performClick()
        ui.onNodeWithText("JA").performClick()
        ui.waitUntil(10_000) { ui.runOnIdle { model.state.value?.lang == "ja" } }
        ui.onNodeWithText("JA").assertIsSelected()
        org.junit.Assert.assertEquals(Settings(), model.state.value?.settings)
        ui.onNodeWithText("전체 표현").assertExists()
        ui.onNodeWithText("실습").performClick()
        ui.onNodeWithContentDescription("검색").performClick()
        ui.onNodeWithText(p.title).performClick()
        ui.onNodeWithText("🚆 間に合う？").assertExists()
        ui.waitUntil(10_000) { ui.runOnIdle { model.state.value?.progress?.get(p.id)?.firstAt != null } }
        ui.onNodeWithContentDescription("뒤로").performClick()
        ui.onNodeWithText("검색").assertExists()
        model.viewModelScope.cancel()
        db.close()
    }
}
