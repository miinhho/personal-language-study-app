package io.github.miinhho.study.sync

import android.app.Application
import androidx.room.Room
import com.google.firebase.FirebaseApp
import com.google.firebase.firestore.FirebaseFirestore
import io.github.miinhho.study.BuildConfig
import io.github.miinhho.study.data.StudyDatabase
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.expressions
import java.io.File
import java.net.HttpURLConnection
import java.net.URL
import java.util.UUID
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.tasks.await
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.Json
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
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

    private val usePc = System.getenv("STUDY_PC_TEST") == "1"
    private val bulk = System.getenv("STUDY_BULK_TEST") == "1"
    private val live = System.getenv("STUDY_LIVE_FIXTURE") == "1"
    private var liveDatabase: File? = null

    @Test fun mismatchedDestinationCannotExchange() = runBlocking {
        assumeTrue(BuildConfig.DEBUG && System.getenv("STUDY_SDK_TEST") == "1")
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
                    assertEquals(0, local.observe("en").first().generation("en").daily)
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
        val lexicon = System.getenv("STUDY_TEST_LEXICON")?.takeIf { it.isNotBlank() }
        val lexiconArgs = if (lexicon != null && "-lexicon" !in args) {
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

    private fun inputs(): List<Practice> {
        if (bulk) {
            check(usePc) { "Bulk mode requires STUDY_PC_TEST=1" }
            val records = File("../../data/bulk45.jsonl").readLines().map { Json.decodeFromString<Practice>(it) }
            check(records.map { it.id }.distinct().size == records.size)
            check(listOf("en", "ja").all { lang -> records.count { it.lang == lang } > PAGE_SIZE })
            return records
        }
        val files = if (usePc) pcPracticeFiles() else {
            listOf(File("../../contracts/practice.json"), File("../../contracts/practice-ja.json"))
        }
        return files.map { file ->
            Json.decodeFromString<Practice>(file.readText()).withTestId(UUID.randomUUID().toString())
        }
    }

    private fun assertStock(expected: Map<String, Int>) {
        val lines = pc("-check").lines()
        for ((lang, count) in expected) assertTrue(lines.toString(), "$lang unread: $count" in lines)
    }

    // Explicitly opt in to a fresh PC database. Follow-up runs can use a different
    // fixture and return directory without overwriting the first run's history.
    private suspend fun exchangeLiveDialogues() {
        check(usePc) { "Live fixtures require STUDY_PC_TEST=1" }
        check(BuildConfig.DEBUG) { "Live fixtures require a debug build" }
        val fixture = File(requireNotNull(System.getenv("STUDY_LIVE_FIXTURE_PATH")) {
            "Live tests require STUDY_LIVE_FIXTURE_PATH"
        })
        val lines = fixture.readLines(Charsets.UTF_8).filter { it.isNotBlank() }
            .mapIndexed { index, line -> if (index == 0) line.removePrefix("\uFEFF") else line }
        val practices = lines.map { Json.decodeFromString<Practice>(it) }
        check(practices.map { it.id }.distinct().size == practices.size) { "Duplicate practice ID" }
        val counts = practices.groupingBy { it.lang }.eachCount()
        check(counts.keys == setOf("en", "ja")) { "Expected English and Japanese practices" }
        val selections = listOf("en", "ja").flatMap { lang ->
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
            val chosen = ordinary.firstOrNull { sense == null || it.usage.sense == sense }
                ?: error("No matching $lang sense in fixture: $sense")
            val overlap = chunks.firstNotNullOfOrNull { chunk ->
                ordinary.firstOrNull { word ->
                    word.practiceId == chunk.practiceId && word.line == chunk.line &&
                        word.usage.start < chunk.usage.end && chunk.usage.start < word.usage.end
                }?.let { listOf(it, chunk) }
            }
            ((overlap ?: chunks.take(1)) + chosen).distinctBy { it.usage.sense }
        }
        val directory = File(requireNotNull(System.getenv("STUDY_LIVE_RETURN_DIR")) {
            "Live tests require STUDY_LIVE_RETURN_DIR"
        }).canonicalFile
        check(directory.isDirectory || directory.mkdirs()) { "Cannot create $directory" }
        val target = directory.resolve("study.sqlite")
        check(!File("${target.path}-wal").exists() && !File("${target.path}-shm").exists()) {
            "Existing SQLite sidecars in $directory"
        }
        val base = System.getenv("STUDY_LIVE_BASE_DB")
        if (base == null) {
            check(target.createNewFile()) { "Refusing to overwrite $target" }
        } else {
            // The base already contains the follow-up practices and prior learning
            // history. Snapshot it so this run cannot modify the original.
            check(!target.exists()) { "Refusing to overwrite $target" }
            pcAt(File(base).canonicalFile, "-backup", target.absolutePath)
        }
        liveDatabase = target
        val context = RuntimeEnvironment.getApplication()
        val session = requireNotNull(FirebaseSession.create(context))
        val db = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        try {
            withTimeout(600_000L) {
                if (base == null) {
                    for ((index, line) in lines.withIndex()) {
                        val input = temp.newFile("live-$index.json")
                        input.writeText(line, Charsets.UTF_8)
                        val lexicon = System.getenv("STUDY_LIVE_LEXICON")
                        if (lexicon == null) pc("-import", input.absolutePath)
                        else pc("-lexicon", File(lexicon).canonicalPath, "-import", input.absolutePath)
                    }
                }
                pc("-sync")
                assertStock(counts)
                val local = StudyRepository(db)
                val relay = session.relay(local)
                assertTrue(exchange(local, relay))
                val stored = counts.keys.flatMap { local.observe(it).first().practices }.associateBy { it.id }
                for (practice in practices) {
                    assertEquals(practice, stored[practice.id])
                    assertTrue(read("practices/${practice.id}").getJSONObject("acked").getBoolean("booleanValue"))
                    local.open(practice.id)
                }
                for (source in selections) {
                    val word = local.collect(source)
                    local.grade(word, 2) // Hard
                    val state = local.observe(practices.first { it.id == source.practiceId }.lang).first()
                    assertTrue(state.words.any { it.id == word && source in it.sources && it.memory?.rating == 2 })
                }
                // Queue offline policy changes alongside real study events. The PC
                // must accept explicit zero and keep the two languages separate.
                local.changeGeneration("en") { copy(daily = 0, unreadLimit = 9) }
                local.changeGeneration("ja") { copy(daily = 4, unreadLimit = 15) }
                assertTrue(exchange(local, relay))
                val expected = practices.size + selections.size * 2 + 2
                val events = local.pending(limit = expected + 1)
                assertEquals(expected, events.size)
                val policies = events.filter { it.kind == "generation" }.associate { it.lang to it.generation?.daily }
                assertEquals(mapOf("en" to 0, "ja" to 4), policies)
                assertEquals(setOf("en", "ja"), events.filter { it.kind == "grade" && it.rating == 2 }.map { it.lang }.toSet())
                for (event in events) {
                    val payload = read("events/${event.id}").getJSONObject("payload").getString("stringValue")
                    assertEquals(event, Json.decodeFromString<Event>(payload))
                }
                pc("-sync")
                pc("-sync")
                assertStock(counts.mapValues { 0 })
                assertTrue(exchange(local, relay))
                assertTrue(local.pending().isEmpty())

                // Leave both languages enabled for the next round with this DB.
                local.changeGeneration("en") { copy(daily = 3) }
                assertTrue(exchange(local, relay))
                assertEquals(3, local.pending().single().generation?.daily)
                pc("-sync")
                assertTrue(exchange(local, relay))
                assertTrue(local.pending().isEmpty())
            }
        } finally {
            db.close()
            FirebaseFirestore.getInstance().terminate().await()
            FirebaseApp.getInstance().delete()
            liveDatabase = null
        }
    }

    @Test
    fun exchangeWithAndroidSdk() = runBlocking {
        assumeTrue(BuildConfig.DEBUG && System.getenv("STUDY_SDK_TEST") == "1")
        if (live) {
            exchangeLiveDialogues()
            return@runBlocking
        }
        val context = RuntimeEnvironment.getApplication()
        val session = requireNotNull(FirebaseSession.create(context))
        val db = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        try {
            withTimeout(if (bulk) 600_000L else 60_000L) {
                val practices = inputs()
                val counts = practices.groupingBy { it.lang }.eachCount()
                practices.forEachIndexed { index, practice ->
                    if (usePc) {
                        val input = temp.newFile("$index.json")
                        input.writeText(Json.encodeToString(practice))
                        pc("-import", input.absolutePath)
                    } else {
                        write("practices/${practice.id}", Json.encodeToString(practice), false)
                    }
                }
                if (usePc) {
                    pc("-sync")
                    assertStock(counts)
                }

                val local = StudyRepository(db)
                val relay = session.relay(local)
                val first = relay.practices("").first { envelope -> practices.any { it.id == envelope.id } }
                assertFalse(relay.acknowledge(first.copy(payload = "{}")))
                assertFalse(read("practices/${first.id}").getJSONObject("acked").getBoolean("booleanValue"))
                assertTrue(exchange(local, relay))
                assertTrue(relay.acknowledge(first))
                val stored = counts.keys.flatMap { local.observe(it).first().practices }.associateBy { it.id }
                val graded = mutableSetOf<String>()
                for (practice in practices) {
                    assertEquals(practice, stored[practice.id])
                    assertTrue(read("practices/${practice.id}").getJSONObject("acked").getBoolean("booleanValue"))
                    local.open(practice.id)
                    val line = practice.lines.indexOfFirst { it.uses.isNotEmpty() }
                    val source = Source(practice.id, line, practice.lines[line].uses.first())
                    val word = local.collect(source)
                    if (graded.add(word)) local.grade(word, 3)
                }
                val unique = practices.map { p ->
                    val usage = p.lines.first { it.uses.isNotEmpty() }.uses.first()
                    Triple(p.lang, usage.lemma, usage.sense)
                }.toSet()
                assertEquals(unique.size, graded.size)
                assertTrue(exchange(local, relay))
                val expected = practices.size * 2 + unique.size
                val events = local.pending(limit = expected + 1)
                assertEquals(expected, events.size)
                if (bulk) {
                    assertTrue(unique.size < practices.size)
                    // Replay before the PC consumes anything. No local events should disappear.
                    assertTrue(exchange(local, relay))
                    assertEquals(events, local.pending(limit = expected + 1))
                }
                for (event in events) {
                    val eventPath = "events/${event.id}"
                    val payload = read(eventPath).getJSONObject("payload").getString("stringValue")
                    assertEquals(event, Json.decodeFromString<Event>(payload))
                    if (!usePc) write(eventPath, payload, true)
                }
                if (usePc) {
                    pc("-sync")
                    pc("-sync")
                    assertStock(counts.mapValues { 0 })
                }
                assertTrue(exchange(local, relay))
                assertTrue(local.pending().isEmpty())
            }
        } finally {
            db.close()
            FirebaseFirestore.getInstance().terminate().await()
            FirebaseApp.getInstance().delete()
        }
    }

    // CI can seed and acknowledge via the emulator even without a private dictionary.
    private val root = "projects/demo-study/databases/(default)/documents"
    private val owner = "users/study-owner"

    private fun read(path: String) = request("/$owner/$path").getJSONObject("fields")

    private fun write(path: String, payload: String, acked: Boolean) {
        val fields = JSONObject()
            .put("version", JSONObject().put("integerValue", "1"))
            .put("payload", JSONObject().put("stringValue", payload))
            .put("acked", JSONObject().put("booleanValue", acked))
        val doc = JSONObject().put("name", "$root/$owner/$path").put("fields", fields)
        request(":commit", JSONObject().put("writes", JSONArray().put(JSONObject().put("update", doc))))
    }

    private fun request(suffix: String, body: JSONObject? = null): JSONObject {
        val conn = URL("http://127.0.0.1:8080/v1/$root$suffix").openConnection() as HttpURLConnection
        try {
            conn.connectTimeout = 5000
            conn.readTimeout = 5000
            conn.setRequestProperty("Authorization", "Bearer owner")
            if (body != null) {
                conn.requestMethod = "POST"
                conn.setRequestProperty("Content-Type", "application/json")
                conn.doOutput = true
                conn.outputStream.use { it.write(body.toString().toByteArray()) }
            }
            return JSONObject(conn.inputStream.bufferedReader().use { it.readText() })
        } finally {
            conn.disconnect()
        }
    }
}
