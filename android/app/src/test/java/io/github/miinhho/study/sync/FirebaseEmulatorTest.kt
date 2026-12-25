package io.github.miinhho.study

import android.app.Application
import androidx.room.Room
import com.google.firebase.FirebaseApp
import com.google.firebase.firestore.FirebaseFirestore
import java.io.File
import java.net.HttpURLConnection
import java.net.URL
import java.util.UUID
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.tasks.await
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.Json
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config
import org.robolectric.annotation.LooperMode

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
@LooperMode(LooperMode.Mode.INSTRUMENTATION_TEST)
class FirebaseEmulatorTest {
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
                    val file = File("../../data/generated-$name.json").takeIf { it.isFile }
                        ?: File("../../contracts/$fallback.json")
                    val practice = Json.decodeFromString<Practice>(file.readText()).copy(id = UUID.randomUUID().toString())
                    write("practices/${practice.id}", Json.encodeToString(practice), false)
                    practice
                }

                val local = StudyRepository(db)
                val relay = session.relay()
                assertTrue(exchange(local, relay))
                for (practice in practices) {
                    val stored = local.observe(practice.lang).first().practices.single { it.id == practice.id }
                    assertEquals(practice, stored)
                    assertTrue(read("practices/${practice.id}").getJSONObject("acked").getBoolean("booleanValue"))
                    local.open(practice.id)
                }
                assertTrue(exchange(local, relay))
                val events = local.pending()
                assertEquals(2, events.size)
                for (event in events) {
                    val eventPath = "events/${event.id}"
                    val payload = read(eventPath).getJSONObject("payload").getString("stringValue")
                    assertEquals(event, Json.decodeFromString<Event>(payload))
                    write(eventPath, payload, true)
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

    // Only the PC side is simulated, using the local emulator's admin REST interface.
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
