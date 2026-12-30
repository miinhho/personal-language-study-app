package io.github.miinhho.study

import android.os.Bundle
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.core.net.toUri
import androidx.activity.compose.LocalActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.core.view.WindowCompat
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.lifecycleScope
import com.google.firebase.appdistribution.FirebaseAppDistribution
import dagger.hilt.android.AndroidEntryPoint
import io.github.miinhho.study.analytics.Ux
import io.github.miinhho.study.model.ThemeMode
import io.github.miinhho.study.sync.Sync
import io.github.miinhho.study.ui.LocalFeedback
import io.github.miinhho.study.ui.StudyTheme
import kotlinx.coroutines.launch

@AndroidEntryPoint
class MainActivity : ComponentActivity() {
    private val model: StudyViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        Sync.schedule(this)
        enableEdgeToEdge()
        val feedback = if (BuildConfig.PRIVATE_DISTRIBUTION) ::startFeedback else null
        setContent {
            CompositionLocalProvider(LocalFeedback provides feedback) {
                StudyRoot(model) { lifecycleScope.launch { Sync.connect(this@MainActivity) } }
            }
        }
    }

    private fun startFeedback(attachScreen: Boolean) {
        val origin = Ux.snapshot()
        try {
            // App Distribution handles tester sign-in independently of study sync.
            FirebaseAppDistribution.getInstance().openStudyFeedback(attachScreen)
        } catch (_: RuntimeException) {
            origin.emit("feedback_action", "action" to "launch_error")
            Toast.makeText(this, "의견 작성 화면을 열 수 없어요. 잠시 후 다시 시도해 주세요.", Toast.LENGTH_LONG).show()
            return
        }
        origin.emit("feedback_action", "action" to "handoff")
    }
}

internal fun FirebaseAppDistribution.openStudyFeedback(attachScreen: Boolean) {
    val notice = "불편한 점이나 개선 의견을 적어 주세요. 개인 정보는 제외해 주세요."
    if (attachScreen) {
        startFeedback(notice)
    } else {
        // beta21 dereferences screenshotUri.scheme before its null check.
        // An empty file stream opens the editor with no image. Never fall
        // back to the single-argument overload: that captures the screen.
        startFeedback(notice, "file:///dev/null".toUri())
    }
}

@Composable
internal fun StudyRoot(model: StudyViewModel, connect: () -> Unit) {
    val state by model.state.collectAsStateWithLifecycle()
    val dark = when (state?.theme) {
        ThemeMode.LIGHT -> false
        ThemeMode.DARK -> true
        else -> isSystemInDarkTheme()
    }
    val window = LocalActivity.current?.window
    LaunchedEffect(window, dark) {
        if (window != null) {
            WindowCompat.getInsetsController(window, window.decorView).apply {
                isAppearanceLightStatusBars = !dark
                isAppearanceLightNavigationBars = !dark
            }
        }
    }
    StudyTheme(state?.lang ?: "en", dark) {
        Box(Modifier.fillMaxSize().safeDrawingPadding()) {
            val preferences = state
            if (preferences == null) CircularProgressIndicator(Modifier.align(Alignment.Center))
            else StudyApp(preferences.lang, preferences.reduceMotion, model, connect)
        }
    }
}
