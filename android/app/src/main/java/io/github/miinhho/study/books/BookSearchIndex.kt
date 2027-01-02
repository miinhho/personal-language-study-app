package io.github.miinhho.study.books

import io.github.miinhho.study.data.FolderSummary
import io.github.miinhho.study.data.SearchEntry
import io.github.miinhho.study.data.WordLabel
import kotlin.coroutines.CoroutineContext
import kotlin.coroutines.EmptyCoroutineContext
import kotlinx.coroutines.ensureActive

internal class BookSearchIndex(
    private val folders: List<FolderSummary>,
    private val words: List<SearchEntry>,
) {
    fun search(lang: String, term: String, context: CoroutineContext): BookSearchUiState =
        BookSearchUiState(
            lang, term, folders.isEmpty() && words.isEmpty(),
            folders.withIndex().filter { it.value.name.contains(term, ignoreCase = true) },
            words.searchWords(term, context),
        )
}

internal fun List<SearchEntry>.searchWords(
    query: String,
    context: CoroutineContext = EmptyCoroutineContext,
): List<WordLabel> {
    fun String.matchesQuery() = contains(query, ignoreCase = true)
    return mapNotNull { (label, examples) ->
        context.ensureActive()
        if (label.lemma.matchesQuery() || label.meaning.matchesQuery()) return@mapNotNull label
        val match = examples.firstOrNull {
            it.study?.let { data ->
                data.lemmaReading.matchesQuery() || data.reading.matchesQuery() || data.baseMeaning.matchesQuery()
            } == true || it.usage.baseMeaning?.matchesQuery() == true ||
                it.usage.surface.matchesQuery() || it.usage.meaning.matchesQuery()
        } ?: examples.firstOrNull {
            val line = it.line
            line != null && (line.text.matchesQuery() || line.translation.matchesQuery())
        }
        match?.let { label.copy(original = it.usage, study = it.study) }
    }
}
