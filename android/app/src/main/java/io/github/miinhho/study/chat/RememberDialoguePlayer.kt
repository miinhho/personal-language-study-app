package io.github.miinhho.study.chat

import io.github.miinhho.study.audio.AndroidSpeech
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.Saver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import io.github.miinhho.study.analytics.LocalStudyVisit
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Source
import kotlinx.coroutines.launch

@Composable
internal fun rememberDialoguePlayer(
    practice: Practice,
    initialLine: Int?,
    progress: Progress?,
    position: (Int, Int, Set<Int>) -> Unit,
    log: (String, Int, Source?) -> Unit,
    snackbar: SnackbarHostState,
): DialoguePlayer {
    val context = LocalContext.current.applicationContext
    val scope = rememberCoroutineScope()
    val savePosition by rememberUpdatedState(position)
    val visit by rememberUpdatedState(LocalStudyVisit.current)
    val record by rememberUpdatedState(log)
    fun createPlayer(line: Int, offset: Int, finished: Set<Int> = progress?.finishedLines.orEmpty()) = DialoguePlayer(
        practice.lines,
        line,
        offset,
        AndroidSpeech(context, practice.lang),
        finished = finished,
        onManualStart = { visit?.emit("playback_started", "control" to it) },
        position = { index, start, finished -> savePosition(index, start, finished) },
        heard = { index, repeat -> record(if (repeat) "repeat" else "play", index, null) },
        unavailable = {
            scope.launch {
                snackbar.showSnackbar("재생하지 못했어요. 다시 시도하거나 기기 설정에서 오프라인 음성을 확인해 주세요.")
            }
        },
    )
    // The link chooses the entry point. On restoration use the last cursor, always paused.
    val player = rememberSaveable(
        practice.id, initialLine,
        saver = Saver<DialoguePlayer, IntArray>(
            save = { it.state.value.run { intArrayOf(line, offset, *finished.toIntArray()) } },
            restore = { createPlayer(it[0], it[1], it.drop(2).toSet()) },
        ),
    ) {
        if (initialLine != null) createPlayer(initialLine, 0)
        else createPlayer(progress?.line ?: 0, progress?.offset ?: 0)
    }
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    DisposableEffect(player, lifecycle) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_PAUSE) player.pause()
        }
        lifecycle.addObserver(observer)
        onDispose {
            lifecycle.removeObserver(observer)
            player.close()
        }
    }
    return player
}
