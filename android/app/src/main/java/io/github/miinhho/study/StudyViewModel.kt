package io.github.miinhho.study

import android.content.Context
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.MutablePreferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.emptyPreferences
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import dagger.hilt.android.lifecycle.HiltViewModel
import dagger.hilt.android.qualifiers.ApplicationContext
import io.github.miinhho.study.analytics.Ux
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
    internal val visits = ScreenVisits()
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

    internal val state = preferences.map { prefs ->
        val lang = prefs[language]?.takeIf { it == "ja" || it == "en" } ?: "en"
        AppPreferences(lang, prefs.mode(), settings(prefs[stringPreferencesKey(lang)]).reduceMotion)
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(), null)

    fun select(lang: String) = editPreference { prefs ->
        val old = prefs[language] ?: "en"
        prefs[language] = lang
        Change("language", old, lang)
    }

    fun selectTheme(mode: ThemeMode) = editPreference { prefs ->
        val old = prefs.mode()
        prefs[themeKey] = mode.name
        Change("theme", old, mode)
    }

    fun change(lang: String, transform: Settings.() -> Settings) = editPreference { prefs ->
        val key = stringPreferencesKey(lang)
        val old = settings(prefs[key])
        val next = old.transform()
        prefs[key] = json.encodeToString(next)
        when {
            old.translation != next.translation -> Change("translation", old.translation, next.translation)
            old.furigana != next.furigana -> Change("furigana", old.furigana, next.furigana)
            old.mask != next.mask -> Change("mask", old.mask, next.mask)
            old.speed != next.speed -> Change("speed", old.speed, next.speed)
            old.reduceMotion != next.reduceMotion -> Change("reduce_motion", old.reduceMotion, next.reduceMotion)
            else -> null
        }
    }

    // Values are compared only in memory. A successful return from edit()
    // confirms the write even when the language switch replaces the screen.
    private data class Change(val key: String, val before: Any, val after: Any)
    private var visit: String? = null
    private val originals = mutableMapOf<String, Any>()

    private fun editPreference(update: (MutablePreferences) -> Change?) {
        if (!Ux.enabled.value) {
            originals.clear()
            writes.submit { store.edit { update(it) } }
            return
        }
        val origin = Ux.snapshot()
        writes.submit {
            var change: Change? = null
            try {
                store.edit { change = update(it) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                change?.let { origin.emit("preference_result", "key" to it.key, "result" to "error") }
                throw e
            }
            val item = change ?: return@submit
            if (!Ux.enabled.value) return@submit
            if (visit != origin.visitId) {
                originals.clear()
                visit = origin.visitId
            }
            val changed = item.before != item.after
            val original = originals.getOrPut(item.key) { item.before }
            origin.emit(
                "preference_result", "key" to item.key,
                "result" to if (changed) "changed" else "unchanged",
                "reverted" to (changed && original == item.after),
            )
        }
    }
}

internal data class AppPreferences(val lang: String, val theme: ThemeMode, val reduceMotion: Boolean)
