package io.github.miinhho.study.ui

import android.graphics.Paint
import android.graphics.Typeface
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.input.OffsetMapping
import androidx.compose.ui.text.input.TransformedText
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.TextUnit
import io.github.miinhho.study.model.Ruby

internal fun Modifier.rubyLabels(
    wrap: GroupWrap,
    ink: Color,
    size: TextUnit,
    layout: () -> TextLayoutResult?,
) = drawWithCache {
    val result = layout()
    if (result == null || wrap.spans.isEmpty()) return@drawWithCache onDrawWithContent { drawContent() }
    val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        typeface = result.layoutInput.fontFamilyResolver.resolve(studyFont("ja")).value as Typeface
        textLocale = java.util.Locale.JAPANESE
        color = ink.toArgb()
        textSize = size.toPx()
        textAlign = Paint.Align.CENTER
    }
    val labels = wrap.spans.mapNotNull { span ->
        if (wrap.isSplit(result, span)) return@mapNotNull null
        val start = wrap.originalToTransformed(span.start)
        val last = wrap.lastGlyph(span)
        val row = result.getLineForOffset(start)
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

private data class RubyLabel(val text: String, val x: Float, val baseline: Float, val scale: Float)

// Keep a compound and its single reading on one row. Word joiners exist only
// in the layout; native selection and stored cards still address original UTF-16.
internal class GroupWrap(val original: String, val spans: List<Ruby>) : VisualTransformation, OffsetMapping {
    private val joins = spans.flatMap { span ->
        (span.start + 1 until span.end).filterNot { original[it].isLowSurrogate() }
    }

    fun lastGlyph(span: Ruby) = originalToTransformed(original.offsetByCodePoints(span.end, -1))

    fun isSplit(layout: TextLayoutResult, span: Ruby) =
        layout.getLineForOffset(originalToTransformed(span.start)) != layout.getLineForOffset(lastGlyph(span))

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
