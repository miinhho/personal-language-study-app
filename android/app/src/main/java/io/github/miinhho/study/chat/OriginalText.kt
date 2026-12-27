package io.github.miinhho.study.chat

import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.selection.LocalTextSelectionColors
import androidx.compose.foundation.text.selection.TextSelectionColors
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.expressions

// Keep the handles where the reader placed them, even if a card's stored
// excerpt includes or omits the final punctuation.
private data class NativeSelection(val range: TextRange, val usage: Usage)

@Composable
internal fun OriginalText(
    practice: Practice,
    index: Int,
    selected: Usage?,
    onSelect: (Source?) -> Unit,
) {
    val line = practice.lines[index]
    val colors = MaterialTheme.colorScheme
    val select by rememberUpdatedState(onSelect)
    var layout by remember(line) { mutableStateOf<TextLayoutResult?>(null) }
    var drag by remember(practice.id, index, line) { mutableStateOf<NativeSelection?>(null) }
    val native = drag?.takeIf { it.usage == selected }
    val annotated = buildAnnotatedString {
        append(line.text)
        if (selected != null && native == null) {
            addStyle(SpanStyle(background = colors.secondaryContainer), selected.start, selected.end)
        }
    }
    CompositionLocalProvider(
        LocalTextSelectionColors provides TextSelectionColors(colors.primary, colors.secondaryContainer),
    ) {
        BasicTextField(
            value = TextFieldValue(annotated, native?.range ?: TextRange.Zero),
            readOnly = true,
            textStyle = TextStyle(
                fontSize = 18.sp,
                lineHeight = if (practice.lang == "ja") 31.sp else 28.sp,
                color = if (line.mine) colors.onPrimaryContainer else colors.onSurface,
                fontWeight = FontWeight.Medium,
                localeList = LocaleList(practice.lang),
            ),
            onValueChange = { value ->
                val range = value.selection
                val source = practice.rangeSource(index, range.min, range.max)
                drag = source?.let { NativeSelection(range, it.usage) }
                if (!range.collapsed) select(source)
            },
            onTextLayout = { layout = it },
            modifier = Modifier
                .semantics {
                    customActions = line.expressions.map {
                        CustomAccessibilityAction("${it.surface} 뜻 보기") {
                            drag = null
                            select(Source(practice.id, index, it))
                            true
                        }
                    }
                }
                // Observe short taps without consuming the long press or the list drag.
                .pointerInput(line) {
                    awaitEachGesture {
                        val down = awaitFirstDown(requireUnconsumed = false, pass = PointerEventPass.Initial)
                        while (true) {
                            val event = awaitPointerEvent(PointerEventPass.Initial)
                            val change = event.changes.singleOrNull() ?: break
                            if ((change.position - down.position).getDistance() > viewConfiguration.touchSlop ||
                                change.uptimeMillis - down.uptimeMillis >= viewConfiguration.longPressTimeoutMillis
                            ) break
                            if (!change.pressed) {
                                val result = layout ?: break
                                val point = change.position
                                val cursor = result.getOffsetForPosition(point)
                                // A right-half tap can place the caret beyond both UTF-16 units of a glyph.
                                val previous = if (cursor == 0) 0 else line.text.offsetByCodePoints(cursor, -1)
                                val offset = (previous..cursor).firstOrNull {
                                    it in line.text.indices && result.getBoundingBox(it).contains(point)
                                } ?: break
                                drag = null
                                select(practice.tapSource(index, offset))
                                break
                            }
                        }
                    }
                },
        )
    }
}
