package io.github.miinhho.study.data

import android.app.Application
import androidx.room.Room
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.ReviewPhase
import io.github.miinhho.study.model.Source
import java.io.File
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class RestoreTest {
    private val context = RuntimeEnvironment.getApplication()
    private val practice = Json.decodeFromString<Practice>(File("../../contracts/practice.json").readText())
    private val source = Source(practice.id, 0, practice.lines.first().uses.first())
    private fun database() = Room.databaseBuilder(context, StudyDatabase::class.java, "restored.db").build()
    private var db = database()
    private var repo = StudyRepository(db)

    @After fun close() = db.close()

    private fun restart() {
        db.close()
        db = database()
        repo = StudyRepository(db)
    }

    private fun lesson(p: Practice) = """{"practice":${Json.encodeToString(p)}}"""
    private fun event(e: Event) = """{"event":${Json.encodeToString(e)}}"""

    @Test fun restoredMetadataIsRejoinedWithAnOlderCollectionAfterRestart() = runBlocking {
        val enriched = Json.decodeFromString<Practice>(File("../../contracts/practice-study-ja.json").readText())
        val core = enriched.copy(study = null)
        val old = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        try {
            val phone = StudyRepository(old)
            phone.receive(core)
            val id = phone.collect(core.source(0, core.lines.first().uses.single()))
            val collect = phone.pending().single()
            assertTrue(repo.requestRestore())
            repo.applyRestore(requireNotNull(repo.restoreRequest()).id, sequenceOf(lesson(enriched), event(collect)))
            restart()
            val restored = requireNotNull(repo.queries.wordById("ja", id).first())
            assertEquals(collect.source, restored.original?.copy(study = null))
            assertEquals("おくる", restored.original?.study?.reading)
            assertEquals(collect.memory, restored.memory)
            assertTrue(repo.pending().isEmpty())
        } finally {
            old.close()
        }
    }

    @Test fun replayRecoversTheLedgerAndProjectionsWithoutEnqueuingHistory() = runBlocking {
        val old = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        try {
            val phone = StudyRepository(old)
            val other = practice.copy(id = "second", lines = practice.lines.map { it.copy(chunks = emptyList()) })
            phone.receive(practice)
            phone.receive(other)
            phone.open(practice.id)
            phone.bookmark(practice.id)
            phone.log(practice.id, "lookup", 0, source)
            phone.log(practice.id, "play", 0)
            phone.position(practice.id, 0, 3)
            phone.setCompleted(practice.id, true)
            val word = phone.collect(source)
            phone.grade(word, 3)
            phone.collect(source.copy(practiceId = other.id))
            phone.createFolder("en", "지우기")
            phone.deleteFolder(phone.queries.folders("en").first().single().id)
            phone.createFolder("en", "표현", word)
            val folder = phone.queries.folders("en").first().single().id
            phone.toggle(folder, word)
            phone.toggle(folder, word)
            phone.changeGeneration("ja") { copy(daily = 5) }
            phone.changeGeneration("ja") { copy(unreadLimit = 11) }
            val events = phone.pending().sortedBy { it.sequence }
            assertEquals((1L..events.size.toLong()).toList(), events.map { it.sequence })
            val originalStream = requireNotNull(events.map { it.stream }.distinct().single())
            repo.receive(practice)
            assertTrue(repo.requestRestore())
            val request = requireNotNull(repo.restoreRequest())
            restart()
            assertEquals(request, repo.restoreState.first())
            repo.applyRestore(request.id, sequenceOf(lesson(practice), lesson(other)) + events.asSequence().map(::event))
            restart()
            assertEquals("applied", repo.restoreRequest()?.status)
            repo.applyRestore(request.id, sequence { error("already applied") })
            assertTrue(repo.pending().isEmpty())
            assertEquals(phone.queries.practices("en").first().toSet(), repo.queries.practices("en").first().toSet())
            assertEquals(phone.queries.progress("en").first(), repo.queries.progress("en").first())
            assertEquals(phone.queries.words("en").first(), repo.queries.words("en").first())
            assertEquals(ReviewPhase.LEARNING_2, repo.queries.reviewSchedule("en").first().single().phase)
            assertEquals(phone.queries.folders("en").first(), repo.queries.folders("en").first())
            assertEquals(phone.queries.generationSettings().first(), repo.queries.generationSettings().first())
            assertEquals(phone.queries.events("en").first(), repo.queries.events("en").first())
            repo.finishRestore(request.id)
            assertEquals("finished", repo.restoreRequest()?.status)
            assertFalse(repo.requestRestore())
            repo.setCompleted(practice.id, false)
            val first = repo.pending().single()
            assertNotEquals(originalStream, requireNotNull(first.stream))
            assertEquals(1L, first.sequence)
            repo.acknowledge(first.id)
            restart()
            repo.bookmark(practice.id)
            val next = repo.pending().single()
            assertEquals(first.stream, next.stream)
            assertEquals(2L, next.sequence)
        } finally {
            old.close()
        }
    }

    @Test fun missingDependencyOrSequenceGapRollsBackAndRetryCanApplyLegacySnapshots() = runBlocking {
        val open = Json.decodeFromString<Event>(File("../../contracts/event.json").readText())
        val complete = Json.decodeFromString<Event>(File("../../contracts/completion.json").readText())
        assertTrue(repo.requestRestore())
        val request = requireNotNull(repo.restoreRequest())
        for (invalid in listOf(
            complete.copy(id = open.id),
            complete.copy(day = "2026-02-30"),
            complete.copy(stream = request.id, sequence = 2L),
            complete.copy(id = "no-folder", kind = "deleteFolder", folderId = "missing", progress = null, practiceId = null),
        )) {
            val records = sequenceOf(lesson(practice), event(open), event(invalid))
            assertTrue(runCatching { repo.applyRestore(request.id, records) }.exceptionOrNull() is IllegalArgumentException)
            assertEquals(request, repo.restoreRequest())
            assertNull(repo.queries.practice("en", practice.id).first())
            assertTrue(repo.restoreEligible.first())
        }
        repo.applyRestore(request.id, sequenceOf(lesson(practice), event(open), event(complete)))
        assertEquals(complete.progress, repo.queries.progressForPractice("en", practice.id).first())
        assertTrue(repo.pending().isEmpty())
    }

    @Test fun aNewInstallationStartsAtOneAndCannotBeInterleavedWithOlderWrites() = runBlocking {
        val open = Json.decodeFromString<Event>(File("../../contracts/event.json").readText())
        val complete = Json.decodeFromString<Event>(File("../../contracts/completion.json").readText())
        assertTrue(repo.requestRestore())
        val id = requireNotNull(repo.restoreRequest()).id
        val first = open.copy(stream = "a".repeat(32), sequence = 1L)
        val next = complete.copy(stream = "b".repeat(32), sequence = 1L)
        val delayed = first.copy(id = "delayed", sequence = 2L)
        val invalid = sequenceOf(lesson(practice), event(first), event(next), event(delayed))
        assertTrue(runCatching { repo.applyRestore(id, invalid) }.exceptionOrNull() is IllegalArgumentException)
        assertTrue(repo.restoreEligible.first())
        repo.applyRestore(id, sequenceOf(lesson(practice), event(first), event(delayed), event(next)))
        assertEquals(complete.progress, repo.queries.progressForPractice("en", practice.id).first())
    }

    @Test fun invalidStepRollsBackAndLegacyFailureRestoresWithoutRerunningTheScheduler() = runBlocking {
        val ja = Json.decodeFromString<Practice>(File("../../contracts/practice-ja.json").readText())
        val collect = Json.decodeFromString<Event>(File("../../contracts/collect-ja.json").readText())
        val grade = Json.decodeFromString<Event>(File("../../contracts/grade-ja.json").readText())
        val memory = requireNotNull(grade.memory)
        assertTrue(repo.requestRestore())
        val id = requireNotNull(repo.restoreRequest()).id
        fun records(phase: ReviewPhase?) =
            sequenceOf(lesson(ja), event(collect), event(grade.copy(memory = memory.copy(phase = phase))))
        val error = runCatching { repo.applyRestore(id, records(ReviewPhase.REVIEW)) }.exceptionOrNull()
        assertTrue(error is IllegalArgumentException)
        assertTrue(repo.queries.words("ja").first().isEmpty())
        repo.applyRestore(id, records(null))
        restart()
        val restored = repo.queries.reviewSchedule("ja").first().single()
        assertEquals(ReviewPhase.RELEARNING, restored.phase)
        assertEquals(memory.copy(phase = null), db.study().memory(restored.id))
        assertEquals(memory.due, restored.reviewAt)
        assertTrue(repo.pending().isEmpty())
    }

    @Test fun conflictingWordIdsCannotSilentlyReplaceAnotherInstallationsReviewState() = runBlocking {
        val ja = Json.decodeFromString<Practice>(File("../../contracts/practice-ja.json").readText())
        val collect = Json.decodeFromString<Event>(File("../../contracts/collect-ja.json").readText())
        val other = collect.copy(id = "other", wordId = "another", memory = requireNotNull(collect.memory).copy(wordId = "another"))
        repo.receive(ja)
        assertTrue(repo.requestRestore())
        val id = requireNotNull(repo.restoreRequest()).id
        val conflict = sequenceOf(lesson(ja), event(collect), event(other))
        assertTrue(runCatching { repo.applyRestore(id, conflict) }.exceptionOrNull() is IllegalArgumentException)
        assertTrue(repo.queries.words("ja").first().isEmpty())
        assertEquals(ja, repo.queries.practice("ja", ja.id).first())
        repo.applyRestore(id, sequenceOf(lesson(ja), event(collect)))
        assertEquals(collect.wordId, repo.queries.words("ja").first().single().id)
    }

    @Test fun offlineCancellationAndNewLocalActivityMakeLateResponsesHarmless() = runBlocking {
        assertTrue(repo.requestRestore())
        val first = requireNotNull(repo.restoreRequest())
        repo.cancelRestore()
        restart()
        assertEquals("cancelled", repo.restoreRequest()?.status)
        repo.finishRestore(first.id)
        assertTrue(repo.requestRestore())
        val second = requireNotNull(repo.restoreRequest())
        repo.finishRestore(first.id)
        assertEquals(second, repo.restoreRequest())
        repo.receive(practice)
        repo.open(practice.id)
        assertEquals("cancelled", repo.restoreRequest()?.status)
        repo.applyRestore(second.id, sequence { error("must not consume") })
        repo.finishRestore(second.id)
        assertNull(repo.restoreRequest())
        assertFalse(repo.requestRestore())
        assertEquals("open", repo.pending().single().kind)
    }

    @Test fun emptyResultIsRetryableUntilStudyBeginsAndDoesNotBecomeARecoveredHistory() = runBlocking {
        assertTrue(repo.requestRestore())
        val first = requireNotNull(repo.restoreRequest()).id
        repo.applyRestore(first, emptySequence())
        assertEquals("appliedEmpty", repo.restoreRequest()?.status)
        assertFalse(repo.requestRestore())
        repo.finishRestore(first)
        assertEquals("empty", repo.restoreRequest()?.status)
        assertTrue(repo.requestRestore())
        val second = requireNotNull(repo.restoreRequest()).id
        repo.applyRestore(second, sequenceOf(lesson(practice)))
        repo.open(practice.id)
        restart()
        assertEquals("appliedEmpty", repo.restoreRequest()?.status)
        repo.finishRestore(second)
        assertEquals("empty", repo.restoreRequest()?.status)
        assertFalse(repo.restoreEligible.first())
        assertFalse(repo.requestRestore())
        assertEquals("open", repo.pending().single().kind)
    }
}
