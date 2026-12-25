package io.github.miinhho.study

import android.app.Application
import androidx.room.Room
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

    @Test fun disconnectAfterCommitReplaysPracticeAndPreservesUnconfirmedEvents() = runBlocking {
        val relay = FakeRelay(listOf(sample))
        relay.failAck = true
        assertTrue(runCatching { exchange(local, relay) }.exceptionOrNull() is IOException)
        val practice = local.observe("en").first().practices.single()
        assertEquals("en-train", practice.id)
        local.open(practice.id)
        relay.failAck = false
        relay.failAfterPublish = true
        assertTrue(runCatching { exchange(local, relay) }.exceptionOrNull() is IOException)
        assertEquals(1, local.observe("en").first().practices.size)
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
        assertEquals(pending, local.observe("en").first().events.single())
    }

    @Test fun unsupportedDocumentsAndOutstandingAcksDoNotStarveLaterPages() = runBlocking {
        val invalid = List(PAGE_SIZE) { sample.copy(id = "bad-$it", version = 2) }
        val relay = FakeRelay(invalid + sample.copy(id = "different") + sample)
        assertFalse(exchange(local, relay))
        assertEquals(setOf(sample.id), relay.acks)
        repeat(PAGE_SIZE + 1) { local.open(sample.id) }
        exchange(local, relay)
        assertEquals(PAGE_SIZE + 1, relay.events.size)
        assertEquals(PAGE_SIZE + 1, local.pending().size)
        relay.events.replaceAll { _, value -> value.copy(acked = true) }
        exchange(local, relay)
        assertTrue(local.pending().isEmpty())
        assertEquals(PAGE_SIZE + 1, local.observe("en").first().events.size)
    }

    @Test fun changedPracticeWithExistingIdDoesNotReplaceOrAcknowledgeTheOriginal() = runBlocking {
        assertTrue(exchange(local, FakeRelay(listOf(sample))))
        val original = local.observe("en").first().practices.single()
        val changed = original.copy(title = "A different conversation")
        val relay = FakeRelay(listOf(sample.copy(payload = Json.encodeToString(changed))))
        assertFalse(exchange(local, relay))
        assertTrue(relay.acks.isEmpty())
        assertEquals(original, local.observe("en").first().practices.single())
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
            val previous = events.mapNotNull { this.events.putIfAbsent(it.id, it) }
            if (failAfterPublish) throw IOException()
            return previous
        }
    }
}
