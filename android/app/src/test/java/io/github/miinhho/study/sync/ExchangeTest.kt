package io.github.miinhho.study.sync

import android.app.Application
import androidx.room.Room
import io.github.miinhho.study.Diagnostics
import io.github.miinhho.study.arrange.sentenceDeck
import io.github.miinhho.study.expression.CollectionAction
import io.github.miinhho.study.expression.ExpressionSelection
import io.github.miinhho.study.expression.rangeSource
import io.github.miinhho.study.data.EventRow
import io.github.miinhho.study.data.OutboxRow
import io.github.miinhho.study.data.PracticeRow
import io.github.miinhho.study.data.StudyDatabase
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Ruby
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.rubyFor
import io.github.miinhho.study.model.validate
import java.io.File
import java.io.IOException
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class ExchangeTest {
    private val db = Room.inMemoryDatabaseBuilder(RuntimeEnvironment.getApplication(), StudyDatabase::class.java)
        .allowMainThreadQueries()
        .build()
    private val local = StudyRepository(db)
    private val sample = Envelope("en-train", 1, File("../../contracts/practice.json").readText(), false)

    @After fun close() = db.close()

    @Test fun backfillUpdatesExistingSourcesWithoutRewritingHistoryOrResettingReview() = runBlocking {
        val payload = File("../../contracts/practice-study-ja.json").readText()
        val practice = decodePractice(payload)
        val core = practice.copy(study = null)
        local.receive(core)
        val original = core.source(0, core.lines.first().uses.single())
        val id = local.collect(original)
        val sent = local.pending().single()
        local.acknowledge(sent.id)
        local.grade(id, 3)
        val manual = requireNotNull(core.rangeSource(0, 4, 6))
        val manualId = local.collect(manual)
        val pending = local.pending()
        val memory = requireNotNull(local.queries.wordById("ja", id).first()?.memory)
        assertTrue(local.queries.sentenceDeck("ja").first().isEmpty())
        val relay = FakeRelay(listOf(Envelope(core.id, 2, payload, false)))
        assertTrue(exchange(local, relay))
        assertEquals(setOf(core.id), relay.acks)
        assertEquals(pending, local.pending())
        assertEquals(pending.map { it.id }.toSet(), relay.events.keys)
        assertTrue(relay.events.values.none { "\"study\"" in requireNotNull(it.payload) })
        local.receive(practice)
        local.receive(core)
        assertEquals(practice, local.queries.practices("ja").first().single())

        val queries = StudyRepository(db).queries
        val word = requireNotNull(queries.wordById("ja", id).first())
        assertEquals(memory, word.memory)
        val action = ExpressionSelection(original).targets { queries.word("ja", it) }.first()
        assertEquals(CollectionAction.Open, action.action)
        val study = requireNotNull(word.original?.study)
        assertEquals("おくる", study.lemmaReading)
        assertEquals(study, queries.wordLabels("ja").first().single { it.id == id }.study)
        assertEquals(study, queries.searchEntries("ja").first().single { it.label.id == id }.examples.single().study)
        assertEquals(study, queries.encounters().first().single { it.id == sent.id }.source?.study)
        val selection = requireNotNull(queries.wordById("ja", manualId).first()?.original)
        assertEquals(manual.usage, selection.usage)
        assertEquals(listOf("日"), selection.study?.glyphs)
        assertEquals("", selection.study?.reading)
        val deck = queries.sentenceDeck("ja").first()
        assertEquals(setOf(id), deck.keys)
        assertEquals(listOf("今日も", "送るね。"), deck.getValue(id).pieces)
        assertEquals(practice, queries.practice("ja", practice.id).first())
    }

    @Test fun mismatchedStudyIsRejectedBeforeAcknowledgement() = runBlocking {
        val practice = decodePractice(File("../../contracts/practice-study-ja.json").readText())
        val study = requireNotNull(practice.study)
        val first = study.lines.first()
        val item = first.uses.single()
        for (invalid in listOf(
            first.copy(uses = listOf(item.copy(sense = "wrong"))),
            first.copy(uses = listOf(item.copy(baseMeaning = ""))),
            first.copy(glyphs = first.glyphs.map { it.copy(start = 1) }),
            first.copy(chunks = emptyList()),
        )) {
            val changed = practice.copy(study = study.copy(lines = listOf(invalid) + study.lines.drop(1)))
            val relay = FakeRelay(listOf(Envelope(practice.id, 2, Json.encodeToString(changed), false)))
            assertFalse(exchange(local, relay))
            assertTrue(relay.acks.isEmpty())
        }
        assertTrue(local.queries.practices("ja").first().isEmpty())
    }

    @Test fun alignedAndLegacyJapaneseReplayFromRoomAndCollectionsStayV1() = runBlocking {
        val old = File("../../contracts/practice-ja.json").readText()
        val legacy = Json.decodeFromString<Practice>(old)
        db.study().insert(PracticeRow(legacy.id, legacy.lang, legacy.createdAt, old))
        val payload = File("../../contracts/practice-ja-v2.json").readText()
        val practice = Json.decodeFromString<Practice>(payload)
        val messages = listOf(Envelope(legacy.id, 1, old, false), Envelope(practice.id, 2, payload, false))
        val relay = FakeRelay(messages)
        assertTrue(exchange(local, relay))
        assertEquals(setOf(legacy.id, practice.id), relay.acks)
        val stored = local.queries.practices("ja").first().associateBy { it.id }
        assertEquals(legacy, stored[legacy.id])
        assertEquals(practice, stored[practice.id])
        val line = stored.getValue(practice.id).lines.first()
        assertEquals(listOf(Ruby(3, 4, "いま"), Ruby(4, 5, "おく")), line.ruby.orEmpty())
        assertEquals(emptyList<Ruby>(), stored.getValue(practice.id).lines.last().ruby)
        assertEquals(listOf(Ruby(0, 1, "いま"), Ruby(1, 2, "おく")), line.rubyFor(line.chunks.single()))

        val wordId = local.collect(Source(practice.id, 0, line.uses.single()))
        val replay = FakeRelay(messages)
        assertTrue(exchange(local, replay))
        assertEquals(relay.acks, replay.acks)
        val source = requireNotNull(local.queries.wordById("ja", wordId).first()?.original)
        val original = requireNotNull(local.queries.practice("ja", source.practiceId).first())
        assertEquals(listOf(Ruby(0, 1, "おく")), original.lines[source.line].rubyFor(source.usage))
        val event = replay.events.values.single()
        assertEquals(1L, event.version)
        assertEquals(source, Json.decodeFromString<Event>(requireNotNull(event.payload)).source)
    }

    @Test fun invalidAlignmentAndEnvelopeVersionsAreNotStoredOrAcknowledged() = runBlocking {
        val aligned = Json.decodeFromString<Practice>(File("../../contracts/practice-ja-v2.json").readText())
        val first = aligned.lines.first()
        val last = aligned.lines.last()
        val spans = requireNotNull(first.ruby)
        fun message(id: String, practice: Practice, version: Long = 2L) =
            Envelope(id, version, Json.encodeToString(practice.withTestId(id)), false)
        val legacy = Json.decodeFromString<Practice>(File("../../contracts/practice-ja.json").readText())
        val explicitNull = Json.encodeToString(legacy).replaceFirst("\"mine\":", "\"ruby\":null,\"mine\":")
        val relay = FakeRelay(listOf(
            message("old-version", aligned, 1),
            message("unknown-version", aligned, 3),
            message("missing", legacy),
            Envelope(legacy.id, 1, explicitNull, false),
            message("english", aligned.copy(lang = "en")),
            message("missing-empty-list", aligned.copy(lines = listOf(first, last.copy(ruby = null)))),
            message("overlap", aligned.copy(lines = listOf(first.copy(ruby = spans + spans.last()), last))),
            message("reading", aligned.copy(lines = listOf(first.copy(reading = first.reading.dropLast(1)), last))),
            sample,
        ))
        assertFalse(exchange(local, relay))
        assertEquals(setOf(sample.id), relay.acks)
        assertTrue(local.queries.practices("ja").first().isEmpty())
        assertEquals(listOf(sample.id), local.queries.practices("en").first().map { it.id })
    }

    @Test fun changingFixtureIdRekeysEveryChunk() {
        val original = Json.decodeFromString<Practice>(requireNotNull(sample.payload))
        val changed = original.withTestId("fresh")
        changed.validate()
        val chunks = changed.lines.flatMap { it.chunks }
        assertTrue(chunks.isNotEmpty())
        assertTrue(chunks.all { it.sense.startsWith("chunk:fresh:") })
        original.validate()
    }

    @Test fun nonKoreanChunkIsNotStoredOrAcknowledged() = runBlocking {
        val practice = Json.decodeFromString<Practice>(requireNotNull(sample.payload)).withTestId("bad-chunk")
        val lines = practice.lines.map { line ->
            line.copy(chunks = line.chunks.map { it.copy(meaning = "translation") })
        }
        val message = sample.copy(id = practice.id, payload = Json.encodeToString(practice.copy(lines = lines)))
        val relay = FakeRelay(listOf(message, sample))
        assertFalse(exchange(local, relay))
        assertEquals(setOf(sample.id), relay.acks)
        assertEquals(listOf(sample.id), local.queries.practices("en").first().map { it.id })
    }

    @Test fun duplicateNamesAndQuotedScalarsAreRejectedBeforeStorage() = runBlocking {
        fun invalid(id: String, key: String, replacement: String): Envelope {
            val payload = requireNotNull(sample.payload).replace(sample.id, id)
            require(key in payload)
            return sample.copy(id = id, payload = payload.replace(key, replacement))
        }
        val relay = FakeRelay(listOf(
            invalid("bad-title", "\"title\":", "\"title\":\"other\",\"title\":"),
            invalid("bad-start", "\"start\":", "\"st\\u0061rt\":0,\"start\":"),
            invalid("quoted-speaker", "false", "\"false\""),
            invalid("nonstandard-speaker", "false", "FALSE"),
            invalid("quoted-time", "1780000000000", "\"1780000000000\""),
            invalid("quoted-start", "\"start\": 10", "\"start\": \"10\""),
            invalid("quoted-end", "\"end\": 17", "\"end\": \"17\""),
            invalid("reserved-sense", "en:arrive", "manual:other:0:10:17"),
            sample.copy(id = "bad-json", payload = "{\"lines\":["),
            sample,
        ))
        assertFalse(exchange(local, relay))
        assertEquals(setOf(sample.id), relay.acks)
        assertEquals(listOf(sample.id), local.queries.practices("en").first().map { it.id })
    }

    private suspend fun enqueue(event: Event) {
        db.study().insert(EventRow(event.id, event.lang, event.kind, event.at, Json.encodeToString(event)))
        db.study().insert(OutboxRow(event.id))
    }

    private fun lookup(length: Int): Event {
        val form = "駅".repeat(length)
        val usage = Usage(0, form.length, form, form, "manual:station:0:0:${form.length}", "역")
        return Event(
            "lookup", "ja", "lookup", 1, "1970-01-01", practiceId = "station",
            source = Source("station", 0, usage),
        )
    }

    @Test fun oversizedEventStaysPendingWithoutBlockingLaterEvents() = runBlocking {
        enqueue(lookup(180_000))
        enqueue(lookup(1).copy(id = "next"))
        val relay = FakeRelay(emptyList())
        assertTrue(runCatching { exchange(local, relay) }.exceptionOrNull() is OversizedEvent)
        assertEquals(setOf("next"), relay.events.keys)
        relay.events.replaceAll { _, value -> value.copy(acked = true) }
        assertTrue(runCatching { exchange(local, relay) }.exceptionOrNull() is OversizedEvent)
        assertEquals("lookup", local.pending().single().id)
    }

    @Test fun largeUtf8EventsSplitWithinAPageAndResumeAfterPartialPublication() = runBlocking {
        val lookup = lookup(130_000)
        repeat(PAGE_SIZE) { enqueue(lookup.copy(id = "lookup-$it")) }
        enqueue(Json.decodeFromString<Event>(File("../../contracts/event.json").readText()).copy(id = "z"))

        val relay = FakeRelay(emptyList())
        relay.failAfterPublish = true
        assertTrue(runCatching { exchange(local, relay) }.exceptionOrNull() is IOException)
        assertTrue(relay.events.size in 1 until PAGE_SIZE)
        assertEquals(PAGE_SIZE + 1, local.pending().size)
        relay.events.replaceAll { _, value -> value.copy(acked = true) }
        val confirmed = relay.events.size
        relay.failAfterPublish = false
        assertTrue(exchange(local, relay))
        assertEquals(PAGE_SIZE + 1, relay.events.size)
        assertTrue("z" in relay.events)
        assertEquals(PAGE_SIZE + 1 - confirmed, local.pending().size)
        relay.events.replaceAll { _, value -> value.copy(acked = true) }
        assertTrue(exchange(local, relay))
        assertTrue(local.pending().isEmpty())
    }

    @Test fun disconnectAfterCommitReplaysPracticeAndPreservesUnconfirmedEvents() = runBlocking {
        val relay = FakeRelay(listOf(sample))
        relay.failAck = true
        assertTrue(runCatching { exchange(local, relay) }.exceptionOrNull() is IOException)
        val practice = local.queries.practices("en").first().single()
        assertEquals("en-train", practice.id)
        local.open(practice.id)
        relay.failAck = false
        relay.failAfterPublish = true
        assertTrue(runCatching { exchange(local, relay) }.exceptionOrNull() is IOException)
        assertEquals(1, local.queries.practices("en").first().size)
        assertEquals(listOf(practice.id), relay.acks.toList())
        val pending = local.pending().single()
        val written = relay.events.values.single()
        assertEquals(pending, Json.decodeFromString<Event>(written.payload!!))

        relay.failAfterPublish = false
        relay.events[pending.id] = written.copy(acked = true, payload = "{}")
        assertFalse(exchange(local, relay))
        assertEquals(pending, local.pending().single())
        relay.events[pending.id] = written.copy(acked = true)
        assertTrue(exchange(local, relay))
        assertTrue(local.pending().isEmpty())
        assertEquals(pending, local.queries.events("en").first().single())
    }

    @Test fun unsupportedDocumentsAndOutstandingAcksDoNotStarveLaterPages() = runBlocking {
        // Every payload must otherwise be valid. An ID mismatch also prevents an ACK.
        val invalid = List(PAGE_SIZE) {
            val id = "bad-$it"
            sample.copy(id = id, version = 2, payload = requireNotNull(sample.payload).replace(sample.id, id))
        }
        val relay = FakeRelay(invalid + sample.copy(id = "different") + sample)
        assertFalse(exchange(local, relay))
        assertEquals(setOf(sample.id), relay.acks)
        assertEquals(listOf(sample.id), local.queries.practices("en").first().map { it.id })
        repeat(PAGE_SIZE + 1) { local.open(sample.id) }
        exchange(local, relay)
        assertEquals(PAGE_SIZE + 1, relay.events.size)
        assertEquals(PAGE_SIZE + 1, local.pending().size)
        relay.events.replaceAll { _, value -> value.copy(acked = true) }
        exchange(local, relay)
        assertTrue(local.pending().isEmpty())
        assertEquals(PAGE_SIZE + 1, local.queries.events("en").first().size)
    }

    @Test fun uploadingActivityCannotClearAnUnresolvedIncomingDocument() = runBlocking {
        val messages = mutableListOf(sample.copy(version = 2))
        val relay = FakeRelay(messages)
        val reports = mutableListOf<String?>()
        val status = SyncStatus(Diagnostics { reports.add(it.message) })

        status.transfer(local, relay, onlyNew = false)
        status.transfer(local, relay, onlyNew = false)
        assertEquals(listOf("INVALID_DELIVERY"), reports)
        assertEquals(SyncState(SyncPhase.INVALID, true), status.state.value)
        assertTrue(relay.acks.isEmpty())

        local.changeGeneration("ja") { copy(daily = 1) }
        status.show(SyncPhase.SYNCING)
        status.queued()
        assertEquals(SyncPhase.SYNCING, status.state.value.phase)
        assertTrue(status.state.value.invalidDocument)
        status.transfer(local, relay, onlyNew = true)
        assertEquals(1, relay.events.size)
        assertTrue(relay.acks.isEmpty())
        assertEquals(SyncState(SyncPhase.WAITING_FOR_PC, true), status.state.value)

        messages[0] = sample
        relay.events.replaceAll { _, event -> event.copy(acked = true) }
        status.transfer(local, relay, onlyNew = false)
        assertEquals(setOf(sample.id), relay.acks)
        assertTrue(local.pending().isEmpty())
        assertEquals(SyncState(SyncPhase.SYNCED), status.state.value)
    }

    @Test fun newActivitySkipsPublishedEventsButFullSyncRestoresMissingDocumentsAndAcceptsAcks() = runBlocking {
        val relay = FakeRelay(listOf(sample))
        assertTrue(exchange(local, relay))
        repeat(PAGE_SIZE + 1) { local.open(sample.id) }
        relay.failAfterPublish = true
        assertTrue(runCatching { publishPending(local, relay, onlyNew = true) }.exceptionOrNull() is IOException)
        assertEquals(PAGE_SIZE + 1, local.pending(onlyNew = true).size)
        relay.failAfterPublish = false
        assertTrue(publishPending(local, relay, onlyNew = true))
        assertTrue(local.pending(onlyNew = true).isEmpty())
        val original = relay.events.toMap()
        assertEquals(PAGE_SIZE + 1, original.size)
        relay.events.clear()
        local.bookmark(sample.id)
        val fresh = local.pending(onlyNew = true).single()
        assertTrue(publishPending(local, relay, onlyNew = true))
        assertEquals(setOf(fresh.id), relay.events.keys)
        assertEquals(PAGE_SIZE + 2, local.pending().size)
        assertTrue(exchange(local, relay))
        assertEquals(original, relay.events - fresh.id)
        relay.events.replaceAll { _, value -> value.copy(acked = true) }
        assertTrue(exchange(local, relay))
        assertTrue(local.pending().isEmpty())
    }

    @Test fun changedPracticeWithExistingIdDoesNotReplaceOrAcknowledgeTheOriginal() = runBlocking {
        assertTrue(exchange(local, FakeRelay(listOf(sample))))
        val original = local.queries.practices("en").first().single()
        val changed = original.copy(title = "A different conversation")
        val relay = FakeRelay(listOf(sample.copy(payload = Json.encodeToString(changed))))
        assertFalse(exchange(local, relay))
        assertTrue(relay.acks.isEmpty())
        assertEquals(original, local.queries.practices("en").first().single())
    }

    private class FakeRelay(private val incoming: List<Envelope>) : Relay {
        val acks = mutableSetOf<String>()
        val events = mutableMapOf<String, Envelope>()
        var failAck = false
        var failAfterPublish = false

        override suspend fun practices(after: String) =
            incoming.filter { it.id > after && it.id !in acks }.sortedBy { it.id }.take(PAGE_SIZE)

        override suspend fun acknowledge(practice: Envelope): Boolean {
            if (failAck) throw IOException()
            acks += practice.id
            return true
        }

        override suspend fun publish(events: List<Envelope>): List<Envelope> {
            assertTrue(events.sumOf { requireNotNull(it.payload).encodeToByteArray().size } <= 8_000_000)
            val previous = events.mapNotNull { this.events.putIfAbsent(it.id, it) }
            if (failAfterPublish) throw IOException()
            return previous
        }
    }
}
