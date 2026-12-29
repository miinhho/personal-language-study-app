package io.github.miinhho.study.sync

import android.app.Activity
import android.content.Context
import androidx.credentials.exceptions.GetCredentialCancellationException
import androidx.credentials.exceptions.NoCredentialException
import androidx.work.BackoffPolicy
import androidx.work.Constraints
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkInfo
import androidx.work.WorkManager
import androidx.work.WorkQuery
import androidx.work.workDataOf
import com.google.firebase.firestore.FirebaseFirestoreException
import io.github.miinhho.study.BuildConfig
import io.github.miinhho.study.StudyApplication
import io.github.miinhho.study.SyncWorker
import io.github.miinhho.study.data.StudyRepository
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.launch
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull

// At most one successor is needed while a worker is running or waiting for
// connectivity. Serialize the query and enqueue through the WorkManager commit.
internal class SyncWakeups {
    private val lock = Mutex()

    suspend fun request(waiting: () -> Boolean, enqueue: () -> Unit) {
        lock.withLock {
            if (!waiting()) enqueue()
            Unit
        }
    }
}

// Observe committed events and request a successor if work remains pending.
internal suspend fun observeSyncChanges(repository: StudyRepository, schedule: suspend () -> Unit) {
    repository.eventChanges().collectLatest {
        delay(500)
        if (repository.pending(limit = 1, onlyNew = true).isNotEmpty()) schedule()
    }
}

internal class SyncStatus {
    private val message = MutableStateFlow("동기화 설정 없음")
    val text = message.asStateFlow()
    private var invalid = false

    // Scheduling and transient failures can change the activity while an
    // unresolved document still needs a successful full check.
    @Synchronized
    fun show(activity: String, fullCheckValid: Boolean? = null) {
        if (fullCheckValid != null) invalid = !fullCheckValid
        message.value = if (invalid) {
            listOf("일부 자료의 형식이나 버전을 확인하세요", activity).filter { it.isNotEmpty() }.joinToString("\n")
        } else activity
    }

    suspend fun transfer(repository: StudyRepository, relay: Relay, onlyNew: Boolean) {
        val valid = if (onlyNew) publishPending(repository, relay, onlyNew = true) else exchange(repository, relay)
        if (!valid) {
            show("", fullCheckValid = false)
            return
        }
        val activity = when {
            repository.pending(limit = 1).isNotEmpty() -> "PC 확인 대기 중"
            onlyNew -> "전송 완료"
            else -> "동기화 완료"
        }
        show(activity, fullCheckValid = if (onlyNew) null else true)
    }
}

object Sync {
    private const val NOW = "sync-now"
    private const val OUTBOX = "sync-outbox"
    private const val LOGIN = "개인 Google 계정으로 로그인"
    private const val IDENTIFY = "Google 계정 확인 필요"
    private val state = SyncStatus()
    val status = state.text
    private var session: FirebaseSession? = null
    val canConnect get() = session != null
    private val constraints = Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()
    private val lock = Mutex()
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    private val wakeups = SyncWakeups()

    internal fun start(context: StudyApplication) {
        session = try {
            FirebaseSession.create(context) ?: return
        } catch (_: IllegalStateException) {
            state.show("Firebase 초기화에 실패했습니다")
            return
        } catch (_: IllegalArgumentException) {
            state.show("Firebase 설정을 확인하세요")
            return
        }
        if (session?.access == SyncAccess.SETUP) {
            state.show(IDENTIFY)
            return
        }
        // Observe committed events, including writes made while a sync is
        // already running. A successor keeps that race from losing a wake-up.
        scope.launch {
            try {
                observeSyncChanges(context.repository.get()) { scheduleChanges(context) }
            } catch (error: CancellationException) {
                throw error
            } catch (_: Exception) {
                state.show("기기의 전송 대기 기록을 읽지 못했어요.")
            }
        }
        if (readySession() != null) schedulePeriodic(context)
    }

    private fun schedulePeriodic(context: Context) {
        val periodic = PeriodicWorkRequestBuilder<SyncWorker>(1, TimeUnit.HOURS)
            .setInitialDelay(1, TimeUnit.HOURS)
            .setConstraints(constraints)
            .build()
        WorkManager.getInstance(context).enqueueUniquePeriodicWork(
            "sync-periodic", ExistingPeriodicWorkPolicy.KEEP, periodic,
        )
    }

