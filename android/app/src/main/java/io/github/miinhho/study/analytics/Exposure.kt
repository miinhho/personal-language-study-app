package io.github.miinhho.study.analytics

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.onVisibilityChanged
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import kotlinx.coroutines.delay

// Lazy lists precompose offscreen items. Wait for continuous exposure while
// resumed. Tapping a card before 500 ms calls seen() synchronously instead.
@Composable
internal fun exposureModifier(key: Any, seen: () -> Unit): Modifier {
    var visible by remember { mutableStateOf(false) }
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    if (visible) {
        LaunchedEffect(key, lifecycle) {
            lifecycle.repeatOnLifecycle(Lifecycle.State.RESUMED) {
                delay(500)
                seen()
            }
        }
    }
    return Modifier.onVisibilityChanged(minFractionVisible = .5f) { visible = it }
}
