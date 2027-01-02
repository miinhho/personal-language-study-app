package io.github.miinhho.study.data

import androidx.room.Dao
import androidx.room.Embedded
import androidx.room.Insert
import androidx.room.OnConflictStrategy
import androidx.room.Query
import androidx.room.Relation
import androidx.room.Transaction
import androidx.room.Upsert
import io.github.miinhho.study.model.Folder
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.ReviewPhase
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.StudyItem
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import kotlinx.coroutines.flow.Flow

internal data class CollectedWord(
    @Embedded val word: WordRow,
    val firstPractice: String?,
    val firstLine: Int?,
    val firstStart: Int?,
    val firstEnd: Int?,
    @Relation(parentColumn = "id", entityColumn = "wordId")
    val sources: List<SourceRow>,
    @Relation(parentColumn = "id", entityColumn = "wordId")
    val memories: List<MemoryRow>,
) {
    fun model() = with(word) {
        val ordered = sources.mapTo(ArrayList(sources.size)) { it.source() }
        if (ordered.size > 1) {
            val index = ordered.indexOfFirst {
                it.practiceId == firstPractice && it.line == firstLine &&
                    it.usage.start == firstStart && it.usage.end == firstEnd
            }
            if (index > 0) ordered.add(0, ordered.removeAt(index))
        }
        Word(
            id, lang, lemma, sense, meaning, collectedAt, day,
            ordered,
            memories.firstOrNull { it.memory.direction == "recognition" }?.memory,
        )
    }
}

internal data class FolderSummary(val id: String, val name: String, val count: Int)

private const val EMPTY_LEARNER = """
    SELECT NOT EXISTS(SELECT 1 FROM events)
       AND NOT EXISTS(SELECT 1 FROM progress)
       AND NOT EXISTS(SELECT 1 FROM words)
       AND NOT EXISTS(SELECT 1 FROM folders)
       AND NOT EXISTS(SELECT 1 FROM generation_settings)
"""

internal data class FolderWithWords(
    @Embedded val folder: FolderRow,
    @Relation(
        entity = MembershipRow::class,
        parentColumn = "id",
        entityColumn = "folderId",
        projection = ["wordId"],
    )
    val words: List<String>,
) {
    fun model() = Folder(folder.id, folder.name, words.toSet())
}

internal data class WordSchedule(
    val id: String,
    val day: String,
    val collectedAt: Long,
    val due: Long?,
    val phase: ReviewPhase?,
    val lastReview: Long?,
    val rating: Int?,
)

// Sources have no implicit relation order. Preserve the first collected occurrence
// for full lists and both detail lookups, even when a newer practice sorts earlier.
private const val WORD_WITH_ORIGINAL = """
    SELECT w.*, s.practiceId AS firstPractice, s.line AS firstLine, s.start AS firstStart, s.end AS firstEnd
    FROM words w LEFT JOIN sources s ON s.rowid = (SELECT MIN(rowid) FROM sources WHERE wordId = w.id)
    WHERE w.lang = :lang
"""

// Dictionary senses identify a meaning across practices. Contextual senses
// identify an occurrence, so compare the surface (= lemma) and answer within
// the same practice and selection kind. Keep exact legacy cards addressable.
internal val Source.contextPrefix: String?
    get() = when {
        usage.sense.startsWith("chunk:") -> "chunk:$practiceId:"
        usage.sense.startsWith("manual:") -> "manual:$practiceId:"
        else -> null
    }

private const val MATCH_SELECTION = """
    AND w.lemma = :lemma
    AND (w.sense = :sense OR (instr(w.sense, :contextPrefix) = 1 AND w.meaning = :meaning))
    ORDER BY (w.sense = :sense) DESC, w.rowid
    LIMIT 1
"""

// List and calendar cells use the first occurrence, never a word's complete review history.
internal data class WordLabel(
    val id: String,
    val lang: String,
    val lemma: String,
    val sense: String,
    val meaning: String,
    val day: String,
    val collectedAt: Long,
    val original: Usage?,
    val baseMeaning: String? = original?.baseMeaning,
    val study: StudyItem? = null,
)

