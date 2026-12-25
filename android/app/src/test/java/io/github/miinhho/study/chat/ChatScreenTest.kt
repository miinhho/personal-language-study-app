package io.github.miinhho.study

import android.app.Application
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.click
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.text.TextLayoutResult
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class ChatScreenTest {
    @get:Rule
    val ui = createComposeRule()

    private val hurry = Usage(0, 3, "急いで", "急ぐ", "hurry", "서두르다")
    private val practice = Practice(
        "train", "ja", "막차", "이동", "역 앞", 1,
        listOf(
            Line(false, "急いで！", "서둘러!", listOf(hurry), "いそいで！"),
            Line(true, "はい。", "네.", emptyList()),
        ),
    )
    private val saved = mutableListOf<Source>()
    private val folders = mutableListOf<String>()

    private fun show() {
        val state = StudyState(
            lang = "ja", practices = listOf(practice),
            settings = Settings(mask = true, reduceMotion = true),
        )
        ui.setContent {
            StudyTheme("ja") {
                ChatScreen(
                    state, practice.id, null, {}, {}, { _, _ -> }, { _, _, _ -> },
                    collect = { saved.add(it); "item" },
                    word = {},
                    picker = { folders.add(it) },
                    settings = {},
                    openSettings = {},
                )
            }
        }
    }

    @Test
    @GraphicsMode(GraphicsMode.Mode.NATIVE)
    fun tapSelectsTheDictionaryFormAndFolderAssignmentIsOptional() {
        show()
        ui.onNodeWithText("はい。").assertDoesNotExist()
        ui.onNodeWithText("いそいで！").assertExists()
        val original = ui.onNodeWithText("急いで！")
        val layouts = mutableListOf<TextLayoutResult>()
        original.performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(layouts) }
        val glyph = layouts.single().getBoundingBox(1)
        original.performTouchInput { click(glyph.center) }
        ui.onNodeWithText("急ぐ").assertExists()
        ui.onNodeWithText("서두르다").assertExists()
        ui.onNodeWithText("단어장에 담기").performClick()
        ui.onNodeWithText("단어장에 담기").assertDoesNotExist()
        ui.runOnIdle {
            assertEquals(listOf(Source("train", 0, hurry)), saved)
            assertEquals(emptyList<String>(), folders)
        }
        ui.onNodeWithText("단어장에 추가").performClick()
        ui.runOnIdle { assertEquals(listOf("item"), folders) }
    }

    @Test
    fun nativeSelectionPreservesUnmappedRangeAndSource() {
        show()
        ui.onNodeWithText("急いで！").performSemanticsAction(SemanticsActions.SetSelection) {
            it(0, 2, true)
        }
        ui.onNodeWithText("急い").assertExists()
        ui.onNodeWithText("단어장에 담기").performClick()
        ui.runOnIdle {
            assertEquals(listOf(practice.rangeSource(0, 0, 2)), saved)
        }
    }
}
