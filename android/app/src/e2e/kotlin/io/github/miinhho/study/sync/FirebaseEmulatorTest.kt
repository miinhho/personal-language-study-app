package io.github.miinhho.study.sync

import android.app.Application
import androidx.room.Room
import com.google.firebase.FirebaseApp
import com.google.firebase.firestore.FirebaseFirestore
import com.google.firebase.firestore.Source as FirestoreSource
import io.github.miinhho.study.BuildConfig
import io.github.miinhho.study.data.StudyDatabase
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.ReviewPhase
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.expressions
import java.io.File
import java.util.UUID
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.tasks.await
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config
import org.robolectric.annotation.LooperMode

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
@LooperMode(LooperMode.Mode.INSTRUMENTATION_TEST)
class FirebaseEmulatorTest {
    @get:Rule val temp = TemporaryFolder()

    private val bulk = System.getenv("STUDY_BULK_TEST") == "1"
    private val live = System.getenv("STUDY_LIVE_FIXTURE") == "1"
    private var liveDatabase: File? = null

    @Test fun mismatchedDestinationCannotExchange() = runBlocking {
        check(BuildConfig.DEBUG) { "Requires the debug emulator configuration" }
        val context = RuntimeEnvironment.getApplication()
        val session = requireNotNull(FirebaseSession.create(context))
        try {
            for ((project, owner) in listOf("other-project" to "study-owner", "demo-study" to "other-owner")) {
                val db = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
                try {
                    val local = StudyRepository(db)
                    local.changeGeneration("en") { copy(daily = 0) }
                    val pending = local.pending()
                    assertTrue(local.bindSyncTarget(project, owner))
                    val error = runCatching { session.relay(local) }.exceptionOrNull()
                    assertTrue("Expected target mismatch, got $error", error is SyncTargetMismatch)
                    assertEquals(pending, local.pending())
                    assertEquals(0, local.queries.generationSettings().first().getValue("en").daily)
                } finally {
                    db.close()
                }
            }
        } finally {
            FirebaseApp.getInstance().delete()
        }
    }

    // Run the same CLI a user runs, always against a disposable database on loopback.
    private fun pc(vararg args: String): String = pcAt(liveDatabase ?: temp.root.resolve("pc.sqlite"), *args)

    private fun pcAt(database: File, vararg args: String): String {
        val backend = File("../../backend").canonicalFile
        val exe = if (File.separatorChar == '\\') "bin/study.exe" else "bin/study"
        val lexicon = (if (live) System.getenv("STUDY_LIVE_LEXICON") else null)
            ?: System.getenv("STUDY_TEST_LEXICON")?.takeIf { it.isNotBlank() }
        val lexiconArgs = if (lexicon != null) {
            arrayOf("-lexicon", File(lexicon).canonicalPath)
        } else emptyArray()
        val command = ProcessBuilder(
            backend.resolve(exe).absolutePath, "-db", database.absolutePath,
            "-project", "demo-study", "-owner", "study-owner", *lexiconArgs, *args,
        ).directory(backend).redirectErrorStream(true)
        command.environment()["FIRESTORE_EMULATOR_HOST"] = "127.0.0.1:8080"
        command.environment().remove("GOOGLE_APPLICATION_CREDENTIALS")
        command.environment().remove("STUDY_FCM")
        // A verbose sync can fill the process pipe before waitFor returns.
        val log = File.createTempFile("pc-", ".log", temp.root)
        command.redirectOutput(log)
        val process = command.start()
        try {
            check(process.waitFor(if (bulk || live) 150 else 20, TimeUnit.SECONDS)) { "PC sync timed out" }
            val output = log.readText()
            check(process.exitValue() == 0) { output }
            return output
        } finally {
            if (process.isAlive) process.destroyForcibly().waitFor()
            log.delete()
        }
    }

