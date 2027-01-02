package io.github.miinhho.study.ui

import android.app.Application
import android.net.Uri
import androidx.compose.foundation.layout.Column
import io.github.miinhho.study.settings.FeedbackOptions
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
    fun manualFeedbackOnlyCapturesWhenRequestedForThatReport() {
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
                FeedbackHost({ sdk.openStudyFeedback(it) }) {
                    Column { FeedbackOptions() }
                }
            }
        }
        val feedback = ui.onNodeWithText("피드백 보내기")
        val attach = ui.onNodeWithText("현재 화면 첨부")
        feedback.assertIsDisplayed().performClick()
        attach.assertIsOff().performClick()
        ui.onNodeWithContentDescription("닫기").performClick()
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
    fun shakePreferencePersistsWithoutLaunchingFeedback() {
        val active = androidx.compose.runtime.mutableStateOf(true)
        ui.setContent {
            StudyTheme("en") {
                if (active.value) FeedbackHost({ error("unexpected launch") }) {
                    Column { FeedbackOptions() }
                }
            }
        }
        val shake = ui.onNodeWithText("흔들어서 피드백 보내기")
        shake.assertIsOff().performClick().assertIsOn()
        ui.runOnIdle { active.value = false }
        shake.assertDoesNotExist()
        ui.runOnIdle { active.value = true }
        shake.assertIsOn().performClick().assertIsOff()
        ui.onNodeWithText("현재 화면 첨부").assertDoesNotExist()
    }

    @Test
    fun buildWithoutTesterSdkDoesNotOfferFeedback() {
        ui.setContent { StudyTheme("en") { FeedbackHost(null) { FeedbackOptions() } } }
        ui.onNodeWithText("피드백 보내기").assertDoesNotExist()
        ui.onNodeWithText("흔들어서 피드백 보내기").assertDoesNotExist()
    }
}
