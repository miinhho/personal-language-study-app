package io.github.miinhho.study.settings

import androidx.activity.compose.BackHandler
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.analytics.Ux
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.ThemeMode
import io.github.miinhho.study.sync.SyncState
import io.github.miinhho.study.ui.TopBar
import io.github.miinhho.study.ui.StudyTheme
import kotlinx.coroutines.flow.Flow

private enum class SettingsSection { Theme, Generation, Language, Playback, Sync, Analytics, Feedback, About }

@Composable
internal fun SettingsScreen(
    state: SettingsUiState,
    status: SyncState,
    back: () -> Unit,
    change: (Settings.() -> Settings) -> Unit,
    submitGeneration: (String, GenerationSettings) -> Unit,
    connect: () -> Unit,
    changeTheme: (ThemeMode) -> Unit = {},
    openSync: Boolean = false,
    language: (String) -> Unit = {},
    restore: @Composable () -> Unit = {},
) {
    SettingsLayout(back) {
        SettingsContent(state, status, change, submitGeneration, connect, changeTheme, openSync, language, restore)
    }
}

@Composable
private fun SettingsLayout(
    back: () -> Unit,
    content: @Composable () -> Unit,
) {
    var page by rememberSaveable { mutableStateOf<AboutPage?>(null) }
    val holder = rememberSaveableStateHolder()
    BackHandler(enabled = page != null) { page = null }
    Column(Modifier.fillMaxSize()) {
        TopBar(page?.title ?: "학습 설정", { if (page != null) page = null else back() })
        when (page) {
            AboutPage.Sources -> VocabularySources()
            AboutPage.Licenses -> LibraryLicenses()
            null -> holder.SaveableStateProvider("settings") {
                CompositionLocalProvider(LocalOpenAbout provides { page = it }, content = content)
            }
        }
    }
}

@Composable
internal fun SettingsRoute(
    states: Flow<SettingsUiState>,
    back: () -> Unit,
    lang: String,
    content: @Composable (SettingsUiState) -> Unit,
) {
    StudyTheme(lang, dark = MaterialTheme.colorScheme.background.luminance() < 0.5f) {
        SettingsLayout(back) {
            ScreenState(states, content = content)
        }
    }
}

@Composable
internal fun SettingsContent(
    state: SettingsUiState,
    status: SyncState,
    change: (Settings.() -> Settings) -> Unit,
    submitGeneration: (String, GenerationSettings) -> Unit,
    connect: () -> Unit,
    changeTheme: (ThemeMode) -> Unit,
    openSync: Boolean,
    language: (String) -> Unit,
    restore: @Composable () -> Unit = {},
) {
    val start = if (openSync) SettingsSection.Sync else SettingsSection.Theme
    val scroll = rememberLazyListState(initialFirstVisibleItemIndex = start.ordinal)
    LazyColumn(state = scroll, contentPadding = PaddingValues(start = 21.dp, end = 21.dp, bottom = 24.dp)) {
        items(SettingsSection.entries, key = { it.name }, contentType = { it }) { section ->
            when (section) {
                SettingsSection.Theme -> ThemePicker(state.theme, changeTheme)
                SettingsSection.Generation -> GenerationOptions(state, language, submitGeneration)
                SettingsSection.Language -> LanguageOptions(state.lang, state.settings, change)
                SettingsSection.Playback -> PlaybackOptions(state.settings, change)
                SettingsSection.Sync -> {
                    SyncOptions(status, connect)
                    restore()
                }
                SettingsSection.Analytics -> if (Ux.available) {
                    val enabled by Ux.enabled.collectAsStateWithLifecycle()
                    val saving by Ux.saving.collectAsStateWithLifecycle()
                    val failed by Ux.failed.collectAsStateWithLifecycle()
                    AnalyticsOption(enabled, saving, Ux::setEnabled)
                    if (failed && !saving) {
                        Text("분석 설정을 저장하거나 적용하지 못했어요. 다시 시작하기 전에 수집 중지를 확인해 주세요.")
                        TextButton({ Ux.setEnabled(false) }) { Text("수집 중지 다시 시도") }
                    }
                }
                SettingsSection.Feedback -> FeedbackOptions()
                SettingsSection.About -> AppInfo()
            }
        }
    }
}

@Composable
internal fun Section(title: String) = Section(title, Modifier.padding(top = 24.dp, bottom = 4.dp))

@Composable
internal fun Section(title: String, modifier: Modifier) {
    Text(
        title, modifier.semantics { heading() },
        fontSize = 17.sp, fontWeight = FontWeight.Bold,
    )
}
