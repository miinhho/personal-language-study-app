package io.github.miinhho.study.settings

import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.analytics.Ux
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.sync.SyncPhase
import io.github.miinhho.study.sync.SyncState
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged

internal enum class RestoreMode { AVAILABLE, IN_USE, REQUESTED, CANCELLED, APPLIED, FINISHED, EMPTY }

internal fun StudyRepository.restoreModes() = combine(restoreState, restoreEligible) { request, eligible ->
    when (request?.status) {
        "requested" -> RestoreMode.REQUESTED
        "cancelled" -> RestoreMode.CANCELLED
        "applied", "appliedEmpty" -> RestoreMode.APPLIED
        "finished" -> RestoreMode.FINISHED
        "empty" -> if (eligible) RestoreMode.EMPTY else RestoreMode.IN_USE
        null -> if (eligible) RestoreMode.AVAILABLE else RestoreMode.IN_USE
        else -> error("Unknown restore status")
    }
}.distinctUntilChanged()

@Composable
internal fun RestoreRoute(
    modes: Flow<RestoreMode>,
    status: SyncState,
    request: () -> Unit,
    cancel: () -> Unit,
) {
    // Keep the two Room reads local to the visible sync section.
    when (status.phase) {
        SyncPhase.DISABLED, SyncPhase.CONFIG_ERROR, SyncPhase.SIGN_IN, SyncPhase.SIGNING_IN,
        SyncPhase.NO_ACCOUNT, SyncPhase.LOGIN_FAILED, SyncPhase.WRONG_TARGET -> return
        else -> Unit
    }
    ScreenState(modes, loading = {}) { RestoreOptions(it, status, request, cancel) }
}

@Composable
internal fun RestoreOptions(
    mode: RestoreMode,
    status: SyncState,
    request: () -> Unit,
    cancel: () -> Unit,
) {
    val ready = !status.invalidDocument && when (status.phase) {
        SyncPhase.SYNCED, SyncPhase.SENT, SyncPhase.WAITING_FOR_PC -> true
        else -> false
    }
    val message = when (mode) {
        RestoreMode.AVAILABLE -> if (ready) "이전 학습 기록이 있다면 첫 실습을 열기 전에 복원하세요."
            else "동기화가 완료되면 PC에서 이전 학습 기록을 복원할 수 있어요."
        RestoreMode.IN_USE -> return
        RestoreMode.REQUESTED -> when (status.phase) {
            SyncPhase.RESTORE_APPLYING -> "기록을 저장하는 동안은 요청을 취소할 수 없어요."
            SyncPhase.INVALID -> "복원 자료를 확인할 수 없어요. 요청을 취소한 뒤 다시 요청해 주세요."
            SyncPhase.RESTORE_INCOMPLETE -> "PC를 켜고 이전 기기에서 먼저 동기화하세요. 이 기기에서 동기화를 누르면 다시 확인해요."
            else -> "복원 대기 중 · PC에서 학습 서비스를 실행해 주세요. 실습을 열거나 새 실습 설정을 보내면 복원이 취소돼요."
        }
        RestoreMode.CANCELLED -> "복원을 취소했어요. 다음 동기화 때 PC에 알려요."
        RestoreMode.APPLIED -> "이 기기에 복원했어요. 다음 동기화 때 PC에 알려요."
        RestoreMode.FINISHED -> "PC 학습 기록을 복원했어요."
        RestoreMode.EMPTY -> "복원을 마쳤지만 PC에 저장된 학습 기록은 없어요. 이전 기기의 동기화를 확인해 주세요."
    }
    val stage = if (mode == RestoreMode.REQUESTED) when (status.phase) {
        SyncPhase.RESTORE_APPLYING -> "applying"
        SyncPhase.RESTORE_INCOMPLETE -> "incomplete"
        SyncPhase.INVALID -> "invalid"
        else -> "requested"
    } else mode.name.lowercase()
    Text(
        message,
        statusExposure("$stage-$ready") {
            Ux.emit("restore_state_seen", "state" to stage, "ready" to ready)
        },
        style = MaterialTheme.typography.bodyMedium,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
    when (mode) {
        RestoreMode.AVAILABLE, RestoreMode.EMPTY -> {
            var confirming by rememberSaveable { mutableStateOf(false) }
            OutlinedButton(onClick = {
                confirming = true
                Ux.emit("restore_action", "action" to "confirm")
            }, enabled = ready) { Text("PC에서 복원") }
            if (confirming) RestoreConfirmation(ready, { confirming = false }) {
                confirming = false
                request()
            }
        }
        RestoreMode.REQUESTED -> TextButton(cancel, enabled = status.phase != SyncPhase.RESTORE_APPLYING) {
            Text("복원 요청 취소")
        }
        else -> Unit
    }
}

@Composable
internal fun RestoreConfirmation(ready: Boolean, dismiss: () -> Unit, confirm: () -> Unit) {
    AlertDialog(
        onDismissRequest = dismiss,
        title = { Text("PC에서 복원할까요?") },
        text = {
            Text(
                "PC에 동기화된 영어·일본어 실습, 단어장, 복습 기록과 새 실습 설정을 가져와요.\n\n" +
                    "기존 기기의 동기화를 먼저 마치고 PC를 켜 두세요. 복원 전에 이 기기에서 학습을 시작하면 요청이 취소돼요.",
                Modifier.verticalScroll(rememberScrollState()),
            )
        },
        dismissButton = { TextButton(dismiss) { Text("취소") } },
        confirmButton = { TextButton(confirm, enabled = ready) { Text("복원 요청") } },
    )
}
