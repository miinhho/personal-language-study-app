package io.github.miinhho.study.data

import androidx.room.ColumnInfo
import androidx.room.Embedded
import androidx.room.Entity
import androidx.room.ForeignKey
import androidx.room.ForeignKey.Companion.CASCADE
import androidx.room.Index
import androidx.room.PrimaryKey
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage

// A practice and its ordered lines/usages are an immutable, versioned unit.
// Its primary key doubles as the durable receipt for duplicate deliveries.
@Entity(tableName = "practices", indices = [Index("lang", "createdAt")])
internal data class PracticeRow(
    @PrimaryKey val id: String,
    val lang: String,
    val createdAt: Long,
    val payload: String,
    @ColumnInfo(defaultValue = "0") val grammar: Boolean = false,
)

// A PC backfill can arrive after the original practice and all of its cards.
@Entity(
    tableName = "practice_study",
    foreignKeys = [ForeignKey(PracticeRow::class, ["id"], ["practiceId"])],
)
internal data class StudyRow(@PrimaryKey val practiceId: String, val payload: String)

@Entity(
    tableName = "progress",
    primaryKeys = ["practiceId"],
    foreignKeys = [ForeignKey(PracticeRow::class, ["id"], ["practiceId"])],
)
internal data class ProgressRow(@Embedded val progress: Progress)

@Entity(
    tableName = "words",
    indices = [Index("lang", "lemma", "sense", "kanji", unique = true)],
)
internal data class WordRow(
    @PrimaryKey val id: String,
    val lang: String,
    val lemma: String,
    val sense: String,
    val meaning: String,
    val collectedAt: Long,
    val day: String,
    @ColumnInfo(defaultValue = "0") val kanji: Boolean = false,
)

@Entity(
    tableName = "sources",
    primaryKeys = ["wordId", "practiceId", "line", "start", "end"],
    foreignKeys = [
        ForeignKey(WordRow::class, ["id"], ["wordId"]),
        ForeignKey(PracticeRow::class, ["id"], ["practiceId"]),
    ],
    indices = [Index("practiceId")],
)
internal data class SourceRow(
    val wordId: String,
    val practiceId: String,
    val line: Int,
    @Embedded val usage: Usage,
) {
    fun source() = Source(practiceId, line, usage)
}

@Entity(
    tableName = "memories",
    primaryKeys = ["wordId", "direction"],
    foreignKeys = [ForeignKey(WordRow::class, ["id"], ["wordId"])],
)
internal data class MemoryRow(@Embedded val memory: Memory)

@Entity(tableName = "folders", indices = [Index("lang", "name", unique = true)])
internal data class FolderRow(@PrimaryKey val id: String, val lang: String, val name: String)

@Entity(
    tableName = "memberships",
    primaryKeys = ["folderId", "wordId"],
    foreignKeys = [
        ForeignKey(FolderRow::class, ["id"], ["folderId"], onDelete = CASCADE),
        ForeignKey(WordRow::class, ["id"], ["wordId"]),
    ],
    indices = [Index("wordId")],
)
internal data class MembershipRow(val folderId: String, val wordId: String)

@Entity(tableName = "events", indices = [Index("lang", "kind", "at")])
internal data class EventRow(
    @PrimaryKey val id: String,
    val lang: String,
    val kind: String,
    val at: Long,
    val payload: String,
)

// Only local writes advance this cursor. A restored installation starts a
// separate stream even if the previous phone still has undelivered writes.
@Entity(tableName = "event_cursor")
internal data class StreamCursor(
    val stream: String,
    val sequence: Long,
    @PrimaryKey val singleton: Int = 1,
)

@Entity(tableName = "restore_request")
internal data class RestoreState(
    val id: String,
    val status: String,
    @PrimaryKey val singleton: Int = 1,
)

@Entity(
    tableName = "outbox",
    foreignKeys = [ForeignKey(EventRow::class, ["id"], ["id"], onDelete = CASCADE)],
    indices = [Index("published", "id")],
)
internal data class OutboxRow(@PrimaryKey val id: String, val published: Boolean = false)

// The latest generation preference for each language is independent of study history.
@Entity(tableName = "generation_settings")
internal data class GenerationRow(
    @PrimaryKey val lang: String,
    val daily: Int,
    val unreadLimit: Int,
    val at: Long,
    val id: String,
) {
    fun model() = io.github.miinhho.study.model.GenerationSettings(daily, unreadLimit)
}

// One destination for the entire database, including its pending outbox.
@Entity(tableName = "sync_target")
internal data class SyncTargetRow(
    @PrimaryKey val singleton: Int = 1,
    val project: String,
    val owner: String,
)

internal data class UnreadCount(val lang: String, val count: Int)
