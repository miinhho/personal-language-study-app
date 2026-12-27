package io.github.miinhho.study.data

import androidx.room.withTransaction
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Folder
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Fsrs
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.StudyState
import io.github.miinhho.study.model.expressions
import io.github.miinhho.study.model.validate
import java.time.Instant
import java.time.ZoneId
import java.util.UUID
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.json.Json

@Singleton
class StudyRepository @Inject constructor(private val db: StudyDatabase) {
    private val dao = db.study()
    private val json = Json { encodeDefaults = true }
    private val generationChanges = Mutex()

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

    // Both tables are append-only. A rowid cursor lives only for this subscription,
    // never in persistent storage. Late arrivals can have older or equal timestamps.
    private fun <T> snapshots(
        lastRow: Flow<Long>,
        read: suspend (after: Long, through: Long) -> List<T>,
        timestamp: (T) -> Long,
    ): Flow<List<T>> = flow {
        var cursor: Long? = null
        var snapshot = emptyList<T>()
        lastRow.distinctUntilChanged().collect { through ->
            val additions = read(cursor ?: 0L, through)
            if (cursor == null || additions.isNotEmpty()) {
                // Most writes append a single current event. Only sort if the
                // new rows could interleave with the ordered history.
                val prepend = additions.size == 1 &&
                    (snapshot.isEmpty() || timestamp(additions.first()) >= timestamp(snapshot.first()))
                snapshot = buildList(additions.size + snapshot.size) {
                    addAll(additions)
                    addAll(snapshot)
                    if (!prepend) sortByDescending(timestamp)
                }
                emit(snapshot)
            }
            cursor = through
        }
    }

    fun observe(lang: String): Flow<StudyState> = combine(
        snapshots(dao.latestPracticeRow(), { after, through ->
            dao.practices(lang, after, through).map { json.decodeFromString<Practice>(it) }
        }, Practice::createdAt),
        dao.progressFor(lang).map { rows -> rows.associateBy { it.practiceId } },
        dao.words(lang).map { rows -> rows.map { it.model() } },
        dao.folders(lang).map { rows -> rows.map { it.model() } },
        snapshots(dao.latestEventRow(), { after, through ->
            dao.history(lang, after, through).map { json.decodeFromString<Event>(it) }
        }, Event::at),
    ) { practices, progress, words, folders, events ->
        StudyState(lang, practices, progress, words, folders, events)
    }.combine(dao.generationSettings()) { state, rows ->
        state.copy(generationSettings = rows.associate { it.lang to it.model() })
    }.combine(dao.unreadCounts()) { state, counts ->
        state.copy(unreadCounts = counts.associate { it.lang to it.count })
    }.flowOn(Dispatchers.Default)

    suspend fun receive(practice: Practice) {
        practice.validate()
        db.withTransaction {
            val payload = dao.practice(practice.id)
            if (payload != null) {
                require(json.decodeFromString<Practice>(payload) == practice) { "Reused practice ID" }
                return@withTransaction
            }
            dao.insert(PracticeRow(practice.id, practice.lang, practice.createdAt, json.encodeToString(practice)))
        }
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

    private suspend fun practice(id: String) = json.decodeFromString<Practice>(requireNotNull(dao.practice(id)))

    private fun event(lang: String, kind: String): Event {
        val at = Instant.now()
        val day = at.atZone(ZoneId.systemDefault()).toLocalDate()
        return Event(UUID.randomUUID().toString(), lang, kind, at.toEpochMilli(), day.toString())
    }

    private suspend fun record(event: Event) {
        dao.insert(EventRow(event.id, event.lang, event.kind, event.at, json.encodeToString(event)))
        dao.insert(OutboxRow(event.id))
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

    suspend fun bookmark(practiceId: String) = db.withTransaction {
        val event = event(practice(practiceId).lang, "bookmark")
        val old = dao.progress(practiceId) ?: Progress(practiceId)
        val progress = old.copy(savedAt = if (old.savedAt == null) event.at else null)
        dao.save(ProgressRow(progress))
        record(event.copy(practiceId = practiceId, progress = progress))
    }

    suspend fun position(practiceId: String, line: Int, offset: Int) = db.withTransaction {
        val practice = practice(practiceId)
        require(line in practice.lines.indices && offset in 0..practice.lines[line].text.length)
        require(practice.lines[line].text.getOrNull(offset)?.isLowSurrogate() != true)
        val old = dao.progress(practiceId) ?: Progress(practiceId)
        if (old.line == line && old.offset == offset) return@withTransaction
        val progress = old.copy(line = line, offset = offset)
        dao.save(ProgressRow(progress))
        record(event(practice.lang, "position").copy(practiceId = practiceId, progress = progress))
    }

    suspend fun log(practiceId: String, kind: String, line: Int, source: Source? = null) = db.withTransaction {
        val practice = practice(practiceId)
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

    private fun Practice.checkSource(source: Source) {
        require(source.practiceId == id && source.line in lines.indices)
        val line = lines[source.line]
        val usage = source.usage
        if (usage in line.expressions) return
        with(usage) {
            require(sense == "manual:$id:${source.line}:$start:$end")
            require(start >= 0 && start < end && end <= line.text.length)
            require(surface.isNotBlank() && line.text.substring(start, end) == surface)
            require(lemma == surface && meaning == line.translation)
            require(!surface.first().isLowSurrogate() && !surface.last().isHighSurrogate())
        }
    }

    suspend fun collect(source: Source): String = db.withTransaction {
        val practice = practice(source.practiceId)
        practice.checkSource(source)
        val event = event(practice.lang, "collect")
        val usage = source.usage
        val existing = dao.findWord(practice.lang, usage.lemma, usage.sense)
        val id = existing?.id ?: UUID.randomUUID().toString()
        if (existing == null) {
            dao.insert(WordRow(id, practice.lang, usage.lemma, usage.sense, usage.meaning, event.at, event.day))
            dao.save(MemoryRow(Memory(id)))
        }
        val row = SourceRow(id, practice.id, source.line, usage)
        if (dao.addSource(row) != -1L) {
            record(event.copy(practiceId = practice.id, wordId = id, source = source, memory = dao.memory(id)))
        }
        id
    }

    suspend fun createFolder(lang: String, name: String, wordId: String? = null) = db.withTransaction {
        val folder = FolderRow(UUID.randomUUID().toString(), lang, name.trim())
        require(lang == "en" || lang == "ja")
        if (folder.name.isBlank() || dao.create(folder) == -1L) return@withTransaction
        if (wordId != null) {
            require(dao.wordLanguage(wordId) == lang)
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
        require(dao.wordLanguage(wordId) == lang)
        val kind = if (dao.remove(folderId, wordId) == 1) {
            "removeMember"
        } else {
            dao.insert(MembershipRow(folderId, wordId))
            "addMember"
        }
        record(event(lang, kind).copy(folderId = folderId, wordId = wordId))
    }

    suspend fun grade(wordId: String, rating: Int) = db.withTransaction {
        val old = requireNotNull(dao.memory(wordId))
        val event = event(requireNotNull(dao.wordLanguage(wordId)), "grade")
        if (old.due > event.at) return@withTransaction
        val memory = Fsrs.grade(old, rating, event.at)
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
    }
}
