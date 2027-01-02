package io.github.miinhho.study.sync

import android.util.JsonReader
import android.util.JsonToken
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.payloadVersion
import java.io.IOException
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.decodeFromJsonElement
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive

internal const val PAGE_SIZE = 25
// Leave room for Firestore's document paths, field names and transaction metadata.
private const val MAX_EVENT_BYTES = 1_047_000
private const val MAX_BATCH_BYTES = 8_000_000

internal class OversizedEvent : Exception("Event exceeds the relay document limit")

internal data class Envelope(
    val id: String,
    val version: Long?,
    val payload: String?,
    val acked: Boolean?,
)

internal interface Relay {
    val batches: BatchRelay? get() = null
    suspend fun practices(after: String): List<Envelope>
    suspend fun acknowledge(practice: Envelope): Boolean
    suspend fun publish(events: List<Envelope>): List<Envelope>
}

private val json = Json {
    encodeDefaults = true
    explicitNulls = false
}

// The decoder overwrites duplicate fields and accepts quoted numbers and booleans.
private fun JsonReader.checkPracticeJson(depth: Int = 0) {
    require(depth <= 7) // practice → study → lines → line → uses → item → glyphs → scalar
    when (peek()) {
        JsonToken.BEGIN_OBJECT -> {
            beginObject()
            val names = mutableSetOf<String>()
            while (hasNext()) {
                val name = nextName()
                require(names.add(name))
                when (name) {
                    "mine" -> require(peek() == JsonToken.BOOLEAN)
                    "study" -> require(peek() == JsonToken.BEGIN_OBJECT)
                    "ruby" -> require(peek() == JsonToken.BEGIN_ARRAY)
                    "createdAt", "start", "end" -> require(peek() == JsonToken.NUMBER)
                }
                checkPracticeJson(depth + 1)
            }
            endObject()
        }
        JsonToken.BEGIN_ARRAY -> {
            beginArray()
            while (hasNext()) checkPracticeJson(depth + 1)
            endArray()
        }
        else -> skipValue()
    }
}

internal fun decodePractice(payload: String): Practice {
    try {
        JsonReader(payload.reader()).use { it.checkPracticeJson() }
    } catch (e: IOException) {
        throw IllegalArgumentException("Invalid practice JSON", e)
    }
    // Android's JsonReader and the streaming Kotlin decoder both accept
    // mixed-case booleans. Inspect the original literal before coercion.
    val document = json.parseToJsonElement(payload)
    for (line in requireNotNull(document.jsonObject["lines"]).jsonArray) {
        val literal = requireNotNull(line.jsonObject["mine"]).jsonPrimitive.content
        require(literal == "false" || literal == "true")
    }
    return json.decodeFromJsonElement(document)
}

// Bad documents remain unacknowledged. A poison message must not block later pages.
internal suspend fun exchange(repository: StudyRepository, relay: Relay): Boolean {
    var valid = true
    var after = ""
    while (true) {
        val incoming = relay.practices(after)
        for (message in incoming) {
            try {
                require(message.acked == false)
                val practice = decodePractice(requireNotNull(message.payload))
                require(practice.id == message.id && practice.payloadVersion == message.version)
                repository.receive(practice)
            } catch (_: IllegalArgumentException) {
                valid = false
                continue
            }
            // Room committed first. A crash here replays the same immutable practice.
            if (!relay.acknowledge(message)) valid = false
        }
        if (incoming.size < PAGE_SIZE) break
        after = incoming.last().id
    }

    // Freeze the legacy queue before draining it. Continuous playback can
    // no longer postpone the switch by appending new legacy records.
    val store = repository.batches
    if (!store.negotiated() && relay.batches?.activate() == true) store.activate()
    if (store.negotiated() && relay.batches?.receive(repository) != true) valid = false
    return publishPending(repository, relay, onlyNew = false) && valid
}

// Event-driven wakeups send only unconfirmed writes. A full exchange also
// checks for PC ACKs and restores documents missing from the relay.
internal suspend fun publishPending(repository: StudyRepository, relay: Relay, onlyNew: Boolean): Boolean {
    val store = repository.batches
    if (!store.frozen()) return publishLegacy(repository, relay, onlyNew)
    // Offline collection can close the local queue before the PC advertises v2.
    // Never send a batch until the relay knows it must retain recovery guards.
    if (!store.negotiated()) {
        if (!onlyNew || relay.batches?.activate() != true) {
            publishLegacy(repository, relay, onlyNew = false)
            return false
        }
        store.activate()
    }
    // An urgent wake-up may be the first chance to consume the final V1 ACK.
    if (!store.active()) {
        if (!publishLegacy(repository, relay, onlyNew = false)) return false
        if (!store.active()) return true
    }
    return publishBatches(repository, relay.batches ?: return false, onlyNew)
}

private suspend fun publishLegacy(repository: StudyRepository, relay: Relay, onlyNew: Boolean): Boolean {
    var valid = true
    var oversized = false
    suspend fun publish(sent: List<Envelope>) {
        val existing = relay.publish(sent)
        val expected = sent.associateBy { it.id }
        val published = expected.keys.toMutableSet()
        for (remote in existing) {
            if (remote.acked == null || remote.copy(acked = false) != expected[remote.id]) {
                published.remove(remote.id)
                valid = false
            } else if (remote.acked) {
                published.remove(remote.id)
                repository.acknowledge(remote.id)
            }
        }
        if (published.isNotEmpty()) repository.markPublished(published.toList())
    }

    var after = ""
    while (true) {
        val page = repository.pending(PAGE_SIZE, after, onlyNew)
        var batch = mutableListOf<Envelope>()
        var bytes = 0
        for (event in page) {
            val payload = json.encodeToString(event)
            val size = payload.encodeToByteArray().size
            if (size > MAX_EVENT_BYTES) {
                oversized = true
                continue
            }
            if (bytes + size > MAX_BATCH_BYTES) {
                publish(batch)
                batch = mutableListOf()
                bytes = 0
            }
            batch.add(Envelope(event.id, 1, payload, false))
            bytes += size
        }
        if (batch.isNotEmpty()) publish(batch)
        if (page.size < PAGE_SIZE) break
        after = page.last().id
    }
    // Keep older unpublishable history locally, but finish every other page first.
    if (oversized) throw OversizedEvent()
    return valid
}
