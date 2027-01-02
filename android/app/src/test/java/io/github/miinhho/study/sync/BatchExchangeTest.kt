package io.github.miinhho.study.sync

import android.app.Application
import androidx.room.Room
import io.github.miinhho.study.data.StudyDatabase
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.data.TransferBatch
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Practice
import java.io.File
import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.RuntimeEnvironment

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class BatchExchangeTest {
    private val db = Room.inMemoryDatabaseBuilder(RuntimeEnvironment.getApplication(), StudyDatabase::class.java).build()
    private val local = StudyRepository(db)
    private val practice = Json.decodeFromString<Practice>(File("../../contracts/practice.json").readText())
    private val relay = Mailbox()
    private val day = TimeUnit.DAYS.toMillis(1)

    @After fun close() = db.close()

    @Test fun offlineTextbookCollectionWaitsForRemoteActivationAcrossRestart() = runBlocking {
        val example = requireNotNull(Json.decodeFromString<Event>(File("../../contracts/collect-kanji.json").readText()).source)
        fun database() = Room.databaseBuilder(
            RuntimeEnvironment.getApplication(), StudyDatabase::class.java, "first-offline.db",
        ).build()
        val offline = database()
        try {
            val repo = StudyRepository(offline)
            repo.collect(example)
            relay.supported = false
            assertFalse(exchange(repo, relay))
            assertFalse(publishPending(repo, relay, onlyNew = true))
            assertFalse(repo.batches.active())
            assertTrue(relay.posts.isEmpty())
            assertTrue(relay.legacy.isEmpty())
        } finally {
            offline.close()
        }
        val restarted = database()
        try {
            val repo = StudyRepository(restarted)
            relay.supported = true
            assertTrue(publishPending(repo, relay, onlyNew = true))
            assertTrue(repo.batches.active())
            assertEquals(1, relay.posts.size)
        } finally {
            restarted.close()
        }
    }

    @Test fun aLegacyWriteRacingActivationStillWaitsForItsOwnReceipt() = runBlocking {
        local.receive(practice)
        relay.duringActivation = { local.open(practice.id) }
        assertTrue(exchange(local, relay))
        assertFalse(local.batches.active())
        val original = local.pending().single()
        local.log(practice.id, "play", 0)
        assertTrue(exchange(local, relay))
        assertFalse(local.batches.active())
        assertTrue(relay.posts.isEmpty())
        assertEquals(original, local.pending().single())
        assertEquals(original.id, relay.legacy.single().id)
        relay.legacy = relay.legacy.map { it.copy(acked = true) }
        assertTrue(publishPending(local, relay, onlyNew = true))
        assertTrue(local.batches.active())
        assertTrue(local.batches.outstanding())
        val posted = relay.posts.single()
        assertTrue(posted.stream != original.stream)
        assertEquals(1L, posted.batchNo)
        assertEquals(0, relay.receiptQueries)
    }

    @Test fun receiptExpiryRepublishesOnlyTheOriginalBatchAfterSevenDays() = runBlocking {
        local.receive(practice)
        assertTrue(exchange(local, relay))
        local.open(practice.id)
        assertTrue(publishBatches(local, relay, onlyNew = true, now = day))
        val original = relay.posts.single()
        assertTrue(publishBatches(local, relay, onlyNew = false, now = 7 * day))
        assertEquals(1, relay.posts.size)
        assertTrue(local.batches.outstanding())
        assertTrue(publishBatches(local, relay, onlyNew = false, now = 8 * day))
        assertEquals(listOf(original, original), relay.posts)

        relay.receipts[1L] = "0".repeat(64)
        assertFalse(publishBatches(local, relay, onlyNew = false, now = 9 * day))
        assertTrue(local.batches.outstanding())
        relay.receipts[1L] = original.digest
        relay.interruptCleanup = true
        assertTrue(runCatching { exchange(local, relay) }.exceptionOrNull() is IOException)
        assertFalse(local.batches.outstanding())
        assertEquals(original, local.batches.nextCleanup())
        relay.interruptCleanup = false
        assertTrue(exchange(local, relay))
        assertTrue(relay.receipts.isEmpty())
        assertEquals(2, relay.posts.size)
        assertEquals(original, local.batches.get(1))
    }

    @Test fun publishedButUnconfirmedBatchesAreNotPolledByNewActivity() = runBlocking {
        local.receive(practice)
        assertTrue(exchange(local, relay))
        local.open(practice.id)
        relay.losePublishResponse = true
        assertTrue(runCatching { publishPending(local, relay, true) }.exceptionOrNull() is IOException)
        val first = relay.posts.single()
        relay.losePublishResponse = false
        local.bookmark(practice.id)
        assertTrue(publishPending(local, relay, true))
        assertEquals(first, relay.posts[1])
        val second = relay.posts.last()
        relay.receipts[second.batchNo] = second.digest
        assertTrue(publishPending(local, relay, true))
        assertEquals(3, relay.posts.size)
        assertEquals(0, relay.receiptQueries)
        assertTrue(exchange(local, relay))
        assertTrue(local.batches.outstanding())
        relay.receipts[first.batchNo] = first.digest
        assertTrue(exchange(local, relay))
        assertFalse(local.batches.outstanding())
        assertEquals(3, relay.posts.size)
        assertEquals(2, relay.receiptQueries)
        assertTrue(exchange(local, relay))
        assertEquals(2, relay.receiptQueries)
    }

    @Test fun recoveryDefersNormalReceiptsEvenWhenARetriedPublishFindsOne() = runBlocking {
        local.receive(practice)
        assertTrue(exchange(local, relay))
        local.open(practice.id)
        relay.losePublishResponse = true
        assertTrue(runCatching { publishPending(local, relay, true) }.exceptionOrNull() is IOException)
        val first = relay.posts.single()
        relay.receipts[first.batchNo] = first.digest
        relay.losePublishResponse = false
        relay.recovering = true
        assertTrue(publishPending(local, relay, true))
        assertTrue(runCatching { exchange(local, relay) }.exceptionOrNull() is PCRecoveryPending)
        assertTrue(local.batches.outstanding())
        assertEquals(0, relay.receiptQueries)
        relay.recovering = false
        assertTrue(exchange(local, relay))
        assertFalse(local.batches.outstanding())
    }

    private class Mailbox : Relay, BatchRelay {
        override val batches get() = this
        var supported = true
        var duringActivation: suspend () -> Unit = {}
        var legacy = emptyList<Envelope>()
        val posts = mutableListOf<TransferBatch>()
        val receipts = mutableMapOf<Long, String>()
        var receiptQueries = 0
        var losePublishResponse = false
        var interruptCleanup = false
        var recovering = false

        override suspend fun practices(after: String) = emptyList<Envelope>()
        override suspend fun acknowledge(practice: Envelope) = error("no incoming practice")
        override suspend fun publish(events: List<Envelope>): List<Envelope> {
            if (legacy.isNotEmpty()) return legacy
            legacy = events.toList()
            return emptyList()
        }

        override suspend fun activate(): Boolean {
            duringActivation()
            duringActivation = {}
            return supported
        }

        override suspend fun receive(repository: StudyRepository) = true
        override suspend fun recover(repository: StudyRepository) = recovering
        override suspend fun publish(batch: TransferBatch): Boolean {
            posts.add(batch)
            if (losePublishResponse) throw IOException()
            return receipts[batch.batchNo] == batch.digest
        }

        override suspend fun receipts(stream: String, accept: suspend (Long, String) -> Boolean): Boolean {
            receiptQueries++
            return receipts.all { (number, digest) -> accept(number, digest) }
        }

        override suspend fun removeReceipt(batch: TransferBatch): Boolean {
            if (interruptCleanup) throw IOException()
            return receipts.remove(batch.batchNo) == batch.digest
        }
    }
}
