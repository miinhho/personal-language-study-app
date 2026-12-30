package io.github.miinhho.study.sync

import com.google.firebase.firestore.DocumentReference
import com.google.firebase.firestore.Source
import io.github.miinhho.study.data.StudyRepository
import kotlinx.coroutines.tasks.await

// Only explicit PC recovery may read acknowledged archives. A challenge
// pins the prefix and the end, so new edits can continue in the normal outbox.
internal suspend fun recoverPC(repository: StudyRepository, user: DocumentReference): Boolean {
    val archive = repository.batches
    val latest = archive.latest()
    val request = user.collection("transport").document("recovery")
    val manifest = request.get(Source.SERVER).await()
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
    val last = when (manifest.getString("status")) {
        "requested" -> {
            request.firestore.runTransaction { tx ->
                val current = tx.get(request)
                require(current.data == manifest.data)
                tx.update(request, mapOf("status" to "ready", "stream" to stream, "last" to latest, "baseline" to baseline))
            }.await()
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
    val mailbox = user.collection("pcRecovery").document(id).collection("batches")
    for (number in through + 1..last) {
        val batch = requireNotNull(archive.get(number))
        require(batch.stream == stream)
        publishBatch(mailbox.document(batch.id), batch.payload, batch.digest)
    }
    return true
}