internal data class LabelRow(
    @Embedded val word: WordRow,
    val practiceId: String?,
    val line: Int?,
    @Embedded(prefix = "original_") val original: Usage?,
    val baseMeaning: String?,
)

private const val LABELS = """
    SELECT w.*, s.practiceId, s.line,
           s.start AS original_start, s.end AS original_end, s.surface AS original_surface,
           s.lemma AS original_lemma, s.sense AS original_sense, s.meaning AS original_meaning,
           s.baseMeaning AS original_baseMeaning,
           COALESCE(s.baseMeaning, (SELECT baseMeaning FROM sources
              WHERE wordId = w.id AND baseMeaning IS NOT NULL ORDER BY rowid LIMIT 1)) AS baseMeaning
    FROM words w LEFT JOIN sources s ON s.rowid = (SELECT MIN(rowid) FROM sources WHERE wordId = w.id)
"""

internal data class SearchOccurrence(
    @Embedded val word: WordRow,
    @Embedded(prefix = "source_") val source: SourceRow?,
)

@Dao
internal interface StudyDao {
    @Query("""
        SELECT w.*, s.wordId AS source_wordId, s.practiceId AS source_practiceId, s.line AS source_line,
               s.start AS source_start, s.end AS source_end, s.surface AS source_surface,
               s.lemma AS source_lemma, s.sense AS source_sense, s.meaning AS source_meaning,
               s.baseMeaning AS source_baseMeaning
        FROM words w LEFT JOIN sources s ON s.wordId = w.id
        WHERE w.lang = :lang AND w.kanji = 0
        ORDER BY w.collectedAt DESC, w.rowid DESC, s.rowid
    """)
    fun searchOccurrences(lang: String): Flow<List<SearchOccurrence>>

    @Query("SELECT payload FROM practices WHERE lang = :lang AND id IN (:ids)")
    suspend fun sourceDialogues(lang: String, ids: List<String>): List<String>

    @Query("SELECT * FROM sync_target WHERE singleton = 1")
    suspend fun syncTarget(): SyncTargetRow?

    @Insert(onConflict = OnConflictStrategy.IGNORE)
    suspend fun insertSyncTarget(row: SyncTargetRow): Long

    @Query("SELECT IFNULL(MAX(rowid), 0) FROM practices")
    fun latestPracticeRow(): Flow<Long>

    @Query(
        """
        SELECT payload FROM practices NOT INDEXED
        WHERE rowid > :after AND rowid <= :through AND lang = :lang AND grammar = 0 ORDER BY rowid DESC
        """,
    )
    suspend fun practices(lang: String, after: Long, through: Long): List<String>

    @Query("SELECT payload FROM practices WHERE grammar = 1")
    fun grammarSources(): Flow<List<String>>

    @Query("SELECT payload FROM practices WHERE id = :id")
    suspend fun practice(id: String): String?

    @Query("SELECT payload FROM practices WHERE id = :id AND lang = :lang")
    fun watchPractice(lang: String, id: String): Flow<String?>

    @Insert
    suspend fun insert(row: PracticeRow)

    @Query("SELECT a.* FROM practice_study a JOIN practices p ON p.id = a.practiceId WHERE p.lang = :lang")
    fun studies(lang: String): Flow<List<StudyRow>>

    @Query("SELECT payload FROM practice_study WHERE practiceId = :id")
    fun watchStudy(id: String): Flow<String?>

    @Query("SELECT payload FROM practice_study WHERE practiceId = :id")
    suspend fun study(id: String): String?

    @Insert(onConflict = OnConflictStrategy.IGNORE)
    suspend fun insert(row: StudyRow): Long

    @Query("SELECT p.* FROM progress p JOIN practices r ON p.practiceId = r.id WHERE r.lang = :lang")
    fun progressFor(lang: String): Flow<List<Progress>>

    @Query(
        """
        SELECT p.* FROM progress p JOIN practices r ON p.practiceId = r.id
        WHERE p.practiceId = :id AND r.lang = :lang
        """,
    )
    fun watchProgress(lang: String, id: String): Flow<Progress?>

