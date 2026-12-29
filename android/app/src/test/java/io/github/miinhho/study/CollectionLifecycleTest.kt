package io.github.miinhho.study

import android.app.Application
import androidx.lifecycle.viewModelScope
import androidx.room.Room
import androidx.room.withTransaction
import io.github.miinhho.study.data.StudyDatabase
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import java.io.File
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class CollectionLifecycleTest {
    @Test
    fun leavingChatWhileRoomIsBusyStillCollectsTheSelectedExpression() {
        val context = RuntimeEnvironment.getApplication()
        val transactions = Executors.newSingleThreadExecutor()
        val db = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java)
            .setTransactionExecutor(transactions).build()
        val repository = StudyRepository(db)
        val model = StudyViewModel(context, repository)
        val practice = Json.decodeFromString<Practice>(File("../../contracts/practice-ja.json").readText())
        val source = Source(practice.id, 0, practice.lines.first().uses.first())
        val release = CountDownLatch(1)
        try {
            runBlocking { repository.receive(practice) }
            transactions.execute { release.await() }
            // Cancel the UI's wait after tapping Save, before Room can start the write.
            runBlocking {
                val chat = launch(start = CoroutineStart.UNDISPATCHED) { model.writes.collect(source) }
                chat.cancel()
                release.countDown()
            }
            // Queue the read behind the pending transaction on the same executor.
            val events = runBlocking { db.withTransaction { repository.pending() } }
            assertEquals(listOf(source), events.filter { it.kind == "collect" }.map { it.source })
        } finally {
            release.countDown()
            model.viewModelScope.cancel()
            db.close()
            transactions.shutdownNow()
        }
    }
}
