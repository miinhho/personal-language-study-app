package io.github.miinhho.study.sync

import com.google.firebase.firestore.DocumentReference
import com.google.firebase.firestore.FieldValue
import com.google.firebase.firestore.FirebaseFirestore
import com.google.firebase.firestore.Source
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.analytics.Operation
import io.github.miinhho.study.analytics.awaitResponse

internal class FirestoreRestore(
    private val db: FirebaseFirestore,
    owner: DocumentReference,
    private val repository: StudyRepository,
) : RestoreTransport {
    private val requests = owner.collection("restores")

    override suspend fun request(id: String): RestoreManifest? {
        val ref = requests.document(id)
        val version = if (repository.batches.active()) 2L else 1L
        val doc = db.runTransaction { tx ->
            val current = tx.get(ref)
            // Preserve a V1 response in progress. Only reopen a request the
            // PC explicitly rejected because its archive now contains batches.
            val upgrade = version == 2L && current.get("version") == 1L &&
                current.get("status") == "requested" && current.get("issue") == "incomplete"
            if (!current.exists() || upgrade) {
                tx.set(
                    ref,
                    mapOf("version" to version, "status" to "requested", "requestedAt" to FieldValue.serverTimestamp()),
                )
                return@runTransaction null
            }
            current
        }.awaitResponse(Operation.RESTORE_REQUEST) ?: return null
        require(doc.get("version") == 1L || doc.get("version") == 2L)
        if (doc.get("status") == "requested") {
            if (doc.get("issue") == "incomplete") throw IncompleteHistory()
            return null
        }
        require(doc.get("status") == "ready")
        return RestoreManifest(
            requireNotNull(doc.get("count") as? Long),
            requireNotNull(doc.get("sha256") as? String),
        )
    }

    override suspend fun part(id: String, index: Long): ByteArray {
        val doc = requests.document(id).collection("parts").document(index.toString()).get(Source.SERVER).awaitResponse(Operation.RESTORE_DOWNLOAD)
        return requireNotNull(doc.getBlob("data")).toBytes()
    }

    override suspend fun finish(id: String, applied: Boolean) {
        val ref = requests.document(id)
        db.runTransaction { tx ->
            // The PC can already have removed an acknowledged or expired request.
            when (tx.get(ref).get("status")) {
                "ready" -> tx.update(ref, "status", if (applied) "done" else "cancelled")
                "requested" -> if (!applied) tx.update(ref, "status", "cancelled")
            }
            Unit
        }.awaitResponse(Operation.RESTORE_FINISH)
    }
}
