package io.github.miinhho.study.data

import android.database.sqlite.SQLiteConstraintException
import androidx.room.withTransaction
import java.time.format.DateTimeParseException
import java.util.UUID
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.serialization.json.Json

internal class RestoreStore(
    private val db: StudyDatabase,
    private val batches: BatchStore,
    private val json: Json,
) {
    private val dao = db.study()
    val restoreState: Flow<RestoreState?> = dao.watchRestore().distinctUntilChanged()
    val restoreEligible: Flow<Boolean> = dao.watchEmptyLearner().distinctUntilChanged()

    suspend fun requestRestore(): Boolean = db.withTransaction {
        val previous = dao.restoreRequest()
        if (!dao.emptyLearner() || (previous != null && previous.status != "empty")) {
            return@withTransaction false
        }
        dao.save(RestoreState(UUID.randomUUID().toString().replace("-", ""), "requested"))
        true
    }

    suspend fun restoreRequest(): RestoreState? = dao.restoreRequest()

    suspend fun cancelRestore() = dao.cancelRestore()

    suspend fun applyRestore(id: String, records: Sequence<String>) {
        try {
            db.withTransaction {
                val request = requireNotNull(dao.restoreRequest())
                require(request.id == id)
                if (request.status != "requested") return@withTransaction
                if (!dao.emptyLearner()) {
                    dao.cancelRestore()
                    return@withTransaction
                }
                RestoreReplay(dao, json).apply(records)
                batches.restored()
                // Capture this result before any post-restore study action can
                // change it, even if sending the receipt takes another session.
                dao.save(request.copy(status = if (dao.emptyLearner()) "appliedEmpty" else "applied"))
            }
        } catch (e: SQLiteConstraintException) {
            // Conflicting identities from independent installations cannot be
            // merged without deciding whose review history to keep.
            throw IllegalArgumentException("Conflicting restore records", e)
        } catch (e: DateTimeParseException) {
            throw IllegalArgumentException("Invalid activity day", e)
        }
    }

    suspend fun finishRestore(id: String) {
        db.withTransaction {
            val request = dao.restoreRequest() ?: return@withTransaction
            if (request.id != id) return@withTransaction
            when (request.status) {
                "applied" -> dao.save(request.copy(status = "finished"))
                "appliedEmpty" -> dao.save(request.copy(status = "empty"))
                "cancelled" -> dao.forgetCancelled(id)
            }
        }
    }
}
