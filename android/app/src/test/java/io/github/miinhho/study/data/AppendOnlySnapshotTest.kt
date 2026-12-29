package io.github.miinhho.study.data

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Test

class AppendOnlySnapshotTest {
    @Test
    fun evictionRebuildsThroughTheNewestCursorThenResumesIncrementalReads() = runBlocking {
        val requested = mutableListOf<LongRange>()
        val snapshot = AppendOnlySnapshot<Long>({ it }) { after, through ->
            requested += after + 1..through
            (through downTo after + 1).toList()
        }
        val initial = snapshot.observe(flowOf(3L)).first()
        snapshot.evict()
        val restored = snapshot.observe(flowOf(2L)).first()
        assertEquals(listOf(3L, 2L, 1L), restored)
        val updated = snapshot.observe(flowOf(4L)).first()
        assertEquals(listOf(4L, 3L, 2L, 1L), updated)
        assertEquals(initial, restored)
        assertEquals(listOf(1L..3L, 1L..3L, 4L..4L), requested)
    }

    @Test
    fun overlappingCollectorsCannotRewindOrReplayAnAlreadyLoadedRange() = runBlocking {
        val reading = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        val requested = mutableListOf<LongRange>()
        val snapshot = AppendOnlySnapshot<Long>({ it }) { after, through ->
            requested += after + 1..through
            reading.complete(Unit)
            release.await()
            (through downTo after + 1).toList()
        }

        withTimeout(5_000) {
            val browse = async { snapshot.observe(flowOf(3L)).first() }
            reading.await()
            val home = async { snapshot.observe(flowOf(2L)).first() }
            release.complete(Unit)
            val first = browse.await()
            val second = home.await()
            assertEquals(listOf(4L, 3L, 2L, 1L), snapshot.observe(flowOf(4L)).first())
            assertSame(first, second)
            assertEquals(listOf(1L..3L, 4L..4L), requested)
        }
    }
}
