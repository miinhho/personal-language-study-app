package io.github.miinhho.study.chat

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.Button
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.key
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.ui.BaseForm

@Composable
internal fun ExpressionSheet(
    lang: String,
    use: Usage,
    wholeLine: Boolean,
    alternatives: List<Source>,
    collectionAction: CollectionAction,
    saving: Boolean,
    modifier: Modifier,
    action: (ChatAction) -> Unit,
) {
    Surface(
        modifier.fillMaxWidth(),
        color = MaterialTheme.colorScheme.background,
        shadowElevation = 12.dp,
        shape = RoundedCornerShape(topStart = 26.dp, topEnd = 26.dp),
    ) {
        Column(
            Modifier.padding(start = 22.dp, end = 22.dp, top = 11.dp, bottom = 23.dp),
        ) {
            val original = LocalTextStyle.current.copy(localeList = LocaleList(lang))
            val manual = use.sense.startsWith("manual:")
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
                    Text(meaning, Modifier.padding(vertical = 4.dp), fontSize = 16.sp)
                }
                BaseForm(lang, use)
                Spacer(Modifier.height(12.dp))
                if (alternatives.isNotEmpty()) {
                    Text("겹치는 표현", color = MaterialTheme.colorScheme.onSurfaceVariant, fontSize = 13.sp)
                    alternatives.forEachIndexed { index, source ->
                        if (index > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                        Column(
                            Modifier.fillMaxWidth().clickable(role = Role.Button) { action(ChatAction.Select(source)) }
                                .heightIn(min = 48.dp).padding(vertical = 8.dp),
                        ) {
                            Text(source.usage.surface, style = original, fontSize = 16.sp, lineHeight = 23.sp)
                            Text(source.usage.meaning, color = MaterialTheme.colorScheme.onSurfaceVariant, fontSize = 13.sp)
                        }
                    }
                }
            }
            Button(
                { action(ChatAction.Save) },
                Modifier.fillMaxWidth().heightIn(min = 50.dp),
                enabled = !saving && collectionAction != CollectionAction.Checking,
                shape = RoundedCornerShape(15.dp),
            ) {
                val icon = if (collectionAction == CollectionAction.Open) Icons.Default.Check else Icons.Default.Add
                Icon(icon, null, Modifier.size(18.dp))
                Spacer(Modifier.width(6.dp))
                Text(collectionAction.label)
            }
        }
    }
}
