package io.github.miinhho.study.arrange

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.review.ReviewExamples
import io.github.miinhho.study.review.ReviewSession
import io.github.miinhho.study.review.ReviewUiState
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flatMapLatest
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.flow.map

internal class SentenceReviewModel(
    lang: String,
    data: StudyQueries,
    clock: Flow<Long>,
    settings: Flow<Settings>,
    saved: SavedStateHandle,
) : ViewModel() {
    val session = ReviewSession(saved)

    // Use exactly the recognition queue and attempt key used by word review.
    // Keep the source used for the question pinned through the answer.
    @OptIn(ExperimentalCoroutinesApi::class)
    val state = data.sentenceDeck(lang).flatMapLatest { deck ->
        session.observe(
            summaries = data.reviewSchedule(lang).map { rows -> rows.filter { it.id in deck } },
            wordById = { data.wordById(lang, it) },
            practiceById = { null },
            examples = flowOf(ReviewExamples(emptyList(), emptyMap())),
            clock = clock,
            settings = settings,
        ).map { review -> review to (review as? ReviewUiState.Card)?.let { deck.getValue(it.word.id) } }
    }
}
