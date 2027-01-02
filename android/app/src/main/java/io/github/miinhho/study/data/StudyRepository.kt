package io.github.miinhho.study.data

import androidx.room.withTransaction
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Kanji
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import java.time.Instant
import java.time.ZoneId
import java.util.UUID
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.json.Json

@Singleton
class StudyRepository @Inject constructor(private val db: StudyDatabase) {
    private val dao = db.study()
    private val json = Json { encodeDefaults = true }
    private val generationChanges = Mutex()
    internal val queries by lazy { StudyQueries(dao, json) }
    internal val batches = BatchStore(db)
    private val sync = SyncStore(db, json)
    private val restore = RestoreStore(db, batches, json)

    internal fun screenQueries(scope: kotlinx.coroutines.CoroutineScope) =
        StudyQueries(dao, json, ForegroundReads(scope, db.invalidationTracker))

    internal val restoreState = restore.restoreState
    internal val restoreEligible = restore.restoreEligible
    internal suspend fun requestRestore() = restore.requestRestore()
    internal suspend fun restoreRequest() = restore.restoreRequest()
    internal suspend fun cancelRestore() = restore.cancelRestore()
    internal suspend fun applyRestore(id: String, records: Sequence<String>) = restore.applyRestore(id, records)
    internal suspend fun finishRestore(id: String) = restore.finishRestore(id)

    internal suspend fun bindSyncTarget(project: String, owner: String) = sync.bindSyncTarget(project, owner)
    suspend fun receive(practice: Practice) = sync.receive(practice)
    suspend fun pending(limit: Int = 100, after: String = "", onlyNew: Boolean = false) =
        sync.pending(limit, after, onlyNew)
    internal suspend fun markPublished(ids: List<String>) = sync.markPublished(ids)
    internal fun eventChanges() = sync.eventChanges()
    suspend fun acknowledge(id: String) = sync.acknowledge(id)

    private suspend fun <T> write(change: suspend LearningTransaction.() -> T): T =
        db.withTransaction { LearningTransaction(dao, batches, json).change() }

    /** Commit the preference and its outbox event together, including while offline. */
    suspend fun changeGeneration(
        lang: String,
        sendUnchanged: Boolean = false,
        transform: GenerationSettings.() -> GenerationSettings,
    ) =
        generationChanges.withLock {
            require(lang == "en" || lang == "ja")
            write {
                val previous = dao.generationSettings(lang)
                val old = previous?.model() ?: GenerationSettings()
                val next = old.transform()
                // Explicit recovery must create a new event even for a fresh install's defaults.
                if (next == old && !sendUnchanged) return@write
                val now = Instant.now()
                // Persist the clock with the setting, so same-millisecond edits and
                // clock rollback remain ordered across process restarts.
                val at = maxOf(now.toEpochMilli(), previous?.let { Math.addExact(it.at, 1L) } ?: Long.MIN_VALUE)
                val id = UUID.randomUUID().toString()
                val day = now.atZone(ZoneId.systemDefault()).toLocalDate().toString()
                val row = GenerationRow(lang, next.daily, next.unreadLimit, at, id)
                if (dao.insertGeneration(row) == -1L) {
                    dao.updateGeneration(lang, next.daily, next.unreadLimit, at, id)
                }
                record(Event(id, lang, "generation", at, day, generation = next))
            }
        }

    suspend fun open(practiceId: String, line: Int? = null) = write { this.open(practiceId, line) }
    suspend fun setCompleted(practiceId: String, completed: Boolean): Boolean = write { this.setCompleted(practiceId, completed) }
    suspend fun bookmark(practiceId: String) = write { this.bookmark(practiceId) }
    suspend fun position(practiceId: String, line: Int, offset: Int, finished: Set<Int>? = null) =
        write { this.position(practiceId, line, offset, finished) }
    suspend fun log(practiceId: String, kind: String, line: Int, source: Source? = null) =
        write { this.log(practiceId, kind, line, source) }

    suspend fun collect(source: Source): String = collectWithResult(source).first

    suspend fun collectKanji(source: Source, glyph: String, meaning: String): String =
        collectWithResult(source, Kanji(glyph, meaning)).first

    internal enum class CollectionResult { NEW_WORD, NEW_EXAMPLE, DUPLICATE }

    internal suspend fun collectWithResult(source: Source, kanji: Kanji? = null) = write { this.collect(source, kanji) }

    suspend fun createFolder(lang: String, name: String, wordId: String? = null) =
        write { this.createFolder(lang, name, wordId) }
    suspend fun deleteFolder(folderId: String) = write { this.deleteFolder(folderId) }
    suspend fun toggle(folderId: String, wordId: String) = write { this.toggle(folderId, wordId) }

    enum class GradeResult { SAVED, STALE, NOT_DUE }

    suspend fun grade(wordId: String, rating: Int, expected: Memory? = null) = write { this.grade(wordId, rating, expected) }
}
