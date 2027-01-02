package io.github.miinhho.study.ui

import androidx.annotation.FontRes
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontVariation
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.R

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

// The KR and JP fonts default to weight 100. Set the variation axis even for normal text.
private fun notoSans(@FontRes resource: Int) = FontFamily(
    listOf(FontWeight.Normal, FontWeight.Medium, FontWeight.SemiBold, FontWeight.Bold).map { weight ->
        Font(resource, weight, variationSettings = FontVariation.Settings(FontVariation.weight(weight.weight)))
    },
)

private val koreanFont = notoSans(R.font.notosanskr)
private val japaneseFont = notoSans(R.font.notosansjp)
private val englishFont = notoSans(R.font.notosans)

internal fun studyFont(lang: String): FontFamily = when (lang) {
    "ja" -> japaneseFont
    "en" -> englishFont
    else -> koreanFont
}

internal fun TextStyle.forLanguage(lang: String) = copy(fontFamily = studyFont(lang), localeList = LocaleList(lang))

private val studyType = Typography(
    headlineLarge = TextStyle(fontSize = 29.sp, lineHeight = 38.sp, letterSpacing = (-.55).sp, fontWeight = FontWeight.Bold),
    bodyLarge = TextStyle(fontSize = 16.sp, lineHeight = 25.sp, letterSpacing = 0.sp),
    bodyMedium = TextStyle(fontSize = 14.sp, lineHeight = 22.sp, letterSpacing = 0.sp),
).run {
    copy(
        displayLarge = displayLarge.forLanguage("ko"),
        displayMedium = displayMedium.forLanguage("ko"),
        displaySmall = displaySmall.forLanguage("ko"),
        headlineLarge = headlineLarge.forLanguage("ko"),
        headlineMedium = headlineMedium.forLanguage("ko"),
        headlineSmall = headlineSmall.forLanguage("ko"),
        titleLarge = titleLarge.forLanguage("ko"),
        titleMedium = titleMedium.forLanguage("ko"),
        titleSmall = titleSmall.forLanguage("ko"),
        bodyLarge = bodyLarge.forLanguage("ko"),
        bodyMedium = bodyMedium.forLanguage("ko"),
        bodySmall = bodySmall.forLanguage("ko"),
        labelLarge = labelLarge.forLanguage("ko"),
        labelMedium = labelMedium.forLanguage("ko"),
        labelSmall = labelSmall.forLanguage("ko"),
    )
}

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
