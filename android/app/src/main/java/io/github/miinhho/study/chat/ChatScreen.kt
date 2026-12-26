package io.github.miinhho.study

import androidx.activity.compose.BackHandler
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.SnackbarResult
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

internal sealed interface ChatAction {
    data object Back : ChatAction
    data object Settings : ChatAction
    data object Bookmark : ChatAction
    data object Speed : ChatAction
    data object Toggle : ChatAction
    data object Save : ChatAction
    data class Seek(val line: Int, val play: Boolean = false) : ChatAction
    data class Loop(val line: Int) : ChatAction
    data class Select(val source: Source?) : ChatAction
}

@Composable
fun ChatScreen(
    state: StudyState,
    practiceId: String,
    initialLine: Int?,
    back: () -> Unit,
    bookmark: () -> Unit,
    position: (Int, Int) -> Unit,
    log: (String, Int, Source?) -> Unit,
    collect: suspend (Source) -> String,
    word: (String) -> Unit,
    picker: (String) -> Unit,
    settings: (Settings) -> Unit,
    openSettings: () -> Unit,
) {
    val practice = state.practices.find { it.id == practiceId } ?: return
    val progress = state.progress[practiceId]
    val context = LocalContext.current.applicationContext
    val scope = rememberCoroutineScope()
    val snackbar = remember(practiceId) { SnackbarHostState() }
    val savePosition by rememberUpdatedState(position)
    val record by rememberUpdatedState(log)
    val player = remember(practiceId, initialLine) {
        DialoguePlayer(
            practice.lines,
            initialLine ?: progress?.line ?: 0,
            if (initialLine == null) progress?.offset ?: 0 else 0,
            AndroidSpeech(context, practice.lang),
            position = { line, offset -> savePosition(line, offset) },
            heard = { line, repeat -> record(if (repeat) "repeat" else "play", line, null) },
            unavailable = {
                scope.launch {
                    snackbar.showSnackbar("기기의 음성 설정에서 해당 언어의 오프라인 음성을 설치해 주세요.")
                }
            },
        )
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
    val playback by player.state.collectAsStateWithLifecycle()
    var selected by remember(practiceId) { mutableStateOf<Source?>(null) }
    var saving by remember(practiceId) { mutableStateOf(false) }
    val speed = state.settings.speed
    val existing = selected?.let { source ->
        state.words.find {
            it.lang == practice.lang && it.sense == source.usage.sense && it.lemma == source.usage.lemma
        }
    }
    BackHandler(enabled = selected != null) { selected = null }
    var lookedUp by remember(selected) { mutableStateOf(false) }
    fun lookup(source: Source) {
        if (!lookedUp) {
            record("lookup", source.line, source)
            lookedUp = true
        }
    }
    // Native handles produce intermediate ranges. Saving commits the final range immediately.
    selected?.let { source ->
        LaunchedEffect(source) {
            if (source.usage.sense.startsWith("manual:")) delay(250)
            lookup(source)
        }
    }
    ChatContent(
        practice = practice,
        settings = state.settings,
        bookmarked = progress?.savedAt != null,
        playback = playback,
        selected = selected,
        collected = existing != null,
        saving = saving,
        snackbar = snackbar,
    ) { action ->
        when (action) {
            ChatAction.Back -> {
                player.pause()
                if (selected == null) back() else selected = null
            }
            ChatAction.Settings -> {
                player.pause()
                selected = null
                openSettings()
            }
            ChatAction.Bookmark -> bookmark()
            ChatAction.Speed -> {
                val next = state.settings.nextSpeed()
                settings(state.settings.copy(speed = next))
                player.changeSpeed(next)
            }
            ChatAction.Toggle -> player.toggle(speed)
            is ChatAction.Seek -> {
                selected = null
                player.select(action.line, speed, action.play || player.state.value.playing)
            }
            is ChatAction.Loop -> {
                selected = null
                player.repeatLine(action.line, speed)
            }
            is ChatAction.Select -> {
                player.pause()
                snackbar.currentSnackbarData?.dismiss()
                selected = action.source
            }
            ChatAction.Save -> if (!saving) selected?.let { source ->
                lookup(source)
                saving = true
                scope.launch {
                    val id = try {
                        if (existing != null && source in existing.sources) existing.id else collect(source)
                    } catch (e: CancellationException) {
                        throw e
                    } catch (_: Exception) {
                        saving = false
                        snackbar.showSnackbar("저장하지 못했어요. 다시 시도해 주세요.")
                        return@launch
                    }
                    saving = false
                    if (selected != source) return@launch
                    selected = null
                    if (existing != null) {
                        word(id)
                    } else if (
                        snackbar.showSnackbar("저장됨", "단어장에 추가", duration = SnackbarDuration.Short) ==
                        SnackbarResult.ActionPerformed
                    ) {
                        player.pause()
                        picker(id)
                    }
                }
            }
        }
    }
}
