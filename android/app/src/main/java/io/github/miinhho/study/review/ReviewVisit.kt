package io.github.miinhho.study.review

import androidx.compose.runtime.Composable
import io.github.miinhho.study.analytics.ReviewCompleted
import io.github.miinhho.study.analytics.VisitStart
import io.github.miinhho.study.analytics.studyVisit

// An empty queue on arrival and a queue emptied by removing cards are not successful reviews.
@Composable
internal fun reviewVisit(lang: String, start: VisitStart, active: Boolean, state: ReviewUiState) =
    studyVisit(
        lang, start, active && state is ReviewUiState.Card,
        completion = if (active && state is ReviewUiState.Complete && state.completed > 0) ReviewCompleted(start) else null,
    )
