package io.github.miinhho.study.sync

import com.google.firebase.firestore.DocumentSnapshot
import com.google.firebase.firestore.FieldPath
import com.google.firebase.firestore.FirebaseFirestore
import com.google.firebase.firestore.Source
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.analytics.Operation
import io.github.miinhho.study.analytics.awaitResponse

internal class FirestoreRelay(
    private val db: FirebaseFirestore,
    uid: String,
    repository: StudyRepository,
) : Relay {
    private val user = db.collection("users").document(uid)
    override val batches = FirestoreBatchRelay(user)
    val restores = FirestoreRestore(db, user, repository)
    private val practices = user.collection("practices")
    private val events = user.collection("events")

    private fun document(doc: DocumentSnapshot): Envelope {
        if (doc.data?.keys != setOf("version", "payload", "acked")) return Envelope(doc.id, null, null, null)
        return Envelope(
            id = doc.id,
            version = doc.get("version") as? Long,
            payload = doc.get("payload") as? String,
            acked = doc.get("acked") as? Boolean,
        )
    }

    override suspend fun practices(after: String): List<Envelope> {
        val first = practices.whereEqualTo("acked", false)
            .orderBy(FieldPath.documentId())
            .limit(PAGE_SIZE.toLong())
        val query = if (after.isEmpty()) first else first.startAfter(after)
        return query.get(Source.SERVER).awaitResponse(Operation.PRACTICE_LIST).documents.map(::document)
    }

    // A timed-out worker may still finish its write after the next worker reads the page.
    override suspend fun acknowledge(practice: Envelope): Boolean =
        db.runTransaction { tx ->
            val ref = practices.document(practice.id)
            val current = document(tx.get(ref))
            when (current) {
                practice.copy(acked = true) -> true
                practice -> {
                    tx.update(ref, "acked", true)
                    true
                }
                else -> false
            }
        }.awaitResponse(Operation.PRACTICE_ACK)

    // A blind set would undo the PC's ACK on retry. Read and create atomically.
    override suspend fun publish(events: List<Envelope>): List<Envelope> =
        db.runTransaction { tx ->
            val snapshots = events.associateWith { tx.get(this.events.document(it.id)) }
            for ((message, doc) in snapshots) {
                if (!doc.exists()) {
                    tx.set(
                        doc.reference,
                        mapOf("version" to 1L, "payload" to requireNotNull(message.payload), "acked" to false),
                    )
                }
            }
            snapshots.values.filter { it.exists() }.map(::document)
        }.awaitResponse(Operation.RECORD_UPLOAD)
}
