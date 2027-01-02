package io.github.miinhho.study.chat

import io.github.miinhho.study.expression.alternatives
import io.github.miinhho.study.expression.CollectionAction
import io.github.miinhho.study.expression.ExpressionBackdrop
import io.github.miinhho.study.expression.ExpressionSheet
import io.github.miinhho.study.expression.ExpressionAction
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.heightIn
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.SpeakerNotes
import androidx.compose.material.icons.filled.Settings as SettingsIcon
import androidx.compose.material.icons.outlined.SpeakerNotesOff
import androidx.compose.material.icons.outlined.Translate
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.IconToggleButton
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
    canArrange: Boolean = completed,
    completionPending: Boolean = false,
    snackbar: SnackbarHostState = remember { SnackbarHostState() },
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
        Box {
            TopBar(practice.title, { action(ChatAction.Back) }) {
                val toggleColors = IconButtonDefaults.iconToggleButtonColors(
                    contentColor = colors.onSurfaceVariant,
                    checkedContainerColor = colors.primaryContainer,
                    checkedContentColor = colors.primary,
                )
                IconToggleButton(
                    checked = settings.mask,
                    onCheckedChange = { action(ChatAction.ToggleMask) },
                    colors = toggleColors,
                ) {
                    Icon(
                        if (settings.mask) Icons.Outlined.SpeakerNotesOff else Icons.AutoMirrored.Outlined.SpeakerNotes,
                        "내 대사 가리기",
                    )
                }
                IconToggleButton(
                    checked = settings.translation,
                    onCheckedChange = { action(ChatAction.ToggleTranslation) },
                    colors = toggleColors,
                ) {
                    Icon(Icons.Outlined.Translate, "한국어 번역")
                }
                IconButton({ action(ChatAction.Settings) }) { Icon(Icons.Default.SettingsIcon, "학습 설정") }
            }
            if (selected != null) ExpressionBackdrop { send(ChatAction.Select(null)) }
        }
        BoxWithConstraints(Modifier.weight(1f)) {
            val sheetLimit = maxHeight * 0.78f
            Column {
                // A collection confirmation must not intercept taps on the next line.
                Box(Modifier.weight(1f)) {
                    Column(Modifier.fillMaxSize()) {
                        DialogueList(
                            practice, settings, current, selected, completed, canArrange, completionPending, Modifier.weight(1f), send,
                        )
                        SnackbarHost(snackbar, Modifier.align(Alignment.CenterHorizontally))
                    }
                    if (selected != null) ExpressionBackdrop { send(ChatAction.Select(null)) }
                }
                if (selected == null) {
                    PlaybackControls(practice.lines, settings.speed, current, playback, bookmarked, send)
                } else {
                    ExpressionSheet(
                        practice.lang, selected.line, selected.usage, selected.usage.surface == practice.lines[selected.line].text,
                        remember(practice, selected) { practice.alternatives(selected) },
                        collectionAction, saving, Modifier.heightIn(max = sheetLimit), action = { event ->
                            when (event) {
                                is ExpressionAction.Select -> send(ChatAction.Select(event.source))
                                ExpressionAction.Save -> send(ChatAction.Save)
                                ExpressionAction.PickFolder -> send(ChatAction.PickFolder)
                            }
                        },
                        source = selected, utterance = practice.lines[selected.line],
                    )
                }
            }
        }
    }
}
