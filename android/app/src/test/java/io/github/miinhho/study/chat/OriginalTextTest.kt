package io.github.miinhho.study.chat

import io.github.miinhho.study.expression.rangeSource
import io.github.miinhho.study.expression.OriginalText
import android.app.Application
import android.widget.Magnifier
import androidx.compose.foundation.text.contextmenu.data.TextContextMenuItem
import androidx.compose.foundation.text.contextmenu.data.TextContextMenuKeys
import androidx.compose.foundation.text.contextmenu.data.TextContextMenuSession
import androidx.compose.foundation.text.contextmenu.provider.LocalTextContextMenuToolbarProvider
import androidx.compose.foundation.text.contextmenu.provider.TextContextMenuDataProvider
import androidx.compose.foundation.text.contextmenu.provider.TextContextMenuProvider
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.click
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.longClick
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.text.TextLayoutResult
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.ui.StudyTheme
import kotlinx.coroutines.awaitCancellation
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode
import org.robolectric.annotation.Implementation
import org.robolectric.annotation.Implements

// Robolectric has no popup Surface for the platform magnifier. Keep the
// Compose gestures, handles and toolbar intact and omit only its drawing.
@Implements(Magnifier::class)
class NoPopupMagnifier {
    @Implementation fun show(x: Float, y: Float) = Unit
    @Implementation fun show(x: Float, y: Float, centerX: Float, centerY: Float) = Unit
}

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, shadows = [NoPopupMagnifier::class])
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class OriginalTextTest {
    @get:Rule val ui = createComposeRule()

    @Test
    fun longPressKeepsSystemActionsAndOnlyCollectOpensTheCurrentSelection() {
        val line = Line(false, "Can we go now?", "지금 갈까?", emptyList())
        val practice = Practice("p", "en", "약속", "일상", "집", 0, listOf(line))
        val opened = mutableListOf<Source>()
        lateinit var toolbar: TextContextMenuDataProvider
        val provider = object : TextContextMenuProvider {
            override suspend fun showTextContextMenu(dataProvider: TextContextMenuDataProvider) {
                toolbar = dataProvider
                awaitCancellation()
            }
        }
        ui.setContent {
            StudyTheme("en") {
                CompositionLocalProvider(LocalTextContextMenuToolbarProvider provides provider) {
                    OriginalText(practice, 0, null, false) { if (it != null) opened.add(it) }
                }
            }
        }
        val text = ui.onNodeWithText(line.text)
        val layouts = mutableListOf<TextLayoutResult>()
        text.performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(layouts) }
        val point = layouts.single().getBoundingBox(7).center
        text.performTouchInput { click(point) }
        ui.runOnIdle { assertTrue(opened.isEmpty()) }
        text.performTouchInput { longClick(point) }
        val items = ui.runOnIdle { toolbar.data().components.filterIsInstance<TextContextMenuItem>() }
        assertTrue(items.any { it.key == TextContextMenuKeys.CopyKey })
        assertTrue(items.any { it.key == TextContextMenuKeys.SelectAllKey })
        val collect = items.single { it.label == "표현 담기" }
        val session = object : TextContextMenuSession {
            var closed = false
            override fun close() { closed = true }
        }
        ui.runOnIdle {
            items.single { it.key == TextContextMenuKeys.SelectAllKey }.onClick(session)
            assertTrue(opened.isEmpty())
        }
        text.performSemanticsAction(SemanticsActions.SetSelection) { it(13, 7, true) }
        ui.runOnIdle {
            assertTrue(opened.isEmpty())
            collect.onClick(session)
            assertTrue(session.closed)
            assertEquals(listOf(practice.rangeSource(0, 7, 13)), opened)
        }
    }
}