    suspend fun connect(activity: Activity) {
        val current = session ?: return
        if (!BuildConfig.DEBUG && current.access != SyncAccess.OWNER) {
            try {
                current.signIn(activity)
            } catch (_: GetCredentialCancellationException) {
                state.show(if (current.access == SyncAccess.SETUP) IDENTIFY else LOGIN)
                return
            } catch (_: NoCredentialException) {
                state.show("기기에 Google 계정을 추가하세요")
                return
            } catch (error: CancellationException) {
                throw error
            } catch (_: Exception) {
                state.show("로그인 실패 · 소유자 계정을 확인하세요")
                return
            }
            if (current.access == SyncAccess.SETUP) {
                state.show("계정 확인 완료 · 업데이트 후 동기화 가능")
                return
            }
            if (current.access == SyncAccess.OWNER) schedulePeriodic(activity)
        }
        schedule(activity, ExistingWorkPolicy.REPLACE)
    }

    private fun readySession(): FirebaseSession? {
        val current = session ?: return null
        when (current.access) {
            SyncAccess.OWNER -> return current
            SyncAccess.SIGN_IN -> {
                // Local workers obtain a new token from the emulator in relay().
                if (BuildConfig.DEBUG) return current
                state.show(LOGIN)
            }
            SyncAccess.SETUP -> return null
        }
        return null
    }

    internal fun refreshTopic() {
        session?.refreshTopic()
    }

    internal fun schedule(context: Context, policy: ExistingWorkPolicy = ExistingWorkPolicy.KEEP) {
        if (readySession() == null) return
        state.show("동기화 대기 중")
        WorkManager.getInstance(context).enqueueUniqueWork(NOW, policy, request())
    }

    private fun request(onlyNew: Boolean = false) = OneTimeWorkRequestBuilder<SyncWorker>()
            .setInputData(workDataOf(SyncWorker.ONLY_NEW to onlyNew))
            .setConstraints(constraints)
            .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 30, TimeUnit.SECONDS)
            .build()

    private suspend fun scheduleChanges(context: Context) {
        if (readySession() == null) return
        while (true) {
            try {
                withContext(Dispatchers.IO) {
                    val manager = WorkManager.getInstance(context)
                    val waiting = WorkQuery.Builder.fromUniqueWorkNames(listOf(OUTBOX))
                        .addStates(listOf(WorkInfo.State.ENQUEUED, WorkInfo.State.BLOCKED))
                        .build()
                    wakeups.request(
                        waiting = {
                            manager.getWorkInfos(waiting).get().isNotEmpty()
                        },
                        enqueue = {
                            state.show("동기화 대기 중")
                            manager.enqueueUniqueWork(OUTBOX, ExistingWorkPolicy.APPEND_OR_REPLACE, request(onlyNew = true))
                                .result.get()
                        },
                    )
                }
                return
            } catch (error: CancellationException) {
                throw error
            } catch (_: Exception) {
                delay(30_000)
            }
        }
    }

    internal suspend fun run(app: StudyApplication, onlyNew: Boolean): Boolean = lock.withLock {
        val current = readySession() ?: return true
        state.show("동기화 중")
        try {
            val repository = app.repository.get()
            val completed = withTimeoutOrNull(8 * 60_000L) {
                state.transfer(repository, current.relay(repository), onlyNew)
            }
            if (completed == null) state.show("연결 지연 · 자동 재시도 예정")
            completed != null
        } catch (error: CancellationException) {
            state.show("동기화 대기 중")
            throw error
        } catch (_: SyncTargetMismatch) {
            state.show("동기화 대상 불일치 · 기존 프로젝트와 소유자 설정을 확인하세요")
            true
        } catch (_: OversizedEvent) {
            state.show("전송 한도를 넘은 기록은 이 기기에 보관했어요.")
            true
        } catch (error: Exception) {
            val denied = error is FirebaseFirestoreException &&
                error.code == FirebaseFirestoreException.Code.PERMISSION_DENIED
            state.show(if (denied) "동기화 권한을 확인하세요" else "연결 실패 · 자동 재시도 예정")
            denied
        }
    }
}
