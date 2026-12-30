package io.github.miinhho.study.chat

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.heightIn
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Settings as SettingsIcon
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.State
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.ui.TopBar

@Composable
internal fun ChatContent(
    practice: Practice,
    settings: Settings,
    bookmarked: Boolean,
    playback: State<Playback>,
    selected: Source? = null,
    collectionAction: CollectionAction = CollectionAction.Save,
    saving: Boolean = false,
    completed: Boolean = false,
    completionPending: Boolean = false,
    snackbar: SnackbarHostState = remember { SnackbarHostState() },
    expression: ExpressionObservation? = null,
    metrics: PlaybackMetrics? = null,
    action: (ChatAction) -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    // Only the progress indicator needs the UTF-16 offsets emitted during a sentence.
    val current by remember(playback) {
        derivedStateOf { playback.value.run { PlayingLine(line, playing, repeating) } }
    }
    // Sheet-only state (the saved sense and in-flight save) does not belong to the list.
    val latestAction by rememberUpdatedState(action)
    val send = remember { { event: ChatAction -> latestAction(event) } }
    Column(Modifier.fillMaxSize().background(colors.background)) {
        TopBar(practice.title, { action(ChatAction.Back) }) {
            IconButton({ action(ChatAction.Settings) }) { Icon(Icons.Default.SettingsIcon, "학습 설정") }
        }
        BoxWithConstraints(Modifier.weight(1f)) {
            val sheetLimit = maxHeight * 0.78f
            Column {
                // A collection confirmation must not intercept taps on the next line.
                Column(Modifier.weight(1f)) {
                    DialogueList(
                        practice, settings, current, selected, completed, completionPending, Modifier.weight(1f), send,
                    )
                    SnackbarHost(snackbar, Modifier.align(Alignment.CenterHorizontally))
                }
                if (selected == null) {
                    PlaybackControls(practice.lines, settings.speed, current, playback, bookmarked, metrics, send)
                } else {
                    ExpressionSheet(
                        practice.lang, selected.usage, selected.usage.surface == practice.lines[selected.line].text,
                        remember(practice, selected) { practice.alternatives(selected) },
                        collectionAction, saving, Modifier.heightIn(max = sheetLimit), expression, action,
                    )
                }
            }
        }
    }
}
