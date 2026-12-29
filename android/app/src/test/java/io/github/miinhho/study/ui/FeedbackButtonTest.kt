package io.github.miinhho.study.ui

import android.app.Application
import android.net.Uri
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.v2.createComposeRule
import com.google.firebase.appdistribution.FirebaseAppDistribution
import io.github.miinhho.study.openStudyFeedback
import java.lang.reflect.Proxy
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "w320dp-h640dp")
class FeedbackButtonTest {
    @get:Rule val ui = createComposeRule()

    @Test
    fun homeKeepsSearchAndSettingsAndDoesNotCaptureUntilRequested() {
        // Observe which SDK overload the UI actually selects without an account.
        val requests = mutableListOf<List<Any?>>()
        val api = FirebaseAppDistribution::class.java
        val sdk = Proxy.newProxyInstance(api.classLoader, arrayOf(api)) { _, method, args ->
            check(method.name == "startFeedback")
            requests.add(requireNotNull(args).drop(1))
            null
        } as FirebaseAppDistribution
        ui.setContent {
            StudyTheme("ja") {
                CompositionLocalProvider(LocalFeedback provides { sdk.openStudyFeedback(it) }) {
                    HomeFrame("ja", false) {}
                }
            }
        }
        ui.onNodeWithContentDescription("검색").assertIsDisplayed()
        ui.onNodeWithContentDescription("설정").assertIsDisplayed()
        val feedback = ui.onNodeWithContentDescription("의견 보내기")
        val attach = ui.onNodeWithText("현재 화면 첨부")
        feedback.assertIsDisplayed().performClick()
        attach.assertIsOff().performClick()
        ui.onNodeWithText("취소").performClick()
        feedback.performClick()
        attach.assertIsOff()
        ui.onNodeWithText("작성하기").performClick()
        feedback.performClick()
        attach.performClick().assertIsOn()
        ui.onNodeWithText("작성하기").performClick()
        ui.runOnIdle {
            assertEquals(listOf(listOf(Uri.parse("file:///dev/null")), emptyList()), requests)
        }
    }

    @Test
    fun feedbackFromAnotherScreenLeavesTheBackStackAlone() {
        var back = 0
        var requests = 0
        ui.setContent {
            StudyTheme("en") {
                CompositionLocalProvider(LocalFeedback provides { requests++ }) {
                    TopBar("대화", { back++ })
                }
            }
        }
        ui.onNodeWithContentDescription("의견 보내기").performClick()
        ui.onNodeWithText("작성하기").performClick()
        ui.runOnIdle {
            assertEquals(0, back)
            assertEquals(1, requests)
        }
    }

    @Test
    fun buildWithoutTesterSdkDoesNotOfferFeedback() {
        ui.setContent { StudyTheme("en") { HomeFrame("en", false) { TopBar("설정", {}) } } }
        ui.onAllNodesWithContentDescription("의견 보내기").assertCountEquals(0)
    }
}
