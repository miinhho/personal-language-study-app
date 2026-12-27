package io.github.miinhho.study.data

import android.app.Application
import androidx.room.Room
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.sync.Envelope
import io.github.miinhho.study.sync.Relay
import io.github.miinhho.study.sync.exchange
import java.io.IOException
import java.time.LocalDate
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class GenerationSettingsTest {
    private lateinit var db: StudyDatabase
    private lateinit var repository: StudyRepository

    @Before fun setup() {
        db = Room.inMemoryDatabaseBuilder(RuntimeEnvironment.getApplication(), StudyDatabase::class.java).build()
        repository = StudyRepository(db)
    }

    @After fun close() = db.close()

    private val practice = Practice(
        "one", "en", "A ticket", "Travel", "Buy a ticket", 1,
        listOf(
            Line(true, "A ticket.", "표 한 장.", listOf(Usage(2, 8, "ticket", "ticket", "ticket", "표"))),
            Line(false, "Here.", "여기요.", emptyList()),
        ),
    )

    @Test fun defaultsChangesAndUnreadCountsArePerLanguage() = runBlocking {
        suspend fun state() = repository.observe("en").first()
        assertEquals(GenerationSettings(), state().generation("en"))
        repository.receive(practice)
        repository.receive(practice.copy(id = "two", lang = "ja"))
        repository.receive(practice.copy(id = "three"))
        repository.bookmark("one")
        assertEquals(2, state().unreadCount("en"))
        assertEquals(1, state().unreadCount("ja"))
        repository.open("one")
        assertEquals(1, state().unreadCount("en"))
        repository.changeGeneration("en") { copy(daily = 0, unreadLimit = 100) }
        repository.changeGeneration("ja") { copy(daily = 10, unreadLimit = 1) }
        assertEquals(GenerationSettings(0, 100), state().generation("en"))
        assertEquals(GenerationSettings(10, 1), state().generation("ja"))
        assertEquals(state().generation("ja"), repository.observe("ja").first().generation("ja"))
        assertEquals(listOf("open"), state().events.map { it.kind })
        assertTrue(runCatching { repository.changeGeneration("en") { copy(daily = 11) } }.isFailure)
        assertTrue(runCatching { repository.changeGeneration("en") { copy(unreadLimit = 0) } }.isFailure)
        assertEquals(2, repository.pending().count { it.kind == "generation" })
    }

    @Test fun rapidEditsAndRestartKeepStrictOrderAndResetToDefaults() = runBlocking {
        repository.changeGeneration("en") { copy(daily = 0) }
        repository = StudyRepository(db)
        repository.changeGeneration("en") { copy(daily = 3) }
        repository.changeGeneration("en") { copy(unreadLimit = 22) }
        val events = repository.pending().filter { it.kind == "generation" }.sortedBy { it.at }
        assertEquals(listOf(GenerationSettings(0, 21), GenerationSettings(), GenerationSettings(3, 22)), events.map { it.generation })
        assertTrue(events.zipWithNext().all { (a, b) -> a.at < b.at })
        assertTrue(events.all { LocalDate.parse(it.day) != null })
        assertEquals(3, events.map { it.id }.distinct().size)
        assertEquals(GenerationSettings(3, 22), repository.observe("en").first().generation("en"))
        repository.changeGeneration("en") { this }
        assertEquals(3, repository.pending().size)
    }

    @Test fun explicitResendQueuesNewEventsForAcknowledgedValuesAndFreshDefaults() = runBlocking {
        repository.changeGeneration("en") { copy(daily = 0, unreadLimit = 8) }
        val acknowledged = repository.pending().single()
        repository.acknowledge(acknowledged.id)
        repository = StudyRepository(db)
        repository.changeGeneration("en", sendUnchanged = true) { this }
        val resent = repository.pending().single()
        assertTrue(resent.id != acknowledged.id)
        assertTrue(resent.at > acknowledged.at)
        assertEquals(acknowledged.generation, resent.generation)
        assertEquals(resent.id, db.study().generationSettings("en")!!.id)
        assertNull(db.study().generationSettings("ja"))
        repository.changeGeneration("ja", sendUnchanged = true) { this }
        val queued = StudyRepository(db).pending()
        assertEquals(2, queued.size)
        assertEquals(GenerationSettings(), queued.single { it.lang == "ja" }.generation)
    }

    @Test fun staleAndTiedUpdatesCannotReplaceTheLatestSetting() = runBlocking {
        val dao = db.study()
        dao.insertGeneration(GenerationRow("en", 4, 25, 100, "b"))
        dao.updateGeneration("en", 1, 2, 99, "z")
        dao.updateGeneration("en", 1, 2, 100, "a")
        assertEquals(GenerationSettings(4, 25), dao.generationSettings("en")!!.model())
        dao.updateGeneration("en", 5, 26, 100, "c")
        dao.updateGeneration("en", 6, 27, 101, "a")
        assertEquals(GenerationSettings(6, 27), dao.generationSettings("en")!!.model())
        val future = System.currentTimeMillis() + 60_000
        dao.insertGeneration(GenerationRow("ja", 7, 30, future, "future"))
        repository.changeGeneration("ja") { copy(daily = 8) }
        assertEquals(future + 1, dao.generationSettings("ja")!!.at)
        assertEquals(future + 1, repository.pending().single().at)
    }

    @Test fun versionTwoMigratesWithoutLosingPendingEventsAndSettingsSurviveReopen() = runBlocking {
        val context = RuntimeEnvironment.getApplication()
        val name = "g.db"
        fun open() = Room.databaseBuilder(context, StudyDatabase::class.java, name)
            .addMigrations(StudyDatabase.enableSync, StudyDatabase.generationSettings).build()
        var disk = open()
        try {
            var repo = StudyRepository(disk)
            repo.receive(practice)
            repo.open(practice.id)
            val pending = repo.pending()
            disk.openHelper.writableDatabase.apply {
                execSQL("DROP TABLE generation_settings")
                version = 2
            }
            disk.close()
            disk = open()
            repo = StudyRepository(disk)
            assertEquals(pending, repo.pending())
            assertEquals(GenerationSettings(), repo.observe("en").first().generation("en"))
            repo.changeGeneration("en") { copy(daily = 0) }
            disk.close()
            disk = open()
            repo = StudyRepository(disk)
            assertEquals(GenerationSettings(0, 21), repo.observe("en").first().generation("en"))
            assertEquals(2, repo.pending().size)
            assertEquals(pending.single(), repo.observe("en").first().events.single())
        } finally {
            disk.close()
            context.deleteDatabase(name)
        }
    }

    @Test fun failedOutboxWriteRollsBackSetting() = runBlocking {
        db.openHelper.writableDatabase.execSQL(
            "CREATE TRIGGER reject BEFORE INSERT ON outbox BEGIN SELECT RAISE(ABORT, 'failed'); END",
        )
        assertTrue(runCatching { repository.changeGeneration("en") { copy(daily = 0) } }.isFailure)
        assertNull(db.study().generationSettings("en"))
        assertTrue(repository.pending().isEmpty())
    }

    @Test fun offlinePublicationResumesAndSendsExplicitDefaultsAndZero() = runBlocking {
        repository.changeGeneration("ja") { copy(daily = 0) }
        repository.changeGeneration("ja") { copy(daily = 3) }
        val remote = mutableMapOf<String, Envelope>()
        var fail = true
        val relay = object : Relay {
            override suspend fun practices(after: String) = emptyList<Envelope>()
            override suspend fun acknowledge(practice: Envelope) = error("No practices")
            override suspend fun publish(events: List<Envelope>): List<Envelope> {
                val existing = events.mapNotNull { remote.putIfAbsent(it.id, it) }
                if (fail) throw IOException("offline")
                return existing
            }
        }
        assertTrue(runCatching { exchange(repository, relay) }.exceptionOrNull() is IOException)
        assertEquals(2, repository.pending().size)
        repository = StudyRepository(db)
        fail = false
        assertTrue(exchange(repository, relay))
        assertEquals(2, repository.pending().size)
        val documents = remote.values.map { Json.parseToJsonElement(it.payload!!).jsonObject }
        assertTrue(documents.all { it.keys == setOf("id", "lang", "kind", "at", "day", "generation") })
        val settings = documents.map { it.getValue("generation").jsonObject }
        assertTrue(settings.all { it.keys == setOf("daily", "unreadLimit") })
        assertEquals(setOf("0", "3"), settings.map { it.getValue("daily").jsonPrimitive.content }.toSet())
        assertTrue(settings.all { it.getValue("unreadLimit").jsonPrimitive.content == "21" })
        remote.replaceAll { _, value -> value.copy(acked = true) }
        assertTrue(exchange(repository, relay))
        assertTrue(repository.pending().isEmpty())
        assertEquals(GenerationSettings(), repository.observe("ja").first().generation("ja"))
    }
}
