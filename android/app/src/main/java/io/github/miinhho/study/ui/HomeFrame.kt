package io.github.miinhho.study.ui

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.text.BasicText
import androidx.compose.material3.LocalTextStyle
import androidx.compose.runtime.getValue
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import androidx.compose.material.icons.outlined.ChatBubbleOutline
import androidx.compose.material.icons.automirrored.outlined.Article
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ShortNavigationBar
import androidx.compose.material3.ShortNavigationBarItem
import androidx.compose.material3.ShortNavigationBarItemDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.R

internal enum class StudyTab(val title: String, val japaneseOnly: Boolean = false) {
    PRACTICE("실습"), BOOKS("단어장"), KANJI("한자장", true), GRAMMAR("문법", true),
}

@Composable
internal fun HomeFrame(
    lang: String,
    tab: StudyTab,
    language: (String) -> Unit = {},
    switchTab: (StudyTab) -> Unit = {},
    search: () -> Unit = {},
    settings: () -> Unit = {},
    reduceMotion: Boolean = false,
    content: @Composable () -> Unit,
) {
    Column(Modifier.fillMaxSize()) {
        Row(
            Modifier.padding(start = 19.dp, end = 11.dp, top = 6.dp, bottom = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            LanguageSelector(lang, language, reduceMotion)
            Spacer(Modifier.weight(1f))
            IconButton(search) { Icon(Icons.Outlined.Search, "검색") }
            IconButton(settings) { Icon(Icons.Outlined.Settings, "설정") }
        }
        Box(Modifier.weight(1f)) { content() }
        HorizontalDivider()
        HomeTabs(lang, tab, switchTab)
    }
}

@Composable
internal fun LanguageSelector(lang: String, language: (String) -> Unit, reduceMotion: Boolean = false) {
    val colors = MaterialTheme.colorScheme
    val position by animateFloatAsState(
        if (lang == "ja") 1f else 0f, tween(if (reduceMotion) 0 else 150), label = "Study language",
    )
    Row(
        Modifier.selectableGroup().background(colors.surfaceContainer, RoundedCornerShape(15.dp)).padding(4.dp)
            .drawBehind {
                val half = size.width / 2
                val offset = if (layoutDirection == LayoutDirection.Ltr) position else 1f - position
                drawRoundRect(
                    colors.primary, Offset(half * offset, 0f), Size(half, size.height), CornerRadius(10.dp.toPx()),
                )
            },
    ) {
        for (code in listOf("en", "ja")) {
            val selected = code == lang
            Box(
                Modifier.clip(RoundedCornerShape(10.dp))
                    .selectable(selected, role = Role.Tab) { language(code) }
                    .semantics { contentDescription = if (code == "en") "영어" else "일본어" }
                    .sizeIn(minWidth = 52.dp, minHeight = 40.dp),
                contentAlignment = Alignment.Center,
            ) {
                BasicText(
                    code.uppercase(),
                    style = LocalTextStyle.current.copy(fontSize = 13.sp, fontWeight = FontWeight.Bold),
                    color = {
                        val highlighted = if (code == "en") position < .5f else position >= .5f
                        if (highlighted) colors.onPrimary else colors.onSurfaceVariant
                    },
                )
            }
        }
    }
}

@Composable
private fun HomeTabs(lang: String, selected: StudyTab, switchTab: (StudyTab) -> Unit) {
    val palette = MaterialTheme.colorScheme
    val colors = ShortNavigationBarItemDefaults.colors(
        selectedIconColor = palette.primary,
        selectedTextColorTopIconPosition = palette.primary,
        selectedTextColorStartIconPosition = palette.primary,
        selectedIndicatorColor = palette.primaryContainer,
    )
    ShortNavigationBar(containerColor = palette.background) {
        for (tab in StudyTab.entries) {
            if (tab.japaneseOnly && lang != "ja") continue
            ShortNavigationBarItem(
                selected = selected == tab,
                onClick = { switchTab(tab) },
                icon = {
                    when (tab) {
                        StudyTab.PRACTICE -> Icon(Icons.Outlined.ChatBubbleOutline, null)
                        StudyTab.BOOKS -> Icon(Icons.AutoMirrored.Outlined.MenuBook, null)
                        StudyTab.KANJI -> Icon(painterResource(R.drawable.ic_kanji), null)
                        StudyTab.GRAMMAR -> Icon(Icons.AutoMirrored.Outlined.Article, null)
                    }
                },
                label = { Text(tab.title) },
                colors = colors,
            )
        }
    }
}
