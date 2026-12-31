package io.github.miinhho.study.navigation

import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation3.runtime.EntryProviderScope
import androidx.navigation3.runtime.NavKey
import io.github.miinhho.study.PageSurface
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.StudyViewModel
import io.github.miinhho.study.books.*
import io.github.miinhho.study.analytics.studyVisit
import io.github.miinhho.study.review.ReviewUiState
import io.github.miinhho.study.review.ReviewScreen
import io.github.miinhho.study.review.ReviewViewModel
import io.github.miinhho.study.studyClock

internal fun EntryProviderScope<NavKey>.libraryEntries(
    lang: String,
    model: StudyViewModel,
    nav: StudyNavigator,
    showWord: (String) -> Unit,
    toBooks: () -> Unit,
) {
    val data = model.queries
    val writes = model.writes
    entry<Folder> { route ->
        PageSurface({ nav.active(route) }) {
            val vm = viewModel { FolderViewModel(lang, data, studyClock, route.id) }
            FolderRoute(vm, route.id, { nav.leave(route) }, showWord, { nav.go(Review(it)) },
                writes::toggleMembership, writes::deleteFolder, { nav.go(Search(true)) })
        }
    }
    entry<Calendar> { route ->
        PageSurface({ nav.active(route) }) {
            val vm = viewModel { CalendarViewModel(lang, data, studyClock) }
            ScreenState(vm.state) { CalendarScreen(it, { nav.leave(Calendar) }, showWord, nav::openChat) }
        }
    }
    entry<Review> { route ->
        PageSurface({ nav.active(route) }) {
            val vm = viewModel {
                ReviewViewModel(lang, data, studyClock, model.settingsFor(lang), route.folderId, createSavedStateHandle())
            }
            ScreenState(vm.state) {
                val visit = studyVisit(lang, "review_started", nav.active(route) && it is ReviewUiState.Card)
                ReviewScreen(it, vm::reveal, { nav.leave(route) }, toBooks,
                    nav::openChat, { memory, rating -> writes.grade(memory, rating, visit) })
            }
        }
    }
}
