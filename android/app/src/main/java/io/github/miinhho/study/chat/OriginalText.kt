package io.github.miinhho.study.chat

import android.graphics.Paint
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
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.graphics.toArgb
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
import androidx.compose.ui.text.input.OffsetMapping
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.input.TransformedText
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.text.style.LineHeightStyle
import androidx.compose.ui.unit.em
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
                .drawWithCache {
                    val result = layout
                    if (result == null || ruby.isEmpty()) return@drawWithCache onDrawWithContent { drawContent() }
                    val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
                        textLocale = java.util.Locale.JAPANESE
                        color = ink.toArgb()
                        textSize = 9.sp.toPx()
                        textAlign = Paint.Align.CENTER
                    }
                    val labels = ruby.mapNotNull { span ->
                        val start = wrap.originalToTransformed(span.start)
                        val last = wrap.originalToTransformed(line.text.offsetByCodePoints(span.end, -1))
                        val row = result.getLineForOffset(start)
                        // A compound wider than the entire bubble may still wrap at extreme scales.
                        if (result.getLineForOffset(last) != row) return@mapNotNull null
                        val left = result.getBoundingBox(start).left
                        val right = result.getBoundingBox(last).right
                        val width = paint.measureText(span.kana)
                        val scale = ((right - left) / width).coerceIn(0f, 1f)
                        val y = result.getLineTop(row) - paint.ascent()
                        RubyLabel(span.kana, (left + right) / 2, y, scale)
                    }
                    onDrawWithContent {
                        drawContent()
                        drawIntoCanvas { canvas ->
                            for (label in labels) {
                                paint.textScaleX = label.scale
                                canvas.nativeCanvas.drawText(label.text, label.x, label.baseline, paint)
                            }
                        }
                    }
                }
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

private data class RubyLabel(val text: String, val x: Float, val baseline: Float, val scale: Float)

// Keep a compound and its single reading on one row. Word joiners exist only
// in the layout; native selection and stored cards still address original UTF-16.
internal class GroupWrap(private val original: String, spans: List<Ruby>) : VisualTransformation, OffsetMapping {
    private val joins = spans.flatMap { span ->
        (span.start + 1 until span.end).filterNot { original[it].isLowSurrogate() }
    }

    override fun filter(text: AnnotatedString): TransformedText {
        if (joins.isEmpty() || text.text != original) return TransformedText(text, OffsetMapping.Identity)
        val joined = buildAnnotatedString {
            var start = 0
            for (offset in joins) {
                append(text.subSequence(start, offset))
                append('\u2060')
                start = offset
            }
            append(text.subSequence(start, text.length))
        }
        return TransformedText(joined, this)
    }

    override fun originalToTransformed(offset: Int): Int = offset + joins.count { it <= offset }

    override fun transformedToOriginal(offset: Int): Int {
        var result = offset
        for (join in joins) {
            if (join >= result) break
            result--
        }
        return result
    }
}