    private fun inputs(): List<String> {
        check(!bulk || !live) { "Select either bulk or live fixtures" }
        val file = when {
            live -> File(requireNotNull(System.getenv("STUDY_LIVE_FIXTURE_PATH")))
            bulk -> File("../../data/bulk45.jsonl")
            else -> return listOf("practice.json", "practice-ja.json", "practice-ja-v2.json").map { name ->
                val practice = Json.decodeFromString<Practice>(File("../../contracts/$name").readText())
                Json.encodeToString(practice.withTestId(UUID.randomUUID().toString()))
            }
        }
        return file.readLines().filter { it.isNotBlank() }.map { it.removePrefix("\uFEFF") }
    }

    private fun assertPcState(expected: Map<String, Int>, settings: Map<String, GenerationSettings> = emptyMap()) {
        val lines = pc("-check").lines()
        for ((lang, count) in expected) assertTrue(lines.toString(), "$lang unread: $count" in lines)
        for ((lang, policy) in settings) {
            val status = lines.single { it.startsWith("$lang daily/unread limit:") }
            assertTrue(status, " latest=${policy.daily}/${policy.unreadLimit} " in status)
        }
    }

    private fun selections(practices: List<Practice>): List<Source> {
        if (!live) return practices.flatMap { practice ->
            val all = practice.lines.flatMapIndexed { line, utterance ->
                utterance.expressions.map { Source(practice.id, line, it) }
            }
            if (bulk) all.take(1) else all
        }
        return listOf("en", "ja").flatMap { lang ->
            val sense = System.getenv("STUDY_LIVE_SENSE_${lang.uppercase()}")
            val all = practices.filter { it.lang == lang }
            val ordinary = all.asSequence().flatMap { practice ->
                practice.lines.asSequence().flatMapIndexed { index, line ->
                    line.uses.asSequence().map { Source(practice.id, index, it) }
                }
            }.toList()
            val chunks = all.flatMap { practice ->
                practice.lines.flatMapIndexed { index, line ->
                    line.chunks.map { Source(practice.id, index, it) }
                }
            }
            require(chunks.isNotEmpty()) { "No $lang phrase to collect in live fixture" }
            val chosen = ordinary.firstOrNull { sense == null || it.usage.sense == sense }
                ?: error("No matching $lang sense in fixture: $sense")
            val overlap = chunks.firstNotNullOfOrNull { chunk ->
                ordinary.firstOrNull { word ->
                    word.practiceId == chunk.practiceId && word.line == chunk.line &&
                        word.usage.start < chunk.usage.end && chunk.usage.start < word.usage.end
                }?.let { listOf(it, chunk) }
            }
            if (overlap == null) println("$lang: no overlapping dictionary/chunk sample in live fixture")
            ((overlap ?: chunks.take(1)) + chosen).distinct()
        }
    }

    // Preserve earlier learning history when a follow-up run supplies a base DB.
    private fun prepareLiveDatabase(base: String?) {
        val directory = File(requireNotNull(System.getenv("STUDY_LIVE_RETURN_DIR")) {
            "Live tests require STUDY_LIVE_RETURN_DIR"
        }).canonicalFile
        check(directory.isDirectory || directory.mkdirs()) { "Cannot create $directory" }
        val target = directory.resolve("study.sqlite")
        check(!File("${target.path}-wal").exists() && !File("${target.path}-shm").exists()) {
            "Existing SQLite sidecars in $directory"
        }
        if (base == null) {
            check(target.createNewFile()) { "Refusing to overwrite $target" }
        } else {
            // The base already contains the follow-up practices and prior learning
            // history. Snapshot it so this run cannot modify the original.
            check(!target.exists()) { "Refusing to overwrite $target" }
            pcAt(File(base).canonicalFile, "-backup", target.absolutePath)
        }
        liveDatabase = target
    }

    private suspend fun read(path: String) = FirebaseFirestore.getInstance()
        .document("users/study-owner/$path").get(FirestoreSource.SERVER).await()

