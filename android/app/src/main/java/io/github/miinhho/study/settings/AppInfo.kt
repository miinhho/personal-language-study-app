package io.github.miinhho.study.settings

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import io.github.miinhho.study.BuildConfig
import io.github.miinhho.study.ui.LocalFeedback
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

internal enum class AboutPage(val title: String) {
    Sources("어휘 자료 출처"), Licenses("오픈소스 라이선스")
}

internal val LocalOpenAbout = staticCompositionLocalOf<(AboutPage) -> Unit> { {} }

@Composable
internal fun FeedbackOptions() {
    val feedback = LocalFeedback.current ?: return
    Section("피드백")
    Option("흔들어서 피드백 보내기", feedback.shake, change = feedback.setShake)
    DetailRow("피드백 보내기", feedback.open)
}

@Composable
internal fun AppInfo() {
    val open = LocalOpenAbout.current
    Section("앱 정보")
    Row(Modifier.fillMaxWidth().heightIn(min = 56.dp), verticalAlignment = Alignment.CenterVertically) {
        Text("앱 버전", Modifier.weight(1f))
        Text("${BuildConfig.VERSION_NAME} (${BuildConfig.VERSION_CODE})", color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
    AboutPage.entries.forEach { page -> DetailRow(page.title) { open(page) } }
}

@Composable
private fun DetailRow(label: String, open: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().clickable(onClick = open).heightIn(min = 56.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(label, Modifier.weight(1f))
        Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
internal fun VocabularySources() {
    val assets = LocalContext.current.assets
    val notices by produceState("", assets) {
        value = withContext(Dispatchers.IO) {
            assets.open("kanji-notices.txt").bufferedReader().use { it.readText() }
        }
    }
    Column(Modifier.verticalScroll(rememberScrollState()).padding(horizontal = 21.dp, vertical = 16.dp)) {
        DictionarySources()
        Section("한자")
        SelectionContainer { Text(notices, style = MaterialTheme.typography.bodySmall) }
    }
}
