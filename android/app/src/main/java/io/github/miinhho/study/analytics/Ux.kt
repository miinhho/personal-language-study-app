package io.github.miinhho.study.analytics

import android.app.Application
import android.content.SharedPreferences
import com.posthog.PostHogInterface
import io.github.miinhho.study.BuildConfig
import java.io.File
import java.util.UUID
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

internal data class UxContext(
    val screen: String,
    val lang: String,
    val visitId: String,
    val view: Int,
    val started: Long,
    val epoch: Long,
) {
    fun emit(name: String, vararg props: Pair<String, Any?>) = Ux.record(this, name, props)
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
    @Volatile private var current = UxContext("", "", "", 0, 0, 0)
    private var readyFor: UxContext? = null

    fun now() = TimeUnit.NANOSECONDS.toMillis(System.nanoTime())
    fun id() = UUID.randomUUID().toString()
    fun bucket(n: Int) = when {
        n <= 0 -> "0"
        n == 1 -> "1"
        n <= 5 -> "2-5"
        n <= 20 -> "6-20"
        else -> "21+"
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
        val wasReady = readyFor == current
        current = current.copy(epoch = epoch, view = if (current.screen.isEmpty()) 0 else 1, started = now())
        readyFor = if (wasReady) current else null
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
        val client = studyClient(app, installation) { generation == epoch }
        synchronized(this) {
            sdk = client
            pending.value = false
            consent.value = true
            if (current.screen.isNotEmpty()) {
                current.emit("screen_viewed", "entry" to if (generation == 0L) lastEntry else "opt_in")
                if (readyFor == current) current.emit("screen_ready", "state" to lastState)
            }
        }
    }

    fun snapshot() = current
    fun emit(name: String, vararg props: Pair<String, Any?>) = current.emit(name, *props)

    @Synchronized
    fun show(screen: String, lang: String, visit: String, entry: String) {
        val old = current
        if (old.visitId == visit && old.screen == screen && old.lang == lang) return
        lastEntry = entry
        current = UxContext(screen, lang, visit, old.view + 1, now(), epoch)
        emit("screen_viewed", "from" to old.screen.ifEmpty { "launch" }, "entry" to entry)
    }

    private var lastEntry = "launch"
    private var lastState = ""
    @Synchronized
    fun ready(state: String) {
        val success = state != "error"
        val view = current
        if (readyFor == view) return
        val recovered = readyFor?.visitId == view.visitId && readyFor?.view == view.view
        lastState = state
        if (success) readyFor = view
        else if (recovered) return else readyFor = view.copy(started = -1)
        view.emit("screen_ready", "state" to state,
            "load_ms" to now() - view.started, "recovered" to recovered)
    }

    fun record(context: UxContext, name: String, fields: Array<out Pair<String, Any?>>) {
        if (saving.value && epoch > 0 || !enabled.value || context.epoch != epoch || context.screen.isEmpty()) return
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
