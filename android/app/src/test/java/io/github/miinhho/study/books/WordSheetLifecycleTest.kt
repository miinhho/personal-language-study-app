package io.github.miinhho.study.books

import android.app.Application
import androidx.compose.runtime.*
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import io.github.miinhho.study.ui.StudyTheme
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.flow
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class WordSheetLifecycleTest {
    @get:Rule val ui = createComposeRule()

    private fun show(source: Flow<WordSheetUiState>) {
        ui.setContent {
            var visible by remember { mutableStateOf(true) }
            StudyTheme("en") {
                if (visible) WordSheet(source, "first", {}, { visible = false }, { _, _ -> }, { _, _ -> }, { _, _ -> })
                else androidx.compose.material3.Text("목록")
            }
        }
    }

    @Test fun closingBeforeTheFirstRowCancelsTheRead() {
        val source = MutableSharedFlow<WordSheetUiState>()
        show(source)
        ui.waitUntil(5_000) { source.subscriptionCount.value == 1 }
        ui.onNodeWithText("닫기").performClick()
        ui.waitUntil(5_000) { source.subscriptionCount.value == 0 }
        ui.onNodeWithText("목록").assertIsDisplayed()
    }

    @Test fun aFailedReadLeavesTheSheetDismissible() {
        show(flow { throw java.io.IOException() })
        ui.waitUntil(5_000) {
            ui.onAllNodesWithText("표현을 불러오지 못했어요.", substring = true).fetchSemanticsNodes().isNotEmpty()
        }
        ui.onNodeWithText("닫기").performClick()
        ui.onNodeWithText("목록").assertIsDisplayed()
    }
}
