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
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.ThemeMode
import java.io.IOException
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.async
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
    private val repository: StudyRepository,
) : ViewModel() {
    private val store = context.preferences
    private val language = stringPreferencesKey("language")
    private val themeKey = stringPreferencesKey("theme")
    private val json = Json { ignoreUnknownKeys = true }
    private val notices = MutableSharedFlow<String>(extraBufferCapacity = 1)
    val messages = notices.asSharedFlow()

    // Keep the last successful read across stops so a retry cannot reset the language.
    private val preferences = store.data.retryReads()
        .shareIn(viewModelScope, SharingStarted.Lazily, replay = 1)
    private val clock = MutableStateFlow(System.currentTimeMillis())
    private val readFailed = MutableStateFlow(false)
    val storageUnavailable = readFailed.asStateFlow()

    private fun settings(raw: String?): Settings = try {
        json.decodeFromString<Settings>(raw ?: "{}")
    } catch (_: SerializationException) {
        Settings()
    }

    @OptIn(kotlinx.coroutines.ExperimentalCoroutinesApi::class)
    val state = preferences.map { it[language] ?: "en" }.distinctUntilChanged().flatMapLatest { lang ->
        val key = stringPreferencesKey(lang)
        val config = preferences.map { prefs ->
            val theme = ThemeMode.entries.firstOrNull { it.name == prefs[themeKey] } ?: ThemeMode.SYSTEM
            settings(prefs[key]) to theme
        }.distinctUntilChanged()
        combine(repository.observe(lang), config, clock) { data, (settings, theme), now ->
            data.copy(settings = settings, theme = theme, now = maxOf(now, System.currentTimeMillis()))
        }
    }.onEach {
        readFailed.value = false
    }.catch { error ->
        if (error !is Exception || error is CancellationException) throw error
        readFailed.value = true
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5000), null)

    fun tick() { clock.value = System.currentTimeMillis() }

    private fun update(action: suspend () -> Unit) {
        viewModelScope.launch {
            try {
                action()
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                notices.emit("저장하지 못했어요. 다시 시도해 주세요.")
            }
        }
    }

    fun select(lang: String) = update { store.edit { it[language] = lang } }

    fun selectTheme(mode: ThemeMode) = update { store.edit { it[themeKey] = mode.name } }

    fun change(lang: String, transform: Settings.() -> Settings) = update {
        val key = stringPreferencesKey(lang)
        store.edit { it[key] = json.encodeToString(settings(it[key]).transform()) }
    }

    fun submitGeneration(lang: String, settings: GenerationSettings) = update {
        repository.changeGeneration(lang, sendUnchanged = true) { settings }
        notices.emit("새 실습 설정을 저장했어요. 동기화할 때 PC로 보내요.")
    }

    fun open(id: String, line: Int?) = update { repository.open(id, line) }
    fun bookmark(id: String) = update { repository.bookmark(id) }
    fun position(id: String, line: Int, offset: Int) = update { repository.position(id, line, offset) }
    fun log(id: String, kind: String, line: Int, source: Source?) = update {
        repository.log(id, kind, line, source)
    }

    fun createFolder(lang: String, name: String, wordId: String?) = update {
        repository.createFolder(lang, name, wordId)
    }
    fun deleteFolder(id: String) = update { repository.deleteFolder(id) }
    fun toggleMembership(folderId: String, wordId: String) = update { repository.toggle(folderId, wordId) }
    fun grade(wordId: String, rating: Int) = update { repository.grade(wordId, rating) }

    // Leaving chat cancels the wait for the word ID, not the submitted Room transaction.
    suspend fun collect(source: Source): String = viewModelScope.async { repository.collect(source) }.await()
}
