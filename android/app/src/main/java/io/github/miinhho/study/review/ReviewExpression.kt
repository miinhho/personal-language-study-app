package io.github.miinhho.study.review

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Row
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.text
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.text.style.LineBreak
import androidx.compose.ui.text.style.LineHeightStyle
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.chat.Speech
import io.github.miinhho.study.model.Ruby
import io.github.miinhho.study.ui.GroupWrap
import io.github.miinhho.study.ui.rubyLabels

private val kanji = Regex("\\p{IsHan}")

@Composable
internal fun ReviewExpression(
    lang: String,
    surface: String,
    ruby: List<Ruby>,
    revealed: Boolean,
    speech: Speech,
    speed: Float,
    analytics: ReviewAnalytics? = null,
) {
    var hint by rememberSaveable { mutableStateOf(false) }
    var details by rememberSaveable { mutableStateOf(false) }
    val wrap = remember(surface, ruby) { GroupWrap(surface, ruby) }
    val title = if (lang == "ja" && kanji.containsMatchIn(surface)) {
        Modifier.clickable(role = Role.Button, onClickLabel = "한자 뜻 보기") { analytics?.help("kanji"); details = true }
    } else Modifier
    ExpressionTitle(lang, wrap, revealed || hint, title)
    Row(verticalAlignment = Alignment.CenterVertically) {
        PronunciationButton(speech, wrap.pronunciation(), speed, analytics)
        if (!revealed && ruby.isNotEmpty()) {
            TextButton(onClick = {
                if (!hint) analytics?.help("reading_hint")
                hint = !hint
            }) {
                Text(if (hint) "읽는 법 숨기기" else "읽는 법")
            }
        }
    }
    if (details) KanjiDetails(surface) { details = false }
}

@Composable
private fun ExpressionTitle(lang: String, wrap: GroupWrap, visible: Boolean, modifier: Modifier) {
    val surface = wrap.original
    val ruby = wrap.spans
    val style = TextStyle(
        localeList = LocaleList(lang),
        fontSize = 34.sp,
        lineHeight = 51.sp,
        fontWeight = FontWeight.Bold,
        textAlign = TextAlign.Center,
    )
    if (ruby.isEmpty()) {
        Text(surface, modifier = modifier, style = style)
        return
    }

    val title = remember(wrap) { wrap.filter(AnnotatedString(surface)).text }
    var layout by remember(wrap) { mutableStateOf<TextLayoutResult?>(null) }
    var overflow by remember(wrap) { mutableStateOf(emptyList<Ruby>()) }
    val ink = MaterialTheme.colorScheme.onSurfaceVariant
    // A compound wider than the card has one indivisible reading. Let that
    // reading wrap above the title rather than assigning sounds to arbitrary rows.
    for (span in overflow) {
        Text(
            if (ruby.size == 1) span.kana else "${surface.substring(span.start, span.end)} · ${span.kana}",
            modifier = Modifier.alpha(if (visible) 1f else 0f).clearAndSetSemantics {},
            color = ink,
            style = TextStyle(
                localeList = style.localeList, fontSize = 16.sp,
                textAlign = TextAlign.Center, lineBreak = LineBreak.Heading,
            ),
        )
    }
    val labels = if (visible) {
        Modifier.rubyLabels(wrap, ink, 16.sp) { layout }
    } else Modifier
    Text(
        title,
        modifier = modifier.then(labels).clearAndSetSemantics {
            text = AnnotatedString(surface)
            if (visible) contentDescription = wrap.pronunciation()
        },
        onTextLayout = { result ->
            layout = result
            overflow = ruby.filter { wrap.isSplit(result, it) }
        },
        style = style.copy(
            lineBreak = LineBreak.Heading,
            lineHeight = if (overflow.size == ruby.size) 1.5.em else 2.em,
            lineHeightStyle = LineHeightStyle(LineHeightStyle.Alignment.Bottom, LineHeightStyle.Trim.None),
        ),
    )
}

private fun GroupWrap.pronunciation() = buildString {
    var offset = 0
    for (span in spans) {
        append(original, offset, span.start)
        append(span.kana)
        offset = span.end
    }
    append(original, offset, original.length)
}
