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
import io.github.miinhho.study.Diagnostics
import io.github.miinhho.study.Incident
import io.github.miinhho.study.StudyApplication
import io.github.miinhho.study.SyncWorker
import io.github.miinhho.study.analytics.Ux
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.diagnostics
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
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

// Anchor the delay to the first dirty commit. A stream of playback updates
// must not cancel and restart the timer. Room also signals pending work at startup.
internal suspend fun observeSyncChanges(repository: StudyRepository, schedule: suspend (Boolean) -> Unit) {
    repository.eventChanges().collect {
        if (repository.batches.dirty()) schedule(repository.batches.urgent())
    }
}

internal enum class SyncPhase {
    DISABLED, CONFIG_ERROR, SIGN_IN, SIGNING_IN, NO_ACCOUNT, LOGIN_FAILED,
    QUEUED, SYNCING, INVALID, RESTORE_APPLYING, RESTORE_INCOMPLETE, WAITING_FOR_PC, SENT, SYNCED,
    READ_FAILED, TIMEOUT, WRONG_TARGET, OVERSIZED, DENIED, RETRY,
}

internal data class SyncState(val phase: SyncPhase, val invalidDocument: Boolean = false)

internal class SyncStatus(private val reporter: Diagnostics = diagnostics) {
    private val current = MutableStateFlow(SyncState(SyncPhase.DISABLED))
    val state = current.asStateFlow()

    @Synchronized
    fun queued() {
        if (current.value.phase !in setOf(SyncPhase.SYNCING, SyncPhase.RESTORE_APPLYING)) show(SyncPhase.QUEUED)
    }

    // Scheduling and transient failures can change the activity while an
    // unresolved document still needs a successful full check.
    @Synchronized
    fun show(phase: SyncPhase, fullCheckValid: Boolean? = null) {
        current.value = SyncState(phase, fullCheckValid?.not() ?: current.value.invalidDocument)
    }

    suspend fun transfer(repository: StudyRepository, relay: Relay, onlyNew: Boolean) {
        val valid = if (onlyNew) publishPending(repository, relay, onlyNew = true) else exchange(repository, relay)
        if (!valid) {
            reporter.report(Incident.INVALID_DELIVERY)
            show(SyncPhase.INVALID, fullCheckValid = false)
            return
        }
        finish(repository, onlyNew)
    }

    suspend fun finish(repository: StudyRepository, onlyNew: Boolean) {
        val activity = when {
            repository.batches.outstanding() -> SyncPhase.WAITING_FOR_PC
            onlyNew -> SyncPhase.SENT
            else -> SyncPhase.SYNCED
        }
        show(activity, fullCheckValid = if (onlyNew) null else true)
    }
}

object Sync {
    private const val NOW = "sync-now"
    private const val OUTBOX = "sync-outbox"
    private const val URGENT = "sync-urgent"
    private val state = SyncStatus()
    internal val status = state.state
    private var session: FirebaseSession? = null
    private val constraints = Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()
    private val lock = Mutex()
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    private val wakeups = SyncWakeups()
    private val signIn = Mutex()
    private var outboxObserver: Job? = null

    internal fun start(context: StudyApplication) {
        session = try {
            FirebaseSession.create(context) ?: return
        } catch (_: IllegalStateException) {
            state.show(SyncPhase.CONFIG_ERROR)
            return
        } catch (_: IllegalArgumentException) {
            state.show(SyncPhase.CONFIG_ERROR)
            return
        }
        if (readySession() == null) return
        startSync(context)
    }

    @Synchronized
    private fun startSync(context: StudyApplication) {
        if (outboxObserver?.isActive == true) return
        // Observe committed events, including writes made while a sync is
        // already running. A successor keeps that race from losing a wake-up.
        outboxObserver = scope.launch {
            try {
                observeSyncChanges(context.repository.get()) { urgent -> scheduleChanges(context, urgent) }
            } catch (error: CancellationException) {
                throw error
            } catch (error: Exception) {
                diagnostics.report(Incident.READ, error)
                state.show(SyncPhase.READ_FAILED)
            }
        }
        schedulePeriodic(context)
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
        if (!signIn.tryLock()) return
        try {
            connectOnce(activity)
        } finally {
            signIn.unlock()
        }
    }