    private suspend fun restoreOnFreshInstall(session: FirebaseSession, original: StudyRepository) {
        val context = RuntimeEnvironment.getApplication()
        val fresh = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        try {
            val device = StudyRepository(fresh)
            val relay = session.relay(device)
            // Previously acknowledged practices aren't returned by ordinary sync.
            assertTrue(exchange(device, relay))
            assertTrue(device.queries.practices("en").first().isEmpty())
            assertTrue(device.requestRestore())
            val id = requireNotNull(device.restoreRequest()).id
            assertEquals(RestoreResult.WAITING, restore(device, relay.restores, temp.root))
            pc("-sync")
            assertEquals(RestoreResult.COMPLETE, restore(device, relay.restores, temp.root))
            assertEquals("done", read("restores/$id").getString("status"))
            assertEquals("finished", device.restoreRequest()?.status)
            assertTrue(device.pending().isEmpty())
            val before = original.queries
            val after = device.queries
            for (lang in listOf("en", "ja")) {
                assertEquals(before.practices(lang).first().toSet(), after.practices(lang).first().toSet())
                assertEquals(before.progress(lang).first(), after.progress(lang).first())
                assertEquals(before.words(lang).first().toSet(), after.words(lang).first().toSet())
                assertEquals(before.folders(lang).first(), after.folders(lang).first())
                assertEquals(before.events(lang).first(), after.events(lang).first())
            }
            assertEquals(before.generationSettings().first(), after.generationSettings().first())
            assertFalse(device.requestRestore())
            // A new install starts its own ordered event stream. No historical events are resent.
            val word = after.words("ja").first().first { it.memory?.rating == 3 }
            val learning = requireNotNull(word.memory)
            assertEquals(ReviewPhase.LEARNING_2, learning.phase)
            device.grade(word.id, 3, learning)
            assertEquals(ReviewPhase.REVIEW, after.wordById("ja", word.id).first()?.memory?.phase)
            assertEquals(1L, device.pending().single().sequence)
            device.changeGeneration("en") { copy(daily = 2) }
            assertTrue(exchange(device, relay))
            pc("-sync")
            assertFalse(device.pending().isEmpty())
            assertTrue(exchange(device, relay))
            assertTrue(device.pending().isEmpty())
        } finally {
            fresh.close()
        }
    }

