package io.github.miinhho.study.sync

import com.google.firebase.firestore.DocumentReference
import com.google.firebase.firestore.Source
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.data.TransferBatch
import io.github.miinhho.study.analytics.Operation
import io.github.miinhho.study.analytics.awaitResponse

// Only explicit PC recovery may read acknowledged archives. A challenge
// pins the prefix and the end, so new edits can continue in the normal outbox.
internal suspend fun recoverPC(repository: StudyRepository, user: DocumentReference): Boolean {
    val archive = repository.batches
    val latest = archive.latest()
    val request = user.collection("transport").document("recovery")
    val manifest = request.get(Source.SERVER).awaitResponse(Operation.RECOVERY_CHECK)
    if (!manifest.exists()) return false
    if (manifest.getString("status") in setOf("closed", "cancelled")) return true
    val id = requireNotNull(manifest.getString("id"))
    val through = requireNotNull(manifest.getLong("through"))
    require(through in 0..latest)
    val (stream, baseline) = archive.baseline()
    if (through > 0) {
        require(manifest.getString("stream") == stream)
        require(manifest.getString("digest") == requireNotNull(archive.get(through)).digest)
    } else {
        require(manifest.getString("digest") == "")
    }
    val status = manifest.getString("status")
    val last = when (status) {
        "requested" -> {
            request.firestore.runTransaction { tx ->
                val current = tx.get(request)
                require(current.data == manifest.data)
                tx.update(request, mapOf("status" to "ready", "stream" to stream, "last" to latest, "baseline" to baseline))
            }.awaitResponse(Operation.RECOVERY_CONFIRM)
            latest
        }
        "ready" -> {
            require(manifest.getString("stream") == stream)
            require(manifest.getString("baseline") == baseline)
            requireNotNull(manifest.getLong("last"))
        }
        else -> throw IllegalArgumentException("Unknown PC recovery status")
    }
    require(last in through..latest)
    val mailbox = user.collection("pcRecovery")
    RecoveryRange(id, stream, through, last).upload(
        resume = status == "ready",
        load = archive::get,
        digest = { path ->
            val doc = mailbox.document(path).get(Source.SERVER).awaitResponse(Operation.RECOVERY_CHECK)
            if (!doc.exists() || doc.metadata.hasPendingWrites()) null else requireNotNull(doc.getString("digest"))
        },
        publish = { path, batch -> publishBatch(mailbox.document(path), batch.payload, batch.digest, Operation.RECOVERY_UPLOAD) },
    )
    return true
}

internal class RecoveryRange(
    private val challenge: String,
    private val stream: String,
    private val through: Long,
    private val last: Long,
) {
    suspend fun upload(
        resume: Boolean,
        load: suspend (Long) -> TransferBatch?,
        digest: suspend (String) -> String?,
        publish: suspend (String, TransferBatch) -> Unit,
    ) {
        fun path(number: Long) = "$challenge/batches/$stream-$number"
        suspend fun batch(number: Long) = requireNotNull(load(number)).also {
            require(it.stream == stream && it.batchNo == number)
        }

        // Uploads commit in order. The PC replaces bodies with receipts at the
        // same paths and removes neither until it closes or cancels the challenge.
        // Probe only this mailbox to resume. The PC still verifies every batch.
        var sent = through
        var upper = last
        while (resume && sent < upper) {
            val mid = upper - (upper - sent) / 2
            val found = digest(path(mid))
            if (found == null) {
                upper = mid - 1
            } else {
                require(found == batch(mid).digest)
                sent = mid
            }
        }
        while (sent < last) {
            val next = sent + 1
            publish(path(next), batch(next))
            sent = next
        }
    }
}
