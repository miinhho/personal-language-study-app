package io.github.miinhho.study.navigation

import androidx.compose.runtime.DisposableEffect
import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation3.runtime.EntryProviderScope
import androidx.navigation3.runtime.NavKey
import io.github.miinhho.study.PageSurface
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.StudyViewModel
import io.github.miinhho.study.books.*
import io.github.miinhho.study.review.ReviewScreen
import io.github.miinhho.study.review.ReviewViewModel
import io.github.miinhho.study.studyClock

internal fun EntryProviderScope<NavKey>.libraryEntries(
    lang: String,
    model: StudyViewModel,
    nav: StudyNavigator,
    showWord: (String) -> Unit,
    reviewBack: MutableMap<Review, () -> Unit>,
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
            DisposableEffect(route, vm, reviewBack) {
                val leave = { vm.analytics.finish("back") }
                reviewBack[route] = leave
                onDispose { reviewBack.remove(route, leave) }
            }
            ScreenState(vm.state) {
                ReviewScreen(it, vm::reveal, { nav.leave(route) }, toBooks,
                    nav::openChat, vm.analytics) { memory, rating ->
                    writes.grade(memory, rating, vm.analytics.grade(memory))
                }
            }
        }
    }
}
