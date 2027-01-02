package io.github.miinhho.study.books

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.outlined.Schedule
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.intl.Locale
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.data.WordLabel
import io.github.miinhho.study.ui.contextLabel
import io.github.miinhho.study.ui.lemmaMeaning
import io.github.miinhho.study.data.FolderSummary

@Composable
internal fun ReviewClock(due: Int, start: () -> Unit) {
    val colors = MaterialTheme.colorScheme
    Button(
        onClick = start,
        modifier = Modifier.sizeIn(minWidth = 50.dp, minHeight = 44.dp).semantics {
            contentDescription = if (due == 0) "지금 복습할 표현 없음" else "복습 ${due}개"
        },
        shape = RoundedCornerShape(15.dp),
        colors = ButtonDefaults.buttonColors(
            containerColor = if (due == 0) colors.primaryContainer else colors.primary,
            contentColor = if (due == 0) colors.primary else colors.onPrimary,
        ),
        contentPadding = PaddingValues(horizontal = 15.dp),
    ) {
        if (due == 0) {
            Icon(Icons.Default.Check, null, Modifier.size(20.dp))
        } else {
            Icon(Icons.Outlined.Schedule, null, Modifier.size(20.dp))
            Spacer(Modifier.width(8.dp))
            Text(due.toString(), fontSize = 15.sp, fontWeight = FontWeight.Bold)
        }
    }
}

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
internal fun WordRow(word: WordLabel, checked: Boolean? = null, click: () -> Unit) {
    val usage = word.original
    BookRow(checked, click) {
        Column(Modifier.weight(1f)) {
            Text(
                word.lemma, fontSize = if (checked == null) 18.sp else 15.sp,
                fontWeight = FontWeight.SemiBold,
                style = LocalTextStyle.current.copy(localeList = LocaleList(Locale(word.lang))),
            )
            val base = word.baseMeaning ?: usage?.lemmaMeaning
                ?: word.meaning.takeIf { usage == null && !word.sense.startsWith("manual:") }
            val context = usage?.takeIf {
                !word.sense.startsWith("manual:") && (it.surface != word.lemma || it.meaning != base)
            }?.contextLabel
            for (meaning in listOfNotNull(base, context)) {
                Text(
                    meaning, Modifier.padding(top = 4.dp), fontSize = 14.sp,
                    lineHeight = 21.sp, color = MaterialTheme.colorScheme.onSurfaceVariant,
                    style = LocalTextStyle.current.copy(localeList = LocaleList(Locale(word.lang))),
                )
            }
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
