package io.github.miinhho.study

import android.os.Bundle
import androidx.activity.ComponentActivity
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
import dagger.hilt.android.AndroidEntryPoint
import io.github.miinhho.study.model.ThemeMode
import io.github.miinhho.study.sync.Sync
import io.github.miinhho.study.ui.StudyTheme
import kotlinx.coroutines.launch

@AndroidEntryPoint
class MainActivity : ComponentActivity() {
    private val model: StudyViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        Sync.schedule(this)
        enableEdgeToEdge()
        setContent { StudyRoot(model) { lifecycleScope.launch { Sync.connect(this@MainActivity) } } }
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
