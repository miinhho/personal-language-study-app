package io.github.miinhho.study.books

import androidx.lifecycle.ViewModel
import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.model.Folder
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.model.learnerExample
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.flatMapLatest

internal data class WordSheetUiState(
    val word: Word?,
    val folders: List<Folder>? = null,
    val examples: Map<Source, Line> = emptyMap(),
    val learnerExample: Source? = null,
)

internal fun wordDetails(
    word: Word?,
    practices: List<Practice>,
    progress: Map<String, Progress>,
): WordSheetUiState {
    if (word == null) return WordSheetUiState(null)
    val other = learnerExample(word.lang, practices, progress, word, word.sources)
    val sources = word.sources + listOfNotNull(other)
    val ids = sources.mapTo(mutableSetOf()) { it.practiceId }
    val byId = practices.asSequence().filter { it.id in ids }.associateBy { it.id }
    val lines = buildMap {
        for (source in sources) {
            val line = byId[source.practiceId]?.lines?.getOrNull(source.line) ?: continue
            put(source, line)
        }
    }
    return WordSheetUiState(
        word, examples = lines, learnerExample = other,
    )
}

internal class WordSheetViewModel(
    private val word: Flow<Word?>,
    private val folders: Flow<List<Folder>>,
    private val practices: Flow<List<Practice>>,
    private val progress: Flow<Map<String, Progress>>,
) : ViewModel() {
    constructor(lang: String, data: StudyQueries, wordId: String) : this(
        data.wordById(lang, wordId), data.folders(lang), data.sourcePractices(lang), data.progress(lang),
    )

    // The selected sheet mode is owned by navigation. Entering the picker
    // cancels both dialogue reads and returning to details releases folders.
    @OptIn(ExperimentalCoroutinesApi::class)
    fun state(picker: Flow<Boolean>): Flow<WordSheetUiState> = picker.distinctUntilChanged().flatMapLatest { picking ->
        if (picking) combine(word, folders) { item, rows -> WordSheetUiState(item, rows) }
        else combine(word, practices, progress, ::wordDetails)
    }.distinctUntilChanged()
}
