package io.github.miinhho.study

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
    suspend fun setCompleted(id: String, completed: Boolean): Boolean = scope.async {
        attempt { repository.setCompleted(id, completed) }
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
    fun grade(memory: Memory, rating: Int) = submit {
        if (repository.grade(memory.wordId, rating, memory) == StudyRepository.GradeResult.NOT_DUE) {
            notices.emit("복습 시간이 아직 안 됐어요. 기기 시각을 확인해 주세요.")
        }
    }

    // Leaving chat cancels the wait for the word ID, not the submitted Room transaction.
    suspend fun collect(source: Source): String = scope.async {
        try {
            repository.collect(source)
        } catch (error: Exception) {
            diagnostics.report(Incident.COLLECT, error)
            throw error
        }
    }.await()
}
