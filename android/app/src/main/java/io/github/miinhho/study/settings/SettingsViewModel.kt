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
    val englishSettings: Settings = Settings(),
    val japaneseSettings: Settings = Settings(),
    val theme: ThemeMode = ThemeMode.SYSTEM,
    val english: GenerationPlan = GenerationPlan(),
    val japanese: GenerationPlan = GenerationPlan(),
) {
    val settings: Settings get() = if (lang == "ja") japaneseSettings else englishSettings
    val reduceSwitchMotion: Boolean get() = englishSettings.reduceMotion || japaneseSettings.reduceMotion
}

internal class SettingsViewModel(
    data: StudyQueries,
    english: Flow<Settings>,
    japanese: Flow<Settings>,
    theme: Flow<ThemeMode>,
) : ViewModel() {
    val state: Flow<SettingsUiState> = combine(
        english, japanese, theme, data.generationSettings(), data.unreadCounts(),
    ) { en, ja, mode, plans, counts ->
        fun plan(language: String) = GenerationPlan(plans[language] ?: GenerationSettings(), counts[language] ?: 0)
        SettingsUiState(
            englishSettings = en, japaneseSettings = ja,
            theme = mode, english = plan("en"), japanese = plan("ja"),
        )
    }
}
