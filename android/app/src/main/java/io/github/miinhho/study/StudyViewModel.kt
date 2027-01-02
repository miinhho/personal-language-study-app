package io.github.miinhho.study

import android.content.Context
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.emptyPreferences
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import dagger.hilt.android.lifecycle.HiltViewModel
import dagger.hilt.android.qualifiers.ApplicationContext
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.ThemeMode
import io.github.miinhho.study.settings.restoreModes
import io.github.miinhho.study.sync.Sync
import java.io.IOException
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.*
import kotlinx.coroutines.launch
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json

private val Context.preferences by preferencesDataStore("study")

internal fun Flow<Preferences>.retryReads(): Flow<Preferences> = flow {
    var initialized = false
    this@retryReads.retryWhen { cause, attempt ->
        if (cause !is IOException) return@retryWhen false
        if (!initialized) emit(emptyPreferences())
        delay(1_000L shl attempt.coerceAtMost(5).toInt())
        true
    }.collect {
        initialized = true
        emit(it)
    }
}

@HiltViewModel
class StudyViewModel @Inject constructor(
    @ApplicationContext context: Context,
    repository: StudyRepository,
) : ViewModel() {
    private val store = context.preferences
    private val language = stringPreferencesKey("language")
    private val themeKey = stringPreferencesKey("theme")
    private val json = Json { ignoreUnknownKeys = true }
    internal val queries = repository.screenQueries(viewModelScope)
    internal val writes = StudyWrites(repository, viewModelScope) { Sync.scheduleRestore(context) }
    internal val restore = repository.restoreModes()
    // Keep the last successful read across stops so a retry cannot reset the language.
    private val preferences = store.data.retryReads()
        .shareIn(viewModelScope, SharingStarted.Lazily, replay = 1)
    private fun settings(raw: String?): Settings = try {
        json.decodeFromString<Settings>(raw ?: "{}")
    } catch (_: SerializationException) {
        Settings()
    }

    internal val theme = preferences.map { it.mode() }.distinctUntilChanged()

    private fun Preferences.mode() =
        ThemeMode.entries.firstOrNull { it.name == this[themeKey] } ?: ThemeMode.SYSTEM

    internal fun settingsFor(lang: String): Flow<Settings> {
        val key = stringPreferencesKey(lang)
        return preferences.map { settings(it[key]) }.distinctUntilChanged()
    }

    // Respond to the tap immediately, including a second tap before DataStore
    // acknowledges the first. DataStore serializes edits and owns restoration.
    private class Selection(val lang: String)
    private val selection = MutableStateFlow<Selection?>(null)
    internal val requestedLanguage get() = selection.value?.lang

    internal val state = combine(preferences, selection) { prefs, selected ->
        val lang = selected?.lang ?: prefs[language]?.takeIf { it == "ja" || it == "en" } ?: "en"
        val reduceMotion = settings(prefs[stringPreferencesKey(lang)]).reduceMotion
        val other = if (lang == "en") "ja" else "en"
        AppPreferences(lang, prefs.mode(), reduceMotion, reduceMotion || settings(prefs[stringPreferencesKey(other)]).reduceMotion)
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(), null)

    fun select(lang: String) {
        val request = Selection(lang)
        selection.value = request
        writes.submit {
            try {
                store.edit { it[language] = lang }
            } catch (error: Exception) {
                selection.compareAndSet(request, null)
                throw error
            }
        }
    }

    fun selectTheme(mode: ThemeMode) = writes.submit { store.edit { it[themeKey] = mode.name } }

    fun change(lang: String, transform: Settings.() -> Settings) = writes.submit {
        val key = stringPreferencesKey(lang)
        store.edit { it[key] = json.encodeToString(settings(it[key]).transform()) }
    }
}

internal data class AppPreferences(
    val lang: String,
    val theme: ThemeMode,
    val reduceMotion: Boolean,
    val reduceSwitchMotion: Boolean,
)
