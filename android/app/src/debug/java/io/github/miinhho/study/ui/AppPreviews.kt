package io.github.miinhho.study.ui

import androidx.compose.runtime.Composable
import androidx.compose.ui.tooling.preview.Preview
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.StudyState

@Preview(widthDp = 360, heightDp = 800)
@Composable
fun OwnerSetupPreview() {
    StudyTheme("en") {
        SettingsScreen("en", Settings(), "소유자 UID 등록 필요", {}, {}, {}, "sampleOwnerForLocalPreview")
    }
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun EnglishSettings() {
    StudyTheme("en") {
        SettingsScreen("en", Settings(), "동기화 완료", {}, {}, {})
    }
}

@Preview(widthDp = 320, heightDp = 640, fontScale = 1.3f)
@Composable
fun JapaneseSettings() {
    StudyTheme("ja") {
        SettingsScreen("ja", Settings(mask = true), "연결 실패 · 자동 재시도 예정", {}, {}, {})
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