    private suspend fun connectOnce(activity: Activity) {
        val current = session ?: return
        if (status.value.phase in setOf(SyncPhase.SYNCING, SyncPhase.RESTORE_APPLYING)) return
        if (!BuildConfig.DEBUG && current.access != SyncAccess.OWNER) {
            val origin = Ux.snapshot()
            state.show(SyncPhase.SIGNING_IN)
            try {
                current.signIn(activity)
            } catch (_: GetCredentialCancellationException) {
                origin.emit("sign_in_result", "result" to "cancelled")
                state.show(SyncPhase.SIGN_IN)
                return
            } catch (_: NoCredentialException) {
                origin.emit("sign_in_result", "result" to "no_account")
                state.show(SyncPhase.NO_ACCOUNT)
                return
            } catch (error: CancellationException) {
                state.show(SyncPhase.SIGN_IN)
                throw error
            } catch (_: Exception) {
                origin.emit("sign_in_result", "result" to "failed")
                state.show(SyncPhase.LOGIN_FAILED)
                return
            }
            origin.emit("sign_in_result", "result" to "success")
            startSync(activity.application as StudyApplication)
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
                if (!signIn.isLocked) state.show(SyncPhase.SIGN_IN)
            }
            SyncAccess.DISABLED -> return null
        }
        return null
    }

    internal fun refreshTopic() {
        session?.refreshTopic()
    }

    internal fun schedule(context: Context, policy: ExistingWorkPolicy = ExistingWorkPolicy.KEEP) {
        if (readySession() == null) return
        state.queued()
        WorkManager.getInstance(context).enqueueUniqueWork(NOW, policy, request())
    }

    internal fun scheduleRestore(context: Context) = schedule(context, ExistingWorkPolicy.REPLACE)

    private fun request(onlyNew: Boolean = false, poll: Boolean = false, defer: Boolean = false) =
        OneTimeWorkRequestBuilder<SyncWorker>()
            .setInputData(workDataOf(SyncWorker.ONLY_NEW to onlyNew, SyncWorker.RESTORE_POLL to poll))
            .apply { if (defer) setInitialDelay(5, TimeUnit.MINUTES) }
            .apply { if (poll) setInitialDelay(30, TimeUnit.SECONDS) }
            .setConstraints(constraints)
            .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 30, TimeUnit.SECONDS)
            .build()

    private suspend fun scheduleChanges(context: Context, urgent: Boolean) {
        if (readySession() == null) return
        // A completion or generation setting can pass a queued timer without
        // cancelling a worker already posting another immutable batch.
        val name = if (urgent) URGENT else OUTBOX
        while (true) {
            try {
                withContext(Dispatchers.IO) {
                    val manager = WorkManager.getInstance(context)
                    val waiting = WorkQuery.Builder.fromUniqueWorkNames(listOf(name))
                        .addStates(listOf(WorkInfo.State.ENQUEUED, WorkInfo.State.BLOCKED))
                        .build()
                    wakeups.request(
                        waiting = {
                            manager.getWorkInfos(waiting).get().isNotEmpty()
                        },
                        enqueue = {
                            state.queued()
                            manager.enqueueUniqueWork(name, ExistingWorkPolicy.APPEND_OR_REPLACE, request(onlyNew = true, defer = !urgent))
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

    internal suspend fun run(app: StudyApplication, onlyNew: Boolean, poll: Boolean): Boolean = lock.withLock {
        val current = readySession() ?: return true
        try {
            val repository = app.repository.get()
            // Manual sync, FCM or an urgent worker may already have flushed the timer.
            if (onlyNew && !repository.batches.dirty()) {
                if (status.value.phase == SyncPhase.QUEUED) state.finish(repository, onlyNew = true)
                return true
            }
            val restoring = !onlyNew && repository.restoreRequest()?.status in
                setOf("requested", "cancelled", "applied", "appliedEmpty")
            if (poll && !restoring) return true
            state.show(SyncPhase.SYNCING)
            val completed = withTimeoutOrNull(8 * 60_000L) {
                val relay = current.relay(repository)
                if (!restoring) {
                    state.transfer(repository, relay, onlyNew)
                    return@withTimeoutOrNull true
                }
                // A full exchange is still required when a local edit cancelled a restore.
                val valid = exchange(repository, relay)
                val result = restore(repository, relay.restores, app.cacheDir) { state.show(SyncPhase.RESTORE_APPLYING) }
                when (result) {
                    RestoreResult.COMPLETE -> {
                        if (valid) state.finish(repository, onlyNew = false)
                        else state.show(SyncPhase.INVALID, fullCheckValid = false)
                        true
                    }
                    RestoreResult.WAITING, RestoreResult.INCOMPLETE -> {
                        state.show(if (result == RestoreResult.INCOMPLETE) SyncPhase.RESTORE_INCOMPLETE else SyncPhase.WAITING_FOR_PC)
                        // A sleeping PC must not put app starts or FCM wakeups into backoff.
                        if (!poll) {
                            WorkManager.getInstance(app).enqueueUniqueWork(
                                SyncWorker.RESTORE_POLL, ExistingWorkPolicy.KEEP, request(poll = true),
                            )
                        }
                        !poll
                    }
                    RestoreResult.INVALID -> {
                        diagnostics.report(Incident.INVALID_DELIVERY)
                        state.show(SyncPhase.INVALID, fullCheckValid = false)
                        true
                    }
                }
            }
            if (completed == null) state.show(SyncPhase.TIMEOUT)
            completed == true
        } catch (error: CancellationException) {
            state.show(SyncPhase.QUEUED)
            throw error
        } catch (_: PCRecoveryPending) {
            state.show(SyncPhase.WAITING_FOR_PC)
            true
        } catch (_: SyncTargetMismatch) {
            state.show(SyncPhase.WRONG_TARGET)
            true
        } catch (_: OversizedEvent) {
            diagnostics.report(Incident.OVERSIZED_EVENT)
            state.show(SyncPhase.OVERSIZED)
            true
        } catch (error: Exception) {
            diagnostics.report(Incident.SYNC, error)
            val denied = error is FirebaseFirestoreException &&
                error.code == FirebaseFirestoreException.Code.PERMISSION_DENIED
            state.show(if (denied) SyncPhase.DENIED else SyncPhase.RETRY)
            denied
        }
    }
}
