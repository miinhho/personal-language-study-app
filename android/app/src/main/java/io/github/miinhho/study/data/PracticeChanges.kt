package io.github.miinhho.study.data

import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Source

private suspend fun LearningTransaction.practice(id: String): Practice {
    require(grammarSource(id) == null)
    return json.decodeFromString<Practice>(requireNotNull(dao.practice(id)))
}

internal suspend fun LearningTransaction.open(practiceId: String, line: Int?) {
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

internal suspend fun LearningTransaction.setCompleted(practiceId: String, completed: Boolean): Boolean {
    val old = requireNotNull(dao.progress(practiceId))
    require(old.firstAt != null)
    if ((old.completedAt != null) == completed) return false

    val event = event(practice(practiceId).lang, "completion")
    val progress = old.copy(completedAt = if (completed) event.at else null)
    dao.save(ProgressRow(progress))
    record(event.copy(practiceId = practiceId, progress = progress))
    return true
}

internal suspend fun LearningTransaction.bookmark(practiceId: String) {
    val event = event(practice(practiceId).lang, "bookmark")
    val old = dao.progress(practiceId) ?: Progress(practiceId)
    val progress = old.copy(savedAt = if (old.savedAt == null) event.at else null)
    dao.save(ProgressRow(progress))
    record(event.copy(practiceId = practiceId, progress = progress))
}

internal suspend fun LearningTransaction.position(practiceId: String, line: Int, offset: Int, finished: Set<Int>?) {
    val practice = practice(practiceId)
    require(line in practice.lines.indices && offset in 0..practice.lines[line].text.length)
    require(practice.lines[line].text.getOrNull(offset)?.isLowSurrogate() != true)
    val old = dao.progress(practiceId) ?: Progress(practiceId)
    val progress = old.copy(line = line, offset = offset, finishedLines = finished ?: old.finishedLines)
    if (old == progress) return
    dao.save(ProgressRow(progress))
    if (old.line != line || old.offset != offset) {
        record(event(practice.lang, "position").copy(practiceId = practiceId, progress = progress))
    }
}

internal suspend fun LearningTransaction.log(practiceId: String, kind: String, line: Int, source: Source?) {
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
