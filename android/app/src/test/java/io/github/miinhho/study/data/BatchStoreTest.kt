package io.github.miinhho.study.data

import android.app.Application
import androidx.room.Room
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import java.io.File
import java.security.MessageDigest
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class BatchStoreTest {
    private val context = RuntimeEnvironment.getApplication()
    private val practice = Json.decodeFromString<Practice>(File("../../contracts/practice.json").readText())
    private val source = Source(practice.id, 0, practice.lines.first().uses.first())
    private fun database() = Room.databaseBuilder(context, StudyDatabase::class.java, "batches.db").build()
    private var db = database()
    private var repo = StudyRepository(db)
    private val store get() = repo.batches

    @After fun close() = db.close()

    private fun restart() {
        db.close()
        db = database()
        repo = StudyRepository(db)
    }

    private suspend fun payload(number: Long) =
        Json.decodeFromString<BatchPayload>(requireNotNull(store.get(number)).payload)

    private fun baselineDigest(ids: List<String>): String {
        val bytes = ids.sorted().joinToString("") { "$it\n" }.toByteArray(Charsets.US_ASCII)
        return MessageDigest.getInstance("SHA-256").digest(bytes).toHexString()
    }

    @Test fun offlineTextbookLookupAndIndependentKanjiSurviveBatchRestore() = runBlocking {
        val fixture = Json.decodeFromString<Event>(File("../../contracts/collect-kanji.json").readText())
        val example = requireNotNull(fixture.source)
        val kanji = requireNotNull(fixture.kanji)
        repo.log(example.practiceId, "lookup", example.line, example)
        assertTrue(repo.pending().isEmpty())
        assertTrue(store.activate())
        assertEquals(baselineDigest(emptyList()), store.baseline().second)
        val character = repo.collectKanji(example, kanji.glyph, kanji.meaning)
        val word = repo.collect(example)
        assertTrue(character != word)
        assertEquals(character, repo.collectKanji(example, kanji.glyph, kanji.meaning))
        assertTrue(runCatching { repo.collectKanji(example, "本", "근본 본") }.isFailure)
        assertTrue(runCatching { repo.createFolder("ja", "연습", character) }.isFailure)
        assertEquals(StudyRepository.GradeResult.SAVED, repo.grade(character, 3))
        store.seal()
        restart()
        val batch = payload(1)
        assertTrue(batch.activityMax.isEmpty())
        assertEquals(listOf("collect", "collect", "grade"), batch.records.map { it.kind })
        assertEquals(kanji, batch.records.first().kanji)
        assertEquals(3, repo.queries.encounters().first().size)
        val restored = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        try {
            val device = StudyRepository(restored)
            assertTrue(device.requestRestore())
            device.applyRestore(requireNotNull(device.restoreRequest()).id, batch.records.asSequence().map {
                """{"event":${Json.encodeToString(it)}}"""
            })
            val queries = device.queries
            assertTrue(queries.practices("ja").first().isEmpty())
            assertTrue(queries.unreadCounts().first().isEmpty())
            assertEquals(example.practiceId, queries.sourcePractices("ja").first().single().id)
            assertEquals(repo.queries.words("ja").first(), queries.words("ja").first())
            assertEquals(repo.queries.kanji().first(), queries.kanji().first())
            val linked = requireNotNull(queries.kanji().first().single().original)
            assertEquals(example, linked.copy(study = null))
            assertEquals(listOf("学", "生"), linked.study?.glyphs)
            assertEquals(example, batch.records.first().source)
            assertEquals(character, queries.kanjiSchedule().first().single().id)
            assertEquals(word, queries.reviewSchedule("ja").first().single().id)
            assertNull(queries.words("ja").first().single().memory?.lastReview)
            assertEquals(word, queries.searchEntries("ja").first().single().label.id)
        } finally {
            restored.close()
        }
    }

    @Test fun aReadingOnlyCharacterKeepsItsAbsentMeaningAcrossBatchRestore() = runBlocking {
        val practice = Json.decodeFromString<Practice>(File("../../contracts/practice-study-ja.json").readText())
        repo.receive(practice)
        val source = practice.source(0, practice.lines.first().uses.single())
        val id = repo.collectKanji(source, "送", "")
        assertTrue(store.activate())
        store.seal()
        val record = payload(1).records.single()
        assertEquals("", record.kanji?.meaning)
        assertEquals(source.identity, record.source)
        val restored = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        try {
            val device = StudyRepository(restored)
            assertTrue(device.requestRestore())
            device.applyRestore(requireNotNull(device.restoreRequest()).id, sequenceOf(
                """{"practice":${Json.encodeToString(practice)}}""",
                """{"event":${Json.encodeToString(record)}}""",
            ))
            val card = device.queries.kanji().first().single()
            assertEquals(id, card.id)
            assertEquals("", card.meaning)
            assertEquals(source, card.original)
        } finally {
            restored.close()
        }
    }

    @Test fun recoveryBaselineFreezesAtCutoverBeforeLocalOnlyActivity() = runBlocking {
        repo.receive(practice)
        repo.open(practice.id)
        repo.log(practice.id, "lookup", 0, source)
        val original = repo.pending()
        for (event in original) repo.acknowledge(event.id)
        assertTrue(store.activate())
        val initial = store.baseline()
        assertEquals(baselineDigest(original.map { it.id }), initial.second)
        assertEquals(0L, store.latest())
        repo.log(practice.id, "play", 0)
        repo.log(practice.id, "lookup", 0, source)
        store.seal()
        restart()
        assertEquals(initial, store.baseline())
        assertEquals(initial.first, payload(1).stream)
    }

    @Test fun earlierReceiptCannotSwallowNewEditsOrLoseRecoveryBytes() = runBlocking {
        repo.receive(practice)
        assertTrue(store.activate())
        repo.open(practice.id)
        repeat(100) { repo.log(practice.id, "play", 0) }
        repo.position(practice.id, 1, 2)
        repo.log(practice.id, "lookup", 0, source)
        restart()
        assertTrue(store.dirty())
        store.seal()
        val batch = requireNotNull(store.nextUnsent())
        assertEquals(1L, store.latest())
        val original = payload(1)
        assertEquals(listOf("open", "position"), original.records.map { it.kind })
        assertEquals(2, original.records.last().progress?.offset)
        assertTrue(original.activityMax.getValue(practice.id) >= original.records.first().at)
        store.published(1, 1000)
        assertNull(store.nextUnsent(retryBefore = 999))
        assertEquals(batch, store.nextUnsent(retryBefore = 1000))
        assertTrue(store.awaiting())
        assertFalse(store.dirty())
        repo.position(practice.id, 0, 3)
        assertFalse(store.confirm(1, "0".repeat(64)))
        assertNull(store.nextCleanup())
        assertTrue(store.confirm(1, batch.digest))
        restart()
        assertEquals(batch, store.nextCleanup())
        store.cleaned(1)
        assertNull(store.nextCleanup())
        assertTrue(store.outstanding())
        store.seal()
        val update = payload(2).records.single()
        assertEquals(3L, update.sequence)
        assertEquals(3, update.progress?.offset)
        assertEquals(original.stream, update.stream)
        assertEquals(batch, store.get(1))
        assertEquals(104L, db.study().lastCursor()?.sequence)
    }

    @Test fun activityOnlyBatchAndLostReceiptsPreserveRestoreHistoryAndSchedules() = runBlocking {
        repo.receive(practice)
        assertTrue(store.activate())
        repo.open(practice.id)
        repo.bookmark(practice.id)
        repo.setCompleted(practice.id, true)
        assertTrue(store.urgent())
        store.seal()
        repo.log(practice.id, "lookup", 0, source)
        store.seal()
        assertTrue(payload(2).records.isEmpty())
        assertEquals(setOf(practice.id), payload(2).activityMax.keys)
        val word = repo.collect(source)
        repo.grade(word, 3)
        repo.createFolder("en", "대화", word)
        repo.setCompleted(practice.id, false)
        repo.changeGeneration("ja") { copy(daily = 4) }
        store.seal()
        val events = (1L..3L).flatMap { number ->
            val batch = requireNotNull(store.get(number))
            assertTrue(store.confirm(number, batch.digest))
            assertTrue(store.confirm(number, batch.digest))
            store.cleaned(number)
            payload(number).records
        }
        assertFalse(store.outstanding())
        assertEquals((1L..events.size.toLong()).toList(), events.map { it.sequence })

        val restored = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        try {
            val device = StudyRepository(restored)
            assertTrue(device.batches.activate())
            val newStream = device.batches.baseline().first
            assertEquals(baselineDigest(emptyList()), device.batches.baseline().second)
            assertTrue(device.requestRestore())
            val snapshot = sequenceOf("""{"practice":${Json.encodeToString(practice)}}""") +
                events.asSequence().map { """{"event":${Json.encodeToString(it)}}""" }
            device.applyRestore(requireNotNull(device.restoreRequest()).id, snapshot)
            assertEquals(newStream to baselineDigest(events.map { it.id }), device.batches.baseline())
            assertFalse(device.batches.outstanding())
            assertEquals(repo.queries.progress("en").first(), device.queries.progress("en").first())
            assertEquals(repo.queries.words("en").first(), device.queries.words("en").first())
            assertEquals(repo.queries.folders("en").first(), device.queries.folders("en").first())
            assertEquals(repo.queries.generationSettings().first(), device.queries.generationSettings().first())
            assertEquals(repo.queries.events("en").first().map { it.id }, device.queries.events("en").first().map { it.id })
        } finally {
            restored.close()
        }
    }
}
