package io.github.miinhho.study.books

import androidx.lifecycle.ViewModel
import io.github.miinhho.study.data.StudyQueries
import java.time.LocalDate
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map

internal data class CalendarUiState(val lang: String, val today: LocalDate, val history: BookHistory)

internal class CalendarViewModel(lang: String, data: StudyQueries, clock: Flow<Long>) : ViewModel() {
    private val history = combine(data.wordLabels(lang), data.practices(lang), data.events(lang), ::BookHistory)

    val state: Flow<CalendarUiState> = combine(clock.map(::localDay).distinctUntilChanged(), history) { today, records ->
        CalendarUiState(lang, today, records)
    }
}
