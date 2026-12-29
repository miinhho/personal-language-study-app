package io.github.miinhho.study.ui

import androidx.compose.runtime.Composable
import androidx.compose.ui.tooling.preview.Preview
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.StudyState

@Preview(widthDp = 360, heightDp = 800)
@Composable
fun OwnerSetupPreview() {
    StudyTheme("en") {
        SettingsScreen(
            StudyState(), "소유자 UID 등록 필요", {}, {}, { _, _ -> }, {},
            setupUid = "sampleOwnerForLocalPreview", openSync = true,
        )
    }
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun OfflineSettingsPreview() {
    StudyTheme("en") {
        SettingsScreen(StudyState(), "동기화 설정 없음", {}, {}, { _, _ -> }, {}, canConnect = false, openSync = true)
    }
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun EnglishSettings() {
    StudyTheme("en") {
        val state = StudyState(unreadCounts = mapOf("en" to 6, "ja" to 21))
        SettingsScreen(state, "동기화 완료", {}, {}, { _, _ -> }, {})
    }
}

@Preview(widthDp = 320, heightDp = 640, fontScale = 1.3f)
@Composable
fun JapaneseSettings() {
    StudyTheme("ja") {
        val state = StudyState(
            lang = "ja", settings = Settings(mask = true),
            generationSettings = mapOf("en" to GenerationSettings(daily = 0), "ja" to GenerationSettings(10, 100)),
            unreadCounts = mapOf("ja" to 99),
        )
        SettingsScreen(state, "연결 실패 · 자동 재시도 예정", {}, {}, { _, _ -> }, {})
    }
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun PracticeSearchPreview() {
    val lines = listOf(
        Line(false, "Are you close?", "거의 다 왔어?", emptyList()),
        Line(true, "Two more stops.", "두 정거장 남았어.", emptyList()),
    )
    val trip = Practice("train", "en", "약속 장소로 가는 길", "여행·이동", "지하철", 1L, lines)
    StudyTheme("en") {
        SearchScreen(StudyState(practices = listOf(trip)), false, {}, { _, _ -> }, {}, {}, {})
    }
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun BookSearchPreview() {
    StudyTheme("ja") {
        SearchScreen(StudyState(lang = "ja"), true, {}, { _, _ -> }, {}, {}, {})
    }
}
