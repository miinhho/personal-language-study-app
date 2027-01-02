package io.github.miinhho.study.books

import androidx.lifecycle.ViewModel
import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.data.WordLabel
import io.github.miinhho.study.model.Folder
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.flatMapLatest
import kotlinx.coroutines.flow.flowOf

internal data class FolderUiState(
    val folder: Folder?,
    val rows: List<WordLabel>,
    val byName: Boolean = false,
    val choices: List<WordLabel>? = null,
    val due: Int = 0,
)

internal class FolderViewModel(
    private val lang: String,
    private val data: StudyQueries,
    private val clock: Flow<Long>,
    private val folderId: String?,
) : ViewModel() {
    @OptIn(ExperimentalCoroutinesApi::class)
    fun rows(byName: Flow<Boolean>, choosing: Flow<Boolean>): Flow<FolderUiState> {
        val members = data.wordLabels(lang, folderId)
        val ordered = combine(members, byName.distinctUntilChanged()) { words, alphabetical ->
            val sorted = if (alphabetical) words.sortedByLemma(lang) else words
            FolderUiState(null, sorted, alphabetical)
        }
        val due = data.wordDue(lang, folderId, clock)
        if (folderId == null) return combine(ordered, due) { state, count -> state.copy(due = count) }

        val scoped = combine(ordered, data.folderName(lang, folderId)) { state, name ->
            val group = name?.let { Folder(folderId, it, state.rows.mapTo(mutableSetOf()) { row -> row.id }) }
            state.copy(folder = group)
        }
        val choices = choosing.distinctUntilChanged().flatMapLatest { visible ->
            if (visible) data.wordLabels(lang) else flowOf(null)
        }
        return combine(scoped, choices, due) { state, all, count ->
            state.copy(choices = all, due = count)
        }
    }
}
