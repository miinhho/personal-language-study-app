package io.github.miinhho.study.data

import androidx.room.withTransaction
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Practice
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.serialization.json.Json

internal class SyncStore(private val db: StudyDatabase, private val json: Json) {
    private val dao = db.study()

    // The first authenticated destination owns all existing and future data.
    // The transaction also serializes concurrent workers attempting to bind.
    suspend fun bindSyncTarget(project: String, owner: String): Boolean {
        require(project.isNotBlank() && owner.isNotBlank())
        return db.withTransaction {
            dao.insertSyncTarget(SyncTargetRow(project = project, owner = owner))
            val target = checkNotNull(dao.syncTarget())
            target.project == project && target.owner == owner
        }
    }

    suspend fun receive(practice: Practice) {
        db.withTransaction { dao.receivePractice(practice) }
    }

    suspend fun pending(limit: Int, after: String, onlyNew: Boolean): List<Event> {
        require(limit > 0)
        val payloads = if (onlyNew) dao.unpublished(limit, after) else dao.pending(limit, after)
        return payloads.map { json.decodeFromString<Event>(it) }
    }

    suspend fun markPublished(ids: List<String>) = dao.markPublished(ids)

    // Events are append-only, so ACKs do not trigger another sync.
    fun eventChanges(): Flow<Long> = dao.latestEventRow().distinctUntilChanged()

    suspend fun acknowledge(id: String) = dao.acknowledge(id)
}
