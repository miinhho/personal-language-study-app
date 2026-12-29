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
    val data = model.state.collectAsStateWithLifecycle()
    val storageUnavailable by model.storageUnavailable.collectAsStateWithLifecycle()
    val state by remember(data) { derivedStateOf { data.value?.let { it.lang to it.theme } } }
    val dark = when (state?.second) {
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
    StudyTheme(state?.first ?: "en", dark) {
        Box(Modifier.fillMaxSize().safeDrawingPadding()) {
            when {
                storageUnavailable -> Text(
                    "저장된 학습 기록을 열지 못했어요. 앱이나 데이터를 삭제하지 말고 설치된 버전과 기기 저장 공간을 확인한 뒤 앱을 다시 열어 주세요.",
                    Modifier.align(Alignment.Center).padding(24.dp),
                )
                state == null -> CircularProgressIndicator(Modifier.align(Alignment.Center))
                else -> StudyApp(data, model, connect)
            }
        }
    }
}
