package io.github.miinhho.study

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.miinhho.study.analytics.Ux
import io.github.miinhho.study.books.*
import io.github.miinhho.study.chat.ChatUiState
import io.github.miinhho.study.navigation.Chat
import io.github.miinhho.study.navigation.Folder
import io.github.miinhho.study.practice.BrowseUiState
import io.github.miinhho.study.practice.PracticeSearchUiState
import io.github.miinhho.study.practice.PracticeUiState
import io.github.miinhho.study.review.ReviewUiState
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.*

internal val studyClock = flow {
    while (true) {
        emit(System.currentTimeMillis())
        delay(30_000)
    }
}

private fun <T : Any> Flow<T>.readResults(): Flow<Result<T>> =
    map { Result.success(it) }
        .catch { cause ->
            if (cause !is Exception || cause is kotlinx.coroutines.CancellationException) throw cause
            android.util.Log.e("StudyRead", "Read failed: ${cause.javaClass.name}")
            diagnostics.report(Incident.READ, cause)
            emit(Result.failure(cause))
        }
        .flowOn(Dispatchers.Default)

// Retain the last rendered tab, never a live Room subscription while it is hidden.
internal fun <T : Any> Flow<T>.tabState(scope: kotlinx.coroutines.CoroutineScope) =
    readResults().stateIn(scope, SharingStarted.WhileSubscribed(), null)

@Composable
internal fun <T : Any> TabContent(state: StateFlow<Result<T>?>, content: @Composable (T) -> Unit) {
    val result by state.collectAsStateWithLifecycle()
    DisplayResult(result, content = content)
}

@Composable
internal fun <T : Any> ScreenState(
    flow: Flow<T>,
    loading: @Composable () -> Unit = { Waiting() },
    onFailure: @Composable () -> Unit = { ReadFailure() },
    content: @Composable (T) -> Unit,
) {
    val results = remember(flow) { flow.readResults() }
    val result by key(results) { results.collectAsStateWithLifecycle(initialValue = null) }
    DisplayResult(result, loading, onFailure, content)
}

@Composable
private fun <T : Any> DisplayResult(
    result: Result<T>?,
    loading: @Composable () -> Unit = { Waiting() },
    onFailure: @Composable () -> Unit = { ReadFailure() },
    content: @Composable (T) -> Unit,
) {
    val route = LocalDestination.current
    if (LocalPageActive.current && route != null && result != null) {
        val state = result.fold({ readyState(it, route) }, { "error" })
        SideEffect { Ux.ready(state) }
    }
    // Nested reads (e.g. restore eligibility inside Settings) must never
    // complete the containing page or report an unrelated failure for it.
    CompositionLocalProvider(LocalPageActive provides false) {
        if (result == null) loading()
        else result.fold({ content(it) }, { onFailure() })
    }
}

internal fun readyState(value: Any, route: androidx.navigation3.runtime.NavKey): String {
    val empty = when (value) {
        is PracticeUiState -> value.counts.total == 0
        is BrowseUiState -> value.entries.isEmpty()
        is PracticeSearchUiState -> value.matches.isEmpty()
        is BookSearchUiState -> value.folders.isEmpty() && value.words.isEmpty()
        is BooksUiState -> value.total == 0 && value.folders.isEmpty()
        is CalendarUiState -> value.history.records(value.today.toString()).empty
        is FolderUiState -> {
            if (route is Folder && route.id != null && value.folder == null) return "missing"
            value.rows.isEmpty()
        }
        is ChatUiState -> {
            if (value.practice == null || (route is Chat && value.practice.id != route.id)) return "missing"
            false
        }
        is ReviewUiState.Complete -> value.completed == 0
        else -> false
    }
    return if (empty) "empty" else "content"
}

@Composable
private fun Waiting() {
    var waiting by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        delay(180)
        waiting = true
    }
    if (waiting) Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        CircularProgressIndicator()
    }
}

@Composable
private fun ReadFailure() {
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        Text(
            "저장된 학습 기록을 열지 못했어요. 앱이나 데이터를 삭제하지 말고 설치된 버전과 기기 저장 공간을 확인한 뒤 앱을 다시 열어 주세요.",
            Modifier.padding(24.dp),
        )
    }
}
