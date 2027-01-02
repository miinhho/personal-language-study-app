package io.github.miinhho.study.settings

import android.app.Application
import androidx.room.Room
import io.github.miinhho.study.StudyWrites
import io.github.miinhho.study.data.StudyDatabase
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.ThemeMode
import java.io.File
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.onEach
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class SettingsViewModelTest {
    @Test
    fun receivingPracticesDoesNotPreventRestorationButLocalStudyDoes() = runBlocking {
        val db = Room.inMemoryDatabaseBuilder(RuntimeEnvironment.getApplication(), StudyDatabase::class.java).build()
        try {
            val repository = StudyRepository(db)
            val modes = repository.restoreModes()
            val wakeups = Channel<RestoreMode>(Channel.UNLIMITED)
            val writes = StudyWrites(repository, this) { wakeups.send(modes.first()) }
            val practice = Json.decodeFromString<Practice>(File("../../contracts/practice-ja.json").readText())
            repository.receive(practice)
            assertEquals(RestoreMode.AVAILABLE, modes.first())
            writes.requestRestore()
            assertEquals(RestoreMode.REQUESTED, withTimeout(5_000) { wakeups.receive() })
            val request = requireNotNull(repository.restoreRequest())
            writes.cancelRestore()
            assertEquals(RestoreMode.CANCELLED, withTimeout(5_000) { wakeups.receive() })
            repository.finishRestore(request.id)
            assertEquals(RestoreMode.AVAILABLE, modes.first())
            repository.open(practice.id)
            assertEquals(RestoreMode.IN_USE, modes.first())
        } finally {
            db.close()
        }
    }

    @Test
    fun firstLocalStudyAfterAnEmptySnapshotDoesNotTurnIntoARestoredHistory() = runBlocking {
        val db = Room.inMemoryDatabaseBuilder(RuntimeEnvironment.getApplication(), StudyDatabase::class.java).build()
        try {
            val repository = StudyRepository(db)
            val modes = repository.restoreModes()
            repository.requestRestore()
            val request = requireNotNull(repository.restoreRequest())
            repository.applyRestore(request.id, emptySequence())
            assertEquals(RestoreMode.APPLIED, modes.first())
            repository.finishRestore(request.id)
            assertEquals(RestoreMode.EMPTY, modes.first())
            val practice = Json.decodeFromString<Practice>(File("../../contracts/practice-ja.json").readText())
            repository.receive(practice)
            assertEquals(RestoreMode.EMPTY, modes.first())
            repository.open(practice.id)
            assertEquals(RestoreMode.IN_USE, modes.first())
        } finally {
            db.close()
        }
    }

    @Test
    fun englishPreferencesAndJapaneseInventoryUpdateIndependently() = runBlocking {
        val db = Room.inMemoryDatabaseBuilder(RuntimeEnvironment.getApplication(), StudyDatabase::class.java).build()
        try {
            val repository = StudyRepository(db)
            val preferences = MutableStateFlow(Settings())
            val theme = MutableStateFlow(ThemeMode.SYSTEM)
            val japanese = MutableStateFlow(Settings(furigana = false))
            val viewModel = SettingsViewModel(repository.queries, preferences, japanese, theme)
            val practice = Json.decodeFromString<Practice>(File("../../contracts/practice-ja.json").readText())
            repository.receive(practice)
            repository.changeGeneration("en") { copy(daily = 0) }
            var initial = true
            val state = withTimeout(10_000L) {
                viewModel.state.onEach {
                    if (initial) {
                        initial = false
                        assertEquals(GenerationPlan(unread = 1), it.japanese)
                        assertEquals(GenerationPlan(GenerationSettings(daily = 0)), it.english)
                        repository.open(practice.id)
                        preferences.value = Settings(translation = false)
                        theme.value = ThemeMode.DARK
                    }
                }.first { it.japanese.unread == 0 && it.theme == ThemeMode.DARK && !it.settings.translation }
            }
            assertEquals(Settings(translation = false), state.englishSettings)
            assertEquals(Settings(furigana = false), state.japaneseSettings)
            assertEquals(GenerationPlan(GenerationSettings(daily = 0)), state.english)
            assertEquals(GenerationPlan(), state.japanese)
        } finally {
            db.close()
        }
    }
}
