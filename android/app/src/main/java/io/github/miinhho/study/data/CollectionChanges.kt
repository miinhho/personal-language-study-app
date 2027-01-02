package io.github.miinhho.study.data

import io.github.miinhho.study.data.StudyRepository.CollectionResult
import io.github.miinhho.study.data.StudyRepository.GradeResult
import io.github.miinhho.study.model.Folder
import io.github.miinhho.study.model.Kanji
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.ReviewPhase
import io.github.miinhho.study.model.ReviewScheduler
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.currentPhase
import java.time.Instant
import java.util.UUID
import kotlinx.coroutines.delay

internal suspend fun LearningTransaction.collect(source: Source, kanji: Kanji?): Pair<String, CollectionResult> {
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
    if (dao.addSource(row) == -1L) return id to CollectionResult.DUPLICATE
    record(event.copy(practiceId = practice.id, wordId = id, source = source, kanji = kanji, memory = dao.memory(id)))
    return id to if (existing == null) CollectionResult.NEW_WORD else CollectionResult.NEW_EXAMPLE
}

internal suspend fun LearningTransaction.createFolder(lang: String, name: String, wordId: String?) {
    val folder = FolderRow(UUID.randomUUID().toString(), lang, name.trim())
    require(lang == "en" || lang == "ja")
    if (folder.name.isBlank() || dao.create(folder) == -1L) return
    if (wordId != null) {
        require(dao.folderWordLanguage(wordId) == lang)
        dao.insert(MembershipRow(folder.id, wordId))
    }
    record(event(lang, "folder").copy(folder = Folder(folder.id, folder.name, setOfNotNull(wordId))))
}

internal suspend fun LearningTransaction.deleteFolder(folderId: String) {
    val lang = dao.folderLanguage(folderId) ?: return
    dao.deleteFolder(folderId)
    record(event(lang, "deleteFolder").copy(folderId = folderId))
}

internal suspend fun LearningTransaction.toggle(folderId: String, wordId: String) {
    val lang = dao.folderLanguage(folderId) ?: return
    require(dao.folderWordLanguage(wordId) == lang)
    val kind = if (dao.remove(folderId, wordId) == 1) {
        "removeMember"
    } else {
        dao.insert(MembershipRow(folderId, wordId))
        "addMember"
    }
    record(event(lang, kind).copy(folderId = folderId, wordId = wordId))
}

internal suspend fun LearningTransaction.grade(wordId: String, rating: Int, expected: Memory?): GradeResult {
    val old = requireNotNull(dao.memory(wordId))
    if (expected != null && expected != old) return GradeResult.STALE
    // The review timestamp identifies an attempt in both Room and the saved prompt.
    if (old.lastReview == System.currentTimeMillis()) delay(1)
    val now = System.currentTimeMillis()
    if ((old.lastReview != null && now <= old.lastReview) ||
        (now < old.due && expected == null) ||
        !ReviewScheduler.canStudy(old.currentPhase, old.due, now)
    ) return GradeResult.NOT_DUE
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
    return GradeResult.SAVED
}
