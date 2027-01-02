package io.github.miinhho.study.analytics

import android.app.Application
import com.posthog.PersonProfiles
import com.posthog.PostHogEncryption
import com.posthog.PostHogEvent
import com.posthog.android.PostHogAndroid
import com.posthog.android.PostHogAndroidConfig
import io.github.miinhho.study.BuildConfig
import java.io.File
import java.io.IOException
import java.io.InputStream
import java.io.OutputStream
import java.util.UUID
import okhttp3.OkHttpClient

internal fun eventProperties(
    context: UxContext,
    fields: Map<String, Any>,
): Map<String, Any> {
    return fields + mapOf(
        "product" to "study_android", "environment" to "production",
        "app_version" to BuildConfig.VERSION_NAME, "schema_version" to 3,
        "lang" to context.lang, "visit_id" to context.visitId,
    )
}

internal fun filterEvent(event: PostHogEvent, installation: String): PostHogEvent? {
    val fields = safeFields(event.event, event.properties.orEmpty()) ?: return null
    // Rebuild after SDK enrichment. No user properties, device attributes or Firebase identifiers.
    val clean = fields.toMutableMap()
    // A saved Compose back stack may outlive consent. Scope every join key
    // to this installation so re-enabling cannot link it to an old visit.
    for ((key, value) in fields) {
        if (key.endsWith("_id")) {
            clean[key] = UUID.nameUUIDFromBytes("$installation/$value".toByteArray()).toString()
        }
    }
    clean["\$geoip_disable"] = true
    clean["\$ip"] = "127.0.0.1"
    clean["\$process_person_profile"] = false
    return PostHogEvent(event.event, installation, clean, event.timestamp, event.uuid)
}

internal fun studyClient(
    app: Application,
    installation: String,
    active: () -> Boolean,
): StudyTransport {
    val anonymous = UUID.fromString(installation)
    require(anonymous.toString() == installation)
    val directory = File(app.cacheDir, "study-analytics/$installation")
    val token = BuildConfig.POSTHOG_TOKEN
    val host = BuildConfig.POSTHOG_HOST
    val config = PostHogAndroidConfig(token, host).apply {
        captureApplicationLifecycleEvents = false
        captureDeepLinks = false
        captureScreenViews = false
        capturePushNotificationOpened = false
        capturePushNotificationSubscriptions = false
        captureElementInteractions = false
        captureRageClicks = false
        captureDeadClicks = false
        sessionReplay = false
        sessionReplayConfig.captureLogcat = false
        surveys = false
        errorTrackingConfig.autoCapture = false
        sendFeatureFlagEvent = false
        preloadFeatureFlags = false
        setDefaultPersonProperties = false
        disableGeoIp = true
        personProfiles = PersonProfiles.NEVER
        persistOptOut = false
        cachePreferences = SessionPreferences()
        getAnonymousId = { anonymous }
        storagePrefix = directory.absolutePath
        encryption = QueueWriteGuard(directory, active)
        addBeforeSend { if (active()) filterEvent(it, installation) else null }
        // SDK 4.7 uses capture v1. Disallow remote config, flags, replay and other endpoints.
        httpClient = OkHttpClient.Builder().followRedirects(false).addInterceptor { chain ->
            val request = chain.request()
            if (!active() || request.method != "POST" ||
                request.url.toString().substringBefore('?') != "$host/i/v1/analytics/events"
            ) throw IOException("Analytics request disabled")
            chain.proceed(request)
        }.build()
    }
    val client = PostHogAndroid.with(app, config)
    if (client.isOptOut()) {
        client.close()
        error("Analytics client did not start")
    }
    return object : StudyTransport {
        override fun capture(context: UxContext, event: StudyEvent, at: java.util.Date) {
            val (name, fields) = event.payload()
            client.capture(name, properties = eventProperties(context, fields), timestamp = at)
        }

        override fun revoke() {
            runCatching { client.optOut() }
            runCatching { client.endSession() }
            runCatching { client.close() }
        }
    }
}

// SDK 4.7 can open a queued file after close(). Its stream hook runs after mkdirs
// and before the first byte. Keep the offline format unchanged (no encryption).
internal class QueueWriteGuard(
    private val directory: File,
    private val active: () -> Boolean,
) : PostHogEncryption {
    override fun decrypt(inputStream: InputStream) = inputStream

    override fun encrypt(outputStream: OutputStream): OutputStream {
        if (active()) return outputStream
        try {
            outputStream.close()
        } finally {
            // Never remove the root here. A new installation may already be active.
            clearAnalyticsDirectory(directory)
        }
        throw IOException("Analytics consent revoked")
    }
}

// The opt-in record is the only persistent identity. The SDK needs no second copy.
private class SessionPreferences : com.posthog.internal.PostHogPreferences {
    private val values = java.util.concurrent.ConcurrentHashMap<String, Any>()
    override fun getValue(key: String, defaultValue: Any?) = values[key] ?: defaultValue
    override fun setValue(key: String, value: Any) { values[key] = value }
    override fun clear(except: List<String>) { values.keys.retainAll(except.toSet()) }
    override fun remove(key: String) { values.remove(key) }
    override fun getAll(): Map<String, Any> = values.toMap()
}
