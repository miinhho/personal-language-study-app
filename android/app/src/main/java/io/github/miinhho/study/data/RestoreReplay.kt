package io.github.miinhho.study.data

import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.hasConsistentPhase
import java.time.LocalDate
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

@Serializable
private data class RestoreRecord(val practice: Practice? = null, val event: Event? = null)

// Called only inside applyRestore's transaction. Historical events must not
// trigger new IDs, current timestamps, FSRS recalculation or fresh outbox rows.
internal class RestoreReplay(private val dao: StudyDao, private val json: Json) {
    private var lastPractice: Practice? = null
    private val seenStreams = mutableSetOf<String>()
    private var activeStream: String? = null
    private var nextSequence = 1L

    suspend fun apply(records: Sequence<String>) {
        var eventsStarted = false
        for (line in records) {
            currentCoroutineContext().ensureActive()
            val record = json.decodeFromString<RestoreRecord>(line)
            if (record.practice != null) {
                require(!eventsStarted && record.event == null)
                dao.receivePractice(record.practice)
            } else {
                eventsStarted = true
                val event = requireNotNull(record.event)
                verifyOrder(event)
                replay(event)
                dao.storeEvent(event, json)
            }
        }
    }

    private fun verifyOrder(event: Event) {
        val stream = event.stream
        if (stream == null) {
            require(event.sequence == null && activeStream == null)
            return
        }
        require(stream.length == 32 && stream.all { it in '0'..'9' || it in 'a'..'f' })
        if (stream != activeStream) {
            require(seenStreams.add(stream)) { "Interleaved installations" }
            activeStream = stream
            nextSequence = 1L
        }
        require(event.sequence == nextSequence) { "Missing or duplicate event" }
        nextSequence++
    }

    private suspend fun practice(event: Event): Practice {
        val id = requireNotNull(event.practiceId)
        val practice = lastPractice?.takeIf { it.id == id }
            ?: dao.sourcePractice(id).also { lastPractice = it }
        require(practice.lang == event.lang)
        return practice
    }

    private suspend fun replay(event: Event) {
        require(event.id.isNotBlank() && event.at > 0 && (event.lang == "en" || event.lang == "ja"))
        LocalDate.parse(event.day)
        require(event.kind == "collect" || event.kanji == null)
        when (event.kind) {
            "open", "position", "bookmark", "play", "repeat", "completion" -> {
                val practice = practice(event)
                require(grammarSource(practice.id) == null)
                val progress = requireNotNull(event.progress)
                require(progress.practiceId == practice.id && progress.line in practice.lines.indices)
                val text = practice.lines[progress.line].text
                require(progress.offset in 0..text.length && text.getOrNull(progress.offset)?.isLowSurrogate() != true)
                require((progress.firstAt == null) == (progress.lastAt == null))
                if (event.kind == "open") require(progress.lastAt == event.at)
                if (event.kind == "completion" || progress.completedAt != null) require(progress.firstAt != null)
                dao.save(ProgressRow(progress))
            }
            "lookup", "collect" -> {
                val source = requireNotNull(event.source)
                practice(event).checkSource(source)
                if (event.kind == "collect") collect(event, source)
            }
            "grade" -> {
                val id = requireNotNull(event.wordId)
                require(dao.wordLanguage(id) == event.lang)
                val memory = requireNotNull(event.memory)
                require(memory.wordId == id && memory.direction == "recognition" && memory.direction == event.direction)
                require(memory.algorithm == event.algorithm && memory.parameters == event.parameters)
                require(memory.rating in 1..4 && event.rating == memory.rating && memory.lastReview == event.at)
                require(memory.hasConsistentPhase)
                require(memory.due > event.at && memory.stability > 0 && memory.difficulty in 1.0..10.0)
                dao.save(MemoryRow(memory))
            }
            "folder" -> {
                val folder = requireNotNull(event.folder)
                require(folder.name.isNotBlank() && folder.id.isNotBlank())
                require(dao.create(FolderRow(folder.id, event.lang, folder.name)) != -1L)
                for (word in folder.wordIds) {
                    require(dao.folderWordLanguage(word) == event.lang)
                    dao.insert(MembershipRow(folder.id, word))
                }
            }
            "addMember", "removeMember", "deleteFolder" -> {
                val folder = requireNotNull(event.folderId)
                require(dao.folderLanguage(folder) == event.lang)
                if (event.kind == "deleteFolder") {
                    dao.deleteFolder(folder)
                } else {
                    val word = requireNotNull(event.wordId)
                    require(dao.folderWordLanguage(word) == event.lang)
                    if (event.kind == "addMember") dao.insert(MembershipRow(folder, word))
                    else require(dao.remove(folder, word) == 1)
                }
            }
            "generation" -> {
                val settings = requireNotNull(event.generation)
                val row = GenerationRow(event.lang, settings.daily, settings.unreadLimit, event.at, event.id)
                if (dao.insertGeneration(row) == -1L) {
                    dao.updateGeneration(row.lang, row.daily, row.unreadLimit, row.at, row.id)
                }
            }
            else -> throw IllegalArgumentException("Unsupported study event")
        }
    }

    private suspend fun collect(event: Event, source: Source) {
        val id = requireNotNull(event.wordId)
        val memory = requireNotNull(event.memory)
        require(id.isNotBlank() && memory.wordId == id && memory.direction == "recognition")
        require(memory.hasConsistentPhase)
        val use = source.card(event.lang, event.kanji)
        val word = dao.restoredWord(id)
        if (word == null) {
            require(memory.lastReview == null && memory.rating == 0 && memory.due == 0L)
            dao.insert(WordRow(id, event.lang, use.lemma, use.sense, use.meaning, event.at, event.day, event.kanji != null))
            dao.save(MemoryRow(memory))
        } else {
            require(word.lang == event.lang && word.lemma == use.lemma && word.kanji == (event.kanji != null))
            val prefix = source.contextPrefix
            require(word.sense == use.sense || (prefix != null && word.sense.startsWith(prefix) && word.meaning == use.meaning))
            require(dao.memory(id) == memory)
        }
        require(dao.addSource(SourceRow(id, source.practiceId, source.line, source.usage)) != -1L)
    }
}
