package io.github.miinhho.study.data

import android.app.Application
import android.database.sqlite.SQLiteException
import androidx.room.Room
import io.github.miinhho.study.chat.wholeLine
import io.github.miinhho.study.model.Fsrs
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.StudyState
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.sync.pcPracticeFiles
import java.io.File
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.produceIn
import kotlinx.coroutines.flow.receiveAsFlow
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.Json
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class StudyRepositoryTest {
    private lateinit var db: StudyDatabase
    private lateinit var repository: StudyRepository

    private val usage = Usage(2, 5, "向かう", "向かう", "go", "향하다")
    private val manual = Usage(0, 2, "駅に", "駅に", "manual:station:0:0:2", "역으로 갈게.")
    private val practice = Practice(
        "station", "ja", "역으로 가는 길", "여행·이동", "약속 장소로 이동", 10,
        listOf(
            Line(true, "駅に向かうよ。", "역으로 갈게.", listOf(usage)),
            Line(false, "気をつけて！", "조심해!", emptyList()),
        ),
    )

    @Before
    fun setup() {
        db = Room.inMemoryDatabaseBuilder(RuntimeEnvironment.getApplication(), StudyDatabase::class.java).build()
        repository = StudyRepository(db)
    }

    @After
    fun close() = db.close()

    private suspend fun state() = repository.observe("ja").first()

    @Test
    fun collectionOrderSurvivesReloadWhenPracticeIdsSortInReverse() = runBlocking {
        suspend fun collect(id: String, surface: String, meaning: String): Source {
            val use = Usage(2, 2 + surface.length, surface, "乗る", "ride", meaning)
            val line = Line(true, "車に${surface}。", "차에 $meaning.", listOf(use))
            repository.receive(practice.copy(id = id, lines = listOf(line, practice.lines.last())))
            return Source(id, 0, use).also { repository.collect(it) }
        }
        val first = collect("z", "乗りたい", "타고 싶다")
        val later = collect("a", "乗った", "탔다")
        val word = StudyRepository(db).observe("ja").first().words.single()
        assertEquals("乗る", word.lemma)
        assertEquals(first.usage.meaning, word.meaning)
        assertEquals(listOf(first, later), word.sources)
        assertEquals(word.id, word.memory?.wordId)
    }

    @Test
    fun committedEventsWakeSyncWithoutAcknowledgementChurn() = runBlocking {
        val changes = repository.eventChanges().produceIn(this)
        try {
            suspend fun next() = withTimeout(10_000L) { changes.receive() }
            assertEquals(0L, next())
            repository.receive(practice)
            repository.open(practice.id)
            assertEquals(1L, next())
            val first = repository.pending().single()
            repository.acknowledge(first.id)
            repository.open(practice.id)
            // ACKs do not append events. The next signal is the new commit.
            assertEquals(2L, next())
            assertEquals(1, repository.pending().size)
        } finally {
            changes.cancel()
        }
    }

    @Test
    fun liveSnapshotsIncludeLateAndTiedArrivalsWithoutDecodingPastRows() = runBlocking {
        val snapshots = repository.observe("ja").produceIn(this)
        suspend fun await(matches: (StudyState) -> Boolean) = withTimeout(10_000L) {
            snapshots.receiveAsFlow().first(matches)
        }
        try {
            val empty = await { true }
            assertTrue(empty.events.isEmpty() && empty.practices.isEmpty())
            repository.receive(practice)
            repository.open(practice.id)
            val first = await { it.practices.size == 1 && it.events.size == 1 }
            val opening = first.events.single()
            repository.position(practice.id, 0, 2)
            val playback = await { it.progress[practice.id]?.offset == 2 }
            assertSame(first.events, playback.events)
            repository.receive(practice.copy(id = "late", createdAt = 1))
            repository.receive(practice.copy(id = "tie"))
            for (event in listOf(
                opening.copy(id = "older", at = opening.at - 1),
                opening.copy(id = "english", lang = "en"),
                opening.copy(id = "tied"),
            )) {
                db.study().insert(EventRow(event.id, event.lang, event.kind, event.at, Json.encodeToString(event)))
            }
            val result = await { it.practices.size == 3 && it.events.size == 3 }
            assertEquals(listOf("tie", "station", "late"), result.practices.map { it.id })
            assertEquals(listOf("tied", opening.id, "older"), result.events.map { it.id })
            assertSame(first.practices.single(), result.practices[1])
            assertSame(opening, result.events[1])
            assertEquals(listOf(opening), first.events)
            val restarted = state()
            assertEquals(result.events, restarted.events)
            assertEquals(result.practices, restarted.practices)
        } finally {
            snapshots.cancel()
        }
    }

    @Test
    fun verifyPcPayloadsAndGenerateMobileHistory() = runBlocking {
        val json = Json {
            encodeDefaults = true
            explicitNulls = false
        }
        val data = File("../../data")
        val generated = data.resolve("generated-practice.json")
        val fixtures = listOf(File("../../contracts/practice.json"), File("../../contracts/practice-ja.json"))
        // Bulk input is exercised by FirebaseEmulatorTest using bulk45.jsonl.
        // It must not require unrelated private generated-practice files.
        val local = if (System.getenv("STUDY_PC_TEST") == "1" && System.getenv("STUDY_BULK_TEST") != "1") {
            pcPracticeFiles()
        } else emptyList()
        for (file in fixtures + local) {
            if (file in local) {
                db.close()
                setup()
            }
            val input = json.decodeFromString<Practice>(file.readText())
            repository.receive(input)
            val stored = repository.observe(input.lang).first().practices.single { it.id == input.id }
            assertEquals(input, stored)
            val line = stored.lines.indexOfFirst { it.uses.isNotEmpty() }
            val usage = stored.lines[line].uses.first()
            assertEquals(usage.surface, stored.lines[line].text.substring(usage.start, usage.end))
            val source = Source(stored.id, line, usage)
            repository.open(stored.id)
            repository.bookmark(stored.id)
            repository.log(stored.id, "play", line)
            repository.log(stored.id, "repeat", line)
            repository.position(stored.id, line, usage.end)
            repository.log(stored.id, "lookup", line, source)
            val word = repository.collect(source)
            repository.createFolder(stored.lang, stored.id, word)
            repository.grade(word, 3)
            val events = repository.pending()
            assertEquals(
                setOf("open", "bookmark", "play", "repeat", "position", "lookup", "collect", "folder", "grade"),
                events.map { it.kind }.toSet(),
            )
            if (file == generated && System.getenv("STUDY_TEST_PRACTICE_EN").isNullOrBlank()) {
                data.resolve("generated-events.json").writeText(json.encodeToString(events.sortedBy { it.at }))
            }
            events.forEach { repository.acknowledge(it.id) }
        }
    }

    @Test
    fun openingIsIndependentOfDownloadBookmarkAndPlayback() = runBlocking {
        repository.receive(practice)
        repository.receive(practice)
        assertTrue(runCatching { repository.receive(practice.copy(title = "변경")) }.isFailure)
        assertEquals(listOf(practice), state().practices)
        repository.bookmark(practice.id)
        assertNull(state().progress.getValue(practice.id).firstAt)
        repository.open(practice.id)
        val first = state().progress.getValue(practice.id)
        assertNotNull(first.savedAt)
        assertNotNull(first.firstAt)
        repository.log(practice.id, "play", 1)
        repository.log(practice.id, "repeat", 1)
        repository.position(practice.id, 1, 2)
        repository.open(practice.id)
        val reopened = state()
        assertEquals(listOf("open", "open"), reopened.events.map { it.kind })
        val progress = reopened.progress.getValue(practice.id)
        assertEquals(first.firstAt, progress.firstAt)
        assertEquals(1, progress.line)
        assertEquals(2, progress.offset)
        repository.open(practice.id, 0)
        repository.bookmark(practice.id)
        val linked = state().progress.getValue(practice.id)
        assertNull(linked.savedAt)
        assertEquals(0, linked.offset)
        assertEquals(0, linked.line)
        assertEquals(2, repository.pending().count { it.kind == "play" || it.kind == "repeat" })
    }

    @Test
    fun resumingKeepsTheOffsetButRepeatingRestartsTheSameLine() = runBlocking {
        repository.receive(practice)
        repository.open(practice.id)
        repository.position(practice.id, 0, 2)
        repository.log(practice.id, "play", 0)
        repository.log(practice.id, "repeat", 0)

        val events = repository.pending().associateBy { it.kind }
        assertEquals(2, events.getValue("play").progress!!.offset)
        val repeated = events.getValue("repeat").progress!!
        assertEquals(0, repeated.offset)
        assertEquals(repeated, state().progress.getValue(practice.id))
    }

    @Test
    fun wholeSentenceRetainsBothSpeakersAndDoesNotCollapseIntoAnOverlappingChunk() = runBlocking {
        val lines = practice.lines.mapIndexed { index, line ->
            val end = line.text.length
            val chunk = Usage(0, end, line.text, line.text, "chunk:station:$index:0:$end", "별도의 구절 뜻")
            line.copy(chunks = listOf(chunk))
        }
        val conversation = practice.copy(lines = lines)
        repository.receive(conversation)
        for (index in lines.indices) {
            val source = conversation.wholeLine(index)
            assertEquals(repository.collect(source), repository.collect(source))
        }
        val pending = repository.pending()
        assertEquals(lines.size, pending.size)
        val saved = state().words
        for ((index, line) in lines.withIndex()) {
            val expected = Usage(0, line.text.length, line.text, line.text, "manual:station:$index:0:${line.text.length}", line.translation)
            val source = Source(practice.id, index, expected)
            assertEquals(source, pending.single { it.source?.line == index }.source)
            assertEquals(source, saved.single { it.sense == expected.sense }.original)
        }
    }

    @Test
    fun folderEventsDescribeOnlyTheChangedMembership() = runBlocking {
        repository.receive(practice)
        val first = repository.collect(Source(practice.id, 0, usage))
        val second = repository.collect(Source(practice.id, 0, manual))
        repository.createFolder("ja", "여행", first)
        val folder = state().folders.single()
        assertEquals(setOf(first), folder.wordIds)
        repository.toggle(folder.id, second)
        assertEquals(setOf(first, second), state().folders.single().wordIds)
        repository.toggle(folder.id, first)
        assertEquals(setOf(second), state().folders.single().wordIds)
        repository.deleteFolder(folder.id)
        assertTrue(state().folders.isEmpty())
        val events = repository.pending().filter { it.kind != "collect" }
        assertEquals(4, events.size)
        assertEquals(folder, events.single { it.kind == "folder" }.folder)
        for ((kind, wordId) in listOf("addMember" to second, "removeMember" to first, "deleteFolder" to null)) {
            val change = events.single { it.kind == kind }
            assertEquals(folder.id, change.folderId)
            assertEquals(wordId, change.wordId)
            assertNull(change.folder)
        }
    }

    @Test
    fun contextsShareOneMemoryAcrossFoldersWithoutChangingCollectionDay() = runBlocking {
        repository.receive(practice)
        repository.receive(practice.copy(id = "return"))
        val source = Source(practice.id, 0, usage)
        val id = repository.collect(source)
        val first = state().words.single()
        repository.createFolder("ja", "출근", id)
        repository.createFolder("ja", "여행", id)
        repository.createFolder("ja", " 여행 ")
        assertTrue(runCatching { repository.createFolder("en", "Invalid", id) }.isFailure)
        repository.grade(id, 2)
        repository.grade(id, 4)
        repository.log(practice.id, "lookup", 0, source)
        repository.collect(source)
        assertEquals(id, repository.collect(source.copy(practiceId = "return")))
        val result = state()
        assertEquals(2, result.folders.size)
        assertTrue(result.folders.all { it.wordIds == setOf(id) })
        val word = result.words.single()
        assertEquals(2, word.sources.size)
        assertEquals(first.collectedAt, word.collectedAt)
        assertEquals(first.day, word.day)
        val grade = result.events.single()
        assertEquals("grade", grade.kind)
        assertEquals(2, grade.rating)
        assertEquals(Fsrs.grade(Memory(id), 2, grade.at), word.memory)
        assertEquals(word.memory, grade.memory)
        assertEquals("recognition", repository.pending().single { it.kind == "grade" }.direction)
        assertEquals(Fsrs.ALGORITHM, grade.algorithm)
        assertEquals(Fsrs.PARAMETERS, grade.parameters)
        assertEquals(2, repository.pending().count { it.kind == "collect" })
        repository.toggle(result.folders.first().id, id)
        repository.deleteFolder(result.folders.last().id)
        assertTrue(state().folders.single().wordIds.isEmpty())
        assertEquals(word, state().words.single())
        val english = repository.observe("en").first()
        assertTrue(english.words.isEmpty() && english.folders.isEmpty() && english.events.isEmpty())
    }

    @Test
    fun distinctSensesAndManualRangesRemainLinkedToOriginalText() = runBlocking {
        repository.receive(practice)
        val second = usage.copy(sense = "face", meaning = "마주 보다")
        val newLine = Line(true, "海に向かう。", "바다를 마주 봐.", listOf(second))
        repository.receive(practice.copy(id = "ocean", lines = listOf(newLine, practice.lines.last())))
        repository.collect(Source(practice.id, 0, usage))
        repository.collect(Source("ocean", 0, second))
        val source = Source(practice.id, 0, manual)
        val id = repository.collect(source)
        assertTrue(runCatching { repository.collect(source.copy(usage = manual.copy(surface = "海に"))) }.isFailure)
        val words = state().words
        assertEquals(3, words.size)
        assertEquals(source, words.single { it.id == id }.sources.single())
    }

    @Test
    fun overlappingChunkAndWordPersistAndReceiveSeparateGrades() = runBlocking {
        val word = Usage(0, 3, "急いで", "急ぐ", "hurry", "서두르다")
        val chunk = Usage(0, 5, "急いで来て", "急いで来て", "chunk:chunked:0:0:5", "서둘러 오다")
        val sample = practice.copy(
            id = "chunked",
            lines = listOf(Line(true, "急いで来て。", "서둘러 와.", listOf(word), chunks = listOf(chunk)), practice.lines.last()),
        )
        repository.receive(sample)
        val first = repository.collect(Source(sample.id, 0, word))
        val second = repository.collect(Source(sample.id, 0, chunk))
        assertTrue(first != second)
        repository.grade(first, 3)
        repository.grade(second, 2)
        val restored = StudyRepository(db).observe("ja").first()
        assertEquals(sample, restored.practices.single())
        assertEquals(3, restored.words.single { it.id == first }.memory?.rating)
        assertEquals(2, restored.words.single { it.id == second }.memory?.rating)
        val events = repository.pending()
        assertEquals(setOf(word, chunk), events.filter { it.kind == "collect" }.map { it.source!!.usage }.toSet())
        assertEquals(setOf(first, second), events.filter { it.kind == "grade" }.map { it.wordId }.toSet())
        assertEquals(events, Json.decodeFromString<List<Event>>(Json.encodeToString(events)))
    }

    @Test
    fun failedEnqueueRollsBackBothHistoryAndLocalState() = runBlocking {
        repository.receive(practice)
        db.openHelper.writableDatabase.execSQL(
            "CREATE TRIGGER reject BEFORE INSERT ON outbox BEGIN SELECT RAISE(ABORT, 'failed'); END",
        )
        val error = runCatching { repository.open(practice.id) }.exceptionOrNull()
        assertTrue(error.toString(), error is SQLiteException)
        assertTrue(state().events.isEmpty())
        assertTrue(state().progress.isEmpty())
        assertTrue(repository.pending().isEmpty())
    }

}
