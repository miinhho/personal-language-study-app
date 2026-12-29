package io.github.miinhho.study

import com.google.firebase.crashlytics.FirebaseCrashlytics

internal val diagnostics = if (BuildConfig.PRIVATE_DISTRIBUTION) {
    Diagnostics { FirebaseCrashlytics.getInstance().recordException(it) }
} else {
    Diagnostics(null)
}
