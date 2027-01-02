package io.github.miinhho.study.data

import io.github.miinhho.study.model.Event
import java.time.Instant
import java.time.ZoneId
import java.util.UUID
import kotlinx.serialization.json.Json

// Only local learning actions append to the outbox. Restore replays the original events directly.
internal class LearningTransaction(
    val dao: StudyDao,
    private val batches: BatchStore,
    val json: Json,
) {
    fun event(lang: String, kind: String, at: Instant = Instant.now()): Event {
        val day = at.atZone(ZoneId.systemDefault()).toLocalDate()
        return Event(UUID.randomUUID().toString(), lang, kind, at.toEpochMilli(), day.toString())
    }

    private fun newToken() = UUID.randomUUID().toString().replace("-", "")

    suspend fun record(event: Event) {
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
}

internal suspend fun StudyDao.storeEvent(event: Event, json: Json) {
    insert(EventRow(event.id, event.lang, event.kind, event.at, json.encodeToString(event)))
}
