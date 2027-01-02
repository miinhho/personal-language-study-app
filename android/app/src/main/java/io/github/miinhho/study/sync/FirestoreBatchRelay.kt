package io.github.miinhho.study.sync

import com.google.firebase.Timestamp
import com.google.firebase.firestore.Blob
import com.google.firebase.firestore.DocumentReference
import com.google.firebase.firestore.DocumentSnapshot
import com.google.firebase.firestore.FieldPath
import com.google.firebase.firestore.FieldValue
import com.google.firebase.firestore.Query
import com.google.firebase.firestore.Source
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.data.TransferBatch
import io.github.miinhho.study.model.payloadVersion
import java.io.ByteArrayOutputStream
import java.nio.charset.CharacterCodingException
import java.security.MessageDigest
import io.github.miinhho.study.analytics.Operation
import io.github.miinhho.study.analytics.awaitResponse

private const val CHUNK = 256 * 1024
private const val MAX_CHUNKS = 8
private val digestFormat = Regex("[a-f0-9]{64}")
private val deliveryId = Regex("[a-f0-9]{32}")

private fun DocumentReference.part(index: Int) = collection("parts").document(index.toString())

private fun DocumentSnapshot.receipt(): String? {
    if (data?.keys != setOf("version", "digest", "acked", "ackedAt") ||
        get("version") != 2L || get("acked") != true || get("ackedAt") !is Timestamp
    ) return null
    return (get("digest") as? String)?.takeIf(digestFormat::matches)
}

// Use the same immutable envelope for ordinary deliveries and PC backup repair.
// The parent and its optional chunks must become visible in one commit.
internal suspend fun publishBatch(
    ref: DocumentReference, payload: String, digest: String, operation: Operation,
): Boolean {
    val bytes = payload.encodeToByteArray()
    if (bytes.size > MAX_CHUNKS * CHUNK) throw OversizedEvent()
    val envelope = mutableMapOf<String, Any>("version" to 2L, "acked" to false, "digest" to digest)
    val parts = if (bytes.size <= CHUNK) {
        envelope["payload"] = payload
        emptyList()
    } else {
        val count = (bytes.size + CHUNK - 1) / CHUNK
        envelope["count"] = count.toLong()
        List(count) { index ->
            val chunk = bytes.copyOfRange(index * CHUNK, minOf(bytes.size, (index + 1) * CHUNK))
            mapOf("data" to Blob.fromBytes(chunk))
        }
    }
    return ref.firestore.runTransaction { tx ->
        val current = tx.get(ref)
        when {
            !current.exists() -> {
                tx.set(ref, envelope)
                parts.forEachIndexed { index, data -> tx.set(ref.part(index), data) }
                false
            }
            current.receipt() == digest -> true
            else -> {
                require(current.data == envelope)
                parts.forEachIndexed { index, data -> require(tx.get(ref.part(index)).data == data) }
                false
            }
        }
    }.awaitResponse(operation)
}

internal class FirestoreBatchRelay(private val user: DocumentReference) : BatchRelay {
    private val up = user.collection("uplinkV2")
    private val down = user.collection("downlinkV2")

    override suspend fun activate(): Boolean {
        val config = user.collection("transport").document("current")
        return user.firestore.runTransaction { tx ->
            val current = tx.get(config)
            if (current.get("version") != 2L) return@runTransaction false
            when (current.get("active")) {
                true -> true
                false -> {
                    tx.update(config, "active", true)
                    true
                }
                else -> false
            }
        }.awaitResponse(Operation.SYNC_SETUP)
    }

    override suspend fun recover(repository: StudyRepository) = recoverPC(repository, user)

    override suspend fun publish(batch: TransferBatch) =
        publishBatch(up.document(batch.id), batch.payload, batch.digest, Operation.RECORD_UPLOAD)

