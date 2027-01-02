package io.github.miinhho.study.navigation

import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation3.runtime.EntryProviderScope
import androidx.navigation3.runtime.NavKey
import io.github.miinhho.study.PageSurface
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.StudyViewModel
import io.github.miinhho.study.books.*
import io.github.miinhho.study.analytics.VisitStart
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
    pickFolder: (String) -> Unit,
    create: (String, String?) -> Unit,
) {
    val data = model.queries
    val writes = model.writes
    entry<WordDetail> { route ->
        PageSurface({ nav.active(route) }) {
            val vm = viewModel { WordSheetViewModel(lang, data, route.id) }
            val state = androidx.compose.runtime.remember(vm) { vm.state(kotlinx.coroutines.flow.flowOf(false)) }
            WordSheet(state, route.id, { pickFolder(route.id) }, { nav.leave(route) },
                nav::openSource, writes::toggleMembership, create, reviewing = route.reviewing)
        }
    }
    entry<Folder> { route ->
        PageSurface({ nav.active(route) }) {
            val vm = viewModel { FolderViewModel(lang, data, studyClock, route.id) }
            FolderRoute(vm, route.id, { nav.leave(route) }, showWord, { nav.go(Review(it?.id, it?.name)) },
                writes::toggleMembership, writes::deleteFolder, { nav.go(Search(true)) })
        }
    }
    entry<Calendar> { route ->
        PageSurface({ nav.active(route) }) {
            val vm = viewModel { CalendarViewModel(lang, data, studyClock) }
            ScreenState(vm.state) { CalendarScreen(it, { nav.leave(Calendar) }, showWord, nav::openSource) }
        }
    }
    entry<Review> { route ->
        PageSurface({ nav.active(route) }) {
            val vm = viewModel {
                ReviewViewModel(lang, data, studyClock, model.settingsFor(lang), route.folderId, createSavedStateHandle())
            }
            ScreenState(vm.state) {
                val visit = studyVisit(lang, VisitStart.Review, nav.active(route) && it is ReviewUiState.Card)
                ReviewScreen(it, vm::reveal, { nav.leave(route) },
                    nav::openSource, { memory, rating -> writes.grade(memory, rating, visit) }, showWord, route.folderName)
            }
        }
    }
}
