package io.github.miinhho.study.review

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Settings
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.first

internal class ReviewViewModel(
    lang: String,
    data: StudyQueries,
    clock: Flow<Long>,
    settings: Flow<Settings>,
    folderId: String?,
    savedState: SavedStateHandle,
) : ViewModel() {
    private val session = ReviewSession(savedState)
    val analytics = ReviewAnalytics(folderId != null)

    override fun onCleared() = analytics.finish("unknown")

    val state: Flow<ReviewUiState> = session.observe(
        summaries = data.reviewSchedule(lang, folderId),
        wordById = { data.wordById(lang, it) },
        practiceById = { data.practice(lang, it).first() },
        examples = combine(data.practices(lang), data.progress(lang)) { practices, progress ->
            ReviewExamples(practices, progress)
        },
        clock = clock,
        settings = settings,
    )

    fun reveal(memory: Memory) = session.reveal(memory)
}
