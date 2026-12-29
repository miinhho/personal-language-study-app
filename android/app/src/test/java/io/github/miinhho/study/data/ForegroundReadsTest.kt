package io.github.miinhho.study.data

import android.app.Application
import androidx.room.Room
import androidx.room.RoomDatabase
import io.github.miinhho.study.model.Practice
import java.io.File
import java.util.concurrent.ConcurrentLinkedQueue
import java.util.concurrent.Executor
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flow
import kotlinx.serialization.json.Json
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class ForegroundReadsTest {
    @Test
    fun overlappingAndReturningReadersShareResultsUntilAWriteLanguageSwitchOrStop() = runBlocking {
        val reads = ConcurrentLinkedQueue<String>()
        val db = Room.inMemoryDatabaseBuilder(RuntimeEnvironment.getApplication(), StudyDatabase::class.java)
            .setQueryCallback(RoomDatabase.QueryCallback { sql, _ ->
                if (sql.contains("FROM practices", true) || sql.contains("FROM progress", true)) reads.add(sql)
            }, Executor { it.run() }).build()
        val session = Job()
        try {
            val repository = StudyRepository(db)
            val data = repository.screenQueries(CoroutineScope(session + Dispatchers.Default))
            val active = requireNotNull(data.foreground)
            val en = Json.decodeFromString<Practice>(File("../../contracts/practice.json").readText())
            val ja = Json.decodeFromString<Practice>(File("../../contracts/practice-ja.json").readText())
            repository.receive(en)
            repository.receive(ja)
            withTimeout(10_000) {
                active.start("en")
                reads.clear()
                val results = List(4) { async { data.practices("en").first() } }.awaitAll()
                assertTrue(results.all { it.single() == en })
                assertEquals(reads.toString(), 2, reads.size)
                assertTrue(data.progress("en").first().isEmpty())
                reads.clear()
                // The previous collectors have all completed. Wait for each new
                // subscription to actually deliver, even if the UI has a replay.
                assertEquals(en, data.practices("en").first().single())
                assertTrue(data.progress("en").first().isEmpty())
                assertTrue(reads.toString(), reads.isEmpty())

                repository.open(en.id, null)
                assertNotNull(data.progress("en").first { it[en.id]?.firstAt != null }[en.id])
                active.start("ja")
                assertEquals(ja, data.practices("ja").first().single())
                assertTrue(data.progress("ja").first().isEmpty())
                active.start("en")
                assertEquals(en, data.practices("en").first().single())

                active.stop()
                val newLines = en.lines.map { it.copy(chunks = emptyList()) }
                repository.receive(en.copy(id = "later", lines = newLines))
                active.start("en")
                assertEquals(setOf(en.id, "later"), data.practices("en").first().map { it.id }.toSet())

                // Force an invalidation during an unfinished query.
                val started = CompletableDeferred<Unit>()
                val blocking = flow {
                    if (started.complete(Unit)) awaitCancellation()
                    emit(data.practices("en").first { it.size == 3 })
                }
                val pending = async { active.reuse(blocking, "en", "practices").first() }
                started.await()
                repository.receive(en.copy(id = "third", lines = newLines))
                assertEquals(3, pending.await().size)
            }
        } finally {
            session.cancelAndJoin()
            db.close()
        }
    }
}
