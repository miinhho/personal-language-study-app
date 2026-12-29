package io.github.miinhho.study.data

import android.app.Application
import android.database.sqlite.SQLiteDatabase
import androidx.room.Room
import java.util.UUID
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.runBlocking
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
class SyncTargetTest {
    private val context get() = RuntimeEnvironment.getApplication()

    @Test fun destinationSurvivesReopenAndNeverRebinds() = runBlocking {
        val name = "target-${UUID.randomUUID()}.db"
        fun open() = Room.databaseBuilder(context, StudyDatabase::class.java, name).build()
        var db = open()
        try {
            var repository = StudyRepository(db)
            repository.changeGeneration("en") { copy(daily = 0) }
            val pending = repository.pending()
            assertTrue(runCatching { repository.bindSyncTarget("demo-study", " ") }.isFailure)
            assertNull(db.study().syncTarget())
            assertTrue(repository.bindSyncTarget("demo-study", "owner"))
            db.close()
            db = open()
            repository = StudyRepository(db)
            assertTrue(repository.bindSyncTarget("demo-study", "owner"))
            assertFalse(repository.bindSyncTarget("other-project", "owner"))
            assertFalse(repository.bindSyncTarget("demo-study", "other-owner"))
            assertEquals(SyncTargetRow(project = "demo-study", owner = "owner"), db.study().syncTarget())
            assertEquals(pending, repository.pending())
        } finally {
            db.close()
            context.deleteDatabase(name)
        }
    }

    @Test fun concurrentFirstConnectionsChooseOnlyOneDestination() = runBlocking {
        val db = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        try {
            val repository = StudyRepository(db)
            val results = listOf("first", "second").map { owner ->
                async(Dispatchers.IO) { owner to repository.bindSyncTarget("project", owner) }
            }.awaitAll()
            assertEquals(1, results.count { it.second })
            assertEquals(results.single { it.second }.first, db.study().syncTarget()?.owner)
        } finally {
            db.close()
        }
    }

    @Test fun newerDevelopmentDatabaseIsNotDestructivelyReplaced() = runBlocking {
        val name = "old-${UUID.randomUUID()}.db"
        fun open() = Room.databaseBuilder(context, StudyDatabase::class.java, name).build()
        val old = open()
        StudyRepository(old).changeGeneration("ja") { copy(daily = 0) }
        val newerVersion = old.openHelper.writableDatabase.version + 1
        old.openHelper.writableDatabase.version = newerVersion
        old.close()
        val fresh = open()
        try {
            assertTrue(runCatching { fresh.openHelper.writableDatabase }.isFailure)
        } finally {
            fresh.close()
        }
        try {
            SQLiteDatabase.openDatabase(context.getDatabasePath(name).path, null, SQLiteDatabase.OPEN_READONLY).use { raw ->
                assertEquals(newerVersion, raw.version)
                raw.rawQuery("SELECT count(*) FROM outbox", null).use { cursor ->
                    assertTrue(cursor.moveToFirst())
                    assertEquals(1, cursor.getInt(0))
                }
            }
        } finally {
            context.deleteDatabase(name)
        }
    }
}
