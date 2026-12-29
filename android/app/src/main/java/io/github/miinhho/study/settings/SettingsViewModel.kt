package io.github.miinhho.study.settings

import androidx.lifecycle.ViewModel
import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.ThemeMode
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine

internal data class GenerationPlan(
    val config: GenerationSettings = GenerationSettings(),
    val unread: Int = 0,
)

internal data class SettingsUiState(
    val lang: String = "en",
    val settings: Settings = Settings(),
    val theme: ThemeMode = ThemeMode.SYSTEM,
    val english: GenerationPlan = GenerationPlan(),
    val japanese: GenerationPlan = GenerationPlan(),
)

internal class SettingsViewModel(
    lang: String,
    data: StudyQueries,
    settings: Flow<Settings>,
    theme: Flow<ThemeMode>,
) : ViewModel() {
    val state: Flow<SettingsUiState> = combine(
        settings, theme, data.generationSettings(), data.unreadCounts(),
    ) { preferences, mode, plans, counts ->
        fun plan(language: String) = GenerationPlan(plans[language] ?: GenerationSettings(), counts[language] ?: 0)
        SettingsUiState(lang, preferences, mode, english = plan("en"), japanese = plan("ja"))
    }
}
