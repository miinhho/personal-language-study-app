package io.github.miinhho.study.sync

import android.app.Application
import androidx.room.Room
import io.github.miinhho.study.data.StudyDatabase
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.model.Practice
import java.io.File
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class SyncChangesTest {
    @Test
    fun pendingWorkOnStartupAndNewCommitsBothRequestSync() = runBlocking {
        val db = Room.inMemoryDatabaseBuilder(RuntimeEnvironment.getApplication(), StudyDatabase::class.java).build()
        val repository = StudyRepository(db)
        val practice = Json.decodeFromString<Practice>(File("../../contracts/practice.json").readText())
        val requests = Channel<List<String>>(Channel.UNLIMITED)
        try {
            repository.receive(practice)
            repository.open(practice.id)
            val observer = launch {
                observeSyncChanges(repository) {
                    requests.send(repository.pending().map { it.kind })
                }
            }
            try {
                assertEquals(listOf("open"), withTimeout(5_000) { requests.receive() })
                repository.acknowledge(repository.pending().single().id)
                repository.bookmark(practice.id)
                assertEquals(listOf("bookmark"), withTimeout(5_000) { requests.receive() })
            } finally {
                observer.cancelAndJoin()
            }
        } finally {
            db.close()
        }
    }
}
