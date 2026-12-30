package io.github.miinhho.study

import io.github.miinhho.study.analytics.Ux
import io.github.miinhho.study.analytics.UxContext
import io.github.miinhho.study.chat.ProgressCheck
import io.github.miinhho.study.data.RestoreNotice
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
import kotlinx.coroutines.withContext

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

    private suspend fun <T : Any> attempt(action: suspend () -> T): T? = try {
        action()
    } catch (e: CancellationException) {
        throw e
    } catch (error: Exception) {
        diagnostics.report(Incident.WRITE, error)
        notices.emit("저장하지 못했어요. 다시 시도해 주세요.")
        null
    }

    // The first local event can cancel a pending restore. Report it only
    // once the transaction commits, even if its originating screen has gone.
    private suspend fun <T> commit(context: UxContext, action: suspend () -> T): T {
        val notice = RestoreNotice()
        val result = withContext(notice) { action() }
        if (notice.cancelled) context.emit("restore_cancelled", "reason" to "first_local_event")
        return result
    }

    private fun <T : Any> write(
        action: suspend () -> T,
        report: suspend (UxContext, T?) -> Unit = { _, _ -> },
    ) {
        val context = Ux.snapshot()
        scope.launch {
            val result = attempt { commit(context, action) }
            report(context, result)
        }
    }

    fun requestRestore() {
        Ux.emit("restore_action", "action" to "request")
        submit {
            if (repository.requestRestore()) scheduleRestore()
            else notices.emit("이미 복원을 요청했거나 이 기기에 학습 기록이 있어요.")
        }
    }

    fun cancelRestore() {
        val context = Ux.snapshot()
        context.emit("restore_action", "action" to "cancel")
        submit {
            if (repository.cancelRestore() > 0) context.emit("restore_cancelled", "reason" to "manual")
            scheduleRestore()
        }
    }

    fun submitGeneration(lang: String, settings: GenerationSettings) =
        write({ repository.submitPlan(lang, settings) }) { context, changes ->
            val result = when {
                changes == null -> "error"
                changes.first || changes.second -> "saved"
                else -> "resent"
            }
            context.emit("generation_submission", "target_lang" to lang, "result" to result,
                "changed_daily" to changes?.first, "changed_limit" to changes?.second)
            if (changes != null) notices.emit("새 실습 설정을 저장했어요. 동기화할 때 PC로 보내요.")
        }

    fun open(id: String, line: Int?) = write({ repository.open(id, line) })

    suspend fun setCompleted(id: String, completed: Boolean): Boolean {
        val context = Ux.snapshot()
        return scope.async {
            val outcome = attempt { commit(context) { repository.completeWithResult(id, completed) } }
            val heard = when (outcome?.second) {
                null -> null
                0 -> "0"
                in 1..49 -> "1-49"
                in 50..99 -> "50-99"
                else -> "100"
            }
            context.emit("practice_completion_result", "action" to if (completed) "complete" else "undo",
                "result" to changeResult(outcome?.first), "heard_fraction_bucket" to heard)
            outcome != null
        }.await()
    }

    fun bookmark(id: String) = write({ repository.bookmark(id) }) { context, saved ->
        val action = when (saved) {
            true -> "save"
            false -> "remove"
            null -> "unknown"
        }
        context.emit("bookmark_result", "action" to action, "result" to if (saved == null) "error" else "changed")
    }

    fun position(id: String, line: Int, offset: Int, finished: Set<Int>? = null, check: ProgressCheck? = null) =
        write({ repository.position(id, line, offset, finished, check?.line) }) { _, result ->
            check?.stored(result ?: "error")
        }

    fun log(id: String, kind: String, line: Int, source: Source?) =
        write({ repository.log(id, kind, line, source) })

    private fun changeResult(changed: Boolean?) = when (changed) {
        true -> "changed"
        false -> "unchanged"
        null -> "error"
    }

    fun createFolder(lang: String, name: String, wordId: String?) =
        write({ repository.createFolder(lang, name, wordId) }) { context, result ->
            context.emit("folder_action_result", "action" to "create", "with_word" to (wordId != null),
                "result" to changeResult(result?.let { it == "created" }))
        }

    fun deleteFolder(id: String) = write({ repository.deleteFolder(id) }) { context, result ->
        context.emit("folder_action_result", "action" to "delete",
            "result" to changeResult(result?.let { it == "deleted" }))
    }

    private data class Toggle(val folder: String, val word: String, val action: String, val at: Long, val epoch: Long)
    private var lastToggle: Toggle? = null

    fun toggleMembership(folderId: String, wordId: String) =
        write({ repository.toggle(folderId, wordId) }) { context, result ->
            val action = when (result) {
                "added" -> "add_member"
                "removed" -> "remove_member"
                else -> "toggle"
            }
            if (!Ux.enabled.value || context.epoch != Ux.snapshot().epoch) return@write
            val previous = lastToggle?.takeIf { it.epoch == context.epoch }
            val now = Ux.now()
            val changed = action != "toggle"
            val reversed = changed && previous != null && previous.folder == folderId && previous.word == wordId &&
                previous.action != action && now - previous.at in 0L..3000L
            if (changed) lastToggle = Toggle(folderId, wordId, action, now, context.epoch)
            context.emit("folder_action_result", "action" to action, "result" to changeResult(if (result == null) null else changed),
                "reversed_within_3s" to reversed)
        }

    fun grade(memory: Memory, rating: Int) = grade(memory, rating) {}

    fun grade(memory: Memory, rating: Int, onResult: (StudyRepository.GradeResult?) -> Unit) =
        write({ repository.grade(memory.wordId, rating, memory) }) { _, result ->
            onResult(result)
            if (result == StudyRepository.GradeResult.NOT_DUE) {
                notices.emit("복습 시간이 아직 안 됐어요. 기기 시각을 확인해 주세요.")
            }
        }

    suspend fun collect(source: Source): String = collect(source) {}

    // Leaving chat cancels the wait for the word ID, not the submitted Room transaction.
    suspend fun collect(source: Source, onResult: (String) -> Unit): String {
        val context = Ux.snapshot()
        return scope.async {
            val result = try {
                commit(context) { repository.collectWithResult(source) }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                diagnostics.report(Incident.COLLECT, error)
                onResult("error")
                throw error
            }
            onResult(result.second)
            result.first
        }.await()
    }
}
