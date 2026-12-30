package io.github.miinhho.study.settings

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.miinhho.study.analytics.Ux
import io.github.miinhho.study.analytics.exposureModifier
import io.github.miinhho.study.sync.SyncPhase
import io.github.miinhho.study.sync.SyncState

// LazyColumn may compose a section before it reaches the viewport. Only count
// a new status after it stays visible, and never while the app is backgrounded.
@Composable
internal fun statusExposure(status: String, record: () -> Unit): Modifier {
    val enabled by Ux.enabled.collectAsStateWithLifecycle()
    if (!enabled) return Modifier
    var seen by rememberSaveable(status) { mutableStateOf<String?>(null) }
    return exposureModifier(status) {
        val context = Ux.snapshot()
        val key = "${context.visitId}:$status"
        if (context.screen == "settings" && seen != key) {
            seen = key
            record()
        }
    }
}

@Composable
internal fun SyncOptions(status: SyncState, openSync: Boolean = false, connect: () -> Unit) {
    Section("자료와 학습 기록")
    val phase = status.phase
    val message = when (phase) {
        SyncPhase.DISABLED -> "동기화 설정 없음"
        SyncPhase.CONFIG_ERROR -> "Firebase 설정을 확인하세요"
        SyncPhase.SIGN_IN -> "로그인하면 동기화하거나 이전 학습 기록을 PC에서 복원할 수 있어요."
        SyncPhase.SIGNING_IN -> "로그인 중"
        SyncPhase.NO_ACCOUNT -> "기기에 Google 계정을 추가하세요"
        SyncPhase.LOGIN_FAILED -> "로그인 실패\n소유자 계정을 확인하세요"
        SyncPhase.QUEUED -> "동기화 대기 중"
        SyncPhase.SYNCING -> "동기화 중"
        SyncPhase.INVALID -> ""
        SyncPhase.WAITING_FOR_PC -> "PC 확인 대기 중"
        SyncPhase.RESTORE_INCOMPLETE -> "PC의 학습 기록이 불완전해 복원을 보류했어요."
        SyncPhase.RESTORE_APPLYING -> "PC 학습 기록을 기기에 저장하고 있어요."
        SyncPhase.SENT -> "전송 완료"
        SyncPhase.SYNCED -> "동기화 완료"
        SyncPhase.READ_FAILED -> "기기의 전송 대기 기록을 읽지 못했어요."
        SyncPhase.TIMEOUT -> "연결 지연\n자동 재시도 예정"
        SyncPhase.WRONG_TARGET -> "동기화 대상 불일치\n기존 프로젝트와 소유자 설정을 확인하세요"
        SyncPhase.OVERSIZED -> "전송 한도를 넘은 기록은 이 기기에 보관했어요."
        SyncPhase.DENIED -> "동기화 권한을 확인하세요"
        SyncPhase.RETRY -> "연결 실패\n자동 재시도 예정"
    }
    val signIn = when (phase) {
        SyncPhase.SIGN_IN, SyncPhase.SIGNING_IN, SyncPhase.NO_ACCOUNT, SyncPhase.LOGIN_FAILED -> true
        else -> false
    }
    val enabled = when (phase) {
        SyncPhase.DISABLED, SyncPhase.CONFIG_ERROR, SyncPhase.SIGNING_IN, SyncPhase.SYNCING,
        SyncPhase.RESTORE_APPLYING -> false
        else -> true
    }
    val description = if (status.invalidDocument) {
        "일부 자료의 형식이나 버전을 확인하세요\n$message".trimEnd()
    } else message
    val stage = phase.name.lowercase()
    Row(verticalAlignment = Alignment.CenterVertically) {
        Text(
            description,
            Modifier.weight(1f).then(statusExposure("$stage-${status.invalidDocument}") {
                Ux.emit("sync_status_seen", "phase" to stage, "invalid_document" to status.invalidDocument)
            }),
            fontSize = 13.sp, lineHeight = 20.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        TextButton(onClick = {
            Ux.emit(
                "sync_action",
                "action" to if (signIn) "connect" else "manual",
                "phase" to stage,
                "entry" to if (openSync) "empty_shortcut" else "settings",
                "invalid_document" to status.invalidDocument,
            )
            connect()
        }, enabled = enabled) { Text(if (signIn) "Google 로그인" else "동기화") }
    }
}

@Composable
internal fun DictionarySources() {
    Section("어휘 자료 출처")
    Text("사전의 뜻을 바탕으로 문맥에 맞게 풀이했어요.", style = MaterialTheme.typography.bodyMedium)
    SourceLink("Open English WordNet Community", "https://en-word.net/")
    SourceLink("CC BY 4.0", "https://creativecommons.org/licenses/by/4.0/")
    SourceLink("JMdict", "https://www.edrdg.org/jmdict/j_jmdict.html")
    Text("© James William Breen & Electronic Dictionary Research and Development Group", fontSize = 13.sp)
    SourceLink("EDRDG 이용 조건 · CC BY-SA 4.0", "https://www.edrdg.org/edrdg/licence.html")
}

@Composable
private fun SourceLink(label: String, url: String) {
    val links = LocalUriHandler.current
    var unavailable by rememberSaveable(url) { mutableStateOf(false) }
    TextButton(onClick = {
        Ux.emit("source_link_action")
        unavailable = try {
            links.openUri(url)
            false
        } catch (_: IllegalArgumentException) {
            true
        }
    }) { Text(label) }
    if (unavailable) {
        Text("링크를 열 수 없어요. 아래 주소를 복사해 주세요.", style = MaterialTheme.typography.bodyMedium)
        SelectionContainer { Text(url, style = MaterialTheme.typography.bodyMedium) }
    }
}
