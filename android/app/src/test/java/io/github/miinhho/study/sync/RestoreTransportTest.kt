package io.github.miinhho.study.sync

import android.app.Application
import androidx.room.Room
import io.github.miinhho.study.data.StudyDatabase
import io.github.miinhho.study.data.StudyRepository
import java.io.File
import java.io.IOException
import java.security.MessageDigest
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class RestoreTransportTest {
    @get:Rule val temp = TemporaryFolder()
    private val db = Room.inMemoryDatabaseBuilder(RuntimeEnvironment.getApplication(), StudyDatabase::class.java).build()
    private val repo = StudyRepository(db)
    private val payload = File("../../contracts/practice-ja.json").readText().trim()
    private val bytes = ("{\"practice\":" + payload.replace("\n", "").replace("\r", "") + "}\n").toByteArray()
    private val digest = MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) }

    @After fun close() = db.close()

    @Test fun resumeAfterNetworkFailureAndRetryOnlyReceiptAfterRoomCommit() = runBlocking {
        assertTrue(repo.requestRestore())
        val reads = mutableListOf<Long>()
        val split = ByteArray(PART_BYTES - 1) { 32 } + bytes
        val hash = MessageDigest.getInstance("SHA-256").digest(split).joinToString("") { "%02x".format(it) }
        var lost = true
        val transport = object : RestoreTransport {
            override suspend fun request(id: String) = RestoreManifest(2, hash)
            override suspend fun part(id: String, index: Long): ByteArray {
                reads.add(index)
                if (reads.size == 2) throw IOException()
                return if (index == 0L) split.copyOf(PART_BYTES) else split.copyOfRange(PART_BYTES, split.size)
            }
            override suspend fun finish(id: String, applied: Boolean) {
                assertTrue(applied)
                if (lost) {
                    lost = false
                    throw IOException()
                }
            }
        }
        suspend fun sync() = restore(StudyRepository(db), transport, temp.root)
        assertTrue(runCatching { sync() }.exceptionOrNull() is IOException)
        assertTrue(repo.queries.practices("ja").first().isEmpty())
        assertTrue(runCatching { sync() }.exceptionOrNull() is IOException)
        assertEquals("appliedEmpty", repo.restoreRequest()?.status)
        assertEquals(1, repo.queries.practices("ja").first().size)
        assertEquals(RestoreResult.COMPLETE, sync())
        assertEquals("empty", repo.restoreRequest()?.status)
        assertEquals(listOf(0L, 1L, 1L), reads)
        assertTrue(repo.pending().isEmpty())
        assertTrue(temp.root.listFiles().orEmpty().isEmpty())
    }

    @Test fun corruptDownloadCannotChangeTheDeviceOrAcknowledgeTheRequest() = runBlocking {
        assertTrue(repo.requestRestore())
        val transport = object : RestoreTransport {
            override suspend fun request(id: String) = RestoreManifest(1, digest)
            override suspend fun part(id: String, index: Long) = bytes + 32.toByte()
            override suspend fun finish(id: String, applied: Boolean) = error("unexpected receipt")
        }
        assertEquals(RestoreResult.INVALID, restore(repo, transport, temp.root))
        assertEquals("requested", repo.restoreRequest()?.status)
        assertTrue(repo.queries.practices("ja").first().isEmpty())
        assertTrue(temp.root.listFiles().orEmpty().isEmpty())
    }
}
