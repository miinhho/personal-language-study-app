package io.github.miinhho.study

import android.app.Activity
import android.content.Context
import androidx.credentials.exceptions.GetCredentialCancellationException
import androidx.credentials.exceptions.NoCredentialException
import androidx.work.BackoffPolicy
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import com.google.firebase.firestore.FirebaseFirestoreException
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull

object Sync {
    private const val LOGIN = "개인 Google 계정으로 로그인"
    private val state = MutableStateFlow("동기화 설정 없음")
    val status = state.asStateFlow()
    private var session: FirebaseSession? = null
    private val constraints = Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()
    private val lock = Mutex()

    internal fun start(context: Context) {
        session = try {
            FirebaseSession.create(context) ?: return
        } catch (_: IllegalStateException) {
            state.value = "Firebase 초기화에 실패했습니다"
            return
        } catch (_: IllegalArgumentException) {
            state.value = "Firebase 설정을 확인하세요"
            return
        }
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
        if (!BuildConfig.DEBUG && !current.signedIn) {
            try {
                current.signIn(activity)
            } catch (_: GetCredentialCancellationException) {
                state.value = LOGIN
                return
            } catch (_: NoCredentialException) {
                state.value = "기기에 Google 계정을 추가하세요"
                return
            } catch (error: CancellationException) {
                throw error
            } catch (_: Exception) {
                state.value = "로그인 실패 · 소유자 계정을 확인하세요"
                return
            }
        }
        schedule(activity, ExistingWorkPolicy.REPLACE)
    }

    internal fun refreshTopic() {
        session?.refreshTopic()
    }

    internal fun schedule(context: Context, policy: ExistingWorkPolicy = ExistingWorkPolicy.KEEP) {
        val current = session ?: return
        if (!BuildConfig.DEBUG && !current.signedIn) {
            state.value = LOGIN
            return
        }
        state.value = "동기화 대기 중"
        val request = OneTimeWorkRequestBuilder<SyncWorker>()
            .setConstraints(constraints)
            .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 30, TimeUnit.SECONDS)
            .build()
        WorkManager.getInstance(context).enqueueUniqueWork("sync-now", policy, request)
    }

    internal suspend fun run(app: StudyApplication): Boolean = lock.withLock {
        val current = session ?: return true
        if (!BuildConfig.DEBUG && !current.signedIn) {
            state.value = LOGIN
            return true
        }
        state.value = "동기화 중"
        try {
            val repository = app.repository.get()
            val valid = withTimeoutOrNull(8 * 60_000L) {
                exchange(repository, current.relay())
            }
            state.value = when (valid) {
                true -> if (repository.pending(limit = 1).isEmpty()) "동기화 완료" else "PC 확인 대기 중"
                false -> "일부 자료의 형식이나 버전을 확인하세요"
                null -> "연결 지연 · 자동 재시도 예정"
            }
            valid != null
        } catch (error: CancellationException) {
            state.value = "동기화 대기 중"
            throw error
        } catch (error: Exception) {
            val denied = error is FirebaseFirestoreException &&
                error.code == FirebaseFirestoreException.Code.PERMISSION_DENIED
            state.value = if (denied) "동기화 권한을 확인하세요" else "연결 실패 · 자동 재시도 예정"
            denied
        }
    }
}

class SyncWorker(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result =
        if (Sync.run(applicationContext as StudyApplication)) Result.success() else Result.retry()
}

class StudyMessagingService : FirebaseMessagingService() {
    override fun onNewToken(token: String) = Sync.refreshTopic()
    override fun onMessageReceived(message: RemoteMessage) = Sync.schedule(this)
    override fun onDeletedMessages() = Sync.schedule(this)
}
