package io.github.miinhho.study.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import androidx.compose.material.icons.outlined.ChatBubbleOutline
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

@Composable
fun HomeFrame(
    lang: String,
    books: Boolean,
    language: (String) -> Unit = {},
    switchTab: (Boolean) -> Unit = {},
    search: () -> Unit = {},
    settings: () -> Unit = {},
    content: @Composable () -> Unit,
) {
    Column(Modifier.fillMaxSize()) {
        Row(
            Modifier.padding(start = 19.dp, end = 11.dp, top = 6.dp, bottom = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            LanguageSelector(lang, language)
            Spacer(Modifier.weight(1f))
            IconButton(search) { Icon(Icons.Outlined.Search, "검색") }
            IconButton(settings) { Icon(Icons.Outlined.Settings, "설정") }
        }
        Box(Modifier.weight(1f)) { content() }
        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
        HomeTabs(books, switchTab)
    }
}

@Composable
private fun LanguageSelector(lang: String, language: (String) -> Unit) {
    val colors = MaterialTheme.colorScheme
    Row(Modifier.selectableGroup().background(colors.surfaceContainer, RoundedCornerShape(15.dp)).padding(4.dp)) {
        for (code in listOf("en", "ja")) {
            val selected = code == lang
            Box(
                Modifier.clip(RoundedCornerShape(10.dp))
                    .background(if (selected) colors.primary else Color.Transparent)
                    .selectable(selected, role = Role.Tab) { language(code) }
                    .semantics { contentDescription = if (code == "en") "영어" else "일본어" }
                    .sizeIn(minWidth = 52.dp, minHeight = 40.dp),
                contentAlignment = Alignment.Center,
            ) {
                Text(
                    code.uppercase(), fontSize = 13.sp, fontWeight = FontWeight.Bold,
                    color = if (selected) colors.onPrimary else colors.onSurfaceVariant,
                )
            }
        }
    }
}

@Composable
private fun HomeTabs(books: Boolean, switchTab: (Boolean) -> Unit) {
    val colors = MaterialTheme.colorScheme
    Row(Modifier.fillMaxWidth().selectableGroup()) {
        for (tab in listOf(false, true)) {
            val active = books == tab
            Column(
                Modifier.weight(1f).selectable(active, role = Role.Tab) { switchTab(tab) }
                    .padding(vertical = 7.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                val tint = if (active) colors.primary else colors.onSurfaceVariant
                Box(
                    Modifier.size(68.dp, 32.dp)
                        .background(if (active) colors.primaryContainer else Color.Transparent, RoundedCornerShape(22.dp)),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(if (tab) Icons.AutoMirrored.Outlined.MenuBook else Icons.Outlined.ChatBubbleOutline, null, tint = tint)
                }
                Text(
                    if (tab) "단어장" else "실습", color = tint, fontSize = 12.sp,
                    fontWeight = if (active) FontWeight.Bold else FontWeight.Medium,
                )
            }
        }
    }
}
