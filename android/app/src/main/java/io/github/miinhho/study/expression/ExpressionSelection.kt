package io.github.miinhho.study.expression

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Word
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.catch
import kotlinx.coroutines.flow.map

internal sealed interface ExpressionAction {
    data class Select(val source: Source?) : ExpressionAction
    data object Save : ExpressionAction
    data object PickFolder : ExpressionAction
}

internal enum class CollectionAction(val label: String) {
    Checking("저장 여부 확인 중…"), Retry("저장 여부 다시 확인"),
    Save("바로 저장"), AddExample("이 예문도 담기"), Open("저장한 표현 보기"),
}

internal data class CollectionTarget(val action: CollectionAction, val id: String? = null) {
    // Assigning a folder to an existing expression must not add a new example.
    suspend fun resolve(source: Source, saveExample: Boolean, collect: suspend (Source) -> String): String =
        if (id == null || (saveExample && action == CollectionAction.AddExample)) collect(source) else id
}

internal class ExpressionSelection(val source: Source) {
    private var lookedUp = false
    var attempt by mutableIntStateOf(0)
        private set

    fun retry() { attempt++ }

    fun lookup(record: (String, Int, Source?) -> Unit) {
        if (lookedUp) return
        lookedUp = true
        record("lookup", source.line, source)
    }

    fun targets(observeWord: (Source) -> Flow<Word?>): Flow<CollectionTarget> =
        observeWord(source).map { word ->
            when {
                word == null -> CollectionTarget(CollectionAction.Save)
                // A backfill may arrive while the selection sheet is still open.
                word.sources.any {
                    it.practiceId == source.practiceId && it.line == source.line && it.usage == source.usage
                } -> CollectionTarget(CollectionAction.Open, word.id)
                else -> CollectionTarget(CollectionAction.AddExample, word.id)
            }
        }.catch { error ->
            if (error !is Exception || error is CancellationException) throw error
            emit(CollectionTarget(CollectionAction.Retry))
        }
}

// A new selection must never inherit an open/save decision from the previous range.
@Composable
internal fun ExpressionSelection.rememberTarget(
    observeWord: (Source) -> Flow<Word?>,
    record: (String, Int, Source?) -> Unit,
): CollectionTarget {
    val currentRecord by rememberUpdatedState(record)
    LaunchedEffect(this) {
        lookup(currentRecord)
    }
    return key(this, attempt) {
        val targets = remember { targets(observeWord) }
        targets.collectAsStateWithLifecycle(CollectionTarget(CollectionAction.Checking)).value
    }
}