    @Query("SELECT * FROM progress WHERE practiceId = :id")
    suspend fun progress(id: String): Progress?

    @Upsert
    suspend fun save(row: ProgressRow)

    @Transaction
    @Query(WORD_WITH_ORIGINAL + " AND w.kanji = :kanji ORDER BY w.collectedAt DESC")
    fun words(lang: String, kanji: Boolean = false): Flow<List<CollectedWord>>

    @Transaction
    @Query(WORD_WITH_ORIGINAL + " AND w.kanji = 0 " + MATCH_SELECTION)
    fun watchWord(lang: String, lemma: String, sense: String, contextPrefix: String?, meaning: String): Flow<CollectedWord?>

    @Transaction
    @Query(WORD_WITH_ORIGINAL + " AND w.id = :id")
    fun watchWordById(lang: String, id: String): Flow<CollectedWord?>

    @Query(
        """
        SELECT w.id, w.day, w.collectedAt, m.due, m.phase, m.lastReview, m.rating
        FROM words w LEFT JOIN memories m ON w.id = m.wordId AND m.direction = 'recognition'
        WHERE w.lang = :lang AND w.kanji = :kanji
        """,
    )
    fun wordSummaries(lang: String, kanji: Boolean = false): Flow<List<WordSchedule>>

    @Query(LABELS + " WHERE w.lang = :lang AND w.kanji = 0 ORDER BY w.collectedAt DESC, w.rowid DESC")
    fun wordLabels(lang: String): Flow<List<LabelRow>>

    @Query(LABELS + """
        JOIN memberships f ON f.wordId = w.id
        WHERE f.folderId = :folderId AND w.lang = :lang ORDER BY w.collectedAt DESC, w.rowid DESC
    """)
    fun memberLabels(lang: String, folderId: String): Flow<List<LabelRow>>

    @Query("""
        SELECT w.id, w.day, w.collectedAt, m.due, m.phase, m.lastReview, m.rating FROM memberships f
        JOIN words w ON w.id = f.wordId
        LEFT JOIN memories m ON w.id = m.wordId AND m.direction = 'recognition'
        WHERE f.folderId = :folderId AND w.lang = :lang
    """)
    fun memberSchedules(lang: String, folderId: String): Flow<List<WordSchedule>>

    @Query("SELECT name FROM folders WHERE lang = :lang AND id = :folderId")
    fun folderName(lang: String, folderId: String): Flow<String?>

    @Query("SELECT w.id FROM words w WHERE w.lang = :lang AND w.kanji = :kanji " + MATCH_SELECTION)
    suspend fun findWordId(lang: String, lemma: String, sense: String, contextPrefix: String?, meaning: String, kanji: Boolean = false): String?

    @Query("SELECT lang FROM words WHERE id = :id")
    suspend fun wordLanguage(id: String): String?

    @Query("SELECT lang FROM words WHERE id = :id AND kanji = 0")
    suspend fun folderWordLanguage(id: String): String?

    @Insert
    suspend fun insert(row: WordRow)

    @Insert(onConflict = OnConflictStrategy.IGNORE)
    suspend fun addSource(row: SourceRow): Long

    @Query("SELECT * FROM memories WHERE wordId = :id AND direction = 'recognition'")
    suspend fun memory(id: String): Memory?

    @Upsert
    suspend fun save(row: MemoryRow)

    @Query("""
        SELECT f.id, f.name, COUNT(m.wordId) AS count
        FROM folders f LEFT JOIN memberships m ON m.folderId = f.id
        WHERE f.lang = :lang
        GROUP BY f.id
        ORDER BY f.rowid
    """)
    fun folderSummaries(lang: String): Flow<List<FolderSummary>>

    @Transaction
    @Query("SELECT * FROM folders WHERE lang = :lang ORDER BY rowid")
    fun folders(lang: String): Flow<List<FolderWithWords>>

    @Query("SELECT lang FROM folders WHERE id = :id")
    suspend fun folderLanguage(id: String): String?

    @Insert(onConflict = OnConflictStrategy.IGNORE)
    suspend fun create(row: FolderRow): Long

    @Query("DELETE FROM folders WHERE id = :id")
    suspend fun deleteFolder(id: String)

