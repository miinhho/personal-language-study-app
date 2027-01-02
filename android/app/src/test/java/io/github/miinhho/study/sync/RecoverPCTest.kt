package io.github.miinhho.study.sync

import io.github.miinhho.study.data.TransferBatch
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class RecoverPCTest {
    private fun batch(number: Long) = TransferBatch("phone", number, "digest-$number", "body-$number")

    @Test fun cancellationAfterCommitResumesWithinASmallerRequestBudget() = runBlocking {
        val remote = mutableMapOf<String, String>()
        val worker = launch(start = CoroutineStart.UNDISPATCHED) {
            RecoveryRange("first", "phone", 10, 1024).upload(
                resume = false, load = ::batch, digest = { error("New challenge") },
            ) { path, batch ->
                remote[path] = batch.digest
                if (batch.batchNo == 1000L) awaitCancellation() // Response lost after the commit.
            }
        }
        worker.cancelAndJoin()
        assertEquals(990, remote.size)

        // A new worker has enough time for the tail but not the entire prefix.
        var requests = 0
        val sent = mutableListOf<Long>()
        RecoveryRange("first", "phone", 10, 1024).upload(
            resume = true, load = ::batch, digest = { requests++; remote[it] },
        ) { path, batch ->
            requests++
            sent.add(batch.batchNo)
            remote[path] = batch.digest
        }
        assertEquals((1001L..1024L).toList(), sent)
        assertTrue(requests <= 35)
        assertEquals((11L..1024L).associate { "first/batches/phone-$it" to batch(it).digest }, remote)
    }

    @Test fun retryChecksOnlyTheCurrentChallengeAndStream() = runBlocking {
        val old = (1L..4L).associate { "first/batches/phone-$it" to batch(it).digest }
        for ((challenge, stream) in listOf("first" to "phone", "second" to "phone", "first" to "other")) {
            val sent = mutableListOf<String>()
            RecoveryRange(challenge, stream, 1, 4).upload(
                resume = true, load = { batch(it).copy(stream = stream) }, digest = { old[it] },
            ) { path, _ -> sent.add(path) }
            val expected = if (challenge == "first" && stream == "phone") emptyList()
                else (2L..4L).map { "$challenge/batches/$stream-$it" }
            assertEquals(expected, sent)
        }
    }

    @Test fun conflictingCheckpointCannotAdvanceTheUpload() = runBlocking {
        val error = runCatching {
            RecoveryRange("first", "phone", 0, 2).upload(
                resume = true, load = ::batch, digest = { "wrong" },
            ) { _, _ -> error("Unexpected upload") }
        }.exceptionOrNull()
        assertTrue(error is IllegalArgumentException)
    }
}
