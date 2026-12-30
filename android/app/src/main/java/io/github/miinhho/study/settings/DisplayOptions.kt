package io.github.miinhho.study.settings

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
internal fun AnalyticsOption(enabled: Boolean, replay: Boolean, onReplay: (Boolean) -> Unit, onChange: (Boolean) -> Unit) {
    var details by rememberSaveable { mutableStateOf(false) }
    Section("사용 경험 개선")
    Option("사용 분석 허용", enabled, onChange)
    AnalysisNote("화면 이동, 재생, 복습 기록을 PostHog로 보내요.")
    if (enabled) {
        Option("화면 녹화 허용", replay, onReplay)
        AnalysisNote("앱을 쓸 때마다 화면과 터치를 녹화해요. 대화와 검색어도 보여요.")
    }
    TextButton(onClick = { details = !details }) {
        Text(if (details) "접기" else "자세히 보기")
    }
    if (details) {
        AnalysisNote(
            "미국 PostHog 서버에 임의의 설치 ID, 앱 버전, 학습 언어와 동작 결과를 보내요. " +
                "분석 이벤트는 기본 12개월 보관돼요.\n\n" +
                "녹화를 켜면 뜻과 단어장 이름 등 화면에 보이는 내용도 전송돼요. 소리와 기기 로그는 제외해요.\n\n" +
                "녹화를 끄면 전송 대기 중인 녹화를 지워요. 사용 분석을 끄면 녹화도 꺼지고 전송 대기 기록을 모두 지워요. 이미 보낸 기록은 남아요.",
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
private fun Option(label: String, checked: Boolean, change: (Boolean) -> Unit) {
    Row(
        Modifier.fillMaxWidth().toggleable(checked, role = Role.Switch, onValueChange = change).heightIn(min = 56.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(label, Modifier.weight(1f))
        Switch(checked, onCheckedChange = null)
    }
}
