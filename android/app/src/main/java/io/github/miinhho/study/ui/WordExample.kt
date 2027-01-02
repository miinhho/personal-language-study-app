package io.github.miinhho.study.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.text
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.LineHeightStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Ruby
import io.github.miinhho.study.model.Usage

@Composable
fun WordExample(lang: String, line: Line, usage: Usage? = null, context: String? = null) {
    val emphasis = SpanStyle(color = MaterialTheme.colorScheme.primary, fontWeight = FontWeight.Bold)
    val text = buildAnnotatedString {
        append(line.text)
        if (usage != null && usage.start >= 0 && usage.start < usage.end && usage.end <= line.text.length &&
            line.text.substring(usage.start, usage.end) == usage.surface
        ) {
            addStyle(emphasis, usage.start, usage.end)
        }
    }
    val wrap = remember(lang, line) { GroupWrap(line.text, if (lang == "ja") line.ruby.orEmpty() else emptyList()) }
    val hasRuby = wrap.spans.isNotEmpty()
    var layout by remember(wrap) { mutableStateOf<TextLayoutResult?>(null) }
    var overflow by remember(wrap) { mutableStateOf(emptyList<Ruby>()) }
    val labels = if (hasRuby) {
        Modifier.rubyLabels(wrap, MaterialTheme.colorScheme.onSurfaceVariant, 9.sp) { layout }
            .clearAndSetSemantics {
                this.text = AnnotatedString(line.text)
                contentDescription = line.reading
            }
    } else Modifier
    Column(
        Modifier.fillMaxWidth().background(MaterialTheme.colorScheme.surfaceContainer, RoundedCornerShape(15.dp))
            .padding(17.dp),
    ) {
        for (span in overflow) {
            Text(
                "${line.text.substring(span.start, span.end)} · ${span.kana}",
                style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        Text(
            remember(text, wrap) { wrap.filter(text).text },
            modifier = labels,
            fontSize = 18.sp, lineHeight = if (hasRuby) 2.1.em else 27.sp,
            onTextLayout = { result ->
                if (hasRuby) {
                    layout = result
                    overflow = wrap.spans.filter { wrap.isSplit(result, it) }
                }
            },
            style = LocalTextStyle.current.forLanguage(lang).copy(
                lineHeightStyle = if (hasRuby) LineHeightStyle(LineHeightStyle.Alignment.Bottom, LineHeightStyle.Trim.None) else null,
            ),
        )
        if (usage != null) {
            Text(
                if (usage.sense.startsWith("manual:")) "문장 뜻 · ${line.translation}" else line.translation,
                Modifier.padding(top = 7.dp),
                fontSize = 13.sp, lineHeight = 20.sp, color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        if (context != null) {
            HorizontalDivider(Modifier.padding(vertical = 12.dp))
            Text(context, fontSize = 15.sp, style = LocalTextStyle.current.forLanguage(lang),
                fontWeight = FontWeight.SemiBold)
        }
    }
}
