package io.github.miinhho.study

import kotlinx.serialization.json.Json

internal const val PAGE_SIZE = 25

internal data class Envelope(
    val id: String,
    val version: Long?,
    val payload: String?,
    val acked: Boolean?,
)

internal interface Relay {
    suspend fun practices(after: String): List<Envelope>
    suspend fun acknowledge(practice: Envelope): Boolean
    suspend fun publish(events: List<Envelope>): List<Envelope>
}

private val json = Json {
    encodeDefaults = true
    explicitNulls = false
}

// Bad documents remain unacknowledged. A poison message must not block later pages.
internal suspend fun exchange(repository: StudyRepository, relay: Relay): Boolean {
    var valid = true
    var after = ""
    while (true) {
        val incoming = relay.practices(after)
        for (message in incoming) {
            try {
                require(message.version == 1L && message.acked == false)
                val practice = json.decodeFromString<Practice>(requireNotNull(message.payload))
                require(practice.id == message.id)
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

    after = ""
    while (true) {
        val page = repository.pending(PAGE_SIZE, after)
        if (page.isEmpty()) break
        val sent = page.map { Envelope(it.id, 1, json.encodeToString(it), false) }
        val existing = relay.publish(sent)
        val expected = sent.associateBy { it.id }
        for (remote in existing) {
            if (remote.acked == null || remote.copy(acked = false) != expected[remote.id]) {
                valid = false
            } else if (remote.acked) {
                repository.acknowledge(remote.id)
            }
        }
        if (page.size < PAGE_SIZE) break
        after = page.last().id
    }
    return valid
}
