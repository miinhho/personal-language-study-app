package io.github.miinhho.study.books

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.toggleable
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import io.github.miinhho.study.ui.forLanguage
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.data.WordLabel
import io.github.miinhho.study.ui.contextLabel
import io.github.miinhho.study.data.FolderSummary

@Composable
internal fun NextArrow() {
    Icon(
        Icons.AutoMirrored.Filled.KeyboardArrowRight, null,
        Modifier.size(18.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

private val enFolders = listOf(Color(0xFF6C96C9), Color(0xFF7DB0A5), Color(0xFFD6AA75), Color(0xFFA5AAB7))
private val jaFolders = listOf(Color(0xFFD38262), Color(0xFF8E9F87), Color(0xFFD5A576), Color(0xFFA9A4A0))

@Composable
private fun FolderIcon(lang: String, index: Int) {
    val palette = if (lang == "ja") jaFolders else enFolders
    val color = palette[index % palette.size]
    Canvas(Modifier.size(42.dp, 37.dp)) {
        val radius = CornerRadius(4.dp.toPx())
        drawRoundRect(color, Offset(0f, 3.dp.toPx()), Size(19.dp.toPx(), 14.dp.toPx()), radius)
        drawRoundRect(color, Offset(0f, 8.dp.toPx()), Size(size.width, 26.dp.toPx()), radius)
        drawRoundRect(
            Color.White.copy(alpha = .8f), Offset(5.dp.toPx(), 10.dp.toPx()),
            Size(32.dp.toPx(), 20.dp.toPx()), radius,
        )
        drawRect(color, Offset(0f, 16.dp.toPx()), Size(size.width, 15.dp.toPx()))
        drawRoundRect(
            Color.White.copy(alpha = .18f), Offset(0f, 16.dp.toPx()),
            Size(size.width, 18.dp.toPx()), radius,
        )
    }
}

@Composable
internal fun FolderRow(
    lang: String,
    folder: FolderSummary,
    index: Int,
    checked: Boolean? = null,
    click: () -> Unit,
) {
    BookRow(checked, click, leading = { FolderIcon(lang, index) }) {
        Text(folder.name, Modifier.weight(1f), fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
        if (checked == null) {
            Text(folder.count.toString(), fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

@Composable
internal fun WordRow(
    word: WordLabel,
    checked: Boolean? = null,
    showContext: Boolean = false,
    click: () -> Unit,
) {
    val usage = word.original
    val manual = word.sense.startsWith("manual:") || usage?.sense?.startsWith("manual:") == true
    val base = word.study?.baseMeaning?.ifBlank { null } ?: word.baseMeaning
    val raw = base.isNullOrBlank() && usage != null && !showContext
    val title = if (raw) checkNotNull(usage).surface else word.lemma
    val reading = if (raw) word.study?.reading else word.study?.lemmaReading
    val meaning = if (manual) null else if (raw) usage?.meaning else base
    BookRow(checked, click) {
        val style = LocalTextStyle.current.forLanguage(word.lang)
        Column(Modifier.weight(1f)) {
            Text(title, fontSize = 18.sp, lineHeight = 26.sp, fontWeight = FontWeight.Bold, style = style)
            if (!reading.isNullOrBlank() && reading != title) {
                Text(reading, fontSize = 14.sp, lineHeight = 21.sp, style = style,
                    color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            if (showContext) usage?.contextLabel(base)?.let {
                Text(it, fontSize = 13.sp, lineHeight = 19.sp, style = style,
                    color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        if (!meaning.isNullOrBlank()) {
            Text(meaning, Modifier.weight(0.85f, fill = false), textAlign = TextAlign.End,
                fontSize = 15.sp, lineHeight = 23.sp)
        }
    }
}

@Composable
private fun BookRow(
    checked: Boolean?,
    click: () -> Unit,
    leading: @Composable () -> Unit = {},
    content: @Composable RowScope.() -> Unit,
) {
    val action = if (checked == null) Modifier.clickable(onClick = click)
    else Modifier.toggleable(value = checked, role = Role.Checkbox, onValueChange = { click() })
    Row(
        Modifier.fillMaxWidth().then(action).padding(vertical = 13.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(13.dp),
    ) {
        leading()
        content()
        if (checked == null) NextArrow()
        else Icon(
            if (checked) Icons.Default.Check else Icons.Default.Add, null,
            tint = MaterialTheme.colorScheme.primary,
        )
    }
}

@Composable
internal fun EmptyBook(text: String) {
    Box(Modifier.fillMaxWidth().padding(vertical = 56.dp), contentAlignment = Alignment.Center) {
        Text(text, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}
