package io.github.miinhho.study.data

import android.app.Application
import android.database.sqlite.SQLiteException
import androidx.room.Room
import io.github.miinhho.study.expression.CollectionAction
import io.github.miinhho.study.expression.ExpressionSelection
import io.github.miinhho.study.expression.wholeLine
import io.github.miinhho.study.model.Fsrs
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.ReviewPhase
import io.github.miinhho.study.model.ReviewScheduler
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.learnerExample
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

    private val queries get() = repository.queries

    private suspend fun progress() = requireNotNull(queries.progressForPractice("ja", practice.id).first())

    @Test
    fun listLabelsKeepTheOriginalOccurrenceAndLimitFolderRowsByIdentity() = runBlocking {
        val dao = db.study()
        dao.insert(PracticeRow("first", "ja", 1, "{}"))
        dao.insert(PracticeRow("next", "ja", 2, "{}"))
        dao.insert(WordRow("a", "ja", usage.lemma, usage.sense, usage.meaning, 10, "2026-12-25"))
        dao.insert(WordRow("b", "ja", usage.lemma, "another", "다른 뜻", 20, "2026-12-26"))
        dao.addSource(SourceRow("a", "first", 1, usage))
        dao.addSource(SourceRow("a", "next", 0, usage.copy(surface = "向かった")))
        dao.create(FolderRow("f", "ja", "회화"))
        dao.insert(MembershipRow("f", "a"))
        val all = queries.wordLabels("ja").first()
        assertEquals(listOf("b", "a"), all.map { it.id })
        assertNull(all.first().original)
        assertEquals(usage, all.last().original)
        assertEquals(listOf(all.last()), queries.wordLabels("ja", "f").first())
        assertEquals(listOf("a"), queries.wordSummaries("ja", "f").first().map { it.id })
        assertTrue(queries.wordLabels("en", "f").first().isEmpty())
        dao.remove("f", "a")
        assertTrue(queries.wordLabels("ja", "f").first().isEmpty())
    }

    @Test
    fun chatAndSettingsCanOpenWithoutReadingOtherDialoguesOrHistory() = runBlocking {
        repository.receive(practice)
        repository.open(practice.id)
        // The catalog and history cannot be decoded. The selected dialogue and
        // unread counts should still work because neither consumes those payloads.
        db.study().insert(PracticeRow("damaged", "ja", 20, "{"))
        db.study().insert(EventRow("damaged", "ja", "open", 20, "{"))
        assertEquals(practice, queries.practice("ja", practice.id).first())
        assertNotNull(queries.progressForPractice("ja", practice.id).first()?.firstAt)
        assertNull(queries.practice("en", practice.id).first())
        assertNull(queries.progressForPractice("en", practice.id).first())
        assertEquals(mapOf("ja" to 1), queries.unreadCounts().first())
        assertEquals(emptyMap<String, GenerationSettings>(), queries.generationSettings().first())
    }

    @Test
    fun selectedProgressIgnoresOtherDialoguesAndResumesAtThePersistedPosition() = runBlocking {
        repository.receive(practice)
        repository.receive(practice.copy(id = "other"))
        val positions = repository.queries.progressForPractice("ja", practice.id)
        val updates = positions.produceIn(this)
        try {
            assertNull(withTimeout(10_000) { updates.receive() })
            repository.open("other")
            repository.position(practice.id, 0, 2)
            assertEquals(2, withTimeout(10_000) { updates.receive() }?.offset)
        } finally {
            updates.cancel()
        }
        repository.position(practice.id, 1, 0)
        assertEquals(1, positions.first()?.line)
    }

    @Test
    fun wordLookupsAndBookSummaryTrackTheSameCollectionAndReviewSchedule() = runBlocking {
        repository.receive(practice)
        val source = Source(practice.id, 0, usage)
        val selection = queries.word("ja", source)
        assertNull(selection.first())
        val id = repository.collect(source)
        val word = requireNotNull(selection.first())
        assertEquals(source, word.original)
        assertEquals(word, queries.wordById("ja", id).first())
        assertNull(queries.wordById("en", id).first())
        assertNull(queries.word("ja", source.copy(usage = usage.copy(sense = "different"))).first())
        assertEquals(WordSummary(id, word.day, word.collectedAt), queries.wordSummaries("ja").first().single())
        repository.grade(id, 3)
        val graded = requireNotNull(selection.first()?.memory)
        assertTrue(graded.due > word.collectedAt)
        assertEquals(graded.due, queries.wordSummaries("ja").first().single().reviewAt)
    }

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
        val word = StudyRepository(db).queries.words("ja").first().single()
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
    fun resubscribingReusesDecodedRowsAndIncludesOfflineArrivalsOnlyInTheirLanguage() = runBlocking {
        repository.receive(practice)
        repository.open(practice.id)
        val catalog = queries.practices("ja").first()
        val history = queries.events("ja").first()
        repository.receive(practice.copy(id = "english", lang = "en"))
        repository.open("english")
        assertSame(catalog, queries.practices("ja").first())
        assertSame(history, queries.events("ja").first())
        assertEquals("english", queries.practices("en").first().single().id)
        assertEquals("english", queries.events("en").first().single().practiceId)

        repository.receive(practice.copy(id = "late", createdAt = 1))
        repository.open("late")
        val resumed = queries.practices("ja").first()
        assertEquals(listOf("station", "late"), resumed.map { it.id })
        assertSame(catalog.single(), resumed.first())
        assertSame(history.single(), queries.events("ja").first().last())
    }

    @Test
    fun liveSnapshotsIncludeLateAndTiedArrivalsWithoutDecodingPastRows() = runBlocking {
        val catalog = queries.practices("ja").produceIn(this)
        val history = queries.events("ja").produceIn(this)
        try {
            withTimeout(10_000L) {
                assertTrue(catalog.receive().isEmpty())
                assertTrue(history.receive().isEmpty())
                repository.receive(practice)
                repository.open(practice.id)
                val initialPractice = catalog.receive().single()
                val initialHistory = history.receive()
                val opening = initialHistory.single()
                repository.position(practice.id, 0, 2)
                assertEquals(2, progress().offset)
                assertSame(initialHistory, queries.events("ja").first())
                repository.receive(practice.copy(id = "late", createdAt = 1))
                repository.receive(practice.copy(id = "tie"))
                for (event in listOf(
                    opening.copy(id = "older", at = opening.at - 1),
                    opening.copy(id = "english", lang = "en"),
                    opening.copy(id = "tied"),
                )) {
                    db.study().insert(EventRow(event.id, event.lang, event.kind, event.at, Json.encodeToString(event)))
                }
                val updatedCatalog = catalog.receiveAsFlow().first { it.size == 3 }
                val updatedHistory = history.receiveAsFlow().first { it.size == 3 }
                assertEquals(listOf("tie", "station", "late"), updatedCatalog.map { it.id })
                assertEquals(listOf("tied", opening.id, "older"), updatedHistory.map { it.id })
                assertSame(initialPractice, updatedCatalog[1])
                assertSame(opening, updatedHistory[1])
                assertEquals(listOf(opening), initialHistory)
                val restarted = StudyRepository(db).queries
                assertEquals(updatedHistory, restarted.events("ja").first())
                assertEquals(updatedCatalog, restarted.practices("ja").first())
            }
        } finally {
            catalog.cancel()
            history.cancel()
        }
    }

    @Test
    fun contractPracticesRoundTripThroughRoomAndQueueStudyEvents() = runBlocking {
        for (name in listOf("practice.json", "practice-ja.json")) {
            val input = Json.decodeFromString<Practice>(File("../../contracts/$name").readText())
            repository.receive(input)
            val stored = requireNotNull(queries.practice(input.lang, input.id).first())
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
                listOf("open", "bookmark", "play", "repeat", "position", "lookup", "collect", "folder", "grade").sorted(),
                events.map { it.kind }.sorted(),
            )
            assertTrue(events.all { it.lang == input.lang })
            events.forEach { repository.acknowledge(it.id) }
            assertTrue(repository.pending().isEmpty())
        }
    }

    @Test
    fun openingIsIndependentOfDownloadBookmarkAndPlayback() = runBlocking {
        repository.receive(practice)
        repository.receive(practice)
        assertTrue(runCatching { repository.receive(practice.copy(title = "변경")) }.isFailure)
        assertEquals(listOf(practice), queries.practices("ja").first())
        repository.bookmark(practice.id)
        assertNull(progress().firstAt)
        repository.open(practice.id)
        val first = progress()
        assertNotNull(first.savedAt)
        assertNotNull(first.firstAt)
        repository.log(practice.id, "play", 1)
        repository.log(practice.id, "repeat", 1)
        repository.position(practice.id, 1, 2)
        repository.open(practice.id)
        val reopened = progress()
        assertEquals(listOf("open", "open"), queries.events("ja").first().map { it.kind })
        assertEquals(first.firstAt, reopened.firstAt)
        assertEquals(1, reopened.line)
        assertEquals(2, reopened.offset)
        repository.open(practice.id, 0)
        repository.bookmark(practice.id)
        val linked = progress()
        assertNull(linked.savedAt)
        assertEquals(0, linked.offset)
        assertEquals(0, linked.line)
        assertEquals(2, repository.pending().count { it.kind == "play" || it.kind == "repeat" })
    }

    @Test
    fun finishedLinesPersistWhenTheCursorStaysStill() = runBlocking {
        repository.receive(practice)
        repository.open(practice.id)
        repository.position(practice.id, 0, 0, setOf(1))
        repository.position(practice.id, 0, 0)
        assertEquals(setOf(1), progress().finishedLines)
        repository.setCompleted(practice.id, true)
        repository.setCompleted(practice.id, true)
        repository.position(practice.id, 0, 0, emptySet())
        assertTrue(progress().finishedLines.isEmpty())
        assertEquals(listOf("completion", "open"), repository.pending().map { it.kind }.sorted())
    }

    @Test
    fun explicitPlanResendStillEnqueuesAnEventWithNoFieldsChanged() = runBlocking {
        val plan = GenerationSettings(daily = 5)
        repeat(2) { repository.changeGeneration("ja", sendUnchanged = true) { plan } }
        repository.changeGeneration("ja", sendUnchanged = true) { plan.copy(unreadLimit = 10) }
        assertEquals(3, repository.pending().size)
    }

    @Test
    fun heardLinesSurviveReopeningWithoutChangingTheSyncPayload() = runBlocking {
        repository.receive(practice)
        repository.open(practice.id)
        repository.position(practice.id, 1, practice.lines.last().text.length, setOf(1))
        repository.log(practice.id, "play", 0)
        repository.bookmark(practice.id)
        repository.open(practice.id)
        assertEquals(setOf(1), progress().finishedLines)
        assertTrue(repository.pending().all { it.progress?.finishedLines.orEmpty().isEmpty() })
        repository.position(practice.id, 0, 0, emptySet())
        assertTrue(progress().finishedLines.isEmpty())
    }

    @Test
    fun explicitCompletionIsIdempotentAndIndependentOfReadPositionAndBookmarks() = runBlocking {
        repository.receive(practice)
        repository.bookmark(practice.id)
        assertTrue(runCatching { repository.setCompleted(practice.id, true) }.isFailure)
        repository.open(practice.id)
        repository.position(practice.id, 1, 2)
        val before = progress()
        assertNull(before.completedAt)

        repeat(2) { repository.setCompleted(practice.id, true) }
        val completion = repository.pending().single { it.kind == "completion" }
        assertEquals(before.copy(completedAt = completion.at), progress())
        repository.open(practice.id)
        repository.log(practice.id, "repeat", 0)
        val reopened = progress()
        assertEquals(completion.at, reopened.completedAt)
        assertEquals(before.firstAt, reopened.firstAt)
        assertEquals(before.savedAt, reopened.savedAt)
        assertEquals(0, reopened.line)

        repeat(2) { repository.setCompleted(practice.id, false) }
        val pending = repository.pending().filter { it.kind == "completion" }
        assertEquals(2, pending.size)
        assertEquals(reopened.copy(completedAt = null), progress())
        assertEquals(progress(), pending.single { it.id != completion.id }.progress)
        assertEquals(0, queries.unreadCounts().first().getOrDefault("ja", 0))
    }

    @Test
    fun failedCompletionEnqueuePreservesThePreviousState() = runBlocking {
        repository.receive(practice)
        repository.open(practice.id)
        val before = progress()
        db.openHelper.writableDatabase.execSQL(
            "CREATE TRIGGER reject BEFORE INSERT ON outbox BEGIN SELECT RAISE(ABORT, 'failed'); END",
        )
        assertTrue(runCatching { repository.setCompleted(practice.id, true) }.exceptionOrNull() is SQLiteException)
        assertEquals(before, progress())
        assertEquals("open", repository.pending().single().kind)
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
        assertEquals(repeated, progress())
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
        val saved = queries.words("ja").first()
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
        repository.createFolder("ja", " 여행 ", first)
        val folder = queries.folders("ja").first().single()
        assertEquals(setOf(first), folder.wordIds)
        repository.toggle(folder.id, second)
        assertEquals(setOf(first, second), queries.folders("ja").first().single().wordIds)
        repository.toggle(folder.id, first)
        assertEquals(setOf(second), queries.folders("ja").first().single().wordIds)
        repository.deleteFolder(folder.id)
        repository.deleteFolder(folder.id)
        repository.toggle(folder.id, first)
        assertTrue(queries.folders("ja").first().isEmpty())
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
    fun earlyRepetitionRequiresTheDisplayedStepAndCannotReplayAStaleAnswer() = runBlocking {
        repository.receive(practice)
        val id = repository.collect(Source(practice.id, 0, usage))
        repository.createFolder("ja", "여행", id)
        val folder = queries.folders("ja").first().single().id
        suspend fun current() = requireNotNull(queries.wordById("ja", id).first()?.memory)

        val fresh = current()
        repository.grade(id, 1, fresh)
        val again = current()
        assertEquals(ReviewPhase.LEARNING_1, again.phase)
        repository.grade(id, 4, fresh)
        repository.grade(id, 4)
        assertEquals(again, current())

        repository.grade(id, 3, again)
        val next = current()
        assertEquals(ReviewPhase.LEARNING_2, next.phase)
        val summary = queries.reviewSchedule("ja").first().single()
        assertEquals(next.phase, summary.phase)
        assertEquals(next.lastReview, summary.lastReview)
        assertEquals(summary, queries.wordSummaries("ja", folder).first().single())
        repository.grade(id, 3, next)
        val review = current()
        assertEquals(ReviewPhase.REVIEW, review.phase)
        repository.grade(id, 1, review)
        assertEquals(review, current())
        val grades = repository.pending().filter { it.kind == "grade" }.sortedBy { it.sequence }
        assertEquals(listOf(again, next, review), grades.map { it.memory })
        assertTrue(grades.zipWithNext().all { (before, after) -> before.at < after.at })
    }

    @Test
    fun inflectionsAddExamplesButDistinctSensesHaveSeparateCards() = runBlocking {
        suspend fun save(id: String, surface: String, sense: String, meaning: String, base: String?): String {
            val use = Usage(0, surface.length, surface, "かける", sense, meaning, base)
            val line = Line(true, "$surface。", "$meaning.", listOf(use))
            repository.receive(practice.copy(id = id, lines = listOf(line, practice.lines.last())))
            return repository.collect(Source(id, 0, use))
        }

        val call = save("a", "かけた", "phone", "걸었다", null)
        repository.grade(call, 3)
        val original = queries.words("ja").first().single()
        assertEquals(call, save("b", "かけます", "phone", "겁니다", "걸다"))
        val glasses = save("c", "かけた", "glasses", "썼다", "쓰다")
        assertTrue(glasses != call)
        val saved = queries.words("ja").first().associateBy { it.id }
        assertEquals(2, saved.size)
        val updated = saved.getValue(call)
        assertEquals(original, updated.copy(sources = original.sources))
        assertEquals(listOf("かけた", "かけます"), updated.sources.map { it.usage.surface })
        val label = queries.wordLabels("ja").first().single { it.id == call }
        assertNull(label.original?.baseMeaning)
        assertEquals("걸다", label.baseMeaning)
        assertEquals(label, queries.searchEntries("ja").first().single { it.label.id == call }.label)
        assertNull(saved.getValue(glasses).memory?.lastReview)
    }

    @Test
    fun contextsShareOneMemoryAcrossFoldersWithoutChangingCollectionDay() = runBlocking {
        repository.receive(practice)
        repository.receive(practice.copy(id = "return"))
        val source = Source(practice.id, 0, usage)
        val (id, result) = repository.collectWithResult(source)
        assertEquals(StudyRepository.CollectionResult.NEW_WORD, result)
        val first = queries.words("ja").first().single()
        repository.createFolder("ja", "출근", id)
        repository.createFolder("ja", "여행", id)
        repository.createFolder("ja", " 여행 ")
        assertTrue(runCatching { repository.createFolder("en", "Invalid", id) }.isFailure)
        repository.grade(id, 2)
        repository.grade(id, 4)
        repository.log(practice.id, "lookup", 0, source)
        assertEquals(id to StudyRepository.CollectionResult.DUPLICATE, repository.collectWithResult(source))
        assertEquals(id to StudyRepository.CollectionResult.NEW_EXAMPLE, repository.collectWithResult(source.copy(practiceId = "return")))
        val folders = queries.folders("ja").first()
        assertEquals(2, folders.size)
        assertTrue(folders.all { it.wordIds == setOf(id) })
        val word = queries.words("ja").first().single()
        assertEquals(2, word.sources.size)
        assertEquals(first.collectedAt, word.collectedAt)
        assertEquals(first.day, word.day)
        val grade = queries.events("ja").first().single()
        assertEquals("grade", grade.kind)
        assertEquals(2, grade.rating)
        assertEquals(ReviewScheduler.grade(Memory(id), 2, grade.at), word.memory)
        assertEquals(word.memory, grade.memory)
        assertEquals("recognition", repository.pending().single { it.kind == "grade" }.direction)
        assertEquals(Fsrs.ALGORITHM, grade.algorithm)
        assertEquals(Fsrs.PARAMETERS, grade.parameters)
        assertEquals(2, repository.pending().count { it.kind == "collect" })
        repository.toggle(folders.first().id, id)
        repository.deleteFolder(folders.last().id)
        assertTrue(queries.folders("ja").first().single().wordIds.isEmpty())
        assertEquals(word, queries.words("ja").first().single())
        assertTrue(queries.words("en").first().isEmpty())
        assertTrue(queries.folders("en").first().isEmpty())
        assertTrue(queries.events("en").first().isEmpty())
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
        val words = queries.words("ja").first()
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
        val restored = StudyRepository(db).queries
        assertEquals(sample, restored.practices("ja").first().single())
        val words = restored.words("ja").first()
        assertEquals(3, words.single { it.id == first }.memory?.rating)
        assertEquals(2, words.single { it.id == second }.memory?.rating)
        val events = repository.pending()
        assertEquals(setOf(word, chunk), events.filter { it.kind == "collect" }.map { it.source!!.usage }.toSet())
        assertEquals(setOf(first, second), events.filter { it.kind == "grade" }.map { it.wordId }.toSet())
        assertEquals(events, Json.decodeFromString<List<Event>>(Json.encodeToString(events)))
    }

    @Test
    fun repeatedPhrasesKeepOneCardAndEachOriginalRangeAcrossLookupAndSync() = runBlocking {
        fun turn(index: Int, mine: Boolean, meaning: String) = Line(
            mine, "大丈夫", meaning, emptyList(),
            chunks = listOf(Usage(0, 3, "大丈夫", "大丈夫", "chunk:station:$index:0:3", meaning)),
        )
        val dialogue = practice.copy(
            lines = listOf(
                turn(0, false, "괜찮아"), turn(1, true, "괜찮아"), turn(2, false, "사양할게"), practice.lines.first(),
            ),
        )
        repository.receive(dialogue)
        fun phrase(index: Int) = Source(dialogue.id, index, dialogue.lines[index].chunks.single())
        suspend fun action(index: Int) = ExpressionSelection(phrase(index)).targets { queries.word("ja", it) }.first().action
        val first = phrase(0)
        val second = phrase(1)
        val id = repository.collect(first)
        repository.grade(id, 3)
        assertEquals(CollectionAction.Open, action(0))
        assertEquals(CollectionAction.AddExample, action(1))
        assertEquals(CollectionAction.Save, action(2))
        assertEquals(id, repository.collect(second))
        assertEquals(id, repository.collect(second))
        assertEquals(CollectionAction.Open, action(1))
        val saved = StudyRepository(db).queries.words("ja").first().single()
        assertEquals(listOf(first, second), saved.sources)
        assertEquals(3, saved.memory?.rating)
        val progress = mapOf(dialogue.id to Progress(dialogue.id, firstAt = 1L))
        assertEquals(second, learnerExample("ja", listOf(dialogue), progress, saved, listOf(first)))
        val events = repository.pending().filter { it.kind == "collect" }
        assertEquals(2, events.size)
        assertEquals(setOf(first, second), events.map { it.source }.toSet())
        assertTrue(events.all { it.wordId == id && it.memory?.wordId == id })
        assertTrue(repository.collect(phrase(2)) != id)

        // An explicit sentence selection has a different purpose from its chunk.
        val manualId = repository.collect(dialogue.wholeLine(0))
        assertTrue(manualId != id)
        assertEquals(manualId, repository.collect(dialogue.wholeLine(1)))
        assertTrue(repository.collect(dialogue.wholeLine(2)) != manualId)
        val another = dialogue.copy(id = "station2", lines = dialogue.lines.map { it.copy(chunks = emptyList()) })
        repository.receive(another)
        assertTrue(repository.collect(another.wholeLine(0)) != manualId)
    }

    @Test
    fun previouslySeparateCardsKeepTheirOwnMemoryAndNewOccurrencesUseTheFirstCard() = runBlocking {
        val dialogue = practice.copy(lines = listOf(practice.lines.first()) + List(3) { practice.lines.last() })
        repository.receive(dialogue)
        val first = repository.collect(dialogue.wholeLine(2))
        val other = dialogue.wholeLine(1)
        val u = other.usage
        db.study().insert(WordRow("legacy", "ja", u.lemma, u.sense, u.meaning, 10, "2026-12-25"))
        db.study().addSource(SourceRow("legacy", dialogue.id, other.line, u))
        db.study().save(MemoryRow(Memory("legacy")))
        repository.grade("legacy", 2)
        assertEquals("legacy", repository.collect(other))
        assertEquals(2, queries.word("ja", other).first()?.memory?.rating)
        assertEquals(first, repository.collect(dialogue.wholeLine(3)))
        assertEquals(2, queries.reviewSchedule("ja").first().size)
    }

    @Test
    fun failedEnqueueRollsBackBothHistoryAndLocalState() = runBlocking {
        repository.receive(practice)
        db.openHelper.writableDatabase.execSQL(
            "CREATE TRIGGER reject BEFORE INSERT ON outbox BEGIN SELECT RAISE(ABORT, 'failed'); END",
        )
        val error = runCatching { repository.open(practice.id) }.exceptionOrNull()
        assertTrue(error.toString(), error is SQLiteException)
        assertTrue(queries.events("ja").first().isEmpty())
        assertTrue(queries.progress("ja").first().isEmpty())
        assertTrue(repository.pending().isEmpty())
    }

    @Test
    fun failedFirstKanjiEnqueueKeepsRestoreAndAllowsALegacyWrite() = runBlocking {
        repository.receive(practice)
        assertTrue(repository.requestRestore())
        val request = requireNotNull(repository.restoreRequest())
        db.openHelper.writableDatabase.execSQL(
            "CREATE TRIGGER reject BEFORE INSERT ON batch_changes BEGIN SELECT RAISE(ABORT, 'failed'); END",
        )
        val error = runCatching {
            repository.collectKanji(Source(practice.id, 0, usage), "向", "향하다")
        }.exceptionOrNull()
        assertTrue(error.toString(), error is SQLiteException)

        val reopened = StudyRepository(db)
        assertEquals(request, reopened.restoreRequest())
        assertTrue(reopened.queries.events("ja").first().isEmpty())
        assertTrue(reopened.queries.kanjiSchedule().first().isEmpty())
        reopened.open(practice.id)
        assertEquals(1L, reopened.pending().single().sequence)
        assertEquals("cancelled", reopened.restoreRequest()?.status)
    }
}
