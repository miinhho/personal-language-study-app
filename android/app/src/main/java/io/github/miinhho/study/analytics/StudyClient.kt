package io.github.miinhho.study.analytics

import android.app.Application
import com.posthog.PersonProfiles
import com.posthog.PostHogEvent
import com.posthog.PostHogInterface
import com.posthog.android.PostHogAndroid
import com.posthog.android.PostHogAndroidConfig
import io.github.miinhho.study.BuildConfig
import java.io.File
import java.io.IOException
import okhttp3.OkHttpClient

internal fun eventProperties(
    context: UxContext,
    fields: Array<out Pair<String, Any?>>,
): Map<String, Any> {
    val properties = mutableMapOf<String, Any>()
    for ((key, value) in fields) {
        if (value == null) continue
        properties[key] = if (key.endsWith("_ms") && value is Number)
            (value.toLong().coerceIn(0, 600000) + 50) / 100 * 100 else value
    }
    return properties + mapOf(
        "product" to "study_android", "environment" to "production",
        "app_version" to BuildConfig.VERSION_NAME, "build_number" to BuildConfig.VERSION_CODE,
        "schema_version" to 1, "event_id" to Ux.id(), "screen" to context.screen,
        "lang" to context.lang, "visit_id" to context.visitId, "view_no" to context.view,
    )
}

internal fun filterEvent(event: PostHogEvent, installation: String): PostHogEvent? {
    val fields = safeFields(event.event, event.properties.orEmpty()) ?: return null
    // Rebuild after SDK enrichment. No user properties, device attributes or Firebase identifiers.
    val clean = fields.toMutableMap()
    // A saved Compose back stack may outlive consent. Scope every join key
    // to this installation so re-enabling cannot link it to an old visit.
    for ((key, value) in fields) {
        if (key.endsWith("_id") && key != "event_id") {
            clean[key] = java.util.UUID.nameUUIDFromBytes("$installation/$value".toByteArray()).toString()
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
    token: String = BuildConfig.POSTHOG_TOKEN,
    host: String = BuildConfig.POSTHOG_HOST,
    active: () -> Boolean,
): PostHogInterface {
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
        sessionReplayConfig.maskAllTextInputs = true
        sessionReplayConfig.maskAllImages = true
        surveys = false
        errorTrackingConfig.autoCapture = false
        sendFeatureFlagEvent = false
        preloadFeatureFlags = false
        setDefaultPersonProperties = false
        disableGeoIp = true
        personProfiles = PersonProfiles.NEVER
        persistOptOut = false
        cachePreferences = SessionPreferences()
        getAnonymousId = { java.util.UUID.fromString(installation) }
        storagePrefix = File(app.cacheDir, "study-analytics/$installation").absolutePath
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
    return PostHogAndroid.with(app, config)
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
