package io.github.miinhho.study.data

import android.app.Application
import androidx.room.testing.MigrationTestHelper
import androidx.test.platform.app.InstrumentationRegistry
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.ReviewPhase
import io.github.miinhho.study.practice.PracticeHistory
import java.io.File
import java.time.Instant
import java.time.ZoneOffset
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class CompletionMigrationTest {
    @get:Rule
    val migration = MigrationTestHelper(InstrumentationRegistry.getInstrumentation(), StudyDatabase::class.java)

    @Test
    fun upgradingV6PreservesWordOriginFolderAndSchedule() = runBlocking {
        val context = RuntimeEnvironment.getApplication()
        val payload = File("../../contracts/practice-ja.json").readText()
        val practice = Json.decodeFromString<Practice>(payload)
        val event = Json.decodeFromString<Event>(File("../../contracts/collect-ja.json").readText())
        val memory = requireNotNull(Json.decodeFromString<Event>(File("../../contracts/grade-ja.json").readText()).memory)
        val source = requireNotNull(event.source)
        migration.createDatabase(context.getDatabasePath("study.db").absolutePath, 6).use { old ->
            old.execSQL(
                "INSERT INTO practices VALUES (?, ?, ?, ?)",
                arrayOf<Any>(practice.id, practice.lang, practice.createdAt, payload),
            )
            old.execSQL("INSERT INTO progress (practiceId, firstAt, lastAt, line, offset) VALUES ('ja-train', 1, 2, 1, 3)")
            old.execSQL(
                "INSERT INTO words VALUES (?, 'ja', '急ぐ', 'ja:hurry', '서두르다', ?, ?)",
                arrayOf<Any>(memory.wordId, event.at, event.day),
            )
            old.execSQL("INSERT INTO sources VALUES ('hurry', 'ja-train', 1, 0, 3, '急いで', '急ぐ', 'ja:hurry', '서두르다')")
            old.execSQL("INSERT INTO folders VALUES ('commute', 'ja', '출근')")
            old.execSQL("INSERT INTO memberships VALUES ('commute', 'hurry')")
            old.execSQL(
                "INSERT INTO memories VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
                arrayOf<Any?>(memory.wordId, memory.direction, memory.stability, memory.difficulty, memory.lastReview,
                    memory.due, memory.rating, memory.algorithm, memory.parameters, memory.phase?.name),
            )
        }
        val upgraded = DatabaseModule.database(context)
        try {
            val repo = StudyRepository(upgraded)
            val queries = repo.queries
            val before = queries.words("ja").first().single()
            assertEquals(event.at, before.collectedAt)
            assertEquals(event.day, before.day)
            assertEquals(listOf(source), before.sources)
            assertEquals(memory, before.memory)
            assertEquals(setOf(before.id), queries.folders("ja").first().single().wordIds)
            assertEquals(3, queries.progressForPractice("ja", practice.id).first()?.offset)
            assertTrue(queries.kanji().first().isEmpty())
            repo.collectKanji(source, "急", "급할 급")
            assertEquals(before, queries.words("ja").first().single())
            assertEquals(memory.due, queries.reviewSchedule("ja", "commute").first().single().reviewAt)
        } finally {
            upgraded.close()
        }
    }

    @Test
    fun upgradingV5PreservesThePendingStreamAndFinishedLinesBeforeCutover() = runBlocking {
        val context = RuntimeEnvironment.getApplication()
        val payload = File("../../contracts/practice.json").readText()
        val practice = Json.decodeFromString<Practice>(payload)
        val stream = "a".repeat(32)
        val sent = Json.decodeFromString<Event>(File("../../contracts/event.json").readText())
            .copy(stream = stream, sequence = 1)
        val waiting = sent.copy(id = "later", kind = "position", sequence = 2)
        migration.createDatabase(context.getDatabasePath("study.db").absolutePath, 5).use { old ->
            old.execSQL(
                "INSERT INTO practices (id, lang, createdAt, payload) VALUES (?, ?, ?, ?)",
                arrayOf<Any>(practice.id, practice.lang, practice.createdAt, payload),
            )
            old.execSQL(
                """INSERT INTO progress (practiceId, firstAt, lastAt, line, offset, finishedLines)
                   VALUES (?, ?, ?, 1, 2, '[0]')""",
                arrayOf<Any>(practice.id, sent.at, sent.at),
            )
            for (event in listOf(sent, waiting)) {
                old.execSQL(
                    "INSERT INTO events (id, lang, kind, at, payload) VALUES (?, ?, ?, ?, ?)",
                    arrayOf<Any>(event.id, event.lang, event.kind, event.at, Json.encodeToString(event)),
                )
                old.execSQL("INSERT INTO outbox (id, published) VALUES (?, ?)", arrayOf<Any>(event.id, if (event == sent) 1 else 0))
            }
            old.execSQL("INSERT INTO event_cursor (stream, sequence, singleton) VALUES (?, 2, 1)", arrayOf<Any>(stream))
        }
        val upgraded = DatabaseModule.database(context)
        try {
            val repository = StudyRepository(upgraded)
            val progress = requireNotNull(repository.queries.progressForPractice(practice.lang, practice.id).first())
            assertEquals(setOf(0), progress.finishedLines)
            assertEquals(1 to 2, progress.line to progress.offset)
            assertEquals(listOf(waiting), repository.pending(onlyNew = true))
            assertEquals(setOf(waiting, sent), repository.pending().toSet())
            repository.acknowledge(waiting.id)
            assertFalse(repository.batches.activate())
            assertTrue(repository.batches.frozen())
            repository.bookmark(practice.id)
            assertEquals(listOf(sent), repository.pending())
            assertFalse(repository.batches.active())
            repository.acknowledge(sent.id)
            assertTrue(repository.batches.active())
            assertTrue(repository.pending().isEmpty())
            repository.batches.seal()
            val first = Json.decodeFromString<BatchPayload>(requireNotNull(repository.batches.get(1)).payload)
            assertTrue(first.stream != stream)
            assertEquals(1L, first.records.single().sequence)
            assertEquals(3L, upgraded.study().lastCursor()?.sequence)
        } finally {
            upgraded.close()
        }
    }

    @Test
    fun upgradingV3KeepsDueDatesAndResumesFailedCardsInRelearning() = runBlocking {
        val context = RuntimeEnvironment.getApplication()
        val payload = File("../../contracts/grade-ja.json").readText()
        val grade = Json.decodeFromString<Event>(payload)
        val memory = requireNotNull(grade.memory).copy(phase = null)
        val pending = grade.copy(memory = memory)
        migration.createDatabase(context.getDatabasePath("study.db").absolutePath, 3).use { old ->
            old.execSQL(
                "INSERT INTO words (id, lang, lemma, sense, meaning, collectedAt, day) VALUES (?, 'ja', '急ぐ', 'ja:hurry', '서두르다', ?, ?)",
                arrayOf<Any>(memory.wordId, grade.at - 1000, grade.day),
            )
            old.execSQL(
                """INSERT INTO memories (wordId, direction, stability, difficulty, lastReview, due, rating, algorithm, parameters)
                   VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)""",
                arrayOf<Any>(memory.wordId, memory.direction, memory.stability, memory.difficulty, grade.at,
                    memory.due, memory.rating, memory.algorithm, memory.parameters),
            )
            old.execSQL(
                "INSERT INTO events (id, lang, kind, at, payload) VALUES (?, ?, ?, ?, ?)",
                arrayOf<Any>(grade.id, grade.lang, grade.kind, grade.at, Json.encodeToString(pending)),
            )
            old.execSQL("INSERT INTO outbox (id, published) VALUES (?, 0)", arrayOf<Any>(grade.id))
        }
        val upgraded = DatabaseModule.database(context)
        try {
            val repository = StudyRepository(upgraded)
            assertEquals(listOf(pending), repository.pending())
            assertEquals(memory, upgraded.study().memory(memory.wordId))
            val summary = repository.queries.reviewSchedule("ja").first().single()
            assertEquals(ReviewPhase.RELEARNING, summary.phase)
            assertEquals(memory.due, summary.reviewAt)
        } finally {
            upgraded.close()
        }
    }

    @Test
    fun existingReadPracticeStaysUnfinishedAndPendingOpenSurvivesUpgrade() = runBlocking {
        val payload = File("../../contracts/practice.json").readText()
        val practice = Json.decodeFromString<Practice>(payload)
        val opening = File("../../contracts/event.json").readText()
        val opened = Json.decodeFromString<Event>(opening)
        val expected = Json.decodeFromString<Event>(File("../../contracts/completion.json").readText())
        migration.createDatabase(RuntimeEnvironment.getApplication().getDatabasePath("study.db").absolutePath, 1).use { old ->
            old.execSQL(
                "INSERT INTO practices (id, lang, createdAt, payload) VALUES (?, ?, ?, ?)",
                arrayOf<Any>(practice.id, practice.lang, practice.createdAt, payload),
            )
            old.execSQL(
                "INSERT INTO progress (practiceId, firstAt, lastAt, line, offset) VALUES (?, ?, ?, 0, 0)",
                arrayOf<Any>(practice.id, opened.at, opened.at),
            )
            old.execSQL(
                "INSERT INTO events (id, lang, kind, at, payload) VALUES (?, ?, ?, ?, ?)",
                arrayOf<Any>(opened.id, opened.lang, opened.kind, opened.at, opening),
            )
            old.execSQL("INSERT INTO outbox (id, published) VALUES (?, 0)", arrayOf<Any>(opened.id))
        }

        val context = RuntimeEnvironment.getApplication()
        val upgraded = DatabaseModule.database(context)
        try {
            val repository = StudyRepository(upgraded)
            assertEquals(practice, repository.queries.practice(practice.lang, practice.id).first())
            assertEquals(opened.progress, repository.queries.progressForPractice(practice.lang, practice.id).first())
            assertEquals(listOf(opened), repository.pending())
            repository.setCompleted(practice.id, true)
        } finally {
            upgraded.close()
        }
        val restarted = DatabaseModule.database(context)
        try {
            val repository = StudyRepository(restarted)
            val sent = repository.pending().single { it.kind == "completion" }
            assertTrue(requireNotNull(sent.stream).matches(Regex("[a-f0-9]{32}")))
            assertEquals(
                expected.copy(
                    id = sent.id, at = sent.at, day = sent.day,
                    stream = sent.stream, sequence = 1L,
                    progress = requireNotNull(expected.progress).copy(completedAt = sent.at),
                ),
                sent,
            )
            val progress = requireNotNull(repository.queries.progressForPractice(practice.lang, practice.id).first())
            assertEquals(sent.progress, progress)
            val history = repository.queries.events(practice.lang).first()
            val otherZone = listOf(ZoneOffset.MIN, ZoneOffset.MAX).first {
                Instant.ofEpochMilli(sent.at).atZone(it).toLocalDate().toString() != sent.day
            }
            assertEquals(sent.day, PracticeHistory(mapOf(practice.id to progress), history, otherZone).lastDay(practice))
        } finally {
            restarted.close()
        }
    }

    @Test
    fun upgradingV2KeepsCompletedProgressAndRejectsAReplacement() = runBlocking {
        val context = RuntimeEnvironment.getApplication()
        val payload = File("../../contracts/practice.json").readText()
        val practice = Json.decodeFromString<Practice>(payload)
        val progress = requireNotNull(Json.decodeFromString<Event>(File("../../contracts/completion.json").readText()).progress)
        migration.createDatabase(context.getDatabasePath("study.db").absolutePath, 2).use { old ->
            old.execSQL(
                "INSERT INTO practices (id, lang, createdAt, payload) VALUES (?, ?, ?, ?)",
                arrayOf<Any>(practice.id, practice.lang, practice.createdAt, payload),
            )
            old.execSQL(
                "INSERT INTO progress (practiceId, firstAt, lastAt, line, offset, completedAt) VALUES (?, ?, ?, 0, 0, ?)",
                arrayOf<Any?>(practice.id, progress.firstAt, progress.lastAt, progress.completedAt),
            )
        }
        val upgraded = DatabaseModule.database(context)
        try {
            val repository = StudyRepository(upgraded)
            assertFalse(repository.requestRestore())
            assertEquals(progress, repository.queries.progressForPractice(practice.lang, practice.id).first())
            repository.setCompleted(practice.id, false)
            assertEquals(1L, repository.pending().single().sequence)
        } finally {
            upgraded.close()
        }
    }
}
