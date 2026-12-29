package io.github.miinhho.study.books

import io.github.miinhho.study.model.Folder
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.data.WordLabel
import io.github.miinhho.study.model.Word
import kotlin.coroutines.CoroutineContext
import kotlin.coroutines.EmptyCoroutineContext
import kotlinx.coroutines.ensureActive

internal class BookSearchIndex(
    private val folders: List<Folder>,
    private val words: List<Word>,
    practices: List<Practice>,
) {
    private val practicesById = practices.associateBy { it.id }

    fun search(lang: String, term: String, context: CoroutineContext): BookSearchUiState =
        BookSearchUiState(
            lang, term, folders.isEmpty() && words.isEmpty(),
            folders.withIndex().filter { it.value.name.contains(term, ignoreCase = true) },
            words.searchWords(term, practicesById, context),
        )
}

internal fun List<Word>.searchWords(
    query: String,
    practices: Map<String, Practice>,
    context: CoroutineContext = EmptyCoroutineContext,
): List<WordLabel> {
    fun String.matchesQuery() = contains(query, ignoreCase = true)
    return mapNotNull { word ->
        context.ensureActive()
        if (query.isEmpty() || word.lemma.matchesQuery() || word.meaning.matchesQuery()) {
            return@mapNotNull word.label()
        }
        val match = word.sources.firstOrNull {
            it.usage.surface.matchesQuery() || it.usage.meaning.matchesQuery()
        } ?: word.sources.firstOrNull { source ->
            val line = practices[source.practiceId]?.lines?.getOrNull(source.line)
            line != null && (line.text.matchesQuery() || line.translation.matchesQuery())
        }
        match?.let { word.label(it.usage) }
    }
}
