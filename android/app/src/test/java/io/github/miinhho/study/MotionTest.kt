package io.github.miinhho.study

import android.app.Application
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.navigation3.runtime.entryProvider
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class MotionTest {
    @get:Rule val ui = createComposeRule()
    private val stack = mutableStateListOf("home")

    private fun start(reduceMotion: Boolean) {
        ui.setContent {
            StudyNavigation(
                backStack = stack.toList(),
                onBack = { stack.removeAt(stack.lastIndex) },
                reduceMotion = reduceMotion,
                entryProvider = entryProvider {
                    entry<String> { Box(Modifier.fillMaxSize().testTag(it)) }
                },
            )
        }
        ui.waitForIdle()
        ui.mainClock.autoAdvance = false
    }

    private fun awaitEntry(tag: String) {
        ui.mainClock.advanceTimeUntil(500) {
            ui.onAllNodesWithTag(tag, useUnmergedTree = true).fetchSemanticsNodes().isNotEmpty()
        }
    }

    private fun left(tag: String) = ui.onNodeWithTag(tag, useUnmergedTree = true).fetchSemanticsNode().positionInRoot.x

    @Test
    fun openingAndReturningMoveTheDetailInOppositeDirections() {
        start(reduceMotion = false)
        val width = ui.onNodeWithTag("home").fetchSemanticsNode().size.width
        ui.runOnIdle { stack.add("detail") }
        awaitEntry("detail")
        ui.mainClock.advanceTimeBy(96)
        val opening = left("detail")
        assertTrue(opening > 0 && opening < width)
        assertTrue(left("home") < 0)
        ui.mainClock.advanceTimeBy(80)
        assertTrue(left("detail") < opening)
        ui.mainClock.advanceTimeBy(200)
        assertEquals(0f, left("detail"), 1f)
        ui.onNodeWithTag("home").assertDoesNotExist()

        ui.runOnIdle { stack.removeAt(1) }
        awaitEntry("home")
        ui.mainClock.advanceTimeBy(96)
        val closing = left("detail")
        assertTrue(closing > 0 && closing < width)
        assertTrue(left("home") < 0)
        ui.mainClock.advanceTimeBy(80)
        assertTrue(left("detail") > closing)
        ui.mainClock.advanceTimeBy(200)
        assertEquals(0f, left("home"), 1f)
        ui.onNodeWithTag("detail").assertDoesNotExist()
    }

    @Test
    fun reducedMotionPlacesTheDestinationImmediatelyInBothDirections() {
        start(reduceMotion = true)
        ui.runOnIdle { stack.add("detail") }
        awaitEntry("detail")
        ui.mainClock.advanceTimeBy(64)
        assertEquals(0f, left("detail"), 1f)
        ui.onNodeWithTag("home").assertDoesNotExist()
        ui.runOnIdle { stack.removeAt(1) }
        awaitEntry("home")
        ui.mainClock.advanceTimeBy(64)
        assertEquals(0f, left("home"), 1f)
        ui.onNodeWithTag("detail").assertDoesNotExist()
    }
}
