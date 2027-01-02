package io.github.miinhho.study.data

import android.database.sqlite.SQLiteConstraintException
import androidx.room.withTransaction
import io.github.miinhho.study.grammar.grammarPractice
import io.github.miinhho.study.model.Kanji
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Folder
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.ReviewPhase
import io.github.miinhho.study.model.ReviewScheduler
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.currentPhase
import io.github.miinhho.study.model.expressions
import io.github.miinhho.study.model.validate
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeParseException
import java.util.UUID
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.distinctUntilChanged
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
    internal val restoreState: Flow<RestoreState?> = dao.watchRestore().distinctUntilChanged()
    internal val restoreEligible: Flow<Boolean> = dao.watchEmptyLearner().distinctUntilChanged()

    internal suspend fun requestRestore(): Boolean = db.withTransaction {
        val previous = dao.restoreRequest()
        if (!dao.emptyLearner() || (previous != null && previous.status != "empty")) {
            return@withTransaction false
        }
        dao.save(RestoreState(newToken(), "requested"))
        true
    }

    internal suspend fun restoreRequest(): RestoreState? = dao.restoreRequest()

    internal suspend fun cancelRestore() = dao.cancelRestore()

    internal suspend fun applyRestore(id: String, records: Sequence<String>) {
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

    internal suspend fun finishRestore(id: String) {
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

    internal fun screenQueries(scope: kotlinx.coroutines.CoroutineScope) =
        StudyQueries(dao, json, ForegroundReads(scope, db.invalidationTracker))

    // The first authenticated destination owns all existing and future data.
    // The transaction also serializes concurrent workers attempting to bind.
    internal suspend fun bindSyncTarget(project: String, owner: String): Boolean {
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

    suspend fun pending(limit: Int = 100, after: String = "", onlyNew: Boolean = false): List<Event> {
        require(limit > 0)
        val payloads = if (onlyNew) dao.unpublished(limit, after) else dao.pending(limit, after)
        return payloads.map { json.decodeFromString<Event>(it) }
    }

    internal suspend fun markPublished(ids: List<String>) = dao.markPublished(ids)

    // Events are append-only, so ACKs do not trigger another sync.
    internal fun eventChanges(): Flow<Long> = dao.latestEventRow().distinctUntilChanged()

    suspend fun acknowledge(id: String) = dao.acknowledge(id)

    private suspend fun practice(id: String): Practice {
        require(grammarSource(id) == null)
        return json.decodeFromString<Practice>(requireNotNull(dao.practice(id)))
    }

    private fun event(lang: String, kind: String, at: Instant = Instant.now()): Event {
        val day = at.atZone(ZoneId.systemDefault()).toLocalDate()
        return Event(UUID.randomUUID().toString(), lang, kind, at.toEpochMilli(), day.toString())
    }

    private fun newToken() = UUID.randomUUID().toString().replace("-", "")

    private suspend fun record(event: Event) {
        // Serialize with the user mutation and outbox, independent of device clock or ACK order.
        // New source types never enter the unordered legacy outbox. Compute
        // the cutover digest before this event joins the local history.
        if (event.kanji != null || event.practiceId?.let(::grammarSource) != null) batches.freezeLegacy()
        val previous = dao.lastCursor()
        if (previous == null) dao.cancelRestore()
        val cursor = StreamCursor(previous?.stream ?: newToken(), Math.addExact(previous?.sequence ?: 0L, 1L))
        dao.save(cursor)
        dao.storeEvent(event.copy(stream = cursor.stream, sequence = cursor.sequence), json)
        if (batches.frozen()) batches.enqueue(event, cursor.sequence) else dao.insert(OutboxRow(event.id))
    }

    /** Commit the preference and its outbox event together, including while offline. */
    suspend fun changeGeneration(
        lang: String,
        sendUnchanged: Boolean = false,
        transform: GenerationSettings.() -> GenerationSettings,
    ) =
        generationChanges.withLock {
            require(lang == "en" || lang == "ja")
            db.withTransaction {
                val previous = dao.generationSettings(lang)
                val old = previous?.model() ?: GenerationSettings()
                val next = old.transform()
                // Explicit recovery must create a new event even for a fresh install's defaults.
                if (next == old && !sendUnchanged) return@withTransaction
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

    suspend fun open(practiceId: String, line: Int? = null) = db.withTransaction {
        val practice = practice(practiceId)
        require(line == null || line in practice.lines.indices)
        val event = event(practice.lang, "open")
        val old = dao.progress(practiceId) ?: Progress(practiceId)
        val progress = old.copy(
            firstAt = old.firstAt ?: event.at,
            lastAt = event.at,
            line = line ?: old.line,
            offset = if (line == null) old.offset else 0,
        )
        dao.save(ProgressRow(progress))
        record(event.copy(practiceId = practiceId, progress = progress))
    }

    suspend fun setCompleted(practiceId: String, completed: Boolean) = db.withTransaction {
        val old = requireNotNull(dao.progress(practiceId))
        require(old.firstAt != null)
        if ((old.completedAt != null) == completed) return@withTransaction

        val event = event(practice(practiceId).lang, "completion")
        val progress = old.copy(completedAt = if (completed) event.at else null)
        dao.save(ProgressRow(progress))
        record(event.copy(practiceId = practiceId, progress = progress))
    }

    suspend fun bookmark(practiceId: String) = db.withTransaction {
        val event = event(practice(practiceId).lang, "bookmark")
        val old = dao.progress(practiceId) ?: Progress(practiceId)
        val progress = old.copy(savedAt = if (old.savedAt == null) event.at else null)
        dao.save(ProgressRow(progress))
        record(event.copy(practiceId = practiceId, progress = progress))
    }

    suspend fun position(practiceId: String, line: Int, offset: Int, finished: Set<Int>? = null) = db.withTransaction {
        val practice = practice(practiceId)
        require(line in practice.lines.indices && offset in 0..practice.lines[line].text.length)
        require(practice.lines[line].text.getOrNull(offset)?.isLowSurrogate() != true)
        val old = dao.progress(practiceId) ?: Progress(practiceId)
        val progress = old.copy(line = line, offset = offset, finishedLines = finished ?: old.finishedLines)
        if (old == progress) return@withTransaction
        dao.save(ProgressRow(progress))
        if (old.line != line || old.offset != offset) {
            record(event(practice.lang, "position").copy(practiceId = practiceId, progress = progress))
        }
    }

    suspend fun log(practiceId: String, kind: String, line: Int, source: Source? = null) = db.withTransaction {
        val practice = if (kind == "lookup") dao.sourcePractice(practiceId) else practice(practiceId)
        require(line in practice.lines.indices)
        val event = event(practice.lang, kind).copy(practiceId = practiceId)
        when (kind) {
            "lookup" -> {
                require(source != null && source.line == line)
                practice.checkSource(source)
                record(event.copy(source = source))
            }
            "play", "repeat" -> {
                val old = dao.progress(practiceId) ?: Progress(practiceId)
                // Resuming keeps a paused position. Each loop starts at the beginning.
                val progress = if (kind == "repeat" || old.line != line) old.copy(line = line, offset = 0) else old
                if (old != progress) dao.save(ProgressRow(progress))
                record(event.copy(progress = progress))
            }
            else -> error("Unsupported playback or lookup event")
        }
    }

    suspend fun collect(source: Source): String = collectWithResult(source).first

    suspend fun collectKanji(source: Source, glyph: String, meaning: String): String =
        collectWithResult(source, Kanji(glyph, meaning)).first

    internal enum class CollectionResult { NEW_WORD, NEW_EXAMPLE, DUPLICATE }

    internal suspend fun collectWithResult(source: Source, kanji: Kanji? = null): Pair<String, CollectionResult> = db.withTransaction {
        val practice = dao.sourcePractice(source.practiceId)
        practice.checkSource(source)
        val event = event(practice.lang, "collect")
        val usage = source.card(practice.lang, kanji)
        val prefix = if (kanji == null) source.contextPrefix else null
        val existing = dao.findWordId(practice.lang, usage.lemma, usage.sense, prefix, usage.meaning, kanji != null)
        val id = existing ?: UUID.randomUUID().toString()
        if (existing == null) {
            dao.insert(WordRow(id, practice.lang, usage.lemma, usage.sense, usage.meaning, event.at, event.day, kanji != null))
            dao.save(MemoryRow(Memory(id, phase = ReviewPhase.NEW)))
        }
        val row = SourceRow(id, practice.id, source.line, source.usage)
        if (dao.addSource(row) == -1L) return@withTransaction id to CollectionResult.DUPLICATE
        record(event.copy(practiceId = practice.id, wordId = id, source = source, kanji = kanji, memory = dao.memory(id)))
        id to if (existing == null) CollectionResult.NEW_WORD else CollectionResult.NEW_EXAMPLE
    }

    suspend fun createFolder(lang: String, name: String, wordId: String? = null) = db.withTransaction {
        val folder = FolderRow(UUID.randomUUID().toString(), lang, name.trim())
        require(lang == "en" || lang == "ja")
        if (folder.name.isBlank() || dao.create(folder) == -1L) return@withTransaction
        if (wordId != null) {
            require(dao.folderWordLanguage(wordId) == lang)
            dao.insert(MembershipRow(folder.id, wordId))
        }
        record(event(lang, "folder").copy(folder = Folder(folder.id, folder.name, setOfNotNull(wordId))))
    }

    suspend fun deleteFolder(folderId: String) = db.withTransaction {
        val lang = dao.folderLanguage(folderId) ?: return@withTransaction
        dao.deleteFolder(folderId)
        record(event(lang, "deleteFolder").copy(folderId = folderId))
    }

    suspend fun toggle(folderId: String, wordId: String) = db.withTransaction {
        val lang = dao.folderLanguage(folderId) ?: return@withTransaction
        require(dao.folderWordLanguage(wordId) == lang)
        val kind = if (dao.remove(folderId, wordId) == 1) {
            "removeMember"
        } else {
            dao.insert(MembershipRow(folderId, wordId))
            "addMember"
        }
        record(event(lang, kind).copy(folderId = folderId, wordId = wordId))
    }

    enum class GradeResult { SAVED, STALE, NOT_DUE }

    suspend fun grade(wordId: String, rating: Int, expected: Memory? = null) = db.withTransaction {
        val old = requireNotNull(dao.memory(wordId))
        if (expected != null && expected != old) return@withTransaction GradeResult.STALE
        // The review timestamp identifies an attempt in both Room and the saved prompt.
        if (old.lastReview == System.currentTimeMillis()) delay(1)
        val now = System.currentTimeMillis()
        if ((old.lastReview != null && now <= old.lastReview) ||
            (now < old.due && expected == null) ||
            !ReviewScheduler.canStudy(old.currentPhase, old.due, now)
        ) return@withTransaction GradeResult.NOT_DUE
        val event = event(requireNotNull(dao.wordLanguage(wordId)), "grade", Instant.ofEpochMilli(now))
        val memory = ReviewScheduler.grade(old, rating, event.at)
        dao.save(MemoryRow(memory))
        record(
            event.copy(
                wordId = wordId,
                memory = memory,
                rating = rating,
                direction = memory.direction,
                algorithm = memory.algorithm,
                parameters = memory.parameters,
            ),
        )
        GradeResult.SAVED
    }
}

internal fun grammarSource(id: String) = if (id.startsWith("grammar_")) grammarPractice(id) else null

internal suspend fun StudyDao.sourcePractice(id: String): Practice {
    val lesson = grammarSource(id)
    if (lesson != null) {
        receivePractice(lesson, grammar = true)
        return lesson
    }
    return Json.decodeFromString<Practice>(requireNotNull(practice(id)))
}

// A character has its own schedule. Its source always remains the complete
// selected word, including its original sense and UTF-16 selection.
internal fun Source.card(lang: String, kanji: Kanji?) = if (kanji == null) usage else with(kanji) {
    require(lang == "ja" && glyph.codePointCount(0, glyph.length) == 1)
    require(Character.UnicodeScript.of(glyph.codePointAt(0)) == Character.UnicodeScript.HAN)
    require(glyph in usage.surface || glyph in usage.lemma)
    require(meaning.isNotBlank())
    usage.copy(lemma = glyph, sense = "kanji:$glyph", meaning = meaning)
}

internal suspend fun StudyDao.receivePractice(practice: Practice, grammar: Boolean = false) {
    require(grammar == (grammarSource(practice.id) != null))
    practice.validate()
    val payload = this.practice(practice.id)
    if (payload != null) {
        require(Json.decodeFromString<Practice>(payload) == practice) { "Reused practice ID" }
        return
    }
    // Omit absent optional fields so newly stored v1 lessons stay readable by v1 apps.
    insert(PracticeRow(practice.id, practice.lang, practice.createdAt, Json.encodeToString(practice), grammar))
}

internal suspend fun StudyDao.storeEvent(event: Event, json: Json) {
    insert(EventRow(event.id, event.lang, event.kind, event.at, json.encodeToString(event)))
}

internal fun Practice.checkSource(source: Source) {
    require(source.practiceId == id && source.line in lines.indices)
    val line = lines[source.line]
    val usage = source.usage
    if (usage in line.expressions) return
    with(usage) {
        require(sense == "manual:$id:${source.line}:$start:$end")
        require(start >= 0 && start < end && end <= line.text.length)
        require(surface.isNotBlank() && line.text.substring(start, end) == surface)
        require(lemma == surface && meaning == line.translation && baseMeaning == null)
        require(!surface.first().isLowSurrogate() && !surface.last().isHighSurrogate())
    }
}
