package io.github.miinhho.study.analytics

import android.app.Application
import android.content.SharedPreferences
import io.github.miinhho.study.BuildConfig
import java.io.File
import java.util.Date
import java.util.UUID
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

internal data class UxContext(
    val lang: String,
    val visitId: String,
    val epoch: Long,
    val start: VisitStart? = null,
    private val send: (UxContext, StudyEvent) -> Unit,
) {
    fun emit(event: StudyEvent) = send(this, event)
}

internal interface StudyTransport {
    fun capture(context: UxContext, event: StudyEvent, at: Date)
    fun revoke()
}

internal val Ux = AnalyticsConsent(
    available = BuildConfig.PRIVATE_DISTRIBUTION && BuildConfig.POSTHOG_TOKEN.isNotBlank() &&
        BuildConfig.POSTHOG_HOST.isNotBlank(),
    worker = CoroutineScope(SupervisorJob() + Dispatchers.IO.limitedParallelism(1)),
    connect = ::studyClient,
)

internal class AnalyticsConsent(
    val available: Boolean,
    private val worker: CoroutineScope,
    private val connect: (Application, String, () -> Boolean) -> StudyTransport,
) {
    private val consent = MutableStateFlow(false)
    private val pending = MutableStateFlow(available)
    val saving = pending.asStateFlow()
    private val failure = MutableStateFlow(false)
    val failed = failure.asStateFlow()
    val enabled = consent.asStateFlow()
    private lateinit var app: Application
    private val prefs get() = app.getSharedPreferences("study_analytics", 0)
    private var transport: StudyTransport? = null
    @Volatile private var epoch = 0L

    fun id() = UUID.randomUUID().toString()

    @Synchronized
    fun visit(lang: String, id: String): UxContext? {
        val generation = epoch
        if (!enabled.value || saving.value) return null
        return UxContext(lang, id, generation, send = ::record)
    }

    fun initialize(application: Application) {
        app = application
        // Retry cleanup on every launch, independently of SDK availability and consent.
        worker.launch { runCatching { discardLegacyReplay(app.cacheDir, prefs) } }
        if (!available) return
        configure {
            val installation = prefs.getString("installation", null)
            if (installation == null) clearQueue()
            else {
                // Retry cleanup if a previous process stopped between mkdirs and the stream hook.
                File(app.cacheDir, "study-analytics").listFiles()?.forEach {
                    if (it.name != installation) clearAnalyticsDirectory(it)
                }
                open(installation, 0)
            }
        }
    }

    private fun configure(action: () -> Unit) {
        pending.value = true
        worker.launch {
            failure.value = runCatching(action).isFailure
            pending.value = false
        }
    }

    @Synchronized
    fun setEnabled(value: Boolean) {
        if (!available || !::app.isInitialized || pending.value || (consent.value == value && !failure.value)) return
        val generation = ++epoch
        configure {
            if (value) {
                val installation = id()
                prefs.persist { putString("installation", installation) }
                try {
                    open(installation, generation)
                } catch (e: Exception) {
                    prefs.persist { clear() }
                    throw e
                }
            } else {
                val removal = runCatching { prefs.persist { clear() } }
                val old = transport
                transport = null
                runCatching { old?.revoke() }
                consent.value = false
                clearQueue()
                removal.getOrThrow()
            }
        }
    }

    private fun clearQueue() {
        clearAnalyticsDirectory(File(app.cacheDir, "study-analytics"))
    }

    private fun open(installation: String, generation: Long) {
        try {
            transport = connect(app, installation) { generation == epoch }
            consent.value = true
        } catch (e: Exception) {
            ++epoch
            throw e
        }
    }

    private fun record(context: UxContext, event: StudyEvent) {
        if (!enabled.value || context.epoch != epoch) return
        val at = Date()
        worker.launch {
            if (context.epoch != epoch || !enabled.value) return@launch
            runCatching { transport?.capture(context, event, at) }
        }
    }
}

// KTX edit(commit = true) discards the disk write result. Consent changes must surface failures.
@android.annotation.SuppressLint("UseKtx")
private inline fun SharedPreferences.persist(change: SharedPreferences.Editor.() -> Unit) {
    check(edit().apply(change).commit())
}

// A delayed SDK write and the consent worker may both try to remove this directory.
@Synchronized
internal fun clearAnalyticsDirectory(directory: File) {
    if (directory.exists()) check(directory.deleteRecursively())
}

// v0.1.10 stored snapshots separately from the opt-in record and offline study events.
internal fun discardLegacyReplay(cacheDir: File, prefs: SharedPreferences) {
    val dir = File(cacheDir, "study-analytics/replay")
    if (dir.exists()) check(dir.deleteRecursively())
    if (prefs.contains("replay")) prefs.persist { remove("replay") }
}
