package io.github.miinhho.study.chat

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
import androidx.compose.runtime.saveable.Saver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.StudyState
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

internal enum class CollectionAction(val label: String) {
    Save("단어장에 담기"), AddExample("이 예문도 담기"), Open("저장한 표현 보기"),
}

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
    val practice = remember(state.practices, practiceId) {
        state.practices.find { it.id == practiceId }
    } ?: return
    val progress = state.progress[practiceId]
    val context = LocalContext.current.applicationContext
    val scope = rememberCoroutineScope()
    val snackbar = remember(practiceId) { SnackbarHostState() }
    val savePosition by rememberUpdatedState(position)
    val record by rememberUpdatedState(log)
    fun createPlayer(line: Int, offset: Int) = DialoguePlayer(
        practice.lines,
        line,
        offset,
        AndroidSpeech(context, practice.lang),
        position = { index, start -> savePosition(index, start) },
        heard = { index, repeat -> record(if (repeat) "repeat" else "play", index, null) },
        unavailable = {
            scope.launch {
                snackbar.showSnackbar("재생하지 못했어요. 다시 시도하거나 기기 설정에서 오프라인 음성을 확인해 주세요.")
            }
        },
    )
    // The link chooses the entry point. On restoration use the last cursor, always paused.
    val player = rememberSaveable(
        practiceId, initialLine,
        saver = Saver<DialoguePlayer, IntArray>(
            save = { it.state.value.run { intArrayOf(line, offset) } },
            restore = { createPlayer(it[0], it[1]) },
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
    val playback = player.state.collectAsStateWithLifecycle()
    var selected by remember(practiceId) { mutableStateOf<Source?>(null) }
    var saving by remember(practiceId) { mutableStateOf(false) }
    val preferences = state.settings
    val speed = preferences.speed
    val existing = remember(state.words, practice.lang, selected) {
        selected?.let { source ->
            state.words.find {
                it.lang == practice.lang && it.sense == source.usage.sense && it.lemma == source.usage.lemma
            }
        }
    }
    val collectionAction = when {
        existing == null -> CollectionAction.Save
        existing.sources.any { it == selected } -> CollectionAction.Open
        else -> CollectionAction.AddExample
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
        settings = preferences,
        bookmarked = progress?.savedAt != null,
        playback = playback,
        selected = selected,
        collectionAction = collectionAction,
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
                val next = preferences.nextSpeed()
                settings(preferences.copy(speed = next))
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
                scope.launch(start = CoroutineStart.UNDISPATCHED) {
                    val id = try {
                        if (collectionAction == CollectionAction.Open) requireNotNull(existing).id else collect(source)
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
