package io.github.miinhho.study.data

import androidx.room.withTransaction
import io.github.miinhho.study.model.Event
import java.io.ByteArrayOutputStream
import java.security.MessageDigest
import java.util.UUID
import java.util.zip.GZIPInputStream
import java.util.zip.GZIPOutputStream
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

private const val TARGET_BYTES = 256 * 1024
private const val MAX_BYTES = 8 * TARGET_BYTES
private val wire = Json { encodeDefaults = true; explicitNulls = false }

@Serializable
internal data class BatchPayload(
    val stream: String,
    val batchNo: Long,
    val records: List<Event>,
    val activityMax: Map<String, Long>,
)

internal data class TransferBatch(
    val stream: String,
    val batchNo: Long,
    val digest: String,
    val payload: String,
) {
    val id: String get() = "$stream-$batchNo"
}

private fun ByteArray.digest() = MessageDigest.getInstance("SHA-256").digest(this).toHexString()

private fun ArchivedBatch.unpack(): TransferBatch {
    val bytes = GZIPInputStream(compressed.inputStream()).use { it.readBytes() }
    check(bytes.digest() == digest) { "Damaged local transfer archive" }
    return TransferBatch(stream, batchNo, digest, bytes.decodeToString())
}

internal class BatchStore(private val db: StudyDatabase) {
    private val dao = db.batches()

    suspend fun frozen() = dao.cursor() != null
    suspend fun active() = dao.active()
    suspend fun negotiated() = dao.cursor()?.negotiated == true

    // Freeze before draining: a busy phone must never keep extending v1.
    // A write racing negotiation goes into exactly one queue.
    suspend fun freezeLegacy() = db.withTransaction {
        if (!frozen()) dao.save(BatchCursor(UUID.randomUUID().toString().replace("-", ""), priorDigest()))
    }

    suspend fun activate(): Boolean = db.withTransaction {
        freezeLegacy()
        val cursor = checkNotNull(dao.cursor())
        if (!cursor.negotiated) dao.save(cursor.copy(negotiated = true))
        active()
    }

    // Only the events already on this phone at cutover are expected on an
    // older PC backup. Later activity can be local-only and must not enter
    // the comparison. The caller holds the activation or restore transaction.
    private suspend fun priorDigest(): String {
        val digest = MessageDigest.getInstance("SHA-256")
        var after = ""
        while (true) {
            val ids = dao.priorEventIds(after)
            if (ids.isEmpty()) break
            for (id in ids) digest.update("$id\n".toByteArray(Charsets.US_ASCII))
            after = ids.last()
        }
        return digest.digest().toHexString()
    }

    internal suspend fun restored() {
        val cursor = dao.cursor() ?: return
        check(cursor.batchNo == 0L)
        dao.save(cursor.copy(baselineDigest = priorDigest()))
    }

    suspend fun baseline(): Pair<String, String> = checkNotNull(dao.cursor()).run { stream to baselineDigest }

    // Called within the same transaction as the original event.
    internal suspend fun enqueue(event: Event, ordinal: Long) {
        val practice = event.practiceId
        val position = "progress:$practice"
        when (event.kind) {
            "lookup" -> Unit
            "position", "bookmark", "play", "repeat" -> dao.put(BatchChange(position, ordinal, event.id))
            else -> {
                // Open and completion carry full snapshots and must stay in
                // history, even when a later action moves the same cursor.
                if (event.progress != null) dao.remove(listOf(position))
                dao.put(BatchChange("record:${event.id}", ordinal, event.id))
            }
        }
        if (practice?.let(::grammarSource) != null) return
        when (event.kind) {
            "play", "repeat", "lookup", "open", "collect" -> {
                val slot = "activity:${requireNotNull(practice)}"
                if ((dao.activity(slot) ?: 0) < event.at) {
                    dao.put(BatchChange(slot, ordinal, activityAt = event.at))
                }
            }
        }
    }

    suspend fun dirty() = dao.dirty()
    suspend fun urgent() = dao.urgent()
    suspend fun outstanding() = dao.outstanding()
    suspend fun awaiting() = dao.awaiting()
    suspend fun latest() = dao.cursor()?.batchNo ?: 0L
    suspend fun get(batchNo: Long) = dao.get(batchNo)?.unpack()
    suspend fun nextUnsent(after: Long = 0, retryBefore: Long = 0) = dao.nextUnsent(after, retryBefore)?.unpack()
    suspend fun published(batchNo: Long, at: Long) = dao.published(batchNo, at)
    suspend fun confirm(batchNo: Long, digest: String) = dao.confirm(batchNo, digest) == 1
    suspend fun nextCleanup() = dao.nextCleanup()?.unpack()
    suspend fun cleaned(batchNo: Long) = dao.cleaned(batchNo)

    // Replace unsealed changes with their exact replay bytes before any
    // network access. Subsequent acknowledgements never touch batch_changes.
    suspend fun seal() {
        check(active()) { "Legacy events must reach the PC before compact events" }
        val through = db.study().lastCursor()?.sequence ?: return
        while (db.withTransaction { sealNext(through) }) {
            // Release the Room writer between large offline batches.
        }
    }

    private suspend fun sealNext(through: Long): Boolean {
        val cursor = checkNotNull(dao.cursor())
        val changes = dao.changes(through)
        if (changes.isEmpty()) return false
        val slots = mutableListOf<String>()
        var size = 128L
        for (change in changes) {
            size += change.bytes + 1
            if (slots.isNotEmpty() && size > TARGET_BYTES) break
            slots.add(change.slot)
        }

        val records = mutableListOf<Event>()
        val activity = mutableMapOf<String, Long>()
        var sequence = cursor.sequence
        for (change in dao.contents(slots)) {
            if (change.activityAt != null) {
                activity[change.slot.removePrefix("activity:")] = change.activityAt
            } else {
                val event = wire.decodeFromString<Event>(checkNotNull(change.payload))
                sequence = Math.addExact(sequence, 1L)
                records.add(event.copy(stream = cursor.stream, sequence = sequence))
            }
        }
        val number = Math.addExact(cursor.batchNo, 1L)
        val bytes = wire.encodeToString(BatchPayload(cursor.stream, number, records, activity)).encodeToByteArray()
        require(bytes.size <= MAX_BYTES) { "Batch exceeds transfer capacity" }
        val compressed = ByteArrayOutputStream()
        GZIPOutputStream(compressed).use { it.write(bytes) }
        dao.archive(ArchivedBatch(number, cursor.stream, bytes.digest(), compressed.toByteArray()))
        dao.save(cursor.copy(batchNo = number, sequence = sequence))
        dao.remove(slots)
        return true
    }
}
