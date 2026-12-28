package io.github.miinhho.study.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.model.Usage

private fun palette(ja: Boolean): ColorScheme {
    fun tone(en: Long, jp: Long) = Color(if (ja) jp else en)
    val ink = tone(0xFF1E2630, 0xFF302723)
    val bg = tone(0xFFFCFCFB, 0xFFFDFBF8)
    val primary = tone(0xFF245894, 0xFFA3422C)
    return lightColorScheme(
        background = bg, surface = bg, surfaceContainerLowest = Color.White,
        onBackground = ink, onSurface = ink, primary = primary, secondary = primary,
        onPrimary = Color.White, primaryContainer = tone(0xFFE4EDF8, 0xFFF8E4DC),
        onPrimaryContainer = tone(0xFF17385E, 0xFF6A3025),
        secondaryContainer = tone(0xFFC7D9EC, 0xFFEDCDBD), onSecondaryContainer = ink,
        surfaceVariant = tone(0xFFEEF0F3, 0xFFF0EEEB),
        surfaceContainerHighest = tone(0xFFE8EEF4, 0xFFF3EAE4),
        outline = tone(0xFF727F8D, 0xFF82736C),
        surfaceContainer = tone(0xFFF0F5FA, 0xFFFAF0E9),
        onSurfaceVariant = tone(0xFF606C78, 0xFF736963),
        outlineVariant = tone(0xFFE5E8E9, 0xFFEEE6E1),
        surfaceTint = primary,
    )
}

private fun nightPalette(ja: Boolean): ColorScheme {
    fun tone(en: Long, jp: Long) = Color(if (ja) jp else en)
    val bg = tone(0xFF10151C, 0xFF191412)
    val ink = tone(0xFFE4EAF2, 0xFFF5E8E1)
    val accent = tone(0xFF9BCBFF, 0xFFFFB39B)
    val onAccent = tone(0xFF082E52, 0xFF541E10)
    return darkColorScheme(
        background = bg, surface = bg, onBackground = ink, onSurface = ink,
        primary = accent, onPrimary = onAccent, secondary = accent, onSecondary = onAccent,
        primaryContainer = tone(0xFF193D61, 0xFF642F21),
        onPrimaryContainer = tone(0xFFD7EBFF, 0xFFFFDFD5),
        secondaryContainer = tone(0xFF345D80, 0xFF854732), onSecondaryContainer = ink,
        surfaceContainerLowest = tone(0xFF0B0F15, 0xFF120E0C),
        surfaceContainerLow = tone(0xFF161C24, 0xFF211B18),
        surfaceContainer = tone(0xFF1C242E, 0xFF2A211E),
        surfaceContainerHigh = tone(0xFF222C38, 0xFF342924),
        surfaceContainerHighest = tone(0xFF293544, 0xFF40312C),
        surfaceVariant = tone(0xFF25313D, 0xFF372D29),
        onSurfaceVariant = tone(0xFFB8C4D2, 0xFFD2C0B9),
        outline = tone(0xFF8A99AD, 0xFFAE9990),
        outlineVariant = tone(0xFF3A495A, 0xFF53413B),
        surfaceTint = accent,
    )
}

private val darkEnglish = nightPalette(false)
private val darkJapanese = nightPalette(true)
private val english = palette(false)
private val japanese = palette(true)
private val studyType = Typography(
    headlineLarge = TextStyle(fontSize = 29.sp, lineHeight = 38.sp, letterSpacing = (-.55).sp, fontWeight = FontWeight.Bold),
    bodyLarge = TextStyle(fontSize = 16.sp, lineHeight = 25.sp, letterSpacing = 0.sp),
    bodyMedium = TextStyle(fontSize = 14.sp, lineHeight = 22.sp, letterSpacing = 0.sp),
)

@Composable
fun StudyTheme(lang: String, dark: Boolean = isSystemInDarkTheme(), content: @Composable () -> Unit) {
    val colors = when {
        lang == "ja" -> if (dark) darkJapanese else japanese
        else -> if (dark) darkEnglish else english
    }
    MaterialTheme(colorScheme = colors, typography = studyType) {
        Surface(color = MaterialTheme.colorScheme.background, content = content)
    }
}

@Composable
internal fun BaseForm(lang: String, usage: Usage?) {
    if (usage != null && usage.surface != usage.lemma) {
        Text(
            buildAnnotatedString {
                append("기본형 · ")
                withStyle(SpanStyle(localeList = LocaleList(lang))) { append(usage.lemma) }
            },
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            fontSize = 13.sp, lineHeight = 20.sp,
        )
    }
}

@Composable
fun TopBar(title: String, back: () -> Unit, action: @Composable () -> Unit = {}) {
    Row(
        Modifier.fillMaxWidth().heightIn(min = 54.dp).padding(horizontal = 9.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        IconButton(back) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "뒤로") }
        Text(
            title, Modifier.weight(1f), fontWeight = FontWeight.Bold, fontSize = 17.sp,
            maxLines = 1, overflow = TextOverflow.Ellipsis,
        )
        action()
    }
}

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
    val colors = MaterialTheme.colorScheme
    Column(Modifier.fillMaxSize()) {
        Row(
            Modifier.padding(start = 19.dp, end = 11.dp, top = 6.dp, bottom = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Row(Modifier.selectableGroup().background(colors.surfaceContainer, RoundedCornerShape(15.dp)).padding(4.dp)) {
                for (code in listOf("en", "ja")) {
                    val selected = code == lang
                    Box(
                        Modifier.clip(RoundedCornerShape(10.dp))
                            .background(if (selected) colors.primary else Color.Transparent)
                            .selectable(selected, role = Role.Tab) { language(code) }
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
            Spacer(Modifier.weight(1f))
            IconButton(search) { Icon(Icons.Outlined.Search, "검색") }
            IconButton(settings) { Icon(Icons.Outlined.Settings, "설정") }
        }
        Box(Modifier.weight(1f)) { content() }
        HorizontalDivider(color = colors.outlineVariant)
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
}