    override suspend fun receipts(stream: String, accept: suspend (Long, String) -> Boolean): Boolean {
        val prefix = "$stream-"
        val query = up.whereEqualTo("acked", true).orderBy(FieldPath.documentId())
            .startAt(prefix).endAt(prefix + '\uf8ff')
        return query.eachPage(Operation.RECEIPT_LIST) { doc ->
            val digest = doc.receipt()
            val number = doc.id.removePrefix(prefix).toLongOrNull()
            number != null && number > 0 && doc.id == "$prefix$number" &&
                digest != null && accept(number, digest)
        }
    }

    override suspend fun removeReceipt(batch: TransferBatch): Boolean =
        user.firestore.runTransaction { tx ->
            val ref = up.document(batch.id)
            val current = tx.get(ref)
            if (!current.exists()) return@runTransaction true
            if (current.receipt() != batch.digest) return@runTransaction false
            tx.delete(ref)
            true
        }.awaitResponse(Operation.RECEIPT_DELETE)

    override suspend fun receive(repository: StudyRepository): Boolean =
        down.whereEqualTo("acked", false).orderBy(FieldPath.documentId()).eachPage(Operation.PRACTICE_LIST) { doc ->
            val digest = doc.get("digest") as? String ?: return@eachPage false
            val count = doc.get("count") as? Long
            try {
                require(deliveryId.matches(doc.id))
                val fields = setOf("version", "acked", "digest", "practiceId", "practiceVersion")
                require(doc.data?.keys == fields + (if (count == null) "payload" else "count"))
                require(doc.get("version") == 2L && digestFormat.matches(digest))
                val payload = if (count == null) requireNotNull(doc.get("payload") as? String)
                    else readParts(doc.reference, count)
                val computed = MessageDigest.getInstance("SHA-256").digest(payload.encodeToByteArray())
                require(computed.toHexString() == digest)
                val practice = decodePractice(payload)
                require(practice.id == doc.get("practiceId") && practice.payloadVersion == doc.get("practiceVersion"))
                repository.receive(practice)
            } catch (_: IllegalArgumentException) {
                return@eachPage false
            }
            // The local copy must be durable before the only remote copy is removed.
            user.firestore.runTransaction { tx ->
                val current = tx.get(doc.reference)
                when {
                    current.receipt() == digest -> true
                    current.data != doc.data -> false
                    else -> {
                        repeat(count?.toInt() ?: 0) { tx.delete(doc.reference.part(it)) }
                        tx.set(doc.reference, mapOf(
                            "version" to 2L, "acked" to true, "digest" to digest,
                            "ackedAt" to FieldValue.serverTimestamp(),
                        ))
                        true
                    }
                }
            }.awaitResponse(Operation.PRACTICE_ACK)
        }

    private suspend fun readParts(ref: DocumentReference, count: Long): String {
        require(count in 1L..MAX_CHUNKS.toLong())
        val out = ByteArrayOutputStream()
        repeat(count.toInt()) { index ->
            val doc = ref.part(index).get(Source.SERVER).awaitResponse(Operation.PRACTICE_DOWNLOAD)
            require(doc.data?.keys == setOf("data"))
            val part = requireNotNull(doc.get("data") as? Blob).toBytes()
            require(part.size in 1..CHUNK && (index == count.toInt() - 1 || part.size == CHUNK))
            out.write(part)
        }
        return try {
            out.toByteArray().decodeToString(throwOnInvalidSequence = true)
        } catch (error: CharacterCodingException) {
            throw IllegalArgumentException("Invalid practice encoding", error)
        }
    }

    // Callback may change or remove the current page; always advance by ID.
    private suspend fun Query.eachPage(operation: Operation, visit: suspend (DocumentSnapshot) -> Boolean): Boolean {
        var valid = true
        var page = this
        while (true) {
            val docs = page.limit(PAGE_SIZE.toLong()).get(Source.SERVER).awaitResponse(operation).documents
            for (doc in docs) if (!visit(doc)) valid = false
            if (docs.size < PAGE_SIZE) return valid
            page = startAfter(docs.last().id)
        }
    }
}
