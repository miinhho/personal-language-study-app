package io.github.miinhho.study.books

import io.github.miinhho.study.ui.BookRow

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.*
import androidx.compose.material.icons.Icons
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.data.FolderSummary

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
internal fun EmptyBook(text: String) {
    Box(Modifier.fillMaxWidth().padding(vertical = 56.dp), contentAlignment = Alignment.Center) {
        Text(text, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}
