package io.github.miinhho.study.sync

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Test

class SyncWakeupsTest {
    @Test fun offlineAndConcurrentChangesKeepOnlyOneWaitingWorker() = runBlocking {
        val wakeups = SyncWakeups()
        var waiting = false
        var enqueued = 0
        suspend fun change() = wakeups.request(
            waiting = { waiting },
            enqueue = { waiting = true; enqueued++ },
        )
        // One running worker may need a successor. Repeated changes while
        // offline must not build a chain of workers behind that successor.
        (1..100).map { async(Dispatchers.Default) { change() } }.awaitAll()
        assertEquals(1, enqueued)
        // The successor starts. A later change needs one more successor.
        waiting = false
        (1..100).map { async(Dispatchers.Default) { change() } }.awaitAll()
        assertEquals(2, enqueued)
    }
}