    @Test
    fun exchangeWithAndroidSdk() = runBlocking {
        check(BuildConfig.DEBUG) { "Requires the debug emulator configuration" }
        val lines = inputs()
        val practices = lines.map { Json.decodeFromString<Practice>(it) }
        check(practices.map { it.id }.distinct().size == practices.size) { "Duplicate practice ID" }
        val counts = practices.groupingBy { it.lang }.eachCount()
        check(counts.keys == setOf("en", "ja")) { "Expected English and Japanese practices" }
        if (bulk) check(counts.values.all { it > PAGE_SIZE })
        val sources = selections(practices)
        val base = if (live) System.getenv("STUDY_LIVE_BASE_DB") else null
        if (live) prepareLiveDatabase(base)
        val context = RuntimeEnvironment.getApplication()
        val session = requireNotNull(FirebaseSession.create(context))
        val db = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        try {
            withTimeout(if (bulk || live) 600_000L else 60_000L) {
                if (base == null) {
                    for ((index, line) in lines.withIndex()) {
                        val input = temp.newFile("$index.json")
                        input.writeText(line)
                        pc("-import", input.absolutePath)
                    }
                }
                pc("-sync")
                assertPcState(counts)
                val local = StudyRepository(db)
                val relay = session.relay(local)
                val first = relay.practices("").first { envelope -> practices.any { it.id == envelope.id } }
                assertFalse(relay.acknowledge(first.copy(payload = "{}")))
                assertEquals(false, read("practices/${first.id}").getBoolean("acked"))
                assertTrue(exchange(local, relay))
                assertTrue(relay.acknowledge(first))
                val stored = counts.keys.flatMap { local.queries.practices(it).first() }.associateBy { it.id }
                for (practice in practices) {
                    assertEquals(practice, stored[practice.id])
                    assertEquals(true, read("practices/${practice.id}").getBoolean("acked"))
                    local.open(practice.id)
                }
                local.setCompleted(first.id, true)
                val rating = if (live) 2 else 3
                val graded = mutableSetOf<String>()
                for (source in sources) {
                    val word = local.collect(source)
                    if (graded.add(word)) local.grade(word, rating)
                    val words = local.queries.words(stored.getValue(source.practiceId).lang).first()
                    assertTrue(words.any { it.id == word && source in it.sources && it.memory?.rating == rating })
                }
                val unique = sources.map { source ->
                    Triple(stored.getValue(source.practiceId).lang, source.usage.lemma, source.usage.sense)
                }.toSet()
                assertEquals(unique.size, graded.size)

                val member = local.queries.words("en").first().first().id
                local.createFolder("en", "출근길")
                val folder = local.queries.folders("en").first().single()
                local.toggle(folder.id, member)
                local.toggle(folder.id, member)
                local.deleteFolder(folder.id)

                local.changeGeneration("en") { copy(daily = 0, unreadLimit = 9) }
                local.changeGeneration("ja") { copy(daily = 4, unreadLimit = 15) }
                assertTrue(exchange(local, relay))
                val expected = practices.size + sources.size + graded.size + 4 + 2 + 1
                val events = local.pending(limit = expected + 1)
                assertEquals(expected, events.size)
                val completed = events.single { it.kind == "completion" }
                assertEquals(first.id, completed.practiceId)
                assertEquals(completed.at, completed.progress?.completedAt)
                assertEquals(sources.toSet(), events.filter { it.kind == "collect" }.map { it.source }.toSet())
                assertEquals(folder, events.single { it.kind == "folder" }.folder)
                for (kind in listOf("addMember", "removeMember")) {
                    val event = events.single { it.kind == kind }
                    assertEquals(folder.id, event.folderId)
                    assertEquals(member, event.wordId)
                }
                assertEquals(folder.id, events.single { it.kind == "deleteFolder" }.folderId)
                val policies = events.filter { it.kind == "generation" }.associate { it.lang to it.generation }
                val expectedPolicies = mapOf("en" to GenerationSettings(0, 9), "ja" to GenerationSettings(4, 15))
                assertEquals(expectedPolicies, policies)
                assertEquals(setOf("en", "ja"), events.filter { it.kind == "grade" && it.rating == rating }.map { it.lang }.toSet())
                if (bulk) {
                    assertTrue(unique.size < practices.size)
                    assertTrue(exchange(local, relay))
                    assertEquals(events, local.pending(limit = expected + 1))
                }
                for (event in events) {
                    val doc = read("events/${event.id}")
                    assertEquals(false, doc.getBoolean("acked"))
                    assertEquals(event, Json.decodeFromString<Event>(requireNotNull(doc.getString("payload"))))
                }
                pc("-sync")
                pc("-sync")
                val allOpened = counts.mapValues { 0 }
                assertPcState(allOpened, expectedPolicies)
                assertTrue(exchange(local, relay))
                assertTrue(local.pending().isEmpty())

                if (!live) {
                    local.bookmark(first.id)
                    local.createFolder("en", "복원 확인", member)
                    assertTrue(exchange(local, relay))
                    pc("-sync")
                    assertTrue(exchange(local, relay))
                    assertTrue(local.pending().isEmpty())
                    restoreOnFreshInstall(session, local)
                }

                // Leave both languages enabled for the next round with this DB.
                if (live) {
                    local.changeGeneration("en") { copy(daily = 3) }
                    assertTrue(exchange(local, relay))
                    assertEquals(3, local.pending().single().generation?.daily)
                    pc("-sync")
                    assertPcState(allOpened, expectedPolicies + ("en" to GenerationSettings(3, 9)))
                    assertTrue(exchange(local, relay))
                    assertTrue(local.pending().isEmpty())
                }
            }
        } finally {
            db.close()
            FirebaseFirestore.getInstance().terminate().await()
            FirebaseApp.getInstance().delete()
        }
    }
}
