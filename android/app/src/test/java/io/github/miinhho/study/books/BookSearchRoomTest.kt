package io.github.miinhho.study.books

import io.github.miinhho.study.ui.WordRow

import android.app.Application
import androidx.room.Room
import io.github.miinhho.study.data.FolderRow
import io.github.miinhho.study.data.FolderSummary
import io.github.miinhho.study.data.MembershipRow
import io.github.miinhho.study.data.PracticeRow
import io.github.miinhho.study.data.SourceRow
import io.github.miinhho.study.data.StudyDatabase
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.data.WordRow
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Usage
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.flow.produceIn
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class BookSearchRoomTest {
    @Test
    fun folderCountsKeepEmptyFoldersAndCreationOrderWhenMembershipChanges() = runBlocking {
        val db = Room.inMemoryDatabaseBuilder(RuntimeEnvironment.getApplication(), StudyDatabase::class.java).build()
        val session = Job()
        try {
            val dao = db.study()
            dao.create(FolderRow("z", "en", "일상"))
            dao.create(FolderRow("a", "en", "여행"))
            dao.create(FolderRow("j", "ja", "여행"))
            dao.insert(WordRow("word", "en", "ride", "ride", "타다", 4, "2027-01-01"))
            val queries = StudyRepository(db).screenQueries(CoroutineScope(Dispatchers.Default + session))
            requireNotNull(queries.foreground).start("en")
            val results = BookSearchViewModel("en", queries).results(flowOf("")).produceIn(this)
            try {
                withTimeout(10_000L) {
                    val daily = FolderSummary("z", "일상", 0)
                    val travel = FolderSummary("a", "여행", 0)
                    val empty = listOf(daily, travel)
                    assertEquals(empty, results.receive().folders.map { it.value })
                    dao.insert(MembershipRow("a", "word"))
                    assertEquals(listOf(daily, travel.copy(count = 1)), results.receive().folders.map { it.value })
                    assertEquals(setOf("word"), queries.folders("en").first().last().wordIds)
                    dao.remove("a", "word")
                    assertEquals(empty, results.receive().folders.map { it.value })
                }
            } finally {
                results.cancel()
            }
        } finally {
            session.cancelAndJoin()
            db.close()
        }
    }

    @Test
    fun onlyCollectedLinesAreSearchableAndNewOccurrencesJoinAnActiveQuery() = runBlocking {
        val db = Room.inMemoryDatabaseBuilder(RuntimeEnvironment.getApplication(), StudyDatabase::class.java).build()
        val session = Job()
        try {
            val dao = db.study()
            val first = Usage(0, 4, "Ride", "ride", "ride", "타다")
            val second = first.copy(surface = "Rode", meaning = "탔다")
            val trip = Practice(
                "trip", "en", "여행", "이동", "여행", 1L,
                listOf(
                    Line(true, "Ride the bus.", "버스를 타세요.", listOf(first)),
                    Line(false, "Rode the train.", "기차를 탔어요.", listOf(second)),
                ),
            )
            dao.insert(PracticeRow(trip.id, "en", 1, Json.encodeToString(trip)))
            // A catalog-wide read would fail on the unrelated payload.
            dao.insert(PracticeRow("ignored", "en", 2, "{"))
            dao.insert(PracticeRow("ja", "ja", 3, "{"))
            dao.insert(WordRow("word", "en", first.lemma, first.sense, first.meaning, 4, "2027-01-01"))
            dao.insert(WordRow("other", "ja", first.lemma, first.sense, first.meaning, 5, "2027-01-01"))
            dao.addSource(SourceRow("word", trip.id, 0, first))
            dao.addSource(SourceRow("other", "ja", 0, first))
            val queries = StudyRepository(db).screenQueries(CoroutineScope(Dispatchers.Default + session))
            requireNotNull(queries.foreground).start("en")
            val model = BookSearchViewModel("en", queries)
            val results = model.results(flowOf("TRAIN")).produceIn(this)
            try {
                withTimeout(10_000L) {
                    assertTrue(results.receive().words.isEmpty())
                    dao.addSource(SourceRow("word", trip.id, 1, second))
                    val found = results.receive().words.single()
                    assertEquals("word", found.id)
                    assertEquals(second, found.original)
                }
            } finally {
                results.cancel()
            }
            val entries = queries.searchEntries("en").first()
            assertEquals(second, entries.searchWords("기차").single().original)
            assertEquals(first, entries.searchWords("ride").single().original)
            assertTrue(entries.searchWords("trip").isEmpty())
            dao.insert(WordRow("late", "en", "train", "rail", "기차", 6, "2027-01-01"))
            val resumed = withTimeout(10_000) { model.results(flowOf("train")).first { it.words.size == 2 } }
            assertEquals(setOf("late", "word"), resumed.words.map { it.id }.toSet())
        } finally {
            session.cancelAndJoin()
            db.close()
        }
    }
}
