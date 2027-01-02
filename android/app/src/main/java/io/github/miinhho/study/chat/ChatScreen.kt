package io.github.miinhho.study.chat

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Column
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.SnackbarResult
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalFocusManager
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.miinhho.study.arrange.canArrange
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.ui.TopBar
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.launch

internal sealed interface ChatAction {
    data object Back : ChatAction
    data object Settings : ChatAction
    data object ToggleMask : ChatAction
    data object ToggleTranslation : ChatAction
    data object Bookmark : ChatAction
    data object Arrange : ChatAction
    data class SetCompleted(val completed: Boolean) : ChatAction
    data object Speed : ChatAction
    data object Play : ChatAction
    data object Pause : ChatAction
    data object Save : ChatAction
    data object PickFolder : ChatAction
    data class Seek(val line: Int) : ChatAction
    data class PlayLine(val line: Int) : ChatAction
    data class Loop(val line: Int) : ChatAction
    data class Select(val source: Source?) : ChatAction
}

@Composable
internal fun ChatScreen(
    state: ChatUiState,
    practiceId: String,
    initialLine: Int?,
    back: () -> Unit,
    bookmark: () -> Unit,
    setCompleted: suspend (Boolean) -> Unit,
    position: (Int, Int, Set<Int>) -> Unit,
    log: (String, Int, Source?) -> Unit,
    collect: suspend (Source) -> String,
    word: (String) -> Unit,
    picker: (String) -> Unit,
    settings: (Settings.() -> Settings) -> Unit,
    openSettings: () -> Unit,
    observeWord: (Source) -> Flow<Word?>,
    arrange: (String) -> Unit = {},
) {
    val practice = state.practice
    if (practice == null || practice.id != practiceId) {
        Column {
            TopBar("실습", back)
            Text("이 실습을 찾을 수 없어요.")
        }
        return
    }
    val scope = rememberCoroutineScope()
    val focus = LocalFocusManager.current
    val snackbar = remember(practiceId) { SnackbarHostState() }
    val player = rememberDialoguePlayer(practice, initialLine, state.progress, position, log, snackbar)
    val playback = player.state.collectAsStateWithLifecycle()
    var selection by remember(practiceId) { mutableStateOf<ExpressionSelection?>(null) }
    var saving by remember(practiceId) { mutableStateOf(false) }
    var completionPending by remember(practiceId) { mutableStateOf(false) }
    val preferences = state.settings
    val speed = preferences.speed
    val renderedSelection = selection
    val target = renderedSelection?.rememberTarget(observeWord, log)
    BackHandler(enabled = renderedSelection != null) { selection = null }
    ChatContent(
        practice = practice,
        settings = preferences,
        bookmarked = state.progress?.savedAt != null,
        completed = state.progress?.completedAt != null,
        canArrange = remember(practice, state.progress?.completedAt) { practice.canArrange(state.progress) },
        completionPending = completionPending,
        playback = playback,
        selected = renderedSelection?.source,
        collectionAction = target?.action ?: CollectionAction.Checking,
        saving = saving,
        snackbar = snackbar,
    ) { action ->
        when (action) {
            ChatAction.Back -> {
                player.pause()
                if (selection == null) back() else selection = null
            }
            ChatAction.Settings -> {
                player.pause()
                selection = null
                openSettings()
            }
            ChatAction.ToggleMask -> {
                if (!preferences.mask && selection?.source?.let { practice.lines[it.line].mine } == true) {
                    focus.clearFocus()
                    selection = null
                }
                settings { copy(mask = !mask) }
            }
            ChatAction.ToggleTranslation -> settings { copy(translation = !translation) }
            ChatAction.Bookmark -> bookmark()
            ChatAction.Arrange -> {
                player.pause()
                selection = null
                arrange(practice.id)
            }
            is ChatAction.SetCompleted -> if (!completionPending) {
                completionPending = true
                if (action.completed) player.pause()
                scope.launch(start = CoroutineStart.UNDISPATCHED) {
                    try {
                        setCompleted(action.completed)
                    } finally {
                        completionPending = false
                    }
                }
            }
            ChatAction.Speed -> {
                val next = preferences.nextSpeed()
                settings { copy(speed = next) }
                player.changeSpeed(next)
            }
            ChatAction.Play -> player.play(speed)
            ChatAction.Pause -> player.pause()
            is ChatAction.Seek -> {
                selection = null
                player.seek(action.line, speed)
            }
            is ChatAction.PlayLine -> {
                selection = null
                player.playLine(action.line, speed)
            }
            is ChatAction.Loop -> {
                selection = null
                player.repeatLine(action.line, speed)
            }
            is ChatAction.Select -> {
                if (action.source != null) focus.clearFocus()
                player.pause()
                snackbar.currentSnackbarData?.dismiss()
                if (selection?.source != action.source) selection = action.source?.let(::ExpressionSelection)
            }
            ChatAction.Save, ChatAction.PickFolder -> if (!saving && target != null) renderedSelection.let { request ->
                // A selection change can arrive before the old sheet's button is recomposed.
                if (selection !== request || target.action == CollectionAction.Checking) return@let
                if (target.action == CollectionAction.Retry) {
                    request.retry()
                    return@let
                }
                val source = request.source
                snackbar.currentSnackbarData?.dismiss()
                request.lookup(log)
                saving = true
                scope.launch(start = CoroutineStart.UNDISPATCHED) {
                    val id = try {
                        // Choosing folders for a known expression must not silently add a new example.
                        when {
                            target.id == null -> collect(source)
                            target.action == CollectionAction.AddExample && action == ChatAction.Save -> collect(source)
                            else -> target.id
                        }
                    } catch (e: CancellationException) {
                        throw e
                    } catch (_: Exception) {
                        saving = false
                        snackbar.showSnackbar("저장하지 못했어요. 다시 시도해 주세요.")
                        return@launch
                    }
                    saving = false
                    if (selection !== request) return@launch
                    selection = null
                    if (action == ChatAction.PickFolder) {
                        picker(id)
                    } else if (target.id != null) {
                        word(id)
                    } else if (
                        snackbar.showSnackbar("전체 표현에 저장됨", "단어장 선택", duration = SnackbarDuration.Short) ==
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
