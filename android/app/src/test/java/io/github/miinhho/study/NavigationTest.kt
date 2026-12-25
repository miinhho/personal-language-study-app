package io.github.miinhho.study

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.cancel
import androidx.room.Room
import java.io.File
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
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
    fun languageSwitchKeepsTabAndOpensOnlyTheChosenPractice() {
        val context = RuntimeEnvironment.getApplication()
        val db = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        val repo = StudyRepository(db)
        val model = StudyViewModel(context, repo)
        val p = Json.decodeFromString<Practice>(File("../../contracts/practice-ja.json").readText())
        runBlocking { repo.receive(p) }
        ui.setContent {
            val state by model.state.collectAsStateWithLifecycle()
            state?.let { StudyTheme(it.lang) { StudyApp(it, model) {} } }
        }
        ui.waitUntil(10_000) { ui.onAllNodesWithText("전체 탐색").fetchSemanticsNodes().isNotEmpty() }
        ui.onNodeWithText("단어장").performClick()
        ui.onNodeWithText("JA").performClick()
        ui.waitUntil(10_000) { ui.runOnIdle { model.state.value?.lang == "ja" } }
        ui.onNodeWithText("JA").assertIsSelected()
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
