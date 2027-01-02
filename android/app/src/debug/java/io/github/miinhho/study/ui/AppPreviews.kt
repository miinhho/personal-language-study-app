package io.github.miinhho.study.ui

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Modifier
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.miinhho.study.books.BookSearch
import io.github.miinhho.study.books.BookSearchUiState
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.practice.PracticeSearch
import io.github.miinhho.study.practice.PracticeSearchIndex
import io.github.miinhho.study.practice.PracticeSearchUiState
import io.github.miinhho.study.search.SearchScreen
import io.github.miinhho.study.settings.AnalyticsOption
import io.github.miinhho.study.settings.AppInfo
import io.github.miinhho.study.settings.FeedbackOptions
import io.github.miinhho.study.settings.GenerationPlan
import io.github.miinhho.study.settings.GenerationForm
import io.github.miinhho.study.settings.LanguageOptions
import io.github.miinhho.study.settings.PlaybackOptions
import io.github.miinhho.study.settings.RestoreConfirmation
import io.github.miinhho.study.settings.RestoreMode
import io.github.miinhho.study.settings.RestoreOptions
import io.github.miinhho.study.settings.SettingsScreen
import io.github.miinhho.study.settings.SettingsUiState
import io.github.miinhho.study.sync.SyncPhase
import io.github.miinhho.study.sync.SyncState

@Preview(widthDp = 380, heightDp = 240)
@Composable
fun EnglishAnalyticsPreview() {
    StudyTheme("en") {
        Column(Modifier.padding(horizontal = 21.dp)) { AnalyticsOption(false, false) {} }
    }
}

@Preview(widthDp = 320, heightDp = 280, fontScale = 1.3f)
@Composable
fun JapaneseAnalyticsPreview() {
    StudyTheme("ja", dark = true) {
        Column(Modifier.padding(horizontal = 21.dp)) { AnalyticsOption(true, false) {} }
    }
}

@Composable
private fun SettingsPreview(
    state: SettingsUiState,
    phase: SyncPhase,
    openSync: Boolean = false,
    restore: RestoreMode? = null,
) {
    SettingsScreen(
        state = state,
        status = SyncState(phase),
        back = {},
        change = {},
        submitGeneration = { _, _ -> },
        connect = {},
        openSync = openSync,
        restore = { restore?.let { RestoreOptions(it, SyncState(phase), {}, {}) } },
    )
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun RestoreAvailablePreview() {
    StudyTheme("en") {
        SettingsPreview(SettingsUiState(), SyncPhase.SYNCED, openSync = true, restore = RestoreMode.AVAILABLE)
    }
}

@Preview(widthDp = 320, heightDp = 640, fontScale = 1.3f)
@Composable
fun RestoreWaitingPreview() {
    StudyTheme("ja", dark = true) {
        SettingsPreview(SettingsUiState(lang = "ja"), SyncPhase.WAITING_FOR_PC, openSync = true, restore = RestoreMode.REQUESTED)
    }
}

@Preview(widthDp = 320, heightDp = 580, fontScale = 1.3f)
@Composable
fun RestoreConfirmationPreview() {
    StudyTheme("en") { RestoreConfirmation(true, {}, {}) }
}

@Preview(widthDp = 320, heightDp = 640, fontScale = 1.3f)
@Composable
fun RestoreIncompletePreview() {
    StudyTheme("en") {
        SettingsPreview(SettingsUiState(), SyncPhase.RESTORE_INCOMPLETE, openSync = true, restore = RestoreMode.REQUESTED)
    }
}

@Preview(widthDp = 360, heightDp = 800)
@Composable
fun SignInPreview() {
    StudyTheme("en") {
        SettingsPreview(SettingsUiState(), SyncPhase.SIGN_IN, openSync = true)
    }
}

@Preview(widthDp = 320, heightDp = 640, fontScale = 1.3f)
@Composable
fun FeedbackSettingsPreview() {
    StudyTheme("ja") {
        CompositionLocalProvider(LocalFeedback provides FeedbackActions(true, {}, {})) {
            Column(Modifier.padding(horizontal = 21.dp)) {
                FeedbackOptions()
                AppInfo()
            }
        }
    }
}

@Preview(widthDp = 320, heightDp = 640, fontScale = 1.3f)
@Composable
fun FeedbackDialogPreview() {
    StudyTheme("ja", dark = true) {
        FeedbackForm({}, {})
    }
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun OfflineSettingsPreview() {
    StudyTheme("en") {
        SettingsPreview(SettingsUiState(), SyncPhase.DISABLED, openSync = true)
    }
}

@Preview(widthDp = 380)
@Composable
fun JapaneseGenerationPreview() {
    StudyTheme("ja") {
        GenerationForm("일본어", "3", {}, "21", {}, {}, {})
    }
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun EnglishSettings() {
    StudyTheme("en") {
        val state = SettingsUiState(english = GenerationPlan(unread = 6), japanese = GenerationPlan(unread = 21))
        SettingsPreview(state, SyncPhase.SYNCED)
    }
}

@Preview(widthDp = 320, heightDp = 640, fontScale = 1.3f)
@Composable
fun JapaneseSettings() {
    StudyTheme("ja") {
        val state = SettingsUiState(
            lang = "ja", japaneseSettings = Settings(mask = true),
            english = GenerationPlan(GenerationSettings(daily = 0)),
            japanese = GenerationPlan(GenerationSettings(10, 100), unread = 99),
        )
        SettingsPreview(state, SyncPhase.RETRY)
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
        val state = PracticeSearchUiState("", PracticeSearchIndex(listOf(trip)).all, false, emptyMap())
        SearchScreen(false, {}) { query -> PracticeSearch(state, query.value, { _, _ -> }, {}) }
    }
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun BookSearchPreview() {
    StudyTheme("ja") {
        SearchScreen(true, {}) { query -> BookSearch(BookSearchUiState("ja"), query.value, {}, {}) }
    }
}

@Preview(widthDp = 320, heightDp = 480, fontScale = 1.3f)
@Composable
fun JapaneseDisplayOptions() {
    StudyTheme("ja", dark = true) {
        Column(Modifier.padding(horizontal = 21.dp)) {
            val settings = Settings(mask = true, speed = 1.2f)
            LanguageOptions(SettingsUiState(lang = "ja", japaneseSettings = settings), {})
            PlaybackOptions(settings, {})
        }
    }
}
