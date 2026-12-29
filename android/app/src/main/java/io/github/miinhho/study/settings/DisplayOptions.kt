package io.github.miinhho.study.settings

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.toggleable
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.ThemeMode

@Composable
internal fun ThemePicker(theme: ThemeMode, changeTheme: (ThemeMode) -> Unit) {
    Section("앱 테마")
    SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth()) {
        ThemeMode.entries.forEachIndexed { index, mode ->
            SegmentedButton(
                selected = theme == mode,
                onClick = { changeTheme(mode) },
                shape = SegmentedButtonDefaults.itemShape(index, ThemeMode.entries.size),
                icon = {},
                colors = SegmentedButtonDefaults.colors(
                    activeContainerColor = MaterialTheme.colorScheme.primary,
                    activeContentColor = MaterialTheme.colorScheme.onPrimary,
                ),
            ) {
                Text(when (mode) {
                    ThemeMode.SYSTEM -> "시스템"
                    ThemeMode.LIGHT -> "라이트"
                    ThemeMode.DARK -> "다크"
                })
            }
        }
    }
}

@Composable
internal fun LanguageOptions(lang: String, config: Settings, change: (Settings.() -> Settings) -> Unit) {
    val language = if (lang == "ja") "일본어" else "영어"
    Section("$language 대화 표시")
    Option("한국어 번역", config.translation) { change { copy(translation = it) } }
    if (lang == "ja") {
        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
        Option("후리가나", config.furigana) { change { copy(furigana = it) } }
    }
    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
    Option("내 대사 가리기", config.mask) { change { copy(mask = it) } }
}

@Composable
internal fun PlaybackOptions(lang: String, config: Settings, change: (Settings.() -> Settings) -> Unit) {
    val language = if (lang == "ja") "일본어" else "영어"
    Section("$language 음성 및 화면")
    Row(
        Modifier.fillMaxWidth().clickable(role = Role.Button, onClickLabel = "재생 속도 변경") {
            change { copy(speed = nextSpeed()) }
        }.heightIn(min = 56.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text("재생 속도", Modifier.weight(1f))
        Text("${config.speed}×", color = MaterialTheme.colorScheme.primary)
    }
    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
    Option("동작 줄이기", config.reduceMotion) { change { copy(reduceMotion = it) } }
}

@Composable
private fun Option(label: String, checked: Boolean, change: (Boolean) -> Unit) {
    Row(
        Modifier.fillMaxWidth().toggleable(checked, role = Role.Switch, onValueChange = change).heightIn(min = 56.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(label, Modifier.weight(1f))
        Switch(checked, onCheckedChange = null)
    }
}
