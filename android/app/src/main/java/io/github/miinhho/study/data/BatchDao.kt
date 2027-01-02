package io.github.miinhho.study.data

import androidx.room.ColumnInfo
import androidx.room.Dao
import androidx.room.Entity
import androidx.room.Index
import androidx.room.Insert
import androidx.room.PrimaryKey
import androidx.room.Query
import androidx.room.Upsert

// Creating this cursor closes the v1 queue to new events. Compaction drops
// local activity, so the PC's contiguous stream cannot share event_cursor.
@Entity(tableName = "batch_cursor")
internal data class BatchCursor(
    val stream: String,
    val baselineDigest: String,
    val batchNo: Long = 0,
    val sequence: Long = 0,
    @PrimaryKey val singleton: Int = 1,
    // Every pre-v7 cursor was created only after the remote handshake.
    @ColumnInfo(defaultValue = "1") val negotiated: Boolean = false,
)

// One reference per history event, one replaceable position per practice,
// and one maximum activity time per practice. Never copy the lookup payload.
@Entity(tableName = "batch_changes", indices = [Index("ordinal", "slot")])
internal data class BatchChange(
    @PrimaryKey val slot: String,
    val ordinal: Long,
    val eventId: String? = null,
    val activityAt: Long? = null,
)

@Entity(tableName = "batch_archive", indices = [Index("confirmed", "batchNo"), Index("cleanup", "batchNo")])
internal data class ArchivedBatch(
    @PrimaryKey val batchNo: Long,
    val stream: String,
    val digest: String,
    val compressed: ByteArray,
    val publishedAt: Long? = null,
    val confirmed: Boolean = false,
    val cleanup: Boolean = false,
)

internal data class ChangeSize(val slot: String, val bytes: Long)

@Dao
internal interface BatchDao {
    @Query("SELECT * FROM batch_cursor WHERE singleton = 1")
    suspend fun cursor(): BatchCursor?

    @Query("SELECT EXISTS(SELECT 1 FROM batch_cursor WHERE negotiated = 1) AND NOT EXISTS(SELECT 1 FROM outbox)")
    suspend fun active(): Boolean

    @Upsert
    suspend fun save(cursor: BatchCursor)

    @Query("SELECT id FROM events WHERE id > :after ORDER BY id LIMIT 512")
    suspend fun priorEventIds(after: String): List<String>

    @Upsert
    suspend fun put(change: BatchChange)

    @Query("SELECT activityAt FROM batch_changes WHERE slot = :slot")
    suspend fun activity(slot: String): Long?

    @Query("DELETE FROM batch_changes WHERE slot IN (:slots)")
    suspend fun remove(slots: List<String>)

    // Bound memory even if an offline device accumulated many very large cards.
    @Query("""
        SELECT c.slot, IFNULL(length(CAST(e.payload AS BLOB)), length(c.slot) + 32) AS bytes
        FROM batch_changes c LEFT JOIN events e ON e.id = c.eventId
        WHERE c.ordinal <= :through ORDER BY c.ordinal, c.slot LIMIT 512
    """)
    suspend fun changes(through: Long): List<ChangeSize>

    @Query("""
        SELECT c.slot, c.activityAt, e.payload
        FROM batch_changes c LEFT JOIN events e ON e.id = c.eventId
        WHERE c.slot IN (:slots) ORDER BY c.ordinal, c.slot
    """)
    suspend fun contents(slots: List<String>): List<ChangeContent>

    @Query("""
        SELECT EXISTS(SELECT 1 FROM outbox WHERE published = 0)
            OR EXISTS(SELECT 1 FROM batch_changes)
            OR EXISTS(SELECT 1 FROM batch_archive WHERE confirmed = 0 AND publishedAt IS NULL)
    """)
    suspend fun dirty(): Boolean

    @Query("""
        SELECT EXISTS(SELECT 1 FROM batch_changes c JOIN events e ON c.eventId = e.id
                      WHERE e.kind IN ('generation','completion'))
            OR EXISTS(SELECT 1 FROM outbox o JOIN events e ON o.id = e.id
                      WHERE o.published = 0 AND e.kind IN ('generation','completion'))
    """)
    suspend fun urgent(): Boolean

    @Query("""
        SELECT EXISTS(SELECT 1 FROM outbox) OR EXISTS(SELECT 1 FROM batch_changes)
            OR EXISTS(SELECT 1 FROM batch_archive WHERE confirmed = 0)
    """)
    suspend fun outstanding(): Boolean

    @Query("SELECT EXISTS(SELECT 1 FROM batch_archive WHERE confirmed = 0 AND publishedAt IS NOT NULL)")
    suspend fun awaiting(): Boolean

    @Insert
    suspend fun archive(batch: ArchivedBatch)

    @Query("SELECT * FROM batch_archive WHERE batchNo = :batchNo")
    suspend fun get(batchNo: Long): ArchivedBatch?

    @Query("""
        SELECT * FROM batch_archive WHERE batchNo > :after AND confirmed = 0
        AND (publishedAt IS NULL OR publishedAt <= :retryBefore) ORDER BY batchNo LIMIT 1
    """)
    suspend fun nextUnsent(after: Long, retryBefore: Long): ArchivedBatch?

    @Query("UPDATE batch_archive SET publishedAt = :at WHERE batchNo = :batchNo AND confirmed = 0")
    suspend fun published(batchNo: Long, at: Long)

    @Query("UPDATE batch_archive SET confirmed = 1, cleanup = 1 WHERE batchNo = :batchNo AND digest = :digest")
    suspend fun confirm(batchNo: Long, digest: String): Int

    @Query("SELECT * FROM batch_archive WHERE cleanup = 1 ORDER BY batchNo LIMIT 1")
    suspend fun nextCleanup(): ArchivedBatch?

    @Query("UPDATE batch_archive SET cleanup = 0 WHERE batchNo = :batchNo AND confirmed = 1")
    suspend fun cleaned(batchNo: Long)
}

internal data class ChangeContent(val slot: String, val activityAt: Long?, val payload: String?)
