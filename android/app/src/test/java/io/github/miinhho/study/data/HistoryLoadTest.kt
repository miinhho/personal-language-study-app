package io.github.miinhho.study.data

import android.app.Application
import androidx.room.Room
import androidx.room.withTransaction
import io.github.miinhho.study.books.BookHistory
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.ReviewScheduler
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.validate
import io.github.miinhho.study.sync.withTestId
import java.io.File
import java.time.LocalDate
import java.time.ZoneOffset
import kotlin.time.TimeSource
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.produceIn
import kotlinx.coroutines.flow.receiveAsFlow
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class HistoryLoadTest {
    private val template = Json.decodeFromString<Practice>(File("../../contracts/practice.json").readText())
    private val firstDay = LocalDate.of(2021, 1, 1)
    private val json = Json { encodeDefaults = true }

    // Simulate a previously synchronized device. Seeding is intentionally outside
    // the timed path; only the new actions below should enter the durable outbox.
    private suspend fun seed(db: StudyDatabase, days: Int): Int = db.withTransaction {
        val dao = db.study()
        var grades = 0
        suspend fun append(event: Event) {
            dao.insert(EventRow(event.id, event.lang, event.kind, event.at, json.encodeToString(event)))
        }
        repeat(days * 2) { index ->
            val day = firstDay.plusDays(index / 2L)
            val at = day.atTime(if (index % 2 == 0) 9 else 18, 0).toInstant(ZoneOffset.UTC).toEpochMilli()
            val id = "train-$index"
            val word = "word-$index"
            val conversation = template.withTestId(id)
            val line = conversation.lines.first()
            val use = line.uses.single().copy(sense = "sense-$index")
            val practice = conversation.copy(
                createdAt = at, lines = listOf(line.copy(uses = listOf(use))) + conversation.lines.drop(1),
            )
            practice.validate()
            dao.insert(PracticeRow(id, "en", at, json.encodeToString(practice)))
            val opening = Progress(id, firstAt = at, lastAt = at)
            val event = Event("open-$id", "en", "open", at, day.toString(), practiceId = id, progress = opening)
            append(event)
            for ((n, offset) in listOf(use.start, use.end, 0, use.start, use.end).withIndex()) {
                append(event.copy(id = "position-$id-$n", at = at + n + 1, kind = "position", progress = opening.copy(offset = offset)))
            }
            dao.save(ProgressRow(opening.copy(offset = use.end)))
            dao.insert(WordRow(word, "en", use.lemma, use.sense, use.meaning, at + 6, day.toString()))
            dao.addSource(SourceRow(word, id, 0, use))
            var memory = Memory(word)
            append(
                Event(
                    "collect-$id", "en", "collect", at + 6, day.toString(),
                    practiceId = id, wordId = word, source = Source(id, 0, use), memory = memory,
                ),
            )
            for ((delay, rating) in listOf(0 to 3, 7 to 2, 30 to 3, 180 to 4)) {
                if (index / 2 + delay >= days) break
                val reviewTime = at + delay * 86_400_000L + 60_000L
                if (memory.due > reviewTime) continue
                memory = ReviewScheduler.grade(memory, rating, reviewTime)
                append(
                    Event(
                        "grade-$id-$delay", "en", "grade", reviewTime, day.plusDays(delay.toLong()).toString(),
                        wordId = word, memory = memory, rating = rating, direction = memory.direction,
                        algorithm = memory.algorithm, parameters = memory.parameters,
                    ),
                )
                grades++
            }
            dao.save(MemoryRow(memory))
        }
        grades
    }

    @Test
    fun resumeLearningAfterAccumulatedHistory() = runBlocking {
        val days = if (System.getenv("STUDY_HISTORY_TEST") == "1") 730 else 8
        val context = RuntimeEnvironment.getApplication()
        val name = "history-load.db"
        suspend fun <T> withStore(block: suspend (StudyDatabase) -> T): T {
            val db = Room.databaseBuilder(context, StudyDatabase::class.java, name).build()
            return try {
                block(db)
            } finally {
                db.close()
            }
        }
        try {
            val grades = withStore { seed(it, days) }
            withStore { db ->
                val repo = StudyRepository(db)
                val start = TimeSource.Monotonic.markNow()
                val data = repo.queries
                val history = data.events("en").produceIn(this)
                try {
                    val practices = data.practices("en").first()
                    val words = data.wordLabels("en").first()
                    val events = withTimeout(60_000L) { history.receive() }
                    val load = start.elapsedNow()
                    assertEquals(2 * days, practices.size)
                    assertEquals(2 * days, words.size)
                    assertEquals(2 * days + grades, events.size)
                    assertTrue(repo.pending().isEmpty())
                    val calendar = BookHistory(words, practices, events)
                    assertEquals(days, calendar.studyDays.size)
                    val first = calendar.records(firstDay.toString())
                    assertEquals(2, first.collected.size)
                    assertEquals(2, first.opened.size)
                    assertEquals(2, first.graded.size)

                    val update = TimeSource.Monotonic.markNow()
                    repo.open("train-0")
                    repo.position("train-0", 0, 0)
                    repo.grade("word-0", 3)
                    val latest = withTimeout(60_000L) {
                        history.receiveAsFlow().first { it.size == events.size + 2 }
                    }
                    assertEquals(0, data.progressForPractice("en", "train-0").first()?.offset)
                    val reviewed = requireNotNull(data.wordById("en", "word-0").first())
                    assertEquals(latest.first { it.kind == "grade" }.at, reviewed.memory?.lastReview)
                    println("HistoryLoad days=$days words=${words.size} grades=$grades load=$load update=${update.elapsedNow()}")
                    events.forEachIndexed { index, event -> assertSame(event, latest[index + 2]) }
                    assertEquals(setOf("open", "position", "grade"), repo.pending().map { it.kind }.toSet())
                } finally {
                    history.cancel()
                }
            }
        } finally {
            context.deleteDatabase(name)
        }
        Unit
    }
}
