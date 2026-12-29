package io.github.miinhho.study.settings

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.ThemeMode
import io.github.miinhho.study.ui.TopBar
import kotlinx.coroutines.flow.Flow

private enum class SettingsSection { Theme, Generation, Language, Sync, Sources }

@Composable
internal fun SettingsScreen(
    state: SettingsUiState,
    status: String,
    back: () -> Unit,
    change: (Settings.() -> Settings) -> Unit,
    submitGeneration: (String, GenerationSettings) -> Unit,
    connect: () -> Unit,
    setupUid: String? = null,
    canConnect: Boolean = true,
    changeTheme: (ThemeMode) -> Unit = {},
    openSync: Boolean = false,
) {
    SettingsLayout(back) {
        SettingsContent(state, status, change, submitGeneration, connect, setupUid, canConnect, changeTheme, openSync)
    }
}

@Composable
private fun SettingsLayout(back: () -> Unit, content: @Composable () -> Unit) {
    Column(Modifier.fillMaxSize()) {
        TopBar("학습 설정", back)
        content()
    }
}

@Composable
internal fun SettingsRoute(
    states: Flow<SettingsUiState>,
    back: () -> Unit,
    content: @Composable (SettingsUiState) -> Unit,
) {
    SettingsLayout(back) {
        ScreenState(states, content = content)
    }
}

@Composable
internal fun SettingsContent(
    state: SettingsUiState,
    status: String,
    change: (Settings.() -> Settings) -> Unit,
    submitGeneration: (String, GenerationSettings) -> Unit,
    connect: () -> Unit,
    setupUid: String?,
    canConnect: Boolean,
    changeTheme: (ThemeMode) -> Unit,
    openSync: Boolean,
) {
    val start = if (openSync) SettingsSection.Sync else SettingsSection.Theme
    val scroll = rememberLazyListState(initialFirstVisibleItemIndex = start.ordinal)
    LazyColumn(state = scroll, contentPadding = PaddingValues(start = 21.dp, end = 21.dp, bottom = 24.dp)) {
        items(SettingsSection.entries, key = { it.name }) { section ->
            when (section) {
                SettingsSection.Theme -> ThemePicker(state.theme, changeTheme)
                SettingsSection.Generation -> GenerationOptions(state.english, state.japanese, submitGeneration)
                SettingsSection.Language -> LanguageOptions(state.lang, state.settings, change)
                SettingsSection.Sync -> SyncOptions(status, setupUid, canConnect, connect)
                SettingsSection.Sources -> DictionarySources()
            }
        }
    }
}

@Composable
internal fun Section(title: String) {
    Text(
        title, Modifier.padding(top = 24.dp, bottom = 4.dp).semantics { heading() },
        color = MaterialTheme.colorScheme.primary, fontSize = 14.sp, fontWeight = FontWeight.Bold,
    )
}
