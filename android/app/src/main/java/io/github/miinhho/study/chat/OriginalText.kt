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
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.text.style.LineHeightStyle
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.expressions
import io.github.miinhho.study.model.rubySpans
import io.github.miinhho.study.ui.GroupWrap
import io.github.miinhho.study.ui.rubyLabels

// Keep the handles where the reader placed them, even if a card's stored
// excerpt includes or omits the final punctuation.
private data class NativeSelection(val range: TextRange, val usage: Usage)

@Composable
internal fun OriginalText(
    practice: Practice,
    index: Int,
    selected: Usage?,
    furigana: Boolean,
    onSelect: (Source?) -> Unit,
) {
    val line = practice.lines[index]
    val colors = MaterialTheme.colorScheme
    val ink = if (line.mine) colors.onPrimaryContainer else colors.onSurface
    val ruby = remember(line, furigana, practice.lang) {
        if (furigana && practice.lang == "ja") rubySpans(line.text, line.reading) else emptyList()
    }
    val wrap = remember(line.text, ruby) { GroupWrap(line.text, ruby) }
    val select by rememberUpdatedState(onSelect)
    var layout by remember(line, wrap) { mutableStateOf<TextLayoutResult?>(null) }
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
            visualTransformation = wrap,
            textStyle = TextStyle(
                fontSize = 18.sp,
                lineHeight = if (ruby.isNotEmpty()) 2.1.em else 28.sp,
                lineHeightStyle = if (ruby.isEmpty()) null else LineHeightStyle(
                    alignment = LineHeightStyle.Alignment.Bottom,
                    trim = LineHeightStyle.Trim.None,
                ),
                color = ink,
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
                .rubyLabels(wrap, ink, 9.sp) { layout }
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
                .pointerInput(line, wrap) {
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
                                // A caret can skip the invisible joiner at a ruby boundary.
                                // Hit-test visible glyphs on this row instead of adjacent carets.
                                val row = result.getLineForVerticalPosition(point.y)
                                val displayed = result.layoutInput.text.text
                                val offset = (result.getLineStart(row) until result.getLineEnd(row)).firstOrNull {
                                    displayed[it] != '\u2060' && !displayed[it].isLowSurrogate() &&
                                        result.getBoundingBox(it).contains(point)
                                } ?: break
                                drag = null
                                select(practice.tapSource(index, wrap.transformedToOriginal(offset)))
                                break
                            }
                        }
                    }
                },
        )
    }
}
