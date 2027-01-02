package io.github.miinhho.study.settings

import androidx.compose.animation.animateContentSize
import androidx.compose.animation.core.tween
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.toggleable
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.ThemeMode

@Composable
internal fun ThemePicker(theme: ThemeMode, changeTheme: (ThemeMode) -> Unit) {
    Section("테마", Modifier.padding(top = 12.dp, bottom = 8.dp))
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
internal fun LanguageOptions(state: SettingsUiState, change: (Settings.() -> Settings) -> Unit) {
    val config = state.settings
    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
    Option("한국어 번역", config.translation) { change { copy(translation = it) } }
    val motion = if (state.reduceSwitchMotion) Modifier else Modifier.animateContentSize(tween(150))
    Column(Modifier.fillMaxWidth().then(motion)) {
        if (state.lang == "ja") {
            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            Option("후리가나", config.furigana) { change { copy(furigana = it) } }
        }
    }
    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
    Option("내 대사 가리기", config.mask) { change { copy(mask = it) } }
}

@Composable
internal fun PlaybackOptions(config: Settings, change: (Settings.() -> Settings) -> Unit) {
    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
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
    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
}

@Composable
internal fun AnalyticsOption(enabled: Boolean, saving: Boolean, onChange: (Boolean) -> Unit) {
    var details by rememberSaveable { mutableStateOf(false) }
    Section("사용 경험 개선")
    Option("사용 분석 허용", enabled, interactive = !saving, change = onChange)
    AnalysisNote("학습 활동과 외부 통신 응답 시간을 PostHog로 보내요.")
    TextButton(onClick = { details = !details }) {
        Text(if (details) "접기" else "자세히 보기")
    }
    if (details) {
        AnalysisNote(
            "미국 PostHog 서버에 임의의 설치 ID, 앱 버전, 학습 언어, 동작 결과와 통신 작업별 소요 시간을 보내요. " +
                "분석 이벤트는 기본 12개월 보관돼요.\n\n" +
                "사용 분석을 끄면 전송 대기 기록을 지워요. 이미 보낸 기록은 남아요.",
        )
    }
}

@Composable
private fun AnalysisNote(text: String) {
    Text(
        text,
        style = MaterialTheme.typography.bodyMedium,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

@Composable
internal fun Option(label: String, checked: Boolean, interactive: Boolean = true, change: (Boolean) -> Unit) {
    Row(
        Modifier.fillMaxWidth().toggleable(checked, enabled = interactive, role = Role.Switch, onValueChange = change).heightIn(min = 56.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(label, Modifier.weight(1f))
        Switch(checked, onCheckedChange = null)
    }
}
