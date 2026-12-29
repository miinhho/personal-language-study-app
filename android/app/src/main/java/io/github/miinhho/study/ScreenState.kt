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
    if (result == null) loading()
    else result.fold({ content(it) }, { onFailure() })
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
