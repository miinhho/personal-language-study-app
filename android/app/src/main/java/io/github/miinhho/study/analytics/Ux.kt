package io.github.miinhho.study.analytics

import android.app.Application
import android.content.SharedPreferences
import com.posthog.PostHogInterface
import io.github.miinhho.study.BuildConfig
import java.io.File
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
    private val send: (UxContext, String, Array<out Pair<String, Any>>) -> Unit = Ux::record,
) {
    fun emit(name: String, vararg props: Pair<String, Any>) = send(this, name, props)
}

internal object Ux {
    val available = BuildConfig.PRIVATE_DISTRIBUTION && BuildConfig.POSTHOG_TOKEN.isNotBlank() &&
        BuildConfig.POSTHOG_HOST.isNotBlank()
    private val consent = MutableStateFlow(false)
    private val pending = MutableStateFlow(available)
    val saving = pending.asStateFlow()
    private val failure = MutableStateFlow(false)
    val failed = failure.asStateFlow()
    val enabled = consent.asStateFlow()
    private val worker = CoroutineScope(SupervisorJob() + Dispatchers.IO.limitedParallelism(1))
    private lateinit var app: Application
    private val prefs get() = app.getSharedPreferences("study_analytics", 0)
    private var sdk: PostHogInterface? = null
    @Volatile private var epoch = 0L

    fun id() = UUID.randomUUID().toString()

    fun visit(lang: String, id: String): UxContext? {
        val generation = epoch
        if (!enabled.value || saving.value) return null
        return UxContext(lang, id, generation)
    }

    fun initialize(application: Application) {
        app = application
        // Retry cleanup on every launch, independently of SDK availability and consent.
        worker.launch { runCatching { discardLegacyReplay(app.cacheDir, prefs) } }
        if (!available) return
        configure {
            val installation = prefs.getString("installation", null)
            if (installation != null) open(installation, 0) else clearQueue()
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
                check(prefs.edit().putString("installation", installation).commit())
                try {
                    open(installation, generation)
                } catch (e: Exception) {
                    prefs.edit().clear().commit()
                    throw e
                }
            } else {
                val removed = runCatching { prefs.edit().clear().commit() }.getOrDefault(false)
                val old = sdk
                sdk = null
                runCatching { old?.optOut() }
                runCatching { old?.endSession() }
                runCatching { old?.close() }
                consent.value = false
                clearQueue()
                check(removed)
            }
        }
    }

    private fun clearQueue() {
        val dir = File(app.cacheDir, "study-analytics")
        if (dir.exists()) check(dir.deleteRecursively())
    }

    private fun open(installation: String, generation: Long) {
        sdk = studyClient(app, installation) { generation == epoch }
        consent.value = true
    }

    fun record(context: UxContext, name: String, fields: Array<out Pair<String, Any>>) {
        if (!enabled.value || context.epoch != epoch) return
        val at = java.util.Date()
        worker.launch {
            if (context.epoch != epoch || !enabled.value) return@launch
            runCatching {
                val properties = eventProperties(context, fields)
                sdk?.capture(name, properties = properties, timestamp = at)
            }
        }
    }
}

// v0.1.10 stored snapshots separately from the opt-in record and offline study events.
internal fun discardLegacyReplay(cacheDir: File, prefs: SharedPreferences) {
    val dir = File(cacheDir, "study-analytics/replay")
    if (dir.exists()) check(dir.deleteRecursively())
    if (prefs.contains("replay")) check(prefs.edit().remove("replay").commit())
}