    @Insert
    suspend fun insert(row: MembershipRow)

    @Query("DELETE FROM memberships WHERE folderId = :folderId AND wordId = :wordId")
    suspend fun remove(folderId: String, wordId: String): Int

    @Query("SELECT IFNULL(MAX(rowid), 0) FROM events")
    fun latestEventRow(): Flow<Long>

    @Query("SELECT * FROM event_cursor WHERE singleton = 1")
    suspend fun lastCursor(): StreamCursor?

    @Upsert
    suspend fun save(row: StreamCursor)

    @Query(EMPTY_LEARNER)
    suspend fun emptyLearner(): Boolean

    @Query(EMPTY_LEARNER)
    fun watchEmptyLearner(): Flow<Boolean>

    @Query("SELECT * FROM restore_request WHERE singleton = 1")
    fun watchRestore(): Flow<RestoreState?>

    @Query("SELECT * FROM restore_request WHERE singleton = 1")
    suspend fun restoreRequest(): RestoreState?

    @Upsert
    suspend fun save(row: RestoreState)

    @Query("UPDATE restore_request SET status='cancelled' WHERE status='requested'")
    suspend fun cancelRestore()

    @Query("DELETE FROM restore_request WHERE id = :id AND status='cancelled'")
    suspend fun forgetCancelled(id: String)

    @Query("SELECT * FROM words WHERE id = :id")
    suspend fun restoredWord(id: String): WordRow?

    @Query(
        """
        SELECT payload FROM events NOT INDEXED
        WHERE rowid > :after AND rowid <= :through AND lang = :lang AND kind IN ('open','grade','completion')
        ORDER BY rowid DESC
        """,
    )
    suspend fun history(lang: String, after: Long, through: Long): List<String>

    @Query("""
        SELECT payload FROM events NOT INDEXED
        WHERE rowid > :after AND rowid <= :through AND lang = 'ja' AND kind IN ('lookup', 'collect')
        ORDER BY rowid DESC
    """)
    suspend fun encounters(after: Long, through: Long): List<String>

    @Insert
    suspend fun insert(row: EventRow)

    @Insert
    suspend fun insert(row: OutboxRow)

    @Query(
        """
        SELECT e.payload FROM outbox o JOIN events e ON e.id = o.id
        WHERE o.id > :after ORDER BY o.id LIMIT :limit
        """,
    )
    suspend fun pending(limit: Int, after: String): List<String>

    @Query(
        """
        SELECT e.payload FROM outbox o JOIN events e ON e.id = o.id
        WHERE o.published = 0 AND o.id > :after ORDER BY o.id LIMIT :limit
        """,
    )
    suspend fun unpublished(limit: Int, after: String): List<String>

    @Query("UPDATE outbox SET published = 1 WHERE id IN (:ids) AND published = 0")
    suspend fun markPublished(ids: List<String>)

    @Query("DELETE FROM outbox WHERE id = :id")
    suspend fun acknowledge(id: String)

    @Query("SELECT * FROM generation_settings")
    fun generationSettings(): Flow<List<GenerationRow>>

    @Query("SELECT * FROM generation_settings WHERE lang = :lang")
    suspend fun generationSettings(lang: String): GenerationRow?

    @Insert(onConflict = OnConflictStrategy.IGNORE)
    suspend fun insertGeneration(row: GenerationRow): Long

    // A delayed or replayed update cannot replace a newer setting.
    @Query("""
        UPDATE generation_settings SET daily = :daily, unreadLimit = :unreadLimit, at = :at, id = :id
        WHERE lang = :lang AND (at < :at OR (at = :at AND id < :id))
    """)
    suspend fun updateGeneration(lang: String, daily: Int, unreadLimit: Int, at: Long, id: String)

    @Query("""
        SELECT r.lang AS lang, COUNT(*) AS count FROM practices r
        LEFT JOIN progress p ON p.practiceId = r.id
        WHERE p.firstAt IS NULL AND r.grammar = 0 GROUP BY r.lang
    """)
    fun unreadCounts(): Flow<List<UnreadCount>>
}
