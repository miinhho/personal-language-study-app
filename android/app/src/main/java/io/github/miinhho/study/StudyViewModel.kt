package io.github.miinhho.study

import android.content.Context
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import dagger.hilt.android.lifecycle.HiltViewModel
import dagger.hilt.android.qualifiers.ApplicationContext
import java.io.IOException
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.*
import kotlinx.coroutines.launch
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json

private val Context.preferences by preferencesDataStore("study")

@HiltViewModel
class StudyViewModel @Inject constructor(
    @ApplicationContext context: Context,
    private val repository: StudyRepository,
) : ViewModel() {
    private val store = context.preferences
    private val language = stringPreferencesKey("language")
    private val json = Json { ignoreUnknownKeys = true }
    private val errors = MutableSharedFlow<String>(extraBufferCapacity = 1)
    val messages = errors.asSharedFlow()

    private val preferences = store.data.catch {
        if (it !is IOException) throw it
        emit(androidx.datastore.preferences.core.emptyPreferences())
    }
    private val clock = MutableStateFlow(System.currentTimeMillis())

    private fun settings(raw: String?): Settings = try {
        json.decodeFromString<Settings>(raw ?: "{}")
    } catch (_: SerializationException) {
        Settings()
    }

    @OptIn(kotlinx.coroutines.ExperimentalCoroutinesApi::class)
    val state = preferences.map { it[language] ?: "en" }.distinctUntilChanged().flatMapLatest { lang ->
        val key = stringPreferencesKey(lang)
        val settings = preferences.map { settings(it[key]) }.distinctUntilChanged()
        combine(repository.observe(lang), settings, clock) { data, config, now ->
            data.copy(settings = config, now = maxOf(now, System.currentTimeMillis()))
        }
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5000), null)

    fun tick() { clock.value = System.currentTimeMillis() }

    fun update(action: suspend StudyRepository.() -> Unit) {
        viewModelScope.launch {
            try {
                repository.action()
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                errors.emit("저장하지 못했어요. 저장 공간을 확인하고 다시 시도해 주세요.")
            }
        }
    }

    fun select(lang: String) = update { store.edit { it[language] = lang } }

    fun change(lang: String, transform: Settings.() -> Settings) = update {
        val key = stringPreferencesKey(lang)
        store.edit { it[key] = json.encodeToString(settings(it[key]).transform()) }
    }

    suspend fun collect(source: Source) = repository.collect(source)
}
