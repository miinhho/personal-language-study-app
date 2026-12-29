package io.github.miinhho.study.sync

import com.google.firebase.firestore.DocumentReference
import com.google.firebase.firestore.FieldValue
import com.google.firebase.firestore.FirebaseFirestore
import com.google.firebase.firestore.Source
import kotlinx.coroutines.tasks.await

internal class FirestoreRestore(
    private val db: FirebaseFirestore,
    owner: DocumentReference,
) : RestoreTransport {
    private val requests = owner.collection("restores")

    override suspend fun request(id: String): RestoreManifest? {
        val ref = requests.document(id)
        val doc = db.runTransaction { tx ->
            val current = tx.get(ref)
            if (!current.exists()) {
                tx.set(
                    ref,
                    mapOf("version" to 1L, "status" to "requested", "requestedAt" to FieldValue.serverTimestamp()),
                )
            }
            current
        }.await()
        if (!doc.exists()) return null
        require(doc.get("version") == 1L)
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
        val doc = requests.document(id).collection("parts").document(index.toString()).get(Source.SERVER).await()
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
        }.await()
    }
}
