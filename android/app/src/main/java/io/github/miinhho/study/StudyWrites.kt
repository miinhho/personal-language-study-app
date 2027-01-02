package io.github.miinhho.study

import io.github.miinhho.study.analytics.Collected
import io.github.miinhho.study.analytics.CompletionChanged
import io.github.miinhho.study.analytics.Graded
import io.github.miinhho.study.analytics.KanjiExposure
import io.github.miinhho.study.analytics.VisitStart
import io.github.miinhho.study.model.Kanji
import io.github.miinhho.study.analytics.CollectionOutcome
import io.github.miinhho.study.analytics.GradeOutcome
import io.github.miinhho.study.analytics.UxContext
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Source
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.launch

// Screen lifetimes govern reads. A submitted Room transaction survives leaving the destination.
internal class StudyWrites(
    private val repository: StudyRepository,
    private val scope: CoroutineScope,
    private val scheduleRestore: suspend () -> Unit,
) {
    private val notices = MutableSharedFlow<String>(extraBufferCapacity = 1)
    val messages = notices.asSharedFlow()

    fun submit(action: suspend () -> Unit) {
        scope.launch { attempt(action) }
    }

    private suspend fun attempt(action: suspend () -> Unit): Boolean = try {
        action()
        true
    } catch (e: CancellationException) {
        throw e
    } catch (error: Exception) {
        diagnostics.report(Incident.WRITE, error)
        notices.emit("저장하지 못했어요. 다시 시도해 주세요.")
        false
    }

    fun requestRestore() = submit {
        if (repository.requestRestore()) scheduleRestore()
        else notices.emit("이미 복원을 요청했거나 이 기기에 학습 기록이 있어요.")
    }

    fun cancelRestore() = submit {
        repository.cancelRestore()
        scheduleRestore()
    }

    fun submitGeneration(lang: String, settings: GenerationSettings) = submit {
        repository.changeGeneration(lang, sendUnchanged = true) { settings }
        notices.emit("새 실습 설정을 저장했어요. 동기화할 때 PC로 보내요.")
    }

    fun open(id: String, line: Int?) = submit { repository.open(id, line) }
    suspend fun setCompleted(id: String, completed: Boolean, visit: UxContext? = null): Boolean = scope.async {
        attempt {
            if (repository.setCompleted(id, completed)) visit?.emit(CompletionChanged(completed))
        }
    }.await()
    fun bookmark(id: String) = submit { repository.bookmark(id) }
    fun position(id: String, line: Int, offset: Int, finished: Set<Int>? = null) = submit {
        repository.position(id, line, offset, finished)
    }
    fun log(id: String, kind: String, line: Int, source: Source?) = submit {
        repository.log(id, kind, line, source)
    }

    fun createFolder(lang: String, name: String, wordId: String?) = submit {
        repository.createFolder(lang, name, wordId)
    }
    fun deleteFolder(id: String) = submit { repository.deleteFolder(id) }
    fun toggleMembership(folderId: String, wordId: String) = submit { repository.toggle(folderId, wordId) }
    fun grade(memory: Memory, rating: Int, visit: UxContext? = null) = submit {
        fun record(outcome: GradeOutcome) {
            visit?.start?.reviewType?.let { visit.emit(Graded(outcome, it, rating)) }
        }
        val result = try {
            repository.grade(memory.wordId, rating, memory)
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (error: Exception) {
            record(GradeOutcome.Error)
            throw error
        }
        record(when (result) {
            StudyRepository.GradeResult.SAVED -> GradeOutcome.Saved
            StudyRepository.GradeResult.STALE -> GradeOutcome.Stale
            StudyRepository.GradeResult.NOT_DUE -> GradeOutcome.NotDue
        })
        if (result == StudyRepository.GradeResult.NOT_DUE) {
            notices.emit("복습 시간이 아직 안 됐어요. 기기 시각을 확인해 주세요.")
        }
    }

    suspend fun collectKanji(
        source: Source, glyph: String, meaning: String, exposure: KanjiExposure?, detail: Boolean,
    ) = collectItem(source, Kanji(glyph, meaning)) { exposure?.result(detail, it) }

    suspend fun collect(source: Source, visit: UxContext? = null) = collectItem(source, null) { outcome ->
        if (visit != null) {
            val origin = when (visit.start) {
                VisitStart.Grammar, VisitStart.GrammarExample -> "grammar"
                else -> "practice"
            }
            val kind = when {
                source.usage.sense.startsWith("chunk:") -> "chunk"
                source.usage.sense.startsWith("manual:") -> "manual"
                else -> "word"
            }
            visit.emit(Collected(outcome, origin, kind))
        }
    }

    // Report the transaction result even if navigation already disposed the originating page.
    private suspend fun collectItem(
        source: Source, kanji: Kanji?, record: (CollectionOutcome) -> Unit,
    ): String = scope.async {
        val result = try {
            repository.collectWithResult(source, kanji)
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (error: Exception) {
            diagnostics.report(Incident.COLLECT, error)
            record(CollectionOutcome.Error)
            throw error
        }
        record(when (result.second) {
            StudyRepository.CollectionResult.NEW_WORD -> CollectionOutcome.NewWord
            StudyRepository.CollectionResult.NEW_EXAMPLE -> CollectionOutcome.NewExample
            StudyRepository.CollectionResult.DUPLICATE -> CollectionOutcome.Duplicate
        })
        result.first
    }.await()
}
