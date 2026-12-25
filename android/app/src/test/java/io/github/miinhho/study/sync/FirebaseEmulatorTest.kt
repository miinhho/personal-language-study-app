package io.github.miinhho.study

import android.app.Application
import androidx.room.Room
import com.google.firebase.FirebaseApp
import com.google.firebase.firestore.FirebaseFirestore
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

    // Run the same CLI a user runs, always against a disposable database on loopback.
    private fun pc(vararg args: String): String {
        val backend = File("../../backend").canonicalFile
        val exe = if (File.separatorChar == '\\') "bin/study.exe" else "bin/study"
        val command = ProcessBuilder(
            backend.resolve(exe).absolutePath, "-db", temp.root.resolve("pc.sqlite").absolutePath,
            "-project", "demo-study", "-owner", "study-owner", *args,
        ).directory(backend).redirectErrorStream(true)
        command.environment()["FIRESTORE_EMULATOR_HOST"] = "127.0.0.1:8080"
        val process = command.start()
        try {
            check(process.waitFor(20, TimeUnit.SECONDS)) { "PC sync timed out" }
            val output = process.inputStream.bufferedReader().use { it.readText() }
            check(process.exitValue() == 0) { output }
            return output
        } finally {
            if (process.isAlive) process.destroyForcibly()
        }
    }

    @Test
    fun exchangeWithAndroidSdk() = runBlocking {
        assumeTrue(BuildConfig.DEBUG && System.getenv("STUDY_SDK_TEST") == "1")
        val context = RuntimeEnvironment.getApplication()
        val session = requireNotNull(FirebaseSession.create(context))
        val db = Room.inMemoryDatabaseBuilder(context, StudyDatabase::class.java).build()
        try {
            withTimeout(60_000) {
                val practices = listOf("practice", "ja").map { name ->
                    val fallback = if (name == "ja") "practice-ja" else "practice"
                    val file = if (usePc) File("../../data/generated-$name.json") else File("../../contracts/$fallback.json")
                    val practice = Json.decodeFromString<Practice>(file.readText()).copy(id = UUID.randomUUID().toString())
                    if (usePc) {
                        val input = temp.newFile("$name.json")
                        input.writeText(Json.encodeToString(practice))
                        pc("-import", input.absolutePath)
                    } else {
                        write("practices/${practice.id}", Json.encodeToString(practice), false)
                    }
                    practice
                }
                if (usePc) {
                    pc("-sync")
                    val stock = pc("-check")
                    practices.forEach { assertTrue(stock.contains("${it.lang} unread: 1")) }
                }

                val local = StudyRepository(db)
                val relay = session.relay()
                val first = relay.practices("").first { it.id == practices.first().id }
                assertFalse(relay.acknowledge(first.copy(payload = "{}")))
                assertFalse(read("practices/${first.id}").getJSONObject("acked").getBoolean("booleanValue"))
                assertTrue(exchange(local, relay))
                assertTrue(relay.acknowledge(first))
                for (practice in practices) {
                    val stored = local.observe(practice.lang).first().practices.single { it.id == practice.id }
                    assertEquals(practice, stored)
                    assertTrue(read("practices/${practice.id}").getJSONObject("acked").getBoolean("booleanValue"))
                    local.open(practice.id)
                    val line = practice.lines.indexOfFirst { it.uses.isNotEmpty() }
                    val source = Source(practice.id, line, practice.lines[line].uses.first())
                    local.grade(local.collect(source), 3)
                }
                assertTrue(exchange(local, relay))
                val events = local.pending()
                assertEquals(6, events.size)
                for (event in events) {
                    val eventPath = "events/${event.id}"
                    val payload = read(eventPath).getJSONObject("payload").getString("stringValue")
                    assertEquals(event, Json.decodeFromString<Event>(payload))
                    if (!usePc) write(eventPath, payload, true)
                }
                if (usePc) {
                    pc("-sync")
                    pc("-sync")
                    val stock = pc("-check")
                    practices.forEach { assertTrue(stock.contains("${it.lang} unread: 0")) }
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
