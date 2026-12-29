package io.github.miinhho.study.review

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.model.Settings
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.flow.map

internal class ReviewViewModel(
    lang: String,
    data: StudyQueries,
    clock: Flow<Long>,
    settings: Flow<Settings>,
    folderId: String?,
    savedState: SavedStateHandle,
) : ViewModel() {
    private val session = ReviewSession(folderId, savedState)

    val state: Flow<ReviewUiState> = session.observe(
        summaries = data.reviewSchedule(lang),
        wordById = { data.wordById(lang, it) },
        practiceById = { data.practice(lang, it).first() },
        folders = if (folderId == null) flowOf(emptyList()) else data.folders(lang),
        examples = combine(data.practices(lang), data.progress(lang)) { practices, progress ->
            ReviewExamples(practices, progress)
        },
        clock = clock,
        reduceMotion = settings.map { it.reduceMotion },
    )

    fun reveal(id: String) = session.reveal(id)
}
