package io.github.miinhho.study.chat

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.TextButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.key
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.boundsInWindow
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.LifecycleResumeEffect
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.ui.BaseForm
import io.github.miinhho.study.ui.CollectButton

@Composable
internal fun ExpressionSheet(
    lang: String,
    use: Usage,
    wholeLine: Boolean,
    alternatives: List<Source>,
    collectionAction: CollectionAction,
    saving: Boolean,
    modifier: Modifier,
    expression: ExpressionObservation?,
    action: (ChatAction) -> Unit,
) = key(expression) {
    val manual = use.sense.startsWith("manual:")
    val kind = when {
        manual && !wholeLine -> "hidden_manual"
        use.meaning.isBlank() -> "empty"
        manual -> "sentence_translation"
        else -> "lexical"
    }
    if (expression != null) {
        LifecycleResumeEffect(expression) {
            expression.resume()
            onPauseOrDispose { expression.pause() }
        }
        DisposableEffect(expression) {
            onDispose { expression.close("unknown") }
        }
        SideEffect { expression.ready(collectionAction, alternatives.size) }
    }
    Surface(
        modifier.fillMaxWidth().onGloballyPositioned {
            if (!it.boundsInWindow().isEmpty) expression?.shown(kind)
        },
        color = MaterialTheme.colorScheme.background,
        shadowElevation = 12.dp,
        shape = RoundedCornerShape(topStart = 26.dp, topEnd = 26.dp),
    ) {
        Column(
            Modifier.padding(start = 22.dp, end = 22.dp, top = 11.dp, bottom = 23.dp),
        ) {
            val original = LocalTextStyle.current.copy(localeList = LocaleList(lang))
            val scroll = key(use.sense, use.start, use.end) { rememberScrollState() }
            Column(Modifier.weight(1f, fill = false).padding(bottom = 12.dp).verticalScroll(scroll)) {
                Row(verticalAlignment = Alignment.Top) {
                    Text(
                        use.surface, Modifier.weight(1f), style = original,
                        fontWeight = if (manual) FontWeight.Medium else FontWeight.Bold,
                        fontSize = if (manual) 18.sp else 26.sp,
                        lineHeight = if (manual) 28.sp else 36.sp,
                    )
                    IconButton({ action(ChatAction.Select(null)) }) { Icon(Icons.Default.Close, "닫기") }
                }
                if (!manual || wholeLine) {
                    val meaning = if (manual) "문장 뜻 · ${use.meaning}" else use.meaning
                    Text(
                        meaning,
                        Modifier.padding(vertical = 4.dp).onGloballyPositioned {
                            if (kind != "empty" && !it.boundsInWindow().isEmpty) expression?.meaningVisible()
                        },
                        fontSize = 16.sp,
                    )
                }
                BaseForm(lang, use)
                Spacer(Modifier.height(12.dp))
                if (alternatives.isNotEmpty()) {
                    Text("겹치는 표현", color = MaterialTheme.colorScheme.onSurfaceVariant, fontSize = 13.sp)
                    alternatives.forEachIndexed { index, source ->
                        if (index > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                        Column(
                            Modifier.fillMaxWidth().clickable(role = Role.Button) { action(ChatAction.Select(source, "alternative")) }
                                .heightIn(min = 48.dp).padding(vertical = 8.dp),
                        ) {
                            Text(source.usage.surface, style = original, fontSize = 16.sp, lineHeight = 23.sp)
                            Text(source.usage.meaning, color = MaterialTheme.colorScheme.onSurfaceVariant, fontSize = 13.sp)
                        }
                    }
                }
            }
            Row(verticalAlignment = Alignment.CenterVertically) {
                TextButton(
                    onClick = { action(ChatAction.Save) },
                    modifier = Modifier.weight(0.42f),
                    enabled = !saving && collectionAction != CollectionAction.Checking,
                ) { Text(collectionAction.label) }
                CollectButton(
                    Modifier.weight(0.58f),
                    enabled = !saving && collectionAction != CollectionAction.Checking && collectionAction != CollectionAction.Retry,
                ) { action(ChatAction.PickFolder) }
            }
        }
    }
}
